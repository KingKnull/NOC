# Database performance baseline and measured continuations

## Native capacity observation cost — 2 December2026

[Current implementation/evidence](DATABASE_NATIVE_CAPACITY.md) preserves complete
authoritative admission scans and exports fixed-memory historical observations.
Five warm baseline scans at1/1000/10000 encrypted opaque-fixture files have
median0.030629/3.140603/31.630184ms. Current scans under concurrent qualification
have median0.025478/4.166680/37.530404ms. There is no admission speedup claim.
Copied observations average174.999/194.905/176.727ns per read across10000 copies,
with zero getter heap allocations. A memory copy is not a live scan; no stale
point is represented as fresh and no enterprise sizing is inferred.

Baseline/current scan,15 functional race cases including actual child-only
EFBIG, three native/mTLS/non-owner SQL/protected HTTPS cases and full backend
vet/tests/build pass their scopes. Current749 inputs agree; full suite3140
passes/127 explicit skips. Actual optional VM projection remains NOT_RUN; live
shared storage/crypto health, synchronous IO deadlines, retention/recovery and
sustained capacity are separate gates.

## Populated flow footprint and failure bounds — 2 December2026

[Current source/evidence](DATABASE_FLOW_STORAGE.md) measures100/1000/4999
retained normalized SQL flows:262144/1892352/9322496 physical relation bytes,
including indexes/TOAST. JSON-text bytes100592/1006893/5037885 remain separate
from physical usage. Fifty bounded HTTP batches under race have median0.304442s,
nearest-rank p95 of0.530763s and maximum0.553403s. This is one warm synthetic
run, not non-race throughput, an optimization comparison or enterprise sizing.

Actual SQL/HTTP proves one204/one422 at the concurrent5000-record boundary,
unchanged exact duplicates at capacity, atomic malformed/conflict rollback,
unscoped RLS denial and no age-only reclamation. Fixed SQL disclosure/status
defects are independently reproduced before correction. Ten current race cases
pass with one native-pilot skip, then that installed Telegraf1.40.3 pilot passes
separately with3 exact records. Full backend vet/tests/build exit0,3133 passes/
127 explicit skips,745 agreeing source inputs. Native/flow reviewed retention,
native422/backpressure, storage/WAL/IO growth and sustained capacity remain open.

## Workspace and pool admission — schema047, 2 December2026

[DB-AUD-003/004](DATABASE_POOL_OBSERVABILITY.md) reproduces operation clocks
spent before callback admission. Controlled120ms pool/cursor holds on actual
restricted PG17 produce baseline122.114278/122.750786ms callback clock lag;
sampling after admission changes this to0.003647/0.008957ms. The same waits remain,
independent workspaces still progress and cancellation/reuse fences hold. These
are synthetic point correctness/attribution observations, not throughput or
p50/p95/p99. Do not infer a larger pool or removal of workspace serialization.

Current25 focused race cases,306 SQL/race regressions and one dedicated batch
rollback race case pass with no test-level skips/failures. Full backend vet,
3133 unit/component pass events (124 declared skips) and worker build exit0;
744 current source/module/SQL/JSON identities agree across the four scopes.
The original functional wrapper's no-test-package classification failure and
other orchestration limits remain preserved in the report. The new5s+5s setup
defaults are finite, untuned and separate from caller callback/COMMIT deadlines.
Full connection-envelope/load/growth/coordinated recovery qualification stays open.

## Measured log-work correction — schema047, 2 December 2026

[Current DB-AUD-005](DATABASE_LOG_WORK_PLANS.md) retains48 implemented-query/
original-query prepared plans and exact result equivalence across six10000-row
cohorts, custom/generic plans and receipt/rule paths.10k canonical due custom-plan
22.942→0.667ms/4156→59 shared hits; future8.929→0.086ms; staged-fresh17.107→0.134ms.
These are warm synthetic point EXPLAIN observations, not p50/p95/p99 or enterprise
capacity. All-legacy16.967→18.546ms with greater buffer work is adverse evidence.
No whole-pipeline, cold-cache or index write/WAL capacity claim.

146 distinct actual SQL/race events across matched scopes,2340 clock comparisons,
043–046 upgrade/replay and full backend vet/unit commands pass (3128 unit/component
pass events/112 declared skips). Later evidence-only source drift in the skipped
installed-dashboard test is separately compiled/vetted; no whole-tree release
claim. Detailed failures/prerequisites/source hashes stay retained. Current047
restore/lock/pool/IO/growth and sustained multi-store qualification remain open.

## Measured paging continuation — 2 December 2026

[DB-AUD-002/schema046](DATABASE_PAGING_BOUNDS.md) retains the controlled actual-PG
before/after evidence and runtime/RLS plans. One recovered alert plus terminal
acknowledged history,1024-byte repetitive padding,21 samples per size:

| History rows | Before p50 ms | After p50 ms | Before mean allocated bytes | After bytes |
| ---: | ---: | ---: | ---: | ---: |
|100|4.456895|0.700697|2087061|40480|
|1000|44.543991|0.750390|20555679|40608|
|10000|428.189406|0.788461|205465397|40513|

