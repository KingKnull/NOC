# Log Intelligence — Statistical Anomaly Detection

This document describes the anomaly detection subsystem as implemented. It is
deliberately narrow: deterministic statistics over bounded, already-authorized
events. Nothing in this subsystem is machine learning, and nothing here should
be described as detecting compromise.

## 1. Deviation from the original specification (ADR-011)

ADR-011 (`docs/decisions/ADR-011*`, accepted 2026-11-14) makes AETHER ATLAS
strictly AI-free: no ML, no Isolation Forest, no LLM, including optional or
local variants. The feature prompt for this work asked for Isolation Forest as
an "optional advanced detector" (§7.5) and used ML framing throughout.

**The ML request is intentionally not implemented.** Isolation Forest is not
present in the codebase in any form, and the API rejects `type:
"machine-learning"` (see `TestAnomalyDetectorValidationRejectsUnsafeConfig`).
Everything the specification needs operationally — volume, frequency, novelty,
statistical, behavioral and sequence detection with explainable scoring,
baselines and correlation — is implemented with robust statistics and explicit
rules instead. `behavioralDetector` is a learned *profile* (observed hours,
source IPs, privilege actions), not a learned model in the ML sense.

## 2. Where the code lives

| Concern | Location |
|---|---|
| Statistics, baseline learning, scoring, correlation | `backend/internal/logintel/anomaly_stats.go` |
| Detector implementations (`AnomalyDetector` interface) | `backend/internal/logintel/anomaly_detectors.go` |
| Pipeline orchestration, persistence, alert bridge | `backend/internal/platform/logs_anomaly_pipeline.go` |
| HTTP API | `backend/internal/platform/logs_anomaly.go` |
| Migration (new `log_records` kinds) | `backend/db/migrations/043_log_anomaly.sql` |
| Active detector controls | `frontend/src-svelte/AnomalyDetectors.svelte`, `frontend/src-svelte/logDetectors.ts` |
| Other active log intelligence reads | `frontend/src-svelte/LogIntelligence.svelte`; full archived workflow parity remains open |
| Historical console | `frontend/archive/react-console-legacy.tar.gz`, including the former `LogAnomalies.tsx` |
| Unit tests (statistics + detectors) | `backend/internal/logintel/anomaly_*_test.go` |
| API/pipeline tests | `backend/internal/platform/logs_anomaly_test.go` |

`log_records` gained the kinds `baseline`, `anomaly`, `detector_config`,
`template` and `investigation`. Existing kinds, RLS policies, the retention
fence and the immutability history are unchanged.

## 3. Pipeline

```
VictoriaLogs (retained events, bounded window)
        │  logWindowAt: 200 events/page, MaxRuleEvents cap, snapshot-bound
        ▼
Template extraction (Fingerprint, shared with the pattern view)
        │
        ▼
Per-group complete-bucket series ──► LearnBaseline (median/MAD/mean/stddev/CUSUM seed)
        │                                  │
        ▼                                  ▼
Detector.Detect(ctx, AnomalyInput) ──► AnomalyResult{Anomalies, Baselines, Templates}
        │
        ▼
Score + SeverityFor + explanation (score is a triage ranking, not a probability)
        │
        ▼
persistBaseline / persistTemplate / persistAnomaly (idempotent by deterministic id)
        │
        ├─► Correlate(): identity-backed cross-source investigations only
        └─► fireAnomalyAlert(): the existing alert + notification + audit path
```

The worker runs one bounded cycle per workspace per `logCycle` (7s deadline),
after receipts and rules. `POST .../logs/detectors/{id}/evaluate` runs the same
cycle on demand for authorized administrators/leads.

## 4. Detectors

All implement `logintel.AnomalyDetector`:

```go
type AnomalyDetector interface {
    Kind() string
    Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error)
}
```

| Type | Method | Notes |
|---|---|---|
| `volume` | Median/MAD robust z over fixed buckets | Buckets only from complete windows; partial bucket excluded (up to one window of latency). Detects increases **and** decreases. |
| `frequency` | Repetition count per window vs baseline | Requires ≥2 matching events in the window; a single unique event is never called repetition. |
| `novelty` | Template lifecycle comparison | New and rare templates. Cold start reports `learning`, not anomalies. Templates are tracked even while learning. |
| `statistical` | Robust z on numeric structured fields | Fixed field allow-list (`bytes`, `duration_ms`, `status_code`, …) so identifiers are never numerically profiled. |
| `behavioral` | Per-user profile: hours, source IPs, privilege actions | Requires `min_samples` prior observations; an unseen hour needs ≥4 observed hours first. |
| `sequence` | Configured ordered steps with gap bounds | Separate from deterministic rule sequences; three built-in sequences, all operator-visible and configurable. |

Every detector:

* honours `ctx` cancellation (the pipeline bounds each detector to 5s);
* returns `ErrAnomalyBudget` instead of silently truncating
  (`MaxAnomalyEvents` 50 000, `MaxAnomalyBuckets` 2 048,
  `MaxAnomalyGroups` 512, `MaxAnomalySignals` 2 000, `MaxSequenceSteps` 8);
* emits `StateLearning` / `StateInsufficientData` rather than a `ready`
  baseline when samples are insufficient (cold start is explicit).

A configured sequence takes 1 to `MaxSequenceSteps` steps. A single step is
valid and is not degenerate: `repeated service failure` is exactly that, with
the repetition carried by the step's `min_count`. Validation originally required
at least two steps, which made the built-in definitions unrepresentable -- they
could not be round-tripped through `Validate()` at all. Ordering across steps
only has meaning from two steps upward.

## 5. Explainable scoring

