package authjwt

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

var secret = []byte("test-secret")

func TestIssueVerifyRoundtrip(t *testing.T) {
	tok, exp, err := Issuer{Secret: secret, TTL: time.Hour}.Issue(42, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if exp != 3600 {
		t.Errorf("expiresIn = %d, want 3600", exp)
	}
	c, err := Verifier{Secret: secret}.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if c != (Claims{UserID: 42, Email: "a@example.com"}) {
		t.Errorf("claims = %+v", c)
	}
}

func sign(t *testing.T, m jwt.SigningMethod, key any, c jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(m, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyRejects(t *testing.T) {
	now := time.Now()
	valid := func() jwt.MapClaims {
		return jwt.MapClaims{"sub": "1", "email": "a@example.com", "iss": IssuerName,
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}
	}
	good := sign(t, jwt.SigningMethodHS256, secret, valid())

	expired := valid()
	expired["exp"] = now.Add(-time.Minute).Unix()
	wrongIss := valid()
	wrongIss["iss"] = "someone-else"
	noExp := valid()
	delete(noExp, "exp")
	badSub := valid()
	badSub["sub"] = "abc"

	parts := strings.Split(good, ".")
	tampered := parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2]))

	cases := map[string]string{
		"empty":        "",
		"malformed":    "not.a.jwt",
		"tampered sig": tampered,
		"wrong secret": sign(t, jwt.SigningMethodHS256, []byte("other"), valid()),
		"alg none":     sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid()),
		"alg HS512":    sign(t, jwt.SigningMethodHS512, secret, valid()),
		"expired":      sign(t, jwt.SigningMethodHS256, secret, expired),
		"wrong iss":    sign(t, jwt.SigningMethodHS256, secret, wrongIss),
		"no exp":       sign(t, jwt.SigningMethodHS256, secret, noExp),
		"bad sub":      sign(t, jwt.SigningMethodHS256, secret, badSub),
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := (Verifier{Secret: secret}).Verify(tok); err != httpx.ErrUnauthorized {
				t.Errorf("err = %v, want ErrUnauthorized", err)
			}
		})
	}
}

func TestHTTPToContextAndMiddleware(t *testing.T) {
	tok, _, err := Issuer{Secret: secret, TTL: time.Hour}.Issue(7, "b@example.com")
	if err != nil {
		t.Fatal(err)
	}
	ep := Middleware(Verifier{Secret: secret})(func(ctx context.Context, _ any) (any, error) {
		c, ok := ClaimsFrom(ctx)
		if !ok {
			t.Error("claims missing from context")
		}
		return c, nil
	})

	cases := map[string]struct {
		header  string
		wantErr bool
	}{
		"valid":        {"Bearer " + tok, false},
		"lowercase":    {"bearer " + tok, false},
		"missing":      {"", true},
		"wrong scheme": {"Basic " + tok, true},
		"garbage":      {"Bearer garbage", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if tc.header != "" {
				r.Header.Set("Authorization", tc.header)
			}
			ctx := HTTPToContext()(context.Background(), r)
			resp, err := ep(ctx, nil)
			if tc.wantErr {
				if err != httpx.ErrUnauthorized {
					t.Errorf("err = %v, want ErrUnauthorized", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c := resp.(Claims); c.UserID != 7 || c.Email != "b@example.com" {
				t.Errorf("claims = %+v", c)
			}
		})
	}
}
