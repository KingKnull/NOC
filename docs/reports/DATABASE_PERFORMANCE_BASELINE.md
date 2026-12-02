# Database performance baseline — source inventory, measurements pending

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
