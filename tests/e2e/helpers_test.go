//go:build e2e

// Package e2e holds black-box end-to-end tests that run against the live auth
// and todo services over HTTP. They use only the standard library.
//
// Run:
//
//	AUTH_URL=http://localhost:8081 TODO_URL=http://localhost:8082 go test -tags e2e -count=1 -v ./tests/e2e/...
//
// Every test registers its own users with unique emails, so the suite can be
// re-run against a persistent deployment. Test names carry the AC IDs they
// verify (see .ack/ACCEPTANCE.md and docs/gherkin/*.feature).
package e2e

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var (
	authURL = envOr("AUTH_URL", "http://localhost:8081")
	todoURL = envOr("TODO_URL", "http://localhost:8082")
	// jwtSecret is optional. When set (E2E_JWT_SECRET, or JWT_SECRET), tests
	// that forge expired or wrong-issuer tokens with the real key also run.
	jwtSecret = envOr("E2E_JWT_SECRET", os.Getenv("JWT_SECRET"))

	client = &http.Client{Timeout: 15 * time.Second}
	runID  = time.Now().UnixNano()
	seq    atomic.Int64
)

func envOr(key, def string) string {
	if v := strings.TrimRight(os.Getenv(key), "/"); v != "" {
		return v
	}
	return def
}

// uniqueEmail returns an email that is unique across runs and tests.
func uniqueEmail(prefix string) string {
	return fmt.Sprintf("%s-%d-%d@e2e.example.com", prefix, runID, seq.Add(1))
}

// resp is a decoded HTTP response.
type resp struct {
	Status int
	Body   []byte
	Header http.Header
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("response is not a JSON object (status %d): %v: %s", r.Status, err, r.Body)
	}
	return m
}

// errCode returns error.code from an error body, or "" if absent.
func (r resp) errCode() string {
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

func (r resp) errMessage() string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Message
}

// do sends a request. body may be nil, a string/[]byte (sent raw), or any
// value (JSON-encoded). token "" means no Authorization header; a token that
// already contains a space (e.g. "Basic x") is sent verbatim.
func do(t *testing.T, method, url string, body any, token string) resp {
	t.Helper()
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rdr = strings.NewReader(b)
	case []byte:
		rdr = bytes.NewReader(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		if strings.Contains(token, " ") {
			req.Header.Set("Authorization", token)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Body: data, Header: res.Header}
}

func expectStatus(t *testing.T, r resp, want int, what string) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("%s: status = %d, want %d; body: %s", what, r.Status, want, r.Body)
	}
}

// expectError checks status, error.code and that message is non-empty.
func expectError(t *testing.T, r resp, status int, code, what string) {
	t.Helper()
	if r.Status != status || r.errCode() != code || r.errMessage() == "" {
		t.Fatalf("%s: got %d %s, want %d {error:{code:%q,message:<non-empty>}}", what, r.Status, r.Body, status, code)
	}
}

// ---------- auth helpers ----------

type user struct {
	ID       int64
	Email    string
	Password string
	Token    string
}

func register(t *testing.T, email, password string) resp {
	t.Helper()
	return do(t, http.MethodPost, authURL+"/v1/auth/register", map[string]string{"email": email, "password": password}, "")
}

func login(t *testing.T, email, password string) resp {
	t.Helper()
	return do(t, http.MethodPost, authURL+"/v1/auth/login", map[string]string{"email": email, "password": password}, "")
}

// newUser registers and logs in a fresh user.
func newUser(t *testing.T, prefix string) user {
	t.Helper()
	u := user{Email: uniqueEmail(prefix), Password: "s3cretpass"}
	r := register(t, u.Email, u.Password)
	expectStatus(t, r, http.StatusCreated, "register "+u.Email)
	u.ID = int64(r.json(t)["id"].(float64))
	l := login(t, u.Email, u.Password)
	expectStatus(t, l, http.StatusOK, "login "+u.Email)
	u.Token = l.json(t)["access_token"].(string)
	return u
}

