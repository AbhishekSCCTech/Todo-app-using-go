package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/go-kit/kit/endpoint"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// Endpoints holds the auth service endpoints.
type Endpoints struct {
	Register endpoint.Endpoint
	Login    endpoint.Endpoint
	Me       endpoint.Endpoint
	Validate endpoint.Endpoint
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	CreatedAt string `json:"created_at"`
}

type registerResponse struct {
	userResponse
}

func (registerResponse) StatusCode() int { return http.StatusCreated }

type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

type validateResponse struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
}

func toUserResponse(u User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt.UTC().Format(time.RFC3339Nano)}
}

// MakeEndpoints builds the endpoints; Me and Validate require a valid token.
func MakeEndpoints(s Service, v authjwt.Verifier) Endpoints {
	protect := authjwt.Middleware(v)
	return Endpoints{
		Register: func(ctx context.Context, request any) (any, error) {
			req := request.(credentialsRequest)
			u, err := s.Register(ctx, req.Email, req.Password)
			if err != nil {
				return nil, err
			}
			return registerResponse{toUserResponse(u)}, nil
		},
		Login: func(ctx context.Context, request any) (any, error) {
			req := request.(credentialsRequest)
			t, err := s.Login(ctx, req.Email, req.Password)
			if err != nil {
				return nil, err
			}
			return loginResponse{AccessToken: t.AccessToken, TokenType: "Bearer", ExpiresIn: t.ExpiresIn}, nil
		},
		Me: protect(func(ctx context.Context, _ any) (any, error) {
			c, ok := authjwt.ClaimsFrom(ctx)
			if !ok {
				return nil, httpx.ErrUnauthorized
			}
			u, err := s.Me(ctx, c.UserID)
			if err != nil {
				return nil, err
			}
			return toUserResponse(u), nil
		}),
		Validate: protect(func(ctx context.Context, _ any) (any, error) {
			c, ok := authjwt.ClaimsFrom(ctx)
			if !ok {
				return nil, httpx.ErrUnauthorized
			}
			return validateResponse{UserID: c.UserID, Email: c.Email}, nil
		}),
	}
}
