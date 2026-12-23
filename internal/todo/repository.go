package todo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
)

// Repository persists todos. Every method is scoped by userID, so another user's
// todo is indistinguishable from a missing one (NotFound).
type Repository interface {
	Create(ctx context.Context, t Todo) error
	Get(ctx context.Context, userID, id string) (Todo, error)
	Update(ctx context.Context, t Todo) error
	Delete(ctx context.Context, userID, id string) error
	List(ctx context.Context, userID string, q ListQuery) ([]Todo, int, error)
	Tags(ctx context.Context, userID string) ([]TagCount, error)
}

type sqliteRepo struct{ db *sql.DB }

func NewSQLiteRepository(db *sql.DB) Repository { return &sqliteRepo{db: db} }

var errNotFound = apperr.New(apperr.NotFound, "todo not found")

// selectTodo reads a todo plus its tags (comma-joined; tags cannot contain commas).
const selectTodo = `SELECT t.id, t.user_id, t.title, t.description, t.status, t.priority,
	t.due_date, t.created_at, t.updated_at, t.completed_at,
	(SELECT group_concat(tag, ',') FROM (SELECT tag FROM todo_tags WHERE todo_id = t.id ORDER BY tag))
	FROM todos t`

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return sqlitex.FormatTime(*t)
}

func (r *sqliteRepo) Create(ctx context.Context, t Todo) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO todos
		(id, user_id, title, description, status, priority, due_date, created_at, updated_at, completed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Title, t.Description, t.Status, t.Priority, nullableTime(t.DueDate),
		sqlitex.FormatTime(t.CreatedAt), sqlitex.FormatTime(t.UpdatedAt), nullableTime(t.CompletedAt))
	if err != nil {
		return err
	}
	if err := insertTags(ctx, tx, t.ID, t.Tags); err != nil {
		return err
	}
	return tx.Commit()
}

func insertTags(ctx context.Context, tx *sql.Tx, todoID string, tags []string) error {
	for _, tag := range tags {
		if _, err := tx.ExecContext(ctx, `INSERT INTO todo_tags (todo_id, tag) VALUES (?, ?)`, todoID, tag); err != nil {
			return err
		}
	}
	return nil
}

func (r *sqliteRepo) Get(ctx context.Context, userID, id string) (Todo, error) {
	t, err := scanTodo(r.db.QueryRowContext(ctx, selectTodo+` WHERE t.id = ? AND t.user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, errNotFound
	}
	return t, err
}

func (r *sqliteRepo) Update(ctx context.Context, t Todo) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE todos SET title = ?, description = ?, status = ?, priority = ?,
		due_date = ?, updated_at = ?, completed_at = ? WHERE id = ? AND user_id = ?`,
		t.Title, t.Description, t.Status, t.Priority, nullableTime(t.DueDate),
		sqlitex.FormatTime(t.UpdatedAt), nullableTime(t.CompletedAt), t.ID, t.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todo_tags WHERE todo_id = ?`, t.ID); err != nil {
		return err
	}
	if err := insertTags(ctx, tx, t.ID, t.Tags); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepo) Delete(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM todos WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}

// orderBy fragments are fixed strings chosen by the validated sort field; no user input reaches SQL.
var orderBy = map[string]string{
	"created_at": "t.created_at %s, t.id %s",
	"due_date":   "t.due_date IS NULL, t.due_date %s, t.created_at DESC, t.id DESC",
	"priority":   "CASE t.priority WHEN 'high' THEN 3 WHEN 'medium' THEN 2 ELSE 1 END %s, t.created_at DESC, t.id DESC",
}

func (r *sqliteRepo) List(ctx context.Context, userID string, q ListQuery) ([]Todo, int, error) {
	where := []string{"t.user_id = ?"}
	args := []any{userID}
	if q.Status != "" {
		where, args = append(where, "t.status = ?"), append(args, q.Status)
	}
	if q.Priority != "" {
		where, args = append(where, "t.priority = ?"), append(args, q.Priority)
	}
	if q.Tag != "" {
		where = append(where, "EXISTS (SELECT 1 FROM todo_tags tt WHERE tt.todo_id = t.id AND tt.tag = ?)")
		args = append(args, q.Tag)
	}
	if q.DueBefore != nil {
		where, args = append(where, "t.due_date < ?"), append(args, sqlitex.FormatTime(*q.DueBefore))
	}
	if q.DueAfter != nil {
		where, args = append(where, "t.due_date > ?"), append(args, sqlitex.FormatTime(*q.DueAfter))
	}
	if q.Q != "" {
		like := "%" + likeEscaper.Replace(q.Q) + "%"
		where = append(where, `(t.title LIKE ? ESCAPE '\' OR t.description LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	cond := " WHERE " + strings.Join(where, " AND ")

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM todos t`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dir := "ASC"
	if q.Desc {
		dir = "DESC"
	}
	order := strings.ReplaceAll(orderBy[q.Sort], "%s", dir)
	rows, err := r.db.QueryContext(ctx, selectTodo+cond+" ORDER BY "+order+" LIMIT ? OFFSET ?",
		append(args, q.PageSize, (q.Page-1)*q.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, t)
	}
	return items, total, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (r *sqliteRepo) Tags(ctx context.Context, userID string) ([]TagCount, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT tt.tag, COUNT(*) FROM todo_tags tt
		JOIN todos t ON t.id = tt.todo_id WHERE t.user_id = ? GROUP BY tt.tag ORDER BY tt.tag`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Name, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

func scanTodo(s scanner) (Todo, error) {
	var t Todo
	var due, completed, tags sql.NullString
	var created, updated string
	err := s.Scan(&t.ID, &t.UserID, &t.Title, &t.Description, &t.Status, &t.Priority,
		&due, &created, &updated, &completed, &tags)
	if err != nil {
		return Todo{}, err
	}
	if t.CreatedAt, err = sqlitex.ParseTime(created); err != nil {
		return Todo{}, err
	}
	if t.UpdatedAt, err = sqlitex.ParseTime(updated); err != nil {
		return Todo{}, err
	}
	if t.DueDate, err = parseNullTime(due); err != nil {
		return Todo{}, err
	}
	if t.CompletedAt, err = parseNullTime(completed); err != nil {
		return Todo{}, err
	}
	t.Tags = []string{}
	if tags.Valid && tags.String != "" {
		t.Tags = strings.Split(tags.String, ",")
	}
	return t, nil
}

func parseNullTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := sqlitex.ParseTime(s.String)
	return &t, err
}
