package auth

import (
	"context"
	"net/http"

	"github.com/go-kit/kit/endpoint"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
)

type Endpoints struct {
	Register endpoint.Endpoint
	Login    endpoint.Endpoint
	Refresh  endpoint.Endpoint
	Logout   endpoint.Endpoint
	Me       endpoint.Endpoint
}

// MakeEndpoints wires each Service method to an endpoint. requireAuth guards Logout and Me.
func MakeEndpoints(s Service, requireAuth endpoint.Middleware) Endpoints {
	return Endpoints{
		Register: makeRegisterEndpoint(s),
		Login:    makeLoginEndpoint(s),
		Refresh:  makeRefreshEndpoint(s),
		Logout:   requireAuth(makeLogoutEndpoint(s)),
		Me:       requireAuth(makeMeEndpoint(s)),
	}
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// createdUser makes go-kit's JSON encoder answer 201.
type createdUser struct{ User }

func (createdUser) StatusCode() int { return http.StatusCreated }

type noContent struct{}

func (noContent) StatusCode() int { return http.StatusNoContent }

func makeRegisterEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(credentialsRequest)
		u, err := s.Register(ctx, req.Email, req.Password)
		if err != nil {
			return nil, err
		}
		return createdUser{u}, nil
	}
}

func makeLoginEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(credentialsRequest)
		return s.Login(ctx, req.Email, req.Password)
	}
}

func makeRefreshEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		return s.Refresh(ctx, request.(refreshRequest).RefreshToken)
	}
}

func makeLogoutEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		if err := s.Logout(ctx, authn.ClaimsFrom(ctx), request.(refreshRequest).RefreshToken); err != nil {
			return nil, err
		}
		return noContent{}, nil
	}
}

func makeMeEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, _ any) (any, error) {
		return s.Me(ctx, authn.ClaimsFrom(ctx).UserID)
	}
}
