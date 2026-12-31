# ADR-0006: Restrict CORS to HTTPS origins by default

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

The REST API is called cross-origin by the browser-based `web` UI, so it needs
CORS headers. The server also sets `AllowCredentials: true`
(`app/rest/endpoints.go:72`), which means the browser will send cookies /
`Authorization` on cross-origin requests — so the set of allowed origins is a
real trust boundary, not cosmetic.

The failure mode to avoid is an insecure default: shipping a wildcard (or
plain-HTTP) origin that silently allows credentialed requests from anywhere. The
commented-out `AllowOriginFunc: ... return true` in the router
(`app/rest/endpoints.go:68`) is exactly the footgun we don't want as the default.

## Decision

The default allowed origin set is **HTTPS-only**, and origins are configurable
via env for local development:

- `defaultAllowedOrigins = []string{"https://*"}` (`app/rest/endpoints.go:47`) is
  used when `ALLOWED_ORIGINS` is unset.
- `foundation.AllowedOrigins` (`foundation/cors.go:10`) parses `ALLOWED_ORIGINS`
  as a comma-separated list, trims blanks, and **falls back to the defaults when
  nothing usable is left** — a blank or whitespace-only env value cannot
  accidentally widen access.
- To develop against the UI over plain HTTP, set `ALLOWED_ORIGINS` explicitly
  (e.g. `http://localhost:3000`). That is an opt-in, per-environment decision, not
  the shipped default.

## Consequences

- Out of the box, a plain-HTTP origin cannot make credentialed cross-origin calls;
  you must consciously opt in for local dev. The secure posture is the one you get
  by doing nothing.
- `ALLOWED_ORIGINS` is an operational contract: it is one of the env vars that, if
  renamed, must be updated in `k8s-engine/platform` (per the workspace `CLAUDE.md`).
- `https://*` is a broad wildcard over HTTPS origins — it bounds the scheme, not
  the host. A deployment that needs to pin specific hosts should set
  `ALLOWED_ORIGINS` to the exact origins rather than rely on the default.

## Alternatives considered

- **Allow all origins (`return true` / `*`).** Rejected: combined with
  `AllowCredentials: true` this is the classic CORS misconfiguration. Left in the
  code only as a commented, clearly-labelled escape hatch.
- **No default — require `ALLOWED_ORIGINS` to be set.** Rejected: a missing value
  would then break the service rather than fail safe. A safe HTTPS-only default is
  friendlier and still secure.