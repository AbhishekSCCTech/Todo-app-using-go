package authn

import (
	"context"
	"time"

	"github.com/valkey-io/valkey-go"
)

// ValkeyDenylist stores revoked token ids as "denylist:<jti>" with a TTL equal to the
// token's remaining life, so Valkey cleans them up by itself.
type ValkeyDenylist struct {
	c valkey.Client
}

func NewValkeyDenylist(c valkey.Client) *ValkeyDenylist { return &ValkeyDenylist{c: c} }

func denyKey(jti string) string { return "denylist:" + jti }

func (d *ValkeyDenylist) Deny(ctx context.Context, jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil // already expired, nothing to revoke
	}
	return d.c.Do(ctx, d.c.B().Set().Key(denyKey(jti)).Value("1").Ex(ttl).Build()).Error()
}

func (d *ValkeyDenylist) IsDenied(ctx context.Context, jti string) (bool, error) {
	n, err := d.c.Do(ctx, d.c.B().Exists().Key(denyKey(jti)).Build()).AsInt64()
	return n == 1, err
}
