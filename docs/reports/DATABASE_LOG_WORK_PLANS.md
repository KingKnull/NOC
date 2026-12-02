# Log-worker scheduling bounds and measured plans — DB-AUD-005

## Current implementation — schema047, 2 December 2026

Implementation: **IMPLEMENTED** for the measured query/index correction and
legacy compatibility path. Verification: **PASSED for the declared component
scopes**:146 distinct SQL/race test/subtest pass events across the broad run and
its one prerequisite-corrected batch retry;2340 exact clock comparisons;48 actual
implemented-query plans with original-query result equivalence;043/044/045/046
upgrade/full replay and custom-object preservation. Full backend vet and unit/
component commands exit0 (3128 passes,112 declared live/opt-in skips). Details
below retain the initial skip/failure and the unrelated source-drift boundary.
Qualification: **UNQUALIFIED** for enterprise/sustained/cold-cache capacity,
representative legacy share, coordinated047 recovery and production. Blocker:
**NONE** for continuing the full database mandate. No operating migration,
service, credential, source, queue, checkpoint or security control was changed.

Source revision `2b4dc3f73a9e5adedcd82b8e4a935a1058b4ac80` plus per-run worktree
identities. [ADR057](../ARCHITECTURE_DECISIONS.md#adr-057--exact-log-work-clock-indexes-and-bounded-legacy-merge)
and [implementation plan](../plans/DATABASE-LOG-WORK-PLANS.md) record alternatives,
authority and migration/recovery decisions. This supersedes the initial plan-only
status preserved later in this report. Full six-phase audit remains active.

### Chosen correction and preserved behavior

`logs_work_query.go` retains the original bound workspace/kind/state/limit/clock
parameters and limits each canonical/legacy candidate partition before merging.
Global oldest candidates merge first; the recent paths exclude that actual global
set before merging their remaining quota. This preserves small/odd limits,
oldest/recent fairness, SQL instant/tie/NULL/infinity ordering and staged30-second
eligibility. The result remains at most the requested batch. Relevant active or
legacy scans can still require work proportional to their cohort; do not claim
a bounded total SQL execution or workspace-lock duration.

A materialized one-row indexed readiness probe compares its result outside the
index scan. It avoids walking every future/fresh-staged canonical row when no
canonical work is due, while the independent legacy path remains eligible.
No helper is marked LEAKPROOF; normal RLS, current source/claim/version/receipt
checks and external-I/O transaction fences remain unchanged.

`047_log_work_clock_indexes.sql` adds two private versioned immutable functions
and four expression/partial indexes for due priority, recent admission,
readiness and the legacy cohort. **No new table, column, queue/store or payload
rewrite.** JSON remains authority. The strict classifier accepts only validated
explicit numeric-offset ISO timestamps (terminal Z becomes+00:00) using pinned
UTC/ISO settings and PostgreSQL precision/rounding. Relative, named-zone, unzoned,
other legacy/invalid forms return NULL from the classifier and keep their original
SQL casts in the caller's session. They are not silently dropped or rewritten.

The embedded function bodies/settings/selected identity/volatility/privacy flags
are checked at readiness. Full replay refuses unowned names and changed owned
immutable bodies/settings instead of replacing a function behind stored keys.
Missing/invalid required indexes and public helper EXECUTE fail readiness.
Current source requires the exact001–047 ledger; read-only additive checkpoint
planning includes046. Full backups remain schema-bound; no older artifact is
relabelled. Current-schema coordinated restore remains NOT_RUN.

### Measured alternatives and full-query comparison

`native-prototype/` showed that generated native clocks could accelerate the
canonical path but required a heap rewrite. `expression-prototype/` kept the
heap size unchanged and all32 canonical fixture ordered results identical.
Ungated expression indexes alone made the10k future/staged examples slower
(approximately54–57/107–113ms); retain those failed candidates. The indexed
readiness probe removes that avoidable work. The prototypes deliberately did not
claim legacy compatibility; only the implemented query below includes that path.

`qualified/log-work-plans.json` retains48 actual prepared plans: six separate
10000-row workspaces, receipt/rule, custom/generic, and old SQL/current SQL. Both
variants use the same schema047 table, data, restricted runtime role and settings;
“schema046_oracle” means the exact old query, not an old binary admitted to047.
Fixtures have1024-byte repetitive padding and remain labelled synthetic metadata,
not admitted/indexed real events. Prior cohorts stay retained. Each row below is
one warm local EXPLAIN observation, **not p50/p95/p99 or enterprise throughput**.

| Workspace cohort | Plan | Old SQL ms | Current SQL ms | Old shared hits | Current hits |
| --- | --- | ---: | ---: | ---: | ---: |
|terminal|custom|2.475|0.123|4004|5|
|terminal|generic|7.861|0.088|4004|5|
|active_due|custom|22.942|0.667|4156|59|
|active_due|generic|22.118|0.673|4216|59|
|active_future|custom|8.929|0.086|4156|8|
|active_future|generic|7.277|0.087|4208|8|
|staged_fresh|custom|17.107|0.134|4160|8|
|staged_fresh|generic|14.023|0.091|4220|8|
|legacy_due|custom|16.967|18.546|4168|20183|
|legacy_due|generic|16.983|18.257|4212|20183|
|mixed_due|custom|21.851|4.068|4166|4062|
|mixed_due|generic|21.005|4.049|4218|4062|

All measured selections match the original complete JSON objects. Canonical due
work returns80 with59 shared hits in the10k case; zero-result future/staged paths
use8 hits. The mixed cohort contains20% legacy clocks. The all-legacy path remains
scan/sort-bound and shows modestly higher latency plus substantially more buffer
work. Preserve that adverse result: the compatibility path is not a general
capacity improvement. Session/transaction-dependent clocks cannot simply become
immutable keys without changing their meaning. Representative legacy share,
large/cold-cache behavior, write/WAL/IO amplification and sustained multi-worker
load remain qualification work.

The observed schema047 catalog has96 tables,622 columns,258 indexes and62
functions. Across60006 labelled receipt/rule rows the logged log heap/index sizes
are98402304/29417472 bytes. These are that fixture's sizes, not production growth
or capacity estimates. No full pipeline/store throughput is inferred from SELECT
plans. The separate80-item fault-backend SQL test verifies rollback, unlocked
external storage I/O, stable retry and final receipt accounting for its scope.

### Verification and source boundaries

Evidence root: `artifacts/verification/database-log-work-20261202/`.

| Artifact | Actual outcome |
| --- | --- |
| `functional/` |141 pass events, one explicit batch-lab opt-in skip, Go exit0; wrapper truthfully not fully passing because a required live case skipped. |
| `qualified/` |145 pass events, zero skips, one batch prerequisite failure before any work; Go exit1 preserved. Clock/selection/error/readiness/upgrade/plan cases pass;48 full implemented-query plans captured. |
| `batch-loopback/` |Only that unexecuted case rerun: actual restricted PG17/schema047 batch rollback/unlocked-backend test passes under private127.0.0.1 SCRAM/noc_acceptance_lab. Go exit0/zero skips; generated owner credential stays private; child DB/role census0/0; cluster stopped/removed. Existing strict binding guard unchanged. |
| `combined-qualification.json` |146 distinct pass events, no unresolved fail/skip across those matching source snapshots. Does not manufacture a monolithic exit0 for `qualified/`. |
| `regressions/` |Full backend `go vet ./...` and `go test ./... -count=1 -json -timeout=5m` exit0;3128 passes/112 skips,32 tested packages pass. Full-test elapsed130.182s. No external test DSN. |
| `current-compilation/` |The only later backend drift is schema/PostgreSQL evidence reporting inside the opt-in dashboard test that the full suite skipped. Exact patch retained; all production/database/executed-test sources agree. Current platform vet and compilation pass without rerunning completed tests. This is not installed dashboard acceptance or a whole-tree release claim. |

Clock tests compare260 clocks in three time zones and three DateStyles (2340),
including PostgreSQL fractional rounding and accepted24-hour/leap-second forms.
Selection compares the exact committed/schema046 SQL oracle across mixed formats,
NULL/infinity, offsets, session interpretation, boundary clocks and limits0/1/2/3/
7/80/81. Invalid SQLSTATE and missing-field outcomes match inside one transaction
using savepoints. Invalid foreign-workspace clocks remain invisible. Metadata
body/settings/volatility/public EXECUTE/index drift fail readiness; replay refuses
key-contract changes. Populated043–046 upgrades/replay preserve all original
columns across96 tables, with046's derived notification column checked separately
where it is newly introduced. Unowned function/index collisions roll back without
changing original rows, ledger, object definitions or leaking new function DDL.

047 is frozen under `frozen047/047_log_work_clock_indexes.sql`, SHA256
`0f6fed7ec2cfdf0ebcb3dd9a7a7185024f48cc7bb00424bf01fa4f6d3d46d520`.
Existing001–046 bytes remain unchanged. Future helper semantic changes need new
versioned functions/indexes and a qualified rebuild, not editing047. Primary
PostgreSQL17 volatility/index/generated-column references are retained in
`native-prototype/reference-sources.json`; the strict classifier is not a general
claim that timestamptz casts are immutable.

All owned clusters were stopped/removed. Initial fixture deletion refusal,
generator quoting failure, skips, binding refusal and unsuccessful prototypes
remain retained. No security or retention fence was weakened to pass a test.

### Changed files, migration and remaining work

- `logs_worker.go`, new `logs_work_query.go`: integrate bounded canonical/legacy
  SQL selection; leave memory fallback, receipts, claims and external writes intact.
- Migration047, `runtime_grants.sql`, `logs_work_readiness.go`, `database.go`,
  `dbschema/schema.go`: measured private expression keys, immutable-key admission,
  exact schema/recovery guards and046 additive planning support.
- New live clock/selection/plan tests, frozen046 SQL/grant fixtures and expanded
  historical upgrade tests: actual runtime oracle/error/tenant/rollback/replay
  evidence. No frontend/dependency/store/API contract change.
- ADR057, plan, this report and linked task/operations/recovery/capacity records:
  decisions, measurements, adverse results and qualification limits.

047 itself does not rewrite heap payloads, but ordinary index creation scans,
builds, emits WAL and takes locks in the existing migration transaction. Older
043–045 upgrade chains still include046's physical projection backfill. Before
live execution require a verified matching backup/originals/keys, sufficient
index/WAL/disk/replica reserve and measured lock/maintenance budgets plus explicit
approval. No online/concurrent-index protocol is qualified. Pre-commit failure
rolls back. After commit retain additive schema/use only demonstrated compatible
application code, or restore the verified pre-change installation into a new
isolated target. Do not reset the database, delete history or relabel old archives.

Next: measure workspace cursor wait/hold and pool acquisition/deadline/observability
behavior (DB-AUD-003/004), preserving UI commit watermarks and recovery fences.
Native-payload ownership/lifecycle, VM/VL failures/backpressure/freshness,
coordinated047 restore and broader capacity/production acceptance remain open.

## Frozen initial schema046 investigation

The following is the original plan-only record. Its labels/next action apply to
that historical boundary; the current047 outcome above supersedes them.

Date:2 December2026. Source revision `ee5e0c2c5fa25078df38faa1cf6651da5f398f91`
plus exact retained query/migration/grant hashes. The [plan](../plans/DATABASE-LOG-WORK-PLANS.md)
continues the database mandate after [paging/schema046](DATABASE_PAGING_BOUNDS.md).

Implementation: **IN_PROGRESS** for DB-AUD-005; actual-source measurement is
implemented, query/index correction **NOT_STARTED**. Verification: **PASSED**
for32 actual prepared query-plan observations/zero runner failures, not for a
performance fix. Qualification: **UNQUALIFIED** for enterprise capacity,
continuous ingestion, installed delivery, recovery and production. Blocker:
**NONE** for the next design/equivalence work. No operating data/service changed.

## Actual implementation and controlled evidence

`backend/internal/platform/logs_worker.go:Tx.logWork` returns bounded results,
but its queries cast JSON `due_at` and `created_at` to timestamptz. The023
`log_records_work` index stores due text. Receipt work uses an80-item batch:
half oldest eligible due work, the rest recent admission-clock work excluding
the first half. Staged records require30 seconds of age. Rules use a separate
one-item query. Changing those selection/fairness/eligibility contracts is not
an index optimization.

The retained runner extracts both SQL literals directly from current source;
it does not retype a simplified proxy query. Each prepared statement declares
UUID/text/text-array/integer/timestamptz parameters and runs through an actual
nonowner, NOSUPERUSER/NOBYPASSRLS runtime connection with current grants and
transaction-local workspace scope. The lab uses a new Unix-socket-only PG17
cluster and migrations001–046. No installed/production DSN is read.

Each synthetic cohort gets a separate workspace. Retained terminal and due
active sizes are100/1000/10000; additional10000-row cohorts contain only future
work or staged arrivals10 seconds old. Due fixtures include equivalent UTC and
+02:00 timestamps; padding is1024 repetitive bytes. One due rule exists in each
workspace. Prior cohort rows remain retained, so the shared table grows across
cases; counts below describe the selected workspace, not total table size.
The fixture is metadata for query plans, never an admitted or indexed real event.

Each cohort runs receipt and rule plans under forced custom and generic prepared
planning. These bracket planner choices; production auto-plan selection was not
benchmarked. `EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON)` records full plans, rows,
filters, scans, sorts, buffer hits and relation/index bytes. These are individual
warm local observations, **not p50/p95/p99 or sustained capacity**.

## Observed receipt execution time

| Workspace cohort | Rows | Custom-plan ms | Generic-plan ms |
| --- | ---: | ---: | ---: |
|terminal|100|0.170|0.218|
|terminal|1000|0.693|1.083|
|terminal|10000|5.035|10.437|
|active_due|100|0.547|0.586|
|active_due|1000|2.775|2.359|
|active_due|10000|25.988|27.215|
|active_future|10000|9.963|7.969|
|staged_fresh|10000|16.791|15.098|

At10000 due rows, both branches scan/sort the active cohort to select40 oldest
and40 recent rows:80 total,25.988/27.215ms and4152/4216 shared buffer hits for
custom/generic. The recent branch filters out the first40 but still reads the
remaining9960. Future-only work returns0 after scanning both10000-row cohorts;
fresh staged work also returns0 with roughly4180/4224 shared hits. Terminal-only
selection still scans despite zero matching receipt work; at10k it uses4446/
4234 shared hits. No physical read was reported in these warm receipt plans.

Rule observations remain small (approximately0.053–0.095ms in this fixture) and
return one row. That does not establish behavior with a large rule cohort or
expensive actual rule execution. Full `logCycle`, external indexing, rule fairness,
API ingestion and queue recovery were not timed by this SELECT-only lab.

The evidence **confirms scan/sort amplification under the tested runtime/RLS
queries**. It does not prove that a text-expression index can fix it or establish
the complete planner/security-barrier cause. Preserve the exact parameter and
RLS shape when testing candidates; owner/simplified query plans are insufficient.
Do not add an immutable timestamptz expression by assumption: casts can depend on
session/timezone interpretation, while JSON timestamps can contain offsets and
varying fraction lengths. Plain text ordering is not a safe instant substitute.

## Retained artifacts, failure and next action

Evidence: `artifacts/verification/database-log-work-20261202/plans-isolated-cohorts/`.
It retains the runner, exact SQL, source hashes,32 JSON plans, fixture commands,
full summary and cluster stop log. All query/migration/grant identities agree
before/after; exit0 and owned cluster stopped/removed. These are runtime SQL
observations, not application schema/role admission or ingestion qualification.

The first `plans/` attempt failed when fixture replacement tried to delete
retained rule metadata. The existing `fence_log_records` correctly refused it;
no trigger/RLS/security control was disabled. Its partial observations/failure
and clean owned shutdown remain retained. The revised cohort-isolated runner
keeps every earlier fixture intact instead of weakening the fence.

Next: design and measure the smallest query/index correction preserving SQL
instant semantics, invalid/legacy timestamp outcomes,30-second staged eligibility,
oldest/recent fairness, tenant scope and receipt/claim/current-authority fences.
Any native derived clock projection must retain JSON authority, reject unknown
schema collisions, account for physical backfill/WAL/locks and qualify upgrade/
replay and full worker failures. Any index must demonstrate actual runtime/RLS
use under both relevant prepared-plan shapes before adoption. No schema047,
clock rewrite, new queue/store or retention deletion has been implemented here.
The full six-phase database goal remains active.
