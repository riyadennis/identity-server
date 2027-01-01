# Identity Server - Claude Development Reference

## Project Overview
A Go-based identity management server providing user registration, authentication, role-based
access control, and JWT token generation. The same business/storage core is exposed over three
protocols — REST, gRPC, and GraphQL — each with its own entry point. Built with a clean
architecture separating business logic, storage, and transport layers.

## Architecture

### Core Components
- **REST Entry Point**: `app/main.go` - REST API startup (Postgres setup, admin bootstrap, HTTP server)
- **gRPC Entry Point**: `app/proto/main.go` - gRPC server startup
- **GraphQL Entry Point**: `app/gql/main.go` - GraphQL server startup
- **REST Handlers**: `app/rest/` - REST API endpoints and routing
- **gRPC Server**: `app/proto/identity/` - generated protobuf code and the gRPC `Identity` service
- **GraphQL Server**: `app/gql/graph/` - gqlgen schema, resolvers, and HTTP server
- **REST Server Layer**: `app/server/` - HTTP server configuration and lifecycle management
- **Business Logic**: `internal/business/` - login/token management, password hashing, admin bootstrap
- **Database Layer**: `internal/business/store/` - data access, connection management, claims, and migrations
- **Foundation**: `internal/foundation/` - shared utilities, middleware, crypto, logging, CORS
- **Mocks**: `app/mocks/` - generated mocks for the `Store`/`Authenticator` interfaces

### Key Features
- User registration and authentication
- JWT token generation and validation (RSA RS256)
- Role-based access control (`admin` / `user`) with a `RequireRole` middleware
- Admin bootstrap on startup from `ADMIN_EMAIL` / `ADMIN_PASSWORD`
- Token reuse/refresh backed by a `login_tokens` table
- Password hashing with bcrypt
- Database migrations (run automatically on startup)
- CORS support (HTTPS-only origins by default)
- Health check endpoints (liveness/readiness)
- PostgreSQL database integration
- Three transports over one core: REST, gRPC, GraphQL

## Technology Stack
- **Language**: Go 1.26
- **Database**: PostgreSQL (via `database/sql` + `jackc/pgx/v5` stdlib driver)
- **Authentication**: JWT tokens with RSA key pairs (RS256)
- **HTTP Router**: go-chi/chi/v5
- **gRPC**: google.golang.org/grpc + protobuf (proto2)
- **GraphQL**: 99designs/gqlgen + vektah/gqlparser
- **Migrations**: golang-migrate/migrate v4
- **Observability**: OpenTelemetry (`otelhttp` instrumentation)
- **Documentation**: Swagger/OpenAPI (swaggo/swag)
- **Deployment**: Docker (multi-platform buildx) + Kubernetes/Helm

## Dependencies (go.mod)
```go
require (
    github.com/99designs/gqlgen v0.17.90
    github.com/DATA-DOG/go-sqlmock v1.5.2
    github.com/go-chi/chi/v5 v5.4.0
    github.com/go-chi/cors v1.2.2
    github.com/golang-jwt/jwt/v5 v5.3.1
    github.com/golang-migrate/migrate/v4 v4.20.1
    github.com/google/uuid v1.6.0
    github.com/jackc/pgx/v5 v5.13.0
    github.com/sirupsen/logrus v1.9.4
    github.com/stretchr/testify v1.11.1
    github.com/swaggo/swag v1.16.6
    github.com/vektah/gqlparser/v2 v2.5.33
    go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.69.0
    golang.org/x/crypto v0.54.0
    google.golang.org/grpc v1.83.1
    google.golang.org/protobuf v1.36.11
)
```

## APIs

### REST Endpoints

#### Public
- `POST /register` - User registration
- `POST /login` - User authentication and token generation
- `GET /liveness` - Kubernetes liveness probe
- `GET /readiness` - Kubernetes readiness probe (checks DB)

#### Protected (require JWT, mounted under `/user`)
- `GET /user/home` - Authenticated landing endpoint
- `GET /user/me` - Profile of the token's subject

#### Admin (require JWT **and** the `admin` role, mounted under `/admin`)
- `DELETE /admin/delete/{userID}` - User deletion
- `PUT /admin/update/{userID}` - Update user data

### gRPC Service (`Identity`, see `app/proto/identity/identity.proto`)
- `Login(LoginRequest) returns (LoginResponse)`
- `Me(UserRequest) returns (UserResponse)` - authentication comes from gRPC metadata

