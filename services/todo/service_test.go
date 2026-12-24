package todo

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// newTestService returns a service on a fresh SQLite database whose clock
// advances one second per call, and the repository behind it.
func newTestService(t *testing.T, cache *Cache) (*service, SQLRepository) {
	t.Helper()
	repo := SQLRepository{DB: newTestDB(t)}
	s := NewService(repo, cache).(*service)
	tick := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time {
		tick = tick.Add(time.Second)
		return tick
	}
	return s, repo
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var e *httpx.Error
	if !errors.As(err, &e) || e.Status != status {
		t.Fatalf("err = %v, want *httpx.Error with status %d", err, status)
	}
}

func TestCreateValidation(t *testing.T) {
	s, _ := newTestService(t, nil)
	ctx := context.Background()
	cases := []struct {
		name, title, desc string
		ok                bool
		wantTitle         string
	}{
		{"valid", "Buy milk", "2 litres", true, "Buy milk"},
		{"trimmed", "  Buy milk \t", "", true, "Buy milk"},
		{"200 chars", strings.Repeat("a", 200), "", true, strings.Repeat("a", 200)},
		{"200 multibyte chars", strings.Repeat("é", 200), "", true, strings.Repeat("é", 200)},
		{"2000 char description", "t", strings.Repeat("d", 2000), true, "t"},
		{"empty", "", "", false, ""},
		{"blank", "   ", "", false, ""},
		{"201 chars", strings.Repeat("a", 201), "", false, ""},
		{"2001 char description", "t", strings.Repeat("d", 2001), false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			td, err := s.Create(ctx, 1, tc.title, tc.desc)
			if !tc.ok {
				wantStatus(t, err, 400)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if td.Title != tc.wantTitle || td.Description != tc.desc || td.UserID != 1 || td.Completed || td.CompletedAt != nil {
				t.Errorf("todo = %+v", td)
			}
			if td.CreatedAt != td.UpdatedAt {
				t.Errorf("created_at %s != updated_at %s", td.CreatedAt, td.UpdatedAt)
			}
			if _, err := time.Parse(time.RFC3339Nano, td.CreatedAt); err != nil {
				t.Errorf("created_at %q is not RFC 3339: %v", td.CreatedAt, err)
			}
		})
	}
}

func TestUpdateValidation(t *testing.T) {
	s, _ := newTestService(t, nil)
	ctx := context.Background()
	td, err := s.Create(ctx, 1, "Buy milk", "2 litres")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		p    Patch
	}{
		{"empty patch", Patch{}},
		{"empty title", Patch{Title: strp("")}},
		{"blank title", Patch{Title: strp("   ")}},
		{"201 char title", Patch{Title: strp(strings.Repeat("a", 201))}},
		{"2001 char description", Patch{Description: strp(strings.Repeat("d", 2001))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.Update(ctx, 1, td.ID, tc.p)
			wantStatus(t, err, 400)
		})
	}
	got, err := s.Get(ctx, 1, td.ID)
	if err != nil || got != td {
		t.Errorf("todo changed by invalid updates: %+v %v", got, err)
	}

	upd, err := s.Update(ctx, 1, td.ID, Patch{Title: strp("  Buy oat milk  ")})
	if err != nil || upd.Title != "Buy oat milk" || upd.Description != "2 litres" {
		t.Errorf("trimmed update = %+v %v", upd, err)
	}
	if upd.UpdatedAt <= td.UpdatedAt || upd.CreatedAt != td.CreatedAt {
		t.Errorf("timestamps: created %s->%s updated %s->%s", td.CreatedAt, upd.CreatedAt, td.UpdatedAt, upd.UpdatedAt)
	}
}

