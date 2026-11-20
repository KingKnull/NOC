# DET-013 — implementation completion, 20 November 2026

Implementation: **IMPLEMENTED** for the deterministic log subsystem and its
validation command. Verification: **PASSED** for the scopes below. Full
operational/production qualification: **UNQUALIFIED**. The user confirmed that
no reviewed operational dataset is available; no operational accuracy is claimed.

The existing six detectors, PostgreSQL state, VictoriaLogs projections and
encrypted originals remain one implementation. This continuation fixes issues
that the original memory fixtures did not expose:

- Migration 023 cannot replace schema 043's expanded kind constraint during a
  development restart. The populated replay regression preserves all 14 kinds,
  exact record/history/ledger content, RLS and rejection of unknown kinds.
- A cycle rechecks detector versions, workspace/site authority, baseline and
  template snapshots before committing. The current-definition filter precedes
  the working-set limit, so retained legacy records cannot crowd out a new
  definition; unadmitted groups are not scored. Site access is rechecked at commit
  and human evidence reads carry the actor's site filter. Disable/edit, retraining and concurrent
  evaluation cannot publish stale results. Failed commits report zero persisted
  counters. Human evaluation carries its current scope through both transactions.
- Baselines/templates are bound to the detector's definition and site. Different
  windows or definitions cannot share statistics. Legacy unbound records remain
  retained evidence. Retraining retains prior statistics in audit and excludes
  pre-reset observations; template counts describe the evaluated window.
- The bounded process-local schedule rotates over detectors. More than twelve
  enabled definitions are explicitly partial and do not starve later definitions.
- Anomalies without an asset omit the optional UUID relationship when creating
  alerts. Actual SQL now accepts the same host-only deviation that memory did.
- Feedback, investigation and retraining require current `If-Match` versions.
  Retried investigations reuse the retained identity. Detector edits preserve
  authored fields and exclude server-owned fields. Evaluation notices use the
  real `anomalies`/`events_examined` response fields. Supporting-event failures and
  scope changes clear old data; bounded totals and legacy count scope are explicit.

`nocctl log-anomaly-validate` reads a bounded normalized-event cohort without
deployment secrets, network or database access. Training is frozen and precedes
ordered, disjoint complete labeled windows. Missing evidence abstains; absent
denominators are null. Reports bind input/cohort/configuration hashes and expose
confusion counts, false-positive and miss rates, and their limitations. Existing
outputs are preserved and reports are private. [Synthetic example](../log-intelligence/anomaly-cohort.example.json)
contains no operational logs; it is never ingested or installed as product data.

## Executed verification

Go 1.26.10, PostgreSQL 17.12, Node 24.16.0 and the pinned local VictoriaLogs/Chrome
executables were used. Source/artifact identities and command outcomes are in
the [evidence manifest](../../artifacts/verification/log-anomaly-completion-20261120/summary.json).

- Final `-race` logintel/dbschema suites, the scoped `nocctl` command tests and
  anomaly/platform/replay tests: 131 top-level passes, 344 pass events. Two
  unrelated opt-in VictoriaLogs checks were explicitly skipped; the actual
  anomaly PostgreSQL/VictoriaLogs/HTTPS test ran with no skip.
- The actual-store lifecycle verifies 30 steady synthetic events then a 130-event
  burst, alert linkage, API reconstruction, replay deduplication, version refusals,
  feedback/investigation/retrain, default-deny RLS, foreign workspace/site denials,
  populated migration replay and recovery/readiness. An injected SQL alert failure
  rolls back the entire anomaly/baseline transaction before a successful retry.
  Race-instrumented component cycle costs were 0.012305s/0.057901s for those two
  particular workloads; these are not throughput or capacity results.
- API/worker/nocctl production compilation and scoped vet pass. Frontend
  type/build and 52 reported regression files pass. Three production-preview
  Chromium anomaly workflows pass: exact configuration/evaluation requests,
  feedback/retrain and revoked evidence, and viewer restrictions.
- 24 API-contract checks pass. Earlier migration verification ran 48 standalone
  PostgreSQL checks with one explicit RLS execution skip; live RLS evidence above
  is separate. Catalogue generation/check and affected documentation links are
  verified with their final manifest outcomes.
