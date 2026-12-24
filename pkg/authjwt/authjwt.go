// Package authjwt issues and verifies the platform's HS256 access tokens and
// provides the Go-Kit plumbing that protects endpoints with them.
package authjwt

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-kit/kit/endpoint"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/golang-jwt/jwt/v5"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// IssuerName is the "iss" claim of every token.
const IssuerName = "todo-platform-auth"

// Claims is the authenticated identity carried by a token.
type Claims struct {
	UserID int64
	Email  string
}

type tokenClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// Issuer signs access tokens.
type Issuer struct {
	Secret []byte
	TTL    time.Duration
}

// Issue returns a signed token for the user and its lifetime in seconds.
func (i Issuer) Issue(userID int64, email string) (token string, expiresIn int, err error) {
	now := time.Now()
	c := tokenClaims{
		Email: email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    IssuerName,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(i.TTL)),
		},
	}
	token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(i.Secret)
	if err != nil {
		return "", 0, err
	}
	return token, int(i.TTL.Seconds()), nil
}

// Verifier checks access tokens.
type Verifier struct {
	Secret []byte
}

// Verify parses token and returns its claims. Any invalid token (bad
// signature, alg other than HS256, expired, missing exp, wrong iss, bad sub)
// yields httpx.ErrUnauthorized.
func (v Verifier) Verify(token string) (Claims, error) {
	var c tokenClaims
	_, err := jwt.ParseWithClaims(token, &c,
		func(*jwt.Token) (any, error) { return v.Secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(IssuerName),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Claims{}, httpx.ErrUnauthorized
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return Claims{}, httpx.ErrUnauthorized
	}
	return Claims{UserID: id, Email: c.Email}, nil
}

type ctxKey int

const (
	tokenKey ctxKey = iota
	claimsKey
)

// HTTPToContext copies the bearer token of the Authorization header into the
// request context, for use by Middleware.
func HTTPToContext() kithttp.RequestFunc {
	return func(ctx context.Context, r *http.Request) context.Context {
		h := r.Header.Get("Authorization")
		const prefix = "bearer "
		if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
			return ctx
		}
		return context.WithValue(ctx, tokenKey, strings.TrimSpace(h[len(prefix):]))
	}
}

// Middleware verifies the token placed in the context by HTTPToContext and
// stores its Claims in the context; otherwise it returns httpx.ErrUnauthorized.
func Middleware(v Verifier) endpoint.Middleware {
	return func(next endpoint.Endpoint) endpoint.Endpoint {
		return func(ctx context.Context, request any) (any, error) {
			token, _ := ctx.Value(tokenKey).(string)
			if token == "" {
				return nil, httpx.ErrUnauthorized
			}
			c, err := v.Verify(token)
			if err != nil {
				return nil, err
			}
			return next(context.WithValue(ctx, claimsKey, c), request)
		}
	}
}

// ClaimsFrom returns the Claims stored by Middleware.
func ClaimsFrom(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsKey).(Claims)
	return c, ok
}
