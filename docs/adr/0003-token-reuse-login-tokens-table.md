# ADR-0003: Reuse access tokens via a `login_tokens` table

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

Every successful login needs to return an access token. The simplest
implementation mints a fresh RS256 JWT on every `Login` call. RS256 signing is a
public-key operation (see ADR-0002), and a client that logs in repeatedly — or
several clients for the same user — would each get a different valid token, with
no server-side record that the token was ever issued.

We want two things the stateless-mint approach doesn't give us:

- a stable token for a user within its lifetime, so repeated logins don't churn
  through signatures; and
- a server-side record of issued tokens, which is the foundation for any future
  revocation or audit.

## Decision

Issued tokens are persisted in a `login_tokens` table (migration `000002`) and
reused while still valid. `Helper.ManageToken` (`business/login.go:83`) is the
single entry point:

1. Load the user and normalise their role.
2. `FetchLoginToken(userID)` — if a stored token exists and
   `tr.Expiry.After(time.Now())`, try to reuse it.
3. Reuse is gated by `reusableToken` (`business/login.go:144`): the stored token
   must still **verify** against the current config (signature, issuer, audience,
   expiry), belong to `userID`, carry the user's **current** email and role, and
   not outlive the configured TTL (which can shrink between releases).
4. Only if there is no reusable token do we sign a new one and `SaveLoginToken`.

The table column for the token is `TEXT` (migration `000007`, widened from
`VARCHAR(600)`): a JWT carrying `iss`/`aud` plus an RS256 signature overflows a
600-char column.

## Consequences

- Repeated logins for a user return the same token until it expires or its claims
  go stale, avoiding needless signing and giving clients a stable credential.
- Reuse is **safe by construction**: a token is never reused if the user's role or
  email changed, so a demoted admin can't keep an `admin` token from a prior login
  for its full lifetime (bounded by the staleness check, not by revocation).
- There is now authentication state in Postgres. The `Authenticator` interface
  (`FetchLoginToken` / `SaveLoginToken`, `business/store/auth.go:14`) owns it, and
  it must be mockable for tests.
- This table is the natural home for a future **revocation / logout** feature
  (delete or flag a row). That capability does not exist yet — reuse is
  expiry-and-staleness based, not revocation based.
- Token size is unbounded (`TEXT`); any future store that indexes the column must
  account for that.

## Alternatives considered

- **Stateless: mint a new JWT every login, store nothing.** Rejected: no issuance
  record, no path to revocation, and needless repeated signing. The token is the
  only source of truth, which makes "log this user out everywhere" impossible.
- **A cache (e.g. Redis) keyed by user.** Rejected as premature infrastructure;
  Postgres is already a hard dependency and the volume is low. Revisit if token
  lookups become hot.