# Qualified monitoring templates

Implementation 0.1.0 · schema 012 · B-08/B-11. This library reuses approved check requirements across explicitly reviewed device mappings. See [monitoring coverage](MONITORING_COVERAGE.md), [scheduled alarms](COVERAGE_ALARMS.md) and [build status](BUILD_STATUS.md).

## Definition and authority

A template defines its name, accountable owner, workspace/site scope, connector kind, device type, 1–32 logical check slots, freshness budgets, gap-alarm settings, local qualification evidence and review deadline. Each slot has a unique key and a freshness budget of 60–86400 seconds. Gap-alarm settings use the existing independently approved profile policy; omission disables alarms.

Engineering proposes a draft. A different lead or administrator approves the immutable definition. Qualification evidence is an operator-supplied local reference; the application does not independently certify vendor compatibility. The review deadline must be future and within 366 days when proposed. Expired drafts cannot be approved. Approved definitions become unavailable for new bindings when their review deadline arrives.

An empty site means shared inside this workspace. Site-scoped members may read shared definitions, but only members with whole-workspace authority can create, approve or retire them. Site-specific definitions require that site's authority. Workspace boundaries apply to definitions, references, collection counts, snapshots and stream invalidations. Shared read access grants no shared write permission, including during cached mutation retries.

## Revision and retirement

Definitions, qualification evidence and proposal provenance are immutable. Creating a revision allocates the next unique family revision, references its predecessor and starts a new independent approval cycle. Family site, connector kind and device type stay fixed; create a new family to change them. Resource `version` tracks governance mutations and is separate from `template_revision`.

The library retains at most 2,000 revisions per workspace and uses paginated metadata search. Lead/administrator retirement requires a reason and prevents new device proposals and pending binding approvals. Already applied profiles retain their approved snapshot and continue until explicitly replaced. Retirement and qualification expiry do not silently remove checks or coverage alarms. Existing profiles display the source template revision, owner and review deadline so engineering can schedule replacement.

## Apply to a device

1. Configure and qualify the actual source checks on the local monitoring system.
2. In asset investigation, select an approved, currently qualified template for the device type and site.
3. Map every logical slot to a distinct concrete source check key. For Telegraf, `telegraf:heartbeat` and `telegraf:samples` refer to the independently commissioned collector coverage signals. Value-specific alert policy remains future work.
4. Supply the mapping review reason and propose the bound profile. Existing active checks continue while this candidate awaits approval.
5. A different lead or administrator reviews the concrete keys and approves the device profile. The transaction rechecks qualification, governance version, site, device type, connector kind and enabled source before activation.

Missing/extra slots, duplicate JSON slot keys, repeated source keys and malformed/trailing JSON are rejected. Matching connector kind alone does not prove that an item exists; qualify each mapping against its source. No upstream templates or items are installed by this workflow, and applying a definition does not certify device health. Fresh accepted observations establish check coverage under the new approved profile.

Applied profiles retain the template ID, family/revision, approved resource version, definition hash, owner, qualification deadline and concrete bindings. These references are protected by workspace composite foreign keys. A later template revision does not rewrite earlier device evidence.

## Implemented API

Use authenticated same-origin requests with CSRF and stable `Idempotency-Key` values. Actions also require the current target resource version in `If-Match`. See the generated [API contract](../api/openapi.json).

| Endpoint | Purpose |
| --- | --- |
| `GET /api/v1/workspaces/{ws}/monitoring_templates` | Scoped page with `limit`, `cursor`, `q`, `status`, `site`; computed `usable` and `review_overdue` |
| `POST /api/v1/workspaces/{ws}/monitoring_templates` | Propose immutable family/revision using `MonitoringTemplateDraft` fields |
| `POST /api/v1/workspaces/{ws}/monitoring_templates/{id}/approve` | Different lead/admin approves a current draft; empty body |
| `POST /api/v1/workspaces/{ws}/monitoring_templates/{id}/retire` | Record retirement with `reason` |
| `POST /api/v1/workspaces/{ws}/assets/{id}/monitoring-template` | Propose mapping with `template_id`, `template_version`, `bindings_json`, `reason` strings |
| `POST /api/v1/workspaces/{ws}/assets/{id}/approve-monitoring-profile` | Independently approve the device candidate; empty body |

Example draft fields:

```json
{
  "name": "Core router baseline",
  "owner": "Network engineering",
  "site": "Tripoli DC",
  "connector_kind": "telegraf",
  "device_type": "Router",
  "slots_json": "[{\"key\":\"connectivity\",\"max_age_seconds\":300}]",
  "gap_alarm_json": "{\"enabled\":false}",
  "review_due_at": "2027-02-01T00:00:00Z",
  "qualification_evidence": "Local lab record ROUTER-2026-11",
  "reason": "Reviewed required periodic checks"
}
```

Use the returned approved template's UUID and current resource version for a binding. `bindings_json` can be `{"connectivity":"telegraf:heartbeat"}` encoded as a string; its keys must match the approved definition exactly. A revision proposal additionally supplies `base_template_id`.

## Verification and commissioning

Nine Go/domain/HTTP/race cases cover independent definition/device approval, immutable hash round trips, scoped/shared reads, shared-write denial, revision concurrency, qualification/retirement gates, changed source authority, malformed mappings, lost-response retries and revoked management scope. PostgreSQL checks cover repeatable migrations, forced RLS policy installation, immutable definition/provenance, retained-delete restrictions and cross-workspace candidate/active-profile references.

Apply schema 012 and refreshed runtime grants with matching API/worker/CLI binaries through controlled installation maintenance. [Retained check receipts](MONITORING_HISTORY.md) add original profile/template provenance in schema 013. Qualify the frontend build/browser flow, live pgx/RLS concurrency, actual collector signal mapping and vendor/device matrix before a pilot. Enterprise load, detector/profile timelines, template rollout campaigns and retention-aware cleanup remain future work.
