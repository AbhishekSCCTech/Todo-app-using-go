// Package httpx holds the HTTP helpers shared by the services: the error
// type and encoders, CORS, and health/readiness handlers.
package httpx

import (
	"context"
	"encoding/json"
	"net/http"
)

// Error is an API error with an HTTP status and a stable code.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ErrUnauthorized is returned for a missing or invalid token.
var ErrUnauthorized = &Error{http.StatusUnauthorized, "unauthorized", "missing or invalid token"}

// Validation returns a 400 validation_failed error.
func Validation(msg string) *Error {
	return &Error{http.StatusBadRequest, "validation_failed", msg}
}

// NotFound returns a 404 not_found error.
func NotFound(msg string) *Error {
	return &Error{http.StatusNotFound, "not_found", msg}
}

// Conflict returns a 409 error with the given code.
func Conflict(code, msg string) *Error {
	return &Error{http.StatusConflict, code, msg}
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// EncodeError is a kithttp.ErrorEncoder. An *Error is written with its own
// status; any other error becomes 500 internal_error with a generic message.
func EncodeError(_ context.Context, err error, w http.ResponseWriter) {
	e, ok := err.(*Error)
	if !ok {
		e = &Error{http.StatusInternalServerError, "internal_error", "internal server error"}
	}
	var body errorBody
	body.Error.Code = e.Code
	body.Error.Message = e.Message
	writeJSON(w, e.Status, body)
}

// EncodeJSON writes resp as JSON. If resp has a StatusCode() int method that
// status is used (default 200); a 204 writes no body.
func EncodeJSON(_ context.Context, w http.ResponseWriter, resp any) error {
	status := http.StatusOK
	if sc, ok := resp.(interface{ StatusCode() int }); ok {
		status = sc.StatusCode()
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return nil
	}
	return writeJSON(w, status, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

// CORS allows any origin to call h with Authorization and Content-Type
// headers, and answers preflight OPTIONS requests.
func CORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// Health always answers 200 {"status":"ok"}.
func Health() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// Ready runs every check and reports each as "ok" or "down". It answers 503
// when a check named in required fails, otherwise 200.
func Ready(checks map[string]func(context.Context) error, required ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		results := make(map[string]string, len(checks))
		for name, check := range checks {
			results[name] = "ok"
			if err := check(r.Context()); err != nil {
				results[name] = "down"
			}
		}
		status, state := http.StatusOK, "ready"
		for _, name := range required {
			if results[name] != "ok" {
				status, state = http.StatusServiceUnavailable, "not_ready"
			}
		}
		writeJSON(w, status, map[string]any{"status": state, "checks": results})
	}
}
