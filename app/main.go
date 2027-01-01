package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	// initialise migration settings.
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/riyadennis/identity-server/app/server"

	"github.com/riyadennis/identity-server/internal/business"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
)

func main() {
	logger := foundation.NewLogger()
	cfg := store.NewENVConfig()

	st, auth, err := store.SetUpPostgres(logger)
	if err != nil {
		logger.Fatalf("database setUp failed %v", err)
	}

	// create the first admin from ADMIN_EMAIL / ADMIN_PASSWORD if it doesn't exist yet.
	_, err = business.NewHelper(st, auth, logger).BootstrapAdmin(context.Background(),
		os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
	if err != nil {
		logger.Errorf("admin bootstrap failed: %v", err)
	}

	newServer, err := server.NewServer(logger, os.Getenv("REST_PORT"))
	if err != nil {
		logger.Fatalf("server initialisation failed: %v", err)
	}
	signal.Notify(newServer.ShutDown, os.Interrupt, syscall.SIGTERM)

	defer func() {
		close(newServer.ServerError)
		close(newServer.ShutDown)
	}()

	newServer.RESTHandler(cfg.Token, st, auth)

	err = newServer.Run()
	if err != nil {
		logger.Fatalf("error running server: %v", err)
	}
}
