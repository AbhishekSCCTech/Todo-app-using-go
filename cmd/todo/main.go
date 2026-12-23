// Command todo runs the todo service.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/api"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/sqlitex"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/valkeyx"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/todo"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/todo/migrations"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	logger := log.With(log.NewLogfmtLogger(os.Stdout), "svc", "todo", "ts", log.DefaultTimestampUTC)
	if err := run(logger); err != nil {
		_ = logger.Log("msg", "fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger log.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlitex.Open(ctx, env("DB_PATH", "data/todo.db"), migrations.FS)
	if err != nil {
		return err
	}
	defer db.Close()

	vk, err := valkeyx.New(env("VALKEY_ADDR", "localhost:6379"))
	if err != nil {
		return err
	}
	defer vk.Close()

	publicPEM, err := os.ReadFile(env("JWT_PUBLIC_KEY_FILE", "keys/public.pem"))
	if err != nil {
		return err
	}
	verifier, err := authn.NewVerifier(publicPEM)
	if err != nil {
		return err
	}

	var svc todo.Service = todo.NewService(todo.NewSQLiteRepository(db))
	svc = todo.CachingMiddleware(todo.NewValkeyCache(vk), logger)(svc)
	svc = todo.LoggingMiddleware(logger)(svc)
	endpoints := todo.MakeEndpoints(svc, authn.Middleware(verifier, authn.NewValkeyDenylist(vk)))

	mux := http.NewServeMux()
	todo.RegisterRoutes(mux, endpoints, logger)
	mux.Handle("GET /healthz", httpx.Liveness())
	mux.Handle("GET /readyz", httpx.Readiness(
		httpx.Check{Name: "sqlite", Fn: db.PingContext},
		httpx.Check{Name: "valkey", Fn: valkeyx.Ping(vk)},
	))
	httpx.Docs(mux, "Todo service", api.TodoSpec)
	mux.Handle("/", httpx.NotFoundHandler())

	return httpx.Serve(ctx, env("HTTP_ADDR", ":8082"), mux, logger)
}
