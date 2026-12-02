# DB-AUD-003/004 — workspace and pool admission/observability

Current result: [implemented correction and scoped evidence](../reports/DATABASE_POOL_OBSERVABILITY.md).
Baseline and after-change attribution, finite admission, fixed safe metrics,
actual deadlock/commit/cancellation/cleanup/authentication cases and broad
SQL/backend regressions are complete for this increment. Full deployment,
direct-operation deadlines, read-contract strategy, VM/VL/lifecycle/recovery/
capacity and the six-phase mandate remain active and unqualified. Original
plan below is retained; it is not a claim that all those later gates passed.

Date:2 December2026. Continue the full database mandate after the verified047
log-work correction. Do not change operating services, DSNs, credentials, pool
sizes, schema, UI commit-watermark serialization or recovery dispatch fences.

First capture actual private PG47 nonowner/RLS waits: a saturated one-connection
pool, same-workspace row-lock contention with two connections, independent
workspace progress, cancellation/reuse and transaction operation-clock lag.
Use pgx5.11 pool/query traces with fixed safe labels and explicit engine wait
observations; never retain SQL/args/DSNs/tokens as metric labels. Record driver
pool statistics and callback admission/elapsed data before changing production
code. These controlled holds are component correctness/attribution evidence,
not latency percentiles, load capacity or recommended fleet pool sizes.

Then add process-local bounded-cardinality pool/SQL/transaction phase metrics to
the existing protected metrics path, preserving driver hooks/resources and
unknown/memory distinctions. Define explicit configurable transaction-admission
budgets from observed boundaries; do not put a blanket timeout across external
I/O, long callbacks, streams, restore or recovery fences. Preserve caller
cancellation, rollback/release, original errors, current authority and ambiguous
commit semantics. Correct any reproduced stale operation-clock behavior at its
actual admission boundary, with direct regressions.

Qualify authentication/redaction/bounded labels, race-safe metrics, successful/
failed/canceled/held/ambiguous transactions, pool cleanup/reuse and cross-workspace
state. Run current actual SQL/race and appropriate regression checks; distinguish
measured defaults from enterprise tuning. Record deliberate remaining per-operation
statement/transaction/DSN/deployment budget and direct-pool-path work rather than
claiming all database deadlines are solved by one wrapper. The six-phase
objective, VM/VL, lifecycle/native payload and coordinated047 recovery remain active.
