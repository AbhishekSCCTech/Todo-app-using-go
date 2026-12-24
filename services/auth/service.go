// Package auth implements the auth service: registration, login and token
// introspection, as a Go-Kit service.
package auth

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

var errInvalidCredentials = &httpx.Error{
	Status:  http.StatusUnauthorized,
	Code:    "invalid_credentials",
	Message: "invalid email or password",
}

// Token is an issued access token.
type Token struct {
	AccessToken string
	ExpiresIn   int
}

// Service is the auth business logic.
type Service interface {
	Register(ctx context.Context, email, password string) (User, error)
	Login(ctx context.Context, email, password string) (Token, error)
	Me(ctx context.Context, userID int64) (User, error)
}

type service struct {
	repo      Repository
	issuer    authjwt.Issuer
	dummyHash []byte
}

// NewService returns the auth service.
func NewService(repo Repository, issuer authjwt.Issuer) Service {
	// Compared against on unknown emails so both login failures cost a bcrypt check.
	dummy, err := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return &service{repo: repo, issuer: issuer, dummyHash: dummy}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validate(email, password string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return httpx.Validation("email is invalid")
	}
	if len(password) < 8 || len(password) > 72 {
		return httpx.Validation("password must be 8 to 72 bytes")
	}
	return nil
}

func (s *service) Register(ctx context.Context, email, password string) (User, error) {
	email = normalizeEmail(email)
	if err := validate(email, password); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	u, err := s.repo.CreateUser(ctx, email, string(hash), time.Now().UTC())
	if errors.Is(err, ErrEmailTaken) {
		return User{}, httpx.Conflict("email_taken", "email is already registered")
	}
	return u, err
}

func (s *service) Login(ctx context.Context, email, password string) (Token, error) {
	u, err := s.repo.FindByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, ErrUserNotFound) {
		bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return Token{}, errInvalidCredentials
	}
	if err != nil {
		return Token{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return Token{}, errInvalidCredentials
	}
	tok, exp, err := s.issuer.Issue(u.ID, u.Email)
	if err != nil {
		return Token{}, err
	}
	return Token{AccessToken: tok, ExpiresIn: exp}, nil
}

func (s *service) Me(ctx context.Context, userID int64) (User, error) {
	u, err := s.repo.FindByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return User{}, httpx.ErrUnauthorized
	}
	return u, err
}
