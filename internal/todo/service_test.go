package todo

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/todo/migrations"
)

var ctx = context.Background()

const alice, bob = "user-alice", "user-bob"

// newService returns the real service on a fresh SQLite file.
func newService(t *testing.T) Service {
	t.Helper()
	db, err := sqlitex.Open(ctx, filepath.Join(t.TempDir(), "todo.db"), migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(NewSQLiteRepository(db))
}

func ptr[T any](v T) *T { return &v }

func wantKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	if !apperr.Is(err, kind) {
		t.Fatalf("want error kind %d, got %v", kind, err)
	}
}

func mustCreate(t *testing.T, s Service, user string, in CreateInput) Todo {
	t.Helper()
	td, err := s.Create(ctx, user, in)
	if err != nil {
		t.Fatal(err)
	}
	return td
}

// US-T1
func TestCreate(t *testing.T) {
	s := newService(t)

	t.Run("AC1 all fields, trimmed title, tags normalised", func(t *testing.T) {
		td := mustCreate(t, s, alice, CreateInput{
			Title: "  Buy milk  ", Description: "2 litres", Priority: "high",
			DueDate: ptr("2027-01-15T18:00:00Z"), Tags: []string{"Home", "shopping", "home"},
		})
		got, err := s.Get(ctx, alice, td.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Title != "Buy milk" || got.Status != StatusPending || got.Priority != "high" ||
			got.DueDate.Format("2006-01-02T15:04:05Z07:00") != "2027-01-15T18:00:00Z" ||
			strings.Join(got.Tags, ",") != "home,shopping" || got.CompletedAt != nil {
			t.Fatalf("unexpected todo %+v", got)
		}
	})

	t.Run("AC3-4 defaults", func(t *testing.T) {
		td := mustCreate(t, s, alice, CreateInput{Title: "Call mom"})
		if td.Priority != "medium" || td.Description != "" || td.DueDate != nil || len(td.Tags) != 0 || td.Tags == nil {
			t.Fatalf("unexpected defaults %+v", td)
		}
	})

	t.Run("AC5 past due date is allowed", func(t *testing.T) {
		mustCreate(t, s, alice, CreateInput{Title: "Old bill", DueDate: ptr("2020-01-01T00:00:00Z")})
	})

	t.Run("AC2 200 characters (counted in runes) is fine", func(t *testing.T) {
		mustCreate(t, s, alice, CreateInput{Title: strings.Repeat("ह", 200)})
	})

	invalid := map[string]CreateInput{
		"missing title":          {},
		"blank title":            {Title: "   "},
		"title 201 chars":        {Title: strings.Repeat("a", 201)},
		"description 2001 chars": {Title: "ok", Description: strings.Repeat("a", 2001)},
		"unknown priority":       {Title: "ok", Priority: "urgent"},
		"due date wrong format":  {Title: "ok", DueDate: ptr("15-01-2027")},
		"tag with a space":       {Title: "ok", Tags: []string{"has space"}},
		"tag too long":           {Title: "ok", Tags: []string{strings.Repeat("a", 31)}},
		"11 distinct tags":       {Title: "ok", Tags: strings.Split("a,b,c,d,e,f,g,h,i,j,k", ",")},
		"empty tag":              {Title: "ok", Tags: []string{""}},
	}
	for name, in := range invalid {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := s.Create(ctx, alice, in)
			wantKind(t, err, apperr.Validation)
		})
	}

	t.Run("AC6 11 tags with duplicates collapse to 10 and are accepted", func(t *testing.T) {
		mustCreate(t, s, alice, CreateInput{Title: "ok", Tags: strings.Split("a,b,c,d,e,f,g,h,i,j,J", ",")})
	})
}

