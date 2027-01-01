# ADR-0001: One business/storage core behind three transports

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

identity-server needs to serve several kinds of clients:

- the `web` UI (ui-monorepo), which talks REST through nginx;
- ingestion-service, which calls `Me()` over gRPC with a generated Go client
  pinned to `v1.0.0`;
- internal/experimental consumers that want a schema-first, field-selectable API.

Each of these has a different natural wire format (REST/JSON, gRPC/protobuf,
GraphQL). The temptation in that situation is to grow three codebases, or to let
one transport become "primary" and bolt the others on as thin proxies — both of
which cause the authentication and user-management rules to drift apart.

The authentication and user rules (bcrypt hashing, token reuse, role
normalisation, admin bootstrap) must behave identically no matter which wire a
request arrives on.

## Decision

We expose **one** business/storage core over **three independent transports**,
each with its own entry point:

- Core logic lives in `business/` (`Helper.Login`, `ManageToken`, bootstrap) and
  `business/store/` (the `Store` and `Authenticator` interfaces, claims,
  migrations). It knows nothing about HTTP, gRPC, or GraphQL.
- Transports are thin adapters that call that core:
  - REST — `app/main.go` → `app/rest/` (chi router, `LoadRESTEndpoints`)
  - gRPC — `app/proto/main.go` → `app/proto/identity/`
  - GraphQL — `app/gql/main.go` → `app/gql/graph/`

A transport may translate names and shapes (e.g. GraphQL stores roles as the
enum `ADMIN`/`USER`, normalised to claim values by `store.NormaliseRole`,
`business/store/claims.go:53`) but must not re-implement a business rule.

## Consequences

- A rule added once in `business/` is immediately correct on all three wires;
  there is no "primary" transport to keep the others in sync with.
- The `Store`/`Authenticator` interfaces (`business/store/store.go:15`) are the
  seam, which is what makes the handlers testable with the generated mocks in
  `app/mocks/` and go-sqlmock.
- The cost is three `main` packages and three sets of transport tests. Every new
  operation that should be universal has to be wired into each transport
  deliberately — the schema/proto/route all have to be touched.
- Transport-specific concerns stay at the edge: CORS and the chi middleware stack
  are REST-only (see ADR-0005); gRPC takes auth from metadata rather than an
  `Authorization` header.

## Alternatives considered

- **One transport (REST) only.** Rejected: ingestion-service wants a typed gRPC
  client, and GraphQL field selection is useful for the UI. Forcing everything
  through REST would push translation logic into clients.
- **A gateway that transcodes gRPC↔REST↔GraphQL.** Rejected as premature for a
  service this size; it adds a moving part and couples the transports' evolution.
  Three thin adapters over a shared core keep each wire independent.