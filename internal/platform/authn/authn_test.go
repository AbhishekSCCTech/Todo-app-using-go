package authn

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
)

func newKey(t *testing.T) (*rsa.PrivateKey, []byte, []byte) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	return k,
		pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}),
		pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})
}

func TestSignAndVerify(t *testing.T) {
	key, priv, pub := newKey(t)
	_, _, otherPub := newKey(t)
	signer, _ := NewSigner(priv, 15*time.Minute)
	verifier, _ := NewVerifier(pub)

	tok, claims, err := signer.Sign("user-1")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("valid token round-trips", func(t *testing.T) {
		got, err := verifier.Verify(tok)
		if err != nil {
			t.Fatal(err)
		}
		if got.UserID != "user-1" || got.JTI != claims.JTI {
			t.Fatalf("got %+v", got)
		}
	})

	sign := func(method jwt.SigningMethod, k any, rc jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(method, rc).SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	valid := jwt.RegisteredClaims{Issuer: Issuer, Subject: "u", ID: "j", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}

	rejected := map[string]string{
		"garbage": "not.a.jwt",
		"expired beyond leeway": sign(jwt.SigningMethodRS256, key, jwt.RegisteredClaims{
			Issuer: Issuer, Subject: "u", ID: "j", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))}),
		"wrong issuer": sign(jwt.SigningMethodRS256, key, jwt.RegisteredClaims{
			Issuer: "someone-else", Subject: "u", ID: "j", ExpiresAt: valid.ExpiresAt}),
		"no expiry":     sign(jwt.SigningMethodRS256, key, jwt.RegisteredClaims{Issuer: Issuer, Subject: "u", ID: "j"}),
		"HS256 forgery": sign(jwt.SigningMethodHS256, pub, valid), // classic alg-confusion attack
		"none alg":      sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid),
	}
	for name, tok := range rejected {
		t.Run("rejects "+name, func(t *testing.T) {
			if _, err := verifier.Verify(tok); !apperr.Is(err, apperr.Unauthorized) {
				t.Fatalf("want Unauthorized, got %v", err)
			}
		})
	}

	t.Run("rejects a token signed by another key", func(t *testing.T) {
		other, _ := NewVerifier(otherPub)
		if _, err := other.Verify(tok); !apperr.Is(err, apperr.Unauthorized) {
			t.Fatalf("want Unauthorized, got %v", err)
		}
	})
}

type fakeDenylist map[string]bool

func (f fakeDenylist) IsDenied(_ context.Context, jti string) (bool, error) { return f[jti], nil }

func TestMiddleware(t *testing.T) {
	_, priv, pub := newKey(t)
	signer, _ := NewSigner(priv, time.Minute)
	verifier, _ := NewVerifier(pub)
	tok, claims, _ := signer.Sign("user-9")

	next := func(ctx context.Context, _ any) (any, error) { return ClaimsFrom(ctx), nil }
	withToken := func(tok string) context.Context { return context.WithValue(context.Background(), tokenKey, tok) }

	t.Run("passes claims to the endpoint", func(t *testing.T) {
		got, err := Middleware(verifier, fakeDenylist{})(next)(withToken(tok), nil)
		if err != nil || got.(Claims).UserID != "user-9" {
			t.Fatalf("got %v %v", got, err)
		}
	})
	t.Run("missing token", func(t *testing.T) {
		_, err := Middleware(verifier, fakeDenylist{})(next)(context.Background(), nil)
		if !apperr.Is(err, apperr.Unauthorized) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("revoked token", func(t *testing.T) {
		_, err := Middleware(verifier, fakeDenylist{claims.JTI: true})(next)(withToken(tok), nil)
		if !apperr.Is(err, apperr.Unauthorized) {
			t.Fatalf("got %v", err)
		}
	})
}
