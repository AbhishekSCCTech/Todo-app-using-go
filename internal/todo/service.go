// Package todo is the todo service: CRUD, status changes, tags, and list
// filtering/sorting/paging for the authenticated user's own todos.
package todo

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
)

const (
	StatusPending   = "pending"
	StatusCompleted = "completed"

	maxTitle       = 200
	maxDescription = 2000
	maxTags        = 10
	defaultPage    = 1
	defaultSize    = 20
	maxPageSize    = 100
)

var (
	priorities = []string{"low", "medium", "high"}
	tagPattern = regexp.MustCompile(`^[a-z0-9-]{1,30}$`)
)

type Todo struct {
	ID          string     `json:"id"`
	UserID      string     `json:"-"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	DueDate     *time.Time `json:"due_date"`
	Tags        []string   `json:"tags"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

type CreateInput struct {
	Title       string
	Description string
	Priority    string  // "" means default (medium)
	DueDate     *string // RFC 3339; nil means none
	Tags        []string
}

// UpdateInput holds only the fields present in a PATCH body.
type UpdateInput struct {
	Title       *string
	Description *string
	Priority    *string
	DueDateSet  bool    // true when "due_date" was in the body
	DueDate     *string // nil with DueDateSet clears the due date
	Tags        *[]string
	StatusSent  bool // "status" was in the body: rejected, use complete/reopen
}

// ListParams are the raw query-string values; the service validates them.
type ListParams struct {
	Status, Priority, Tag, DueBefore, DueAfter, Q, Sort, Order, Page, PageSize string
}

// ListQuery is the validated, normalised form of ListParams used by the repository.
type ListQuery struct {
	Status, Priority, Tag string
	DueBefore, DueAfter   *time.Time
	Q                     string
	Sort                  string // created_at | due_date | priority
	Desc                  bool
	Page, PageSize        int
}

type ListResult struct {
	Items    []Todo `json:"items"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	Total    int    `json:"total"`
}

type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Service interface {
	Create(ctx context.Context, userID string, in CreateInput) (Todo, error)
	Get(ctx context.Context, userID, id string) (Todo, error)
	Update(ctx context.Context, userID, id string, in UpdateInput) (Todo, error)
	Delete(ctx context.Context, userID, id string) error
	Complete(ctx context.Context, userID, id string) (Todo, error)
	Reopen(ctx context.Context, userID, id string) (Todo, error)
	List(ctx context.Context, userID string, p ListParams) (ListResult, error)
	Tags(ctx context.Context, userID string) ([]TagCount, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service { return &service{repo: repo} }

func invalid(msg string) error { return apperr.New(apperr.Validation, msg) }

func validTitle(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n == 0 || n > maxTitle {
		return "", invalid("title is required and must be at most 200 characters")
	}
	return s, nil
}

func validDescription(s string) (string, error) {
	if utf8.RuneCountInString(s) > maxDescription {
		return "", invalid("description must be at most 2000 characters")
	}
	return s, nil
}

func validPriority(s string) (string, error) {
	if !slices.Contains(priorities, s) {
		return "", invalid("priority must be one of low, medium, high")
	}
	return s, nil
}

func validDueDate(s *string) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil, invalid("due_date must be an RFC 3339 date-time, e.g. 2027-01-15T18:00:00Z")
	}
	t = t.UTC()
	return &t, nil
}

// validTags lower-cases, de-duplicates and sorts tags, then checks the limits.
func validTags(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if !tagPattern.MatchString(t) {
			return nil, invalid("tags must be 1-30 characters of a-z, 0-9 or '-'")
		}
		out = append(out, t)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > maxTags {
		return nil, invalid("a todo can have at most 10 tags")
	}
	return out, nil
}

func (s *service) Create(ctx context.Context, userID string, in CreateInput) (Todo, error) {
	title, err := validTitle(in.Title)
	if err != nil {
		return Todo{}, err
	}
	desc, err := validDescription(in.Description)
	if err != nil {
		return Todo{}, err
	}
	if in.Priority == "" {
		in.Priority = "medium"
	}
	prio, err := validPriority(in.Priority)
	if err != nil {
		return Todo{}, err
	}
	due, err := validDueDate(in.DueDate)
	if err != nil {
		return Todo{}, err
	}
	tags, err := validTags(in.Tags)
	if err != nil {
		return Todo{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Todo{}, err
	}
	now := sqlitex.Now()
	t := Todo{
		ID: id.String(), UserID: userID, Title: title, Description: desc,
		Status: StatusPending, Priority: prio, DueDate: due, Tags: tags,
		CreatedAt: now, UpdatedAt: now,
	}
	return t, s.repo.Create(ctx, t)
}

func (s *service) Get(ctx context.Context, userID, id string) (Todo, error) {
	return s.repo.Get(ctx, userID, id)
}

func (s *service) Update(ctx context.Context, userID, id string, in UpdateInput) (Todo, error) {
	if in.StatusSent {
		return Todo{}, invalid("status cannot be changed with PATCH; use /complete or /reopen")
	}
	t, err := s.repo.Get(ctx, userID, id)
	if err != nil {
		return Todo{}, err
	}
	if in.Title != nil {
		if t.Title, err = validTitle(*in.Title); err != nil {
			return Todo{}, err
		}
	}
	if in.Description != nil {
		if t.Description, err = validDescription(*in.Description); err != nil {
			return Todo{}, err
		}
	}
	if in.Priority != nil {
		if t.Priority, err = validPriority(*in.Priority); err != nil {
			return Todo{}, err
		}
	}
	if in.DueDateSet {
		if t.DueDate, err = validDueDate(in.DueDate); err != nil {
			return Todo{}, err
		}
	}
	if in.Tags != nil {
		if t.Tags, err = validTags(*in.Tags); err != nil {
			return Todo{}, err
		}
	}
	t.UpdatedAt = sqlitex.Now()
	return t, s.repo.Update(ctx, t)
}

func (s *service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}

func (s *service) Complete(ctx context.Context, userID, id string) (Todo, error) {
	return s.setStatus(ctx, userID, id, StatusCompleted)
}

func (s *service) Reopen(ctx context.Context, userID, id string) (Todo, error) {
	return s.setStatus(ctx, userID, id, StatusPending)
}

// setStatus is idempotent: a todo already in the target status is returned unchanged.
func (s *service) setStatus(ctx context.Context, userID, id, status string) (Todo, error) {
	t, err := s.repo.Get(ctx, userID, id)
	if err != nil || t.Status == status {
		return t, err
	}
	now := sqlitex.Now()
	t.Status, t.UpdatedAt = status, now
	t.CompletedAt = nil
	if status == StatusCompleted {
		t.CompletedAt = &now
	}
	return t, s.repo.Update(ctx, t)
}

func (s *service) List(ctx context.Context, userID string, p ListParams) (ListResult, error) {
	q, err := parseListParams(p)
	if err != nil {
		return ListResult{}, err
	}
	items, total, err := s.repo.List(ctx, userID, q)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{Items: items, Page: q.Page, PageSize: q.PageSize, Total: total}, nil
}

func (s *service) Tags(ctx context.Context, userID string) ([]TagCount, error) {
	return s.repo.Tags(ctx, userID)
}

func badQuery(msg string) error { return apperr.New(apperr.BadRequest, msg) }

func parseListParams(p ListParams) (ListQuery, error) {
	q := ListQuery{Tag: strings.ToLower(p.Tag), Q: p.Q, Sort: "created_at", Desc: true, Page: defaultPage, PageSize: defaultSize}

	switch p.Status {
	case "", StatusPending, StatusCompleted:
		q.Status = p.Status
	default:
		return q, badQuery("status must be pending or completed")
	}
	if p.Priority != "" && !slices.Contains(priorities, p.Priority) {
		return q, badQuery("priority must be one of low, medium, high")
	}
	q.Priority = p.Priority

	for _, d := range []struct {
		raw  string
		dst  **time.Time
		name string
	}{{p.DueBefore, &q.DueBefore, "due_before"}, {p.DueAfter, &q.DueAfter, "due_after"}} {
		if d.raw == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, d.raw)
		if err != nil {
			return q, badQuery(d.name + " must be an RFC 3339 date-time")
		}
		t = t.UTC()
		*d.dst = &t
	}

	switch p.Sort {
	case "":
	case "created_at", "due_date", "priority":
		q.Sort = p.Sort
	default:
		return q, badQuery("sort must be one of created_at, due_date, priority")
	}
	switch p.Order {
	case "", "desc":
	case "asc":
		q.Desc = false
	default:
		return q, badQuery("order must be asc or desc")
	}

	var err error
	if q.Page, err = positiveInt(p.Page, defaultPage); err != nil {
		return q, badQuery("page must be a whole number of 1 or more")
	}
	if q.PageSize, err = positiveInt(p.PageSize, defaultSize); err != nil || q.PageSize > maxPageSize {
		return q, badQuery("page_size must be between 1 and 100")
	}
	return q, nil
}

func positiveInt(raw string, def int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, strconv.ErrRange
	}
	return n, nil
}
