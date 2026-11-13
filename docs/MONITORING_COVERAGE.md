# Expected checks and periodic coverage

Implementation 0.1.0 · evidence schema 009, scheduled detection schema 011 · F-011/F-012/F-014 foundation. See [build status](BUILD_STATUS.md) for remaining qualification work.

Each asset can have a named expected-check profile with 1–32 unique source check keys and explicit freshness budgets from 60 to 86,400 seconds. An engineer proposes the profile; a different lead/administrator approves it. Approval activates a new revision. The previous approved profile stays active while a replacement awaits approval. This controls the coverage denominator and does not configure executable monitoring or device credentials.

From asset investigation, choose **Propose expected-check profile**, enter its name/checks/change reason, then have another authorized person approve it. The console fetches a scoped coverage snapshot. **Refresh evidence** evaluates current server time; the displayed snapshot does not silently pretend to remain current.

Example checks:

```json
[{"key":"source:item:123","max_age_seconds":300}]
```

API actions are `POST /api/v1/workspaces/{ws}/assets/{id}/monitoring-profile` with string fields `profile_name`, `checks_json`, `reason`, and `POST .../approve-monitoring-profile` with `{}`. Both require CSRF, current `If-Match` and support durable mutation retries. `GET .../coverage` requires current workspace/site read permission; retained evidence roles can inspect paused workspaces.

Optional approved settings now create [scheduled coverage alarms](COVERAGE_ALARMS.md), with explicit delay/grace/severity, atomic receipt recovery and independent worker measurements. Profile proposal includes optional `gap_alarm_json`; alarms default to disabled.

## Observation contract

`POST /api/v1/ingest/{connector}/observations` accepts 1–100 observations. The existing connector bearer credential determines the workspace. Active workspace, enabled connector, asset source binding, connector site and approved check key are verified inside the commit.

```json
{"observations":[{
  "schema_version":1,
  "source_observation_id":"source:observation:stable-identity",
  "source_asset_id":"source:host:9",
  "check_key":"source:item:123",
  "observed_at":"2026-11-03T12:01:00Z",
  "sampled_at":"2026-11-03T12:00:55Z",
  "status":"observed"
}]}
```

`observed_at` is the original source reconciliation/query time. `sampled_at` is the upstream item's original measurement time, required for `observed`. `missing`, `disabled` and `error` report source-definition gaps without inventing a sample. Item values, error narratives and credentials are excluded from this contract. `observed` means a sample exists; it does not mean the measured device is healthy.

Receipt, latest projection and UI change cursor commit atomically. Identical delivery returns the original receipt; changed content under the same identity conflicts. Reconciliation time orders observations. An older observation returns `stale`; equal-time contradictory status/sample evidence returns `ordering_conflict`. Retries preserve source clocks and initial receipt time. A query clock over 60 seconds ahead is rejected; a sample over 60 seconds beyond its query is invalid. Durable outcomes are `accepted`, `duplicate`, `stale` and `rejected`; `retry` requires the adapter to retain its intent. Rejected commissioning/mapping evidence requires a fresh observation after repair.

Forced RLS protects both tables. Latest observations additionally have a composite workspace/asset/connector FK. Receipt evidence is append-only to runtime. Only active profile keys are selected for presentation; older receipts/projections remain retained evidence.

## Coverage semantics

Coverage evaluates every expected key; absent evidence remains `never_observed`. Samples or reconciliations from before activation remain `before_profile`. Old query evidence is `stale_reconciliation`; a current query containing an old upstream sample is `stale_sample`. Fresh `missing`, `disabled` and `error` remain gaps. Invalid/skewed timestamps remain explicit. An asset is `covered` only when every expected check has a recent sample and reconciliation. Unprofiled assets stay separate from the denominator.

New Telegraf approvals also bind `collector_definition_hash`. Coverage exposes that expected hash and each check's accepting hash. A prior collector definition remains `before_collector_configuration` even if its skewed source clock crosses the new activation time; unbound legacy evidence remains `collector_configuration_unverified`. Neither state can recover a gap alarm. The first accepted clock under a new collector definition is ordered independently of old-definition clocks. Legacy/source-neutral profiles without an expected hash retain their existing semantics; independent collector reapproval with matching API/worker builds establishes the new contract. Existing receipts are not rewritten. See [transaction boundaries and qualification](TELEGRAF_COLLECTION.md).

The scoped coverage report adds profiled/unprofiled/covered asset counts, expected/current check counts, coverage-state totals and per-check metadata rows. Profile change reasons/approval narratives are excluded from JSON/CSV reports. The existing 2,000-asset/connector collection budget and 32-check-per-asset budget fail without partial totals. CSV remains formula-protected. Collector heartbeat and event-fed asset freshness remain separately identified. No historical uptime, service SLI or health inference is produced.

## Telegraf commissioning

[Approved collector enrollment](TELEGRAF_COLLECTION.md) installs the `telegraf:heartbeat` and `telegraf:samples` expected checks and gap-warning policy. Telegraf uses the dedicated `/telegraf` ingress route; successful time-series acceptance creates source-clock coverage evidence. Internal input samples prove agent liveness independently of operational plugin samples. Older delivery retries do not refresh either check. The generic observation contract above remains the source-neutral monitoring foundation.

## Remaining release work

Live PostgreSQL/pgx/RLS and browser qualification, Telegraf version/permission/source-clock tests and retention-aware historical coverage are still required. Inventory discovery and atomic reviewed batch imports have implementation progress; scheduled gap detection ships in schema 011. [Qualified template/version governance](MONITORING_TEMPLATES.md) ships in schema 012 with explicit independently approved device mappings. [Retained check receipts](MONITORING_HISTORY.md) ship in schema 013 with original admission/profile provenance and scoped chronological paging; detector timelines and availability history remain separate. Receipt volume grows with every item reconciliation; measure storage/retention before scaling. This implementation does not establish the 10,000-device capacity target.
