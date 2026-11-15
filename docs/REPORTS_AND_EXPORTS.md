# Scoped operational reports and CSV exports

Implementation 0.1.0 · B-16/F-028 foundation. Use [BUILD_STATUS.md](BUILD_STATUS.md) for verification limits. These reports measure available operational evidence; service SLI, historical uptime and capacity reporting remain separate work.

## Report access and budget

`GET /api/v1/workspaces/{ws}/reports/{report}` supports `incidents`, `acknowledgements`, `outcomes` and `coverage`. `format` is `json` by default or `csv`. An optional exact `site` narrows the caller's permitted scope; it never broadens it. Unknown, repeated or oversized parameters fail validation. Incidents, acknowledgements and outcomes additionally require explicit `from`/`to` RFC 3339 timestamps with a timezone. Coverage accepts no historical interval.

The request authenticates the current user and rereads workspace membership. Suspended/archived evidence requires an admin, lead or auditor; site boundaries remain enforced. There are no reusable public download URLs or cached report payloads. Every new download uses current records and permissions. A role/scope change can deny a retry.

Each selected collection has a 2,000-record synchronous budget and a ten-second request deadline. SQL reads fixed metadata projections with workspace/site filters and a bounded LIMIT. If a collection exceeds the budget, the request returns HTTP 413 `report_limit`; no partial totals or CSV are delivered. Narrow the site scope. Incident and acknowledgement selection currently scans all scoped incident/alert/notification metadata before applying the opening interval, so a narrower date interval alone does not bypass this collection budget.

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

### Recorded closure (OPS-UI-002)

The same opening cohort additionally returns
`formula_version=incident-opening-to-current-closure-v1`, `summary.closure` and
per-row `closure_measurement_status`, `recorded_closure_seconds` and
`recorded_closure_nanoseconds`. Existing restoration fields retain their contract.

```text
recorded_closure_nanoseconds = latest eligible closed_at - original created_at
mean_recorded_seconds = sum(valid nanoseconds) / (closure.samples × 1,000,000,000)
```

Current `state=closed` is mandatory. A retained old closure on an investigating,
monitoring or resolved incident is `not_currently_closed`. Closed records with
absent clocks are `missing_closure`; malformed, negative, future or
before-latest-reopening closures are `invalid_closure`. A present latest
reopening clock that is malformed, before opening or after `as_of` is
`invalid_reopening`. Validation order is current state, missing/invalid closure,
then reopening consistency. These mutually exclusive categories and `samples`
partition `cohort_incidents`. Opening exclusions retain their existing separate
counts. Closure at opening is a valid zero sample; no valid samples yields null.

Closure may occur after `to`. Reclosing replaces the eligible sample with the
latest closure, measured from original opening, rather than measuring only the
latest episode. Durations are exact decimal second strings/integer nanosecond
strings; `total_nanoseconds` is an integer string and `mean_recorded_seconds`
is a reduced `{numerator,denominator}` rational in seconds or null. These values
preserve nanosecond precision and durations longer than Go's `time.Duration`.
Closure measures recorded coordination time; it does not prove restoration,
incident verification, outage duration, MTTR or service availability.

Incidents now includes an explicitly loaded closure summary. Expand **Opening
interval and site**, choose UTC opening bounds/site, and **Load closure
summary**. Queue search/status/priority/ownership filters do not define this
report's cohort. Samples, exclusions and the report interval/site/`as_of` remain
visible. Context/stream changes invalidate it; errors and malformed/foreign or
incomplete responses clear old values. Reports reuses the summary and adds
per-row closure status/duration beside existing restoration evidence. It uses
the complete authorized report, never totals over the displayed queue/page.

CSV appends `reopened_at`, `closure_measurement_status`,
`recorded_closure_seconds` and `recorded_closure_nanoseconds`; existing columns
remain in order. Select columns by header. The synchronous budget, metadata-only
projection, no-store, current authority and audit-before-delivery remain unchanged.
See [closure implementation and evidence](reports/INCIDENT-CLOSURE-SUMMARIES.md).

## Human acknowledgement cohort (REP-006)

Choose **Human acknowledgement cohort** in the console or request `reports/acknowledgements?from=...&to=...`. Formula version `detection-to-first-human-ack-v1` selects retained first firing timestamps in **[from, to)** and evaluates current evidence at `as_of`. `detected_at` is written once for newly processed occurrences and survives recovery: `source_event` uses the firing event timestamp; `source_sample` uses the numeric firing sample; `local_evaluation` uses the coverage detector firing time. Latest `observed_at`, incident creation, delivery acceptance and recovery never substitute for initial detection. Legacy occurrences are not backfilled from later transitions; recovery-only records remain unknown.

