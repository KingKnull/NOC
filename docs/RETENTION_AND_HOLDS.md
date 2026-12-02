# Retention policies, legal holds and reviewed cleanup

Current [native capacity observations](reports/DATABASE_NATIVE_CAPACITY.md)
describe historical encrypted-file usage only. Configured ceilings and cached
points never authorize admission, expiry, deletion, orphan cleanup or release
of a hold. Invalid usage is omitted; stale points keep their actual age and
other processes can change disk without refreshing this handle. The journal's
existing authoritative scans/locks/reserve checks and retained originals are
unchanged. Reviewed native/flow lifecycle and recovery requirements remain open.

Current [flow SQL/native qualification](reports/DATABASE_FLOW_STORAGE.md) confirms
that5000 retained records remain after a25-hour fixture age advance: time-window
filtering is not expiry, and a fresh admission still receives422 at capacity.
Duplicate stability and atomic batch rollback do not authorize any deletion.
Reviewed native/flow reclamation and current hold/dependency/replay/recovery
contracts remain unimplemented; the existing inventory compaction below is
unchanged. No flow/native purge or larger retained cap was introduced.

2 December2026 [current047 native/flow lifecycle assessment](reports/DATABASE_PAYLOAD_LIFECYCLE.md)
distinguishes journal originals from SQL receipt/snapshot metadata. The inventory
compaction control below does not expire native sample/typed receipts, their
encrypted originals or normalized flow evidence. Native100000/workspace,
typed4096/agent and flow5000/connector retained caps are finite admission limits,
not retention periods or sustainable high-volume capacity. No native original/
receipt delete path or flow purge is activated by a policy age field. Reviewed
native/flow dependency/hold/replay/recovery and physical reclamation remain open;
existing originals, current software/FIM bases and immutable provenance stay
preserved. Three native footprint cohorts do not qualify retention execution.

Implementation 0.1.0 · schema 017 · partial F-002/F-044. This control plane manages reviewed retention rules, durable holds and bounded inventory payload compaction. Complete workspace removal, protected external evidence copies and restore-time revocation enforcement remain release work. See [build status](BUILD_STATUS.md).

## Current behavior

Whole-workspace administrators can propose policies, place holds, prepare manifests and review cleanup. Whole-workspace auditors can inspect controls, candidates, manifests, history and the deletion ledger. Leads, site-limited administrators and ordinary operational roles cannot access this workspace-wide surface. The current active user, role and empty site scope are checked inside the workspace transaction before cached mutation responses. PostgreSQL authorization retains user and membership locks without granting general runtime writes to identity or workspace metadata.

The dedicated control plane works in active, suspended and archived workspaces. It does not enable generic operational writes in inactive workspaces. Archived enrollment remains closed; recovery of lost administrative access still requires trusted installation administration.

No periodic worker automatically removes evidence. Expiry by itself never deletes anything. The console exposes **Evidence retention** to authorized roles and clearly distinguishes protection, review and executed cleanup.

## Independently reviewed policies

A proposer nominates a different currently eligible whole-workspace administrator as the approving data owner. That specific owner reviews the immutable definition hash and current version. Approval rechecks the proposer's eligibility and the approved policy captured when the draft was created. A concurrent replacement invalidates a stale draft; propose a fresh definition. Draft withdrawal is retained.

The policy records integer days from 1–3650 for these tiers:

| Tier | Current enforcement |
| --- | --- |
| Inventory batch bodies | Reviewed compaction after trusted snapshot completion age |
| Monitoring evidence | Recorded policy intent; receipts and journals remain retained |
| Operational evidence | Recorded policy intent; records and histories remain retained |
| Audit evidence | Recorded policy intent; control/audit/deletion ledgers remain retained |
| Backup copies | Recorded policy intent; backup expiry is not automated |

Audit days must cover operational days. Monitoring days must cover inventory payload days. These checks do not replace the organization's retention obligations. No legal duration is assumed from a software default.

Approval supersedes the previous policy immediately. If the replacement has a future effective time, cleanup pauses until that time; there is no silent fallback to the superseded rule. Earlier definitions and approvals remain available. A policy whose data owner loses current authority cannot authorize cleanup.

## Durable legal holds

