# OIDC transport and installed identity acceptance — 15 November 2026

ROADMAP-IDENTITY-004 fixes insecure discovered OIDC URLs and false logout
success, then qualifies the existing identity boundary through a real disposable
Keycloak provider, trusted HTTPS API, PostgreSQL and browser. Sentinel source,
processes and deployed authentication remain untouched.

Implementation: `IMPLEMENTED` for these two fixes and the isolated qualification
runner. Verification: `PASSED` in the declared scopes below. Qualification:
`PILOT_VALIDATED` for the controlled technical combination; full G0–G6,
production identity and independent human acceptance remain `UNQUALIFIED`.
Blocker: `NONE` for further independent roadmap development.

## Changes and reproduced failures

A production HTTPS issuer previously accepted HTTP authorization, token and
JWKS endpoints. The corrected discovery regression reproduces all three
failures. Its original database-fixture setup failure remains separate and does
not establish a security defect. Issuer/discovered endpoint validation now
rejects malformed, missing-host, credential-bearing and fragmented URLs,
non-HTTPS production URLs and issuer queries. Development explicitly permits
HTTP/HTTPS; secure provider paths, cross-host endpoints and endpoint queries
remain supported. The shared client also checks every server-side redirect,
preserves TLS trust and bounds requests at 15 seconds. A credential-bearing
HTTPS-to-HTTP redirect is rejected before the HTTP canary receives a request.

The real PostgreSQL negative in installed006 proves that logout previously
returned200 when a controlled DELETE trigger rejected session removal.
Logout now returns an error before clearing the browser cookie. Installed008
verifies the failed deletion preserves the SQL session/cookie, followed by
successful API/browser logout and rejection of the old session token. Existing
frontend error handling retains the authenticated state after a failed request.
No schema, endpoint, dependency or production-configuration change is introduced;
the existing OpenAPI logout contract already declares500.

## Executed evidence

| Scope | Outcome and boundary |
| --- | --- |
| Transport and current local workflow races |25 passing test/subtest events, zero failures/skips; insecure discovery, URL policy, redirect canary, secure/development compatibility, existing operational workflow and login-limiter regression |
| Actual installed identity |One required top-level Go test, race enabled, zero failures/skips;11 integrated check groups in installed008 |
| Real browser |Seven flows and24 check occurrences: login/reload, unknown subject, wrong subject, wrong issuer, disabled provider identity, logout and login after provider restart. No API/provider response fulfillment |
| Build/static |Frozen React TypeScript/Vite build, scoped platform vet, Python compilation and Node driver syntax pass. The existing900.29kB bundle warning remains |

The11 installed groups cover exact issuer/subject mapping and a hashed SQL
session, successful callback replay denial, state mismatch, expired state,
failed exchange consumption, unknown/wrong subject/issuer refusal, current
role/site/membership/user/expiry and CSRF checks, actual IdP disable behavior,
logout persistence failure, API/browser logout replay refusal, and actual
provider stop/start recovery. Authority changes use controlled lab owner SQL;
this does not qualify an administrative UI or directory provisioning workflow.

The API runs with development disabled. Keycloak26.4.7 uses its disposable
`start-dev`/H2 profile; this is an actual provider but not a production Keycloak
configuration assessment. Image reference and immutable ID are
`quay.io/keycloak/keycloak@sha256:4ee8200b0fd00de0e3743b48220f4feadbdb52deb29730ed804f9364bc2be23f`.
The image was pulled for this isolated qualification and then used immutably;
digest identity does not establish independent supply-chain acceptance.

PostgreSQL17.11/schema030 has a separate non-owner/non-superuser/non-BYPASSRLS
runtime role. Go1.26.10, Node24.16.0, Chrome157.0.8103.78 and OpenSSL3.5.7 bind
the run. API/provider requests verify an ephemeral CA and loopback hostname.
Chrome uses an explicit temporary SPKI pin with `ignoreHTTPSErrors=false`;
both login runs also reject a separate untrusted certificate. Browser trust
does not certify site OS/enterprise CA commissioning.

## Source, failures and cleanup

Installed008 archives785 source inputs and44 built frontend files. Frozen
sources remain unchanged and the final runner reports zero working-tree deltas.
The manifest, source/build archives, command exits, exact tools, raw private
outputs and artifact hashes are in
[the aggregate](../../artifacts/verification/roadmap-identity-20261115/summary.json).
Later source changes require an explicit compatibility assessment.

| Attempt | Retained outcome |
| --- | --- |
|001 |FAILED before service creation: unsupported `Path.open(opener=...)`; no source archive was published. Separate failure record retains the outcome |
|002 |FAILED: launcher used a database name rejected by the guarded disposable helper; corrected without weakening its guard |
|003 |FAILED: browser driver read `csrf` instead of the actual `csrf_token` contract |
|004 |FAILED: asset request lacked the required source/connector identity; corrected through a real connector/asset API flow |
|005 |FAILED: disabled-account error selector omitted the provider's visible refusal message |
|006 |FAILED product regression: PostgreSQL refused logout deletion while API returned200 |
|007 |FAILED driver selector: logout button's accessible name includes actor/role; driver now selects its existing explicit title |
|008 |PASSED: all required installed checks, race detection, browser flows and owned cleanup |

Attempts002–008 retain independent source/build archives. Earlier outcomes are
not relabeled. Context-cancelled browser reload queries, intentional untrusted
TLS refusals and the controlled SQL DELETE error remain in raw final output;
they are exercised failure paths, not hidden application-wide success claims.
The launcher cleans owned services before deleting the private temporary
directory. PostgreSQL exit/reap and exact container removal succeed; independent
inspection finds no remaining matching lab resources. Credentials, private TLS
keys, provider accounts and database directories are temporary; raw retained
evidence stays mode0600 under private directories.

## Limits and next action

IdP account disable blocks new login but does not revoke an existing eight-hour
application session. Local user activity and current workspace role/site
membership are rechecked per request; persisted logout and expiry revoke the
application session. Provider logout/back-channel revocation, MFA enforcement,
AD/LDAP/group mappings, directory recovery and emergency access remain separate
implementation/qualification requirements. Do not claim them from these tests.

Sanad is the user-designated installation/operator/reviewer. The same person
does not establish independent review; commissioned estate/identity/gateway
details and human acceptance remain open in the [pilot matrix](../PILOT_SUPPORT_MATRIX.md).
API reloading in the browser does not certify a separate API-process restart,
multi-replica identity, production TLS or supported-site acceptance.

Next executable roadmap action: qualify coordinated real PostgreSQL, metric/log
stores, encrypted originals and separately provisioned keys using isolated
restored targets and current access/hold reconciliation. Preserve the existing
SQL-only evidence, source-specific backup contracts and independently owned
Sentinel work. HA/PITR, signed offline lifecycle, measured scale and remaining
deterministic capabilities remain open.
