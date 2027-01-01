# ADR-0004: Two-role RBAC enforced by a `RequireRole` middleware

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

Some operations (deleting or updating other users) must be restricted to
administrators, while most endpoints only require a valid identity. We need an
authorization model that is:

- simple enough for a service with exactly two kinds of caller;
- enforced in one place, not re-checked ad hoc inside each handler; and
- consistent with the `role` claim already carried in the JWT (ADR-0002) and the
  role stored per user in `identity_users`.

The GraphQL layer stores roles as the enum values `ADMIN`/`USER`, while the
database default is the lowercase `user`, so the model also has to reconcile
casing across transports.

## Decision

Authorization is a closed set of **two roles** and a **composable middleware**:

- The roles are constants: `store.RoleAdmin = "admin"` and
  `store.RoleUser = "user"` (`business/store/claims.go:12`). `IsValidRole`
  (`:62`) accepts only those two. Anything not `admin` is treated as `user`.
- `store.NormaliseRole` (`:53`) maps stored/GraphQL values to a claim value
  case-insensitively, so `ADMIN`, `admin`, and a stray `" Admin "` all become
  `admin`. Normalisation happens once, when claims are built.
- Authentication and authorization are **separate, ordered** middlewares in
  `foundation/middleware/auth.go`:
  - `AuthConfig.Auth` (`:31`) validates the JWT and puts the `*store.Claims` in
    the request context.
  - `RequireRole(role)` (`:64`) reads those claims via `ClaimsFromContext` and
    rejects with `403 Forbidden` if `claims.Role != role`. It **must run after
    `Auth`** (missing claims → `401`).
- The REST `/admin` route group composes both:
  `r.Use(ac.Auth); r.Use(customMiddleware.RequireRole(store.RoleAdmin))`
  (`app/rest/endpoints.go:91`). `/user` uses `Auth` only.

## Consequences

- The admin check lives in exactly one middleware; handlers under `/admin` don't
  repeat it and can't forget it. Adding an admin-only route means adding it to the
  group, nothing more.
- `401` (not authenticated) and `403` (authenticated but wrong role) stay cleanly
  distinct because `Auth` and `RequireRole` are separate stages.
- The model is deliberately **flat** — two roles, no hierarchy, no per-resource
  permissions. A third role or finer-grained permissions would not fit
  `RequireRole(singleRole)` and should supersede this ADR rather than overload it.
- Casing must be reconciled through `NormaliseRole` at the edges; comparisons
  downstream are exact string matches against the constants, which is why
  normalisation can't be skipped.

## Alternatives considered

- **Inline role checks in each admin handler.** Rejected: easy to forget on a new
  endpoint, and scatters the policy. A route-group middleware fails safe.
- **A general permission/claims framework (scopes, policies).** Rejected as
  over-engineered for two roles. Note that cross-cutting policy evaluation is
  pbac's job (it verifies these same tokens); identity-server only needs coarse
  role gating on its own admin routes.