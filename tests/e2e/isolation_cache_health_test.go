//go:build e2e

package e2e

import (
	"net/http"
	"reflect"
	"testing"
)

// AC-016: A cannot GET/PATCH/DELETE B's todo (404 identical to a nonexistent id), B's todo is unchanged,
// lists are isolated, and a new todo always belongs to the caller.
func TestAC016_CrossUserIsolation(t *testing.T) {
	alice := newUser(t, "alice")
	bob := newUser(t, "bob")
	b := createTodo(t, bob, "Bob secret milk", "")
	createTodo(t, alice, "Alice milk 1", "")
	createTodo(t, alice, "Alice milk 2", "")

	missing := getTodo(t, alice, 999999999)
	expectError(t, missing, http.StatusNotFound, "not_found", "nonexistent")

	attempts := []struct {
		name string
		r    resp
	}{
		{"GET", getTodo(t, alice, b.ID)},
		{"PATCH", patchTodo(t, alice, b.ID, map[string]any{"title": "hacked", "completed": true})},
		{"DELETE", deleteTodo(t, alice, b.ID)},
	}
	for _, a := range attempts {
		expectError(t, a.r, http.StatusNotFound, "not_found", "alice "+a.name+" bob's todo")
		if string(a.r.Body) != string(missing.Body) {
			t.Errorf("%s body %s differs from nonexistent-id body %s (reveals existence)", a.name, a.r.Body, missing.Body)
		}
	}
	g := getTodo(t, bob, b.ID)
	expectStatus(t, g, http.StatusOK, "bob still has his todo")
	if decodeTodo(t, g) != b {
		t.Errorf("bob's todo changed: %s", g.Body)
	}

	for _, q := range []string{"", "q=milk", "completed=false", "page=1&page_size=100"} {
		t.Run("alice list "+q, func(t *testing.T) {
			l := mustList(t, alice, q)
			if l.Total != 2 {
				t.Errorf("total = %d, want 2 (%v)", l.Total, titles(l))
			}
			for _, it := range l.Items {
				if it.UserID != alice.ID {
					t.Errorf("alice sees foreign todo %+v", it)
				}
			}
		})
	}
	mine := createTodo(t, alice, "Mine", "")
	if mine.UserID != alice.ID {
		t.Errorf("new todo user_id = %d, want %d", mine.UserID, alice.ID)
	}
	for _, it := range mustList(t, bob, "page_size=100").Items {
		if it.Title == "Mine" || it.UserID != bob.ID {
			t.Errorf("bob sees %+v", it)
		}
	}
}

// AC-018: cached item and list are invalidated by create, update and delete.
func TestAC018_CacheFreshAfterWrites(t *testing.T) {
	u := newUser(t, "cache")
	td := createTodo(t, u, "Buy milk", "")
	warm := func() {
		expectStatus(t, getTodo(t, u, td.ID), 200, "warm item")
		expectStatus(t, getTodo(t, u, td.ID), 200, "warm item (hit)")
		mustList(t, u, "")
		mustList(t, u, "")
	}

	warm()
	expectStatus(t, patchTodo(t, u, td.ID, map[string]any{"title": "Buy bread"}), 200, "patch title")
	if g := decodeTodo(t, getTodo(t, u, td.ID)); g.Title != "Buy bread" {
		t.Errorf("stale item after title patch: %+v", g)
	}
	if l := mustList(t, u, ""); len(l.Items) != 1 || l.Items[0].Title != "Buy bread" {
		t.Errorf("stale list after title patch: %v", titles(l))
	}

	warm()
	expectStatus(t, patchTodo(t, u, td.ID, map[string]any{"completed": true}), 200, "complete")
	if g := decodeTodo(t, getTodo(t, u, td.ID)); !g.Completed {
		t.Errorf("stale item after complete: %+v", g)
	}
	if l := mustList(t, u, "completed=true"); l.Total != 1 {
		t.Errorf("completed filter stale: %+v", l)
	}
	if l := mustList(t, u, ""); !l.Items[0].Completed {
		t.Errorf("stale list after complete: %+v", l.Items)
	}

	warm()
	createTodo(t, u, "New one", "")
	if l := mustList(t, u, ""); l.Total != 2 || !reflect.DeepEqual(titles(l), []string{"New one", "Buy bread"}) {
		t.Errorf("stale list after create: total=%d %v", l.Total, titles(l))
	}
	if g := decodeTodo(t, getTodo(t, u, td.ID)); g.Title != "Buy bread" {
		t.Errorf("item changed by unrelated create: %+v", g)
	}

	warm()
	mustList(t, u, "completed=true")
	expectStatus(t, deleteTodo(t, u, td.ID), http.StatusNoContent, "delete")
	expectError(t, getTodo(t, u, td.ID), http.StatusNotFound, "not_found", "cached item after delete")
	if l := mustList(t, u, ""); l.Total != 1 || l.Items[0].Title != "New one" {
		t.Errorf("stale list after delete: total=%d %v", l.Total, titles(l))
	}
	if l := mustList(t, u, "completed=true"); l.Total != 0 {
		t.Errorf("stale filtered list after delete: %+v", l)
	}
}

// AC-018: one user's write neither leaks into nor is hidden by another user's cache.
func TestAC018_CachePerUser(t *testing.T) {
	alice := newUser(t, "calice")
	bob := newUser(t, "cbob")
	createTodo(t, bob, "Bob one", "")
	mustList(t, bob, "")
	mustList(t, alice, "")
	createTodo(t, alice, "Alice only", "")
	for _, it := range mustList(t, bob, "").Items {
		if it.Title == "Alice only" {
			t.Errorf("bob's cached list contains alice's todo")
		}
	}
	if l := mustList(t, alice, ""); l.Total != 1 {
		t.Errorf("alice list stale: %+v", l)
	}
}

// AC-020: /healthz and /readyz on both services, no token needed.
func TestAC020_HealthAndReadiness(t *testing.T) {
	for name, base := range map[string]string{"auth": authURL, "todo": todoURL} {
		t.Run(name+" healthz", func(t *testing.T) {
			r := do(t, http.MethodGet, base+"/healthz", nil, "")
			expectStatus(t, r, 200, "healthz")
			if r.json(t)["status"] != "ok" {
				t.Errorf("healthz body %s", r.Body)
			}
		})
		t.Run(name+" readyz", func(t *testing.T) {
			r := do(t, http.MethodGet, base+"/readyz", nil, "")
			expectStatus(t, r, 200, "readyz")
			m := r.json(t)
			checks, _ := m["checks"].(map[string]any)
			if m["status"] != "ready" || checks["sqlite"] != "ok" {
				t.Errorf("readyz body %s", r.Body)
			}
			if name == "todo" {
				if v, ok := checks["valkey"]; ok && v != "ok" && v != "down" {
					t.Errorf("valkey check = %v, want ok|down", v)
				}
			}
		})
	}
}

// AC-022/BR-22 sanity: unknown routes do not crash and do not return 2xx.
func TestUnknownRouteNot2xx(t *testing.T) {
	for _, u := range []string{authURL + "/v1/nope", todoURL + "/v1/nope"} {
		r := do(t, http.MethodGet, u, nil, "")
		if r.Status < 400 {
			t.Errorf("%s → %d", u, r.Status)
		}
	}
}
