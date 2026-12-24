//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// AC-008: create with title and description → 201 owned by the caller, completed=false.
func TestAC008_CreateTodo(t *testing.T) {
	u := newUser(t, "create")
	r := do(t, http.MethodPost, todoURL+"/v1/todos", map[string]any{"title": "Buy milk", "description": "2 litres"}, u.Token)
	expectStatus(t, r, http.StatusCreated, "create")
	td := decodeTodo(t, r)
	if td.ID <= 0 || td.UserID != u.ID || td.Title != "Buy milk" || td.Description != "2 litres" {
		t.Errorf("unexpected todo: %s", r.Body)
	}
	if td.Completed || td.CompletedAt != nil {
		t.Errorf("new todo must be open with completed_at null: %s", r.Body)
	}
	c := parseTime(t, "created_at", td.CreatedAt)
	up := parseTime(t, "updated_at", td.UpdatedAt)
	if !c.Equal(up) {
		t.Errorf("created_at %s != updated_at %s on create", td.CreatedAt, td.UpdatedAt)
	}
	if !strings.Contains(td.CreatedAt, ".") {
		t.Errorf("created_at %q has no fractional seconds", td.CreatedAt)
	}

	// Without description; user_id in the body is ignored (owner is the token's sub).
	r = do(t, http.MethodPost, todoURL+"/v1/todos", map[string]any{"title": "Call mum", "user_id": 999999}, u.Token)
	expectStatus(t, r, http.StatusCreated, "create without description")
	td = decodeTodo(t, r)
	if td.Title != "Call mum" || td.Description != "" || td.UserID != u.ID {
		t.Errorf("unexpected todo: %s", r.Body)
	}
}

// AC-008: title is trimmed.
func TestAC008_TitleTrimmed(t *testing.T) {
	u := newUser(t, "trim")
	td := createTodo(t, u, "   Buy milk   ", "")
	if td.Title != "Buy milk" {
		t.Errorf("title = %q, want trimmed", td.Title)
	}
}

// AC-008/AC-009: title 1–200 chars, description ≤ 2000 chars (characters, incl. multi-byte).
func TestAC008_AC009_CreateLengthBoundaries(t *testing.T) {
	u := newUser(t, "len")
	cases := []struct {
		name        string
		title, desc string
		status      int
	}{
		{"title 1", "a", "", 201},
		{"title 200", strings.Repeat("a", 200), "", 201},
		{"title 200 multibyte", strings.Repeat("é", 200), "", 201},
		{"title 201", strings.Repeat("a", 201), "", 400},
		{"title 200 + surrounding spaces", "  " + strings.Repeat("a", 200) + "  ", "", 201},
		{"desc 2000", "ok", strings.Repeat("d", 2000), 201},
		{"desc 2000 multibyte", "ok", strings.Repeat("é", 2000), 201},
		{"desc 2001", "ok", strings.Repeat("d", 2001), 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := do(t, http.MethodPost, todoURL+"/v1/todos", map[string]any{"title": c.title, "description": c.desc}, u.Token)
			if r.Status != c.status {
				t.Fatalf("status = %d, want %d; body %.200s", r.Status, c.status, r.Body)
			}
			if c.status == 400 && r.errCode() != "validation_failed" {
				t.Fatalf("code = %q", r.errCode())
			}
		})
	}
}