A valid sample requires the earliest recorded human acknowledgement with a member UUID, a valid timestamp between detection and `as_of`, and a known source (`console`, `gateway.primary` or `gateway.fallback`). Notification evidence must match both alert ID and exact site. Original and escalated notifications may contribute; one alert occurrence contributes one duration. Notification retries, extra paging stages and later console acknowledgement cannot increase the sample denominator or replace earlier valid engagement. Gateway acknowledgement timestamps represent authenticated callback receipt, not an unverified gateway-supplied action time. Gateway acceptance and recipient delivery do not count as human acknowledgement.

```text
recorded_acknowledgement_nanoseconds = first_human_ack_at - detected_at
mean_recorded_acknowledgement_seconds = sum(valid nanoseconds) / (samples × 1,000,000,000)
```

Per-row seconds are exact decimal strings and nanoseconds are integer strings. The mean is a reduced rational `{numerator, denominator}` in seconds, displayed as a fraction. This preserves nanosecond precision and long historical durations without floating-point loss or duration overflow. No samples produces `null`.

`cohort_alerts` is the interval denominator. `acknowledgement_samples`, `unacknowledged_firing`, `recovered_without_acknowledgement` and `invalid_acknowledgement` partition that cohort. Missing/invalid/future detection clocks have separate counts and explicit rows with `in_detection_cohort=false`; their interval membership is unknown. Valid detections outside the interval are counted and excluded. Invalid human evidence is counted even when another valid candidate exists. Source clock uncertainty remains a limitation; this is recorded response time rather than verified service outage time.

The fixed CSV whitelist includes occurrence identity, detection clock, selected acknowledgement timestamp/member/source/notification/stage, exact durations, evidence counts and measurement status. Narrative, notification history and transport errors remain excluded. Both alert and notification collections must fit the 2,000-row scoped budget; an oversized collection returns no partial result. Narrowing only the date interval does not bypass the collection budget.

## Independently approved restoration and resolution (REP-007)

Choose **Approved restoration and resolution** or request `reports/outcomes?from=...&to=...`. Formula version `incident-opening-to-approved-outcomes-v1` selects incident openings in **[from, to)**. Each incident produces one restoration row and one resolution row. Each measurement has its own valid sample denominator, exact nanosecond total and reduced rational mean. The console previews both outcomes separately; CSV exports their identity, confirmed time, basis, proposal and reviewer metadata, status and exact duration.

The incident detail panel proposes either a confirmed restoration time or the exact recorded resolution transition. Restoration can be proposed while monitoring, resolved or closed. Resolution requires a `resolved_at` transition; `restored_at`, closure and legacy timestamps cannot substitute. `operator_confirmed` and `external_confirmed` are declared evidence bases reviewed by humans. They do not establish independent automated service truth or prove an external system's assertion.

`POST /api/v1/workspaces/{ws}/incidents/{id}/outcome-propose` accepts exactly `outcome`, `occurred_at`, `basis`, `evidence`. `outcome-approve` accepts exactly `outcome`, `proposal_id`, `review_reason`. Fields are strings; narratives are bounded to 4,000 bytes, timestamps require a timezone, duplicate/unknown keys and query parameters are rejected. Both require CSRF and the current incident `If-Match` version. Proposal requires write permission; approval requires a different current lead/admin, also different from the actor who recorded resolution. The original proposal author must still be an active in-scope responder. Outcomes cannot predate opening or the current reopening, or lie in the future.

Both mutations review all active grouped signals and bind their current versions. Approval fails after a signal/group change, proposal replacement, reopening, stale incident version or authority revocation. There is no reusable cached approval result; a stale retry needs a fresh incident and signal review. Evidence and reviews are retained in the response timeline and audit. Restricted grouped evidence retains its audience filtering.

A new proposal replaces the current outcome's approval. The prior proposal/decision remains historical in the timeline and cannot count until a replacement is independently approved. Reopening allocates a new response episode; previous approvals remain historical. The report independently rechecks the current grouped signal scope. It excludes hidden or changed scopes rather than reporting restoration from incomplete evidence.

```text
approved_outcome_nanoseconds = current approved outcome time - original incident created_at
mean_approved_seconds = sum(valid nanoseconds) / (outcome samples × 1,000,000,000)
```

The interval selects opening records; an outcome may occur after `to` but its approval must exist by `as_of`. Reopened and unresolved incidents stay in the cohort as `open`. Other categories are `unverified`, `previous_episode`, `changed_scope`, `restricted_scope` and `invalid_evidence`. No samples produces `null`. These are original-opening-to-current-approved-outcome coordination durations, not episode-only outage time, MTBF or historical service availability.

Outcome projections exclude narratives and read at most 2,000 incident metadata rows. Each cohort incident contributes two export rows. Complete group review adds bounded related-record queries within the same ten-second deadline; dependency/budget failures deliver no partial totals. Large reports and background aggregation remain future work. New outcome implementation has not been tested; verification is deferred at the user's request.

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