// US-T2, US-T3, US-T4
func TestGetUpdateDelete(t *testing.T) {
	s := newService(t)
	td := mustCreate(t, s, alice, CreateInput{Title: "Write report"})

	t.Run("T2 AC2 missing todo is NotFound", func(t *testing.T) {
		_, err := s.Get(ctx, alice, "0190a1b2-0000-7000-8000-000000000000")
		wantKind(t, err, apperr.NotFound)
	})

	t.Run("T3 AC1 partial update keeps other fields", func(t *testing.T) {
		got, err := s.Update(ctx, alice, td.ID, UpdateInput{Priority: ptr("low"), DueDateSet: true, DueDate: ptr("2027-02-01T09:00:00Z")})
		if err != nil {
			t.Fatal(err)
		}
		if got.Title != "Write report" || got.Priority != "low" || got.DueDate == nil || got.UpdatedAt.Before(td.UpdatedAt) {
			t.Fatalf("unexpected %+v", got)
		}
	})

	t.Run("T3 AC2 null due date and empty tags clear them", func(t *testing.T) {
		_, _ = s.Update(ctx, alice, td.ID, UpdateInput{Tags: &[]string{"work"}})
		got, err := s.Update(ctx, alice, td.ID, UpdateInput{DueDateSet: true, DueDate: nil, Tags: &[]string{}})
		if err != nil {
			t.Fatal(err)
		}
		stored, _ := s.Get(ctx, alice, td.ID)
		if got.DueDate != nil || len(stored.Tags) != 0 {
			t.Fatalf("not cleared: %+v / %+v", got, stored)
		}
	})

	t.Run("T3 AC3 same validation as create", func(t *testing.T) {
		_, err := s.Update(ctx, alice, td.ID, UpdateInput{Title: ptr("")})
		wantKind(t, err, apperr.Validation)
	})

	t.Run("T3 AC4 status in PATCH is rejected", func(t *testing.T) {
		_, err := s.Update(ctx, alice, td.ID, UpdateInput{StatusSent: true})
		wantKind(t, err, apperr.Validation)
	})

	t.Run("T4 AC1-2 delete, then delete again", func(t *testing.T) {
		if err := s.Delete(ctx, alice, td.ID); err != nil {
			t.Fatal(err)
		}
		_, err := s.Get(ctx, alice, td.ID)
		wantKind(t, err, apperr.NotFound)
		wantKind(t, s.Delete(ctx, alice, td.ID), apperr.NotFound)
	})
}

// US-T5
func TestCompleteReopen(t *testing.T) {
	s := newService(t)
	td := mustCreate(t, s, alice, CreateInput{Title: "Clean the kitchen"})

	done, err := s.Complete(ctx, alice, td.ID)
	if err != nil || done.Status != StatusCompleted || done.CompletedAt == nil {
		t.Fatalf("complete: %+v %v", done, err)
	}

	t.Run("AC3 completing twice keeps the first completed_at", func(t *testing.T) {
		again, err := s.Complete(ctx, alice, td.ID)
		if err != nil || !again.CompletedAt.Equal(*done.CompletedAt) {
			t.Fatalf("got %+v %v", again, err)
		}
	})

	t.Run("AC2 reopen clears completed_at", func(t *testing.T) {
		open, err := s.Reopen(ctx, alice, td.ID)
		if err != nil || open.Status != StatusPending || open.CompletedAt != nil {
			t.Fatalf("reopen: %+v %v", open, err)
		}
		stored, _ := s.Get(ctx, alice, td.ID)
		if stored.CompletedAt != nil {
			t.Fatal("completed_at still stored")
		}
	})
}

