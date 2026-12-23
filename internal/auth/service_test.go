package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
)

var ctx = context.Background()

const pw = "Secret123!"

func wantKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	if !apperr.Is(err, kind) {
		t.Fatalf("want error kind %d, got %v", kind, err)
	}
}

// US-A1
func TestRegister(t *testing.T) {
	t.Run("AC1 valid details create a user", func(t *testing.T) {
		f := newFixture(t)
		u, err := f.svc.Register(ctx, "alice@example.com", pw)
		if err != nil {
			t.Fatal(err)
		}
		if u.ID == "" || u.Email != "alice@example.com" || u.CreatedAt.IsZero() {
			t.Fatalf("unexpected user %+v", u)
		}
	})

	t.Run("AC2 email is trimmed and lower-cased", func(t *testing.T) {
		f := newFixture(t)
		u, err := f.svc.Register(ctx, "  Alice@Example.COM ", pw)
		if err != nil {
			t.Fatal(err)
		}
		if u.Email != "alice@example.com" {
			t.Fatalf("email = %q", u.Email)
		}
		_, err = f.svc.Register(ctx, "alice@example.com", pw)
		wantKind(t, err, apperr.Conflict)
	})

	t.Run("AC3 duplicate email is a conflict", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.svc.Register(ctx, "bob@example.com", pw); err != nil {
			t.Fatal(err)
		}
		_, err := f.svc.Register(ctx, "bob@example.com", "Other1234")
		wantKind(t, err, apperr.Conflict)
	})

	t.Run("AC4 invalid input", func(t *testing.T) {
		cases := map[string]struct{ email, password string }{
			"not an email":       {"not-an-email", pw},
			"empty email":        {"", pw},
			"display-name form":  {"Alice <alice@example.com>", pw},
			"password too short": {"a@example.com", "short"},
			"password 73 bytes":  {"a@example.com", strings.Repeat("a", 73)},
		}
		f := newFixture(t)
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				_, err := f.svc.Register(ctx, c.email, c.password)
				wantKind(t, err, apperr.Validation)
			})
		}
	})

	t.Run("AC4 boundary: 8 and 72 byte passwords are accepted", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.svc.Register(ctx, "eight@example.com", strings.Repeat("a", 8)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Register(ctx, "seventytwo@example.com", strings.Repeat("a", 72)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("AC5 password is stored as a bcrypt hash", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.svc.Register(ctx, "carol@example.com", pw); err != nil {
			t.Fatal(err)
		}
		_, hash, _ := f.users.ByEmail(ctx, "carol@example.com")
		if hash == pw || !strings.HasPrefix(hash, "$2") {
			t.Fatalf("password not hashed: %q", hash)
		}
	})
}

// US-A2
func TestLogin(t *testing.T) {
	f := newFixture(t)
	u, _ := f.svc.Register(ctx, "dave@example.com", pw)

	t.Run("AC1 correct credentials return tokens", func(t *testing.T) {
		tok, err := f.svc.Login(ctx, "DAVE@example.com", pw)
		if err != nil {
			t.Fatal(err)
		}
		if tok.AccessToken == "" || tok.RefreshToken == "" || tok.TokenType != "Bearer" || tok.ExpiresIn != 900 {
			t.Fatalf("unexpected tokens %+v", tok)
		}
	})

	t.Run("AC2 wrong password and unknown email look the same", func(t *testing.T) {
		_, err1 := f.svc.Login(ctx, "dave@example.com", "WrongPass1")
		_, err2 := f.svc.Login(ctx, "nobody@example.com", "WrongPass1")
		wantKind(t, err1, apperr.Unauthorized)
		wantKind(t, err2, apperr.Unauthorized)
		if err1.Error() != err2.Error() {
			t.Fatalf("messages differ: %q vs %q", err1, err2)
		}
	})

	t.Run("AC3 access token carries the user id and a jti", func(t *testing.T) {
		tok, err := f.svc.Login(ctx, "dave@example.com", pw)
		if err != nil {
			t.Fatal(err)
		}
		c, err := f.verifier.Verify(tok.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		if c.UserID != u.ID || c.JTI == "" {
			t.Fatalf("claims %+v", c)
		}
		if d := time.Until(c.ExpiresAt); d < 14*time.Minute || d > 15*time.Minute {
			t.Fatalf("expiry in %v, want ~15m", d)
		}
	})
}

// US-A3
func TestLoginRateLimit(t *testing.T) {
	t.Run("AC1 the 6th attempt after 5 failures is blocked, even with the right password", func(t *testing.T) {
		f := newFixture(t)
		_, _ = f.svc.Register(ctx, "erin@example.com", pw)
		for i := 0; i < MaxFailedLogins; i++ {
			_, err := f.svc.Login(ctx, "erin@example.com", "WrongPass1")
			wantKind(t, err, apperr.Unauthorized)
		}
		_, err := f.svc.Login(ctx, "erin@example.com", pw)
		wantKind(t, err, apperr.TooManyRequests)
	})

	t.Run("AC1 unknown emails are counted too", func(t *testing.T) {
		f := newFixture(t)
		for i := 0; i < MaxFailedLogins; i++ {
			_, _ = f.svc.Login(ctx, "ghost@example.com", "WrongPass1")
		}
		_, err := f.svc.Login(ctx, "ghost@example.com", "WrongPass1")
		wantKind(t, err, apperr.TooManyRequests)
	})

	t.Run("AC3 a successful login resets the counter", func(t *testing.T) {
		f := newFixture(t)
		_, _ = f.svc.Register(ctx, "frank@example.com", pw)
		for i := 0; i < MaxFailedLogins-1; i++ {
			_, _ = f.svc.Login(ctx, "frank@example.com", "WrongPass1")
		}
		if _, err := f.svc.Login(ctx, "frank@example.com", pw); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < MaxFailedLogins-1; i++ {
			_, _ = f.svc.Login(ctx, "frank@example.com", "WrongPass1")
		}
		if _, err := f.svc.Login(ctx, "frank@example.com", pw); err != nil {
			t.Fatalf("want success after reset, got %v", err)
		}
	})
}

// US-A4
func TestRefresh(t *testing.T) {
	f := newFixture(t)
	_, _ = f.svc.Register(ctx, "gina@example.com", pw)
	first, _ := f.svc.Login(ctx, "gina@example.com", pw)

	t.Run("AC1 valid refresh token returns a new pair", func(t *testing.T) {
		next, err := f.svc.Refresh(ctx, first.RefreshToken)
		if err != nil {
			t.Fatal(err)
		}
		if next.AccessToken == "" || next.RefreshToken == first.RefreshToken {
			t.Fatalf("refresh token not rotated: %+v", next)
		}
	})

	t.Run("AC2 a used refresh token is rejected", func(t *testing.T) {
		_, err := f.svc.Refresh(ctx, first.RefreshToken)
		wantKind(t, err, apperr.Unauthorized)
	})

	t.Run("AC3 unknown or empty token is rejected", func(t *testing.T) {
		_, err := f.svc.Refresh(ctx, "does-not-exist")
		wantKind(t, err, apperr.Unauthorized)
		_, err = f.svc.Refresh(ctx, "")
		wantKind(t, err, apperr.Unauthorized)
	})
}

// US-A5
func TestLogout(t *testing.T) {
	f := newFixture(t)
	_, _ = f.svc.Register(ctx, "hank@example.com", pw)
	tok, _ := f.svc.Login(ctx, "hank@example.com", pw)
	claims, err := f.verifier.Verify(tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.svc.Logout(ctx, claims, tok.RefreshToken); err != nil {
		t.Fatal(err)
	}

	t.Run("AC2 access token is denylisted", func(t *testing.T) {
		if denied, _ := f.tokens.IsDenied(ctx, claims.JTI); !denied {
			t.Fatal("jti not denylisted")
		}
	})

	t.Run("AC3 refresh token is revoked", func(t *testing.T) {
		_, err := f.svc.Refresh(ctx, tok.RefreshToken)
		wantKind(t, err, apperr.Unauthorized)
	})

	t.Run("someone else's refresh token is left alone", func(t *testing.T) {
		_, _ = f.svc.Register(ctx, "ivy@example.com", pw)
		ivy, _ := f.svc.Login(ctx, "ivy@example.com", pw)
		hank2, _ := f.svc.Login(ctx, "hank@example.com", pw)
		c2, _ := f.verifier.Verify(hank2.AccessToken)
		if err := f.svc.Logout(ctx, c2, ivy.RefreshToken); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Refresh(ctx, ivy.RefreshToken); err != nil {
			t.Fatalf("ivy's token was revoked by hank: %v", err)
		}
	})
}

// US-A6
func TestMe(t *testing.T) {
	f := newFixture(t)
	u, _ := f.svc.Register(ctx, "jill@example.com", pw)
	got, err := f.svc.Me(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != u {
		t.Fatalf("got %+v want %+v", got, u)
	}
}
