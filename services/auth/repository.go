package auth

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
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

var (
	// ErrEmailTaken is returned when the email is already registered.
	ErrEmailTaken = errors.New("email already registered")
	// ErrUserNotFound is returned when no user matches.
	ErrUserNotFound = errors.New("user not found")
)

// User is a stored account.
type User struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// Repository persists users.
type Repository interface {
	CreateUser(ctx context.Context, email, passwordHash string, createdAt time.Time) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	FindByID(ctx context.Context, id int64) (User, error)
}

// SQLRepository stores users in the SQLite users table.
type SQLRepository struct {
	DB *sql.DB
}

// CreateUser inserts a user. It returns ErrEmailTaken when the email
// (case-insensitive) already exists.
func (r SQLRepository) CreateUser(ctx context.Context, email, passwordHash string, createdAt time.Time) (User, error) {
	res, err := r.DB.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`,
		email, passwordHash, createdAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return User{ID: id, Email: email, PasswordHash: passwordHash, CreatedAt: createdAt.UTC()}, nil
}

// FindByEmail returns the user with the email (case-insensitive).
func (r SQLRepository) FindByEmail(ctx context.Context, email string) (User, error) {
	return r.scan(r.DB.QueryRowContext(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE email = ?`, email))
}

// FindByID returns the user with the id.
func (r SQLRepository) FindByID(ctx context.Context, id int64) (User, error) {
	return r.scan(r.DB.QueryRowContext(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE id = ?`, id))
}

func (r SQLRepository) scan(row *sql.Row) (User, error) {
	var u User
	var created string
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	t, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return User{}, err
	}
	u.CreatedAt = t
	return u, nil
}
