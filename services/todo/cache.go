package todo

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"
)

// cacheOpTimeout bounds every Valkey call so an unreachable Valkey adds at
// most this much latency before the request falls back to SQLite.
const cacheOpTimeout = 250 * time.Millisecond

// Cache is the Valkey read cache for todos (D-007). Keys are versioned per
// user: a write bumps todos:ver:{uid}, which makes every cached item and list
// of that user unreachable at once; old keys expire by TTL. A global epoch
// prefixes every version (see Version) so that invalidations lost during a
// Valkey outage cannot resurface stale entries afterwards.
//
//	todos:epoch                           global epoch (missing = 0)
//	todos:ver:{uid}                       per-user version (missing = 0)
//	todo:{uid}:v{epoch}.{ver}:{id}        one todo
//	todos:{uid}:v{epoch}.{ver}:{query}    one list page
//
// Every method is fail-open: a Valkey error is logged as a warning and
// treated as a miss, never as a request failure. A nil *Cache is a valid,
// disabled cache.
type Cache struct {
	client valkey.Client
	ttl    time.Duration
	log    *slog.Logger
	// lostInvalidations counts failed INCRs of user versions since the last
	// epoch bump. While it is non-zero, entries cached before a failure may
	// be stale, so no request may use the cache without bumping the epoch.
	lostInvalidations atomic.Int64
}

// NewValkeyClient connects to Valkey at addr. ForceSingleClient makes it
// return a usable client together with the dial error when Valkey is down at
// startup; the client reconnects on later commands (fail-open). The client
// is nil only for an invalid configuration.
func NewValkeyClient(addr string) (valkey.Client, error) {
	return valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{addr},
		ForceSingleClient: true,
		DisableCache:      true, // server-side cache only, no client tracking
		DisableRetry:      true, // fall back to SQLite instead of retrying
		Dialer:            net.Dialer{Timeout: time.Second},
	})
}

// NewCache returns a cache using client with entries living for ttl.
func NewCache(client valkey.Client, ttl time.Duration, log *slog.Logger) *Cache {
	return &Cache{client: client, ttl: ttl, log: log}
}

const epochKey = "todos:epoch"

func versionKey(uid int64) string { return fmt.Sprintf("todos:ver:%d", uid) }

func itemKey(uid int64, ver string, id int64) string {
	return fmt.Sprintf("todo:%d:v%s:%d", uid, ver, id)
}

func listKey(uid int64, ver, query string) string {
	return fmt.Sprintf("todos:%d:v%s:%s", uid, ver, query)
}

func (c *Cache) warn(ctx context.Context, op string, err error) {
	c.log.WarnContext(ctx, "valkey unavailable, falling back to SQLite", "op", op, "err", err)
}

// Version returns the user's cache version "{epoch}.{ver}". ok is false
// when the cache is disabled or Valkey failed; the caller must then skip the
// cache entirely. Read it before reading SQLite, so data cached under it is
// never older than the version.
//
// After a lost invalidation it first bumps the global epoch, which retires
// every cached entry of every user, before the cache is trusted again.
func (c *Cache) Version(ctx context.Context, uid int64) (ver string, ok bool) {
	if c == nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	// The counter is cleared only after a successful bump, and only if no new
	// failure arrived meanwhile, so concurrent requests never read under the
	// old epoch while a bump is pending.
	if n := c.lostInvalidations.Load(); n > 0 {
		if err := c.client.Do(ctx, c.client.B().Incr().Key(epochKey).Build()).Error(); err != nil {
			c.warn(ctx, "epoch", err)
			return "", false
		}
		c.lostInvalidations.CompareAndSwap(n, 0)
		c.log.InfoContext(ctx, "valkey back after lost invalidations, started a new cache epoch")
	}
	vals, err := c.client.Do(ctx, c.client.B().Mget().Key(epochKey, versionKey(uid)).Build()).ToArray()
	if err != nil {
		c.warn(ctx, "version", err)
		return "", false
	}
	parts := [2]string{"0", "0"}
	for i, v := range vals {
		s, err := v.ToString()
		if valkey.IsValkeyNil(err) {
			continue
		}
		if err != nil {
			c.warn(ctx, "version", err)
			return "", false
		}
		parts[i] = s
	}
	return parts[0] + "." + parts[1], true
}

// Get decodes the JSON value at key into dst and reports whether it was a hit.
func (c *Cache) Get(ctx context.Context, key string, dst any) bool {
	if c == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	b, err := c.client.Do(ctx, c.client.B().Get().Key(key).Build()).AsBytes()
	if valkey.IsValkeyNil(err) {
		return false
	}
	if err == nil {
		err = json.Unmarshal(b, dst)
	}
	if err != nil {
		c.warn(ctx, "get", err)
		return false
	}
	return true
}

// Set stores v as JSON at key with the cache TTL.
func (c *Cache) Set(ctx context.Context, key string, v any) {
	if c == nil {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		c.warn(ctx, "set", err)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	if err := c.client.Do(ctx, c.client.B().Set().Key(key).Value(valkey.BinaryString(b)).Ex(c.ttl).Build()).Error(); err != nil {
		c.warn(ctx, "set", err)
	}
}

// Invalidate bumps the user's version so all their cached items and lists
// are stale. Call it after every successful write. If the bump fails, the
// next Version call starts a new epoch before using the cache again.
func (c *Cache) Invalidate(ctx context.Context, uid int64) {
	if c == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	if err := c.client.Do(ctx, c.client.B().Incr().Key(versionKey(uid)).Build()).Error(); err != nil {
		c.lostInvalidations.Add(1)
		c.warn(ctx, "invalidate", err)
	}
}

// Ping checks that Valkey answers, for /readyz.
func (c *Cache) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	return c.client.Do(ctx, c.client.B().Ping().Build()).Error()
}
