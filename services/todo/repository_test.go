package todo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/sqlitedb"
)

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlitedb.Migrate(ctx, db, Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db := openDB(t, filepath.Join(t.TempDir(), "todo.db"))
	t.Cleanup(func() { db.Close() })
	return db
}

// ts returns a timestamp in the stored layout, n seconds after a fixed base.
func ts(n int) string {
	return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Second).Format(timeLayout)
}

func mustCreate(t *testing.T, repo SQLRepository, uid int64, title, desc, at string) Todo {
	t.Helper()
	td, err := repo.Create(context.Background(), Todo{UserID: uid, Title: title, Description: desc, CreatedAt: at, UpdatedAt: at})
	if err != nil {
		t.Fatalf("create %q: %v", title, err)
	}
	return td
}

func countRows(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func events(t *testing.T, db *sql.DB, todoID int64) []string {
	t.Helper()
	rows, err := db.Query(`SELECT event FROM todo_events WHERE todo_id = ? ORDER BY id`, todoID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func boolp(b bool) *bool    { return &b }
func strp(s string) *string { return &s }
func titles(items []Todo) string {
	s := ""
	for i, it := range items {
		if i > 0 {
			s += ","
		}
		s += it.Title
	}
	return s
}

func TestRepositoryCRUD(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}

	created := mustCreate(t, repo, 1, "Buy milk", "2 litres", ts(0))
	if created.ID == 0 || created.Completed || created.CompletedAt != nil {
		t.Fatalf("created = %+v", created)
	}
	got, err := repo.Get(ctx, 1, created.ID)
	if err != nil || got != created {
		t.Fatalf("get = %+v, %v; want %+v", got, err, created)
	}

	upd, err := repo.Update(ctx, 1, created.ID, Patch{Title: strp("Buy oat milk")}, EventUpdated, ts(1))
	if err != nil {
		t.Fatal(err)
	}
	if upd.Title != "Buy oat milk" || upd.Description != "2 litres" || upd.UpdatedAt != ts(1) || upd.CreatedAt != ts(0) {
		t.Fatalf("updated = %+v", upd)
	}

	if err := repo.Delete(ctx, 1, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, 1, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get after delete: %v", err)
	}
	if err := repo.Delete(ctx, 1, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := repo.Update(ctx, 1, 999, Patch{Title: strp("x")}, EventUpdated, ts(2)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
}

func TestRepositoryCompletionSemantics(t *testing.T) {
	ctx := context.Background()
	repo := SQLRepository{DB: newTestDB(t)}
	td := mustCreate(t, repo, 1, "Task", "", ts(0))

	done, err := repo.Update(ctx, 1, td.ID, Patch{Completed: boolp(true)}, EventCompleted, ts(1))
	if err != nil || !done.Completed || done.CompletedAt == nil || *done.CompletedAt != ts(1) {
		t.Fatalf("complete: %+v %v", done, err)
	}
	// Re-completing keeps the original completed_at (D-017 Q-03).
	again, err := repo.Update(ctx, 1, td.ID, Patch{Completed: boolp(true)}, EventCompleted, ts(2))
	if err != nil || *again.CompletedAt != ts(1) || again.UpdatedAt != ts(2) {
		t.Fatalf("re-complete: %+v %v", again, err)
	}
	// Changing only the title of a completed todo keeps it completed.
	renamed, err := repo.Update(ctx, 1, td.ID, Patch{Title: strp("Renamed")}, EventUpdated, ts(3))
	if err != nil || !renamed.Completed || *renamed.CompletedAt != ts(1) {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	reopened, err := repo.Update(ctx, 1, td.ID, Patch{Completed: boolp(false)}, EventReopened, ts(4))
	if err != nil || reopened.Completed || reopened.CompletedAt != nil {
		t.Fatalf("reopen: %+v %v", reopened, err)
	}
}

func TestRepositoryUserIsolation(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}
	bobs := mustCreate(t, repo, 2, "Bob's", "", ts(0))
	mustCreate(t, repo, 1, "Alice's", "", ts(1))

	if _, err := repo.Get(ctx, 1, bobs.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get other user's: %v", err)
	}
	if _, err := repo.Update(ctx, 1, bobs.ID, Patch{Title: strp("hacked")}, EventUpdated, ts(2)); !errors.Is(err, ErrNotFound) {
		t.Errorf("update other user's: %v", err)
	}
	if err := repo.Delete(ctx, 1, bobs.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete other user's: %v", err)
	}
	if got, _ := repo.Get(ctx, 2, bobs.ID); got != bobs {
		t.Errorf("bob's todo changed: %+v", got)
	}
	if n := len(events(t, db, bobs.ID)); n != 1 {
		t.Errorf("bob's todo has %d events, want 1", n)
	}
	items, total, err := repo.List(ctx, 1, ListQuery{Page: 1, PageSize: 20, Sort: DefaultSort})
	if err != nil || total != 1 || titles(items) != "Alice's" {
		t.Errorf("alice's list = %q total %d err %v", titles(items), total, err)
	}
}

func TestRepositoryListPaginationFilterSearch(t *testing.T) {
	ctx := context.Background()
	repo := SQLRepository{DB: newTestDB(t)}
	for i := 0; i < 25; i++ {
		mustCreate(t, repo, 1, fmt.Sprintf("todo %02d", i), "", ts(i))
	}
	mustCreate(t, repo, 2, "other user", "", ts(0))

	for _, tc := range []struct{ page, size, count int }{{1, 20, 20}, {2, 20, 5}, {3, 20, 0}, {1, 1, 1}, {1, 100, 25}} {
		items, total, err := repo.List(ctx, 1, ListQuery{Page: tc.page, PageSize: tc.size, Sort: DefaultSort})
		if err != nil || len(items) != tc.count || total != 25 {
			t.Errorf("page %d size %d: %d items, total %d, err %v", tc.page, tc.size, len(items), total, err)
		}
		if items == nil {
			t.Errorf("page %d size %d: items is nil, want empty slice", tc.page, tc.size)
		}
	}
	items, _, _ := repo.List(ctx, 1, ListQuery{Page: 2, PageSize: 20, Sort: DefaultSort})
	if titles(items) != "todo 04,todo 03,todo 02,todo 01,todo 00" {
		t.Errorf("page 2 = %s", titles(items))
	}

	// Filter and search.
	repo2 := SQLRepository{DB: newTestDB(t)}
	milk := mustCreate(t, repo2, 1, "Buy milk", "", ts(0))
	mustCreate(t, repo2, 1, "Shopping", "eggs and MILK", ts(1))
	mustCreate(t, repo2, 1, "Walk dog", "park", ts(2))
	mustCreate(t, repo2, 1, "100% done_ok", "", ts(3))
	mustCreate(t, repo2, 1, "1000 doneXok", "", ts(4))
	if _, err := repo2.Update(ctx, 1, milk.ID, Patch{Completed: boolp(true)}, EventCompleted, ts(5)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		completed *bool
		q         string
		want      string
	}{
		{"q case-insensitive", nil, "Milk", "Shopping,Buy milk"},
		{"completed=true", boolp(true), "", "Buy milk"},
		{"completed=false", boolp(false), "", "1000 doneXok,100% done_ok,Walk dog,Shopping"},
		{"combined", boolp(false), "milk", "Shopping"},
		{"no match", nil, "zzz", ""},
		{"percent is literal", nil, "0%", "100% done_ok"},
		{"underscore is literal", nil, "done_ok", "100% done_ok"},
	}
	for _, tc := range cases {
		items, total, err := repo2.List(ctx, 1, ListQuery{Page: 1, PageSize: 20, Completed: tc.completed, Q: tc.q, Sort: DefaultSort})
		if err != nil || titles(items) != tc.want || total != len(items) {
			t.Errorf("%s: got %q total %d err %v, want %q", tc.name, titles(items), total, err, tc.want)
		}
	}
}

func TestRepositoryListSortAndTieBreak(t *testing.T) {
	ctx := context.Background()
	repo := SQLRepository{DB: newTestDB(t)}
	banana := mustCreate(t, repo, 1, "banana", "", ts(0))
	mustCreate(t, repo, 1, "Apple", "", ts(1))
	mustCreate(t, repo, 1, "cherry", "", ts(2))
	if _, err := repo.Update(ctx, 1, banana.ID, Patch{Description: strp("ripe")}, EventUpdated, ts(3)); err != nil {
		t.Fatal(err)
	}
	for sort, want := range map[string]string{
		"created_at":  "banana,Apple,cherry",
		"-created_at": "cherry,Apple,banana",
		"title":       "Apple,banana,cherry",
		"-title":      "cherry,banana,Apple",
		"updated_at":  "Apple,cherry,banana",
		"-updated_at": "banana,cherry,Apple",
	} {
		items, _, err := repo.List(ctx, 1, ListQuery{Page: 1, PageSize: 20, Sort: sort})
		if err != nil || titles(items) != want {
			t.Errorf("sort %s = %q (%v), want %q", sort, titles(items), err, want)
		}
	}

	// Equal sort keys: id breaks the tie in the same direction, so pages
	// never overlap or skip.
	tied := SQLRepository{DB: newTestDB(t)}
	for _, title := range []string{"a", "b", "c", "d"} {
		mustCreate(t, tied, 1, "same", title, ts(0)) // same title and created_at
	}
	for sort, want := range map[string][]int64{
		"created_at": {1, 2, 3, 4}, "-created_at": {4, 3, 2, 1},
		"title": {1, 2, 3, 4}, "-title": {4, 3, 2, 1},
	} {
		var got []int64
		for page := 1; page <= 2; page++ {
			items, _, err := tied.List(ctx, 1, ListQuery{Page: page, PageSize: 2, Sort: sort})
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range items {
				got = append(got, it.ID)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("tie-break %s: ids %v, want %v", sort, got, want)
		}
	}
}

func TestRepositoryEventsInSameTransaction(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}
	td := mustCreate(t, repo, 1, "Task", "", ts(0))
	for _, step := range []struct {
		p     Patch
		event string
	}{
		{Patch{Title: strp("Renamed")}, EventUpdated},
		{Patch{Completed: boolp(true)}, EventCompleted},
		{Patch{Completed: boolp(false)}, EventReopened},
	} {
		if _, err := repo.Update(ctx, 1, td.ID, step.p, step.event, ts(1)); err != nil {
			t.Fatal(err)
		}
	}
	if got := fmt.Sprint(events(t, db, td.ID)); got != "[created updated completed reopened]" {
		t.Errorf("events = %s", got)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todo_events WHERE todo_id = ? AND user_id = 1`, td.ID); n != 4 {
		t.Errorf("events with user_id = %d, want 4", n)
	}
}

func TestRepositoryRollbackWhenEventInsertFails(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}
	existing := mustCreate(t, repo, 1, "Keep me", "", ts(0))

	// Inject a failure into every event insert.
	if _, err := db.Exec(`CREATE TRIGGER fail_events BEFORE INSERT ON todo_events
		BEGIN SELECT RAISE(ABORT, 'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, Todo{UserID: 1, Title: "Must not persist", CreatedAt: ts(1), UpdatedAt: ts(1)}); err == nil {
		t.Fatal("create: expected error")
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todos`); n != 1 {
		t.Errorf("todos after failed create = %d, want 1 (rolled back)", n)
	}
	if _, err := repo.Update(ctx, 1, existing.ID, Patch{Title: strp("Changed"), Completed: boolp(true)}, EventCompleted, ts(2)); err == nil {
		t.Fatal("update: expected error")
	}
	if got, _ := repo.Get(ctx, 1, existing.ID); got != existing {
		t.Errorf("todo after failed update = %+v, want unchanged %+v", got, existing)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todo_events`); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}

func TestRepositoryNoEventWhenTodoWriteFails(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}
	// The CHECK constraint rejects a 201-character title at the todo write.
	if _, err := repo.Create(ctx, Todo{UserID: 1, Title: fmt.Sprintf("%0201d", 0), CreatedAt: ts(0), UpdatedAt: ts(0)}); err == nil {
		t.Fatal("expected CHECK violation")
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todo_events`); n != 0 {
		t.Errorf("events = %d, want 0", n)
	}
}

func TestRepositoryDeleteCascadesEvents(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	repo := SQLRepository{DB: db}
	gone := mustCreate(t, repo, 1, "Delete me", "", ts(0))
	kept := mustCreate(t, repo, 1, "Keep me", "", ts(0))
	if _, err := repo.Update(ctx, 1, gone.ID, Patch{Completed: boolp(true)}, EventCompleted, ts(1)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, 1, gone.ID); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todo_events WHERE todo_id = ?`, gone.ID); n != 0 {
		t.Errorf("events of deleted todo = %d, want 0 (cascade)", n)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM todo_events WHERE todo_id = ?`, kept.ID); n != 1 {
		t.Errorf("events of other todo = %d, want 1", n)
	}
}

func TestRepositoryPersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "todo.db")
	db := openDB(t, path)
	td := mustCreate(t, SQLRepository{DB: db}, 1, "Durable", "", ts(0))
	db.Close()

	db = openDB(t, path) // migrations are not re-applied
	defer db.Close()
	got, err := SQLRepository{DB: db}.Get(ctx, 1, td.ID)
	if err != nil || got != td {
		t.Fatalf("after reopen: %+v %v", got, err)
	}
}
