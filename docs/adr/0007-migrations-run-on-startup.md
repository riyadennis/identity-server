# ADR-0007: Run database migrations automatically on startup

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

The `identity_users` and `login_tokens` schemas evolve over time (the
`migrations/` directory runs `000001`..`000007`). Something has to apply pending
migrations before the service serves traffic. The options are a separate
migration step (a CLI, an init container, a manual `migrate` invocation) or
having the application apply them itself at boot.

The service is deployed as a container to Kubernetes/Helm, and there are three
separate entry points (REST, gRPC, GraphQL) that all share the same schema. We
want "start the container" to be sufficient to get a correct schema, without an
out-of-band step that can be forgotten or run against the wrong database.

## Decision

Migrations run **automatically on startup**, as part of the shared Postgres
setup, using golang-migrate v4:

- `SetUpPostgres` (`business/store/setup.go:5`) connects, `Ping`s, then calls
  `Migrate(db, dbName, migrationPath)` **before** returning the `Store` and
  `Authenticator`. A migration failure aborts startup — the service never serves
  against an unmigrated schema.
- `Migrate` (`business/store/migration.go:20`) drives golang-migrate from
  `file://<MIGRATION_PATH>` via the `postgres.WithInstance` driver and runs
  `m.Up()`.
- `migrate.ErrNoChange` is treated as success (`migration.go:44`): an
  already-current schema is normal, not an error. Any other error propagates and
  fails the boot.

(golang-migrate was moved from v3 to v4 in commit `0abf9da`.)

## Consequences

- Deployment is one step: starting the container produces a correct, current
  schema. There is no separate migration job to sequence or forget.
- `MIGRATION_PATH` must point at the migration files inside the image, and the
  migrations directory ships with the container. Renaming the env var means
  updating `k8s-engine/platform`.
- **Concurrency caveat:** if several replicas (or the REST/gRPC/GraphQL entry
  points) start at once, each runs `Migrate`. golang-migrate takes an advisory
  lock so they don't apply the same migration twice, but the startup ordering is
  worth keeping in mind for multi-replica rollouts. This is a known trade-off of
  app-applied migrations, not a defect.
- Following from ADR: migrations are **append-only**. A schema change is a new
  numbered pair (`000008_*.up.sql` / `.down.sql`); never edit an applied
  migration, since environments have already recorded it as run.

## Alternatives considered

- **A separate migration CLI / init container / Helm hook.** Rejected as
  operational overhead for a service this size: another artifact to build, another
  step that can run against the wrong database or be skipped. App-applied
  migrations keep the deploy atomic.
- **Manual migrations.** Rejected outright — error-prone and incompatible with the
  "start the container" deployment model.