- The actual validation binary, with deliberately unavailable deployment-secret
  paths, evaluated the synthetic example: one true positive, one true negative,
  no false positives/misses or unclassified cases. These two test windows do not
  establish operational accuracy.

Retained attempts include the original constraint failure, a fixture version
assumption rejected by the new fence, an unused import, the initial store's
insufficient query-length configuration, the empty-UUID alert defect, the browser
evaluation configuration-read race, and a production compilation failure caused
by a test-only helper reference. They were corrected; they are not passing claims.
The OpenAPI generator writes its output and does not implement a `--check` mode;
generation and API-contract verification are recorded accurately.

## Operating state and remaining qualification

The existing local API and Sentinel were preserved. API `/health/live` returned
`{"status":"ok","version":"0.1.0"}`. A duplicate full launcher correctly refused
the held Sentinel instance lock before changing storage or queues; this is not a
fresh full-stack restart qualification. The private database backup remains at
`.local/log-migration-backup-f6j91ob4/database.dump`. It is a logical archive with
verified listing/hash, not a proven multi-store restore.

No new schema version, destructive migration, dependency, production deployment,
credential change or live detector enablement was executed. Owned disposable
test clusters and stores were stopped. Git conflicts preserved both parents and
the in-progress anomaly files; maintenance entries moved to the registry's end
to avoid repeated top-of-file conflicts.

Next: use `nocctl log-anomaly-validate --input <reviewed-cohort.json> --output
<new-private-report.json>` with approved representative labeled data, then measure
sustained/multi-replica/fleet operation and obtain accountable production
acceptance. The public Loghub benchmark below now supplies separate benchmark
measurements; it does not close those operational gates. Baseline seasonality,
lexical template extraction and declared resource caps remain documented limitations. DET-012 automatic threshold
governance remains separate; this feature uses explicit configured thresholds.

## Loghub BGL public benchmark — 20 November 2026