Place a hold immediately with an existing workspace-local target, a local case reference and a preservation reason. Targets are `workspace`, `asset`, `incident`, `problem` or `inventory_snapshot`. Placement requires no waiting period and never expires automatically. The placement identity, target, case reference and original reason are immutable.

A requested release remains protective. A different currently authorized administrator must review its exact release hash and version, with a separate reason. The release requester must still be eligible. Canceling a release request keeps the hold active; a later request requires another independent review. Released holds remain terminal evidence; place a new hold to preserve again.

A snapshot hold blocks that snapshot. Workspace, device, incident and problem holds conservatively block **all inventory compaction in the workspace**: the build does not yet prove a complete historical dependency graph for narrower deletion. This protects staging dependencies while other evidence is already retained. It can retain more data than the target alone suggests. It does not make exported files or backup media immutable, and it cannot recover bodies removed before the hold was placed.

Archival preserves held data. The existing archive `retention_until` floor also blocks compaction independently of the reviewed payload tier, including when that tier is shorter.

## Bounded cleanup and retained source replay

Select 1–10 terminal inventory snapshots, covering at most 1,000 batches. A snapshot must have a trusted `completed_at`, be older than the approved payload tier, have uncompacted batch bodies and pass every current protection check. Source observation clocks cannot accelerate expiry. Runtime snapshot insertion accepts only source header fields; the database sets terminal completion time and rejects rewriting it. Collecting snapshots and snapshots referenced by the current connector, inventory candidates or configured assets cannot be selected.

Preparing a manifest removes nothing. It freezes policy identity/version/hash, admission time, a 30-minute review deadline, age cutoff and the exact snapshot/batch cohort. Batch evidence contains snapshot/connector IDs, state, completion time, batch index, payload hash and item count. Names, IP addresses and raw source items are excluded. A different administrator reviews the hash; only that reviewer can execute the approved run.

Execution checks current requester/reviewer/data-owner authority, policy version/effective time, review expiry, archive floor, holds, live references and every retained batch hash/count. A changed cohort rolls back the entire transaction. Cancel and prepare a new manifest after expiry or a policy change.

The runtime role cannot directly update or delete inventory batch bodies. It can invoke one restricted database function, which validates the run and atomically:

1. Replaces approved batch `items` arrays with empty arrays.
2. Records original item count, compaction time and cleanup run ID.
3. Preserves original snapshot header, batch identity, connector relationship and payload hash.
4. Adds one deletion-ledger entry and advances the run to executed.

The API adds append-only control history, audit, UI change and mutation cache in that same transaction. Repeated requests with a stable idempotency key return the original result without another cleanup or ledger entry, provided the caller still has current authority. An old source batch remains a duplicate after restart; changed content under the same batch identity still conflicts. Compacted bodies are not recreated by retries.

Completed, stale and abandoned snapshots are eligible only under the same protection rules. Empty original batches may also be compacted and recorded. Snapshot headers, tombstones and their replay proofs remain retained, so this workflow is **payload compaction**, not deletion of the snapshot identity or workspace.

## Ledger and provenance limits

The append-only ledger records the manifest hash, exact run, executing reviewer and reason, admission sequence, time and item/batch counts. The chain digest is SHA-256 over UTF-8 `sequence:workspace_id:run_id:manifest_hash:executed_by:previous_hash`; the first previous hash is empty. History and ledger use descending workspace sequence paging, preserving tied-clock order.

Runtime accounts cannot insert, update or delete ledger entries directly. The protected function is the sole runtime insertion path. Manifests are immutable after creation. Database and host owners remain trusted: hashes and restricted runtime grants do not prove immutable provenance against an owner. Schema 018 adds complete bounded source capture, separately signed retention checkpoints, independent digest/key verification and read-only recovery inspection. Schema 019 adds durable quarantine/access revocation and schema 020 adds [original deletion replay and control/hold/ledger reconciliation](RECOVERY_EVIDENCE.md). Protected external custody, live recovery qualification and independent release are still required. See [signed evidence checkpoints](PROTECTED_EVIDENCE.md).

