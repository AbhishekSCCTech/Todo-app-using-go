package auth

import (
	"context"
	"net/http"

	"github.com/go-kit/kit/transport"
	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
)

// RegisterRoutes mounts the auth API on mux.
func RegisterRoutes(mux *http.ServeMux, e Endpoints, logger log.Logger) {
	opts := []httptransport.ServerOption{
		httptransport.ServerBefore(authn.TokenToContext()),
		httptransport.ServerErrorEncoder(httpx.EncodeError),
		httptransport.ServerErrorHandler(transport.NewLogErrorHandler(logger)),
	}
	mux.Handle("POST /v1/auth/register", httptransport.NewServer(e.Register, decodeCredentials, httptransport.EncodeJSONResponse, opts...))
	mux.Handle("POST /v1/auth/login", httptransport.NewServer(e.Login, decodeCredentials, httptransport.EncodeJSONResponse, opts...))
	mux.Handle("POST /v1/auth/refresh", httptransport.NewServer(e.Refresh, decodeRefresh(false), httptransport.EncodeJSONResponse, opts...))
	mux.Handle("POST /v1/auth/logout", httptransport.NewServer(e.Logout, decodeRefresh(true), httptransport.EncodeJSONResponse, opts...))
	mux.Handle("GET /v1/auth/me", httptransport.NewServer(e.Me, decodeNothing, httptransport.EncodeJSONResponse, opts...))
}

func decodeCredentials(_ context.Context, r *http.Request) (any, error) {
	var req credentialsRequest
	return req, httpx.DecodeJSON(r, &req, false)
}

// decodeRefresh reads {"refresh_token": "..."}; logout allows an empty body.
func decodeRefresh(allowEmpty bool) httptransport.DecodeRequestFunc {
	return func(_ context.Context, r *http.Request) (any, error) {
		var req refreshRequest
		return req, httpx.DecodeJSON(r, &req, allowEmpty)
	}
}

func decodeNothing(context.Context, *http.Request) (any, error) { return nil, nil }