These are coarse synthetic component measurements, not enterprise capacity.
Current-source181-event SQL/race scope and full vet pass. Current full-backend
attempt is interrupted/PARTIAL, not a pass. Active/sustained load, IO/WAL/growth,
workspace transaction occupancy and coordinated046 restore remain unqualified.

The [initial DB-AUD-005 investigation](DATABASE_LOG_WORK_PLANS.md#frozen-initial-schema046-investigation)
captured32 exact-source prepared plans and verified the two-cohort scan/sort.
That initial finding is historical; the implemented047 comparison above supersedes
its plan-only next action. The point-observation limits remain.

## Frozen Phase1 source inventory — schema043

The original NOT_RUN ledger below applies to the saved Phase1 boundary. Later
measured slices above supersede only their specific entries; all other capacity,
backend failure and restore requirements remain open.

Date:2 December2026. Source revision and correctness evidence are in
[DATABASE_AUDIT](DATABASE_AUDIT.md). **Performance benchmark status: NOT_RUN.**
No p50/p95/p99, supported device count, ingestion throughput, production RPO/RTO,
resource envelope or performance improvement is claimed.

| Actual source path / function | SQL behavior and bound | Assessment / next measurement |
| --- | --- | --- |
| `store.go:Store.With` | Workspace cursor FOR UPDATE before all callbacks | Measure same-workspace wait/hold under dashboard/write/worker load; preserve commit watermark |
| `store.go:Tx.Page` | Default50/max200, cursor predicates in SQL | Check filters/ordering/index plans at representative retained size and skew |
| `store.go:Tx.All` / `paging.go:DispatchOne` | All retained workspace notifications then Go sort inside locked transaction | Confirmed unbounded SQL production path; bounded selection is a correctness/reliability target |
| `summary.go:SummaryCounts` | SQL aggregates on SQL branch | Its All calls are memory fallbacks; do not report them as production full-fetch defects |
| `discovery.go:discoveryRows` | Workspace predicate and LIMIT5001; insertion budgets under workspace transaction | Bounded memory but can still hold serialization lock; actual plans/load pending |
| `logs_worker.go:logWork` / migration023 | JSON due_at cast to timestamptz; text index on due_at | Potential expression/order mismatch, EXPLAIN/ANALYZE NOT_RUN |
| `sentinel_projection.go:sentinelPending` | State/lease/retry predicates, received ordering, LIMIT argument | Check JSON casts/partial index usefulness and retained terminal-row growth |
| `telemetry_store.go`, `telemetry_query.go` | VM query_range;10s timeout;2MiB response; max256 series plus shape/point limits | Measure real backend load/cardinality/errors; PG indexes cannot fix VM query cost |
| `logintel/victorialogs.go` | Scoped LogsQL,10s timeout,16MiB response,512KiB line,100 default/max200 search rows; explicit windows up to31d | Real query concurrency/paging/index-delay/retention tests remain open |
| Catalog FK child-index query |80 prefix-index candidates | Triage parent operations, table sizes and actual plans; not80 mandatory indexes |

A textual census of `t.All` calls overstates SQL problems: several methods have
separate SQL aggregate/query branches and use All only for memory tests.
Call-path evidence is required before assigning a production defect.

The retained correctness run passed migrations001–043/replay and core RLS/pgx
pool tests. Overall Go invocation12.915s and package0.999s are **test durations**,
not transaction latency, capacity or cross-store benchmark results.

## Controlled query-plan protocol

Use a new disposable cluster and labelled deterministic data at multiple sizes.
Do not reuse production DSNs. Reproduce the exact parameter types, workspace
context, runtime role, indexes and planner statistics; ANALYZE the fixture.
Capture `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` for safe reads or explicitly
rolled-back fixture mutations. Retain plan rows, estimates/actuals, buffers,
sort spill, lock timing, query identity and source/config/data hashes. Compare
same fixtures before/after any change. Avoid production-expensive EXPLAIN calls.

For pager selection, vary pending/due/leased/terminal ratios and expired leases;
assert identical priority/authorization/idempotency semantics before timing.
For log work, include staged-age fences, mixed states and due timestamp formats;
text timestamp order and typed instant order must not be assumed equivalent.
An expression index involving timestamptz conversion needs PostgreSQL immutability
and timezone analysis; do not blindly create it to match a source string.

## Result ledger

| Requirement | Result |
| --- | --- |
| PG concurrent reads/writes, dashboards, inventory, alerts/incidents | NOT_RUN as load benchmarks |
| PG pool exhaustion/acquisition latency and long-lock recovery | NOT_RUN as capacity; core pooled correctness checks PASSED separately |
| SQL pager retained-volume and log-worker EXPLAIN slices | NOT_RUN |
| VM actual ingestion/query/cardinality/outage benchmark | NOT_RUN |
| VL actual ingestion/search/cancellation/backpressure benchmark | NOT_RUN |
| Retention growth and backup size/duration benchmark | NOT_RUN |
| Current-schema coordinated restore / measured RPO/RTO | NOT_RUN; older pilots retain their separate scope |

The [capacity measurement contract](../operations/DATABASE_CAPACITY_PLANNING.md)
sets workload, resource, percentile, error and growth evidence requirements.
The full audit must execute appropriate measurements or retain exact environment
prerequisites; publishing this ledger does not close the remaining phases.