### GraphQL Schema (`app/gql/graph/schema.graphqls`)
- **Queries**: `me`, `getUserRole(userId)`, `listUsersByRole(role)`, `listUsers`
- **Mutations**: `Login`, `Register`, `createUser`, `assignRole(userId, role)`,
  `userActivation(userId)`, `updateUser(userId, input)`

## Database Schema

PostgreSQL. Migrations live in `migrations/` and run automatically on startup. The `identity_users`
schema is built up across several migrations:

### Users Table (`identity_users`)
```sql
CREATE TABLE IF NOT EXISTS identity_users (
    id VARCHAR(64) PRIMARY KEY,
    first_name VARCHAR(100),
    last_name VARCHAR(100),
    email VARCHAR(120),
    password VARCHAR(500),
    company VARCHAR(64),
    post_code VARCHAR(64),
    terms BOOLEAN,                                    -- migration 000006 (was INTEGER)
    role VARCHAR(50) NOT NULL DEFAULT 'user',         -- migration 000003
    created_by VARCHAR(64) DEFAULT '',                -- migration 000004
    active BOOLEAN NOT NULL DEFAULT TRUE,             -- migration 000005
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()     -- maintained by set_updated_at() trigger
);
```

### Login Tokens Table (`login_tokens`)
```sql
CREATE TABLE IF NOT EXISTS login_tokens (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(100),
    token TEXT,                                       -- migration 000007 (was VARCHAR(600))
    ttl VARCHAR(120),
    expiry TIMESTAMPTZ,
    last_used TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

A shared `set_updated_at()` PL/pgSQL trigger keeps `updated_at` current on both tables.

## Configuration

### Environment Variables
Loaded from `.env` (note: entries use `export`, and `make exportEnv` sources them — there is no
godotenv autoloader).

```bash
# Ports (one per transport)
REST_PORT="8010"
GRPC_PORT="8011"
GRAPHQL_PORT="8097"

ENV="dev"

# PostgreSQL
POSTGRES_USERNAME="identity-server"
POSTGRES_PASSWORD="password"
POSTGRES_DATABASE="identity-server"
POSTGRES_PORT="5432"
POSTGRES_HOST="127.0.0.1"
POSTGRES_SSLMODE="disable"   # defaults to "disable" if unset

BASE_PATH="/"
MIGRATION_PATH="migrations"

# Token / JWT (used by all transports)
ISSUER="riya-dennis"
AUDIENCE="pbac"              # defaults to "pbac" if unset
KEY_PATH="/tmp/keys/"        # prefix; needs a trailing slash (private.pem / public.pem)
TOKEN_TTL="1h"               # Go duration, defaults to 1h if unset/invalid

# Admin bootstrap (optional; skipped if ADMIN_EMAIL is empty)
ADMIN_EMAIL="admin@example.com"
ADMIN_PASSWORD="change-me"

