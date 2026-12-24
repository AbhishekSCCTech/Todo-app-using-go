package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

var testSecret = []byte("test-secret")

func newTestService(t *testing.T) (Service, SQLRepository) {
	t.Helper()
	repo := SQLRepository{DB: newTestDB(t)}
	return NewService(repo, authjwt.Issuer{Secret: testSecret, TTL: time.Hour}), repo
}

func wantAPIError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var e *httpx.Error
	if !errors.As(err, &e) || e.Status != status || e.Code != code {
		t.Fatalf("want %d %s, got %v", status, code, err)
	}
}

func TestRegisterValidation(t *testing.T) {
	svc, _ := newTestService(t)
	cases := []struct {
		name, email, password string
	}{
		{"empty email", "", "password123"},
		{"no at sign", "not-an-email", "password123"},
		{"display name", "Bob <bob@example.com>", "password123"},
		{"angle brackets", "<bob@example.com>", "password123"},
		{"password too short", "bob@example.com", "1234567"},
		{"password too long", "bob@example.com", strings.Repeat("a", 73)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Register(context.Background(), tc.email, tc.password)
			wantAPIError(t, err, http.StatusBadRequest, "validation_failed")
		})
	}
}

func TestRegisterBoundaryPasswordsAndNormalization(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "min@example.com", "12345678"); err != nil {
		t.Fatalf("8-byte password: %v", err)
	}
	if _, err := svc.Register(ctx, "max@example.com", strings.Repeat("a", 72)); err != nil {
		t.Fatalf("72-byte password: %v", err)
	}
	u, err := svc.Register(ctx, "  Mixed@Example.COM ", "password123")
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "mixed@example.com" {
		t.Fatalf("email not normalized: %q", u.Email)
	}
}

func TestRegisterStoresBcryptHash(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "a@example.com", "password123"); err != nil {
		t.Fatal(err)
	}
	u, err := repo.FindByEmail(ctx, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash == "password123" || !strings.HasPrefix(u.PasswordHash, "$2") {
		t.Fatalf("stored password is not a bcrypt hash: %q", u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("password123")) != nil {
		t.Fatal("hash does not match the password")
	}
}

func TestRegisterDuplicateEmailCaseInsensitive(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "a@example.com", "password123"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Register(ctx, "A@Example.com", "password456")
	wantAPIError(t, err, http.StatusConflict, "email_taken")
}

func TestLogin(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	u, err := svc.Register(ctx, "a@example.com", "password123")
	if err != nil {
		t.Fatal(err)
	}

	tok, err := svc.Login(ctx, "A@example.com", "password123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if tok.ExpiresIn != 3600 {
		t.Fatalf("expires_in = %d", tok.ExpiresIn)
	}
	c, err := authjwt.Verifier{Secret: testSecret}.Verify(tok.AccessToken)
	if err != nil || c.UserID != u.ID || c.Email != "a@example.com" {
		t.Fatalf("token claims %+v %v", c, err)
	}

	_, errWrong := svc.Login(ctx, "a@example.com", "wrong-password")
	wantAPIError(t, errWrong, http.StatusUnauthorized, "invalid_credentials")
	_, errUnknown := svc.Login(ctx, "nobody@example.com", "password123")
	wantAPIError(t, errUnknown, http.StatusUnauthorized, "invalid_credentials")
	if errWrong.Error() != errUnknown.Error() {
		t.Fatalf("messages differ: %q vs %q", errWrong, errUnknown)
	}
}

func TestMe(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	u, err := svc.Register(ctx, "a@example.com", "password123")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Me(ctx, u.ID)
	if err != nil || got.Email != "a@example.com" {
		t.Fatalf("me: %+v %v", got, err)
	}
	_, err = svc.Me(ctx, u.ID+100)
	wantAPIError(t, err, http.StatusUnauthorized, "unauthorized")
}