`Score(deviation, rarity, criticality, threshold)` returns a 0–100 score and a
component breakdown (`deviation`, `rarity`, `criticality`) that sums to the
total. The weights are fixed and published, not tuned per test: deviation is
60 points and reaches full credit at **twice** the configured threshold (so a
marginal detection cannot become `critical` on deviation alone), rarity is 20
points from a 0–1 detector-supplied estimate, and criticality is 20 points.

`criticality` comes only from declared asset context: an event may carry
`asset_criticality` (`critical`/`tier1` → 1.0, `high`/`tier2` → 0.8,
`medium`/`tier3` or absent → 0.6, `low`/`tier4` → 0.3). Undeclared is the
medium default; a detector never assumes an unknown host is critical. Because
`critical` needs 70 points and criticality maxes at 20, a deviation of less
than ~1.6× the threshold cannot reach `critical` at all even on a critical
asset — severity escalation always requires the observation itself to be far
from its own baseline.

The record keeps separate fields for:

* `anomaly_score` — triage ranking;
* `deviation_score` — the robust z (signed, so direction is visible);
* `confidence` — evidence quality from sample count and completeness;
* `severity` — `info` / `warning` / `critical` from the score;
* `baseline_state`, `detection_method`, `model_version` (`anomaly-stats-v1`).

Every anomaly also stores `expected_baseline`, `observed_value`,
`window_start`/`window_end`, `group_values`, `score_breakdown` and up to five
supporting `event_ids`. The explanation string states, in words, what was
compared and that the score is not a compromise probability — the API tests
assert that wording.

## 6. Baselines

`LearnBaseline` computes median, MAD, mean, standard deviation and a CUSUM
seed, and returns `insufficient_data` / `learning` / `ready` accordingly. Baselines
are persisted per detector group (deterministic id from the group key) with
sample count, bucket size, trained/expiry timestamps and the full statistics in
`definition`.

### Incremental evaluation

Buckets are **absolute** clock intervals (`Unix/size`), not offsets from a
moving window, so a bucket means the same thing in every cycle. The index is
floored against the **Unix epoch**, matching the `index*size` arithmetic that
rebuilds `window_start`/`window_end`. `time.Time.Truncate` rounds against Go's
year-1 zero time instead (62,135,596,800 s — 719,162 whole days — before the
epoch), so the two agree only for window sizes dividing that constant: of the
86,391 integer window sizes the API accepts, only 99 do. Using `Truncate` put
events into a bucket that started *after* them for the other 86,292 sizes at
most instants, which advanced `LastBucketEnd` past unread evidence and dropped
samples from the persisted series on every cycle. `TestEveryConfiguredWindow-
ReconstructsTheBucketThatContainsIt` and
`TestBucketIndexIsMonotonicAcrossTheWholeAcceptedWindowRange` pin the invariant
across several timestamps and every accepted window. Each persisted
baseline keeps the retained bucket series (`Series`, capped at
`MaxBaselineSeries = 720` values) and `LastBucketEnd`. A detector folds only
buckets newer than `LastBucketEnd` into the series and never re-reads the
learning history from VictoriaLogs. A worker cycle therefore reads:

* the configured learning period **once**, when the workspace has no baseline
  yet (bounded to 26 h, and shrunk honestly if it exceeds the evidence budget);
* otherwise just twice the widest detection window.

Without this, a 24 h learning period would have been re-read on every
worker tick. Retraining marks the baseline `superseded`, so the discarded
series is ignored and a fresh learning period genuinely starts.

Controls:

* `GET .../logs/baselines` lists state, samples, thresholds and expiry;
* `POST .../logs/baselines/{id}/retrain` resets to `learning` and audits the
  operator — the baseline must re-learn from new complete windows;
* feedback (`false_positive`, `expected_behavior`) sets `retrain_suggested`
  but never retrains automatically, so abnormal activity cannot silently poison
  a baseline;
* the baseline validity horizon is `min_samples` complete buckets; the
  evaluation lookback is bounded (2h–26h, 12× the widest detector window).

Maintenance windows suppress paging through the existing `maintenanceActive`
check in the alert bridge.

## 7. Correlation

`logintel.Correlate` groups anomalies only when windows overlap **and** they
share an asset id, hostname, source id or user identity. Temporal proximity
alone never creates a group; the unit test
`TestCorrelateRequiresSharedIdentity` asserts that two same-time anomalies on
different hosts stay separate. Correlated groups are stored as
`investigation` records with a rationale naming the shared identity, and are
labelled `correlated` so they are distinguishable from operator-opened
investigations.

## 8. Alert integration

`fireAnomalyAlert` writes into the existing `alerts` table with
`origin: "log_anomaly"`, `condition_key`/`occurrence_id` equal to
`noc:log-anomaly:<anomaly id>`, and the standard lifecycle:
`classifyAlert` (policies), maintenance suppression, `notificationIntent` +
`configureNotice` paging, audit entries, and the `ui_cursors` change feed. There
is no second alert system. Deduplication is the persisted `alert_id` on the
anomaly plus the deterministic anomaly id, so a repeated cycle cannot page
twice. `info`-level anomalies stay in the queue and are not paged.

## 9. API

