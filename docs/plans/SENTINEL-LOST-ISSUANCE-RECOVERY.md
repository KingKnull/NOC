# SENTINEL lost issuance recovery implementation

Scope: [ADR-019](../decisions/SENTINEL_LOST_ISSUANCE_RECOVERY.md), following [the genuine-expiry failure](../reports/SENTINEL-CERTIFICATE-EXPIRY.md). Recover only an existing still-valid pending issuance with its unchanged local key and intent; no new enrollment, generation or CA trust.

1. Add explicit protected local request inspection/import and native commands; reuse durable pending state and existing activation.
2. Add site-scoped current lead/admin approval/export of the exact immutable server issuance with transactional safe audit; document/generate the existing API contract.
3. Test malformed/mismatched/unsafe imports, request/role/site/CSRF/revocation/expiry fences and ambiguous activation preservation.
4. Extend the disposable genuine-expiry scenario with a separate actual recovery command, non-owner PostgreSQL and historical original/actual metric-store checks.
5. Freeze sources, run scoped races/vet/build/API and live acceptance, retain failures/skips/hashes, update existing records and runbook.

No production credential action or destructive migration. Preserve concurrent software/UI work. Overall native Linux release remains unqualified; expired-pending/unissued/CA/compromise/key-loss and native storage/fleet/package/restore gates remain open.

Completed within [the source003 recovery pilot](../reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md): all five steps, actual deferred SQL COMMIT failure and post-export revocation negatives pass. Runner/Go exit0, three required live tests/zero skips, no timeout, unchanged source and cleanup complete. Source001 races pass236 events with nine excluded external skips, scoped vet/two builds and25 API/parser checks. Failed preflight/source002 store projection and initial passing live001 evidence remain retained. This does not close native pressure/fleet/resources, signed release or unsupported identity/CA/key-loss recovery.
