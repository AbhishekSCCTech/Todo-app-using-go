package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	kithttp "github.com/go-kit/kit/transport/http"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// NewHTTPHandler routes the auth API, /healthz and /readyz. dbPing is the
// required "sqlite" readiness check. Internal errors are logged to log.
func NewHTTPHandler(eps Endpoints, dbPing func(context.Context) error, log *slog.Logger) http.Handler {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(httpx.EncodeError),
		kithttp.ServerErrorHandler(errorLogger{log}),
		kithttp.ServerBefore(authjwt.HTTPToContext()),
	}
	routes := []struct {
		method, path string
		h            http.Handler
	}{
		{"POST", "/v1/auth/register", kithttp.NewServer(eps.Register, decodeCredentials, httpx.EncodeJSON, opts...)},
		{"POST", "/v1/auth/login", kithttp.NewServer(eps.Login, decodeCredentials, httpx.EncodeJSON, opts...)},
		{"GET", "/v1/auth/me", kithttp.NewServer(eps.Me, kithttp.NopRequestDecoder, httpx.EncodeJSON, opts...)},
		{"GET", "/v1/auth/validate", kithttp.NewServer(eps.Validate, kithttp.NopRequestDecoder, httpx.EncodeJSON, opts...)},
		{"GET", "/healthz", httpx.Health()},
		{"GET", "/readyz", httpx.Ready(map[string]func(context.Context) error{"sqlite": dbPing}, "sqlite")},
	}
	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.method+" "+rt.path, rt.h)
		// Any other method on a known path: JSON 405 (the method pattern above is more specific).
		mux.Handle(rt.path, methodNotAllowed(rt.method))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.EncodeError(r.Context(), httpx.NotFound("route not found"), w)
	})
	return mux
}

// methodNotAllowed answers 405 method_not_allowed with the Allow header.
func methodNotAllowed(method string) http.HandlerFunc {
	allow := method
	if method == http.MethodGet {
		allow = "GET, HEAD"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		httpx.EncodeError(r.Context(), &httpx.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "method not allowed"}, w)
	}
}

// decodeCredentials requires the body to be exactly one JSON object.
func decodeCredentials(_ context.Context, r *http.Request) (any, error) {
	var req credentialsRequest
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, httpx.Validation("malformed JSON body")
	}
	return req, nil
}

// errorLogger logs errors that are not API errors (they become 500s).
type errorLogger struct{ log *slog.Logger }

func (l errorLogger) Handle(ctx context.Context, err error) {
	if _, ok := err.(*httpx.Error); !ok {
		l.log.ErrorContext(ctx, "request failed", "err", err)
	}
}

// LogRequests logs method, path, status and duration of every request.
func LogRequests(log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(sw, r)
		log.Info("http request", "method", r.Method, "path", r.URL.Path,
			"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
