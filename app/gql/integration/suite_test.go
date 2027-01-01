package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/orlangure/gnomock"
	"github.com/orlangure/gnomock/preset/postgres"

	// register the migration file source and the pgx stdlib driver, mirroring
	// the blank imports in app/gql/main.go.
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/riyadennis/identity-server/app/gql/graph"
	"github.com/riyadennis/identity-server/internal/business"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
)

const (
	// gnomock's postgres preset interpolates these straight into CREATE
	// DATABASE/USER statements without quoting, so they must be valid unquoted
	// SQL identifiers (no hyphens). The app simply connects with whatever we set.
	testDBUser = "identity"
	testDBName = "identity"
	testPort   = "8097"

	// adminEmail seeds an admin via business.BootstrapAdmin, the same path the
	// REST entry point uses; admin steps log in as this user with adminPassword.
	adminEmail = "admin@identity.test"

	bootTimeout = 15 * time.Second
)

var (
	// pgContainer is started once per test binary and stopped in TestMain.
	pgContainer *gnomock.Container
	serverOnce  sync.Once
	bootErr     error

	// adminPassword and testDBPass are generated at runtime (never source
	// literals) so the repo carries no credential-shaped strings for secret
	// scanners to flag. BootstrapAdmin and the admin login step share
	// adminPassword; the gnomock Postgres user is created with testDBPass.
	adminPassword string
	testDBPass    string
)

func init() {
	godog.BindCommandLineFlags("godog.", &opts)
}

// randomSecret returns a random, non-sensitive value for ephemeral test
// credentials. Generating it at runtime keeps credential-shaped literals out of
// the source tree.
func randomSecret() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "it-" + hex.EncodeToString(b)
}

// TestMain stops the shared Postgres container after all suites have run.
func TestMain(m *testing.M) {
	code := m.Run()
	if pgContainer != nil {
		_ = gnomock.Stop(pgContainer)
	}
	os.Exit(code)
}

// ensureDocker makes the suite runnable under plain `go test ./...` across
// environments. It honours an explicit DOCKER_HOST, otherwise prefers the
// standard Linux/CI socket, and falls back to the Docker Desktop socket on
// macOS (which gnomock does not probe by default). It returns false when no
// daemon socket can be found, so the caller can skip rather than fail.
func ensureDocker() bool {
	if os.Getenv("DOCKER_HOST") != "" {
		return true
	}
	if _, err := os.Stat("/var/run/docker.sock"); err == nil {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil {
		sock := filepath.Join(home, ".docker", "run", "docker.sock")
		if _, err := os.Stat(sock); err == nil {
			os.Setenv("DOCKER_HOST", "unix://"+sock)
			return true
		}
	}
	return false
}

// runSuite executes a single feature file against the shared in-process server.
func runSuite(t *testing.T, name, featurePath string, initializer func(*godog.ScenarioContext)) {
	t.Helper()
	if !ensureDocker() {
		t.Skip("Docker is not available; skipping GraphQL integration suite")
	}

	status := godog.TestSuite{
		Name:                name,
		ScenarioInitializer: initializer,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{featurePath},
			TestingT: t,
		},
	}.Run()
	if status != 0 {
		t.Errorf("%s: failed to run tests, got status %d", name, status)
	}
}

// startServer boots a throwaway Postgres, points the app's env-driven config at
// it, generates signing keys, seeds an admin, and starts the GraphQL server
// in-process using the same wiring as app/gql/main.go. It runs at most once per
// test binary; both the user and admin suites share the result.
func startServer() error {
	adminPassword = randomSecret()
	testDBPass = randomSecret()

	container, err := gnomock.Start(
		postgres.Preset(
			postgres.WithUser(testDBUser, testDBPass),
			postgres.WithDatabase(testDBName),
		),
		gnomock.WithContainerName("identity-server-it-postgres"),
	)
	if err != nil {
		return fmt.Errorf("failed to start postgres: %w", err)
	}
	pgContainer = container

	host, port, err := net.SplitHostPort(container.DefaultAddress())
	if err != nil {
		return err
	}

	keyDir, err := os.MkdirTemp("", "identity-keys-")
	if err != nil {
		return err
	}
	if err := foundation.GenerateKeys(
		filepath.Join(keyDir, "private.pem"),
		filepath.Join(keyDir, "public.pem"),
	); err != nil {
		return fmt.Errorf("failed to generate keys: %w", err)
	}

	// MIGRATION_PATH is relative to this package (app/gql/integration).
	env := map[string]string{
		"POSTGRES_HOST":     host,
		"POSTGRES_PORT":     port,
		"POSTGRES_USERNAME": testDBUser,
		"POSTGRES_PASSWORD": testDBPass,
		"POSTGRES_DATABASE": testDBName,
		"POSTGRES_SSLMODE":  "disable",
		"MIGRATION_PATH":    "../../../migrations",
		"KEY_PATH":          keyDir + string(os.PathSeparator),
		"ISSUER":            "riya-dennis",
		"AUDIENCE":          "pbac",
		"TOKEN_TTL":         "1h",
		"GRAPHQL_PORT":      testPort,
	}
	for k, v := range env {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}

	logger := foundation.NewLogger()
	st, auth, err := store.SetUpPostgres(logger)
	if err != nil {
		return fmt.Errorf("failed to set up postgres store: %w", err)
	}

	// Seed an admin the same way the REST entry point does, so admin-gated
	// resolvers have a caller whose stored role is "admin".
	if _, err := business.NewHelper(st, auth, logger).
		BootstrapAdmin(context.Background(), adminEmail, adminPassword); err != nil {
		return fmt.Errorf("failed to bootstrap admin: %w", err)
	}

	cfg := store.NewENVConfig()
	srv := graph.NewServer(logger, testPort, st, auth, cfg.Token)
	if err := srv.Start(testPort); err != nil {
		return fmt.Errorf("failed to start graphql server: %w", err)
	}

	return waitForServer(graphqlURL(), bootTimeout)
}

// ensureServer is the godog Before hook shared by every suite: it starts the
// server on first use and returns the same result to later scenarios.
func ensureServer(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
	serverOnce.Do(func() { bootErr = startServer() })
	return ctx, bootErr
}

// waitForServer polls the endpoint until it accepts a connection, so the first
// step does not race the listener coming up.
func waitForServer(url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Post(url, "application/json", nil)
		if err == nil {
			resp.Body.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("graphql server at %s did not become ready within %s", url, timeout)
}
