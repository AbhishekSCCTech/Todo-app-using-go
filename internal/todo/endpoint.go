package todo

import (
	"context"
	"net/http"

	"github.com/go-kit/kit/endpoint"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
)

type Endpoints struct {
	Create, List, Get, Update, Delete, Complete, Reopen, Tags endpoint.Endpoint
}

// MakeEndpoints wires each Service method to an endpoint; every endpoint requires a valid token.
func MakeEndpoints(s Service, requireAuth endpoint.Middleware) Endpoints {
	return Endpoints{
		Create:   requireAuth(makeCreateEndpoint(s)),
		List:     requireAuth(makeListEndpoint(s)),
		Get:      requireAuth(makeGetEndpoint(s)),
		Update:   requireAuth(makeUpdateEndpoint(s)),
		Delete:   requireAuth(makeDeleteEndpoint(s)),
		Complete: requireAuth(makeStatusEndpoint(s.Complete)),
		Reopen:   requireAuth(makeStatusEndpoint(s.Reopen)),
		Tags:     requireAuth(makeTagsEndpoint(s)),
	}
}

type idRequest struct{ ID string }

type updateRequest struct {
	ID    string
	Input UpdateInput
}

// createdTodo makes go-kit's JSON encoder answer 201.
type createdTodo struct{ Todo }

func (createdTodo) StatusCode() int { return http.StatusCreated }

type noContent struct{}

func (noContent) StatusCode() int { return http.StatusNoContent }

func userID(ctx context.Context) string { return authn.ClaimsFrom(ctx).UserID }

func makeCreateEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		t, err := s.Create(ctx, userID(ctx), request.(CreateInput))
		if err != nil {
			return nil, err
		}
		return createdTodo{t}, nil
	}
}

func makeListEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		return s.List(ctx, userID(ctx), request.(ListParams))
	}
}

func makeGetEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		return s.Get(ctx, userID(ctx), request.(idRequest).ID)
	}
}

func makeUpdateEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(updateRequest)
		return s.Update(ctx, userID(ctx), req.ID, req.Input)
	}
}

func makeDeleteEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		if err := s.Delete(ctx, userID(ctx), request.(idRequest).ID); err != nil {
			return nil, err
		}
		return noContent{}, nil
	}
}

func makeStatusEndpoint(change func(ctx context.Context, userID, id string) (Todo, error)) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		return change(ctx, userID(ctx), request.(idRequest).ID)
	}
}

func makeTagsEndpoint(s Service) endpoint.Endpoint {
	return func(ctx context.Context, _ any) (any, error) {
		return s.Tags(ctx, userID(ctx))
	}
}
