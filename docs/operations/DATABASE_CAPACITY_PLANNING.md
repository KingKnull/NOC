# Database capacity planning — measurement contract

2 December 2026 [measured paging continuation](../reports/DATABASE_PAGING_BOUNDS.md):
controlled idle dispatcher at100/1000/10000 terminal rows has retained21-sample
latency/allocation/CPU/returned-row evidence. At10k, p50 changes428.189406→0.788461ms
and mean allocated bytes205465397→40513. These are synthetic local component
results; active/retry/lease mix, sustained concurrency, physical IO/WAL/growth,
workspace lock duration and enterprise fleet capacity remain unqualified.

Date:2 December2026. **Capacity results: NOT_RUN. Production qualification:
UNQUALIFIED.** This plan records the missing evidence and required measurements;
it does not describe implemented storage-growth dashboards or measured limits.
See [baseline findings](../reports/DATABASE_AUDIT.md) and
[performance baseline](../reports/DATABASE_PERFORMANCE_BASELINE.md).

## Workload declaration before sizing

Record hardware/OS/filesystem, CPU/RAM/IO limits, PostgreSQL/VM/VL versions and
flags, all API/worker replicas and pool settings, concurrent workspaces, asset/
interface cardinality, update intervals, event/sample/byte rates, label counts,
log line/record sizes, query windows/concurrency, evidence/hold ratios, burst
shape, outage length, retention and backup frequency/custody. Include skew: a
single busy workspace encounters deliberate cursor serialization. Fixtures
must be labelled and kept in a fresh disposable environment.

| Category | Measure separately | Current implementation/evidence |
| --- | --- | --- |
| PG | Database/table/TOAST/index bytes; tuples and churn; WAL, vacuum, bloat, locks/waits; query/pool latency | Catalog definitions captured; actual growth/load NOT_RUN |
| VM | Samples/s, series cardinality/churn, bytes/day, read/write latency/errors, retention/dedup effect | Existing adapter bounds/admission; current load/growth NOT_RUN |
| VL | Accepted/indexed lines and bytes/s, search latency, partitions/index/storage growth, retries/lag | Bounded index/search and journal counters exist; capacity NOT_RUN |
| Encrypted originals | Bytes/events/day, retained and preserved cohorts, quota pressure, key/backup overhead | Existing quotas/startup validation; measured estate growth NOT_RUN |
| Native/forwarder queues | Depth/oldest age/disk, rejected/backpressured events and post-outage drain | Producer contracts differ; host input absence is distinct from queue pressure |
| Backup/evidence | Capture size/duration, retained copies, restore IO, recovery-key/custody overhead | Historical bounded pilots; current-schema capacity NOT_RUN |

Estimate each store from measured retained bytes per accepted unit and measured
rate, not one universal compression factor. Include index/TOAST/WAL/temporary
work and backup/free-space headroom. A PG metadata table can still dominate
capacity if a per-event receipt or retained payload has no lifecycle. Do not
assume VM/VL retention removes PG work history or encrypted originals.

## Required observability and thresholds

Use existing metrics/health APIs first. Add configurable warning/critical
thresholds for disk utilization, projected time to full, queue age, failed
projection/retry backlog, connection saturation/acquisition wait, query p95/p99,
transaction/lock wait, WAL growth, retention lag and backup/restore freshness.
No numeric default is qualified by this audit. Choose thresholds against
measured drain/restore time and operating response time; keep unknown/missing/
stale distinct from zero/healthy. Set alert ownership and runbooks per store.

## Benchmark matrix

1. Increasing retained entity/receipt/notification sizes, including mostly
   terminal rows and skewed workspaces; concurrent dashboards, filtered lists,
   inventory mutation, alert creation, incident association and pager claims.
2. Pool saturation and cancellation under locks: report throughput, acquisition
   wait, transaction wait/hold, p50/p95/p99, error rate, goroutines/heap/CPU/IO,
   connection count and bounded cleanup.
3. Telegraf/approved metric ingestion, real VM query concurrency, stable and
   high-churn labels, missing/stale/zero responses and failed/ambiguous writes.
4. Real VL ingestion/search under bursts, delayed indexing, query cancellation,
   capped lines/results, original-journal pressure and backend outage/recovery.
5. Retention/compaction with active and pending-release holds while normal
   reads/writes continue; no evidence loss and bounded retained growth.
6. Current-schema coordinated PG/VM/VL/original/key recovery with reconciled
   identity/holds/authority; measure achieved RPO/RTO and refuse normal release
   until existing quarantine/current-authority proofs succeed.

Before/after comparisons must use the same frozen source, data seed, hardware,
store configuration and workload. Retain queries/plans/raw runs and failures;
repeat meaningful measurements rather than reporting the best run. Source
unit/component durations are never a substitute for load results.

The immediate next measured slice is the SQL pager at rising retained notice
counts and the log-worker JSON due-time plan. Index additions and read-lock
refactoring require those observations and regression coverage first.
