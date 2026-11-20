# DET-013 — log anomaly completion

Authorized: 20 November 2026. Existing deterministic Go/PostgreSQL/VictoriaLogs
and React implementation; no new storage, model, broker or production rollout.

Finish the operational implementation while keeping qualification separate:

1. Preserve the repaired populated-database migration replay and resolved merges.
2. Fence evaluation commits against detector edits/disable, baseline retraining,
   concurrent cycles and current workspace/site authority. Separate baselines by
   detector definition; preserve existing retained metadata.
3. Verify configuration, evaluation, evidence, feedback and retraining through
   the API and browser, including denial, stale versions and explicit failures.
4. Exercise real disposable PostgreSQL and VictoriaLogs persistence, replay and
   failure behavior. Record deterministic test cohorts and measured costs with
   their declared scope; operational accuracy requires reviewed labels.
5. Reconcile the task/backlog/catalogue, contracts and build evidence. Completion
   of implementation never implies production qualification or live enablement.

Acceptance: disabled/changed/retrained evaluations cannot publish stale results;
different definitions cannot reuse incompatible statistics; original events,
audit/alert/notification boundaries and RLS remain enforced; UI preserves
loading/error/empty and bounded-count uncertainty; executed evidence names its
environment and excludes skipped or unavailable operational qualification.

No destructive migration is needed. Retained schema 043 data remains intact;
old unbound baselines remain evidence and are not silently treated as statistics
for a new definition. The existing private development database backup is
`.local/log-migration-backup-f6j91ob4/database.dump`; it is not a multi-store
restore certification. Disposable labs own and clean up their own services.

## Loghub BGL benchmark protocol — 20 November 2026

The user authorized Loghub data. Pin repository revision
`dd61d0952749ee7963bde24220d1be5ede023033` and Zenodo record 8196385,
`BGL.zip` (57,489,019 bytes, published MD5
`4452953c470f2d95fcb32d5f6e733f7a`). Keep originals private and gitignored,
verify checksum, archive bounds and line parsing, and retain publisher attribution.
Use only data, not Loghub's ML methods. No ingestion or live installation change.

Predeclared before inspecting the raw corpus or detector results:

- Scan the full archive for integrity and timestamp bounds. Start training at
  the first UTC midnight strictly after the corpus minimum timestamp. Use the
  next complete 24 hours, then the following seven complete days for held-out
  evaluation. This is a bounded chronological prefix benchmark, not the full
  214-day corpus. Keep all messages including alert-labeled training messages;
  report contamination rather than using labels to select normal training.
- Use 300-second epoch-aligned cases, `min_samples=20`, volume/novelty threshold
  3.5 and frequency threshold 4 (existing defaults), and eight-day baseline TTL.
  Volume/frequency group by the single corpus source; frequency additionally
  uses the published component as event category. Novelty uses component as
  application and unchanged content as message. Do not tune against test labels.
- The first token is the publisher's label: `-` is non-alert, everything else
  alert. Remove it from normalized content, structured fields and body hashes.
  Event identities use only source archive identity and line number.
  A nonempty case is anomalous if at least one of its lines is alert-labeled.
  Empty cases have unknown observation coverage; retain them separately as
  `unclassified_unknown`, outside the CLI's labeled cohorts and rate denominators.
- Use the Unix timestamp column. No receipt times are supplied: received time
  equals event time under an explicitly retrospective availability assumption.
  Preserve original archive hash and line number separately; deterministic
  UUIDs are derived from those identities, without consulting label values.
- Frozen training repeats across chronological shards of at most 128 cases,
  50,000 events and 32 MiB. Shard only for budgets; never truncate a time bucket.
  Over-budget cases are excluded with label/count/reason retained. Report any
  training-budget or detector-budget failures as failures, not passing windows.
- BGL does not provide normalized users/authentication journeys or reviewed
  sequence labels/numeric measurements for the remaining three detector
  families. Do not invent those fields or claim their benchmark coverage.
- Run the actual offline CLI, retain per-case predictions and source/config/
  input/binary identities, confusion counts, rates and abstentions by class.
  This does not qualify production accuracy, ingestion capacity or the estate.

The converter and evaluation runner will be committed; raw data and generated
cohorts/reports remain private local artifacts. Public benchmark provenance gets
its own `public_benchmark` source value. Validate that novelty's frozen history
includes early training templates, not just the final training bucket.

Executed outcome: archive integrity/full parsing and the actual offline CLI
evaluation passed. All 383 nonempty windows were admitted; no budget exclusions.
The 1,633 empty windows have unknown coverage. Measured false-positive rates
20.5–45.5% do not establish acceptable accuracy; no test-driven threshold tuning
was performed. See the [benchmark results](../reports/LOG-ANOMALY-COMPLETION.md#loghub-bgl-public-benchmark--20-november-2026).

Completion: implementation delivered; scoped verification passed. See the
[report](../reports/LOG-ANOMALY-COMPLETION.md) for executed source/store/browser/CLI
checks, failures and limits. Operational accuracy/capacity remains unqualified;
the public BGL prefix has now been evaluated, while no representative reviewed
estate dataset is available. Existing local services and unrelated work remain
intact. The next qualification action is a reviewed held-out operational cohort.
