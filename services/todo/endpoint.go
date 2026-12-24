package todo

import (
	"context"
	"net/http"

	"github.com/go-kit/kit/endpoint"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// Endpoints holds the todo service endpoints. Every one requires a valid
// token; the owner is always the token's user.
type Endpoints struct {
	Create endpoint.Endpoint
	List   endpoint.Endpoint
	Get    endpoint.Endpoint
	Update endpoint.Endpoint
	Delete endpoint.Endpoint
}

type createRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type idRequest struct {
	ID int64
}

type updateRequest struct {
	ID int64
	Patch
}

type createResponse struct {
	Todo
}

func (createResponse) StatusCode() int { return http.StatusCreated }

type deleteResponse struct{}

func (deleteResponse) StatusCode() int { return http.StatusNoContent }

// invalidRequest carries a decoding error past authentication, so that a
// request without a valid token gets 401 even when it is also malformed.
type invalidRequest struct {
	err error
}

func rejectInvalid(next endpoint.Endpoint) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		if r, ok := request.(invalidRequest); ok {
			return nil, r.err
		}
		return next(ctx, request)
	}
}

func callerID(ctx context.Context) (int64, error) {
	c, ok := authjwt.ClaimsFrom(ctx)
	if !ok {
		return 0, httpx.ErrUnauthorized
	}
	return c.UserID, nil
}

// MakeEndpoints builds the endpoints, each wrapped as
// authjwt.Middleware(rejectInvalid(endpoint)).
func MakeEndpoints(s Service, v authjwt.Verifier) Endpoints {
	wrap := func(e endpoint.Endpoint) endpoint.Endpoint {
		return authjwt.Middleware(v)(rejectInvalid(e))
	}
	return Endpoints{
		Create: wrap(func(ctx context.Context, request any) (any, error) {
			uid, err := callerID(ctx)
			if err != nil {
				return nil, err
			}
			req := request.(createRequest)
			t, err := s.Create(ctx, uid, req.Title, req.Description)
			if err != nil {
				return nil, err
			}
			return createResponse{t}, nil
		}),
		List: wrap(func(ctx context.Context, request any) (any, error) {
			uid, err := callerID(ctx)
			if err != nil {
				return nil, err
			}
			return s.List(ctx, uid, request.(ListQuery))
		}),
		Get: wrap(func(ctx context.Context, request any) (any, error) {
			uid, err := callerID(ctx)
			if err != nil {
				return nil, err
			}
			return s.Get(ctx, uid, request.(idRequest).ID)
		}),
		Update: wrap(func(ctx context.Context, request any) (any, error) {
			uid, err := callerID(ctx)
			if err != nil {
				return nil, err
			}
			req := request.(updateRequest)
			return s.Update(ctx, uid, req.ID, req.Patch)
		}),
		Delete: wrap(func(ctx context.Context, request any) (any, error) {
			uid, err := callerID(ctx)
			if err != nil {
				return nil, err
			}
			if err := s.Delete(ctx, uid, request.(idRequest).ID); err != nil {
				return nil, err
			}
			return deleteResponse{}, nil
		}),
	}
}
