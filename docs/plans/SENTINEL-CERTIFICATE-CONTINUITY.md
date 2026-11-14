# SENTINEL certificate renewal implementation

Scope: implement [ADR-016](../decisions/SENTINEL_CERTIFICATE_CONTINUITY.md) as one native Linux identity/replay slice. Reuse current control plane, provisioning CA, encrypted queues, original stores and projections; no new collectors, transport backend or enrollment identity.

1. Reproduce the long-lived-CA validity mismatch and old-fingerprint queue rejection.
2. Add schema028 history/backfill, immutable issuance and current-generation activation fences, RLS/grants and complete migration-ledger compatibility.
3. Implement bounded idempotent native issuance/activation, current transport enforcement and historical capture admission/projection. Add operator history/status and generated API contracts.
4. Persist endpoint renewal intent/key/issuance, reconcile ambiguous responses and manifest crashes, upgrade queue metadata without changing originals, and schedule renewal with quiesced workers and truthful health.
5. Verify meaningful component/race negatives, non-owner disposable PostgreSQL migration and replay, actual metric/log visibility, and retain source identities and honest qualification limits.

No destructive migration or production execution is part of this work. Existing working-tree modifications are preserved. The remaining Linux release gates and additional telemetry families stay in the existing task registry.

## Genuine-expiry follow-up

The manual/startup slice has [retained pilot evidence](../reports/SENTINEL-CERTIFICATE-CONTINUITY.md). Continue with a separate native child daemon and disposable non-owner PostgreSQL test. Backdate only the initial issuance clock to obtain a genuinely near-expiry leaf signed by the unchanged long-lived test CA; restore real time before any collection, ordinary authentication, scheduling, expiry or recovery assertion.

Acceptance: the same HTTP2 connection first authenticates then fails after real certificate expiry while generation1 remains current; a fresh old-key handshake fails; automatic due renewal persists its new-key issuance and survives an activation outage beyond prior expiry; the real daemon resumes generation2 and replays the exact old-fingerprint original through receipts and an actual metric query. A separate lost-issuance scenario must preserve the queue/pending intent and reject restart after prior expiry when no valid candidate was durably received. Do not replace keys, reenroll, relax TLS or edit committed expiry fields to pass these checks. Preserve later additive migrations by replaying the complete current schema set.

Completed within [the source-bound expiry pilot](../reports/SENTINEL-CERTIFICATE-EXPIRY.md): live002 passes both required tests, actual telemetry denial on retained expired/revoked HTTP2 connections and SQL activation after genuine prior expiry. Runner/Go exit0, zero skips, no timeout, cleanup complete. The daemon starts already renewal-due; weeks-long threshold crossing and continuous collection remain outside qualification. Source001's scoped25 passing race events exclude six listed external tests; stronger source002 changes only the live assertions.

Next identity dependency: an approved same-agent recovery contract when the prior leaf expires before a validated issuance reaches the endpoint. Preserve/fence prior authority, pending intent and immutable backlog; do not substitute automatic re-enrollment. CA/expired-pending/history recovery, native disk/fleet/resources, signed packaging/update and coordinated actual key/original/store recovery remain separate open gates.
