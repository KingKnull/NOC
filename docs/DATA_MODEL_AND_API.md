# Data model and API

Status: proposed v0.2 · 3 November 2026

The implemented foundation contract is [api/openapi.json](../api/openapi.json). The wider model and endpoints below describe intended production behavior; use [BUILD_STATUS.md](BUILD_STATUS.md) to distinguish delivery from design.

This is a wider design contract. Executable migrations and OpenAPI 3.1 exist for the implemented foundation. [Workspace lifecycle](WORKSPACE_LIFECYCLE.md) describes migration 006 and controlled transitions; [scoped reports](REPORTS_AND_EXPORTS.md) describes the bounded JSON/CSV routes and their measurement rules.

Schema 018 adds a persistent installation identity and append-only workspace evidence checkpoints, current-authority capture locks, complete positive retention/access baselines and offline Ed25519 checkpoint verification. Recovery inspection is read-only and does not apply a plan. See [protected evidence](PROTECTED_EVIDENCE.md).

Schema 017 adds separate retention policy/hold/run/control-history/deletion-ledger tables with forced workspace RLS, immutable manifests/placement, current-authority locking and a narrowly authorized inventory compaction function. Compacted batches preserve hashes/headers and link their reviewed run; five additional indexes support cleanup candidates/live references. Monitoring receipts and journals remain retained. See [retention controls](RETENTION_AND_HOLDS.md).

Schema 016 adds per-device monotonic journal sequences and append-only monitoring profile/detector history, with composite alert/receipt attribution and deferred receipt consistency. Original site and typed/check cursor scopes precede indexed paging; baselines do not invent earlier history. See [monitoring timelines](MONITORING_TIMELINE.md).

Schema 015 adds owned problems, immutable retained incident relationships, corrective/preventive tasks and append-only investigation evidence, with forced workspace RLS, composite owner/target boundaries and archive guards. Complete grouped restoration and problem verification fingerprints require current access to all targets. See [problem management](PROBLEM_MANAGEMENT.md) for exact review gates, audience filtering and synchronous budgets.

Schema 014 adds owned service catalogue snapshots with retained governance evidence, membership references, immutable approved component relationships and incident assessment service boundaries. See [owned service context](SERVICE_CONTEXT.md) for support-hour semantics, impact/urgency mapping, shared-read authority and remaining service-signal qualification.

Schema 007 adds composite command/workstream ownership and append-only coordination entries for [major incidents](MAJOR_INCIDENTS.md). Schema 008 adds original admission time and job/workspace integrity to ready metadata for [platform metrics](PLATFORM_METRICS.md). These implementation documents record current permissions and failure behavior separately from the wider proposed model.

## Common rules

Use UUID resource IDs, `timestamptz`/UTC timestamps and RFC 3339 wire values. Workspace-owned entities carry `workspace_id`; use composite keys/foreign keys and forced RLS. Mutable resources carry versions for `If-Match` concurrency control. History/audit records are append-only to normal runtime roles.

Mutation idempotency keys are scoped to workspace, actor and operation, retained at least 24 hours; different bodies with the same key conflict. Source-event deduplication has a separate 90-day default horizon. Never authorize by hostname/IP, client-supplied workspace fields or unpredictable IDs alone.

## Entity inventory

| Entity | Essential fields/constraints |
| --- | --- |
| `deployment_config` / `nodes` | Restricted local installation ID, host profile, schema/release versions, approved node identity and health |
| `workspaces` | Operational scope, lifecycle, policy/retention/limits; controlled administrative metadata |
| `users` / `memberships` | Verified issuer/subject, active state, workspace role/site/service scopes and expiry |
| `support_grants` | Subject, approver, reason, exact scope, expiry/revocation; recipient cannot self-approve |
| `sites` / `teams` | Ownership, timezone, management-zone metadata and resolver membership |
| `assets` / `asset_sources` | Stable local ID, site, type, model/serial, addresses, OS/firmware/lifecycle/support, owner; unique workspace/connector/source-asset mapping |
| `services` / `service_assets` / `service_dependencies` | Owners, criticality, support hours, measurement/recovery policy, required/redundant relationships and provenance |
| `connectors` / `collector_status` | Approved targets/protocol/version, inbound hash/upstream secret reference, mapping, checkpoint, buffering/gap and freshness state |
| `monitoring_profiles` / `coverage_records` | Versioned expected checks/intervals, ownership, assigned assets, observed coverage and explicit gaps |
| `policy_versions` / `policy_approvals` | Immutable draft/approved version, diff, reviewer, activation time and bounded preview evidence |
| `event_receipts` / `events` | Unique workspace/connector/source-event key, canonical hash, occurrence/condition/state/version, observed/received/processed times and redacted evidence |
| `alerts` / `alert_history` | Unique workspace/connector/condition/occurrence, last observed state, freshness, routing/ack metadata, policy version and transition evidence |
| `incidents` / `incident_links` | Display number, impact/urgency/priority, services/alerts, owner/team, commander, detection/ack/restoration/closure times and version |
| `incident_updates` | Timeline type/author, scope, `operational` or `restricted` audience and sanitized evidence links |
| `external_links` | Local/optional external system IDs, approved URLs, field authority and sync/conflict state |
| `maintenance_windows` | Requested/approved/cancelled/completed, distinct approver, exact scope, absolute UTC bounds and change reason |
| `oncall_schedules` / `schedule_versions` | Local rotation, timezone, overrides/holidays, resolver membership and coverage validation |
| `notification_routes` / `escalation_steps` | Versioned destinations, conditions, acknowledgement deadline/fallback and approved policy |
| `notification_deliveries` / `notification_attempts` | Stable intent/generation, gateway reference, delivery/ack states, original deadlines, attempts and ambiguous-result repair |
| `runbooks` / `runbook_versions` | Owner/reviewer/risk/review date, approved immutable sanitized content |
| `handovers` | Shift bounds, outgoing/incoming actors, immutable snapshot, commitments and acceptance |
| `attachments` / `exports` / `evidence_manifests` | Authorized object path/audience, size/type/checksum, scan/hold/retention, manifest and verification result |
| `jobs` / `outbox` | Workspace/resource, type/dedup key, due time, lease owner/generation/expiry, attempts and dead/ambiguous state |
| `ui_changes` / `ui_cursors` | Transactionally ordered workspace cursor, scoped resource/version and visibility metadata |
| `audit_records` / `retention_holds` / `deletion_ledger` | Actor/action/resource/request/time, redacted summaries, protected-copy reference, hold policy and restore-time revocations |
| `capacity_samples` / `saved_views` | Bounded local capacity history and user/workspace-authorized query definitions |

