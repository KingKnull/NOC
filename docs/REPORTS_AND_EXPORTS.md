# Scoped operational reports and CSV exports

Implementation 0.1.0 · B-16/F-028 foundation. Use [BUILD_STATUS.md](BUILD_STATUS.md) for verification limits. These reports measure available operational evidence; service SLI, historical uptime and capacity reporting remain separate work.

## Report access and budget

`GET /api/v1/workspaces/{ws}/reports/{report}` supports `incidents` and `coverage`. `format` is `json` by default or `csv`. An optional exact `site` narrows the caller's permitted scope; it never broadens it. Unknown, repeated or oversized parameters fail validation. Incidents additionally require explicit `from`/`to` RFC 3339 timestamps with a timezone. Coverage accepts no historical interval.

The request authenticates the current user and rereads workspace membership. Suspended/archived evidence requires an admin, lead or auditor; site boundaries remain enforced. There are no reusable public download URLs or cached report payloads. Every new download uses current records and permissions. A role/scope change can deny a retry.

Each selected collection has a 2,000-record synchronous budget and a ten-second request deadline. SQL reads fixed metadata projections with workspace/site filters and a bounded LIMIT. If a collection exceeds the budget, the request returns HTTP 413 `report_limit`; no partial totals or CSV are delivered. Narrow the site scope. Incident selection currently scans all scoped incident metadata before applying the opening interval, so a narrower date interval alone does not bypass this collection budget.

This foundation is below the 10,000-device verification target. Background report jobs, higher-volume indexed aggregation, capacity usage and permission checks at queued execution/download time remain necessary for the full enterprise reporting feature.

## Incident opening cohort

Select incidents created in the half-open interval **[from, to)**, at most 366 days wide, and evaluate their current records at `as_of`. All returned timestamps are UTC. The console's datetime controls are explicitly labeled UTC.

For currently resolved/closed incidents with valid opening and restoration timestamps:

```text
recorded_restoration_seconds = latest recorded restored_at - created_at
mean_recorded_restoration_seconds = sum(valid durations) / restoration_samples
```

Restoration can occur after `to`; the interval selects opening records, not completion events. A reopened incident is excluded from the restoration denominator until it is resolved again. The latest recorded restoration replaces the duration sample after another resolution. This is creation-to-recorded-restoration coordination time; it does not establish fault detection time, outage duration or service availability.

The report exposes cohort count, valid sample count, not-currently-restored count, missing-restoration count, invalid-restoration count, missing/invalid opening count and outside-interval count. Invalid opening timestamps and future openings are excluded and counted. Negative, malformed or future restoration timestamps are excluded and counted. No valid samples produces JSON `null`, displayed as **No valid samples**.

Example: an incident opens at 08:00 and records restoration at 11:30. An opening interval 08:00–11:00 includes the incident and its 12,600-second recorded duration when evaluated after restoration. Reopening it excludes that sample until another restoration is recorded.

## Current observation coverage

Coverage reports expose in-scope asset/connector identity, binding and freshness. Asset `last_seen` has a 300-second observation budget; connector heartbeat `last_seen` has a 120-second reachability budget. Timestamps more than 60 seconds in the future are `clock_skewed`. Other categories are `current`, `stale`, `never_observed` and `invalid_timestamp`. Disabled connectors remain explicit.

Stale/invalid/skewed asset observations have effective state `unknown`; their original observed state remains a separate field. Bound/unbound asset counts and unknown observed states remain distinct from freshness. A connector outside the current site scope is not read; its asset binding is `unverified_in_scope`, preserving the caller's boundary.

A collector heartbeat proves reachability only. Asset `last_seen` is event-fed and unchanged healthy devices can become stale. Schema 009 adds separately evaluated, independently approved expected-check profiles and periodic Telegraf item reconciliation/sample evidence. Reports include profiled/unprofiled/covered assets, expected/current check counts and explicit missing/disabled/error/stale/before-profile check rows. See [MONITORING_COVERAGE.md](MONITORING_COVERAGE.md) for exact semantics and commissioning. Schema 010 adds reviewed complete-snapshot inventory imports; bulk review, expected-check history, live source qualification and scheduled gap alarms remain required. Neither healthy asset count nor current check coverage is an uptime percentage.

## CSV behavior and evidence

Incident CSV fields are identifiers, incident number, site/state/priority/owner, opening/restoration/closure timestamps, measurement status and recorded duration. Coverage CSV adds check key, source/coverage status, approved profile revision, expected/current check counts, freshness budget and original sample/reconciliation/receipt timestamps to asset/connector metadata. Profile change reasons are excluded. Each row includes report ID, workspace ID, `as_of` and incident interval. Up to 32 expected-check rows per selected asset fit within the synchronous coverage budget.

Narrative summaries, descriptions, notes, restricted timelines, source evidence and credentials are excluded by a fixed metadata whitelist. Text cells are limited to 1,024 Unicode characters with an explicit ellipsis when shortened. Spreadsheet formula-leading cells (`=`, `+`, `-`, `@`, including hidden leading whitespace/control characters) and tab/newline-containing cells are prefixed with an apostrophe. CSV quoting is handled by Go's CSV encoder.

The console previews up to 200 rows; CSV contains all selected report rows within the budget. **Export current CSV** makes a new request, so its timestamp/records can differ from the displayed JSON report. No report attachment is persisted. Empty results produce a header-only CSV. JSON carries formulas, summary counts and limitations; use it alongside the CSV when interpreting an export.

Report creation/download is audited with report ID, kind, scope, interval, timestamp and row count. Failure to commit the access audit prevents report delivery. This records authorized generation, not proof that the browser saved the file. Responses use `Cache-Control: no-store`. Browser download requests are aborted when switching away from the workspace.

The implemented routes and parameters are in [the generated OpenAPI contract](../api/openapi.json). Tests cover interval boundaries, restoration after the opening interval, reopened incidents, missing/invalid evidence, unknown telemetry, out-of-scope bindings, narrative exclusion, formula neutralization, role/site retry checks and refusal of oversized reports. Live SQL driver/RLS and browser/download qualification remain pending.
