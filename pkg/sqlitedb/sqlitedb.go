// Package sqlitedb opens SQLite databases and applies embedded migrations.
package sqlitedb

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// maxOpenConns caps the connection pool. Without a cap every concurrent
// request holds its own connection, and under heavy write load hundreds of
// connections poll SQLite's single write lock through the busy handler, which
// is not a fair queue, so some writers time out with SQLITE_BUSY. With a cap,
// the excess requests wait in database/sql's pool (bounded only by the request
// context) and at most maxOpenConns connections compete for the lock. 8 matches
// a typical core count: the pure-Go driver is CPU-bound, and WAL still lets
// up to 8 readers run alongside the writer.
const maxOpenConns = 8

// Open opens (creating if needed) the SQLite database at path with WAL
// journaling, synchronous=NORMAL, foreign keys and a 5s busy timeout, caps the
// pool at maxOpenConns, and pings it.
//
// synchronous=NORMAL is the recommended setting with WAL: commits no longer
// fsync, only checkpoints do, and the database cannot be corrupted; a power
// loss can only roll back the last commits.
//
// The DSN deliberately does not set _txlock=immediate: it turns every
// BeginTx without ReadOnly into BEGIN IMMEDIATE, so read transactions (the
// paginated list) would take the write lock and serialize with all writers.
// Write transactions here start with a write statement, which takes the
// write lock under busy_timeout just like BEGIN IMMEDIATE.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	// Pragmas in the DSN apply to every pooled connection.
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	// Keep idle connections (default 2) so they are not reopened per burst.
	db.SetMaxIdleConns(maxOpenConns)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return db, nil
}

// Migrate applies the *.sql files in migrations, sorted by name, that are not
// yet recorded in schema_migrations. Each file and its record are applied in
// one transaction.
func Migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := apply(ctx, db, migrations, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func apply(ctx context.Context, db *sql.DB, migrations fs.FS, name string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	body, err := fs.ReadFile(migrations, name)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		name, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}
