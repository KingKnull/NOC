# AETHER ATLAS — explicit bulk alert response

Implementation 0.1.0 · additive schema-020 functions · 4 November 2026.

Operators can acknowledge or assign up to 50 explicitly selected alerts from the alert queue. Selection retains the version observed when each record was selected. The batch uses those reviewed versions even if a later update changes the displayed row. New arrivals are never added to an existing selection.

This implements the bulk response portion of [the execution roadmap](EXECUTION_ROADMAP.md). Governed shared views, installed-path qualification and the full enterprise roadmap remain unfinished.

## Operator workflow

Select records individually, or use the control labeled “Select up to 50 visible alerts.” Review the response action, owner for assignment, reason and selected versions. Submit one batch. The result lists every submitted record and separates recorded changes, conflicts and unavailable records.

Acknowledge records human acknowledgement and keeps a currently eligible assigned owner. When the recorded owner is missing or ineligible, acknowledgement establishes the operator's response ownership. Assignment changes responsibility and records its reason; it does not acknowledge the alert, establish recipient engagement, reset paging deadlines or prove delivery/recovery.

Assignment choices come from the first selected alert's current response context. Self-claim remains available; another responder is offered only through the permitted roster. Each selected record's site and target eligibility are checked independently at execution. A responder eligible for one site may be unavailable for another.

Query, workspace, view, page and authority changes clear unsent bulk selection. Opening an investigation does not silently add or remove selected records. Saved-view restore also clears selection when it restores the same query.

## Per-record outcomes

| Status | Meaning | Next step |
| --- | --- | --- |
| Applied | This batch committed the requested action at the reported version | Inspect current evidence after refresh |
| Conflict: version changed | Current record version differs from the selected version | Read the updated record and explicitly select it again |
| Conflict: state changed | Acknowledgement/assignment is no longer permitted, or the acknowledgement group exceeds its bounded budget | Review current state and response evidence |
| Unavailable | Record scope, current owner-transfer authority or target eligibility does not permit the action | Review permitted records or involve the authorized shift lead |

Results are evidence of this batch's commit, not a current record snapshot. A replay rechecks current access and may hide formerly readable outcomes. “Unavailable” gives no existence oracle: missing, foreign and unauthorized records use the same minimal result and contain no record narratives, site labels, responder names or current versions.

## Atomicity and retry

`POST /api/v1/workspaces/{ws}/alerts/bulk-triage` requires a session, CSRF, stable `Idempotency-Key`, operation, review reason and 1–50 unique IDs with positive versions. Assignment additionally supplies `owner_id`. Query parameters, implicit all-query selection and unsupported fields are rejected. Reasons are bounded to 4,000 UTF-8 bytes.

The transaction rechecks active installation/workspace and current actor membership. Each item runs inside a PostgreSQL savepoint. A domain conflict or unavailable item rolls back its own changes and yields an explicit outcome. A dependency, audit, savepoint or final response-store failure aborts the complete batch: successful alerts, paging acknowledgement, audit, change cursors and retry state do not partially commit.

Successful items, outcomes and the stable retry record commit together. The same actor/operation/key and identical complete payload retrieve the original result without repeating actions. Changed content under that identity fails with `409`. Rejected outcomes stay frozen under the original identity; a reviewed new submission uses a new identity and current versions.

Before dispatch, the console retains the exact reviewed request/key in tab-local `sessionStorage` and verifies the write. When delivery is uncertain, it offers “Retry same batch.” Selection and investigation mutations remain locked until the result is established or the operator releases the review. Pending reviews survive navigation, page reload and same-account reauthentication in that tab, separated by structured account/workspace/role/site authority. Restoring a pending review never sends it automatically. Closing the tab, changing browser/device or losing browser storage is outside this recovery boundary; installation-side retrieval remains future work.

The storage parser accepts only the bounded request, original selected IDs/versions, reason, optional assignment owner and retry key. It rejects extra fields, credentials, record bodies, malformed data and another authority scope. Failed reads/writes or detected drift block new dispatch and expose an explicit storage check/release action. A committed batch whose local record cannot be cleared remains recoverable under its original identity.

