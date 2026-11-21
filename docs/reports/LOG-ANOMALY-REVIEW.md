# DET-013 — correctness and dataset review, 20 November 2026

Implementation: **IMPLEMENTED** for this review. Verification: **PASSED** for
source inspection and the synthetic package observations below. Qualification:
**NOT_APPLICABLE** for the review; DET-013 operational qualification remains
**UNQUALIFIED**. Remediation implementation: **NOT_STARTED**. Blocker: **NONE**
for preparing fixes; reviewed estate data remains unavailable for estate accuracy.

The user requested a check of the existing anomaly feature and these sources:
[Loghub 2.0](https://github.com/logpai/loghub-2.0) and
[AIT's dataset analysis collection](https://github.com/ait-aecid/anomaly-detection-log-datasets).
This review does not activate the wider roadmap or change enabled detectors.

## Confirmed correctness work

1. **Honor persisted numeric and behavioral history.** Neither detector consumes
   `AnomalyInput.Baselines`. Numeric distributions and the user's observed
   hours/IPs/privilege context are reconstructed from events in the latest read.
   After cold start the pipeline normally reads only twice the widest window.
   Both probes trained 30 prior observations to `ready`, then passed that
   baseline with a current event: the detectors returned zero historical samples,
   `learning`, and no anomaly. Sparse activity loses readiness; behavioral
   profiles themselves are not retained. Implement bounded incremental history
   with event/watermark deduplication, current-definition/site fences, explicit
   expiry and original-preserving retrain behavior. Extend offline validation to
   exercise both families with frozen training; currently their frozen baselines
   are supplied but ignored.
   Source: `anomaly_detectors.go:782`, `:902`; `logs_anomaly_pipeline.go:232`.

2. **Enforce cooldown and preserve stable occurrence identity.**
   `cooldown_seconds` is accepted, stored and included in default configuration,
   but no anomaly evaluation or alert code reads it. Novelty and numeric anomaly
   IDs include the evaluation time rather than a fixed evidence occurrence.
   The novelty probe evaluated the same rare event one second apart with a
   900-second cooldown and obtained two distinct IDs. The pipeline inserts unseen
   IDs and bridges each qualifying anomaly to its own alert; actual repeated
   SQL paging was not executed in this review. Preserve observations while
   applying an atomic detector/group/occurrence notification fence, including
   retries, restart and competing replicas.
   Source: `anomaly_stats.go:61`; `anomaly_detectors.go:712`, `:848`;
   `logs_anomaly_pipeline.go:645`, `:680`.

3. **Enforce sequence duration and declare identity binding.**
   `AnomalySequenceSpec.WindowSecs` is validated but unused by matching. A
   configured 10-second window accepted a 60-second chain. Matching groups by
   hostname alone: a login by Alice and sudo by Bob produced a chain attributed
   to Alice. Host-wide sequences may be intentional, but authentication journeys
   need explicit same-user/session/source bindings. Enforce whole-chain duration
   independently of the gap between steps; retain host-wide rules as an explicit
   configuration choice. Test multiple matching hosts, missing host identity and
   per-group occurrence counts before expanding sequence claims.
   Source: `anomaly_detectors.go:1051`, `:1090`, `:1158`.

4. **Make detector controls reflect their actual method.** For novelty, thresholds
   1 and 99 produced the same detection and score 56. The detector supplies the
   threshold as both deviation and score denominator; novelty decisions use
   unseen/rare template criteria instead. The console exposes the same robust
   threshold field to every family. Provide detector-specific controls and
   documented units, including explicit rarity/repetition criteria, exclusions,
   cooldown and sequence configuration. Avoid promising that changing a robust
   threshold adjusts novelty sensitivity.
   Source: `anomaly_detectors.go:697`, `:710`; `LogAnomalies.tsx:238`.

5. **Close the direct numeric/behavioral budget contract.** The numeric probe
   accepted 50,001 events despite the advertised 50,000-event detector cap.
   Behavioral detection likewise lacks the direct event-count guard by source
   inspection. Existing pipeline/cohort bounds remain separate protections;
   this is not proof that the HTTP path accepts an unbounded body. Add consistent
   detector entry bounds and adversarial cancellation/group/signal checks.
   Source: `anomaly_detectors.go:782`, `:902`.

## Reliability and accuracy improvements

- Add last attempted/successful evaluation, per-detector error/budget status and
  evaluated watermark to engine health. Current overview derives `detecting`
  from ready baseline records without checking expiry or recent worker success.
  It also names EWMA/CUSUM as detection methods although EWMA is initialized and
  CUSUM is seeded, with neither driving a detector's alert decision.
- Add independent source coverage and lateness/watermark semantics. Empty input
  correctly abstains today: a ready prior volume baseline does not turn a whole
  empty input into a drop anomaly. Counting zero requires evidence of collection
  and index completeness. Test missing groups, delayed indexing, collector
  outages and restart separately from genuine traffic decreases.
- Define bounded baseline updates and approved exclusions. Volume/frequency
  automatically fold older populated buckets into history, including deviations;
  seasonal comparisons and reviewed maintenance/change context could reduce
  noise, but need a separate calibration partition and compatibility decision.
  Baseline retention (720 values), accepted minimum samples (up to 100,000),
  lookback limits and expiry behavior need a coherent detector-specific contract.
- Add server-side filters and cursor paging. The API filters at most 1,001 stored
  anomalies, and the console filters its loaded page. Older matches are not
  reachable through a cursor. Preserve bounded counts and current authority.
- Measure sustained multi-replica evaluation, transaction occupancy and alert
  volume after correctness fixes. Existing idempotency/version fences prevent
  some duplicate commits but do not qualify capacity.

These are source findings and proposed improvements, not executed installed or
performance results. The existing
[BGL report](LOG-ANOMALY-COMPLETION.md#loghub-bgl-public-benchmark--20-november-2026)
records volume/frequency/novelty false-positive rates of 45.45%/39.67%/20.45% on
classified normal windows. Those results favor improving correctness and noise
control before adding more detector families.

## Dataset suitability

| Source inspected | Useful next work | Limitations |
| --- | --- | --- |
| Loghub 2.0 | Measure `Fingerprint` template grouping/extraction against annotated templates; begin with bounded OpenSSH/Linux/Apache samples, then their full archives. | Parsing template IDs are not anomaly truth. The inspected OpenSSH CSV has template/parameter labels but lacks a year and collection receipt clock. Benchmark metadata and each artifact identity must be pinned. |
| AIT dataset analysis collection | Select raw HDFS/Hadoop/OpenStack logs with retained sequence identifiers and publisher labels; audit label conflicts, missing records and chronological splits. | It analyzes several versions of existing corpora. Prepared sequence samples lack timestamps; its default sampling is random. They cannot qualify AETHER gap/cooldown/timing behavior directly. Raw HDFS block labels require sequence-level evaluation rather than converting every block anomaly into a generic line/window truth. |

Inspected [Loghub 2.0 license](https://github.com/logpai/loghub-2.0/blob/main/LICENSE)
permits research/academic use subject to attribution and retaining its notice.
[Zenodo 8275861](https://zenodo.org/records/8275861) lists individual archives and
checksums. This is a different BGL artifact from the already measured Loghub BGL
archive; neither labels nor row counts can be assumed identical.
AIT repository code is GPL-3.0; dataset provenance/terms remain source-specific.
Use independently written offline adapters and do not incorporate its analysis
implementation or ML dependencies into the product.

Repository pages, the OpenSSH CSV header/sample, HDFS parser and license/Zenodo
metadata were read online on 20 November. No new dataset archive was downloaded
and no benchmark from either new source ran. Web revision pins were not obtained;
these are suitability findings, not frozen dataset evidence. An initial Zenodo
429 and unavailable directory views were resolved sufficiently with the record
URL and raw sample/source views; a nonexistent per-directory README returned 404.

## Evidence and next action

Revision inspected: `5b58f574b742e295fbc28c386e1b1c1b0a1c047a`. Eight source
SHA-256 identities, the synthetic overlay and exact command/results are retained
in [attempt002](../../artifacts/verification/log-anomaly-review-20261120/attempt002/summary.json).
Go 1.26.10 package run: **121 top-level passes, zero failures, two explicit live
VictoriaLogs skips**, including eight review probes. Initial sandbox attempt
failed on five loopback-socket tests and is retained separately. The permitted
retry passed without source or assertion changes. The probes assert the observed
defects and limits; their passes do not mean those defects are fixed.

All seven new/affected local links and `git diff --check` pass. A broader scan
also found unavailable historical artifact links in existing records; those
predate this review and remain covered by the existing evidence-recovery backlog.

No application source, schema, migration, credentials or operating configuration
changed. Concurrent frontend edits were preserved. Product qualification was
not rerun, and no accuracy or throughput result is claimed.

Next executable action when implementation is authorized: repair incremental
numeric/behavioral history, then stable occurrences/cooldown and sequence bounds
with actual PostgreSQL/API/restart regressions. Follow with a predeclared parser
benchmark and separate chronological training/calibration/held-out sequence
cohorts. Keep all previous held-out BGL results as historical evidence; do not
tune against that test partition or report external papers' scores as AETHER's.

## Live activation check — 20 November 2026

The feature is functional in the fresh component/lifecycle/browser checks below,
but **anomaly detection is disabled in the running local development installation**.
Authenticated reads at 21:11–21:15 UTC of Core network and Research network returned six
configured detectors, zero enabled detectors, `engine_state: disabled`, zero
baselines and zero anomalies. VictoriaLogs was available; the shared encrypted
journal reported 311,586 retained events. That journal count is not a claim of
workspace-specific coverage, complete indexing or current ingestion progress.
The running overview reported `anomaly-stats-v2`.

This follow-up inspected revision `6e2306464eda7dc20673e228a772ca7a98b93fb4`
with existing concurrent changes preserved. Current source includes retained
numeric/behavioral observations, evidence-based occurrence IDs, persisted
cooldown handling and sequence duration/identity controls. The earlier defect
review above describes its pinned older revision; this check is not a complete
re-audit of those changes or a new accuracy benchmark.

Fresh verification:

- Focused Go detector/statistics/platform/CLI selection: 48 top-level tests,
  71 passing test events, zero failures. Two explicit opt-in tests skipped:
  the anomaly actual-store lifecycle and an unrelated Sentinel installed test
  matched by the broad baseline name filter.
- The anomaly actual-store lifecycle was then run separately on owned disposable
  PostgreSQL 17/VictoriaLogs/HTTPS: **one pass, zero skips**. It covers a 30-event
  steady fixture and 130-event burst, persisted anomaly/alert linkage, rollback,
  reconstruction/replay, feedback/investigation/retrain and authorization denials.
  The owned disposable database was stopped; the existing installation was not
  restarted or reconfigured.
- The anomaly frontend control test passed, and all three Chromium anomaly
  workflows passed against an isolated Vite server with labeled API fixtures.
  Go was 1.26.10; these frontend checks used available Node 26.13.0 rather than
  README's Node 24 baseline. No Node 24 or production-build acceptance is claimed.

Implementation: `IMPLEMENTED` for this assessment. Verification: `PASSED` for
the declared scopes. Qualification: `NOT_APPLICABLE` for the assessment;
operational anomaly accuracy/capacity remains `UNQUALIFIED`. Blocker: `NONE`
for assessment; live detection requires an operator-reviewed detector to be
enabled. No application source, migration or live detector configuration changed.
The prior adverse BGL false-positive measurements remain separate evidence.

[Current live state, source identities and executed results](../../artifacts/verification/log-anomaly-healthcheck-20261120/summary.json).
Next action: review the relevant detector's scope and settings, enable it through
Log Intelligence → Anomaly detectors when commissioned, and verify baseline
progress followed by a controlled authorized signal. Default statistical
definitions request a 24-hour learning period; sequence matching has different
prerequisites. This assessment did not enable detectors or inject live test logs.
