package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) (code, msg string) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body.Error.Code, body.Error.Message
}

func TestEncodeError(t *testing.T) {
	cases := []struct {
		err       error
		status    int
		code, msg string
	}{
		{Validation("title is required"), 400, "validation_failed", "title is required"},
		{ErrUnauthorized, 401, "unauthorized", "missing or invalid token"},
		{NotFound("todo not found"), 404, "not_found", "todo not found"},
		{Conflict("email_taken", "email already registered"), 409, "email_taken", "email already registered"},
		{errors.New("db exploded: secret detail"), 500, "internal_error", "internal server error"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		EncodeError(context.Background(), tc.err, rec)
		if rec.Code != tc.status {
			t.Errorf("%v: status = %d, want %d", tc.err, rec.Code, tc.status)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("content-type = %q", ct)
		}
		code, msg := decodeError(t, rec)
		if code != tc.code || msg != tc.msg {
			t.Errorf("%v: body = %s/%s, want %s/%s", tc.err, code, msg, tc.code, tc.msg)
		}
	}
}

type created struct {
	ID int `json:"id"`
}

func (created) StatusCode() int { return http.StatusCreated }

type noContent struct{}

func (noContent) StatusCode() int { return http.StatusNoContent }

func TestEncodeJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := EncodeJSON(context.Background(), rec, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || rec.Body.String() != "{\"a\":1}\n" {
		t.Errorf("plain: %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	EncodeJSON(context.Background(), rec, created{ID: 5})
	if rec.Code != 201 || rec.Body.String() != "{\"id\":5}\n" {
		t.Errorf("created: %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	EncodeJSON(context.Background(), rec, noContent{})
	if rec.Code != 204 || rec.Body.Len() != 0 {
		t.Errorf("no content: %d %q", rec.Code, rec.Body.String())
	}
}

func TestCORS(t *testing.T) {
	h := CORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/v1/todos", nil))
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/todos", nil))
	if rec.Code != http.StatusTeapot || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("get: %d %v", rec.Code, rec.Header())
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	Health()(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 || rec.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Errorf("health: %d %q", rec.Code, rec.Body.String())
	}
}

func TestReady(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }

	cases := map[string]struct {
		checks map[string]func(context.Context) error
		status int
		want   map[string]string
	}{
		"all ok":        {map[string]func(context.Context) error{"sqlite": ok, "valkey": ok}, 200, map[string]string{"sqlite": "ok", "valkey": "ok"}},
		"optional down": {map[string]func(context.Context) error{"sqlite": ok, "valkey": down}, 200, map[string]string{"sqlite": "ok", "valkey": "down"}},
		"required down": {map[string]func(context.Context) error{"sqlite": down, "valkey": ok}, 503, map[string]string{"sqlite": "down", "valkey": "ok"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Ready(tc.checks, "sqlite")(rec, httptest.NewRequest("GET", "/readyz", nil))
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
			var body struct {
				Status string            `json:"status"`
				Checks map[string]string `json:"checks"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			wantStatus := "ready"
			if tc.status == 503 {
				wantStatus = "not_ready"
			}
			if body.Status != wantStatus {
				t.Errorf("status field = %q, want %q", body.Status, wantStatus)
			}
			for k, v := range tc.want {
				if body.Checks[k] != v {
					t.Errorf("checks[%s] = %q, want %q", k, body.Checks[k], v)
				}
			}
		})
	}
}
