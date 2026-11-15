# Sentinel optional HTTPS token transport

User-authorized scope: make mTLS optional, with HTTPS and a per-agent token.
Preserve enrolled certificate identity, signed configuration, historical capture
fingerprints, protected queues and independent operator governance.

## Acceptance and implementation

- Existing agents default to exclusive `mtls`; operator proposals and independent
  approval select exclusive `token`, rotate its fingerprint, or return to mTLS.
- Generate a random 256-bit token in a private endpoint-owned file; print its
  SHA-256 fingerprint only. Central state, audit and idempotency retain no token.
- Validate TLS 1.3, exactly one canonical Bearer header, current per-agent digest,
  workspace/source/asset/revocation and existing receipt commit fences.
- Endpoint-owned authentication/token-file settings stay outside managed hashes;
  token mode sends no TLS client certificate. Explicit CA pinning, destination
  allowlists, proxy/redirect rejection and existing network limits remain.
- Renewal compares the new signed CSR to the retained current public key. Token
  activation requires a domain-separated Ed25519 proof binding workspace, agent,
  request, previous and next fingerprints. Existing mTLS activation is preserved.
- Console exposes actual mode, proposal fingerprint/reason and reviewer action;
  it neither receives nor generates the transport secret.

## Risk, recovery and validation

No SQL migration or automatic deployment. Profile changes may interrupt transport
until local configuration matches; queued records remain intact. Rotation uses a
new token file and new proposal. Never reuse retired tokens. Return to mTLS needs
independent approval and local reconfiguration. Rollback requires switching all
token agents to mTLS before an older binary; older servers do not understand the
token profile. Certificate expiry/recovery remains governed as before.

Run native/client/CLI regressions and real disposable TLS tests for missing/wrong/
duplicate/cross-agent tokens, plaintext denial, rotation/revert/stale approvals,
redaction, new-key activation and queue replay. Run frontend checks/component
tests/build and affected API contract checks. Component evidence is not installed
or production qualification. No mock operational data or live credential changes.

Implementation: IMPLEMENTED
Verification: PASSED — native/API TLS, frontend component/browser and bounded
actual native/PostgreSQL configuration/renewal/restart scopes in the
[report](../reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md).
Qualification: PILOT_VALIDATED for declared native/PostgreSQL transport scope;
full distribution/fleet/installed operator/production remains UNQUALIFIED.
Blocker: NONE
Next action: retained-backlog capacity/source-gap acceptance and signed Linux
distribution/update/rollback; preserve the existing local mTLS profile.
