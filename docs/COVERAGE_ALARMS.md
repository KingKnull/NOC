# Scheduled monitoring coverage alarms

Implementation 0.1.0 · schema 011 · B-08/B-11 and F-014. The detector identifies missing recent check evidence; device and service health remain separate observations. See [expected checks](MONITORING_COVERAGE.md) and [build status](BUILD_STATUS.md).

## Approve the policy

In asset investigation, propose an expected-check profile and enable **Scheduled gap alarms**. Choose persistent-gap delay, initial commissioning grace and severity. A different lead/administrator approves checks and settings together. Pending proposals preserve the current detector; existing profiles default to alarms disabled.

The `monitoring-profile` action accepts an optional string field `gap_alarm_json`. Its JSON value is:

```json
{"enabled":true,"delay_seconds":300,"initial_grace_seconds":600,"severity":"major"}
```

Enabled policies require explicit delay 60–86,400 seconds, grace 0–86,400 seconds and `warning`, `major` or `critical`. `{"enabled":false}` disables detection when that revision is independently approved. Unknown fields and ambiguous/invalid timing are rejected. The revision retains a definition hash covering checks and alarm settings.

## Timing and continuity

Approval creates a durable per-asset schedule. Workers select indexed due metadata and evaluate up to 25 assets per workspace scan; the callable hard limit is 100 and the scan ticker is 250 milliseconds. Scalar global metadata contains no narrative/source payload. These settings are bounds, not demonstrated fleet throughput or detection latency.

`gap_since` begins when a worker first evaluates a gap. It does not reconstruct outage start. Eligibility is the later of `gap_since + delay` and `profile activation + initial grace`; commissioning grace is a lower bound, not an extra delay on every later gap. Never-observed, before-profile, stale sample/query, missing, disabled, error and disabled-connector evidence remain explicit.

Current sample/query freshness boundaries schedule reevaluation with a one-millisecond boundary increment. Otherwise schedules are revisited within one minute, subject to queue delay. Silent collector loss can therefore produce a gap without new ingress. Stopped workers and backlog can delay detection; monitor evaluation deadline age independently.

Newly accepted current evidence atomically resets pending continuity and recovers active coverage alerts with its receipt. Good then bad evidence between scans retains that recovery; the next evaluated gap gets a new delay and occurrence. Duplicate receipts, older/equal-time conflicting evidence and old samples cannot reset or recover gaps. Evidence must satisfy the active profile at local receipt time.

## Operational behavior

Eligible gaps create ordinary alerts with `origin=coverage`, check identity, profile revision/hash, explicit evidence meaning and distinct reserved `noc:coverage:` condition/occurrence IDs. Source ingress cannot impersonate that identity. Classification can change effective severity while preserving approved source severity. Gap alerts never update device state or `last_seen`; device recovery never recovers a gap.

Existing acknowledgement, incident and paging controls apply. Approved maintenance retains the gap and suppresses paging. Expiry reroutes an unresolved alert through the existing notification root/deadline flow. Recovery makes pending pages ineligible during routing/dispatch reconciliation. Gateway acceptance remains separate from human engagement.

Approved profile replacement retires former detector cycles atomically with `recovery_reason=profile_retired`, recording configuration retirement rather than source recovery. Disabled policies remove schedules/live state; alert/audit evidence remains retained.

Inactive workspaces are excluded from scans and retain paused schedules. Resume resets pending unproven continuity from the next evaluation, excluding suspension time from gap delay. Previously firing occurrences remain until qualified recovery or retirement.

## Console and commissioning

The scoped coverage endpoint returns `gap_alarm_policy`, `detection_status` (`active`, `disabled`, `workspace_paused`) and `alarm_checks` with prior evaluation times, eligibility and active IDs. Refresh evaluates current coverage without running the detector. Current workspace/site permissions apply to retained evidence.

Both `noc-worker` and development inline workers start coverage scanning. Base Compose sets `NOC_REQUIRE_COVERAGE_READY=1`, requiring a heartbeat within 30 seconds. Set this on other installations after commissioning the worker. A heartbeat alone does not prove timely evaluation.

| Installation gauge | Meaning |
| --- | --- |
| `noc_coverage_workers_alive` | Recent scan heartbeats |
| `noc_coverage_assets_due` | Active schedules currently due |
| `noc_coverage_assets_paused` | Retained schedules in inactive workspaces |
| `noc_coverage_oldest_due_age_seconds` | Oldest active deadline age, excluding paused workspaces |

Local doctor/support exports include these gauges. Preliminary Prometheus rules cover missing workers and evaluation delay. Qualify PromQL, receiver delivery and separate-host failure detection on the approved installation.

Commission schema 011 with matching binaries and refreshed runtime grants in controlled maintenance. It adds forced-RLS detector state, workspace/asset/alert composite relations, scalar schedule metadata and coverage-worker kind. It neither backfills enabled profiles nor enables alarms implicitly.

Nine Go/domain/HTTP/race cases cover grace, health separation, interleaved recovery, silent-source expiry, retries/old samples, independent approval/retirement, maintenance/concurrent scans, pause/resume and invalid settings. PostgreSQL checks cover forced policy installation, relations, schedule writes and worker-kind compatibility. [Reusable monitoring templates](MONITORING_TEMPLATES.md) add immutable qualified definitions and explicit per-device mappings in schema 012. Live pgx/interprocess, browser, Telegraf/paging and enterprise load qualification remain pending. [Retained check receipts](MONITORING_HISTORY.md) add scoped evidence in schema 013. Schema 016 adds [retained profile and detector timelines](MONITORING_TIMELINE.md), receipt-linked recovery, baseline/resume evidence and frozen initial maintenance routing. Long-term retention, complete interval reconstruction and qualification remain separate work.
