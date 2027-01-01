# Architecture Decision Records

This directory holds the architecturally significant decisions for identity-server.
An ADR captures **why** a decision was made — the context and the alternatives — so a
future reader (human or agent) can tell a deliberate choice from an accident.

This repo is **single-context**: one `docs/adr/` at the repo root (see
`docs/agents/domain.md`). System-wide cross-repo decisions that also touch pbac,
ingestion-service, etc. still live here, but should name the other side.

## Conventions

- **Filename**: `NNNN-kebab-title.md`, zero-padded sequential number
  (`0001-...`, `0002-...`). `0000-template.md` is the template, not a decision.
- **Status lifecycle**: `Proposed` → `Accepted` → `Superseded by ADR-NNNN`
  (or `Deprecated`). Decisions that are already live in `master` are recorded as
  `Accepted` with the date they were recorded.
- **One decision per file.** If a change reverses an earlier decision, write a new
  ADR and set the old one's status to `Superseded by ADR-NNNN` — never rewrite the
  history of an accepted ADR.
- **Keep CLAUDE.md as the rule, the ADR as the rationale.** CLAUDE.md states what
  the codebase does; the ADR explains why and what was rejected.

## Writing a new ADR

1. Copy `0000-template.md` to the next number.
2. Fill in Context → Decision → Consequences → Alternatives considered.
3. Commit it in the **same PR** as the change it describes.

## Flagging conflicts

If a proposal contradicts an existing ADR, surface it rather than silently
overriding (per `docs/agents/domain.md`):

> _Contradicts ADR-0005 (omit RealIP), but worth reopening because…_

## Index

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-three-transports-one-core.md) | One business/storage core behind three transports | Accepted |
| [0002](0002-rs256-jwt-key-split-contract.md) | RS256 JWTs with a public/private key split as the identity↔pbac contract | Accepted |
| [0003](0003-token-reuse-login-tokens-table.md) | Reuse access tokens via a `login_tokens` table | Accepted |
| [0004](0004-rbac-require-role-middleware.md) | Two-role RBAC enforced by a `RequireRole` middleware | Accepted |
| [0005](0005-omit-realip-middleware.md) | Omit chi's RealIP middleware | Accepted |
| [0006](0006-https-only-cors-default.md) | Restrict CORS to HTTPS origins by default | Accepted |
| [0007](0007-migrations-run-on-startup.md) | Run database migrations automatically on startup | Accepted |
| [0008](0008-internal-package-boundary.md) | Seal the private core behind an `internal/` package | Accepted |