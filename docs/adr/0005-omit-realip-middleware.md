# ADR-0005: Omit chi's RealIP middleware

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

The REST router (`app/rest/endpoints.go:50`, `LoadRESTEndpoints`) uses the
standard go-chi middleware stack: `Logger`, `Recoverer`, `RequestID`,
`Timeout(60s)`, and a JSON content-type header. chi also ships a `RealIP`
middleware, which rewrites `r.RemoteAddr` from the client-supplied
`X-Forwarded-For` / `X-Real-IP` headers so downstream code sees the "real"
client IP.

Those headers are attacker-controlled: any client can set them to any value.
`RealIP` trusts them unconditionally, with no allowlist of trusted proxies. This
is tracked as **GHSA-3fxj-6jh8-hvhx**. If the resulting value were used for rate
limiting, audit logging, or access decisions, a client could spoof its apparent
origin.

## Decision

We **do not** register `middleware.RealIP`. The omission is deliberate and
documented inline so it is not "helpfully" added back
(`app/rest/endpoints.go:55-58`):

```go
// middleware.RealIP is intentionally omitted: it trusts client-supplied
// X-Forwarded-For / X-Real-IP headers and is vulnerable to IP spoofing
// (GHSA-3fxj-6jh8-hvhx). Resolve the real client IP at a trusted proxy
// instead if needed.
```

If the real client IP is genuinely needed, it must be resolved at a **trusted
proxy** (e.g. the nginx layer in front of the service) that overwrites the
forwarded headers, not inside the application from untrusted input.

## Consequences

- `r.RemoteAddr` in handlers is the immediate peer (the proxy in deployment),
  not a spoofable header value. Anything derived from it is trustworthy to the
  same degree as the network path.
- A future need for client IP (rate limiting, geo, audit) must be met at the
  proxy tier, or by a middleware with an explicit trusted-proxy allowlist — not
  by re-enabling `RealIP`. Such a change should supersede this ADR.
- Reviewers and agents should treat the inline comment as load-bearing; removing
  it or adding `RealIP` without a replacing ADR is a regression.

## Alternatives considered

- **Enable `RealIP` as-is.** Rejected: unconditional trust of client headers is
  the exact shape of GHSA-3fxj-6jh8-hvhx.
- **A custom trusted-proxy-aware middleware now.** Rejected as unnecessary: no
  current feature needs the client IP, so the safe default is to not parse the
  headers at all. Revisit if/when a feature requires it.