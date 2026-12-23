package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
)

// UserRepository persists users. Create returns a Conflict error for a duplicate email;
// lookups return a NotFound error when there is no such user.
type UserRepository interface {
	Create(ctx context.Context, u User, passwordHash string) error
	ByEmail(ctx context.Context, email string) (User, string, error)
	ByID(ctx context.Context, id string) (User, error)
}

// TokenStore holds the short-lived security state: refresh tokens, the access-token
// denylist and the failed-login counters.
type TokenStore interface {
	SaveRefresh(ctx context.Context, token, userID string, ttl time.Duration) error
	// ConsumeRefresh atomically removes the token and returns its user id ("" if unknown).
	ConsumeRefresh(ctx context.Context, token string) (string, error)
	// RevokeRefresh removes the token only if it belongs to userID.
	RevokeRefresh(ctx context.Context, token, userID string) error
	DenyAccess(ctx context.Context, jti string, ttl time.Duration) error
	FailedLogins(ctx context.Context, email string) (int64, error)
	RecordFailedLogin(ctx context.Context, email string, window time.Duration) error
	ResetFailedLogins(ctx context.Context, email string) error
}

// ---------- SQLite users ----------

type sqliteUsers struct{ db *sql.DB }

func NewSQLiteUsers(db *sql.DB) UserRepository { return &sqliteUsers{db: db} }

func (r *sqliteUsers) Create(ctx context.Context, u User, passwordHash string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		u.ID, u.Email, passwordHash, sqlitex.FormatTime(u.CreatedAt))
	if sqlitex.IsUniqueViolation(err) {
		return apperr.New(apperr.Conflict, "email is already registered")
	}
	return err
}

func (r *sqliteUsers) ByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash, created string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Email, &hash, &created)
	if err != nil {
		return User{}, "", notFound(err)
	}
	u.CreatedAt, err = sqlitex.ParseTime(created)
	return u, hash, err
}

func (r *sqliteUsers) ByID(ctx context.Context, id string) (User, error) {
	var u User
	var created string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, created_at FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Email, &created)
	if err != nil {
		return User{}, notFound(err)
	}
	u.CreatedAt, err = sqlitex.ParseTime(created)
	return u, err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.NotFound, "user not found")
	}
	return err
}

// ---------- Valkey tokens ----------

type valkeyTokens struct {
	c    valkey.Client
	deny *authn.ValkeyDenylist
}

func NewValkeyTokens(c valkey.Client) TokenStore {
	return &valkeyTokens{c: c, deny: authn.NewValkeyDenylist(c)}
}

// Refresh tokens are stored by their SHA-256, so a Valkey dump can't be replayed as tokens.
func refreshKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "refresh:" + hex.EncodeToString(sum[:])
}

func failKey(email string) string { return "loginfail:" + email }

func (t *valkeyTokens) SaveRefresh(ctx context.Context, token, userID string, ttl time.Duration) error {
	return t.c.Do(ctx, t.c.B().Set().Key(refreshKey(token)).Value(userID).Ex(ttl).Build()).Error()
}

func (t *valkeyTokens) ConsumeRefresh(ctx context.Context, token string) (string, error) {
	userID, err := t.c.Do(ctx, t.c.B().Getdel().Key(refreshKey(token)).Build()).ToString()
	if valkey.IsValkeyNil(err) {
		return "", nil
	}
	return userID, err
}

func (t *valkeyTokens) RevokeRefresh(ctx context.Context, token, userID string) error {
	key := refreshKey(token)
	owner, err := t.c.Do(ctx, t.c.B().Get().Key(key).Build()).ToString()
	if valkey.IsValkeyNil(err) || (err == nil && owner != userID) {
		return nil
	}
	if err != nil {
		return err
	}
	return t.c.Do(ctx, t.c.B().Del().Key(key).Build()).Error()
}

func (t *valkeyTokens) DenyAccess(ctx context.Context, jti string, ttl time.Duration) error {
	return t.deny.Deny(ctx, jti, ttl)
}

func (t *valkeyTokens) FailedLogins(ctx context.Context, email string) (int64, error) {
	n, err := t.c.Do(ctx, t.c.B().Get().Key(failKey(email)).Build()).AsInt64()
	if valkey.IsValkeyNil(err) {
		return 0, nil
	}
	return n, err
}

// RecordFailedLogin increments the counter; the window starts at the first failure.
func (t *valkeyTokens) RecordFailedLogin(ctx context.Context, email string, window time.Duration) error {
	n, err := t.c.Do(ctx, t.c.B().Incr().Key(failKey(email)).Build()).AsInt64()
	if err != nil || n != 1 {
		return err
	}
	return t.c.Do(ctx, t.c.B().Expire().Key(failKey(email)).Seconds(int64(window.Seconds())).Build()).Error()
}

func (t *valkeyTokens) ResetFailedLogins(ctx context.Context, email string) error {
	return t.c.Do(ctx, t.c.B().Del().Key(failKey(email)).Build()).Error()
}
