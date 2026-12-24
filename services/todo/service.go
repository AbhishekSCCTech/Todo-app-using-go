// Package todo is the todo service: per-user CRUD with completion,
// pagination, filtering, search and sorting, backed by SQLite with a Valkey
// read cache.
package todo

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

// Limits and list defaults (AC-008, AC-009, AC-013, AC-015).
const (
	MaxTitleLen       = 200
	MaxDescriptionLen = 2000
	DefaultPage       = 1
	DefaultPageSize   = 20
	MaxPageSize       = 100
	DefaultSort       = "-created_at"
)

// timeLayout is RFC 3339 in UTC with a fixed nine-digit fraction. Unlike
// time.RFC3339Nano it never drops trailing zeros, so the stored text sorts in
// time order (needed by the created_at/updated_at sorts). time.RFC3339Nano
// parses it.
const timeLayout = "2006-01-02T15:04:05.000000000Z07:00"

// Change events stored in todo_events.
const (
	EventCreated   = "created"
	EventUpdated   = "updated"
	EventCompleted = "completed"
	EventReopened  = "reopened"
)

// Todo is a user's todo item.
type Todo struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"user_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Completed   bool    `json:"completed"`
	CompletedAt *string `json:"completed_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// Patch is a partial update; nil fields stay unchanged.
type Patch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Completed   *bool   `json:"completed"`
}

// ListQuery selects one page of a user's todos.
type ListQuery struct {
	Page      int
	PageSize  int
	Completed *bool  // nil = any state
	Q         string // substring of title or description, case-insensitive
	Sort      string // a key of orderBy
}

// cacheKey is a canonical form of the query for list cache keys.
func (q ListQuery) cacheKey() string {
	completed := ""
	if q.Completed != nil {
		completed = strconv.FormatBool(*q.Completed)
	}
	return fmt.Sprintf("page=%d&page_size=%d&completed=%s&q=%s&sort=%s",
		q.Page, q.PageSize, completed, url.QueryEscape(q.Q), q.Sort)
}

// Page is one page of todos. Total counts all matches across pages.
type Page struct {
	Items    []Todo `json:"items"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	Total    int    `json:"total"`
}

// Service manages todos. userID is always the authenticated caller; a todo
// of another user behaves exactly like a missing one (404).
type Service interface {
	Create(ctx context.Context, userID int64, title, description string) (Todo, error)
	Get(ctx context.Context, userID, id int64) (Todo, error)
	List(ctx context.Context, userID int64, q ListQuery) (Page, error)
	Update(ctx context.Context, userID, id int64, p Patch) (Todo, error)
	Delete(ctx context.Context, userID, id int64) error
}

type service struct {
	repo  SQLRepository
	cache *Cache // nil disables caching
	now   func() time.Time
}

// NewService returns the todo service. cache may be nil (no caching).
func NewService(repo SQLRepository, cache *Cache) Service {
	return &service{repo: repo, cache: cache, now: time.Now}
}

var errNotFound = httpx.NotFound("todo not found")

func (s *service) timestamp() string { return s.now().UTC().Format(timeLayout) }

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", httpx.Validation("title is required")
	}
	if utf8.RuneCountInString(title) > MaxTitleLen {
		return "", httpx.Validation(fmt.Sprintf("title must be at most %d characters", MaxTitleLen))
	}
	return title, nil
}

func validateDescription(d string) error {
	if utf8.RuneCountInString(d) > MaxDescriptionLen {
		return httpx.Validation(fmt.Sprintf("description must be at most %d characters", MaxDescriptionLen))
	}
	return nil
}

func (s *service) Create(ctx context.Context, userID int64, title, description string) (Todo, error) {
	title, err := validateTitle(title)
	if err != nil {
		return Todo{}, err
	}
	if err := validateDescription(description); err != nil {
		return Todo{}, err
	}
	now := s.timestamp()
	t, err := s.repo.Create(ctx, Todo{UserID: userID, Title: title, Description: description, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return Todo{}, err
	}
	s.cache.Invalidate(ctx, userID)
	return t, nil
}

func (s *service) Get(ctx context.Context, userID, id int64) (Todo, error) {
	ver, cached := s.cache.Version(ctx, userID)
	key := itemKey(userID, ver, id)
	var t Todo
	if cached && s.cache.Get(ctx, key, &t) {
		return t, nil
	}
	t, err := s.repo.Get(ctx, userID, id)
	if errors.Is(err, ErrNotFound) {
		return Todo{}, errNotFound
	}
	if err != nil {
		return Todo{}, err
	}
	if cached {
		s.cache.Set(ctx, key, t)
	}
	return t, nil
}

// validateListQuery checks ranges and the sort whitelist (AC-013, AC-015).
func validateListQuery(q ListQuery) error {
	if q.Page < 1 {
		return httpx.Validation("page must be at least 1")
	}
	if q.PageSize < 1 || q.PageSize > MaxPageSize {
		return httpx.Validation(fmt.Sprintf("page_size must be between 1 and %d", MaxPageSize))
	}
	if _, ok := orderBy[q.Sort]; !ok {
		return httpx.Validation("sort must be one of created_at, -created_at, title, -title, updated_at, -updated_at")
	}
	return nil
}

func (s *service) List(ctx context.Context, userID int64, q ListQuery) (Page, error) {
	if err := validateListQuery(q); err != nil {
		return Page{}, err
	}
	ver, cached := s.cache.Version(ctx, userID)
	key := listKey(userID, ver, q.cacheKey())
	var p Page
	if cached && s.cache.Get(ctx, key, &p) {
		return p, nil
	}
	items, total, err := s.repo.List(ctx, userID, q)
	if err != nil {
		return Page{}, err
	}
	p = Page{Items: items, Page: q.Page, PageSize: q.PageSize, Total: total}
	if cached {
		s.cache.Set(ctx, key, p)
	}
	return p, nil
}

// eventFor is the todo_events entry for a patch: setting completed records
// completed or reopened, any other change records updated.
func eventFor(p Patch) string {
	switch {
	case p.Completed == nil:
		return EventUpdated
	case *p.Completed:
		return EventCompleted
	default:
		return EventReopened
	}
}

// validatePatch trims and checks the provided fields (AC-009).
func validatePatch(p Patch) (Patch, error) {
	if p.Title == nil && p.Description == nil && p.Completed == nil {
		return Patch{}, httpx.Validation("at least one of title, description, completed is required")
	}
	if p.Title != nil {
		title, err := validateTitle(*p.Title)
		if err != nil {
			return Patch{}, err
		}
		p.Title = &title
	}
	if p.Description != nil {
		if err := validateDescription(*p.Description); err != nil {
			return Patch{}, err
		}
	}
	return p, nil
}

func (s *service) Update(ctx context.Context, userID, id int64, p Patch) (Todo, error) {
	p, err := validatePatch(p)
	if err != nil {
		return Todo{}, err
	}
	t, err := s.repo.Update(ctx, userID, id, p, eventFor(p), s.timestamp())
	if errors.Is(err, ErrNotFound) {
		return Todo{}, errNotFound
	}
	if err != nil {
		return Todo{}, err
	}
	s.cache.Invalidate(ctx, userID)
	return t, nil
}

func (s *service) Delete(ctx context.Context, userID, id int64) error {
	err := s.repo.Delete(ctx, userID, id)
	if errors.Is(err, ErrNotFound) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	s.cache.Invalidate(ctx, userID)
	return nil
}
