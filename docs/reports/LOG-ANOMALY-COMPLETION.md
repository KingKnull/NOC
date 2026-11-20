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
acceptance. Baseline seasonality, lexical template extraction and declared
resource caps remain documented limitations. DET-012 automatic threshold
governance remains separate; this feature uses explicit configured thresholds.
