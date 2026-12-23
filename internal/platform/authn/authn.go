// Package authn issues and verifies the RS256 access tokens shared by both services.
// The auth service signs with the private key; every service verifies with the public key,
// so the todo service never has to call auth at request time.
package authn

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-kit/kit/endpoint"
	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
)

const Issuer = "todo-auth"

// Claims is what a verified access token tells us about the caller.
type Claims struct {
	UserID    string
	JTI       string
	ExpiresAt time.Time
}

type Signer struct {
	key *rsa.PrivateKey
	ttl time.Duration
}

func NewSigner(privatePEM []byte, ttl time.Duration) (*Signer, error) {
	key, err := jwt.ParseRSAPrivateKeyFromPEM(privatePEM)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	return &Signer{key: key, ttl: ttl}, nil
}

func (s *Signer) TTL() time.Duration { return s.ttl }

func (s *Signer) Sign(userID string) (string, Claims, error) {
	now := time.Now()
	c := Claims{UserID: userID, JTI: uuid.NewString(), ExpiresAt: now.Add(s.ttl)}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    Issuer,
		Subject:   c.UserID,
		ID:        c.JTI,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(c.ExpiresAt),
	})
	signed, err := tok.SignedString(s.key)
	return signed, c, err
}

type Verifier struct {
	key *rsa.PublicKey
}

func NewVerifier(publicPEM []byte) (*Verifier, error) {
	key, err := jwt.ParseRSAPublicKeyFromPEM(publicPEM)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	return &Verifier{key: key}, nil
}

func (v *Verifier) Verify(token string) (Claims, error) {
	var rc jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &rc,
		func(*jwt.Token) (any, error) { return v.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || rc.Subject == "" || rc.ID == "" {
		return Claims{}, apperr.New(apperr.Unauthorized, "invalid or expired token")
	}
	return Claims{UserID: rc.Subject, JTI: rc.ID, ExpiresAt: rc.ExpiresAt.Time}, nil
}

// Denylist answers whether a token id was revoked by logout.
type Denylist interface {
	IsDenied(ctx context.Context, jti string) (bool, error)
}

type ctxKey int

const (
	tokenKey ctxKey = iota
	claimsKey
)

// TokenToContext is a go-kit ServerBefore func that moves the bearer token into the context.
func TokenToContext() httptransport.RequestFunc {
	return func(ctx context.Context, r *http.Request) context.Context {
		h := r.Header.Get("Authorization")
		if tok, ok := strings.CutPrefix(h, "Bearer "); ok && tok != "" {
			return context.WithValue(ctx, tokenKey, tok)
		}
		return ctx
	}
}

// Middleware rejects requests without a valid, non-revoked token and puts the Claims in the context.
func Middleware(v *Verifier, d Denylist) endpoint.Middleware {
	return func(next endpoint.Endpoint) endpoint.Endpoint {
		return func(ctx context.Context, req any) (any, error) {
			tok, _ := ctx.Value(tokenKey).(string)
			if tok == "" {
				return nil, apperr.New(apperr.Unauthorized, "missing bearer token")
			}
			c, err := v.Verify(tok)
			if err != nil {
				return nil, err
			}
			denied, err := d.IsDenied(ctx, c.JTI)
			if err != nil {
				return nil, apperr.Wrap(apperr.Unavailable, "token check unavailable", err)
			}
			if denied {
				return nil, apperr.New(apperr.Unauthorized, "token has been revoked")
			}
			return next(context.WithValue(ctx, claimsKey, c), req)
		}
	}
}

// ClaimsFrom returns the caller's claims. Only valid behind Middleware.
func ClaimsFrom(ctx context.Context) Claims {
	c, _ := ctx.Value(claimsKey).(Claims)
	return c
}
