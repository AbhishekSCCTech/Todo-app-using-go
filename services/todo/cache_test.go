package todo

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

// syncBuffer collects log output safely across goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// newCachedService returns a service backed by SQLite and a Valkey cache on
// miniredis, plus the log output.
func newCachedService(t *testing.T) (*service, SQLRepository, *miniredis.Miniredis, *syncBuffer) {
	t.Helper()
	m := miniredis.RunT(t)
	client, err := NewValkeyClient(m.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	logs := &syncBuffer{}
	cache := NewCache(client, 5*time.Minute, slog.New(slog.NewJSONHandler(logs, nil)))
	s, repo := newTestService(t, cache)
	return s, repo, m, logs
}

func listAll(t *testing.T, s *service, uid int64) Page {
	t.Helper()
	p, err := s.List(context.Background(), uid, ListQuery{Page: 1, PageSize: 20, Sort: DefaultSort})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCacheHit(t *testing.T) {
	s, repo, m, _ := newCachedService(t)
	ctx := context.Background()
	td, _ := s.Create(ctx, 1, "Original", "")
	if _, err := s.Get(ctx, 1, td.ID); err != nil { // fills the item cache
		t.Fatal(err)
	}
	listAll(t, s, 1) // fills the list cache

	// One write so far: epoch 0 (missing), user version 1.
	if !m.Exists("todo:1:v0.1:1") || !m.Exists("todos:1:v0.1:"+(ListQuery{Page: 1, PageSize: 20, Sort: DefaultSort}).cacheKey()) || len(m.Keys()) != 3 {
		t.Fatalf("expected version, item and list keys, got %v", m.Keys())
	}
	if ttl := m.TTL("todo:1:v0.1:1"); ttl != 5*time.Minute {
		t.Errorf("item TTL = %v, want 5m", ttl)
	}

	// Change SQLite behind the service's back: reads still come from cache.
	if _, err := repo.DB.Exec(`UPDATE todos SET title = 'changed in db'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, 1, td.ID); got.Title != "Original" {
		t.Errorf("item not served from cache: %q", got.Title)
	}
	if p := listAll(t, s, 1); p.Items[0].Title != "Original" {
		t.Errorf("list not served from cache: %q", p.Items[0].Title)
	}
}

func TestCacheInvalidatedByEveryWrite(t *testing.T) {
	s, _, _, _ := newCachedService(t)
	ctx := context.Background()
	td, _ := s.Create(ctx, 1, "Buy milk", "")
	warm := func() {
		if _, err := s.Get(ctx, 1, td.ID); err != nil {
			t.Fatal(err)
		}
		listAll(t, s, 1)
	}

	warm()
	if _, err := s.Update(ctx, 1, td.ID, Patch{Title: strp("Buy bread")}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, 1, td.ID); got.Title != "Buy bread" {
		t.Errorf("item after update: %q", got.Title)
	}
	if p := listAll(t, s, 1); p.Items[0].Title != "Buy bread" {
		t.Errorf("list after update: %q", p.Items[0].Title)
	}

	warm()
	if _, err := s.Update(ctx, 1, td.ID, Patch{Completed: boolp(true)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, 1, td.ID); !got.Completed {
		t.Error("item after complete: not completed")
	}

	warm()
	if _, err := s.Create(ctx, 1, "New one", ""); err != nil {
		t.Fatal(err)
	}
	if p := listAll(t, s, 1); p.Total != 2 || p.Items[0].Title != "New one" {
		t.Errorf("list after create: total %d first %q", p.Total, p.Items[0].Title)
	}

	warm()
	if err := s.Delete(ctx, 1, td.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, 1, td.ID); err != errNotFound {
		t.Errorf("item after delete: %v", err)
	}
	if p := listAll(t, s, 1); p.Total != 1 {
		t.Errorf("list after delete: total %d", p.Total)
	}
}

func TestCachePerUser(t *testing.T) {
	s, _, m, _ := newCachedService(t)
	ctx := context.Background()
	listAll(t, s, 2) // bob's list cached
	bobVer, _ := m.Get("todos:ver:2")
	if _, err := s.Create(ctx, 1, "Alice only", ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := m.Get("todos:ver:2"); v != bobVer {
		t.Errorf("alice's write bumped bob's version: %q -> %q", bobVer, v)
	}
	if p := listAll(t, s, 2); p.Total != 0 {
		t.Errorf("bob sees %d todos", p.Total)
	}
}

func TestCacheFailOpenWhenValkeyStops(t *testing.T) {
	s, _, m, logs := newCachedService(t)
	ctx := context.Background()
	td, _ := s.Create(ctx, 1, "Before outage", "")
	listAll(t, s, 1)
	m.Close()

	start := time.Now()
	created, err := s.Create(ctx, 1, "Offline cache", "")
	if err != nil {
		t.Fatalf("create with valkey down: %v", err)
	}
	if _, err := s.Get(ctx, 1, created.ID); err != nil {
		t.Fatalf("get with valkey down: %v", err)
	}
	if p := listAll(t, s, 1); p.Total != 2 {
		t.Fatalf("list with valkey down: total %d", p.Total)
	}
	if _, err := s.Update(ctx, 1, created.ID, Patch{Completed: boolp(true)}); err != nil {
		t.Fatalf("update with valkey down: %v", err)
	}
	if err := s.Delete(ctx, 1, td.ID); err != nil {
		t.Fatalf("delete with valkey down: %v", err)
	}
	if err := s.cache.Ping(ctx); err == nil {
		t.Error("ping succeeded with valkey down")
	}
	if !strings.Contains(logs.String(), "valkey unavailable") {
		t.Errorf("no warning logged; logs: %s", logs.String())
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("fallback took %v", d)
	}

	// Valkey comes back on the same address with its old entries (the list
	// cached before the outage). The client multiplexes several connections,
	// so some may still be dead pre-outage ones and fail once each; until the
	// epoch bump succeeds the cache is skipped. Every read must be fresh, and
	// the lost invalidations must start a new epoch.
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	fresh := func() {
		t.Helper()
		if p := listAll(t, s, 1); p.Total != 1 || p.Items[0].Title != "Offline cache" || !p.Items[0].Completed {
			t.Fatalf("after restart: %+v", p)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		fresh()
		if v, _ := m.Get("todos:epoch"); v == "1" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("epoch not bumped after restart; logs: %s", logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	fresh() // now served under the new epoch
	if v, _ := m.Get("todos:epoch"); v != "1" {
		t.Errorf("epoch = %q, want 1", v)
	}
}

// While an epoch bump is pending, every read skips the cache; the
// lost-invalidation counter is cleared only after a successful bump.
func TestCacheEpochBumpPendingSkipsCache(t *testing.T) {
	s, _, m, _ := newCachedService(t)
	ctx := context.Background()
	s.cache.lostInvalidations.Add(1)
	m.SetError("down") // every command fails, so the bump cannot succeed
	for range 2 {
		if _, ok := s.cache.Version(ctx, 1); ok {
			t.Fatal("cache used while the epoch bump is pending")
		}
	}
	m.SetError("")
	if ver, ok := s.cache.Version(ctx, 1); !ok || ver != "1.0" {
		t.Errorf("Version = %q, %v; want 1.0, true", ver, ok)
	}
	if n := s.cache.lostInvalidations.Load(); n != 0 {
		t.Errorf("lostInvalidations = %d after a successful bump", n)
	}
}

func TestCacheDownAtStartup(t *testing.T) {
	m := miniredis.RunT(t)
	addr := m.Addr()
	m.Close()
	client, err := NewValkeyClient(addr)
	if client == nil {
		t.Fatalf("no client: %v", err)
	}
	defer client.Close()
	if err == nil {
		t.Error("expected a dial error")
	}
	cache := NewCache(client, time.Minute, slog.New(slog.NewTextHandler(&syncBuffer{}, nil)))
	s, _ := newTestService(t, cache)
	ctx := context.Background()
	td, err := s.Create(context.Background(), 1, "works", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, 1, td.ID); err != nil {
		t.Fatal(err)
	}
}

func TestNilCacheIsDisabled(t *testing.T) {
	var c *Cache
	ctx := context.Background()
	if _, ok := c.Version(ctx, 1); ok {
		t.Error("nil cache reported a version")
	}
	var td Todo
	if c.Get(ctx, "k", &td) {
		t.Error("nil cache hit")
	}
	c.Set(ctx, "k", td)
	c.Invalidate(ctx, 1)
}

func TestListCacheKeyIsCanonical(t *testing.T) {
	a := ListQuery{Page: 1, PageSize: 20, Q: "a&sort=title", Sort: DefaultSort}
	b := ListQuery{Page: 1, PageSize: 20, Q: "a", Sort: "title"}
	if a.cacheKey() == b.cacheKey() {
		t.Errorf("different queries share key %q", a.cacheKey())
	}
	c := ListQuery{Page: 1, PageSize: 20, Completed: boolp(false), Sort: DefaultSort}
	d := ListQuery{Page: 1, PageSize: 20, Sort: DefaultSort}
	if c.cacheKey() == d.cacheKey() {
		t.Errorf("completed=false and no filter share key %q", c.cacheKey())
	}
}
