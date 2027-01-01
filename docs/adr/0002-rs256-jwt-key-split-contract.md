# ADR-0002: RS256 JWTs with a public/private key split as the identity↔pbac contract

- **Status**: Accepted
- **Date**: 2026-12-31 <!-- recorded; decision predates this ADR -->

## Context

identity-server issues access tokens that are later verified by a **separate**
service, pbac, which evaluates authorization policies. pbac must be able to trust
that a token was issued by identity-server and read its claims (`sub`, `email`,
`role`, `exp`), but pbac must **not** be able to mint tokens itself — it is a
policy evaluator, not an identity authority.

A symmetric scheme (HS256) would require sharing the signing secret with pbac,
which would let pbac forge tokens and would turn every verifier into a place the
secret can leak. The two services are deployed and operated independently
(see the workspace `CLAUDE.md` "Contracts that cross repos").

## Decision

Tokens are signed with **RSA RS256**, splitting the key material:

- identity-server holds the **private** key and signs
  (`store.GenerateToken`, keys resolved via `TokenConfig.PrivateKeyPath()` /
  `PublicKeyPath()`, `business/store/claims.go:77`; generated on first use by
  `foundation.GenerateKeys` in `business/login.go:170`).
- pbac holds the **public** key only and verifies. It can read claims but cannot
  issue tokens.

The claim set and the issuer/audience are part of the contract:

- `ISSUER` / `AUDIENCE` on identity-server must equal pbac's `JWT_ISSUER` /
  `JWT_AUDIENCE`. Claims are built in `store.NewClaims`
  (`business/store/claims.go:32`): `email`, `role` (normalised), `iss`, `sub`,
  `iat`, `exp`, and `aud` when configured.
- Roles carried in the `role` claim are `admin` and `user`
  (`store.NormaliseRole`).

## Consequences

- pbac can be compromised without giving an attacker the ability to forge
  identity tokens — the blast radius of a verifier is contained.
- This is a **cross-repo contract**. Changing the signing algorithm, the claim
  names, or `ISSUER`/`AUDIENCE` means changing pbac in the same piece of work;
  neither side can move unilaterally. Treat it like a published API.
- Key management becomes an operational responsibility: the private key must be
  protected and the public key distributed to pbac. In production this should be
  real secret management rather than on-disk PEM files under `KEY_PATH`
  (noted as future work in CLAUDE.md).
- Verification is slightly more expensive than HMAC, which is irrelevant at this
  scale and bought for free by the asymmetry.

## Alternatives considered

- **HS256 (shared symmetric secret).** Rejected: it would give pbac the power to
  mint tokens and spread the signing secret across every verifier.
- **A token-introspection endpoint on identity-server** (pbac calls back to
  validate each token). Rejected: it couples pbac's request path to
  identity-server's availability and adds latency to every authorization check.
  Offline verification with the public key keeps pbac independent.