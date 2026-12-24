//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// AC-013: default pagination, paging, bounds.
func TestAC013_ListPagination(t *testing.T) {
	u := newUser(t, "page")
	for i := 1; i <= 25; i++ {
		createTodo(t, u, fmt.Sprintf("todo %02d", i), "")
	}
	l := mustList(t, u, "")
	if l.Page != 1 || l.PageSize != 20 || l.Total != 25 || len(l.Items) != 20 {
		t.Errorf("default page: page=%d size=%d total=%d items=%d", l.Page, l.PageSize, l.Total, len(l.Items))
	}
	for _, it := range l.Items {
		if it.UserID != u.ID {
			t.Errorf("foreign item %+v", it)
		}
	}
	cases := []struct {
		q          string
		count      int
		page, size int
	}{
		{"page=1&page_size=20", 20, 1, 20},
		{"page=2&page_size=20", 5, 2, 20},
		{"page=3&page_size=20", 0, 3, 20},
		{"page=1&page_size=1", 1, 1, 1},
		{"page=1&page_size=100", 25, 1, 100},
		{"page_size=10&page=3", 5, 3, 10},
	}
	for _, c := range cases {
		t.Run(c.q, func(t *testing.T) {
			r := listTodos(t, u, c.q)
			expectStatus(t, r, http.StatusOK, c.q)
			l := decodeList(t, r)
			if len(l.Items) != c.count || l.Total != 25 || l.Page != c.page || l.PageSize != c.size {
				t.Errorf("got items=%d total=%d page=%d size=%d", len(l.Items), l.Total, l.Page, l.PageSize)
			}
			if l.Items == nil {
				t.Errorf("items is null, want [] : %s", r.Body)
			}
		})
	}
	// Pages together contain every todo exactly once.
	seen := map[int64]bool{}
	for p := 1; p <= 3; p++ {
		for _, it := range mustList(t, u, fmt.Sprintf("page=%d&page_size=10", p)).Items {
			if seen[it.ID] {
				t.Errorf("id %d on two pages", it.ID)
			}
			seen[it.ID] = true
		}
	}
	if len(seen) != 25 {
		t.Errorf("pages covered %d todos, want 25", len(seen))
	}
}

// AC-013/AC-014/AC-015: invalid query values → 400 validation_failed.
func TestAC013_AC015_ListQueryValidation(t *testing.T) {
	u := newUser(t, "qval")
	for _, q := range []string{
		"page=0", "page=-1", "page_size=0", "page_size=101", "page_size=-5",
		"page=abc", "page_size=x", "page=1.5",
		"completed=maybe", "completed=1", "completed=TRUE",
		"sort=priority", "sort=id", "sort=+title", "sort=TITLE", "sort=--title",
	} {
		t.Run(q, func(t *testing.T) {
			expectError(t, listTodos(t, u, q), http.StatusBadRequest, "validation_failed", q)
		})
	}
}

