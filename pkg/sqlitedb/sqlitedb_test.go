package sqlitedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"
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
		var fk, busy int
		if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil {
			t.Fatal(err)
		}
		if mode != "wal" || fk != 1 || busy != 5000 {
			t.Errorf("conn %d: journal_mode=%s foreign_keys=%d busy_timeout=%d", i, mode, fk, busy)
		}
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
