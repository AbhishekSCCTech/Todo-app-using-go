package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	db := newTestDB(t)
	svc := NewService(SQLRepository{DB: db}, authjwt.Issuer{Secret: testSecret, TTL: time.Hour})
	h := NewHTTPHandler(MakeEndpoints(svc, authjwt.Verifier{Secret: testSecret}), db.PingContext,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url, token, body string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return resp.StatusCode, out
}

func errCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestHTTPRegister(t *testing.T) {
	srv := newTestServer(t)
	url := srv.URL + "/v1/auth/register"

	status, body := do(t, "POST", url, "", `{"email":"a@example.com","password":"password123"}`)
	if status != http.StatusCreated || body["email"] != "a@example.com" || body["id"] == nil || body["created_at"] == nil {
		t.Fatalf("register: %d %v", status, body)
	}
	if _, err := time.Parse(time.RFC3339Nano, body["created_at"].(string)); err != nil {
		t.Fatalf("created_at not RFC 3339 (nano): %v", err)
	}
	if _, ok := body["password_hash"]; ok {
		t.Fatal("response leaks password_hash")
	}

	for _, tc := range []struct{ name, body string }{
		{"bad email", `{"email":"nope","password":"password123"}`},
		{"short password", `{"email":"b@example.com","password":"short"}`},
		{"malformed json", `{"email":`},
	} {
		status, body = do(t, "POST", url, "", tc.body)
		if status != http.StatusBadRequest || errCode(body) != "validation_failed" {
			t.Fatalf("%s: %d %v", tc.name, status, body)
		}
	}

	status, body = do(t, "POST", url, "", `{"email":"A@EXAMPLE.com","password":"password123"}`)
	if status != http.StatusConflict || errCode(body) != "email_taken" {
		t.Fatalf("duplicate: %d %v", status, body)
	}
}

func TestHTTPLoginAndMe(t *testing.T) {
	srv := newTestServer(t)
	do(t, "POST", srv.URL+"/v1/auth/register", "", `{"email":"a@example.com","password":"password123"}`)

	status, body := do(t, "POST", srv.URL+"/v1/auth/login", "", `{"email":"a@example.com","password":"password123"}`)
	if status != http.StatusOK || body["token_type"] != "Bearer" || body["expires_in"] != float64(3600) {
		t.Fatalf("login: %d %v", status, body)
	}
	token, _ := body["access_token"].(string)
	if token == "" {
		t.Fatal("no access_token")
	}

	for _, creds := range []string{
		`{"email":"a@example.com","password":"wrong-password"}`,
		`{"email":"nobody@example.com","password":"password123"}`,
	} {
		status, body = do(t, "POST", srv.URL+"/v1/auth/login", "", creds)
		if status != http.StatusUnauthorized || errCode(body) != "invalid_credentials" {
			t.Fatalf("bad login: %d %v", status, body)
		}
	}

	status, body = do(t, "GET", srv.URL+"/v1/auth/me", token, "")
	if status != http.StatusOK || body["email"] != "a@example.com" || body["id"] == nil || body["created_at"] == nil {
		t.Fatalf("me: %d %v", status, body)
	}
	status, body = do(t, "GET", srv.URL+"/v1/auth/validate", token, "")
	if status != http.StatusOK || body["email"] != "a@example.com" || body["user_id"] == nil {
		t.Fatalf("validate: %d %v", status, body)
	}

	expired, _, err := authjwt.Issuer{Secret: testSecret, TTL: -time.Minute}.Issue(1, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	wrongSig, _, err := authjwt.Issuer{Secret: []byte("other"), TTL: time.Hour}.Issue(1, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{"missing": "", "malformed": "abc.def", "expired": expired, "wrong signature": wrongSig} {
		for _, path := range []string{"/v1/auth/me", "/v1/auth/validate"} {
			status, body = do(t, "GET", srv.URL+path, tok, "")
			if status != http.StatusUnauthorized || errCode(body) != "unauthorized" {
				t.Fatalf("%s token on %s: %d %v", name, path, status, body)
			}
		}
	}
}

// BUG-1-1: a body with data after the JSON object is malformed (AC-003, D-017 Q-04).
func TestHTTPTrailingDataRejected(t *testing.T) {
	srv := newTestServer(t)
	creds := `{"email":"a@example.com","password":"password123"}`
	for _, path := range []string{"/v1/auth/register", "/v1/auth/login"} {
		for _, suffix := range []string{" garbage", `{"a":1}`, "}"} {
			status, body := do(t, "POST", srv.URL+path, "", creds+suffix)
			if status != http.StatusBadRequest || errCode(body) != "validation_failed" {
				t.Fatalf("%s with suffix %q: %d %v", path, suffix, status, body)
			}
		}
	}
	// Nothing was registered, and trailing whitespace is still accepted.
	if status, body := do(t, "POST", srv.URL+"/v1/auth/register", "", creds+"\n  "); status != http.StatusCreated {
		t.Fatalf("register with trailing whitespace: %d %v", status, body)
	}
}

// BUG-1-3: unknown routes and wrong methods use the JSON error shape (BR-22).
func TestHTTPUnknownRouteAndMethod(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{"/", "/v1/nope", "/v1/auth/register/", "/v1/todos"} {
		status, body := do(t, "GET", srv.URL+path, "", "")
		if status != http.StatusNotFound || errCode(body) != "not_found" {
			t.Fatalf("GET %s: %d %v", path, status, body)
		}
	}

	for _, tc := range []struct{ method, path, allow string }{
		{"GET", "/v1/auth/register", "POST"},
		{"PUT", "/v1/auth/login", "POST"},
		{"POST", "/v1/auth/me", "GET, HEAD"},
		{"DELETE", "/v1/auth/validate", "GET, HEAD"},
		{"POST", "/healthz", "GET, HEAD"},
		{"PATCH", "/readyz", "GET, HEAD"},
	} {
		req, err := http.NewRequest(tc.method, srv.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("%s %s: decode body: %v", tc.method, tc.path, err)
		}
		if resp.StatusCode != http.StatusMethodNotAllowed || errCode(body) != "method_not_allowed" ||
			resp.Header.Get("Allow") != tc.allow || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("%s %s: %d allow=%q %v", tc.method, tc.path, resp.StatusCode, resp.Header.Get("Allow"), body)
		}
	}
}

func TestHTTPHealthAndReady(t *testing.T) {
	srv := newTestServer(t)
	if status, body := do(t, "GET", srv.URL+"/healthz", "", ""); status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("healthz: %d %v", status, body)
	}
	if status, body := do(t, "GET", srv.URL+"/readyz", "", ""); status != http.StatusOK || body["status"] != "ready" {
		t.Fatalf("readyz: %d %v", status, body)
	}

	down := NewHTTPHandler(Endpoints{}, func(context.Context) error { return errors.New("down") }, slog.Default())
	rec := httptest.NewRecorder()
	down.ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with sqlite down: %d", rec.Code)
	}
}