# CORS (optional; comma-separated, defaults to https://* only)
ALLOWED_ORIGINS="http://localhost:3000"
```

## Development Workflow

### Running Locally
1. Set up `.env` with Postgres credentials and token config
2. Ensure PostgreSQL is running and accessible (`make postgres-install` for a Helm-based Postgres)
3. Export the env: `make exportEnv` (or `source .env`)
4. Migrations run automatically on startup
5. Start a server:
   - REST: `go run app/main.go`
   - gRPC: `go run app/proto/main.go`
   - GraphQL: `go run app/gql/main.go`

### Testing
- Test files: `**/*_test.go`
- Database interactions mocked with `go-sqlmock`; interface mocks in `app/mocks/`
- Coverage gate enforced via `make check-coverage` (config in `testcoverage.yaml`); generated
  code, docs, and thin `main` packages are excluded from the coverage set
- Key test areas:
  - REST handler tests: `app/rest/*_test.go`
  - gRPC server tests: `app/proto/identity/*_test.go`
  - GraphQL resolver tests: `app/gql/graph/*_test.go`
  - Store/claims tests: `internal/business/store/*_test.go`
  - Validation tests: `internal/business/validation/validate_test.go`
  - GraphQL integration (godog/BDD): `app/gql/integration/` — boots the GraphQL
    server in-process against a throwaway Postgres (`gnomock`) and drives it over
    HTTP. `user.feature` covers Register → Login → `me`; `admin.feature` covers
    admin `listUsers`/`listUsersByRole` (incl. role filtering and a non-admin
    forbidden case), seeding an admin via `BootstrapAdmin`. Run with
    `make integration-test`; also runs
    under `go test ./...`. Requires a running Docker daemon — the suite
    auto-detects the socket (including Docker Desktop on macOS) and skips
    cleanly if Docker is unavailable. Excluded from the coverage set.

### API Collections
- `bruno/` - Bruno collections for the REST and GraphQL APIs

### Docker Build & Deploy
```bash
# Build (multi-platform, loads into local docker)
make docker-build  # docker buildx build --platform linux/amd64,linux/arm64 -t riyadennis/identity-server:1.4.0 --load .

# Push (multi-platform)
make docker-push   # docker buildx build ... --push .

# Compose
make docker-compose-up
```

### Kubernetes Deployment
```bash
# Helm deployment
make helm-install    # helm install identity ./zarf/identity
make helm-uninstall  # helm uninstall identity

# Postgres via Helm
make postgres-install  # helm install postgres bitnami/postgresql

# Minikube support
make minikube-start    # Start minikube
make service-url       # Get service URL
```

### Code Generation
```bash
make generate-proto        # regenerate gRPC/protobuf Go from identity.proto
make docs-generate         # swag init -g app/main.go (Swagger docs)
make docs-generate-proto   # protoc doc for the gRPC service
# GraphQL: gqlgen is wired as a go tool (see `tool github.com/99designs/gqlgen` in go.mod)
```

## File Structure

```
├── app/                    # Application entry points and transports
│   ├── main.go            # REST entry point
│   ├── rest/              # REST handlers, routing, endpoints
│   ├── server/            # REST HTTP server configuration
│   ├── proto/             # gRPC entry point
│   │   ├── main.go
│   │   └── identity/      # identity.proto, generated code, gRPC Identity server
│   ├── gql/               # GraphQL entry point
│   │   ├── main.go
│   │   └── graph/         # schema.graphqls, resolvers, generated code, GraphQL server
│   └── mocks/             # generated interface mocks
├── internal/              # Private core — not importable outside this module (ADR-0008)
│   ├── business/          # Business logic layer
│   │   ├── bootstrap.go   # admin bootstrap
│   │   ├── login.go       # login + token management
│   │   ├── password.go    # bcrypt hashing
│   │   ├── store/         # data access, connection, claims, migrations
│   │   └── validation/    # input validation
│   └── foundation/        # Shared utilities
│       ├── middleware/    # auth + RequireRole middleware
│       ├── keys.go        # RSA key generation
│       ├── cors.go        # CORS origin handling
│       ├── logging.go     # logrus logger
│       ├── request.go     # request utilities
│       └── response.go    # response utilities
├── docs/                 # Swagger documentation (auto-generated)
├── migrations/            # Database migration files (000001..000007)
├── bruno/                # Bruno API collections (REST + GraphQL)
├── zarf/                 # Kubernetes/Helm deployment
│   ├── identity/         # Helm chart
│   └── *.yaml           # K8s manifests
├── .github/workflows/    # GitHub Actions CI
├── Dockerfile            # Container build
├── Makefile             # Build automation
└── go.mod              # Go module definition
```

## Key Implementation Details

### Authentication Flow
1. User registers via `/register` (REST) / `Register` (GraphQL); password is hashed with bcrypt
2. User authenticates via `/login` (REST), `Login` (gRPC), or `Login` (GraphQL)
3. `business.ManageToken` checks the `login_tokens` table for an existing valid token:
   - If a valid, unexpired token exists it is reused
   - Otherwise a new RS256 JWT is signed with the RSA private key and saved with its expiry
4. Access-token claims carry `email`, `role`, issuer, audience, subject, and expiry (TTL from `TOKEN_TTL`, default 1h)
5. Protected endpoints validate the JWT with the RSA public key; admin endpoints additionally require the `admin` role

### Role-Based Access Control
- Roles are `admin` and `user` (`internal/business/store/claims.go`); the DB default is `user`
- `NormaliseRole` maps stored/GraphQL values (`ADMIN`/`USER`) to claim values case-insensitively
- `internal/foundation/middleware.RequireRole(store.RoleAdmin)` guards the `/admin` route group
- On startup `business.BootstrapAdmin` creates an active admin from `ADMIN_EMAIL`/`ADMIN_PASSWORD` if absent

### Routing Architecture (REST)
- Uses go-chi/chi/v5 with `Logger`, `Recoverer`, `RequestID`, `Timeout(60s)`, and JSON content-type middleware
- `middleware.RealIP` is intentionally omitted (X-Forwarded-For spoofing, GHSA-3fxj-6jh8-hvhx)
- Route groups by access level:
  - Public: `/register`, `/login`, `/liveness`, `/readiness`
  - `/user/*`: require JWT (`Auth` middleware)
  - `/admin/*`: require JWT **and** `admin` role (`Auth` + `RequireRole`)
- URL parameters use `{paramName}` syntax (e.g., `/admin/delete/{userID}`)
- CORS restricted to HTTPS origins by default; set `ALLOWED_ORIGINS` for local HTTP dev

### Database Connection
- PostgreSQL via `sql.Open("pgx", dsn)`; DSN built from `POSTGRES_*` env vars
- `SetUpPostgres` opens the connection, pings it, runs migrations, then returns `Store` + `Authenticator`
- golang-migrate v4 drives migrations from `MIGRATION_PATH`

### Security Features
- Password hashing with bcrypt
- JWT tokens with RSA-256 signing, configurable issuer/audience/TTL
- Role-based authorization on admin routes
- CORS middleware (HTTPS-only by default)
- Input validation and sanitization

## Common Development Tasks

### Adding New REST Endpoints
1. Define route constants in `app/rest/endpoints.go`
2. Implement the handler in the appropriate file in `app/rest/`
3. Register the route in `LoadRESTEndpoints()`, inside the correct route group
4. Add middleware as needed (`Auth`, `RequireRole`, CORS)
5. Update Swagger doc comments and regenerate with `make docs-generate`

### Adding gRPC / GraphQL Operations
- gRPC: edit `app/proto/identity/identity.proto`, run `make generate-proto`, implement in `app/proto/identity/server.go`
- GraphQL: edit `app/gql/graph/schema.graphqls`, run gqlgen, implement the resolver in `app/gql/graph/schema.resolvers.go`

### Database Changes
1. Create new migration files in `migrations/` (next sequential prefix, e.g. `000008_*`)
2. Follow the naming convention: `000008_description.up.sql` and `000008_description.down.sql`
3. Migrations run automatically on application startup

### Testing Guidelines
- Use testify for assertions
- Mock the database with go-sqlmock, or the `Store`/`Authenticator` interfaces via `app/mocks/`
- Keep coverage above the gate (`make check-coverage`)

## Build Commands

```bash
# Development (pick a transport)
go run app/main.go          # REST
go run app/proto/main.go    # gRPC
go run app/gql/main.go      # GraphQL

# Testing
go test ./...
make check-coverage

# Build
go build -o server app/main.go

# Docker
make docker-build           # riyadennis/identity-server:1.4.0 (multi-platform)
```

## Monitoring & Health Checks
- **Liveness**: `GET /liveness` - Always returns 200 OK
- **Readiness**: `GET /readiness` - Checks database connectivity
- Structured logging with logrus
- OpenTelemetry HTTP instrumentation (`otelhttp`)

## CI/CD
- GitHub Actions (`.github/workflows/`):
  - `go.yml` - build/test/coverage
  - `docker-publish.yml` - Docker Hub image publishing
  - `docker-publish-ecr.yml` - Amazon ECR image publishing
  - `ai-review.yml` - automated AI code review
- Helm chart publishing to GitHub Pages

## Notes for Future Development
- Keep CLAUDE.md in sync when protocols, env vars, or the schema change
- Consider adding rate limiting
- Implement proper secret management for production (keys, admin password)
- Add database connection pooling configuration
- Expand metrics/observability beyond HTTP tracing

## Agent skills

### Issue tracker

Issues and specs live as GitHub issues, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Five canonical triage roles mapped 1:1 to GitHub label strings. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root (created lazily by `/domain-modeling`). See `docs/agents/domain.md`.

Architecture Decision Records live in `docs/adr/` (`docs/adr/README.md` has the
conventions and index; `0000-template.md` is the template). Read ADRs that touch
the area you're about to change, and record new architecturally significant
decisions as an ADR in the same PR. Keep the rationale in the ADR and the rule in
this file.