// ---------- todo helpers ----------

type todo struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"user_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Completed   bool    `json:"completed"`
	CompletedAt *string `json:"completed_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type todoList struct {
	Items    []todo `json:"items"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	Total    int    `json:"total"`
}

func decodeTodo(t *testing.T, r resp) todo {
	t.Helper()
	var td todo
	if err := json.Unmarshal(r.Body, &td); err != nil {
		t.Fatalf("decode todo: %v: %s", err, r.Body)
	}
	return td
}

func decodeList(t *testing.T, r resp) todoList {
	t.Helper()
	var l todoList
	if err := json.Unmarshal(r.Body, &l); err != nil {
		t.Fatalf("decode list: %v: %s", err, r.Body)
	}
	return l
}

func createTodo(t *testing.T, u user, title, desc string) todo {
	t.Helper()
	body := map[string]string{"title": title}
	if desc != "" {
		body["description"] = desc
	}
	r := do(t, http.MethodPost, todoURL+"/v1/todos", body, u.Token)
	expectStatus(t, r, http.StatusCreated, "create todo "+title)
	return decodeTodo(t, r)
}

func getTodo(t *testing.T, u user, id int64) resp {
	t.Helper()
	return do(t, http.MethodGet, fmt.Sprintf("%s/v1/todos/%d", todoURL, id), nil, u.Token)
}

func patchTodo(t *testing.T, u user, id int64, body any) resp {
	t.Helper()
	return do(t, http.MethodPatch, fmt.Sprintf("%s/v1/todos/%d", todoURL, id), body, u.Token)
}

func deleteTodo(t *testing.T, u user, id int64) resp {
	t.Helper()
	return do(t, http.MethodDelete, fmt.Sprintf("%s/v1/todos/%d", todoURL, id), nil, u.Token)
}

func listTodos(t *testing.T, u user, query string) resp {
	t.Helper()
	url := todoURL + "/v1/todos"
	if query != "" {
		url += "?" + query
	}
	return do(t, http.MethodGet, url, nil, u.Token)
}

func mustList(t *testing.T, u user, query string) todoList {
	t.Helper()
	r := listTodos(t, u, query)
	expectStatus(t, r, http.StatusOK, "list ?"+query)
	return decodeList(t, r)
}

func titles(l todoList) []string {
	out := make([]string, len(l.Items))
	for i, it := range l.Items {
		out[i] = it.Title
	}
	return out
}

// parseTime parses an RFC 3339 timestamp and asserts it is UTC.
func parseTime(t *testing.T, field, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("%s %q is not RFC 3339: %v", field, s, err)
	}
	if !strings.HasSuffix(s, "Z") {
		t.Fatalf("%s %q is not UTC (Z suffix expected)", field, s)
	}
	return ts
}

// ---------- JWT forging (stdlib only) ----------

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// forgeJWT builds a token with the given header alg and claims. If key is nil
// the signature segment is empty (alg "none").
func forgeJWT(alg string, claims map[string]any, key []byte) string {
	h, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT"})
	c, _ := json.Marshal(claims)
	signing := b64(h) + "." + b64(c)
	if key == nil {
		return signing + "."
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(signing))
	return signing + "." + b64(m.Sum(nil))
}

func claimsFor(u user, iss string, exp time.Time) map[string]any {
	return map[string]any{
		"sub":   fmt.Sprint(u.ID),
		"email": u.Email,
		"iss":   iss,
		"iat":   time.Now().Add(-2 * time.Hour).Unix(),
		"exp":   exp.Unix(),
	}
}

// tamper replaces the payload of a real token with one claiming another user,
// keeping the original signature.
func tamper(token string, newSub int64) string {
	parts := strings.Split(token, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c map[string]any
	_ = json.Unmarshal(payload, &c)
	c["sub"] = fmt.Sprint(newSub)
	nc, _ := json.Marshal(c)
	return parts[0] + "." + b64(nc) + "." + parts[2]
}
