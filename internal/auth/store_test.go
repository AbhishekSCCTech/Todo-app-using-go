package auth

import (
	"path/filepath"
	"testing"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/auth/migrations"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
)

// Runs against a real SQLite file with the real migrations.
func TestSQLiteUsers(t *testing.T) {
	db, err := sqlitex.Open(ctx, filepath.Join(t.TempDir(), "auth.db"), migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewSQLiteUsers(db)

	u := User{ID: "0190a1b2-0000-7000-8000-000000000001", Email: "mia@example.com", CreatedAt: sqlitex.Now()}
	if err := repo.Create(ctx, u, "$2a$hash"); err != nil {
		t.Fatal(err)
	}

	t.Run("duplicate email maps to Conflict", func(t *testing.T) {
		dup := u
		dup.ID = "0190a1b2-0000-7000-8000-000000000002"
		wantKind(t, repo.Create(ctx, dup, "$2a$hash"), apperr.Conflict)
	})

	t.Run("ByEmail round-trips the user and hash", func(t *testing.T) {
		got, hash, err := repo.ByEmail(ctx, "mia@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if got != u || hash != "$2a$hash" {
			t.Fatalf("got %+v %q, want %+v", got, hash, u)
		}
	})

	t.Run("ByID round-trips the user", func(t *testing.T) {
		got, err := repo.ByID(ctx, u.ID)
		if err != nil || got != u {
			t.Fatalf("got %+v %v", got, err)
		}
	})

	t.Run("missing user maps to NotFound", func(t *testing.T) {
		_, _, err := repo.ByEmail(ctx, "nobody@example.com")
		wantKind(t, err, apperr.NotFound)
		_, err = repo.ByID(ctx, "nope")
		wantKind(t, err, apperr.NotFound)
	})
}
