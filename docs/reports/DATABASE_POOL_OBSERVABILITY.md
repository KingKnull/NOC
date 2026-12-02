# Database pool admission and observability — 2 December 2026

DB-AUD-003/004; [plan](../plans/DATABASE-POOL-OBSERVABILITY.md),
[ADR-058](../ARCHITECTURE_DECISIONS.md#adr-058--observable-bounded-workspace-admission-and-fresh-operation-clocks).
This continues the complete database mandate after schema047. Phase1 findings
remain frozen at043; this increment changes no schema, historical migration,
storage dependency, pool size, operating service, DSN, credential or firewall.

Implementation: **IMPLEMENTED** for the measured clock correction, bounded
`Store.With` acquisition/admission and process-local instrumentation.
Verification: **PASSED** for the component/actual PostgreSQL scopes below.
Qualification: **UNQUALIFIED** for installed deployment, sustained/fleet load,
capacity, comprehensive deadline policy and production. Full DB-AUD-003/004 and
the six-phase mandate remain **IN_PROGRESS/PARTIAL/UNQUALIFIED**. Blocker: **NONE**
for further controlled development.

## Reproduced behavior before implementation

`Store.With` deliberately serializes each workspace on `ui_cursors ... FOR UPDATE`.
The old implementation sampled its domain operation clock before pool acquisition
and workspace admission. A controlled120ms hold therefore spent about122ms of
a newly admitted callback's operation/lease time before that callback started.
This is a correctness observation, not a reason to remove the cursor fence or
increase connection counts.

Private PostgreSQL17 schema047; restricted non-owner/RLS runtime; race build;
warm one/two-connection pools; synthetic barriers, not an estate load benchmark:

| Case | Baseline pool acquisition ms | Baseline workspace admission ms | Before callback clock lag ms | After callback clock lag ms |
| --- | ---: | ---: | ---: | ---: |
| Pool held, maximum1 |120.248150|0.447193|122.114278|0.003647|
| Same workspace held, maximum2 |0.004468|121.060735|122.750786|0.008957|
| Independent workspace, maximum2 |0.005470|0.370670|1.828699|0.003447|

Actual PostgreSQL `Lock` wait events distinguish the same-workspace case from
pool queueing. The controlled waits themselves remain after the correction.
Cancellation prevents callbacks and subsequent connections have no retained
workspace GUC or visible foreign rows. Baseline and smoke datasets retain their
original sources; their clock values are point observations, not percentiles.

## Implemented controls and changed files

| Files | Reason and behavior | Risks/limits |
| --- | --- | --- |
| `backend/internal/platform/database_policy.go`, `database.go` | Validate two admission settings before connection/migration; configure tracing through parsed pgx pool config in both startup modes | Dev maximum12 and non-dev DSN pool settings remain unchanged; defaults are untuned |
| `store.go`, `store_postgres.go` | Explicit acquire/begin/setup/scope/cursor/authorization/callback/commit; sample the operation clock after successful admission | Preserve cursor serialization, UI watermark, workspace authorization, FK/not-found translation and recovery fences; no read-only contract introduced |
| `store_postgres.go` | Independent bounded3s rollback for uncommitted failures/panics, followed by pool release/discard | Retain original callback/commit error and panic. Failed COMMIT is not confirmed rollback and is never retried automatically |
| `database_metrics.go`, `database_tracer.go`, `metrics.go` | Fixed-cardinality pool statistics, traced client lifecycles/errors and workspace phase/outcome/cleanup metrics through existing protected exporter | No SQL, bind values, messages, IDs, hosts or workspace labels. Query timing includes row consumption; nested phases overlap |
| `server.go` | Internal acquisition/admission expiry returns safe503 `database_busy` | Shorter caller cancellation/deadline and unrelated SQL/domain errors preserve identity. No `Retry-After` or automatic retry; prior steps in a request may already have effects |
| `worker_metrics.go`, `backend/cmd/noc-worker/main.go` | Optional authenticated literal-loopback metrics listener and shutdown lifecycle | Off by default; reuses installation metrics identity. No business routes, external listener, new credential or scrape deployment |
| `database_admission_live_test.go`, `database_metrics_test.go`, `store_contention_live_test.go` | Controlled before/after and actual SQL/HTTP/error/race regressions | Component fixtures do not establish production throughput, RPO/RTO, complete failure matrices or rollout |

No migration or data rewrite is required for this increment. The unchanged047
application/schema contract still applies. Source rollback needs no database
rollback; deploying any binary/configuration still follows approved operations.

## Admission and exporter contract

`NOC_DATABASE_ACQUIRE_TIMEOUT` and `NOC_DATABASE_ADMISSION_TIMEOUT` each default
to5s and accept duration strings from100ms through5m. Invalid values fail startup
without echoing the supplied value. The first bounds `Store.With` pool acquisition;
the second starts after acquisition and bounds BEGIN, installation/scope setup,
workspace cursor admission and authorization. A shorter caller context wins.
These are separate budgets, not a5s total request deadline. Callback/COMMIT use
the original caller context; the setup context is canceled before the callback.
See [operations](../operations/DATABASE_OPERATIONS.md#current-pool-and-admission-policy--schema047)
and [metrics definitions](../PLATFORM_METRICS.md#postgresql-pool-and-workspace-admission).

Workers opt in with `NOC_WORKER_METRICS_ADDR`, a literal loopback IP/port, plus
the existing24–128-byte `NOC_METRICS_TOKEN` or its secret-file loader. The
listener has5s header/read,10s write and60s idle bounds and32KiB maximum headers.
Wrong/missing bearer identities return401; no configured API is required to
serve the worker's own Store metrics. The default remains no worker listener.
Each process must be scraped independently. Memory mode explicitly emits
`noc_database_pool_configured 0` and omits fabricated PostgreSQL operation series.

## Executed verification and evidence

Evidence root: `artifacts/verification/database-pool-20261202/`.
Source revision: `2b4dc3f73a9e5adedcd82b8e4a935a1058b4ac80` plus recorded worktree.
All four current functional/regression captures pin the same744 backend source/
SQL/JSON/module files, including the worker command and embedded JSON fixtures;
each capture agrees with current source. Historical baseline/smoke snapshots
remain separate.

Later source follow-up: the [native ownership continuation](DATABASE_PAYLOAD_LIFECYCLE.md)
changes only the FIM live-test fixture, which the full backend run explicitly
skipped. That case passes actual native/mTLS/SQL/race separately; its
compilation/vet is recorded there. At that checkpoint non-test sources remained
identical; the subsequent [flow error correction](DATABASE_FLOW_STORAGE.md) has
fresh745-input full backend verification. The
744-file agreement above describes the completed instrumentation qualification,
not an assertion that the later test source was executed by that earlier suite.

| Evidence scope | Actual result |
| --- | --- |
| `baseline/` |6 race test/subtest passes, zero failures/skips; controlled wait attribution and reproduced stale operation clock |
| `admission-smoke/` |15 race test/subtest passes, zero failures/skips; same waits, corrected clocks and pooled isolation |
| `functional/` |25 race test/subtest passes, zero failed/skipped tests; actual PostgreSQL admission/clock/cleanup/panic/commit/deadlock/error and real protected worker HTTP cases |
| `sql-regression/` |306 race test/subtest passes, zero failed/skipped tests; paging clocks/bounds/reconciliation, discovery RLS/readiness and043–046 upgrade/replay, log-work equivalence/readiness and SQL recovery quarantine/rollback/retry |
| `batch-loopback/` |1 race test pass, zero failures/skips; literal-loopback/SCRAM disposable `noc_acceptance_lab`, SQL batch rollback and no lock held over external backend call; zero child databases/roles |
| `regressions/` |`go vet ./...` exit0; `go test ./... -count=1 -json -timeout=5m` exit0,3133 passing test/subtest events and124 explicit test skips;32 package passes/7 packages with no tests. Separate `go build ./cmd/noc-worker` exit0 |

The focused tests exercise100ms internal pool/workspace budgets and30ms shorter
caller deadlines; no callback executes on failed admission. A fake clock advances
one minute while queued and the callback sees the admitted clock. Panic rolls
back resource/audit/UI cursor together. Cancellation without an in-flight query
uses independent rollback and reuses the same healthy backend PID. A180ms
callback succeeds beyond the100ms setup budget.

A deferred COMMIT trigger holds the actual engine in `PgSleep`; canceling the
client returns a commit error after exactly one callback, without a retry or
claimed rollback. The later observed fixture version was1 in this run; that
does not prove every ambiguous commit rolls back. A real two-transaction lock
cycle produces SQLSTATE40P01, records exactly one deadlock, and lets the survivor
settle after victim rollback. Actual immutable-history permission denial and
server statement timeout retain their own classifications. Real HTTP tests
verify the worker token, unavailable business route, finite bounds and absence
of private SQL/binds/scope/token values from37,681 bytes of PostgreSQL metrics.

Preserved attempt limits: the original functional runner exits1 because it
misclassified the worker package's `[no test files]` package event as a skipped
test, although `go test` exited0 and all25 actual cases passed. Its original
summary is unchanged; `functional/verification-audit.json` makes the distinction
explicit. The dedicated worker build subsequently passes. A later staging script's
final diagnostic print used an invalid `json.dumps(flush=...)` argument after
writing the runners; the independent runners still ran and retain their own
exit codes/source hashes. A lost interactive session handle was not treated as
test termination: live PID/progress were checked, and the existing runner later
recorded normal completion. No tests were restarted to replace these outcomes.

All owned PostgreSQL clusters were stopped/removed. No installed service or
operating database was changed. Checks deliberately omit production/test DSNs
and secret contents from reports.

The35 database-scoped added local links and scoped `git diff --check` pass.
Whole-worktree checks separately retain an unrelated missing historical dashboard
manifest link and trailing whitespace at `frontend/src-svelte/MaturityWorkspace.svelte:83`.
Those concurrent/historical files were not repaired by this database task;
`document-checks*.json` preserve both the broad failure and bounded passing scope.

## Remaining full-mandate work

The5s defaults are a deliberate finite starting policy, not a measured fleet
recommendation. Startup/direct-pool query paths, callback/statement/transaction
deadlines, per-request multi-stage budgets, deployment connection envelopes and
worker/API resource isolation still need operation-specific review and measured
failure/load envelopes. Tracing overhead under sustained load is unmeasured.
Pool checked-out counts are not PostgreSQL active-query
counts; traced acquisition inflight includes construction, not only queued
waiters. No database size/table/index-growth exporter is added here.

Workspace serialization remains intentional. Any future independent-read path
must prove current authorization, snapshot/UI commit-watermark and recovery
semantics first. Do not infer that observation of a lock authorizes its removal.

Next: inspect/measure native payload ownership and retention (DB-AUD-006/007)
and complete direct-operation budget/health gaps, then current VM/VL
failure/backpressure/freshness and coordinated047 SQL/original/key/VM/VL recovery
and capacity qualification. Preserve originals, receipts, holds, history and
current-authority fences. None of those broader gates is closed by these tests.

The first follow-up source inspection already distinguishes raw payload from
operational metadata: `sentinel_native.go:sentinelSamples` writes canonical sample
bytes through `sentinelcontrol.Journal`, then stores a sample receipt/count/
projection cursor in PostgreSQL; `sentinel_records.go:sentinelRecords` similarly
keeps canonical typed originals in that journal and receipt/snapshot metadata in
SQL. `flows.go:insertFlow` instead retains bounded normalized flow evidence in
`flow_records` (5000 per connector). This does not justify moving a presumed
second full native payload store: measure the actual journal/SQL shapes, caps,
replay/hold consumers and retained growth before changing lifecycle or storage.