The user authorized [Loghub](https://github.com/logpai/loghub). The completed
offline run uses its labeled BGL data, without adopting any ML tools or ingesting
benchmark events into the operating installation. Implementation: **IMPLEMENTED**
for the converter/evaluator. Verification: **PASSED** for integrity, conversion,
regressions and actual CLI execution. Production accuracy: **UNQUALIFIED**;
the measured false-positive rates are high. There is no accuracy acceptance pass.

Source: Loghub revision `dd61d0952749ee7963bde24220d1be5ede023033`,
[Zenodo record 8196385](https://zenodo.org/records/8196385), published
`BGL.zip` MD5 `4452953c470f2d95fcb32d5f6e733f7a`.
The 57,489,019-byte archive's SHA256 is
`d67fd82a711aea0157a9b83175892c6ee60e384a2ddf5bc51f39118453816da8`.
Both checksums match. Reading the complete ZIP member verifies CRC and parses
all 4,747,963 lines: 4,399,503 non-alert and 348,460 alert-labeled lines.
The original member SHA256 is
`666130b15ef44eb32fd02bd053e6c6e007c37696b5e7e8b9d8e45b729876a5d2`.
There were zero timestamp reversals. Original timestamps span
2005-06-03T22:42:50Z through 2006-01-04T16:00:05Z.

The [predeclared protocol](../plans/LOG-ANOMALY-COMPLETION.md#loghub-bgl-benchmark-protocol--20-november-2026)
uses June 4 UTC as training and June 5–11 as seven held-out days. Training contains
7,197 events, including 2,040 publisher alert labels (28.3%); labels do not filter
training. Held-out data contains 205,675 events, including 735 alert-labeled lines.
Among 2,016 complete five-minute windows, 383 contain messages: 352 are non-alert
and 31 contain at least one alert label. The other 1,633 windows have **unknown
observation coverage**, are retained separately, and enter no accuracy denominator.
No case is excluded for budgets. Six chronological shards per detector repeat
the same frozen training; 18 actual CLI commands succeeded.

| Detector | TP | TN | FP | FN | Labeled abstentions | False-positive rate | Miss rate | Precision |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Volume | 25 | 192 | 160 | 6 | 0 | 45.45% | 19.35% | 13.51% |
| Frequency | 21 | 181 | 119 | 9 | 53 | 39.67% | 30.00% | 15.00% |
| Novelty | 31 | 280 | 72 | 0 | 0 | 20.45% | 0.00% | 30.10% |

These are **window classifications**, not line classifications. Frequency's
53 abstentions comprise 52 normal and one anomalous window; its denominators
therefore contain 300 normal and 30 anomalous classified windows. Volume/novelty
classify all 383 nonempty windows, only 19.0% of the complete chronological range;
frequency classifies 330 (16.4%). Empty intervals do not demonstrate collection
health, normality or successful drop detection. Missing denominators remain null.

The converter removes the label token from every normalized event field,
including the content-body hash. Source identities derive from archive identity
and line number; labels remain in a separate private staging database. Published
node/component/severity/content fields are preserved; volume/frequency aggregate
the single corpus source, with component supplying frequency's category. Unix
timestamps supply UTC event time. BGL supplies no receipt times, so receipt time
equals event time under a **retrospective availability assumption**, not measured
delivery latency. Settings remain fixed at 300s/minimum 20 samples, thresholds 3.5
for volume/novelty and 4 for frequency, and an eight-day frozen baseline TTL.
No thresholds or cases were selected using held-out results.

Only volume, frequency and novelty are measured. This conversion provides no
normalized numeric measurements, user/authentication journeys or reviewed ordered
sequence targets for statistical, behavioral or sequence qualification. Those
families retain their previous component evidence. BGL alert tags are publisher
labels, not verified compromises. This short prefix, contaminated training,
source aggregation, sparse observation coverage and ignored empty baseline
intervals limit generalization. Novelty's zero misses here do not prove zero
misses elsewhere; its 72 false-positive windows remain adverse evidence.

The actual run exposed an offline novelty-training bug: only the last bucket's
templates were frozen. The validator now retains all training templates with
bounded counts and first/last timestamps; a regression proves early training
templates remain known and held-out templates cannot train later cases. The new
`public_benchmark` provenance value keeps these publisher labels separate from
`reviewed_operational` and synthetic sources. No deployed detector, schema,
dependency or service settings changed.

Go 1.26.10 logintel/nocctl regressions and scoped vet pass. Five Python converter
boundary tests pass with zero skips, covering label separation, duplicate-line
identity, actual empty content, bounded parsing and indivisible chronological
shards. The built validation CLI executed all 18 cohorts; repeating novelty's
first cohort produced a byte-identical report. Retained failed attempt 001 rejected
published line 1,579,029's empty content; the converter now preserves empty
content and the full scan succeeds. An initial Go sandbox cache-write refusal
was resolved by the permitted escalated test retry; it was not a passing run.
Independent reconciliation verifies all 1,149 detector predictions against the
separate SQLite labels, all 18 input hashes/budgets, confusion counts, source/
binary/runner identities and complete accounting of all 2,016 intervals.

Reproduce after downloading the pinned archive and building the current nocctl:

```bash
python3 scripts/validate-loghub-bgl.py \
  --archive .local/loghub-bgl/BGL.zip \
  --nocctl .local/loghub-bgl/nocctl \
  --output .local/loghub-bgl/evaluation-new
```

An existing output directory is refused. Raw archive, selected SQLite data,
cohorts, exact commands and reports stay private under `.local/loghub-bgl/`.
[Benchmark summary](../../artifacts/verification/loghub-bgl-20261120/summary.json)
and [verification record](../../artifacts/verification/loghub-bgl-20261120/verification.json)
retain binary/runner/source/config/input identities, per-window predictions,
unknown intervals, exclusions, commands and outcomes. Full-corpus hashing is
separate from the bounded-prefix evaluation. The active installation and
concurrent frontend work were preserved; no deployment or migration ran.

Attribution: Zenodo declares **CC BY 4.0**. Cite Adam J. Oliner and Jon Stearley,
*What Supercomputers Say: A Study of Five System Logs*, DSN 2007; and Jieming Zhu,
Shilin He, Pinjia He, Jinyang Liu and Michael R. Lyu, *Loghub: A Large Collection
of System Log Datasets for AI-driven Log Analytics*, ISSRE 2023. Original dataset
README and metadata are retained with the evidence; originals are not committed.

Next qualification action: obtain reviewed representative estate cohorts with
normal training and documented receipt/coverage semantics, and define acceptable
false-positive/miss budgets before an independent held-out evaluation. Any
parameter development must use a separate calibration partition. Sustained,
multi-replica capacity and accountable operational acceptance remain open.
