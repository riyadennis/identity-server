package main

import (
	"os"
	"os/signal"
	"syscall"

	// initialise migration settings.
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/riyadennis/identity-server/app/gql/graph"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
)

func main() {
	logger := foundation.NewLogger()
	err := foundation.ValidatePort(os.Getenv("GRAPHQL_PORT"))
	if err != nil {
		logger.Fatalf("invalid port: %v", os.Getenv("GRAPHQL_PORT"))
	}
	cfg := store.NewENVConfig()
	st, auth, err := store.SetUpPostgres(logger)
	if err != nil {
		logger.Fatalf("database setUp failed %v", err)
	}
	s := graph.NewServer(logger, os.Getenv("GRAPHQL_PORT"), st, auth, cfg.Token)
	signal.Notify(s.ShutDown, os.Interrupt, syscall.SIGTERM)

	err = s.Start(os.Getenv("GRAPHQL_PORT"))
	if err != nil {
		logger.Fatalf("failed to start graphQL server %v", err)
	}

	select {
	case err := <-s.ServerError:
		logger.Fatalf("graphQL server error: %v", err)
	case <-s.ShutDown:
	}
}
