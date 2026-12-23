// Command auth runs the auth service.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-kit/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/AbhishekSCCTech/Todo-app-using-go/api"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/auth"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/auth/migrations"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/valkeyx"
)

const accessTokenTTL = 15 * time.Minute

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	logger := log.With(log.NewLogfmtLogger(os.Stdout), "svc", "auth", "ts", log.DefaultTimestampUTC)
	if err := run(logger); err != nil {
		_ = logger.Log("msg", "fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger log.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlitex.Open(ctx, env("DB_PATH", "data/auth.db"), migrations.FS)
	if err != nil {
		return err
	}
	defer db.Close()

	vk, err := valkeyx.New(env("VALKEY_ADDR", "localhost:6379"))
	if err != nil {
		return err
	}
	defer vk.Close()

	privatePEM, err := os.ReadFile(env("JWT_PRIVATE_KEY_FILE", "keys/private.pem"))
	if err != nil {
		return err
	}
	signer, err := authn.NewSigner(privatePEM, accessTokenTTL)
	if err != nil {
		return err
	}
	publicPEM, err := os.ReadFile(env("JWT_PUBLIC_KEY_FILE", "keys/public.pem"))
	if err != nil {
		return err
	}
	verifier, err := authn.NewVerifier(publicPEM)
	if err != nil {
		return err
	}

	svc, err := auth.NewService(auth.NewSQLiteUsers(db), auth.NewValkeyTokens(vk), signer, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	svc = auth.LoggingMiddleware(logger)(svc)
	endpoints := auth.MakeEndpoints(svc, authn.Middleware(verifier, authn.NewValkeyDenylist(vk)))

	mux := http.NewServeMux()
	auth.RegisterRoutes(mux, endpoints, logger)
	mux.Handle("GET /healthz", httpx.Liveness())
	mux.Handle("GET /readyz", httpx.Readiness(
		httpx.Check{Name: "sqlite", Fn: db.PingContext},
		httpx.Check{Name: "valkey", Fn: valkeyx.Ping(vk)},
	))
	httpx.Docs(mux, "Auth service", api.AuthSpec)
	mux.Handle("/", httpx.NotFoundHandler())

	return httpx.Serve(ctx, env("HTTP_ADDR", ":8081"), mux, logger)
}
