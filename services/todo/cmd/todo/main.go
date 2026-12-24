// Command todo runs the todo service.
package main

import (
	"context"
	"os"
	"time"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/config"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/logging"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/server"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/sqlitedb"
	"github.com/AbhishekSCCTech/Todo-app-using-go/services/todo"
)

func main() {
	log := logging.New("todo")
	addr := config.String("TODO_ADDR", ":8082")
	dbPath := config.String("TODO_DB_PATH", "./data/todo.db")
	secret := []byte(config.MustString("JWT_SECRET"))
	cacheTTL := config.Duration("CACHE_TTL", 5*time.Minute)
	// An explicitly empty VALKEY_ADDR disables the cache, so config.String
	// (which maps empty to the default) cannot be used here.
	valkeyAddr, set := os.LookupEnv("VALKEY_ADDR")
	if !set {
		valkeyAddr = "localhost:6379"
	}

	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, dbPath)
	if err != nil {
		log.Error("open database", "path", dbPath, "err", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := sqlitedb.Migrate(ctx, db, todo.Migrations()); err != nil {
		log.Error("migrate database", "err", err)
		os.Exit(1)
	}
	log.Info("database ready", "path", dbPath)

	checks := map[string]func(context.Context) error{"sqlite": db.PingContext}
	var cache *todo.Cache
	if valkeyAddr == "" {
		log.Info("cache disabled (VALKEY_ADDR is empty)")
	} else {
		client, err := todo.NewValkeyClient(valkeyAddr)
		if client == nil {
			log.Error("create valkey client", "addr", valkeyAddr, "err", err)
			os.Exit(1)
		}
		defer client.Close()
		if err != nil {
			log.Warn("valkey unreachable at startup, serving from SQLite until it is back", "addr", valkeyAddr, "err", err)
		} else {
			log.Info("cache enabled", "addr", valkeyAddr, "ttl", cacheTTL.String())
		}
		cache = todo.NewCache(client, cacheTTL, log)
		checks["valkey"] = cache.Ping
	}

	svc := todo.NewService(todo.SQLRepository{DB: db}, cache)
	eps := todo.MakeEndpoints(svc, authjwt.Verifier{Secret: secret})
	h := todo.NewHTTPHandler(eps, checks, log)
	todo.MountDocs(h)

	if err := server.Run(ctx, addr, httpx.CORS(todo.LogRequests(log, h)), log); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}
