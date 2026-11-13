# Preserved collector backlog repair controls

B-41 now has a collector-scoped admission fence, retained disposition proposals, independent approvals, execution-report records and a separately reviewed release. These controls exist in the API and the collector's **Preserved backlog repair** panel. They do not execute a host command or modify a spool. A separate [source-bound quarantine-all executor](COLLECTOR_QUARANTINE.md) now preserves exact original native files behind the managed fence. Selected native frames are now [staged unchanged](COLLECTOR_SELECTED_REPLAY.md); local release/rollback, actual source delivery and operational qualification remain unfinished; native backlog repair is not production-ready.

The [native WAL exporter](COLLECTOR_WAL_EXPORT.md) captures exact supported configuration/segment bytes. [Preserved batch review](COLLECTOR_REPLAY_REVIEW.md) evaluates current ingress syntax/normalization. Neither proves a stopped writer, approves quarantine or verifies replay/delivery. The optional [managed host path](COLLECTOR_HOST_FENCING.md) now retains a separate restart fence and holds the managed collector lease during capture; global quiescence remains unverified. [Signed snapshots and current one-use claims](COLLECTOR_AUTHORIZATION.md) now bind the local challenge to live API authority; the separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now implements one local disposition; selected replay, release/rollback and qualification remain open.

## State and authority

| State | Admission | Meaning |
| --- | --- | --- |
| `fenced` | Blocked | Repair episode exists; no current disposition approved |
| `proposed` | Blocked | Exact plan bytes, evidence hashes and reported counts retained |
| `approved` | Blocked | A different current lead/admin reviewed the plan and loss decision |
| `execution_reported` | Blocked | Local execution report SHA256 and actor recorded; host execution is unverified |
| `awaiting_source_evidence` | Allowed | Separate release committed; post-release heartbeat/sample evidence remains incomplete |
| `post_release_streams_observed` | Allowed | Both original source streams crossed release/baseline clocks while fresh; this is historical evidence, not queue/service recovery |

Fencing changes the connector state and telemetry heartbeat status to `repair_fenced`. It blocks Telegraf admission before any external store call and rechecks the fence after external store acceptance. Repair generation changes on fence, rebind and release. An ingress request started before a fence cannot commit operational evidence after that fence is released, even when configuration and wall clock remain unchanged. Previously accepted external-store writes are not retracted; raw samples do not prove committed coverage.

The fence persists in the connector record through API restart and configuration/credential changes. Unknown or malformed repair metadata fails closed. Existing coverage/gap workers continue to assess original evidence; a fence does not manufacture device failure, fresh observations or recovery. Raw event/heartbeat/observation routes remain unavailable to Telegraf credentials.

The repair binding includes workspace, collector, site, asset/source identity, current approved collector definition, exact monitoring-profile hash and credential generation. Any changed binding invalidates a stale plan. **Rebind and reset the plan review** retains the fence, audits the previous state and clears proposal/approval/execution metadata. It does not undo local operations. Once any plan was approved, a sticky possible-change flag prevents rebind from turning the episode into a no-change cancellation.

Engineering permission is required for fence/rebind/propose/report. Approval/release/cancel require a lead/admin. The approver must differ from the proposer; the release reviewer must differ from both proposer and execution reporter. The API reauthenticates after reading the request, then locks/rechecks current SQL memberships within the workspace transaction. Retained proposer/approver/executor eligibility and site scope are checked before their authority is relied on. Withdrawal can block a stale approval; it does not remove the fence.

Each action uses current `If-Match`, session/CSRF and bounded exact request fields. Duplicate keys, unknown/case-aliased fields, invalid UTF-8, oversized requests and query fields are rejected. Audit, connector state, cursor and retry outcome commit together. Cached retries require the current record/episode/binding and retained actors; an old cached approval cannot restore expired or withdrawn authority. Refresh the connector after an uncertain response instead of choosing a new repair episode blindly.

## Review workflow

1. Pause admission with the affected current collector definition and a reason. Establish a separately authorized local stop/restart fence; the API cannot stop Telegraf or prove quiescence. The managed host commissioning path supplies a scoped local fence only; commission every writer/restart path independently.
2. Preserve the original spool/configuration and a verified private native-capture archive under the installation's custody/retention policy. Retain the archive digest outside the archive itself. Plan and report hashes alone do not authenticate host facts or enforce external evidence holds.
3. Build a disposition plan for the exact capture and selected record identities. `quarantine_all` proposes no records for replay. `quarantine_selected` requires both quarantine and retained-replay records. Counts must partition the reported total and stay within 100,000 records. Original clocks/tags/values must remain unchanged; retention is not silent loss acceptance.
4. Propose the exact plan file. A different lead/admin reviews the archive, selection, local fence and custody evidence, then records explicit loss acceptance. The approval expires after one hour and never starts an execution.
5. The [local quarantine-all executor](COLLECTOR_QUARANTINE.md) supplies one unqualified source-bound operation; selected replay, rollback/local release and installed operational acceptance remain open. Record its exact report SHA256 only after separately verifying what actually happened. Reporting can occur after approval expiry so delayed/uncertain execution remains visible while admission stays fenced; this does not authorize late execution.
6. A separate current reviewer checks the report, retained originals and restart/rollback controls before releasing admission. Release requires an unexpired approval. The same exact plan can be reviewed again to renew approval; its execution report remains retained.
7. Independently commission fresh collection. Source clocks must be at/after release, strictly exceed pre-release stream baselines, be nonfuture and lie within the approved freshness budget. Both heartbeat and application/device sample streams are needed. Old replay, a heartbeat alone or future skew cannot complete this evidence step. Independently verify queue drainage and device/service restoration before closing an incident.

