package todo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
)

var testSecret = []byte("transport-test-secret")

type apiClient struct {
	t   *testing.T
	srv *httptest.Server
}

func newAPI(t *testing.T) (*apiClient, SQLRepository) {
	t.Helper()
	repo := SQLRepository{DB: newTestDB(t)}
	eps := MakeEndpoints(NewService(repo, nil), authjwt.Verifier{Secret: testSecret})
	checks := map[string]func(context.Context) error{
		"sqlite": repo.DB.PingContext,
		"valkey": func(context.Context) error { return errors.New("down") },
	}
	srv := httptest.NewServer(NewHTTPHandler(eps, checks, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	return &apiClient{t: t, srv: srv}, repo
}

func token(t *testing.T, uid int64) string {
	t.Helper()
	tok, _, err := authjwt.Issuer{Secret: testSecret, TTL: time.Hour}.Issue(uid, "user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// do sends a request with an optional bearer token and decodes a JSON
// response body into out (if non-nil). It returns the status and the error
// code of an error body.
func (c *apiClient) do(method, path, tok, body string, out any) (int, string) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.srv.URL+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct{ Code string } `json:"error"`
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			c.t.Fatalf("%s %s: non-JSON error body %q", method, path, raw)
		}
		return resp.StatusCode, e.Error.Code
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	if resp.StatusCode == http.StatusNoContent && len(raw) != 0 {
		c.t.Errorf("%s %s: 204 with body %q", method, path, raw)
	}
	return resp.StatusCode, ""
}

func (c *apiClient) create(tok, title string) Todo {
	c.t.Helper()
	var td Todo
	if st, code := c.do("POST", "/v1/todos", tok, `{"title":"`+title+`"}`, &td); st != 201 {
		c.t.Fatalf("create %q: %d %s", title, st, code)
	}
	return td
}

func TestHTTPHappyPath(t *testing.T) {
	api, _ := newAPI(t)
	alice := token(t, 1)

	var td Todo
	if st, _ := api.do("POST", "/v1/todos", alice, `{"title":" Buy milk ","description":"2 litres","user_id":99}`, &td); st != 201 {
		t.Fatalf("create status %d", st)
	}
	if td.Title != "Buy milk" || td.UserID != 1 || td.Completed || td.CompletedAt != nil {
		t.Fatalf("created %+v", td)
	}

	var got Todo
	path := "/v1/todos/" + itoa(td.ID)
	if st, _ := api.do("GET", path, alice, "", &got); st != 200 || got.ID != td.ID {
		t.Fatalf("get: %d %+v", st, got)
	}

	var upd Todo
	if st, _ := api.do("PATCH", path, alice, `{"completed":true}`, &upd); st != 200 || !upd.Completed || upd.CompletedAt == nil {
		t.Fatalf("patch: %d %+v", st, upd)
	}

	var page Page
	if st, _ := api.do("GET", "/v1/todos?completed=true&q=MILK&sort=title&page=1&page_size=5", alice, "", &page); st != 200 {
		t.Fatalf("list status %d", st)
	}
	if page.Total != 1 || page.Page != 1 || page.PageSize != 5 || len(page.Items) != 1 {
		t.Fatalf("list %+v", page)
	}

	if st, _ := api.do("DELETE", path, alice, "", nil); st != 204 {
		t.Fatalf("delete status %d", st)
	}
	if st, code := api.do("GET", path, alice, "", nil); st != 404 || code != "not_found" {
		t.Fatalf("get after delete: %d %s", st, code)
	}
}

func TestHTTPEmptyListIsArray(t *testing.T) {
	api, _ := newAPI(t)
	var raw map[string]json.RawMessage
	if st, _ := api.do("GET", "/v1/todos", token(t, 1), "", &raw); st != 200 {
		t.Fatalf("status %d", st)
	}
	if string(raw["items"]) != "[]" || string(raw["page"]) != "1" || string(raw["page_size"]) != "20" || string(raw["total"]) != "0" {
		t.Errorf("body %v", raw)
	}
}

func TestHTTPUnauthorized(t *testing.T) {
	api, _ := newAPI(t)
	td := api.create(token(t, 1), "Mine")
	path := "/v1/todos/" + itoa(td.ID)

	expired, _, _ := authjwt.Issuer{Secret: testSecret, TTL: -time.Minute}.Issue(1, "a@example.com")
	wrongSecret, _, _ := authjwt.Issuer{Secret: []byte("other"), TTL: time.Hour}.Issue(1, "a@example.com")
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"sub": "1", "iss": authjwt.IssuerName, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(testSecret)
	tokens := map[string]string{
		"missing": "", "malformed": "not.a.jwt", "expired": expired, "wrong secret": wrongSecret, "alg HS512": hs512,
	}
	routes := []struct{ method, path, body string }{
		{"POST", "/v1/todos", `{"title":"x"}`},
		{"POST", "/v1/todos", `{"title":`}, // malformed body still gets 401 first
		{"GET", "/v1/todos", ""},
		{"GET", "/v1/todos?page=abc", ""},
		{"GET", path, ""},
		{"GET", "/v1/todos/abc", ""},
		{"PATCH", path, `{"title":"x"}`},
		{"DELETE", path, ""},
	}
	for name, tok := range tokens {
		for _, r := range routes {
			if st, code := api.do(r.method, r.path, tok, r.body, nil); st != 401 || code != "unauthorized" {
				t.Errorf("%s %s %s with %s token: %d %s, want 401 unauthorized", r.method, r.path, r.body, name, st, code)
			}
		}
	}
	// Wrong scheme.
	req, _ := http.NewRequest("GET", api.srv.URL+"/v1/todos", nil)
	req.Header.Set("Authorization", "Basic "+token(t, 1))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("Basic scheme: %d", resp.StatusCode)
	}
}

func TestHTTPValidation(t *testing.T) {
	api, _ := newAPI(t)
	alice := token(t, 1)
	td := api.create(alice, "Keep")
	path := "/v1/todos/" + itoa(td.ID)
	cases := []struct{ method, path, body string }{
		{"POST", "/v1/todos", `{"title":`},
		{"POST", "/v1/todos", `{"title":"   "}`},
		{"POST", "/v1/todos", `{}`},
		{"POST", "/v1/todos", `{"title":123}`},
		{"POST", "/v1/todos", `{"title":"` + strings.Repeat("a", 201) + `"}`},
		{"POST", "/v1/todos", `{"title":"t","description":"` + strings.Repeat("d", 2001) + `"}`},
		{"PATCH", path, `{"title":""}`},
		{"PATCH", path, `{"title":`},
		{"PATCH", path, `{}`},
		{"PATCH", path, `{"completed":"yes"}`},
		{"PATCH", "/v1/todos/abc", `{"title":"x"}`},
		{"GET", "/v1/todos/abc", ""},
		{"GET", "/v1/todos/1.5", ""},
		{"DELETE", "/v1/todos/abc", ""},
		{"GET", "/v1/todos?page=0", ""},
		{"GET", "/v1/todos?page=-1", ""},
		{"GET", "/v1/todos?page=abc", ""},
		{"GET", "/v1/todos?page_size=0", ""},
		{"GET", "/v1/todos?page_size=101", ""},
		{"GET", "/v1/todos?page_size=x", ""},
		{"GET", "/v1/todos?completed=maybe", ""},
		{"GET", "/v1/todos?completed=1", ""},
		{"GET", "/v1/todos?sort=priority", ""},
		{"GET", "/v1/todos?sort=id", ""},
		{"GET", "/v1/todos?sort=%2Btitle", ""},
		{"GET", "/v1/todos?sort=TITLE", ""},
	}
	for _, c := range cases {
		if st, code := api.do(c.method, c.path, alice, c.body, nil); st != 400 || code != "validation_failed" {
			t.Errorf("%s %s %.40s: %d %s, want 400 validation_failed", c.method, c.path, c.body, st, code)
		}
	}
	var got Todo
	api.do("GET", path, alice, "", &got)
	if got.Title != "Keep" {
		t.Errorf("todo changed by invalid requests: %+v", got)
	}
}

func TestHTTPCrossUserIsolation(t *testing.T) {
	api, repo := newAPI(t)
	alice, bob := token(t, 1), token(t, 2)
	bobs := api.create(bob, "Bob's secret")
	api.create(alice, "Alice's")
	path := "/v1/todos/" + itoa(bobs.ID)

	for _, r := range []struct{ method, body string }{{"GET", ""}, {"PATCH", `{"title":"hacked","completed":true}`}, {"DELETE", ""}} {
		st, code := api.do(r.method, path, alice, r.body, nil)
		if st != 404 || code != "not_found" {
			t.Errorf("alice %s bob's todo: %d %s, want 404 not_found", r.method, st, code)
		}
	}
	// Same response as for an id that never existed.
	if st, code := api.do("GET", "/v1/todos/999999", alice, "", nil); st != 404 || code != "not_found" {
		t.Errorf("missing id: %d %s", st, code)
	}

	got, err := repo.Get(context.Background(), 2, bobs.ID)
	if err != nil || got != bobs {
		t.Errorf("bob's todo changed: %+v %v", got, err)
	}

	var page Page
	api.do("GET", "/v1/todos", alice, "", &page)
	if page.Total != 1 || page.Items[0].Title != "Alice's" {
		t.Errorf("alice's list leaks: %+v", page)
	}
	api.do("GET", "/v1/todos?q=secret", alice, "", &page)
	if page.Total != 0 {
		t.Errorf("alice's search finds bob's todo: %+v", page)
	}
}

func TestHTTPHealthAndReady(t *testing.T) {
	api, repo := newAPI(t)
	var health map[string]string
	if st, _ := api.do("GET", "/healthz", "", "", &health); st != 200 || health["status"] != "ok" {
		t.Errorf("healthz: %d %v", st, health)
	}
	var ready struct {
		Status string
		Checks map[string]string
	}
	// Valkey down does not fail readiness.
	if st, _ := api.do("GET", "/readyz", "", "", &ready); st != 200 || ready.Checks["sqlite"] != "ok" || ready.Checks["valkey"] != "down" {
		t.Errorf("readyz: %d %+v", st, ready)
	}
	repo.DB.Close()
	resp, err := http.Get(api.srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 503 {
		t.Errorf("readyz with sqlite closed: %d, want 503", resp.StatusCode)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