Imported facts and configured ownership stay separate. Missing assets enter review/decommissioning policy. Preserve incident-linked evidence before raw-event expiry.

## RLS sketch

```sql
CREATE TABLE assets (
    workspace_id uuid NOT NULL,
    id uuid NOT NULL,
    hostname text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (workspace_id, id)
);
ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY assets_workspace_boundary ON assets
    USING (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.workspace_id', true), '')::uuid);
-- In the same authorized transaction as all resource queries:
-- SELECT set_config('app.workspace_id', $1, true);
```

Runtime credentials are non-owner without superuser/`BYPASSRLS`. Roles/scopes/audiences remain API/domain checks. Pool reuse and absent context are tested. Migration, retention and backup powers use separately controlled identities. RLS does not defend against host/database administrator compromise.

Partition high-volume evidence by receipt time. PostgreSQL global uniqueness across time partitions cannot omit the partition key; deduplicate in the compact receipt identity store. Benchmark receipt indexes/cleanup at the retained volume. Protected audit copies supplement application append-only permissions.

## Ingest envelope

`POST /api/v1/ingest/{connector_id}/events` authenticates a local/site connector. Server credential binding determines the workspace.

```json
{
  "events": [
    {
      "schema_version": 1,
      "source_event_id": "source:problem:78201",
      "source_asset_id": "host:10428",
      "condition_key": "trigger:22101:interface:wan0",
      "occurrence_id": "problem:78201",
      "state": "firing",
      "state_version": 1,
      "occurred_at": "2026-11-03T09:00:00Z",
      "severity": "critical",
      "summary": "WAN interface unavailable",
      "labels": {"interface": "wan0"},
      "evidence": {"trigger_id": "22101"}
    }
  ]
}
```

Recovery uses a new source-event ID and the same problem occurrence. `state_version` is optional if upstream ordering cannot be proved; reconcile uncertainty rather than manufacture a sequence from clock time. States are `firing`/`recovered`; severity is `info`/`warning`/`major`/`critical` and does not directly set business priority.

Default limits: 100 items and 256 KiB per request, 16 KiB per event, bounded labels/depth/strings. Reject duplicate event IDs within one batch. Hash canonical immutable content using a documented algorithm; server receipt time/transport attempts are excluded. Preserve hash algorithm/schema version.

Return per-item receipt/disposition: accepted, duplicate, quarantined or rejected. Accepted/quarantined status requires committed persistence. Matching hash retries deduplicate; changed content with the same ID conflicts. Structurally invalid envelopes return `400`; retryable limits/dependencies use `429`/`503` and `Retry-After`. Old events beyond the dedup horizon are quarantined for controlled replay/reconciliation.

## API inventory

Workspace resources use `/api/v1/workspaces/{workspace_id}/`. Every read, count, facet, export and mutation checks current membership/scopes/audience. Table suffixes below are relative to that prefix.

