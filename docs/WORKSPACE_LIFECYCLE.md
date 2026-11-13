# Workspace lifecycle and retained evidence

Implementation 0.1.0 · migration 006 · requirements F-001/F-002/F-031. Workspaces are local management domains owned by the installation. Current evidence and remaining release work are in [BUILD_STATUS.md](BUILD_STATUS.md).

## Commissioning and transitions

`nocctl workspace-create` creates a suspended workspace. Enroll a verified local OIDC subject as a whole-workspace administrator, inspect the version, and explicitly activate it after commissioning review. Development bootstrap remains active and uses labeled training data.

| Current state | Allowed next state | Effect |
| --- | --- | --- |
| Active | Suspended | Stop new ingress, collector heartbeat writes, job processing and paging claims; retain accepted work |
| Suspended | Active | Resume processing; reevaluate original paging intents against current maintenance, recipients and routes |
| Suspended | Archived | Require clear archive blockers; revoke connector credentials; retain records behind a retention floor |
| Archived | None | Final retained-evidence state |

Every transition requires the current workspace version, a nonblank reason and an authorized identity. API callers must be active users with an admin membership covering the whole workspace; site-limited admins and leads cannot transition. `If-Match`, CSRF and durable mutation idempotency apply. Cached responses are checked against current administrative enrollment before replay. The API checks actual workspace state inside its scoped transaction, after acquiring the workspace commit-order lock.

The runtime database role has read-only workspace metadata plus permission to execute the restricted transition function. It has no general workspace UPDATE permission. The function validates enrollment, scope, parameters, version and state transitions, then writes the append-only lifecycle and audit records atomically. After lock waits, it rechecks and locks the actor/enrollment records. Database-owner commissioning is a separate trusted CLI identity; a runtime role cannot select that path by supplying a null actor, including after `SET ROLE` from an owner connection.

## Operational pause

Suspension fences leased accepted jobs by advancing their generation and returns them to pending. New valid connector events receive the per-item `retry` disposition with `workspace_paused`; collector heartbeat requests receive HTTP 503. The Telegraf SQLite spool retains retry intents through restart. Resuming accepts the original source identity, and later retries remain duplicates.

Unsent notifications become suppressed and their dispatch generations advance. IDs, original acknowledgement deadlines and delivery history remain. Resume routing clears pause markers and reevaluates recovery, maintenance, acknowledgements, route/shift validity and elapsed deadlines. Suspension does not extend an acknowledgement deadline. Paging may immediately escalate after resumption if the original deadline elapsed.

An external send already in flight cannot be recalled. Its old completion is fenced; an authenticated delivery callback can still append delivery evidence. A new human acknowledgement callback requires an active workspace and current recipient permission. Previously committed, deduplicated callbacks remain evidence on retry. Stop or reconcile a collector backlog explicitly when retiring a source; suspension is not a source-cursor reset.

## Archival gates and retention

Archival requires all accepted jobs to be done, every incident to be resolved/closed, and every firing alert to be acknowledged. Schema 007 additionally blocks active major command, open workstreams/corrective actions and outstanding formal reviews across all command cycles. A blocked archive returns a conflict and does not partially revoke credentials. Whole-workspace administrators can inspect exact blocker counts through the lifecycle endpoint and console. Resume the workspace to resolve blockers, then suspend and request archival again. See [major incident commitments](MAJOR_INCIDENTS.md).

Archival cancels unsent pages and revokes connector credentials. It preserves assets, alerts, incidents, receipts, histories and audit evidence. The retention floor defaults to 730 days; the API/CLI accepts 1–3650 days according to the installation's approved policy. An elapsed retention floor does not delete data or establish legal-hold compliance.

Schema 017 adds independently reviewed retention policies, immediate durable legal holds, reviewed inventory payload compaction and an append-only deletion ledger through a dedicated inactive-workspace control plane. Archive floors and holds still protect evidence. Complete retention-aware removal, protected external evidence copies, receipt/journal deletion and restore-time ledger/access-revocation enforcement remain unimplemented. F-002 and F-044 are incomplete until those workflows and their recovery evidence exist. See [retention and holds](RETENTION_AND_HOLDS.md).

## Evidence access and console behavior

Active users with admin, lead or auditor memberships can inspect suspended/archived evidence, within their site scope. Ordinary operators, engineers and viewers lose access to inactive workspaces. Workspace-wide audit access still requires an unscoped audit role. Site-scoped lifecycle responses do not disclose estate-wide blockers.

The graphite React console keeps inactive workspaces available to retained-evidence roles, shows an explicit evidence banner, refreshes memberships, disables operational controls and uses snapshots without SSE. Live stream requests on inactive workspaces fail before opening a connection. Reports and CSV exports reread permissions on each request and append an access audit record without reactivating the workspace.

## API and CLI

`GET /api/v1/workspaces/{ws}/lifecycle` returns state, version, transition reason and retention metadata. A whole-workspace administrator additionally receives `archive_readiness`.

`POST /api/v1/workspaces/{ws}/lifecycle` accepts string fields:

```json
{"state":"suspended","reason":"Approved estate review","retention_days":"730"}
```

Supply the current version in `If-Match`, a session CSRF token and an optional stable `Idempotency-Key` for retry. The console requires an explicit final-state acknowledgement before archival.

Use the commissioning identity through `NOC_MIGRATION_URL` or its `_FILE` form, never the restricted runtime connection:

```bash
bin/nocctl workspace-info --workspace WORKSPACE_UUID
bin/nocctl workspace-transition --workspace WORKSPACE_UUID --state active --version CURRENT_VERSION --reason "Local commissioning reviewed"
```

Domain/HTTP/race tests verify pause, generation fencing, retry preservation, role denial, archive blockers, evidence retention, idempotency and paging deadlines/callback behavior. PostgreSQL standalone checks validate migration repeatability, restricted grants, enrollment/version enforcement and append-only lifecycle records. Live RLS, concurrent database sessions, commissioning and browser flows remain qualification gates.
