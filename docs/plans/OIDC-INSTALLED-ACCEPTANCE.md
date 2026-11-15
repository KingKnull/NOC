# OIDC transport and installed identity acceptance

Active full-roadmap objective, 15 November 2026; resume ROADMAP-INSTALLED-003.
Sentinel code/processes and operational authentication remain untouched.

Closure: [ROADMAP-IDENTITY-004 report](../reports/OIDC-INSTALLED-ACCEPTANCE.md)
and [aggregate](../../artifacts/verification/roadmap-identity-20261115/summary.json)
record IMPLEMENTED/PASSED/bounded PILOT_VALIDATED transport/session authority.
Installed008 passes11 integrated groups/seven real browser flows with races,
zero failures/skips,785 unchanged source inputs/44 built files and owned cleanup.
The discovered false logout success on SQL deletion failure is fixed and covered
by the real failure/recovery test. Earlier failures remain retained. MFA/AD/LDAP,
automatic IdP session revocation, production/independent Sanad acceptance and
full G0–G6 remain open. Next is coordinated actual original/key/SQL/VM/VL recovery.

Acceptance:

1. Inspect issuer discovery, authorization/state/PKCE/nonce, exact subject
   enrollment, sessions, current membership/site checks and logout. Preserve
   original failures and distinguish IdP authentication from local authorization.
2. Reproduce acceptance of insecure discovered endpoints under a production
   HTTPS issuer. Reject malformed/credential-bearing/fragmented or non-HTTPS
   issuer and authorization/token/JWKS URLs before sign-in outside development.
   Preserve standard secure provider paths and explicitly permitted development.
3. Prepare a new private PostgreSQL17 and digest-pinned Keycloak qualification
   lab, ephemeral trusted TLS and separate temporary test identities. Use actual
   provider/browser/API flows without mocks for installed evidence; no operational
   identity/provider, native service, credential or deployed process is changed.
4. Execute real login, exact issuer/subject enrollment, unknown identity denial,
   state replay/mismatch, backend role/site/user revocation, session expiry/logout,
   browser persistence and provider-failure behavior. Record MFA/directory/IdP
   revocation limitations explicitly; signatures alone are not live identity.
5. Retain exact source/image/tool/command/outcome and cleanup evidence. Update
   existing task/backlog/build/status and relevant security/commissioning docs.

The optional provider is a disposable qualification dependency for the already
existing external OIDC boundary, not a new product identity service. A public
image digest establishes image identity, not independent supply-chain trust or
production version acceptance. No schema/API/messaging/storage change is intended
for transport checks; broader identity changes need their existing ADR/recovery
and authorization requirements before implementation. G0–G6 remain open.
