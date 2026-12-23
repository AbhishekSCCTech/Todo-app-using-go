package todo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-kit/log"
	"github.com/valkey-io/valkey-go"
)

const listCacheTTL = 60 * time.Second

// ListCache stores list responses per user under a version that every write bumps.
// Callers read Version BEFORE querying the database and Set under that same version,
// so a write that lands in between can never leave old data under the new version.
type ListCache interface {
	Version(ctx context.Context, userID string) (string, error)
	Get(ctx context.Context, userID, version, key string) ([]byte, error) // nil, nil on miss
	Set(ctx context.Context, userID, version, key string, value []byte) error
	Invalidate(ctx context.Context, userID string) error
}

// ---------- Valkey implementation ----------

type valkeyCache struct{ c valkey.Client }

func NewValkeyCache(c valkey.Client) ListCache { return &valkeyCache{c: c} }

func versionKey(userID string) string { return "todo:ver:" + userID }

func listKey(userID, version, key string) string {
	return "todo:list:" + userID + ":" + version + ":" + key
}

func (v *valkeyCache) Version(ctx context.Context, userID string) (string, error) {
	ver, err := v.c.Do(ctx, v.c.B().Get().Key(versionKey(userID)).Build()).ToString()
	if valkey.IsValkeyNil(err) {
		return "0", nil
	}
	return ver, err
}

func (v *valkeyCache) Get(ctx context.Context, userID, version, key string) ([]byte, error) {
	b, err := v.c.Do(ctx, v.c.B().Get().Key(listKey(userID, version, key)).Build()).AsBytes()
	if valkey.IsValkeyNil(err) {
		return nil, nil
	}
	return b, err
}

func (v *valkeyCache) Set(ctx context.Context, userID, version, key string, value []byte) error {
	return v.c.Do(ctx, v.c.B().Set().Key(listKey(userID, version, key)).
		Value(valkey.BinaryString(value)).Ex(listCacheTTL).Build()).Error()
}

func (v *valkeyCache) Invalidate(ctx context.Context, userID string) error {
	return v.c.Do(ctx, v.c.B().Incr().Key(versionKey(userID)).Build()).Error()
}

// ---------- caching middleware ----------

// CachingMiddleware serves repeated List calls from the cache and invalidates the
// user's entries after every successful write. Cache failures are logged and skipped:
// the list is then served straight from the database (US-T11 AC3).
func CachingMiddleware(cache ListCache, logger log.Logger) func(Service) Service {
	return func(next Service) Service { return &cachingService{Service: next, cache: cache, logger: logger} }
}

type cachingService struct {
	Service // Get and Tags pass straight through
	cache   ListCache
	logger  log.Logger
}

func paramsKey(p ListParams) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%#v", p)))
	return hex.EncodeToString(sum[:16])
}

func (c *cachingService) List(ctx context.Context, userID string, p ListParams) (ListResult, error) {
	version, err := c.cache.Version(ctx, userID)
	if err != nil {
		_ = c.logger.Log("cache", "version", "err", err)
		return c.Service.List(ctx, userID, p)
	}
	key := paramsKey(p)
	if b, err := c.cache.Get(ctx, userID, version, key); err != nil {
		_ = c.logger.Log("cache", "get", "err", err)
	} else if b != nil {
		var res ListResult
		if err := json.Unmarshal(b, &res); err == nil {
			return res, nil
		}
	}
	res, err := c.Service.List(ctx, userID, p)
	if err != nil {
		return res, err
	}
	if b, err := json.Marshal(res); err == nil {
		if err := c.cache.Set(ctx, userID, version, key, b); err != nil {
			_ = c.logger.Log("cache", "set", "err", err)
		}
	}
	return res, nil
}

func (c *cachingService) invalidate(ctx context.Context, userID string, err error) {
	if err != nil {
		return
	}
	if ierr := c.cache.Invalidate(ctx, userID); ierr != nil {
		_ = c.logger.Log("cache", "invalidate", "err", ierr)
	}
}

func (c *cachingService) Create(ctx context.Context, userID string, in CreateInput) (Todo, error) {
	t, err := c.Service.Create(ctx, userID, in)
	c.invalidate(ctx, userID, err)
	return t, err
}

func (c *cachingService) Update(ctx context.Context, userID, id string, in UpdateInput) (Todo, error) {
	t, err := c.Service.Update(ctx, userID, id, in)
	c.invalidate(ctx, userID, err)
	return t, err
}

func (c *cachingService) Delete(ctx context.Context, userID, id string) error {
	err := c.Service.Delete(ctx, userID, id)
	c.invalidate(ctx, userID, err)
	return err
}

func (c *cachingService) Complete(ctx context.Context, userID, id string) (Todo, error) {
	t, err := c.Service.Complete(ctx, userID, id)
	c.invalidate(ctx, userID, err)
	return t, err
}

func (c *cachingService) Reopen(ctx context.Context, userID, id string) (Todo, error) {
	t, err := c.Service.Reopen(ctx, userID, id)
	c.invalidate(ctx, userID, err)
	return t, err
}