// AC-014: completed filter, q search (case-insensitive, title or description), combination.
func TestAC014_ListFilterAndSearch(t *testing.T) {
	u := newUser(t, "filter")
	buy := createTodo(t, u, "Buy milk", "")
	shop := createTodo(t, u, "Shopping", "eggs and MILK")
	createTodo(t, u, "Walk dog", "park")
	cow := createTodo(t, u, "Milk the cow", "")
	pct := createTodo(t, u, "100% done_x", "")
	expectStatus(t, patchTodo(t, u, cow.ID, map[string]any{"completed": true}), 200, "complete cow")
	expectStatus(t, patchTodo(t, u, pct.ID, map[string]any{"completed": true}), 200, "complete pct")

	t.Run("completed=true", func(t *testing.T) {
		l := mustList(t, u, "completed=true")
		if l.Total != 2 {
			t.Errorf("total = %d, want 2 (%v)", l.Total, titles(l))
		}
		for _, it := range l.Items {
			if !it.Completed {
				t.Errorf("open item in completed=true: %+v", it)
			}
		}
	})
	t.Run("completed=false", func(t *testing.T) {
		l := mustList(t, u, "completed=false")
		if l.Total != 3 {
			t.Errorf("total = %d, want 3 (%v)", l.Total, titles(l))
		}
		for _, it := range l.Items {
			if it.Completed {
				t.Errorf("completed item in completed=false: %+v", it)
			}
		}
	})
	t.Run("q=Milk title or description, case-insensitive", func(t *testing.T) {
		l := mustList(t, u, "q=Milk&sort=created_at")
		want := []string{buy.Title, shop.Title, cow.Title}
		if !reflect.DeepEqual(titles(l), want) || l.Total != 3 {
			t.Errorf("titles = %v total=%d, want %v", titles(l), l.Total, want)
		}
	})
	t.Run("completed=true&q=milk", func(t *testing.T) {
		l := mustList(t, u, "completed=true&q=milk")
		if !reflect.DeepEqual(titles(l), []string{"Milk the cow"}) || l.Total != 1 {
			t.Errorf("titles = %v total=%d", titles(l), l.Total)
		}
	})
	t.Run("no match", func(t *testing.T) {
		r := listTodos(t, u, "q=zzz-no-match")
		expectStatus(t, r, 200, "no match")
		l := decodeList(t, r)
		if l.Total != 0 || len(l.Items) != 0 || l.Items == nil {
			t.Errorf("no match: %s", r.Body)
		}
	})
	t.Run("percent and underscore are literal", func(t *testing.T) {
		if l := mustList(t, u, "q=%25"); !reflect.DeepEqual(titles(l), []string{pct.Title}) {
			t.Errorf("q=%% matched %v", titles(l))
		}
		if l := mustList(t, u, "q=_"); !reflect.DeepEqual(titles(l), []string{pct.Title}) {
			t.Errorf("q=_ matched %v", titles(l))
		}
	})
}

// AC-015: every sort order, default -created_at, id tie-breaker.
func TestAC015_ListSort(t *testing.T) {
	u := newUser(t, "sort")
	banana := createTodo(t, u, "banana", "")
	time.Sleep(5 * time.Millisecond)
	createTodo(t, u, "Apple", "") // mixed case: title sort is case-insensitive (D-018)
	time.Sleep(5 * time.Millisecond)
	createTodo(t, u, "cherry", "")
	time.Sleep(5 * time.Millisecond)
	expectStatus(t, patchTodo(t, u, banana.ID, map[string]any{"description": "touched"}), 200, "touch banana")

	cases := []struct {
		sort string
		want []string
	}{
		{"", []string{"cherry", "Apple", "banana"}},
		{"created_at", []string{"banana", "Apple", "cherry"}},
		{"-created_at", []string{"cherry", "Apple", "banana"}},
		{"title", []string{"Apple", "banana", "cherry"}},
		{"-title", []string{"cherry", "banana", "Apple"}},
		{"updated_at", []string{"Apple", "cherry", "banana"}},
		{"-updated_at", []string{"banana", "cherry", "Apple"}},
	}
	for _, c := range cases {
		name := c.sort
		if name == "" {
			name = "default"
		}
		t.Run(name, func(t *testing.T) {
			q := ""
			if c.sort != "" {
				q = "sort=" + c.sort
			}
			if got := titles(mustList(t, u, q)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("order = %v, want %v", got, c.want)
			}
		})
	}
}

// AC-015: equal sort keys are ordered by id in the same direction; pages never overlap.
func TestAC015_SortTieBreakerByID(t *testing.T) {
	u := newUser(t, "tie")
	var ids []int64
	for i := 0; i < 4; i++ {
		ids = append(ids, createTodo(t, u, "same", "").ID)
	}
	var asc []int64
	for p := 1; p <= 2; p++ {
		for _, it := range mustList(t, u, fmt.Sprintf("sort=title&page_size=2&page=%d", p)).Items {
			asc = append(asc, it.ID)
		}
	}
	if !reflect.DeepEqual(asc, ids) {
		t.Errorf("sort=title ids = %v, want ascending %v", asc, ids)
	}
	var desc []int64
	for _, it := range mustList(t, u, "sort=-title").Items {
		desc = append(desc, it.ID)
	}
	want := []int64{ids[3], ids[2], ids[1], ids[0]}
	if !reflect.DeepEqual(desc, want) {
		t.Errorf("sort=-title ids = %v, want %v", desc, want)
	}
}
