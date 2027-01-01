# identity-server
![Coverage](https://img.shields.io/badge/Coverage-79.4%25-brightgreen)

## Project Overview
A Go-based identity management server providing user registration, authentication, role-based access
control, and JWT token generation. The same business/storage core is exposed over three transports —
REST, gRPC and GraphQL — each with its own entry point, built with a clean architecture separating
business logic, storage, and transport layers.

## Architecture

The same business/storage core is exposed over three transports — REST, gRPC and GraphQL.
Two diagrams capture how a request moves through the system (sources are the editable
`docs/*.excalidraw` files, openable at [excalidraw.com](https://excalidraw.com)).

### REST request lifecycle

A single `POST /register` from the chi middleware chain down to SQL, and the `201` (or error)
back up.

![REST request lifecycle: POST /register descends through the chi middleware chain, handler, business and store layers to the PostgreSQL identity_users table, then the response ascends through an err check to either 201 Created or an ErrorResponse](docs/request-lifecycle.png)

### Three transports, one core

How REST, gRPC and GraphQL each authenticate the same JWT differently, then converge on the
shared `validation.ValidateToken` → `business.Helper` → `Store` → PostgreSQL core.

![Three transports, one core: REST validates in route-group middleware, gRPC validates inline per-RPC from gRPC metadata, and GraphQL validates per operation name; all three converge on validation.ValidateToken, then store.Claims, store.Retrieve and PostgreSQL](docs/transport-comparison.png)

### Core Components
- **REST entry point**: `app/main.go` - REST API startup (Postgres setup, admin bootstrap, HTTP server)
- **gRPC entry point**: `app/proto/main.go` - gRPC server startup
- **GraphQL entry point**: `app/gql/main.go` - GraphQL server startup
- **REST handlers**: `app/rest/` - REST endpoints and routing
- **gRPC server**: `app/proto/identity/` - generated protobuf code and the `Identity` service
- **GraphQL server**: `app/gql/graph/` - gqlgen schema, resolvers and HTTP server
- **REST server layer**: `app/server/` - HTTP server configuration and lifecycle management
- **Business logic**: `internal/business/` - login/token management, password hashing, admin bootstrap
- **Database layer**: `internal/business/store/` - data access, connection, claims and migrations
- **Foundation**: `internal/foundation/` - shared middleware (auth, `RequireRole`), crypto, CORS, logging
- **Mocks**: `app/mocks/` - generated mocks for the `Store`/`Authenticator` interfaces

### Key Features
- User registration and authentication
- JWT generation and validation (RSA RS256)
- Role-based access control (`admin` / `user`) via a `RequireRole` middleware
- Admin bootstrap on startup from `ADMIN_EMAIL` / `ADMIN_PASSWORD`
- Token reuse/refresh backed by a `login_tokens` table
- Password hashing with bcrypt
- Database migrations (run automatically on startup)
- CORS support (HTTPS-only origins by default)
- Health check endpoints (liveness/readiness)
- PostgreSQL integration
- Three transports over one core: REST, gRPC, GraphQL

## Technology Stack
- **Language**: Go 1.25
- **Database**: PostgreSQL (`database/sql` + `jackc/pgx/v5` stdlib driver)
- **Authentication**: JWT with RSA key pairs (RS256)
- **HTTP Router**: go-chi/chi/v5
- **gRPC**: google.golang.org/grpc + protobuf
- **GraphQL**: 99designs/gqlgen + vektah/gqlparser
- **Migrations**: golang-migrate/migrate v4
- **Observability**: OpenTelemetry (`otelhttp` instrumentation)
- **Documentation**: Swagger/OpenAPI (swaggo/swag) for REST, SpectaQL for GraphQL
- **Deployment**: Docker (multi-platform buildx) + Kubernetes/Helm

## API Endpoints

### Public Endpoints
- `POST /register` - User registration
- `POST /login` - User authentication and token generation
- `GET /liveness` - Kubernetes liveness probe
- `GET /readiness` - Kubernetes readiness probe

#### Register
```bash
curl -X POST http://localhost:8090/register \
  -H "Content-Type: application/json" \
  -d '{
    "first_name": "Jane",
    "last_name": "Doe",
    "email": "jane.doe@example.com",
    "password": "SecurePassword123!",
    "company": "Acme Corp",
    "post_code": "SW1A 1AA",
    "terms": true
  }'
```

#### Login
Login uses HTTP Basic Auth (email:password):
```bash
curl -X POST http://localhost:8090/login \
  -u "jane.doe@example.com:SecurePassword123!"
```

Successful login response (`200`):
```json
{
  "status": 200,
  "access_token": "<jwt>",
  "expiry": "2026-12-01 21:43:35 +0000 UTC",
  "token_type": "Bearer",
  "last_refresh": "",
  "token_ttl": "1764625415"
}
```
`token_ttl` is the token's expiry as a Unix timestamp (string). A stored, unexpired token is returned again
on the next login only if it still verifies (issuer, audience, key) and its `email` and `role` claims match
the user's current data; otherwise a new token is issued.

Registration always creates an active user with role `user`; `role`, `active`, `created_by` and `id`
in the request body are ignored.

### Protected Endpoints (require `Authorization: Bearer <jwt>`)
- `GET /user/me` - Profile of the token's subject
- `GET /user/home` - Returns `Authorised` for a valid token
- `DELETE /admin/delete/{userID}` - User deletion (role `admin` only)
- `PUT /admin/update/{userID}` - Update a user (role `admin` only, must be the creator)

#### Current user
```bash
curl http://localhost:8090/user/me -H "Authorization: Bearer $TOKEN"
```
```json
{"id":"<uuid>","email":"jane.doe@example.com","first_name":"Jane","last_name":"Doe","role":"user"}
```
`role` is `admin` or `user` and comes from the database, so it reflects role changes before the token expires.
Errors: `401` (missing/invalid token), `404` (`user-do-not-exist`), `500` (`database-error`).

### Token claims
Tokens are RS256 JWTs signed with `${KEY_PATH}private.pem` and verified with `${KEY_PATH}public.pem`.

| Claim | Value |
|---|---|
| `iss` | `ISSUER` |
| `sub` | user id |
| `aud` | `["<AUDIENCE>"]` (default `["pbac"]`) |
| `iat` | issue time |
| `exp` | `iat` + `TOKEN_TTL` |
| `email` | user's email |
| `role` | `admin` or `user` |

Protected endpoints reject tokens with a wrong signature, issuer or audience, an expired or missing `exp`,
no `sub`, or a `role` other than `admin`/`user` (for example tokens issued before these claims existed;
logging in again issues a new one).

### Error responses
Every error is returned as `foundation.Response`:
```json
{"status": 401, "message": "token has invalid claims: token is expired", "error-code": "unauthorised"}
```
`status` repeats the HTTP status code, `message` is the error text and `error-code` is one of
`validation-failure`, `email-already-exists`, `database-error`, `password-error`, `invalid-request`,
`Token-error`, `Key-not-found`, `unauthorised`, `user-do-not-exist`. A non-admin calling `/admin/*`
gets `403` with `error-code` `unauthorised`.

### gRPC service (`Identity`)

Defined in `app/proto/identity/identity.proto` and served on `GRPC_PORT`:
- `Login(LoginRequest) returns (LoginResponse)`
- `Me(UserRequest) returns (UserResponse)` — authentication comes from gRPC metadata (the `authorization` key), not an HTTP header

### GraphQL API

Schema at `app/gql/graph/schema.graphqls`, served on `GRAPHQL_PORT` (`/graphql`, with a playground at `/`):
- **Queries**: `me`, `getUserRole`, `listUsersByRole`, `listUsers`
- **Mutations**: `Login`, `Register`, `createUser`, `assignRole`, `userActivation`, `updateUser`

`Login` and `Register` are public; every other operation requires a bearer token, and the admin
operations additionally require the `admin` role.

```graphql
mutation Login($input: LoginInput!) { Login(input: $input) { status accessToken expiry tokenType lastRefresh tokenTTL } }
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `REST_PORT` | none (image: `8090`) | Port of the REST server (`app/main.go`) |
| `GRPC_PORT` | none | Port of the gRPC server (`app/proto/main.go`) |
| `GRAPHQL_PORT` | none | Port of the GraphQL server (`app/gql/main.go`) |
| `POSTGRES_USERNAME`, `POSTGRES_PASSWORD`, `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DATABASE` | none | Postgres connection |
| `POSTGRES_SSLMODE` | `disable` | Postgres SSL mode (`disable`, `require`, `verify-full`, …) |
| `MIGRATION_PATH` | none (image: `/home/webuser/migrations`) | Folder with the SQL migrations |
| `ISSUER` | empty | `iss` claim, also required when validating tokens |
| `AUDIENCE` | `pbac` | `aud` claim; tokens without it are rejected |
| `TOKEN_TTL` | `1h` | Token lifetime as a Go duration (`15m`, `2h`); invalid values fall back to `1h` |
| `KEY_PATH` | empty (image: `/var/keys/`) | Prefix of the key files: reads `${KEY_PATH}private.pem` and `${KEY_PATH}public.pem`, so keep the trailing slash. If the private key is missing a new pair is generated there |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | none | On startup of the REST server, if both are set and no user has `ADMIN_EMAIL` (lower-cased), an active `admin` user (`Admin User`) is created. Safe to leave set; the password is never logged |
| `ALLOWED_ORIGINS` | any `http://*` / `https://*` origin | Comma-separated CORS origins, e.g. `http://localhost:5173,https://example.com`. Also applies to the GraphQL server (default `http://localhost:3000,https://yourdomain.com`) |

To Run the service locally we need .env file set with the following values:

```bash
REST_PORT="8090"
GRPC_PORT="8011"
GRAPHQL_PORT="8097"
ENV="dev"
POSTGRES_DATABASE="identity"
POSTGRES_USERNAME="username"
POSTGRES_PASSWORD="password"
POSTGRES_PORT="5432"
POSTGRES_HOST="127.0.0.1"
POSTGRES_SSLMODE="disable"
MIGRATION_PATH="migrations"
ISSUER="identity-server"
AUDIENCE="pbac"
TOKEN_TTL="1h"
KEY_PATH="./"
ALLOWED_ORIGINS="http://localhost:5173"
# optional first admin
ADMIN_EMAIL="admin@example.com"
ADMIN_PASSWORD="change-me"
```

### Running locally

Database migrations run automatically on startup. Export the environment (`source .env`) and start a
transport:
- REST: `go run app/main.go`
- gRPC: `go run app/proto/main.go`
- GraphQL: `go run app/gql/main.go`

## Docker image
The root `Dockerfile` builds the REST server (`app/main.go`), exposes `8090` and expects the key pair
mounted at `/var/keys/` (e.g. from a Kubernetes Secret with `private.pem` and `public.pem`). The container
runs as the non-root `webuser`, so the mounted files must be readable by it (e.g. Secret `defaultMode: 0444`
or a matching `fsGroup`).

CI (`.github/workflows/docker-publish.yml`) pushes `linux/amd64` and `linux/arm64` images to
`public.ecr.aws/riyadennis/identity-server` using GitHub OIDC
(`arn:aws:iam::328411615730:role/github-actions-ecr`), tagged `latest` (default branch), the git tag and
`sha-<short>`. The GraphQL and gRPC images are still pushed to Docker Hub on version tags.

## GraphQL API Documentation

The GraphQL API docs are generated using [SpectaQL](https://github.com/anvilco/spectaql) from the schema at `app/gql/graph/schema.graphqls`.

### Install SpectaQL

```bash
npm install -g spectaql
```

### Generate docs

```bash
npx spectaql app/gql/spectaql.yaml -t docs/graphql
```

This outputs static HTML documentation to the `docs/graphql/` directory.

### Preview docs locally

```bash
npx spectaql app/gql/spectaql.yaml -t docs/graphql -D
```

The `-D` flag starts a development server so you can view the docs in your browser.