```
GET    /api/v1/workspaces/{ws}/logs/anomaly-overview
GET    /api/v1/workspaces/{ws}/logs/anomalies?state=&severity=&type=&limit=
GET    /api/v1/workspaces/{ws}/logs/anomalies/{id}
POST   /api/v1/workspaces/{ws}/logs/anomalies/{id}/feedback
POST   /api/v1/workspaces/{ws}/logs/anomalies/{id}/investigate
GET    /api/v1/workspaces/{ws}/logs/baselines
POST   /api/v1/workspaces/{ws}/logs/baselines/{id}/retrain
GET    /api/v1/workspaces/{ws}/logs/detectors
POST   /api/v1/workspaces/{ws}/logs/detectors
PUT    /api/v1/workspaces/{ws}/logs/detectors/{id}            (If-Match)
POST   /api/v1/workspaces/{ws}/logs/detectors/{id}/evaluate
GET    /api/v1/workspaces/{ws}/logs/templates
GET    /api/v1/workspaces/{ws}/logs/anomaly-investigations
```

Manual evaluation is workspace-wide but must name a real detector id, so a typo
cannot evaluate something else; in a workspace whose first worker cycle has not
run yet there is no detector to name and the call returns `404`. The response
reports what the cycle actually did (`detectors`, `detector_runs`,
`events_examined`, `anomalies`, `state`, optional `detail`), and a failure to
record its own audit entry is reported as `500` instead of being hidden.

Authorization follows the existing log module: `read` for reads, `write` for
feedback/investigation, `configure` (admin/lead) for detectors, retraining and
manual evaluation. Every mutation re-checks the current principal inside the
transaction via `sharedViewMembership`, is version-fenced where applicable, and
is audited. Unknown body/query fields are rejected. Cross-workspace ids return
`404`.

## 10. Frontend

