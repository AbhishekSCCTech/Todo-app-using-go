// Package valkeyx creates the Valkey client used by both services.
package valkeyx

import (
	"context"

	"github.com/valkey-io/valkey-go"
)

func New(addr string) (valkey.Client, error) {
	return valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}, DisableCache: true})
}

// Ping is a readiness check.
func Ping(c valkey.Client) func(context.Context) error {
	return func(ctx context.Context) error {
		return c.Do(ctx, c.B().Ping().Build()).Error()
	}
}
