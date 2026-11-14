# Log retention, quotas and preserved evidence

Retention has distinct storage tiers: PostgreSQL configuration/receipts/audit, the searchable VictoriaLogs projection, encrypted original events, protected evidence snapshots and backup media. One tier's expiry does not prove deletion or preservation in another. See `LOG_INGESTION_CONTRACT.md`, `LOG_DETECTION_EVIDENCE_CONTRACT.md` and the existing platform `RETENTION_AND_HOLDS.md` for release requirements and governance.

## Implemented storage safeguards

The journal admits new records only within its global byte/event ceiling, configured per-workspace ceiling, disk reserve and protected evidence ceiling. It reserves quota durably before publication and validates/reconciles state on restart. Exhaustion produces controlled rejection; it never authorizes deletion of held evidence. Conservative reservations and unresolved legacy temporaries can retain capacity until explicit authenticated reconciliation.

`Journal.Delete(ctx,workspace,eventID)` addresses only `<workspace>/<eventID>.log`, validates the original and quota state, synchronizes removal and updates durable counters. It never removes `.evidence/...` acquisitions, custody manifests, signing references or keys. A crash after removal but before counter reduction overcounts quota; restart reconciliation repairs that count. Repeating an already completed removal is idempotent.

`Journal.Preserve` obtains the same journal lock as deletion and copies all selected originals plus interpretation/provenance into a separate encrypted acquisition. It either publishes a complete bounded ID selection or reports failure; missing inputs never become a silently sampled snapshot. Subsequent ordinary deletion leaves the preserved copy verifiable, including after reopening the journal and backup/restore. Preservation after an already completed deletion reports the missing input instead of recreating evidence.

## Required application authorization

The low-level delete function does not independently authorize a retention policy or legal hold. The application must check current workspace/site authority, the reviewed policy/version, expiry time based on trusted receipt acquisition, legal holds including pending releases, incident/evidence dependencies and current restore epoch before invoking destructive work. The hold/deletion barrier must cover both PostgreSQL approval state and all affected external storage tiers. A hold row or backend flag alone is not enough.

Preserved evidence is excluded from ordinary deletion by namespace. Its independent release/destruction requires the existing reviewed evidence/hold lifecycle, retained custody/deletion proof and qualified key/backup retention. This build does not provide a journal function that silently deletes protected acquisitions. Administrators must not manually delete evidence files as a substitute for an approved lifecycle.

## Backend retention capability

The selected VictoriaLogs version must be qualified for the requested workspace/source/severity retention granularity, selective deletion, archival and hold behavior. Global backend time retention cannot be advertised as an exact per-source legal-hold implementation. Configuration proposals do not establish backend enforcement. Until the commissioned backend policy and cross-tier safeguards exist, the platform rejects activation rather than pretending draft retention metadata controls stored logs.

Archived workspaces and preserved cases retain their original scope/provenance. Backups must not reintroduce previously deleted or revoked operational content without the existing isolated recovery reconciliation/release process. Keep tombstone identities and retention/audit proofs for their separately approved periods; producer retries must not recreate an authorized expired original under an old identity.

## Verification and limits

Automated storage tests exercise global/per-workspace capacity, reserve rejection, interprocess handles, crash-temporary reconciliation, exact original hashes, preservation versus ordinary deletion, restart and encrypted backup/restore. They do not qualify backend tier expiry, automated archival, organizational legal-hold rules, independent destruction, cross-tier restore reconciliation or production disk capacity. Those release gates need their own executed evidence. No legal duration is assumed from a default, and evidence integrity is not called immutable merely because normal cleanup excludes its namespace.
