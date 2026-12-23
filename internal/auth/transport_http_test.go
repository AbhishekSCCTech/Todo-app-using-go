package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
)

// These tests exercise the full HTTP stack (decode → endpoint → auth middleware → service → encode)
// with in-memory stores. The real SQLite/Valkey path is covered by the godog e2e suite.

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	f := newFixture(t)
	mux := http.NewServeMux()
	RegisterRoutes(mux, MakeEndpoints(f.svc, authn.Middleware(f.verifier, f.tokens)), log.NewNopLogger())
	mux.Handle("/", httpx.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type resp struct {
	status int
	body   map[string]any
}

func call(t *testing.T, srv *httptest.Server, method, path, token, body string) resp {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	r := resp{status: res.StatusCode, body: map[string]any{}}
	_ = json.NewDecoder(res.Body).Decode(&r.body)
	return r
}

func errCode(r resp) string {
	e, _ := r.body["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func TestHTTPAuthFlow(t *testing.T) {
	srv := newServer(t)
	creds := `{"email":"kim@example.com","password":"Secret123!"}`

	r := call(t, srv, "POST", "/v1/auth/register", "", creds)
	if r.status != 201 || r.body["email"] != "kim@example.com" || r.body["password_hash"] != nil {
		t.Fatalf("register: %d %v", r.status, r.body)
	}

	r = call(t, srv, "POST", "/v1/auth/register", "", creds)
	if r.status != 409 || errCode(r) != "conflict" {
		t.Fatalf("duplicate register: %d %v", r.status, r.body)
	}

	r = call(t, srv, "POST", "/v1/auth/login", "", creds)
	if r.status != 200 || r.body["token_type"] != "Bearer" {
		t.Fatalf("login: %d %v", r.status, r.body)
	}
	access, refresh := r.body["access_token"].(string), r.body["refresh_token"].(string)

	r = call(t, srv, "GET", "/v1/auth/me", access, "")
	if r.status != 200 || r.body["email"] != "kim@example.com" {
		t.Fatalf("me: %d %v", r.status, r.body)
	}

	r = call(t, srv, "POST", "/v1/auth/logout", access, `{"refresh_token":"`+refresh+`"}`)
	if r.status != 204 {
		t.Fatalf("logout: %d %v", r.status, r.body)
	}

	r = call(t, srv, "GET", "/v1/auth/me", access, "")
	if r.status != 401 || errCode(r) != "unauthorized" {
		t.Fatalf("me after logout: %d %v", r.status, r.body)
	}

	r = call(t, srv, "POST", "/v1/auth/refresh", "", `{"refresh_token":"`+refresh+`"}`)
	if r.status != 401 {
		t.Fatalf("refresh after logout: %d %v", r.status, r.body)
	}
}

func TestHTTPErrors(t *testing.T) {
	srv := newServer(t)
	cases := []struct {
		name, method, path, token, body string
		status                          int
		code                            string
	}{
		{"malformed JSON", "POST", "/v1/auth/register", "", `{"email":`, 400, "bad_request"},
		{"invalid email", "POST", "/v1/auth/register", "", `{"email":"x","password":"Secret123!"}`, 422, "validation_failed"},
		{"me without token", "GET", "/v1/auth/me", "", "", 401, "unauthorized"},
		{"me with garbage token", "GET", "/v1/auth/me", "not.a.jwt", "", 401, "unauthorized"},
		{"logout without token", "POST", "/v1/auth/logout", "", "", 401, "unauthorized"},
		{"unknown route", "GET", "/v1/nope", "", "", 404, "not_found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := call(t, srv, c.method, c.path, c.token, c.body)
			if r.status != c.status || errCode(r) != c.code {
				t.Fatalf("got %d %q, want %d %q (%v)", r.status, errCode(r), c.status, c.code, r.body)
			}
		})
	}
}

func TestHTTPLogoutWithEmptyBody(t *testing.T) {
	srv := newServer(t)
	call(t, srv, "POST", "/v1/auth/register", "", `{"email":"lee@example.com","password":"Secret123!"}`)
	r := call(t, srv, "POST", "/v1/auth/login", "", `{"email":"lee@example.com","password":"Secret123!"}`)
	r = call(t, srv, "POST", "/v1/auth/logout", r.body["access_token"].(string), "")
	if r.status != 204 {
		t.Fatalf("logout with empty body: %d %v", r.status, r.body)
	}
}
