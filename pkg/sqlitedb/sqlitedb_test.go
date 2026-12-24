package sqlitedb

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "nested", "dir", "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenPragmas(t *testing.T) {
	db := openTemp(t)
	db.SetMaxOpenConns(3)
	// Hold several connections so pragmas are checked on more than one.
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var mode string
		var fk, busy, sync int
		if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&sync); err != nil {
			t.Fatal(err)
		}
		// synchronous: 1 = NORMAL.
		if mode != "wal" || fk != 1 || busy != 5000 || sync != 1 {
			t.Errorf("conn %d: journal_mode=%s foreign_keys=%d busy_timeout=%d synchronous=%d", i, mode, fk, busy, sync)
		}
	}
}

func TestOpenCapsPool(t *testing.T) {
	db := openTemp(t)
	if got := db.Stats().MaxOpenConnections; got != maxOpenConns {
		t.Errorf("MaxOpenConnections = %d, want %d", got, maxOpenConns)
	}
}

// TestConcurrentWrites reproduces BUG-2-1 at small scale: many goroutines run
// multi-statement write transactions at the same time, and none may fail with
// SQLITE_BUSY.
func TestConcurrentWrites(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, n INTEGER NOT NULL);
		CREATE TABLE events (item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE, n INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	const goroutines, perG = 50, 20
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	start := make(chan struct{})
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < perG; i++ {
				if err := writeTx(ctx, db, g*perG+i); err != nil {
					errs <- fmt.Errorf("goroutine %d write %d: %w", g, i, err)
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	var items, events int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM items), (SELECT COUNT(*) FROM events)`).Scan(&items, &events); err != nil {
		t.Fatal(err)
	}
	if items != goroutines*perG || events != goroutines*perG {
		t.Errorf("items=%d events=%d, want %d each", items, events, goroutines*perG)
	}
}

// writeTx mirrors the todo repository's Create: an INSERT and an event row in
// one transaction.
func writeTx(ctx context.Context, db *sql.DB, n int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO items (n) VALUES (?)`, n)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO events (item_id, n) VALUES (?, ?)`, id, n); err != nil {
		return err
	}
	return tx.Commit()
}

// TestReadTxNotBlockedByWriter guards against BEGIN IMMEDIATE for every
// transaction: a read transaction must proceed while a write transaction holds
// the write lock (WAL readers do not wait for the writer).
func TestReadTxNotBlockedByWriter(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	w, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Rollback()
	if _, err := w.ExecContext(ctx, `INSERT INTO items DEFAULT VALUES`); err != nil {
		t.Fatal(err)
	}

	rctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	r, err := db.BeginTx(rctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Rollback()
	var n int
	if err := r.QueryRowContext(rctx, `SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		t.Fatalf("read tx while writer holds the lock: %v", err)
	}
	if n != 0 {
		t.Errorf("read tx saw %d uncommitted rows", n)
	}
	if err := r.Commit(); err != nil {
		t.Fatal(err)
	}
}

func versions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var vs []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		vs = append(vs, v)
	}
	return vs
}

func TestMigrateOrderAndIdempotent(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	// 0002 depends on 0001 (FK), so wrong ordering would fail.
	m := fstest.MapFS{
		"0002_b.sql": {Data: []byte("CREATE TABLE b (id INTEGER PRIMARY KEY, a_id INTEGER NOT NULL REFERENCES a(id)); INSERT INTO b (a_id) VALUES (1);")},
		"0001_a.sql": {Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY); INSERT INTO a (id) VALUES (1);")},
		"README.md":  {Data: []byte("not a migration")},
	}
	if err := Migrate(ctx, db, m); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, m); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := versions(t, db); len(got) != 2 || got[0] != "0001_a.sql" || got[1] != "0002_b.sql" {
		t.Errorf("versions = %v", got)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM b").Scan(&n); err != nil || n != 1 {
		t.Errorf("rows in b = %d, err %v (second run must not re-apply)", n, err)
	}
	// foreign_keys=ON is enforced.
	if _, err := db.Exec("INSERT INTO b (a_id) VALUES (99)"); err == nil {
		t.Error("expected foreign key violation")
	}
}

func TestMigrateRollsBackFailure(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	m := fstest.MapFS{
		"0001_ok.sql":  {Data: []byte("CREATE TABLE ok (id INTEGER PRIMARY KEY);")},
		"0002_bad.sql": {Data: []byte("CREATE TABLE partial (id INTEGER); INSERT INTO missing_table VALUES (1);")},
	}
	if err := Migrate(ctx, db, m); err == nil {
		t.Fatal("expected error")
	}
	if got := versions(t, db); len(got) != 1 || got[0] != "0001_ok.sql" {
		t.Errorf("versions = %v, want only 0001_ok.sql", got)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'partial'").Scan(&n); err != nil || n != 0 {
		t.Errorf("table 'partial' exists after rollback (n=%d, err=%v)", n, err)
	}
}
