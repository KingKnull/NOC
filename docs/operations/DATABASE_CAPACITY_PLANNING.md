# Database capacity planning — measurement contract

Current [native original observations](../reports/DATABASE_NATIVE_CAPACITY.md)
reuse existing complete metadata scans/confirmed append for historical metrics;
scraping copies fixed memory and never controls admission. At10000 encrypted
fixture files, baseline complete scan median31.630184ms; current scan37.530404ms
under concurrent qualification. These are different-load warm point samples,
not an admission improvement. Copied observations average about175–195ns/read
under race over10000 copies at each size, with zero getter heap allocations.
This is not a live measurement or throughput figure. Current time/age/unknown
semantics and actual native-SQL-HTTPS checks pass; directory-size admission
cost, live filesystem/content health, reviewed reclamation and sustained/fleet
storage/IO/WAL/CPU/recovery capacity remain unqualified.

Current [flow storage continuation](../reports/DATABASE_FLOW_STORAGE.md): actual
restricted SQL/HTTP100/1000/4999 records occupy262144/1892352/9322496 physical
bytes including indexes/TOAST. Concurrent application admission stops at5000,
duplicates remain stable at capacity and a25-hour fixture clock advance does
not reclaim rows. Fifty race-build batches are point workload observations,
not fleet throughput or sizing. A separate actual Telegraf1.40.3 loopback IPFIX
pilot passes3 exact records/outage/restart/site controls, with numeric storage
explicitly a test double. Native capacity visibility, reviewed reclamation,
native422 behavior and full resource/retention/recovery envelope remain open.

2 December2026 [native SQL/original footprint observations](../reports/DATABASE_PAYLOAD_LIFECYCLE.md)
retain actual mTLS/PG47 metric/software/FIM cohorts. A226692-byte2040-package
original is encrypted in the existing journal;5 software receipt rows have5565
JSON-text bytes and5 snapshot metadata rows5946 bytes in that scenario. Full
journal totals include other native metrics/typed/orphan cohorts; they are not
per-event ratios. Physical table/index/TOAST and stored-JSON bytes are retained
separately. No growth/day, flow workload, saturation or fleet sizing is qualified.
Current native/typed/flow caps stop new admission and do not reclaim old data;
reviewed lifecycle and bounded quota observation remain prerequisites.

2 December2026 [workspace/pool attribution](../reports/DATABASE_POOL_OBSERVABILITY.md)
now separates controlled acquisition and engine-lock waits, exports pool/SQL/
workspace phase metrics and corrects operation clocks sampled before admission.
With synthetic120ms holds, callback clock lag changes122.114→0.003647ms for a
saturated one-connection pool and122.751→0.008957ms for same-workspace admission.
The waits remain; these are correctness/attribution point observations, not
latency percentiles, throughput or larger-pool sizing evidence. Two finite5s
setup defaults are untuned; callbacks/COMMIT retain caller contexts. Current
SQL/race and full backend checks pass their stated scopes; connection envelope,
sustained/multi-instance contention, direct-operation deadlines and actual
server/storage growth measurement remain open.

Current047 [log-worker measurements](../reports/DATABASE_LOG_WORK_PLANS.md) retain48
paired actual prepared plans over10000-row terminal/due/future/staged/legacy/mixed
cohorts. Canonical due22.942→0.667ms/4156→59 shared hits (custom plan) is one warm
synthetic SELECT observation. Legacy-only cost/buffers worsen; no universal load
improvement.146 scoped SQL/race passes and full backend unit scope do not qualify
cold-cache/sustained/multi-instance capacity, write/WAL/IO growth, pool/lock budgets
or coordinated047 recovery. Workspace/pool component observations above supersede
the earlier unmeasured wait/clock slice; fleet occupancy work remains open.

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
