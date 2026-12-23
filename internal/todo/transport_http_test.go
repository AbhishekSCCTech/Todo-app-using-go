package todo

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
)

type denySet map[string]bool

func (d denySet) IsDenied(_ context.Context, jti string) (bool, error) { return d[jti], nil }

type httpEnv struct {
	srv    *httptest.Server
	signer *authn.Signer
	deny   denySet
}

// newHTTPEnv runs the full todo HTTP stack on real SQLite with a test key pair.
func newHTTPEnv(t *testing.T) httpEnv {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	signer, _ := authn.NewSigner(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}), time.Minute)
	verifier, _ := authn.NewVerifier(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))

	deny := denySet{}
	mux := http.NewServeMux()
	RegisterRoutes(mux, MakeEndpoints(newService(t), authn.Middleware(verifier, deny)), log.NewNopLogger())
	mux.Handle("/", httpx.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return httpEnv{srv: srv, signer: signer, deny: deny}
}

func (e httpEnv) token(t *testing.T, user string) (string, authn.Claims) {
	t.Helper()
	tok, c, err := e.signer.Sign(user)
	if err != nil {
		t.Fatal(err)
	}
	return tok, c
}

type resp struct {
	status int
	body   map[string]any
	list   []any
}

func (e httpEnv) call(t *testing.T, method, path, token, body string) resp {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	r := resp{status: res.StatusCode}
	var raw json.RawMessage
	_ = json.NewDecoder(res.Body).Decode(&raw)
	if len(raw) > 0 && raw[0] == '[' {
		_ = json.Unmarshal(raw, &r.list)
	} else {
		_ = json.Unmarshal(raw, &r.body)
	}
	return r
}

func errCode(r resp) string {
	e, _ := r.body["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func TestHTTPTodoFlow(t *testing.T) {
	e := newHTTPEnv(t)
	tok, _ := e.token(t, alice)

	r := e.call(t, "POST", "/v1/todos", tok, `{"title":"Buy milk","priority":"high","due_date":"2027-01-15T18:00:00Z","tags":["Home"]}`)
	if r.status != 201 || r.body["status"] != "pending" || r.body["due_date"] != "2027-01-15T18:00:00Z" || r.body["completed_at"] != nil {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	id := r.body["id"].(string)

	r = e.call(t, "PATCH", "/v1/todos/"+id, tok, `{"due_date":null,"tags":[]}`)
	if r.status != 200 || r.body["due_date"] != nil || len(r.body["tags"].([]any)) != 0 || r.body["title"] != "Buy milk" {
		t.Fatalf("patch clear: %d %v", r.status, r.body)
	}

	r = e.call(t, "POST", "/v1/todos/"+id+"/complete", tok, "")
	if r.status != 200 || r.body["status"] != "completed" || r.body["completed_at"] == nil {
		t.Fatalf("complete: %d %v", r.status, r.body)
	}

	r = e.call(t, "GET", "/v1/todos?status=completed", tok, "")
	if r.status != 200 || r.body["total"] != float64(1) {
		t.Fatalf("list: %d %v", r.status, r.body)
	}

	r = e.call(t, "GET", "/v1/tags", tok, "")
	if r.status != 200 || r.list == nil || len(r.list) != 0 {
		t.Fatalf("tags must be an empty JSON array: %d %v %v", r.status, r.list, r.body)
	}

	r = e.call(t, "DELETE", "/v1/todos/"+id, tok, "")
	if r.status != 204 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	r = e.call(t, "GET", "/v1/todos/"+id, tok, "")
	if r.status != 404 || errCode(r) != "not_found" {
		t.Fatalf("get after delete: %d %v", r.status, r.body)
	}
}

func TestHTTPTodoErrors(t *testing.T) {
	e := newHTTPEnv(t)
	tok, claims := e.token(t, alice)
	revoked, revokedClaims := e.token(t, alice)
	e.deny[revokedClaims.JTI] = true
	_ = claims

	created := e.call(t, "POST", "/v1/todos", tok, `{"title":"x"}`)
	id := created.body["id"].(string)

	cases := []struct {
		name, method, path, token, body string
		status                          int
		code                            string
	}{
		{"malformed JSON", "POST", "/v1/todos", tok, `{"title":`, 400, "bad_request"},
		{"missing title", "POST", "/v1/todos", tok, `{}`, 422, "validation_failed"},
		{"bad due date format is 422 not 400", "POST", "/v1/todos", tok, `{"title":"x","due_date":"15-01-2027"}`, 422, "validation_failed"},
		{"wrong type in PATCH", "PATCH", "/v1/todos/" + id, tok, `{"title":5}`, 400, "bad_request"},
		{"status in PATCH", "PATCH", "/v1/todos/" + id, tok, `{"status":"completed"}`, 422, "validation_failed"},
		{"bad page size", "GET", "/v1/todos?page_size=101", tok, "", 400, "bad_request"},
		{"bad sort", "GET", "/v1/todos?sort=colour", tok, "", 400, "bad_request"},
		{"no token", "GET", "/v1/todos", "", "", 401, "unauthorized"},
		{"revoked token", "GET", "/v1/todos", revoked, "", 401, "unauthorized"},
		{"unknown id", "GET", "/v1/todos/does-not-exist", tok, "", 404, "not_found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := e.call(t, c.method, c.path, c.token, c.body)
			if r.status != c.status || errCode(r) != c.code {
				t.Fatalf("got %d %q, want %d %q (%v)", r.status, errCode(r), c.status, c.code, r.body)
			}
		})
	}
}

func TestHTTPPrivacy(t *testing.T) {
	e := newHTTPEnv(t)
	aliceTok, _ := e.token(t, alice)
	bobTok, _ := e.token(t, bob)
	id := e.call(t, "POST", "/v1/todos", aliceTok, `{"title":"secret"}`).body["id"].(string)

	for _, c := range []struct{ method, suffix string }{
		{"GET", ""}, {"PATCH", ""}, {"DELETE", ""}, {"POST", "/complete"}, {"POST", "/reopen"},
	} {
		body := ""
		if c.method == "PATCH" {
			body = `{"title":"hacked"}`
		}
		if r := e.call(t, c.method, "/v1/todos/"+id+c.suffix, bobTok, body); r.status != 404 {
			t.Fatalf("bob %s %s: %d", c.method, c.suffix, r.status)
		}
	}
}
