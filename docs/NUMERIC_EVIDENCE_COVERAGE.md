# AETHER ATLAS — numeric evidence coverage

Implementation 0.1.0 · database schema 020 · 4 November 2026. This extends [approved numeric conditions](METRIC_CONDITIONS.md) within the existing Telegraf collector panel and response cockpit. It requires matching API/worker/console builds and introduces no migration. Complete installed-device, database, store, gateway and browser qualification remains open.

## Problem and behavior

A collector can emit healthy heartbeats and memory values while its selected CPU or disk series disappears. Whole-stream coverage cannot establish that every approved numeric field is present. A rule can now raise its own missing/untrusted-evidence alarm, independently of its threshold fault.

| Observation | Threshold condition | Selected-value coverage |
| --- | --- | --- |
| No selected value since commissioning | Unobserved; no invented breach | Pending gap; may fire after approved delay/grace |
| Latest value exceeds its freshness budget | Last fault retained; clear cannot be inferred | Stale; may fire after the gap delay |
| Conflicting, ambiguous, unsupported-identity or future evidence | Uncertain; no trusted clear | Untrusted; may fire after the gap delay |
| Fresh unrelated metrics or heartbeats arrive | No substitute for selected evidence | Existing gap remains |
| Fresh trusted CPU value arrives but still breaches its threshold | Threshold fault remains independently active | Evidence gap recovers |
| Old replay or clock rollback makes a stored value appear current | No new sustained evidence | Existing fault awaits new evidence |

Neither numeric alert origin establishes device/service availability. Source-derived availability excludes both threshold and evidence-gap faults. A recovered gap means evidence resumed; incident restoration still requires the existing independent validation and closure requirements.

## Explicit policy

Add this optional object to a complete numeric rule in `rules_json`:

```json
"gap_alarm": {
  "enabled": true,
  "delay_seconds": 60,
  "initial_grace_seconds": 300,
  "severity": "warning"
}
```

Enabled policies require an explicit 60–86400-second delay, 0–86400-second initial grace and warning/major/critical severity. Omission preserves previous rules and approval fingerprints without enabling an alarm. Explicit `{"enabled":false}` remains compact and disabled. Both submitted and canonical rule arrays must fit the 16,000-byte limit; the limit remains 1–30 rules per collector.

The existing proposal/independent approval workflow binds the complete rules to the current collector definition, asset/source identity and site. A different lead/admin approves the exact fingerprint. Changing gap timing or severity requires a new independently reviewed numeric policy; ordinary stream-profile approval cannot authorize those changes.

## Evaluation and deadlines

The detector shares the durable per-asset coverage queue with heartbeat/stream checks. Approval schedules evaluation; accepted numeric ingress evaluates immediately and preserves any earlier shared deadline. The coverage worker evaluates silence without new traffic and combines stream and numeric deadlines. Disabling or replacing the stream-alarm profile preserves independently active numeric scheduling.

For an unobserved rule, the gap starts at policy approval. A trusted sample stays current through its inclusive `max_age_seconds` boundary; staleness begins just after that boundary. Invalid evidence starts a gap from its recorded rejection. Eligibility is the later of gap start plus delay and approval plus initial grace. Eligibility is a due time, not a delivery guarantee: worker lag, maintenance, routing and gateway state remain visible operational facts.

Workspace suspension prevents evaluation. Resume resets an unproven pending gap, including a rule never evaluated before suspension. An already firing gap retains its occurrence and original observation. The scheduler never synthesizes recovery from elapsed time or an old sample.

## Recovery, retirement and evidence

Alerts use `origin=metric_coverage` and reserved `noc:metric-gap:` condition/occurrence namespaces. Upstream events cannot impersonate that detector at acceptance or queued processing. Firing commits detector state, alert, audit and applicable paging intents atomically in the operational transaction. Existing maintenance and routing rules apply.

Only new fresh, ordered, trusted selected-series ingress can recover an active gap. Recovery validates the exact rule, collector, asset/site and policy binding. Replays, rejected writes and pre-expiry samples after clock rollback cannot recover a fault. A stale gap requires a sample after the freshness-loss boundary. The `fresh_numeric_evidence` recovery reason retains the sample time, hash/value and policy evidence; the threshold condition is evaluated separately.

Policy/config replacement, explicit retirement or collector disable retire both detectors and preserve firing faults. New paging claims are fenced; already admitted gateway requests retain delivery history. A lead/admin can separately reconcile a retired firing gap with supporting operator validation. That assessment preserves the original source observation and never creates a new numeric observation.

The conditions endpoint exposes optional coverage phase/status, gap/eligibility/evaluation times and a scope-checked alert link beside each configured rule. Site revocation is rechecked on every read. A stale projection awaiting a sweep says `awaiting_evaluation`; it does not claim a current evaluated result. Inactive/retired states remain explicit. The response cockpit distinguishes restored evidence, threshold clear and operator assessment.

## Qualification

The [verification record](../artifacts/verification/numeric-evidence-coverage-020.json) records the final fixture/race/frontend/contract/build and limited static-layout checks. Tests exercise selected-value disappearance with healthy heartbeats, quiet collectors, inclusive freshness boundaries, uncertainty, replay, clock rollback, store failure, transaction rollback/concurrent sweeps, maintenance, retirement, disabled stream policies, pause/resume and current authorization/binding checks.

These are implementation checks. Real PostgreSQL/RLS concurrency, collector/device/store/gateway delivery, hydrated browser/keyboard/accessibility/reconnection, restart/power-loss/disk/backpressure, HA/PITR/restore/offline installation and enterprise load still need the [acceptance exercises](TESTING_AND_ACCEPTANCE.md) and [pilot matrix](PILOT_SUPPORT_MATRIX.md). [Monotonic rates](METRIC_COUNTER_RATES.md), [guided configuration](METRIC_CONDITIONS.md) and [historical backtesting](NUMERIC_POLICY_BACKTEST.md) now have separate implementation evidence. Rate baselines/resets/gaps are not comparable evidence and cannot recover a firing selected-rate gap; a new derived rate can recover it independently of a threshold fault. Compound/enum rules, discovered topology and anomaly intelligence remain unfinished.