func TestCompletionSemantics(t *testing.T) {
	s, repo := newTestService(t, nil)
	ctx := context.Background()
	td, _ := s.Create(ctx, 1, "Task", "")

	done, err := s.Update(ctx, 1, td.ID, Patch{Completed: boolp(true)})
	if err != nil || !done.Completed || done.CompletedAt == nil || *done.CompletedAt != done.UpdatedAt {
		t.Fatalf("complete = %+v %v", done, err)
	}
	again, err := s.Update(ctx, 1, td.ID, Patch{Completed: boolp(true)})
	if err != nil || *again.CompletedAt != *done.CompletedAt || again.UpdatedAt <= done.UpdatedAt {
		t.Fatalf("re-complete must keep completed_at: %+v %v", again, err)
	}
	reopened, err := s.Update(ctx, 1, td.ID, Patch{Completed: boolp(false)})
	if err != nil || reopened.Completed || reopened.CompletedAt != nil {
		t.Fatalf("reopen = %+v %v", reopened, err)
	}
	if got := events(t, repo.DB, td.ID); strings.Join(got, ",") != "created,completed,completed,reopened" {
		t.Errorf("events = %v", got)
	}
}

func TestEventFor(t *testing.T) {
	cases := map[string]struct {
		p    Patch
		want string
	}{
		"title only":           {Patch{Title: strp("x")}, EventUpdated},
		"description only":     {Patch{Description: strp("x")}, EventUpdated},
		"complete":             {Patch{Completed: boolp(true)}, EventCompleted},
		"reopen":               {Patch{Completed: boolp(false)}, EventReopened},
		"title and completion": {Patch{Title: strp("x"), Completed: boolp(true)}, EventCompleted},
	}
	for name, tc := range cases {
		if got := eventFor(tc.p); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestListQueryValidation(t *testing.T) {
	valid := ListQuery{Page: 1, PageSize: 20, Sort: DefaultSort}
	for _, sort := range []string{"created_at", "-created_at", "title", "-title", "updated_at", "-updated_at"} {
		q := valid
		q.Sort = sort
		if err := validateListQuery(q); err != nil {
			t.Errorf("sort %q rejected: %v", sort, err)
		}
	}
	for _, q := range []ListQuery{{Page: 1, PageSize: 1, Sort: "title"}, {Page: 99, PageSize: 100, Sort: "title"}} {
		if err := validateListQuery(q); err != nil {
			t.Errorf("%+v rejected: %v", q, err)
		}
	}
	invalid := map[string]ListQuery{
		"page 0":                {Page: 0, PageSize: 20, Sort: DefaultSort},
		"page -1":               {Page: -1, PageSize: 20, Sort: DefaultSort},
		"page_size 0":           {Page: 1, PageSize: 0, Sort: DefaultSort},
		"page_size 101":         {Page: 1, PageSize: 101, Sort: DefaultSort},
		"sort priority":         {Page: 1, PageSize: 20, Sort: "priority"},
		"sort id":               {Page: 1, PageSize: 20, Sort: "id"},
		"sort +title":           {Page: 1, PageSize: 20, Sort: "+title"},
		"sort TITLE":            {Page: 1, PageSize: 20, Sort: "TITLE"},
		"sort empty":            {Page: 1, PageSize: 20, Sort: ""},
		"sort injection":        {Page: 1, PageSize: 20, Sort: "title; DROP TABLE todos"},
		"sort column with desc": {Page: 1, PageSize: 20, Sort: "title DESC"},
	}
	for name, q := range invalid {
		t.Run(name, func(t *testing.T) { wantStatus(t, validateListQuery(q), 400) })
	}
}

func TestServiceNotFoundIsAPIError(t *testing.T) {
	s, _ := newTestService(t, nil)
	ctx := context.Background()
	bobs, _ := s.Create(ctx, 2, "Bob's", "")
	_, err := s.Get(ctx, 1, bobs.ID)
	wantStatus(t, err, 404)
	_, err = s.Update(ctx, 1, bobs.ID, Patch{Title: strp("x")})
	wantStatus(t, err, 404)
	wantStatus(t, s.Delete(ctx, 1, bobs.ID), 404)
	wantStatus(t, s.Delete(ctx, 2, 12345), 404)
}

func TestTimestampLayoutSortsAsText(t *testing.T) {
	// time.RFC3339Nano would print "...:00Z" and "...:00.5Z", which sort
	// wrongly as text; the fixed-width layout keeps text order = time order.
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	prev := ""
	for _, d := range []time.Duration{0, time.Nanosecond, 100 * time.Millisecond, 500 * time.Millisecond, 510 * time.Millisecond, time.Second} {
		cur := base.Add(d).Format(timeLayout)
		if cur <= prev {
			t.Errorf("%q does not sort after %q", cur, prev)
		}
		prev = cur
	}
}
