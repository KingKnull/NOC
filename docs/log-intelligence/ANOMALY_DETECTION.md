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
| Console views | `frontend/src/LogAnomalies.tsx`, tabs in `frontend/src/LogIntelligence.tsx` |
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

`frontend/src/LogAnomalies.tsx` provides:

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