A synchronous submission guard prevents two immediate form submissions from dispatching different batch identities. An HTTP success releases the review only after the console verifies the operation, completion metadata, one outcome for every original ID/version, committed versions/assignment owner and consistent totals. Incomplete, duplicate, foreign or malformed outcomes retain the original request for explicit retry. Restricted replay outcomes remain minimal. Queue refresh failures preserve both the committed result and any recovery-record cleanup warning.

Releasing a review does not cancel or undo a possibly committed request. The console explains that the operator must refresh and inspect record evidence before starting another batch. A failed refresh after a successful response remains a refresh problem; it does not make the committed action appear failed.

## Permissions and paging bounds

`lock_response_member(uuid,uuid)` is a restricted security-definer lookup in the current schema-020 definitions. It requires matching transaction workspace scope, normal installation state, active workspace/user/membership and retains membership/user locks through commit. The runtime role receives execute access to this function and keeps read-only access to identity tables; it cannot update memberships or users. The batch locks recipient authority before applying SQL changes. Row locks survive a successful nested savepoint.

Leads/admins can assign eligible responders. An ordinary operator can claim an unowned response for themselves or transfer one they currently own. Cached handoff evidence may be retrieved by the former owner when the unchanged handoff target still owns the response; recipient and current scope are rechecked. A revoked role cannot replay a mutation.

Alert scope is based on the alert's site, with no shared-catalogue exception for a forged `record_type`. Console acknowledgements touch only intents bound to that exact alert/site, preserve original deadlines and transport outcomes, and cap the unacknowledged group at 1,000 records before any writes. A matching partial index bounds the lookup strategy; actual query plans and enterprise latency still require measurement. Existing gateway acknowledgement paths remain separate.

## Deployment and presentation

Reapply the current migrations and runtime grants before deploying the matching API/worker/console build. The migration runner deliberately reapplies function definitions; no operational row/table format changed, so backup/evidence formats remain schema 020. Current readiness additionally checks execute access to the response authority function. Old schema-020 definitions alone do not satisfy this build.

The React/Vite panel uses the established graphite surfaces, IBM Plex type and cyan actions. A count-and-outcome list provides the visual priority, with explicit text for conflicts and unavailable records. The review stays inside the alert queue. Controls use native labels/disclosures, 44px targets and a single-column mobile layout. No targeted external component inspiration was used.

## Verification and remaining gates

See [the verification record](../artifacts/verification/bulk-triage-020.json), [task status](../task.md) and [console acceptance](UI_ACCEPTANCE.md). Tests cover mixed outcomes, selected-version retention, safe handoff, per-site target eligibility, revoked/moved replay, concurrent retries, table-specific scope, foreign paging, CSRF and savepoint/outer rollback. Real standalone PostgreSQL verifies the actual authority function, scoped lookup, revoked identities and the runtime's lack of identity-update/lock rights.

The disposable non-owner pgx/HTTP test implements injected final mutation-store failure, rollback of alert/page writes, concurrent replay and live scope/role revocation. It is skipped without a permitted dedicated `NOC_TEST_ADMIN_URL`; fixture results do not qualify that path. The Playwright suite includes partial outcomes, navigation/reload/reauthentication recovery, unavailable storage and duplicate/incomplete-success recovery. Its full-console execution remains blocked by authoring sandbox socket permissions. A separate [hydrated native-browser fixture](../scripts/smoke-triage-recovery.mjs) passed eight checks in Chromium 157, including a genuine page reload with real sessionStorage, duplicate-submit fencing, malformed success, account separation, cleanup/refresh failures and same-identity replay. Its transport and identity are fixtures; it does not qualify live lock/revocation races, installed identity, paging recipients, SSE reconnection, browser-wide accessibility, load or operational acceptance. See [current recovery verification](../artifacts/verification/triage-recovery-020.json).
