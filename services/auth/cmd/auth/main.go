// Command auth runs the auth service.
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
	"github.com/AbhishekSCCTech/Todo-app-using-go/services/auth"
)

func main() {
	log := logging.New("auth")
	addr := config.String("AUTH_ADDR", ":8081")
	dbPath := config.String("AUTH_DB_PATH", "./data/auth.db")
	secret := []byte(config.MustString("JWT_SECRET"))
	ttl := config.Duration("JWT_TTL", time.Hour)

	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, dbPath)
	if err != nil {
		log.Error("open database", "path", dbPath, "err", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := sqlitedb.Migrate(ctx, db, auth.Migrations()); err != nil {
		log.Error("migrate database", "err", err)
		os.Exit(1)
	}
	log.Info("database ready", "path", dbPath)

	svc := auth.NewService(auth.SQLRepository{DB: db}, authjwt.Issuer{Secret: secret, TTL: ttl})
	eps := auth.MakeEndpoints(svc, authjwt.Verifier{Secret: secret})
	h := auth.NewHTTPHandler(eps, db.PingContext, log)

	if err := server.Run(ctx, addr, httpx.CORS(auth.LogRequests(log, h)), log); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}