This subsection describes the **archived React console**, retained under ADR-050.
It is historical coverage, not a claim that all workflows have been ported. See
[section 14](#14-active-svelte-detector-controls--21-november-2026) for the active
detector route and its bounded verification.

The archived `frontend/src/LogAnomalies.tsx` provided:

* **Overview panel** — real counts, engine state
  (`disabled`/`learning`/`insufficient_data`/`detecting`), baseline state
  histogram, storage health, and the explicit "score is not a probability"
  statement;
* **Anomaly queue** — severity/type/status filters, expected vs observed vs
  deviation columns, expandable score breakdown, feedback buttons,
  investigation creation;
* **Anomaly detail** — baseline comparison, detection method, confidence,
  supporting-event reader that fetches each referenced event under current
  authorization;
* **Baseline manager** — samples, median/MAD/mean/σ, state, expiry, retrain;
* **Detector configuration** — validated threshold/window/min-samples/learning
  editing and enable/disable, audited server-side;
* **Template table** and **investigation list**.

Detector creation returns `201` and always produces a `disabled` draft;
`state` is the single activation control, so enabling is a version-fenced `PUT`
with `state: "enabled"`. When the body omits `enabled`, the definition flag
follows the effective state — a threshold edit can neither switch detection off
by accident nor leave a draft claiming to run. Sending a contradiction in either
direction is `400` and writes nothing. Operator-opened investigations also
return `201`.

Response shapes are validated before render. The validator matches **route
segments after stripping the query string**: the queue is requested as
`/logs/anomalies?limit=200`, and matching the raw path would silently skip every
shape check and accept any object. An unrecognized anomaly-shaped path is
rejected rather than defaulted to valid, and the single-record route is matched
before the queue route because they share a prefix.

The tabs are `Anomalies`, `Anomaly detectors` and `Baselines` inside Log
Intelligence. The dashboard gained an anomaly summary card. No number is
computed in the browser; all values come from the API and every list renders an
explicit empty state when the backend has nothing.

## 11. Testing

Deterministic synthetic fixtures only — no recorded production telemetry.

* `backend/internal/logintel/anomaly_stats_test.go` — median/MAD/robust z,
  cold-start states, score breakdown consistency, severity mapping, config
  validation, correlation identity rule, EWMA/CUSUM.
* `backend/internal/logintel/anomaly_detectors_test.go` — volume spike vs
  steady state, cold start, repeated authentication failures, novel template,
  numeric deviation, new source IP, failure-burst-then-success sequence,
  cancellation, budget rejection, deterministic UUID-shaped ids, unsafe
  sequence rejection.
* `backend/internal/platform/logs_anomaly_test.go` — seeded defaults are
  disabled drafts, engineer cannot configure, unauthenticated/cross-workspace
  refusal, five invalid detector bodies rejected, end-to-end cycle produces an
  explainable anomaly with an alert and no duplicates, feedback + investigation
  + retrain + overview/templates endpoints, honest `configured_but_disabled`
  cycle, detector creation cannot start detection, rejected enable leaves the
  stored draft byte-identical, manual evaluation validates its path id first.
* `tests/integration/test_api_contract.py` — the published contract: closed
  detector/feedback bodies, bounded windows and sequence counts, `state` as a
  separate enable field, the five feedback values, `201` on creation, and the
  ADR-011 wording that the score is "never a compromise probability".
* `frontend/tests/log-intelligence.test.mjs` — response-shape validation for
  every anomaly route, including the query-string regression above, the
  detail-versus-queue prefix collision, null/array payloads and an unknown
  anomaly-shaped path.

## 12. Completion and held-out validation — 20 November 2026

The [completion report](../reports/LOG-ANOMALY-COMPLETION.md) supersedes the
original verification/next-action summary below for the delivered code. Detector
configuration/site identities now bind baseline/template series; commit-time
version checks reject edits, disable, retraining and competing cycles. Historical
unbound records remain evidence. Repeated template counts describe the evaluated
window, not an accumulating count of overlapping reads. Feedback, investigation
and retraining require current `If-Match` versions. Update clients and the matching
application together; schema remains 043. Keep the migration 023 restart guard.

Use the administration binary for read-only, offline cohort measurement:

```bash
bin/nocctl log-anomaly-validate \
  --input docs/log-intelligence/anomaly-cohort.example.json \
  --output .local/anomaly-example-report.json
```

The supplied file is **synthetic test data**. For operational measurement, supply
`dataset_source: "reviewed_operational"`, a declared `reviewed_by` identity,
normalized events in one authorized workspace/site, and reviewed `normal` or
`anomalous` labels. Training precedes ordered disjoint cases; each case is one
complete configured bucket. Received timestamps must establish that evidence was
available by its cutoff. No labels are inferred from anomaly scores.

Public labeled corpora use `dataset_source: "public_benchmark"`; their publisher
labels are not locally reviewed operational truth. The
[Loghub BGL benchmark](../reports/LOG-ANOMALY-COMPLETION.md#loghub-bgl-public-benchmark--20-november-2026)
records the fixed protocol, converter command, actual false-positive/miss rates,
abstentions and limits. Novelty training freezes all training templates, including
templates absent from its final bucket. Benchmark results never alter live
detectors or qualify estate accuracy. Keep label fields out of normalized inputs.

The command rejects unknown JSON fields, symlinks/non-regular input, inputs over
32 MiB, more than 128 cases/50,000 events, duplicate evidence, foreign scope,
partial windows and training/test overlap. It requires no deployment secrets,
network or database, does not ingest data or change live detectors, and writes a
new private report. Optional `--expected-sha256` pins the exact input bytes. Reports
contain source/configuration/cohort hashes, confusion counts and false-positive/
miss rates. Missing-data/learning cases are **unclassified**, excluded from rate
denominators and reported separately; a missing denominator is null. Review the
unclassified coverage before interpreting a rate. Label declarations and hashes
are not independent accuracy certification.

## 13. Known limits

* **No full operational qualification.** Actual PostgreSQL/VictoriaLogs/HTTPS
  anomaly persistence, replay, transaction rollback and scoped denials now pass
  the completion component scenario. A public BGL prefix now has measured
  window-level false-positive/miss rates; its high false-positive rates and
  unknown empty-window coverage do not establish acceptable estate accuracy.
  No reviewed representative operational dataset is available. The original execution history
  below retains its historical environment and verification scope.

* **Original execution history.** `go vet`, the backend build and `go test -race`
  now run in CI and pass for every `internal/logintel` and `logs_*` platform
  test; that first real execution is what exposed the nine defects recorded in
  the build status, several of which a syntax-only check cannot see. What
  remains unqualified is behavioural, not mechanical: no event stream and no
  labelled normal/abnormal cohorts, so no false-positive or miss rate exists.
  Note that a sandbox without a Go binary can only reach the module registries
  (`go.dev`, `proxy.golang.org` and the release-asset host are unreachable), and
  `scripts/go_syntax_check.py` is syntax-only -- it accepted
  `if _, err := T{}.Call(); err != nil`, which Go rejects.
* **No benchmark claims.** Cycle cost is bounded by construction
  (`MaxAnomalyEvents`, per-detector 5s deadline, 7s worker slice), but no
  throughput or latency numbers have been measured.
* **Multi-replica workers.** Every API/worker replica may evaluate a cycle.
  Deterministic identities and commit-time snapshot/version fences prevent a
  competing result replacing statistics or duplicating an alert. Evaluation CPU
  is still spent per replica; sustained multi-replica operation is unqualified.
  Configure one evaluating replica until that workload is measured.
* **No seasonality model.** Time-of-day awareness exists only in the behavioral
  profile's observed-hour set; volume baselines are not yet hour-of-day
  stratified.
* **Single-node state.** Baselines and anomalies live in PostgreSQL
  `log_records`; there is no cross-cluster coordination beyond the existing
  workspace transaction boundary.
* **Baseline read cap.** One cycle reads at most
  `maxBaselinesPerCycle = 1000` persisted baselines and runs at most 12
  detectors. Groups beyond the cap are not admitted, because a baseline that
  cannot be read back would restart its learning period every cycle; the cycle
  detail says so instead of silently dropping work.
* **Template extraction is lexical**, not Drain3. The interface is
  interchangeable: detectors consume `TemplateStat`/`TemplateID`, so a
  different miner can replace `Fingerprint` without touching detector code.

## 14. Active Svelte detector controls — 21 November 2026

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the bounded component,
browser, existing API-contract and actual local read scope below. Qualification:
`UNQUALIFIED` for operational accuracy, full console migration, fleet, capacity,
recovery and production. Blocker: `NONE` for this control increment.

The served `Anomaly detectors` route now has a dedicated authority-scoped
component. It reads persisted configurations and `/logs/anomaly-overview` through
the existing APIs, showing actual names, families, site scope, revision and
activation state. The bounded configuration count is distinguished from engine
counts; incomplete counts, failed storage/overview reads and empty results are
explicit. Overview and configurations are separate reads, not a transactional
snapshot. No worker progress or readiness is inferred from activation alone.

Active administrators and leads with a session CSRF token can choose separate
**Enable** and **Disable** buttons. A review step exposes the current revision,
read-only settings and scheduling impact, with an unchecked acknowledgement
before the explicit confirmation. The `PUT /logs/detectors/{id}` request uses
the exact loaded `If-Match` and CSRF, consistent `state`/`enabled` fields, and
only the existing authored-field allowlist. Top-level identity, site, revision,
ownership and server metadata are never replayed as authored settings. Seeded
definitions can legitimately have an empty embedded ID: the top-level record is
authoritative. Unsupported future settings block a state write rather than
silently dropping configuration.

Success requires both a matching acknowledged revision with unchanged authored
settings and a matching fresh stored read. A conflict, lost reply, malformed
acknowledgement or failed/changed readback remains an explicit uncertain outcome;
the UI reads state once and never automatically repeats the write. Authorization
refusal retires configuration controls. Scope destruction cancels requests and
discards late replies. Read-only roles retain configuration review without state
controls. Settings previews are native read-only text areas with keyboard
scrolling and shared technical-font tokens.

These six detector **families** are separate from the 33 catalogue detection
**rules**. Statistical deviation alone has no blanket ATT&CK mapping. Existing
19 conditionally mapped/14 explicitly unmapped rule references remain unchanged;
this increment adds no new technique attribution or detection-coverage claim.

| Executed check | Actual outcome |
| --- | --- |
| `npm --prefix frontend run check` | PASS, TypeScript |
| `npm --prefix frontend test` | PASS, 29 tests/zero failures or skips, including 8 new detector helper/component cases |
| `npm --prefix frontend run build` | PASS, production build without component accessibility warnings |
| Production Chromium: shell/rules/explorer/detectors, one worker | PASS, 34 cases/zero failures or skips; 14 detector, 11 explorer, 8 rules, 1 shell |
| Focused existing platform detector contracts | PASS, 4 top-level Go tests/zero skips: defaults/authorization, unsafe configuration rejection, guarded creation/evaluation, honest disabled cycle |
| Actual authenticated local detector UI/API reads | PASS, 6 configurations and 6 pairs of state buttons; detector records and all 33 rule records unchanged |

The browser suite aborts unknown fixture API calls. It covers explicit review,
cancel/focus, exact versions/CSRF/settings, conflicts, lost or malformed replies,
failed and changed readback, permission refusal, bounded counts, failed overview,
future fields, mobile keyboard/Axe accessibility and late read/write replies after
a workspace change. Mutation cases are fixtures; they do not establish new
actual PostgreSQL state-write or operational accuracy acceptance.

At **01:58:21 Africa/Tripoli on 21 November 2026** (23:58:21 UTC on 20 November),
the actual Core local development check reported **6 configurations, 1 already
enabled, engine `learning`, 0 persisted baselines, 0 anomalies**, search storage
available and `anomaly-stats-v2`. This supersedes the older 20 November assessment
of all six disabled for this observed local scope. No source-qualified detection,
baseline progress or cause of the existing learning state was proven by these
reads. This continuation made no detector/rule configuration writes or manual
evaluation and injected no logs. Normal development sign-in created a session.

Retained attempts: the first browser run passed 32/33 and exposed a non-focusable
scrolling configuration preview; it was replaced with a native read-only text
area and keyboard scrolling was tested without Axe exclusions. The first local
attempt timed out waiting for a successful list; a diagnostic read exposed the
valid empty embedded-ID format, which the initial validator rejected. That
contract was corrected, default-shaped fixtures added, and the final read passed.
An initial plan-patch context mismatch changed no files. Intermediate passing
runs remain separate from the final run with changed-readback coverage.

Node 26.13.0, Go 1.26.10 and local Google Chrome were used. README Node 24,
Firefox/WebKit, full backend/repository suites, new actual-store mutations,
capacity and recovery qualification were not run. No new dependency, backend
endpoint, schema, migration, service restart or production operation was needed.
Configuration editing, manual evaluation, retraining, feedback/investigation
parity and the remaining explorer workflows are not claimed by this increment.
Next executable candidate: inspect the already-enabled detector's approved
source scope and read-only worker/baseline evidence to explain its reported
learning state before asserting operational detection success.

[Plan](../plans/LOG-RULE-CONTROLS-ATTACK.md#21-november-detector-control-continuation),
[source/results and retained attempts](../../artifacts/verification/svelte-log-detectors-20261121/summary.json),
[actual local metadata](../../artifacts/verification/svelte-log-detectors-20261121/live-ui-result.json),
[controls](../../artifacts/verification/svelte-log-detectors-20261121/live-controls.png),
[engine summary](../../artifacts/verification/svelte-log-detectors-20261121/live-engine-summary.png).

## 15. Oversized cold-start window repair — 21 November 2026

The later [approved follow-up](#16-approved-runtime-follow-up--21-november-2026)
supersedes the staged-only operating status below. A concurrent reload was
already present at preflight; actual baseline progress is now observed.

Implementation: `IMPLEMENTED` in source and a staged backend binary.
Verification: `PASSED` for the scopes below. Qualification: `UNQUALIFIED` for
the updated running installation, representative detection accuracy, sustained
capacity and production. The operating backend has **not** loaded this fix.
Blocker: shared-stack reload/maintenance approval for operating acceptance;
`NONE` for the source repair.

### Finding and read-only evidence

At 02:26 Africa/Tripoli on 21 November (00:26 UTC), Core had six configurations,
one enabled volume detector, zero baselines/templates/anomalies and available
VictoriaLogs. The detector uses five-minute buckets, 20 minimum samples, threshold
3.7, a 24-hour configured history/validity and rolling updates. Learning is not
a requirement to wait blindly for 24 wall-clock hours: retained complete samples
must actually be read and persisted before readiness is possible.

Actual authorized point searches at 02:29–02:30 local found 339,177 events in the
day window. Four 200-row day pages took 2.591 seconds and returned only 800 rows;
the full one-hour window returned 16,101 events in 3.559 seconds. A ten-minute
window returned 2,862 in 0.360 seconds. Counts and cutoffs describe their own
observations, not a transactional snapshot or capacity benchmark. Event text and
originals were not retained by this investigation. Ordinary search audit/history
and development authentication session records are expected side effects.

The worker allows seven seconds for the anomaly slice. Its cold-start reader
previously paged toward the general 100,000-event rule limit before returning
the budget error that enables smaller-window fallback. Detectors accept at most
50,000 events. With an oversized day, paging can exhaust the deadline before
either cap is reached. A deterministic regression reproduces that defect: the
old reader follows a second oversized-window page, receives a deadline error
and never attempts the valid smaller window. Aggregate process-failure counters
increased, but they do not identify a particular worker failure. The installed
worker exposes no per-attempt reason here; this is a proven source defect
consistent with the actual read path, not a trace proving every live failure.

### Bounded repair

`logWindowAtBounded` in `logs_rule_evaluation.go` validates each returned page's
identities, scope, time and receipt cutoff, then rejects an exact total known
to exceed the caller's existing event budget without following its cursor.
Rules retain 100,000; anomaly reads now use their existing 50,000 cap. Unknown
counts still rely on actual event/byte/page bounds. No truncated prefix is
returned as a successful window, and no limits, snapshot fences or authorization
checks were relaxed.

The anomaly pipeline retains its existing cold-start fallback intervals and
shrinks only for an evidence-budget error. Transport errors, cancellation and
deadlines do not silently become smaller successful queries. The regression
shows that the smaller hour persists a non-ready baseline, then the next cycle
uses retained history with its normal ten-minute read without counting repeated
samples again. Minimum samples, score/threshold logic, immutable definitions,
site/actor authority, baseline/template concurrency fences and atomic publication
are unchanged.

| Executed check | Actual result |
| --- | --- |
| New regression selection | PASS, 5 top-level cases/20 pass events, zero skips; old source first reproduced two failing top-level cases |
| Scoped platform anomaly/window/history/cycle/search/rule tests | PASS, 30 top-level tests/56 pass events; 1 explicit disposable-lifecycle opt-in skip |
| Same platform selection with `-race` | PASS, 30 top-level tests/56 pass events; same explicit opt-in skip |
| Complete `internal/logintel` package | PASS, 118 top-level tests/331 pass events; 2 explicit external VictoriaLogs opt-in skips |
| Separately executed owned PostgreSQL17/VictoriaLogs/HTTPS lifecycle | PASS, 1 test/zero skips; existing synthetic persistence, alert linkage, replay/rollback, denials and reconstruction scope |
| Scoped `go vet` and staged API build | PASS, Go 1.26.10 |

The owned disposable PostgreSQL cluster and VictoriaLogs child were stopped.
That small lifecycle verifies actual stores and existing pipeline integration;
it is not an actual high-cardinality accuracy/load benchmark. The oversized-count
and deadline regressions use explicit fault-injection fixtures. The two other
VictoriaLogs opt-in tests were not run. Frontend/browser suites were not rerun
for this backend-only change; their earlier evidence retains its separate scope.
An initial regression compile failure used a nonexistent fixture clock method;
it was corrected before the meaningful before/after runs and remains retained.

### Operating boundary and next action

At 02:42:31 local on 21 November (00:42:31 UTC), an actual read found **two**
enabled configurations, volume and behavioral, still `learning`, zero baselines
and zero anomalies. Behavioral changed from disabled revision1 to enabled
revision2 at 02:29:14 local. This was observed during the read-only investigation;
its actor/cause was not established and the newer configuration was preserved.
There is no claim that all configuration records stayed unchanged during this
session. No operating detector/rule write, manual evaluation or injected log
was sent by this investigation.

The running API PID209590 and executable SHA-256 remained unchanged. The patched
binary and a byte-identical copy of the prior running executable are staged
separately in the evidence directory; the shared `bin/noc-api` was not replaced.
No service was signalled or restarted, no database migration/dependency was added,
and no operating baseline reset or history deletion was attempted.

Next action: an explicitly approved shared development-stack reload using the
existing private collector/store profile, followed by read-only baseline sample
and worker-result observations. The managed launcher owns the API; stopping only
its child can stop the stack, so this must be a coordinated interruption. Preserve
the independently running forwarder and current detector/site settings. Raw TLS
has no durable per-event application ACK; a restart must not be described as
lossless. Rollback uses the retained prior executable with the same profile and
normal supervisor ownership, without deleting normal baseline/history records.
The exact two-file `source.patch` is retained and its reverse applicability was
checked without applying it. If the managed launcher rebuilds on rollback, a
scoped reversal must first match the recorded source hashes and preserve any
later unrelated edits; never reset the checkout or restore old configuration.

Separate follow-ups remain: per-detector last attempted/successful evaluation
and failure reason; the overview's baseline-derived `learning` heuristic cannot
prove progress. The five one-row window probes also lacked hostname metadata;
that is a bounded observation, not a complete host census. Source identity/user
field qualification remains necessary before claiming per-host or behavioral
detection coverage. No thresholds or grouping were weakened to produce a result.

[Plan](../plans/LOG-RULE-CONTROLS-ATTACK.md#21-november-enabled-detector-learning-investigation),
[source/results and staged-build identities](../../artifacts/verification/log-anomaly-learning-20261121/summary.json),
[actual cardinalities](../../artifacts/verification/log-anomaly-learning-20261121/window-cardinality-001.json),
[actual paging measurements](../../artifacts/verification/log-anomaly-learning-20261121/paging-probe-001.json),
[later operating state](../../artifacts/verification/log-anomaly-learning-20261121/metadata-after.json),
[observed configuration change](../../artifacts/verification/log-anomaly-learning-20261121/concurrent-configuration-change.json).

## 16. Approved runtime follow-up — 21 November 2026

The user explicitly approved restarting the shared development stack to load
the fix and verify baseline progress. Before this turn sent any signal, preflight
found that the API had already changed from PID 209590 to PID 445884. The initiator
of that concurrent reload was not established. The repaired window-reader symbol
and both anomaly call sites were present, with the existing 50,000-event argument.
The 664 previously pinned backend sources remained unchanged; three additional
archive-helper/CLI files from concurrent work were preserved. Because the
required behavior was already running and baselines were being saved, no second
restart or staged-binary replacement was performed by this turn.

### Actual observations

All times below are **21 November 2026, Africa/Tripoli (UTC+02:00)**. The artifact
timestamps use UTC on the same date.

| Observation | Actual result |
| --- | --- |
| 03:03:59 authorized metadata read | 6 configurations,2 enabled,3 persisted learning baselines with 11/10/7 samples; available storage |
| 03:05:24 actual browser/API read | 6 detector cards and 6 Enable/Disable pairs;2 enabled,3 baselines; detector/rule records unchanged; no control invoked |
| 03:06:09 metadata read | Baselines 12/11/7 samples, revision 27; the worker was persisting results |
| 03:09:09 metadata read | Same 12/11/7 counts across further cycles, revision 61; repeated evidence did not simply increment sample counts |
| 03:14:06 metadata/readiness read | Baselines 13/12/8 samples, revision 116; API `ready`, storage available,9,280 events indexed by that process and 0 aggregate process failures at that point |
| Later intake status check at 03:07:57 | PASS, UF-owned established receiver connection, verified TLS identity, enabled source, actual acceptance about 1 second old and search projection about 4.5 seconds old |

All three baselines belong to the enabled **volume** configuration. They remain
`learning` because their sample counts are below the unchanged 20-sample minimum.
No readiness, baseline or anomaly was manufactured: the overview still reported
zero anomalies, and this turn invoked no manual evaluation or signal injection.
The behavioral configuration is also enabled but had no baseline in this scoped
read. One volume group lacks a hostname; the other two have a recorded hostname.
No hostname values or log messages were retained in this evidence. These facts
do not establish per-host completeness or behavioral detection coverage.

The first intake status check failed because no UF-owned connection was observed
during its startup window. The private UF operational log then recorded successful
connections. The unchanged second inspector run passed with fresh real accepted
and searchable events. The initial failure remains retained; no inspector check,
TLS requirement, collector configuration or service was changed to obtain a pass.
Raw TLS still has no per-event durable application ACK, so no lossless-delivery
claim follows from these point observations.

Detector configuration hashes stayed unchanged across the follow-up, and all 33
rule records matched the prior snapshot. No source/site/threshold change, baseline
reset, original read, log injection, service signal/restart, private key or profile
change was made by this turn. Normal sign-in and search audit/history records are
expected read side effects. Clipped browser captures exclude operator identity
and event content.

### Verification boundary

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the declared local
readiness, loaded code-path, real intake, browser read and increasing persisted
sample scope. Blocker: `NONE` for that bounded follow-up. Qualification remains
`UNQUALIFIED` for full-image release, operational anomaly accuracy, behavioral
coverage, sustained capacity, recovery and production.

The external executable is **not** the staged candidate: its hash differs and
its build metadata reports Go 1.26.0, while the staged/tested candidate used
Go 1.26.10. Strict normalized-function fingerprints also differ; they are retained
as non-equivalence evidence, not converted to a passing image match. Positive
symbol/call-site checks and actual sample persistence establish the bounded
running behavior. They do not transfer the earlier 149-test/30-race results or a
supported-toolchain release qualification to the whole externally built image.
Later record validation also detected an unrelated concurrent change to
`backend/internal/logcollector/journal_security_test.go`; it was preserved.
The two repaired product files and their regression source still match the
verified hashes. No prior suite result is attributed to that later test edit.

Next: observe permitted baseline groups until 20 complete retained samples and
review source/user fields before any operational detection-accuracy claim. A
supported-toolchain whole-image release review remains separate from these
successful local progress observations. Current thresholds and enabled states
must be preserved; no automatic broad activation or fake test event is required.

[Local runtime summary](../../artifacts/verification/log-anomaly-learning-20261121/reload/summary.json),
[initial metadata](../../artifacts/verification/log-anomaly-learning-20261121/reload/metadata-preflight.json),
[final metadata](../../artifacts/verification/log-anomaly-learning-20261121/reload/baseline-observation-004.json),
[loaded path](../../artifacts/verification/log-anomaly-learning-20261121/reload/loaded-path-confirmation.json),
[retained image comparison](../../artifacts/verification/log-anomaly-learning-20261121/reload/loaded-function-check.json),
[intake status](../../artifacts/verification/log-anomaly-learning-20261121/reload/forwarder-status-002.json),
[actual browser result](../../artifacts/verification/log-anomaly-learning-20261121/reload/live-ui-result.json).

## 17. Natural readiness and behavioral input requirements — 21 November 2026

This bounded continuation observed the already-enabled local detectors without
changing their configuration or manually evaluating them. It supersedes section
16's below-minimum/zero-anomaly point observation, while preserving that evidence.
The only product change is the behavioral method description in
`frontend/src-svelte/logDetectors.ts`: authentication or IAM events must include
both `user_name` and `hostname`, and the minimum prior-observation requirement
applies separately to each user. Existing helper and browser cases now verify
this copy on the served Svelte route. No algorithm, API, schema or dependency
changed; no migration is required.

### Actual local observations

All dates in this section are 21 November 2026. Africa/Tripoli is UTC+02:00.

| Observation | UTC / Africa/Tripoli | Actual result |
| --- | --- | --- |
| Initial metadata | 01:32:15 / 03:32:15 | Six configurations, two enabled (volume and behavioral); volume samples 17/16/12; engine learning; zero anomalies. |
| Bounded natural observation target | 01:45:21 / 03:45:21 | Volume samples 20/19/14; first volume baseline ready; backend engine detecting. Eight metadata observations, no evaluation or threshold change. |
| Saved anomaly read | 01:48:02 / 03:48:02 | One persisted open volume anomaly with an active linked firing alert. |
| Alert linkage and final metadata | 01:52:05 / 03:52:05 | Matching alert origin/anomaly/occurrence/condition identifiers; engine detecting, two anomalies in aggregate and five volume baselines: ready 21/20, learning 15/1/1. No behavioral baseline. |

The first anomaly covers 01:40–01:45 UTC: observed count 1,815 against expected
baseline 1,432.5; deviation score 7.0684, anomaly score 73.3113 and confidence
0.33, with five supporting event references. Its stored severity is critical.
The linked alert has `origin=log_anomaly`, a matching `anomaly_id`, and matching
`occurrence_id`/`condition_key` of `noc:log-anomaly:<anomaly ID>`; it is firing and
has no incident link. The alert also retains `anomaly-stats-v2`, five references
and the statistical-meaning explanation. The earlier probe's `source`/`source_id`
nulls were selections of fields outside this alert schema; the authoritative
linkage read uses `origin` and `anomaly_id`. Only the first anomaly's detailed
linkage was checked; the later total of two is an overview count.

This establishes natural baseline persistence, readiness, anomaly persistence
and linkage into the existing alert lifecycle in the observed local instance.
It does not establish notification delivery, human adjudication, accuracy or
compromise. Critical severity is a statistical output. The inspected anomaly's
group lacks hostname metadata, limiting attribution; an unknown host does not
prevent this existing alert path from storing a linked alert.

### Behavioral input boundary

At 01:35:29 UTC / 03:35:29 local, complete authorized masked searches for
`event_category:authentication OR event_category:iam` returned:

| Explicit window ending at the observation | Category matches | Both required identity fields present |
| --- | ---: | ---: |
| Previous hour | 0 | 0 |
| Previous 24 hours | 12 | 12 |

The implementation accepts these two categories only when both identity fields
are nonempty; historical observations are grouped by user. The existing
behavioral minimum remains 20 prior observations per user. Twelve eligible
events in the entire observed day cannot supply 20 to any user, and the recent
hour has no eligible inputs for the short learning window. These observations
support insufficient input as the present coverage limitation; they are not a
behavioral evaluation or a proof of full worker correctness. No identity values,
event messages or protected originals were retained in this evidence. Missing
source coverage must be commissioned and qualified rather than bypassed by
lowering the sample requirement or inventing test traffic.

### Verification, preservation and next action

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the bounded copy,
frontend regressions and actual metadata/linkage reads. Qualification:
`UNQUALIFIED` for operational accuracy, behavioral/per-host completeness, full
release, sustained capacity, recovery, fleet and production. Blocker: `NONE`
for this completed increment; behavioral readiness requires sufficient genuine
eligible source observations.

Executed checks all exited zero: `npm --prefix frontend run check`,
`npm --prefix frontend test` (48 passed, zero failures/skips),
`npm --prefix frontend run build` (140 modules, no warnings), and the four
selected production-preview Chromium specs (34 passed, zero failures/skips:
14 detector, 11 explorer, eight rule and one shell cases). Node 26.13.0 and local
Chromium were used. The actual authenticated browser read confirmed visible
prerequisites/per-user wording, six configurations/two enabled, and unchanged
detector records and authored definitions/states of 34 rule records during that
check. Thirty-three are the existing catalogue rules; the workspace total of
34 reflects concurrent work, not another catalogue installation by this turn.
The clipped behavioral card was visually inspected and is readable.

Core detector UI/test and relevant backend hashes still match the verification
snapshot. Four unrelated Change-workflow files changed concurrently afterward
and were preserved: `frontend/e2e/svelte-changes.spec.ts`,
`frontend/src-svelte/ChangeWorkspace.svelte`, `frontend/src-svelte/changes.ts`
and `frontend/tests/changes.test.mjs`. Results describe the retained tested
source, not a release certification of every later tree change. No new backend
suite, other browser engine or Node 24 check was run for this copy-only change.
Section 16's external Go 1.26.0 versus staged/tested Go 1.26.10 whole-image
non-equivalence remains open; earlier backend tests are not reassigned to it.

The final detector-record hash matches the initial snapshot. Enabled states,
minimums, thresholds, scope and profiles remain preserved. No configuration
write, manual evaluation, live log injection, original read, acknowledgement,
incident creation, outbound message, service operation or deployment was made.
Ordinary sign-in/search audit and history remain expected read side effects.

Next: commission genuine authentication/IAM source coverage with required user
and host fields, then observe retained per-user readiness and independently
adjudicate representative deviations. Preserve settings and evidence. The
supported-toolchain whole-image review and recorded worker progress/error
diagnostics remain separate work; this observation does not activate them.

[Source/results manifest](../../artifacts/verification/log-behavioral-readiness-20261121/summary.json),
[input counts](../../artifacts/verification/log-behavioral-readiness-20261121/input-fields-before.json),
[natural observation](../../artifacts/verification/log-behavioral-readiness-20261121/readiness-observations.json),
[first anomaly](../../artifacts/verification/log-behavioral-readiness-20261121/observed-anomalies.json),
[authoritative alert linkage](../../artifacts/verification/log-behavioral-readiness-20261121/alert-linkage.json),
[final metadata](../../artifacts/verification/log-behavioral-readiness-20261121/metadata-after.json),
[actual browser result](../../artifacts/verification/log-behavioral-readiness-20261121/live-ui-result.json).
