# ADR-0008: Seal the private core behind an `internal/` package

- **Status**: Accepted
- **Date**: 2027-01-01

## Context

A Go module's import path is itself a boundary: every package in the module is,
by default, importable by any other module. That makes the module's *public
surface* the full list of its packages, whether or not that was intended.

identity-server has exactly one package that is genuinely a published contract:
`app/proto/identity`. ingestion-service imports it as a Go module pinned to
`v1.0.0` (see ADR-0001, ADR-0002). Everything else — the business/storage core
(`business/`), the shared foundation (`foundation/`, crypto, CORS, middleware),
and the transport adapters (`app/rest`, `app/gql`, `app/server`) — is
implementation detail with no external importer.

Nothing enforced that split. The "these packages are private" rule lived only as
prose in the workspace `CLAUDE.md`. Any repo could `import
".../identity-server/business/store"` and couple itself to an internal type, and
the compiler would allow it — an accidental contract waiting to happen. Applying
boundary discipline at the module edge means the things that cross it (are
importable) should be only the intended contract.

## Decision

We will keep **only `app/proto/identity`** importable by code outside this
module. Every package that is not a published contract moves under `internal/`,
where Go's compiler forbids external import.

This first step moves the reusable core:

- `business/…` → `internal/business/…`
- `foundation/…` → `internal/foundation/…`

The transport adapters and entry points stay where they are for now:

- `app/rest`, `app/gql/graph`, `app/server` are the *wiring* (composition of the
  core behind a wire format), not libraries anyone would import. `app/gql/graph`
  also carries gqlgen-managed code whose layout is pinned by `gqlgen.yaml`;
  relocating it would mean config changes and regeneration for little gain.
- `app/*/main.go` are `package main` — not importable regardless of location.

`app/proto/identity` stays public **and** legally imports `internal/business/…`:
Go checks the `internal` rule against the *importing* package, and
`app/proto/identity` is inside the tree rooted at the module root. An external
consumer importing `app/proto/identity` therefore still compiles — it never names
an `internal` path itself.

The rule going forward: a new package is created under `internal/` unless it is
deliberately part of the module's published contract.

## Consequences

- The compiler now rejects any external import of the core. The public/private
  split is enforced, not just documented.
- ingestion-service is unaffected. It imports only `app/proto/identity`; the
  transitive `internal/business` dependency is a legal in-tree edge, so no new
  module version is required.
- This exposes the next boundary problem rather than fixing it:
  `app/proto/identity/server.go:11` imports `internal/business`, so the one
  public package transitively drags the entire core (and pgx, migrate) into every
  consumer's build graph. The contract is not thin. Thinning it — separating the
  generated client/types from the server implementation — is deferred follow-up
  work because it is a codegen restructure that touches the `v1.0.0` contract and
  ingestion-service.
- Relative filesystem paths in tests that reached the moved tree had to move with
  it (e.g. the RSA test fixtures under
  `internal/business/validation/testdata/`).
- Earlier ADRs (0001–0004, 0006, 0007) reference `business/` and `foundation/`
  paths; those symbols now live under `internal/`. The decisions are unchanged —
  only the directory prefix moved, so the `file.go:line` citations there are now
  approximate (add the `internal/` prefix to locate the source).
- `testcoverage.yaml` needed no edit: its path patterns are unanchored regexps, so
  e.g. `business/store/setup\.go$` still matches the relocated file.

## Alternatives considered

- **Leave everything public, rely on the `CLAUDE.md` note.** Rejected:
  documentation does not prevent accidental coupling. The whole point of a
  boundary is that it is enforced, not honoured.
- **Move the transports (`app/rest`, `app/gql`, `app/server`) under `internal/`
  too, in this change.** Deferred: it drags in gqlgen config and generated-code
  relocation for marginal benefit, since those packages aren't reusable libraries
  and their only importers are the in-repo `main` packages. Worth revisiting, but
  not worth coupling to this move.
- **Thin the published `app/proto/identity` package so it exports only the gRPC
  client/types.** The cleanest end state, but it restructures generated code and
  the cross-repo `v1.0.0` contract, so it belongs in its own coordinated change
  (see Consequences).