package auth

import (
	"context"
	"database/sql"
	"errors"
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
	db := openDB(t, filepath.Join(t.TempDir(), "auth.db"))
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRepositoryCreateAndFind(t *testing.T) {
	ctx := context.Background()
	repo := SQLRepository{DB: newTestDB(t)}
	now := time.Date(2026, 12, 24, 10, 0, 0, 123456789, time.UTC)

	u, err := repo.CreateUser(ctx, "a@example.com", "hash", now)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("expected an id")
	}

	got, err := repo.FindByEmail(ctx, "A@Example.com")
	if err != nil {
		t.Fatalf("find by email: %v", err)
	}
	if got.ID != u.ID || got.Email != "a@example.com" || got.PasswordHash != "hash" || !got.CreatedAt.Equal(now) {
		t.Fatalf("unexpected user %+v", got)
	}
	if got, err = repo.FindByID(ctx, u.ID); err != nil || got.Email != "a@example.com" {
		t.Fatalf("find by id: %+v %v", got, err)
	}
	if _, err := repo.FindByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}
	if _, err := repo.FindByID(ctx, 999); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}
}

func TestRepositoryUniqueEmail(t *testing.T) {
	ctx := context.Background()
	repo := SQLRepository{DB: newTestDB(t)}
	if _, err := repo.CreateUser(ctx, "a@example.com", "h", time.Now()); err != nil {
		t.Fatal(err)
	}
	// The UNIQUE constraint is COLLATE NOCASE, so a different case still collides.
	if _, err := repo.CreateUser(ctx, "A@EXAMPLE.COM", "h", time.Now()); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("want ErrEmailTaken, got %v", err)
	}
}

func TestRepositoryPersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "auth.db")

	db := openDB(t, path)
	u, err := SQLRepository{DB: db}.CreateUser(ctx, "a@example.com", "h", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	db = openDB(t, path) // Migrate again must be a no-op
	defer db.Close()
	got, err := SQLRepository{DB: db}.FindByEmail(ctx, "a@example.com")
	if err != nil || got.ID != u.ID {
		t.Fatalf("after reopen: %+v %v", got, err)
	}
}