// AC-009: invalid create input → 400 validation_failed and nothing is created.
func TestAC009_CreateValidation(t *testing.T) {
	u := newUser(t, "val")
	cases := []struct{ name, body string }{
		{"missing title", `{"description":"x"}`},
		{"empty title", `{"title":""}`},
		{"blank title", `{"title":"     "}`},
		{"malformed JSON", `{"title":"Buy milk"`},
		{"empty body", ``},
		{"title wrong type", `{"title":123}`},
		{"null title", `{"title":null}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := do(t, http.MethodPost, todoURL+"/v1/todos", c.body, u.Token)
			expectError(t, r, http.StatusBadRequest, "validation_failed", c.name)
		})
	}
	if l := mustList(t, u, ""); l.Total != 0 {
		t.Errorf("invalid creates stored %d todos", l.Total)
	}
}

// AC-010: get own todo → 200; nonexistent → 404; non-numeric id → 400.
func TestAC010_GetTodo(t *testing.T) {
	u := newUser(t, "get")
	created := createTodo(t, u, "Buy milk", "2 litres")
	r := getTodo(t, u, created.ID)
	expectStatus(t, r, http.StatusOK, "get")
	got := decodeTodo(t, r)
	if got != created {
		t.Errorf("get = %+v, want %+v", got, created)
	}
	expectError(t, getTodo(t, u, 999999999), http.StatusNotFound, "not_found", "nonexistent id")
	expectError(t, do(t, http.MethodGet, todoURL+"/v1/todos/abc", nil, u.Token), http.StatusBadRequest, "validation_failed", "non-numeric id GET")
	expectError(t, do(t, http.MethodPatch, todoURL+"/v1/todos/abc", `{"title":"x"}`, u.Token), http.StatusBadRequest, "validation_failed", "non-numeric id PATCH")
	expectError(t, do(t, http.MethodDelete, todoURL+"/v1/todos/abc", nil, u.Token), http.StatusBadRequest, "validation_failed", "non-numeric id DELETE")
}

// AC-011: PATCH title/description/completed, timestamps.
func TestAC011_PatchTodo(t *testing.T) {
	u := newUser(t, "patch")
	orig := createTodo(t, u, "Buy milk", "2 litres")
	created := parseTime(t, "created_at", orig.CreatedAt)

	t.Run("title only", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"title": "Buy oat milk"})
		expectStatus(t, r, http.StatusOK, "patch title")
		td := decodeTodo(t, r)
		if td.Title != "Buy oat milk" || td.Description != "2 litres" || td.Completed {
			t.Errorf("unexpected: %s", r.Body)
		}
		if td.CreatedAt != orig.CreatedAt || td.ID != orig.ID || td.UserID != u.ID {
			t.Errorf("immutable fields changed: %s", r.Body)
		}
		up := parseTime(t, "updated_at", td.UpdatedAt)
		if !up.After(created) || td.UpdatedAt == orig.UpdatedAt {
			t.Errorf("updated_at %s not refreshed (created %s)", td.UpdatedAt, orig.CreatedAt)
		}
		if !strings.Contains(td.UpdatedAt, ".") {
			t.Errorf("updated_at %q lacks fractional seconds", td.UpdatedAt)
		}
	})

	t.Run("description only", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"description": "3 litres, semi-skimmed"})
		expectStatus(t, r, http.StatusOK, "patch description")
		td := decodeTodo(t, r)
		if td.Description != "3 litres, semi-skimmed" || td.Title != "Buy oat milk" {
			t.Errorf("unexpected: %s", r.Body)
		}
	})

	t.Run("clear description", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"description": ""})
		expectStatus(t, r, http.StatusOK, "clear description")
		if td := decodeTodo(t, r); td.Description != "" {
			t.Errorf("description not cleared: %s", r.Body)
		}
	})

	var completedAt string
	t.Run("complete sets completed_at", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"completed": true})
		expectStatus(t, r, http.StatusOK, "complete")
		td := decodeTodo(t, r)
		if !td.Completed || td.CompletedAt == nil {
			t.Fatalf("not completed: %s", r.Body)
		}
		completedAt = *td.CompletedAt
		if parseTime(t, "completed_at", completedAt).Before(created) {
			t.Errorf("completed_at before created_at")
		}
		g := decodeTodo(t, getTodo(t, u, orig.ID))
		if !g.Completed || g.CompletedAt == nil || *g.CompletedAt != completedAt {
			t.Errorf("GET after complete differs: %+v", g)
		}
	})

	t.Run("re-complete keeps completed_at, refreshes updated_at", func(t *testing.T) {
		before := decodeTodo(t, getTodo(t, u, orig.ID))
		time.Sleep(5 * time.Millisecond)
		r := patchTodo(t, u, orig.ID, map[string]any{"completed": true})
		expectStatus(t, r, http.StatusOK, "re-complete")
		td := decodeTodo(t, r)
		if td.CompletedAt == nil || *td.CompletedAt != completedAt {
			t.Errorf("completed_at changed: was %s now %v", completedAt, td.CompletedAt)
		}
		if td.UpdatedAt == before.UpdatedAt {
			t.Errorf("updated_at not refreshed on re-complete")
		}
	})

	t.Run("other field change keeps completed_at", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"title": "Still done"})
		expectStatus(t, r, http.StatusOK, "title while completed")
		td := decodeTodo(t, r)
		if !td.Completed || td.CompletedAt == nil || *td.CompletedAt != completedAt {
			t.Errorf("completion lost: %s", r.Body)
		}
	})

	t.Run("reopen clears completed_at", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"completed": false})
		expectStatus(t, r, http.StatusOK, "reopen")
		td := decodeTodo(t, r)
		if td.Completed || td.CompletedAt != nil {
			t.Errorf("reopen: %s", r.Body)
		}
		// completed_at must serialize as null, not be omitted.
		if !strings.Contains(string(r.Body), `"completed_at":null`) {
			t.Errorf("completed_at not serialized as null: %s", r.Body)
		}
	})

	t.Run("all fields at once", func(t *testing.T) {
		r := patchTodo(t, u, orig.ID, map[string]any{"title": "T", "description": "D", "completed": true})
		expectStatus(t, r, http.StatusOK, "patch all")
		td := decodeTodo(t, r)
		if td.Title != "T" || td.Description != "D" || !td.Completed || td.CompletedAt == nil {
			t.Errorf("patch all: %s", r.Body)
		}
	})
}

// AC-009/AC-011: invalid PATCH → 400 and the todo is unchanged; empty PATCH → 400 (D-018).
func TestAC009_PatchValidation(t *testing.T) {
	u := newUser(t, "pval")
	td := createTodo(t, u, "Buy milk", "2 litres")
	cases := []struct {
		name string
		body string
	}{
		{"empty title", `{"title":""}`},
		{"blank title", `{"title":"   "}`},
		{"malformed JSON", `{"title":`},
		{"wrong type completed", `{"completed":"yes"}`},
		{"title 201", `{"title":"` + strings.Repeat("a", 201) + `"}`},
		{"description 2001", `{"description":"` + strings.Repeat("d", 2001) + `"}`},
		{"empty object (D-018)", `{}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := patchTodo(t, u, td.ID, c.body)
			expectError(t, r, http.StatusBadRequest, "validation_failed", c.name)
		})
	}
	g := decodeTodo(t, getTodo(t, u, td.ID))
	if g != td {
		t.Errorf("todo changed by invalid patches: %+v want %+v", g, td)
	}
	// Boundaries that must pass.
	expectStatus(t, patchTodo(t, u, td.ID, map[string]any{"title": strings.Repeat("a", 200)}), 200, "title 200")
	expectStatus(t, patchTodo(t, u, td.ID, map[string]any{"description": strings.Repeat("d", 2000)}), 200, "desc 2000")
	// Nonexistent id.
	expectError(t, patchTodo(t, u, 999999999, map[string]any{"title": "x"}), http.StatusNotFound, "not_found", "patch nonexistent")
}

