// Package auth is the auth service: registration, login, token refresh, logout and profile.
// Business rules live here; HTTP is in transport_http.go and storage in store.go.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
)

const (
	RefreshTTL      = 7 * 24 * time.Hour
	MaxFailedLogins = 5
	FailWindow      = 15 * time.Minute

	minPasswordBytes = 8
	maxPasswordBytes = 72 // bcrypt ignores anything after 72 bytes
	maxEmailLength   = 254
)

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

type Service interface {
	Register(ctx context.Context, email, password string) (User, error)
	Login(ctx context.Context, email, password string) (Tokens, error)
	Refresh(ctx context.Context, refreshToken string) (Tokens, error)
	Logout(ctx context.Context, caller authn.Claims, refreshToken string) error
	Me(ctx context.Context, userID string) (User, error)
}

type service struct {
	users      UserRepository
	tokens     TokenStore
	signer     *authn.Signer
	bcryptCost int
	dummyHash  []byte // compared against when the email is unknown, so timing doesn't reveal it
}

func NewService(users UserRepository, tokens TokenStore, signer *authn.Signer, bcryptCost int) (Service, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("timing-equaliser"), bcryptCost)
	if err != nil {
		return nil, err
	}
	return &service{users: users, tokens: tokens, signer: signer, bcryptCost: bcryptCost, dummyHash: dummy}, nil
}

func normaliseEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func validateCredentials(email, password string) error {
	addr, err := mail.ParseAddress(email)
	if email == "" || len(email) > maxEmailLength || err != nil || addr.Address != email {
		return apperr.New(apperr.Validation, "email must be a valid address")
	}
	if len(password) < minPasswordBytes || len(password) > maxPasswordBytes {
		return apperr.New(apperr.Validation, "password must be 8 to 72 characters")
	}
	return nil
}

func (s *service) Register(ctx context.Context, email, password string) (User, error) {
	email = normaliseEmail(email)
	if err := validateCredentials(email, password); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return User{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return User{}, err
	}
	u := User{ID: id.String(), Email: email, CreatedAt: sqlitex.Now()}
	if err := s.users.Create(ctx, u, string(hash)); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *service) Login(ctx context.Context, email, password string) (Tokens, error) {
	email = normaliseEmail(email)
	fails, err := s.tokens.FailedLogins(ctx, email)
	if err != nil {
		return Tokens{}, apperr.Wrap(apperr.Unavailable, "login temporarily unavailable", err)
	}
	if fails >= MaxFailedLogins {
		return Tokens{}, apperr.New(apperr.TooManyRequests, "too many failed login attempts, try again later")
	}

	u, hash, err := s.users.ByEmail(ctx, email)
	found := err == nil
	if err != nil && !apperr.Is(err, apperr.NotFound) {
		return Tokens{}, err
	}
	if !found {
		hash = string(s.dummyHash)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || !found {
		if err := s.tokens.RecordFailedLogin(ctx, email, FailWindow); err != nil {
			return Tokens{}, apperr.Wrap(apperr.Unavailable, "login temporarily unavailable", err)
		}
		return Tokens{}, apperr.New(apperr.Unauthorized, "invalid email or password")
	}

	if err := s.tokens.ResetFailedLogins(ctx, email); err != nil {
		return Tokens{}, apperr.Wrap(apperr.Unavailable, "login temporarily unavailable", err)
	}
	return s.issue(ctx, u.ID)
}

func (s *service) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if refreshToken == "" {
		return Tokens{}, apperr.New(apperr.Unauthorized, "invalid refresh token")
	}
	userID, err := s.tokens.ConsumeRefresh(ctx, refreshToken)
	if err != nil {
		return Tokens{}, apperr.Wrap(apperr.Unavailable, "refresh temporarily unavailable", err)
	}
	if userID == "" {
		return Tokens{}, apperr.New(apperr.Unauthorized, "invalid refresh token")
	}
	return s.issue(ctx, userID)
}

func (s *service) Logout(ctx context.Context, caller authn.Claims, refreshToken string) error {
	if err := s.tokens.DenyAccess(ctx, caller.JTI, time.Until(caller.ExpiresAt)); err != nil {
		return apperr.Wrap(apperr.Unavailable, "logout temporarily unavailable", err)
	}
	if refreshToken != "" {
		if err := s.tokens.RevokeRefresh(ctx, refreshToken, caller.UserID); err != nil {
			return apperr.Wrap(apperr.Unavailable, "logout temporarily unavailable", err)
		}
	}
	return nil
}

func (s *service) Me(ctx context.Context, userID string) (User, error) {
	return s.users.ByID(ctx, userID)
}

func (s *service) issue(ctx context.Context, userID string) (Tokens, error) {
	access, _, err := s.signer.Sign(userID)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := newRefreshToken()
	if err != nil {
		return Tokens{}, err
	}
	if err := s.tokens.SaveRefresh(ctx, refresh, userID, RefreshTTL); err != nil {
		return Tokens{}, apperr.Wrap(apperr.Unavailable, "token store unavailable", err)
	}
	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.signer.TTL().Seconds()),
	}, nil
}

func newRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
