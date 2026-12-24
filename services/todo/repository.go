package todo

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"strings"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrations returns the embedded schema migrations for sqlitedb.Migrate.
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // the embedded path is fixed at compile time
	}
	return sub
}

// ErrNotFound is returned when no todo with that id belongs to the user.
var ErrNotFound = errors.New("todo not found")

// orderBy maps each allowed sort value to its ORDER BY clause. It is the
// sort whitelist: SQL is only ever built from these constants, never from
// request input. id breaks ties in the same direction (D-017).
var orderBy = map[string]string{
	"created_at":  "created_at ASC, id ASC",
	"-created_at": "created_at DESC, id DESC",
	"title":       "title COLLATE NOCASE ASC, id ASC",
	"-title":      "title COLLATE NOCASE DESC, id DESC",
	"updated_at":  "updated_at ASC, id ASC",
	"-updated_at": "updated_at DESC, id DESC",
}

const todoColumns = `id, user_id, title, description, completed, completed_at, created_at, updated_at`

// SQLRepository stores todos and their change events in SQLite. Every query
// is scoped by user_id.
type SQLRepository struct {
	DB *sql.DB
}

func scanTodo(row interface{ Scan(...any) error }) (Todo, error) {
	var t Todo
	var completedAt sql.NullString
	if err := row.Scan(&t.ID, &t.UserID, &t.Title, &t.Description, &t.Completed, &completedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return Todo{}, err
	}
	if completedAt.Valid {
		t.CompletedAt = &completedAt.String
	}
	return t, nil
}

func insertEvent(ctx context.Context, tx *sql.Tx, t Todo, event string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO todo_events (todo_id, user_id, event, at) VALUES (?, ?, ?, ?)`,
		t.ID, t.UserID, event, t.UpdatedAt)
	return err
}

// Create inserts t and its "created" event in one transaction and returns t
// with its id.
func (r SQLRepository) Create(ctx context.Context, t Todo) (Todo, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO todos (user_id, title, description, completed, completed_at, created_at, updated_at)
		 VALUES (?, ?, ?, 0, NULL, ?, ?)`,
		t.UserID, t.Title, t.Description, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return Todo{}, err
	}
	if t.ID, err = res.LastInsertId(); err != nil {
		return Todo{}, err
	}
	if err := insertEvent(ctx, tx, t, EventCreated); err != nil {
		return Todo{}, err
	}
	return t, tx.Commit()
}

// Get returns the user's todo with that id, or ErrNotFound.
func (r SQLRepository) Get(ctx context.Context, userID, id int64) (Todo, error) {
	t, err := scanTodo(r.DB.QueryRowContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	return t, err
}

// Update applies p to the user's todo and records event, in one transaction.
// completed=true sets completed_at to now unless it is already set;
// completed=false clears it. It returns ErrNotFound if the user has no such
// todo.
//
// The change is a single UPDATE ... RETURNING rather than read-then-write, so
// the transaction takes SQLite's write lock with its first statement and
// concurrent writers wait on busy_timeout instead of failing with
// SQLITE_BUSY on a stale read snapshot.
func (r SQLRepository) Update(ctx context.Context, userID, id int64, p Patch, event, now string) (Todo, error) {
	var completed any // NULL = unchanged
	if p.Completed != nil {
		completed = 0
		if *p.Completed {
			completed = 1
		}
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, err
	}
	defer tx.Rollback()

	t, err := scanTodo(tx.QueryRowContext(ctx, `
		UPDATE todos SET
			title        = COALESCE(?1, title),
			description  = COALESCE(?2, description),
			completed_at = CASE WHEN ?3 IS NULL THEN completed_at
			                    WHEN ?3 = 1    THEN COALESCE(completed_at, ?4)
			                    ELSE NULL END,
			completed    = COALESCE(?3, completed),
			updated_at   = ?4
		WHERE id = ?5 AND user_id = ?6
		RETURNING `+todoColumns,
		p.Title, p.Description, completed, now, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	if err != nil {
		return Todo{}, err
	}
	if err := insertEvent(ctx, tx, t, event); err != nil {
		return Todo{}, err
	}
	return t, tx.Commit()
}

// Delete removes the user's todo; ON DELETE CASCADE removes its events in
// the same transaction. It returns ErrNotFound if the user has no such todo.
func (r SQLRepository) Delete(ctx context.Context, userID, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `DELETE FROM todos WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// likeEscaper escapes LIKE wildcards so q matches literally (ESCAPE '\').
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List returns one page of the user's todos matching q, and the total number
// of matches. q.Sort must be a key of orderBy (validated by the service).
// The count and the page are read in one transaction, so they come from the
// same snapshot.
func (r SQLRepository) List(ctx context.Context, userID int64, q ListQuery) ([]Todo, int, error) {
	where := `user_id = ?`
	args := []any{userID}
	if q.Completed != nil {
		where += ` AND completed = ?`
		c := 0
		if *q.Completed {
			c = 1
		}
		args = append(args, c)
	}
	if q.Q != "" {
		// LIKE is case-insensitive for ASCII in SQLite.
		where += ` AND (title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`
		pattern := "%" + likeEscaper.Replace(q.Q) + "%"
		args = append(args, pattern, pattern)
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	var total int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM todos WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE `+where+` ORDER BY `+orderBy[q.Sort]+` LIMIT ? OFFSET ?`,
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
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, tx.Commit()
}