// seedListFeature creates the same dataset as features/todo/list.feature, in order.
func seedListFeature(t *testing.T, s Service, user string) {
	t.Helper()
	rows := []struct {
		title, prio, status, due, tags string
	}{
		{"Buy milk", "high", "pending", "2027-01-10T10:00:00Z", "home,shopping"},
		{"Write report", "medium", "completed", "2027-01-05T10:00:00Z", "work"},
		{"Book dentist", "low", "pending", "", "health"},
		{"Fix bike", "high", "completed", "2027-01-20T10:00:00Z", "home"},
		{"Prepare slides", "medium", "pending", "2027-01-15T10:00:00Z", "work"},
	}
	for _, r := range rows {
		in := CreateInput{Title: r.title, Priority: r.prio, Tags: strings.Split(r.tags, ",")}
		if r.due != "" {
			in.DueDate = ptr(r.due)
		}
		td := mustCreate(t, s, user, in)
		if r.status == StatusCompleted {
			if _, err := s.Complete(ctx, user, td.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func titles(items []Todo) string {
	out := make([]string, len(items))
	for i, td := range items {
		out[i] = td.Title
	}
	return strings.Join(out, ", ")
}

// US-T6, US-T7, US-T8 — same expectations as features/todo/list.feature.
func TestList(t *testing.T) {
	s := newService(t)
	seedListFeature(t, s, alice)

	cases := []struct {
		name   string
		p      ListParams
		titles string
		total  int
	}{
		{"default newest first", ListParams{}, "Prepare slides, Fix bike, Book dentist, Write report, Buy milk", 5},
		{"page 2 of size 2", ListParams{Page: "2", PageSize: "2"}, "Book dentist, Write report", 5},
		{"page past the end", ListParams{Page: "10", PageSize: "2"}, "", 5},
		{"status=pending", ListParams{Status: "pending"}, "Prepare slides, Book dentist, Buy milk", 3},
		{"status=completed", ListParams{Status: "completed"}, "Fix bike, Write report", 2},
		{"priority=high", ListParams{Priority: "high"}, "Fix bike, Buy milk", 2},
		{"tag=home", ListParams{Tag: "home"}, "Fix bike, Buy milk", 2},
		{"tag is case-insensitive", ListParams{Tag: "HOME"}, "Fix bike, Buy milk", 2},
		{"tag=work and pending", ListParams{Tag: "work", Status: "pending"}, "Prepare slides", 1},
		{"due_before", ListParams{DueBefore: "2027-01-12T00:00:00Z"}, "Write report, Buy milk", 2},
		{"due_after", ListParams{DueAfter: "2027-01-12T00:00:00Z"}, "Prepare slides, Fix bike", 2},
		{"q is case-insensitive", ListParams{Q: "MILK"}, "Buy milk", 1},
		{"q escapes LIKE wildcards", ListParams{Q: "%"}, "", 0},
		{"created_at asc", ListParams{Sort: "created_at", Order: "asc"}, "Buy milk, Write report, Book dentist, Fix bike, Prepare slides", 5},
		{"due_date asc, nulls last", ListParams{Sort: "due_date", Order: "asc"}, "Write report, Buy milk, Prepare slides, Fix bike, Book dentist", 5},
		{"due_date desc, nulls last", ListParams{Sort: "due_date", Order: "desc"}, "Fix bike, Prepare slides, Buy milk, Write report, Book dentist", 5},
		{"priority desc by meaning", ListParams{Sort: "priority", Order: "desc"}, "Fix bike, Buy milk, Prepare slides, Write report, Book dentist", 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := s.List(ctx, alice, c.p)
			if err != nil {
				t.Fatal(err)
			}
			if got := titles(res.Items); got != c.titles || res.Total != c.total {
				t.Fatalf("got %q (total %d), want %q (total %d)", got, res.Total, c.titles, c.total)
			}
		})
	}

	t.Run("defaults are reported", func(t *testing.T) {
		res, _ := s.List(ctx, alice, ListParams{})
		if res.Page != 1 || res.PageSize != 20 {
			t.Fatalf("page %d size %d", res.Page, res.PageSize)
		}
	})

	bad := map[string]ListParams{
		"page=0":          {Page: "0"},
		"page=abc":        {Page: "abc"},
		"page_size=0":     {PageSize: "0"},
		"page_size=101":   {PageSize: "101"},
		"status=done":     {Status: "done"},
		"priority=urgent": {Priority: "urgent"},
		"due_before bad":  {DueBefore: "yesterday"},
		"sort=colour":     {Sort: "colour"},
		"order=up":        {Order: "up"},
	}
	for name, p := range bad {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := s.List(ctx, alice, p)
			wantKind(t, err, apperr.BadRequest)
		})
	}
}

// US-T9
func TestTags(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, alice, CreateInput{Title: "Buy milk", Tags: []string{"home", "shopping"}})
	mustCreate(t, s, alice, CreateInput{Title: "Fix bike", Tags: []string{"home"}})
	last := mustCreate(t, s, alice, CreateInput{Title: "Write report", Tags: []string{"work"}})
	mustCreate(t, s, bob, CreateInput{Title: "Bob's", Tags: []string{"bob-only"}})

	got, err := s.Tags(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	want := []TagCount{{"home", 2}, {"shopping", 1}, {"work", 1}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}

	t.Run("unused tags disappear", func(t *testing.T) {
		_ = s.Delete(ctx, alice, last.ID)
		got, _ := s.Tags(ctx, alice)
		for _, tc := range got {
			if tc.Name == "work" {
				t.Fatal("work still listed")
			}
		}
	})
}

// US-T10
func TestPrivacy(t *testing.T) {
	s := newService(t)
	secret := mustCreate(t, s, alice, CreateInput{Title: "Alice's secret plan"})
	mustCreate(t, s, bob, CreateInput{Title: "Bob's groceries"})

	t.Run("AC1 list shows only my todos", func(t *testing.T) {
		res, _ := s.List(ctx, bob, ListParams{})
		if titles(res.Items) != "Bob's groceries" || res.Total != 1 {
			t.Fatalf("bob sees %q", titles(res.Items))
		}
	})

	t.Run("AC2 every action on another user's todo is NotFound", func(t *testing.T) {
		_, err := s.Get(ctx, bob, secret.ID)
		wantKind(t, err, apperr.NotFound)
		_, err = s.Update(ctx, bob, secret.ID, UpdateInput{Title: ptr("hacked")})
		wantKind(t, err, apperr.NotFound)
		wantKind(t, s.Delete(ctx, bob, secret.ID), apperr.NotFound)
		_, err = s.Complete(ctx, bob, secret.ID)
		wantKind(t, err, apperr.NotFound)
		_, err = s.Reopen(ctx, bob, secret.ID)
		wantKind(t, err, apperr.NotFound)

		still, err := s.Get(ctx, alice, secret.ID)
		if err != nil || still.Title != "Alice's secret plan" || still.Status != StatusPending {
			t.Fatalf("alice's todo changed: %+v %v", still, err)
		}
	})
}