| Surface | Routes and rules |
| --- | --- |
| Identity | `/auth/login`, `/auth/callback`, `/auth/logout`; `/api/v1/me`, `/api/v1/me/workspaces` |
| Local platform | `/api/v1/platform/config`, `/nodes`, `/health`, `/releases`; platform permission, no unscoped operational payload access |
| Workspace/access | Workspace profile, `memberships`, `support-grants`; restricted create/update/revoke/approve actions |
| Inventory/services | `sites`, `teams`, `assets`, `services`, `coverage`, `overview`; scoped list/detail/create/edit |
| Connectors | `connectors`, `/test`, `/sync`, `/rotate-credential`, `quarantine/{id}/replay`; audited bounded jobs |
| Policy | `monitoring-profiles`, `policy-versions`, `/preview`, `/approve`, `/activate`; immutable versions and distinct approver |
| Alerts | `alerts`, `alerts/{id}`, `/acknowledge`, `/assign`, `/link-incident`; versioned domain actions |
| Incidents | `incidents`, `/{id}/updates`, `/{id}/transitions`; audience-specific timeline and recovery evidence |
| Maintenance | `maintenance`, `/{id}/approve`, `/{id}/cancel`; exact bounds/scope, no self-approval |
| Local paging | `oncall-schedules`, `notification-routes`, `escalation-policies`, `notifications`; test and acknowledgement evidence |
| Knowledge/handover | `runbooks`, `/{id}/versions`, `handovers`, `/{id}/accept` |
| Evidence | `attachments`, `/{id}/download`, `exports`, `evidence-manifests`, `retention-holds`; bounded authorized workflows |
| Reports/views | `reports/incidents`, `/coverage`, `/audit`, `saved-views`; scope rechecked at execution |
| Live UI | `stream?cursor=...`; scoped durable invalidation and snapshot/resync protocol |
| Connector/gateway intake | `/api/v1/ingest/{connector}/events`, `/heartbeat`, `/api/v1/callbacks/{gateway}`; independent bounded machine authentication |
| Health | `/health/live`, `/health/ready`; minimal safe status, private `/metrics` |

OpenAPI must specify methods/payloads for every implemented route. Do not infer arbitrary command execution from platform/connector APIs. Later diagnostics use the controlled session-gateway contract.

Keyset pagination defaults to 50, maximum 200, with whitelisted bounded filters/sorts. `If-Match` stale edits return `412`. Safe errors distinguish `401`, disallowed collection `403`, inaccessible resource `404`, state/idempotency `409`, limits `429` and retryable dependency `503`. No SQL/secrets/cross-workspace details in error bodies.

## State and policy rules

Implementation 0.1.0 uses `oncall_schedules`, `notification_routes` and `notifications` collection names (underscores) in the generated [OpenAPI contract](../api/openapi.json). The route/schedule API creates separately approved absolute intervals; schedules also support preview-bound weekly calendars with frozen UTC occurrences, explicit DST/rotation/exception decisions and exact-occurrence paging fences; notification root/stage uniqueness and responder membership foreign keys are enforced in migration 004. Gateway callbacks use channel-specific bearer credentials, explicit workspace enrollment and append-only deduplication records. Weekly calendars reuse existing schedule JSON and membership foreign keys under schema 020; [atomic replacements](ONCALL_REPLACEMENTS.md) now retain source/version/coverage reviews, approved cutover metadata and frozen routing bindings in existing schedule JSON; normalized standalone calendar revision tables, escalation policy builders and normalized per-attempt history remain future work. See [recurring calendars](ONCALL_CALENDARS.md) for API fields and matched-build installation limits. See [RESPONSE_COORDINATION.md](RESPONSE_COORDINATION.md) for the implemented behavior.

The `policies` collection now supports immutable severity definition/family revisions with preview/approve/activate/retire actions. Migration 005 adds same-workspace revision/source relations and a definition-protection trigger. Alert `source_severity` preserves original monitoring evidence; classification records the policy ID/revision/hash and keeps observed state and routing separate. Preview is a bounded current-record sample, with unchanged complete evidence required for approval and activation. Planned duration/suppression/service-impact policies remain separate; see [POLICY_CONTROL.md](POLICY_CONTROL.md).

Keep last observed alert state, freshness, acknowledgement and routing separate. Stale source data yields unknown present health without inventing recovery. Maintenance/policy suppression has reason, exact bounds and policy version.

Incidents progress open → investigating → monitoring → resolved → closed. Failed validation returns to investigating. Resolution requires restoration time/evidence; closure requires owner, summary and code. Reopening is explicit and audited. Notification delivery and human acknowledgement have separate states; retries never reset original deadlines.

On-call schedules use timezone-aware recurrence and UTC occurrences, with holiday/override precedence and explicit uncovered periods. Preview the next coverage interval before activation; DST transitions do not silently leave a gap.

Service availability uses agreed checks/intervals and exclusion policy. Union overlapping outage intervals, preserve unknown intervals and redundancy assumptions, and version the measurement policy. MTTA/restoration definitions, missing acknowledgements and sample sizes accompany reports.

[Reviewed fallback resends](PAGING_RECONCILIATION.md) retain the same physical notification/root/stage identity, add bounded exact retired snapshots and independent current/historical delivery callback projections in existing schema-020 JSON, and authorize a unique delivery UUID after separate source/target/gateway and duplicate-risk review. Schema-2 gateway requests deduplicate by delivery_id and callbacks echo it; omitted delivery_id always selects the original legacy delivery. Original deadlines and root/stage constraints remain. Matched API/worker/console and actual local gateway qualification are required.
