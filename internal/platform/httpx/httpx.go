// Package httpx holds the HTTP helpers shared by both services:
// JSON decoding, the error encoder, health checks, API docs and the server runner.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
)

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

var kindToHTTP = map[apperr.Kind]struct {
	status int
	code   string
}{
	apperr.BadRequest:      {http.StatusBadRequest, "bad_request"},
	apperr.Validation:      {http.StatusUnprocessableEntity, "validation_failed"},
	apperr.Unauthorized:    {http.StatusUnauthorized, "unauthorized"},
	apperr.NotFound:        {http.StatusNotFound, "not_found"},
	apperr.Conflict:        {http.StatusConflict, "conflict"},
	apperr.TooManyRequests: {http.StatusTooManyRequests, "too_many_requests"},
	apperr.Unavailable:     {http.StatusServiceUnavailable, "unavailable"},
}

// EncodeError is the go-kit ErrorEncoder for both services.
// Errors that are not *apperr.Error become 500 without leaking details.
func EncodeError(_ context.Context, err error, w http.ResponseWriter) {
	status, code, msg := http.StatusInternalServerError, "internal", "internal server error"
	var ae *apperr.Error
	if errors.As(err, &ae) {
		m := kindToHTTP[ae.Kind]
		status, code, msg = m.status, m.code, ae.Message
	}
	WriteError(w, status, code, msg)
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, message
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(b)
}

// DecodeJSON decodes the request body into v. An empty body is allowed when
// allowEmpty is true; malformed JSON is a BadRequest.
func DecodeJSON(r *http.Request, v any, allowEmpty bool) error {
	err := json.NewDecoder(r.Body).Decode(v)
	if errors.Is(err, io.EOF) && allowEmpty {
		return nil
	}
	if err != nil {
		return apperr.Wrap(apperr.BadRequest, "malformed JSON body", err)
	}
	return nil
}

// NotFoundHandler answers unknown routes with the standard error body.
func NotFoundHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
	})
}

// Check is a named readiness dependency (database, valkey).
type Check struct {
	Name string
	Fn   func(context.Context) error
}

// Liveness always answers 200 while the process runs.
func Liveness() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
	})
}

// Readiness answers 200 only when every check passes, otherwise 503.
func Readiness(checks ...Check) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		result := map[string]string{}
		status := http.StatusOK
		for _, c := range checks {
			if err := c.Fn(ctx); err != nil {
				result[c.Name] = err.Error()
				status = http.StatusServiceUnavailable
				continue
			}
			result[c.Name] = "ok"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(result)
	})
}

// Serve runs the HTTP server until ctx is cancelled, then shuts down gracefully.
func Serve(ctx context.Context, addr string, h http.Handler, logger log.Logger) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 1)
	go func() {
		_ = logger.Log("msg", "listening", "addr", addr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		_ = logger.Log("msg", "shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