Shared backup expiry, physical storage reclamation, deletion of receipts/journals, whole workspace removal and independent operational recovery release remain **unimplemented**. Restoring an old database can restore previously compacted bodies; the isolated schema 019/020 recovery path now applies independently verified current access restrictions and original inventory deletion/control/hold/ledger evidence while keeping the installation quarantined. F-002/F-044 remain incomplete. See [deployment and security](DEPLOYMENT_AND_SECURITY.md).

## API

`GET /api/v1/workspaces/{ws}/retention` returns current policy, workspace/floor state and explicit implementation capabilities. Use `section=policies|holds|inventory|runs|history|ledger|administrators` to read pages. Default limit 25, maximum 100. `cursor` is a descending UUID for record pages or a positive descending sequence for history/ledger. Responses include `next_cursor` when another page exists. Inventory pages expose current eligibility/protection, rather than silently hiding retained candidates. The administrator directory contains names and IDs of currently active whole-workspace administrators, including inactive workspace evidence administrators.

`POST /api/v1/workspaces/{ws}/retention/{section}` creates `policies`, `holds` or `runs`. All fields are text:

```json
{"name":"Reviewed local policy","reason":"Approved retention obligations","data_owner_id":"OTHER_ADMIN_UUID","effective_at":"2026-11-03T18:00:00Z","inventory_payload_days":"30","monitoring_evidence_days":"730","operational_evidence_days":"730","audit_days":"1095","backup_days":"30"}
```

```json
{"target_kind":"inventory_snapshot","target_id":"SNAPSHOT_UUID","case_ref":"LOCAL-CASE-42","reason":"Preserve source evidence"}
```

```json
{"snapshot_ids_json":"[\"SNAPSHOT_UUID\"]","reason":"Expired unreferenced staging bodies"}
```

`POST /api/v1/workspaces/{ws}/retention/{section}/{id}/{action}` requires `If-Match`, CSRF and a review reason. Optional `Idempotency-Key` persists retry identity.

| Section | Actions | Review hash |
| --- | --- | --- |
| policies | approve, withdraw | `definition_hash` required for approval |
| holds | request-release, release, cancel-release | `release_hash` required for release |
| runs | approve, execute, cancel | `manifest_hash` required for approval; execution uses retained approved hash |

Action body: `{"reason":"Independent review completed","review_hash":"CURRENT_HASH"}`. Policy/hold/run records stay outside generic operational collections.

## Verification

Domain/HTTP/race cases cover distinct data-owner approval, stale policy drafts, raw-payload redaction, restart/replay, held and pending-release evidence, independent release, concurrent retries, authority revocation, review expiry, archive floors, broad dependency protection, inactive control-plane access, auditor/site roles, transaction rollback, newly referenced cohorts and sequence paging.

PostgreSQL standalone checks exercise immutable definitions/placements, workspace-local targets, restricted grants, current enrollment locks, pending-release/changed-cohort denial and successful atomic compaction/ledger creation. Forced RLS catalog checks include all five new tables. Standalone PostgreSQL does not prove live row filtering, concurrent pgx sessions or capacity. Console syntax is checked; strict typing/build/browser validation remains dependent on installing real React packages on a permitted build host.

## Database audit lifecycle boundary — 2 December 2026

The [current database audit](reports/DATABASE_AUDIT.md) and
[complete ownership matrix](architecture/DATA_OWNERSHIP_MATRIX.md) distinguish
96 current tables and their owners. The implemented inventory-payload compaction
contract above is not generic PG record expiration. Operational entities,
audit/receipt/history, native sample originals and many other cohorts remain
retained unless their own reviewed lifecycle says otherwise. Current-schema
retention integration/load/growth verification is **NOT_RUN** by this audit;
earlier checks retain only their declared source/environment scope.

VM retention (`deployment/telemetry.override.yaml`:30d), VL hot retention
(`deployment/compose.logs.yaml`:31d default), encrypted original quotas/retention,
preserved evidence and backups are separately configured and enforced. A PG
policy value does not configure those stores. Use the existing
[log retention](log-intelligence/RETENTION.md),
[log backup/restore](log-intelligence/BACKUP-RESTORE.md) and
[capacity measurement contract](operations/DATABASE_CAPACITY_PLANNING.md).
No legal hold, immutable history or original was deleted or weakened. Native
retained-payload volume/lifecycle assessment is DB-AUD-006; do not purge those
rows merely to satisfy a storage diagram.
