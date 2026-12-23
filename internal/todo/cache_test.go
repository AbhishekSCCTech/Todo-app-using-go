package todo

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/go-kit/log"
)

// memCache is an in-memory ListCache with the same versioning rules as the Valkey one.
type memCache struct {
	mu      sync.Mutex
	ver     map[string]int
	entries map[string][]byte
	broken  bool
}

func newMemCache() *memCache { return &memCache{ver: map[string]int{}, entries: map[string][]byte{}} }

var errDown = errors.New("valkey down")

func (m *memCache) Version(_ context.Context, uid string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken {
		return "", errDown
	}
	return strconv.Itoa(m.ver[uid]), nil
}

func (m *memCache) Get(_ context.Context, uid, ver, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.entries[listKey(uid, ver, key)], nil
}

func (m *memCache) Set(_ context.Context, uid, ver, key string, v []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[listKey(uid, ver, key)] = v
	return nil
}

func (m *memCache) Invalidate(_ context.Context, uid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken {
		return errDown
	}
	m.ver[uid]++
	return nil
}

// countingService counts List calls that reach the "database" and can run a hook mid-query.
type countingService struct {
	Service
	lists  int
	during func()
}

func (c *countingService) List(ctx context.Context, uid string, p ListParams) (ListResult, error) {
	c.lists++
	if c.during != nil {
		c.during()
	}
	return c.Service.List(ctx, uid, p)
}

func newCached(t *testing.T) (Service, *countingService, *memCache) {
	inner := &countingService{Service: newService(t)}
	cache := newMemCache()
	return CachingMiddleware(cache, log.NewNopLogger())(inner), inner, cache
}

// US-T11
func TestCachingMiddleware(t *testing.T) {
	t.Run("AC1 a repeated identical list is served from the cache", func(t *testing.T) {
		s, inner, _ := newCached(t)
		mustCreate(t, s, alice, CreateInput{Title: "a"})
		_, _ = s.List(ctx, alice, ListParams{})
		res, _ := s.List(ctx, alice, ListParams{})
		if inner.lists != 1 || res.Total != 1 {
			t.Fatalf("db lists = %d, total = %d", inner.lists, res.Total)
		}
		_, _ = s.List(ctx, alice, ListParams{Status: "pending"})
		if inner.lists != 2 {
			t.Fatal("different params must not share a cache entry")
		}
	})

	t.Run("AC2 every write makes the next list fresh", func(t *testing.T) {
		s, _, _ := newCached(t)
		td := mustCreate(t, s, alice, CreateInput{Title: "a"})
		steps := []struct {
			name  string
			write func()
			want  int // pending total after the write
		}{
			{"create", func() { mustCreate(t, s, alice, CreateInput{Title: "b"}) }, 2},
			{"complete", func() { _, _ = s.Complete(ctx, alice, td.ID) }, 1},
			{"reopen", func() { _, _ = s.Reopen(ctx, alice, td.ID) }, 2},
			{"delete", func() { _ = s.Delete(ctx, alice, td.ID) }, 1},
		}
		for _, st := range steps {
			_, _ = s.List(ctx, alice, ListParams{Status: "pending"}) // warm the cache
			st.write()
			res, _ := s.List(ctx, alice, ListParams{Status: "pending"})
			if res.Total != st.want {
				t.Fatalf("after %s: total %d, want %d (stale cache)", st.name, res.Total, st.want)
			}
		}
	})

	t.Run("AC2 update invalidates too", func(t *testing.T) {
		s, _, _ := newCached(t)
		td := mustCreate(t, s, alice, CreateInput{Title: "old"})
		_, _ = s.List(ctx, alice, ListParams{})
		_, _ = s.Update(ctx, alice, td.ID, UpdateInput{Title: ptr("new")})
		res, _ := s.List(ctx, alice, ListParams{})
		if res.Items[0].Title != "new" {
			t.Fatal("stale title after update")
		}
	})

	t.Run("a write during a slow list query cannot leave stale data cached", func(t *testing.T) {
		s, inner, cache := newCached(t)
		mustCreate(t, s, alice, CreateInput{Title: "a"})
		// While the first List is "reading the database", another request writes.
		inner.during = func() {
			inner.during = nil
			_ = cache.Invalidate(ctx, alice)
		}
		_, _ = s.List(ctx, alice, ListParams{})
		_, _ = s.List(ctx, alice, ListParams{})
		if inner.lists != 2 {
			t.Fatal("result read before the write was served after it")
		}
	})

	t.Run("failed writes do not invalidate", func(t *testing.T) {
		s, inner, _ := newCached(t)
		_, _ = s.List(ctx, alice, ListParams{})
		_, _ = s.Create(ctx, alice, CreateInput{}) // validation error
		_, _ = s.List(ctx, alice, ListParams{})
		if inner.lists != 1 {
			t.Fatal("cache was invalidated by a failed write")
		}
	})

	t.Run("AC3 cache down: lists and writes still work from SQLite", func(t *testing.T) {
		s, inner, cache := newCached(t)
		cache.broken = true
		mustCreate(t, s, alice, CreateInput{Title: "a"})
		res, err := s.List(ctx, alice, ListParams{})
		if err != nil || res.Total != 1 || inner.lists != 1 {
			t.Fatalf("got %+v %v", res, err)
		}
	})
}
