// Package config reads configuration from environment variables.
package config

import (
	"log/slog"
	"os"
	"time"
)

// String returns the value of key, or def when it is unset or empty.
func String(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Duration parses key as a time.Duration (e.g. "5m"). It returns def when
// key is unset or empty, and exits when the value is not a valid duration.
func Duration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		slog.Error("invalid duration in environment variable", "key", key, "value", v, "err", err)
		os.Exit(1)
	}
	return d
}

// MustString returns the value of key and exits the process when it is empty.
func MustString(key string) string {
	v := os.Getenv(key)
	if v == "" {
		slog.Error("required environment variable is not set", "key", key)
		os.Exit(1)
	}
	return v
}