// AC-012: DELETE → 204 empty, then GET 404, DELETE again 404, absent from list.
func TestAC012_DeleteTodo(t *testing.T) {
	u := newUser(t, "del")
	td := createTodo(t, u, "Old task", "")
	keep := createTodo(t, u, "Keep", "")
	r := deleteTodo(t, u, td.ID)
	expectStatus(t, r, http.StatusNoContent, "delete")
	if len(r.Body) != 0 {
		t.Errorf("204 with body: %q", r.Body)
	}
	expectError(t, getTodo(t, u, td.ID), http.StatusNotFound, "not_found", "get after delete")
	expectError(t, deleteTodo(t, u, td.ID), http.StatusNotFound, "not_found", "delete twice")
	expectError(t, patchTodo(t, u, td.ID, map[string]any{"title": "x"}), http.StatusNotFound, "not_found", "patch after delete")
	expectError(t, deleteTodo(t, u, 999999999), http.StatusNotFound, "not_found", "delete never existed")
	l := mustList(t, u, "")
	if l.Total != 1 || len(l.Items) != 1 || l.Items[0].ID != keep.ID {
		t.Errorf("list after delete: %+v", l)
	}
}

// AC-006: every todo route rejects missing/malformed/forged tokens with 401 (checked before 400, D-018).
func TestAC006_TodoRoutesRequireAuth(t *testing.T) {
	u := newUser(t, "unauth")
	other := newUser(t, "unauth2")
	td := createTodo(t, u, "Protected", "")
	item := fmt.Sprintf("%s/v1/todos/%d", todoURL, td.ID)
	routes := []struct{ method, url, body string }{
		{http.MethodPost, todoURL + "/v1/todos", `{"title":"x"}`},
		{http.MethodPost, todoURL + "/v1/todos", `{"title":`}, // 401 before 400
		{http.MethodGet, todoURL + "/v1/todos", ""},
		{http.MethodGet, todoURL + "/v1/todos?page=0", ""},
		{http.MethodGet, item, ""},
		{http.MethodPatch, item, `{"title":"hacked"}`},
		{http.MethodDelete, item, ""},
		{http.MethodGet, todoURL + "/v1/todos/abc", ""},
	}
	tokens := map[string]string{
		"missing":          "",
		"basic":            "Basic dXNlcjpwYXNz",
		"malformed":        "not.a.jwt",
		"different secret": forgeJWT("HS256", claimsFor(u, "todo-platform-auth", time.Now().Add(time.Hour)), []byte("wrong-secret")),
		"alg none":         forgeJWT("none", claimsFor(u, "todo-platform-auth", time.Now().Add(time.Hour)), nil),
		"tampered sub":     tamper(other.Token, u.ID),
	}
	if jwtSecret != "" {
		tokens["expired"] = forgeJWT("HS256", claimsFor(u, "todo-platform-auth", time.Now().Add(-time.Minute)), []byte(jwtSecret))
		tokens["wrong issuer"] = forgeJWT("HS256", claimsFor(u, "someone-else", time.Now().Add(time.Hour)), []byte(jwtSecret))
	}
	for tn, tok := range tokens {
		for _, rt := range routes {
			t.Run(tn+" "+rt.method+" "+strings.TrimPrefix(rt.url, todoURL), func(t *testing.T) {
				var body any
				if rt.body != "" {
					body = rt.body
				}
				r := do(t, rt.method, rt.url, body, tok)
				expectError(t, r, http.StatusUnauthorized, "unauthorized", tn)
			})
		}
	}
	// The todo was not modified or deleted by any of the above.
	g := getTodo(t, u, td.ID)
	expectStatus(t, g, http.StatusOK, "todo still exists")
	if decodeTodo(t, g) != td {
		t.Errorf("todo changed by unauthorized calls: %s", g.Body)
	}
	if l := mustList(t, u, ""); l.Total != 1 {
		t.Errorf("unauthorized POST created todos: total %d", l.Total)
	}
}
