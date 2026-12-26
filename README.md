# identity-server
![Coverage](https://img.shields.io/badge/Coverage-78.8%25-brightgreen)

## Project Overview
A Go-based identity management server providing user registration, authentication, and JWT token generation. Built with a clean architecture separating business logic, storage, and HTTP handling layers.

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

## Core Components
- **Main Entry Point**: `app/auth-api/main.go` - Application startup, database connection, and server initialization
- **HTTP Handlers**: `app/auth-api/rest/` - REST API endpoints and routing
- **Server Layer**: `app/auth-api/server/` - HTTP server configuration and lifecycle management
- **Business Logic**: `business/` - Core business operations and validation
- **Database Layer**: `business/store/` - Data access, connection management, and migrations
- **Foundation**: `foundation/` - Shared utilities, middleware, and crypto operations

### Key Features
- User registration and authentication
- JWT token generation and validation
- Password hashing and validation
- Database migrations
- CORS support
- Health check endpoints (liveness/readiness)
- Postgres database integration

## Technology Stack
- **Language**: Go 1.24
- **Database**: Postgres
- **Authentication**: JWT tokens with RSA key pairs
- **HTTP Router**: go-chi/chi/v5
- **Migrations**: golang-migrate/migrate
- **Documentation**: Swagger/OpenAPI (swaggo/swag)
- **Deployment**: Docker + Kubernetes/Helm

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

## Configuration

| Variable | Default | Description |
|---|---|---|
| `REST_PORT` | none (image: `8090`) | Port of the REST server |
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

## Docker image
The root `Dockerfile` builds the REST server (`app/main.go`), exposes `8090` and expects the key pair
mounted at `/var/keys/` (e.g. from a Kubernetes Secret with `private.pem` and `public.pem`). The container
runs as the non-root `webuser`, so the mounted files must be readable by it (e.g. Secret `defaultMode: 0444`
or a matching `fsGroup`).

CI (`.github/workflows/docker-publish.yml`) pushes `linux/amd64` and `linux/arm64` images to
`public.ecr.aws/riyadennis/identity-server` using GitHub OIDC
(`arn:aws:iam::328411615730:role/github-actions-ecr`), tagged `latest` (default branch), the git tag and
`sha-<short>`. The GraphQL and gRPC images are still pushed to Docker Hub on version tags.
### Login Mutation example
```
mutation Login($input: LoginInput!) { Login(input: $input) { status accessToken expiry tokenType lastRefresh tokenTTL } }
```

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