No-change cancellation exists only before any approval and without an execution report. A different lead/admin supplies the retained no-change report digest and reason. Cancellation releases admission into the same pending-source-evidence state; it does not mark a backlog repaired.

## Plan and API

The following is a schema example, not evidence or an execution recipe. Replace the hashes with verified retained artifact digests:

```json
{
  "format": "collector-quarantine-plan-v1",
  "archive_sha256": "ARCHIVE_SHA256",
  "manifest_sha256": "MANIFEST_SHA256",
  "configuration_sha256": "CONFIGURATION_SHA256",
  "local_fence_sha256": "LOCAL_FENCE_REPORT_SHA256",
  "selection_sha256": "EXACT_RECORD_SELECTION_SHA256",
  "native_record_count": 2,
  "quarantine_record_count": 1,
  "replay_record_count": 1,
  "disposition": "quarantine_selected",
  "custody_reference": "PROTECTED_EVIDENCE_REFERENCE"
}
```

All keys are required; nulls, duplicate/unknown/case-aliased keys, contradictory counts, unsupported dispositions and non-SHA256 digests are rejected. `plan_json` is at most 16,000 UTF-8 bytes and its hash binds its original bytes. The server stores the exact text and embeds the current repair binding separately. The reported source files/counts/selection are not independently inspected by this API. The plan's accepted shape is not a signed execution capability.

All endpoints are `POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-{action}`. Body fields are strings; request maximum is 64 KiB. Every action requires the current connector version in `If-Match`.

| Action | Body fields |
| --- | --- |
| `fence` | `collector_definition_hash`, `reason` |
| `refresh` | `repair_id`, `collector_definition_hash`, `reason` |
| `propose` | `repair_id`, `plan_json`, `reason` |
| `approve` | `repair_id`, `plan_sha256`, `loss_acceptance` |
| `execution` | `repair_id`, `plan_sha256`, `execution_sha256`, `execution_evidence` |
| `release` | `repair_id`, `plan_sha256`, `execution_sha256`, `release_review` |
| `cancel` | `repair_id`, `no_change_sha256`, `reason` |

The current episode appears in `collector_repair`; every transition retains an audit snapshot with actor, binding, exact proposal/report metadata and `local_operation_status=not_executed_by_api`. There is no new database table or migration; current schema 020 connector JSON, audit and member-lock definitions are used. Install matching API/worker/console artifacts; older API/worker binaries do not enforce this fence/generation contract.

## Verification and remaining work

[Current evidence](../artifacts/verification/collector-repair-020.json) covers ten new repair test groups across the main 52-group backend race run and an additional binding-change group. It covers pre-store fencing, fence/release races with an unchanged clock, both-stream freshness, original replay/future clocks, expired/renewed review, binding rebase, retained actor withdrawal, cached authority, malformed plans and body/CSRF/version guards. The larger run includes installed Telegraf native crash/restart; that uses a synthetic sink and store double.

Console checks cover metadata identity, contradictory states/counts, release separation/deadlines and explicit viewer/recovery uncertainty. The contextual [original-preserving backout console](COLLECTOR_BACKOUT.md#contextual-operator-console) now supports proposal, independent approval, inspected completion reports and expired-claim review; backout episodes suppress the old reset/release actions. [Console evidence](../artifacts/verification/collector-backout-console-020.json) includes captured httptest API-record and Go claim-hash compatibility. Static checks/build are distinct from installed browser operation; file selection, asynchronous digest checks, remounting, double-submit fencing and the complete operator workflow still require browser qualification. The server remains the authority for exact binding and current memberships.

Remaining P0 work includes qualification of the optional managed stop/restart fence, qualification of the [local quarantine-all operation](COLLECTOR_QUARANTINE.md), selected rebuilding/unchanged replay, qualification of signed/current authorization capture and claim, actual journal-bound host release, crash-safe local receipts, retained-original rollback and custody/holds. Actual HTTP/TLS/store/device delivery, local quotas/age/drain, concurrent PostgreSQL/RLS and host/browser acceptance remain unqualified. This foundation must not be used to relabel an operator-reported execution as verified repair.

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. Installed Telegraf restores the selected record from an isolated copy; the source remains restart-fenced. Journal-bound local release/rollback, custody/holds, quotas, actual source delivery and full operating qualification remain open.

13 November original-preserving backout increment: [separate current backout authority](COLLECTOR_BACKOUT.md) now binds exact retained original evidence and the actual current spool snapshot. Independent proposal/approval fences admission and increments generation; a fresh signed claim gates a synchronized original/current directory exchange, preserves both identities and keeps the managed fence. Read-only interruption inspection resumes no claim. [Evidence](../artifacts/verification/collector-backout-020.json) includes source/race/filesystem checks and installed Telegraf after managed selected replay with test keys/API claim double. Consumed-backout review/retry, postbackout reconciliation/restart, duplicate/rejected-record disposition, custody/holds, quotas and live production qualification remain open; B-41/TEL-003/TEL-020 are incomplete.
