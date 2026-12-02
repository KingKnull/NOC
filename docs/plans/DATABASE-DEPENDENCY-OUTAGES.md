# Actual dependency-process outage/recovery — 2 December 2026

Continue Phase4 after the [standalone native-store cohorts](../reports/DATABASE_NATIVE_STORES.md).
Do not repeat those completed stages or rebuild unchanged producers. Start with
the existing native-library/SQL/original/VM fixture and add a separately opted-in
process-outage mode, preserving the default fixture behavior and product code.

1. Use new private PostgreSQL17/current047 and authenticated VM1.154.0 processes.
   Validate endpoints and bind all paths/credentials to that disposable run.
2. After original/SQL acceptance but before projection, coordinate only through
   a private test barrier directory. The parent runner stops its own real VM
   process, requires exit0 and a closed port, then signals the test.
3. Run the actual worker. Require retained exact original, `retry_pending`,
   unchanged offset0, released claim and visible pending agent state. An immediate
   second pass must honor the persisted retry deadline without another claim.
4. Restart the same owned VM origin/data directory with authentication retained.
   Wait for the actual stored retry time; do not reset a lease/checkpoint, change
   the application clock, shorten backoff or weaken store defaults. Require real
   projection/indexed offset1/query and retained-original revocation assertions.
5. Preserve failure/source evidence, both VM process identities/exit codes,
   stopped-port proof, SQL role/database cleanup and bounded query results. Keep
   client-library fixture data distinct from standalone host observations.
6. Then widen VL-process failure, timeout/cancellation/current-authority and
   capacity/freshness scopes before lifecycle/IO/deployment and coordinated047
   SQL/original/key/VM/VL recovery/capacity. No operating service or migration.

Current [actual VM result](../reports/DATABASE_DEPENDENCY_OUTAGES.md): one new
race case `PASSED`, zero skips/failures. Owned real VM stops with exit0/closed
port, worker retains original/retry_pending/offset0/released claim/agent pending
state, immediate pass claims0, actual stored30s deadline is honored, and new
authenticated VM PID allows indexed offset1/query with original retained after
revocation. Both VM and PG shutdown exit0, DB/role census0/0, no owned process
group and temporary directory removed. Only opt-in fixture changed; product
inputs unchanged and old successful stages not repeated. Full mandate remains
IN_PROGRESS/PARTIAL/UNQUALIFIED; next actual VL-process outage and wider matrix.

VL continuation uses a separately opted-in mode of the existing actual native
file-log fixture. Give its already-owned VL child explicit idempotent lifecycle
control; stop it before indexing accepted originals, verify a closed listener/
unavailable health, accepted+unconfirmed SQL retry state, released claims, zero
indexed progress and byte-equivalent originals. Restart only that child on the
same private data/origin with authentication retained, honor the actual stored
due time, and run the existing scoped exact index/query assertions. Do not edit
application clocks/backoff/leases or repeat earlier passed scenarios.

VL result: one new actual race case `PASSED`, zero skips/failures. Both owned VL
processes stop cleanly with a closed listener/unavailable health during outage;
two exact originals/accepted+unconfirmed receipts and released claims persist,
indexed progress remains0, failure count rises2, immediate pass honors due time.
After restart/auth401 check and the actual stored deadline, both masked/scoped
events are queryable. New cohort DB/role census0/0, PG exit0, no process group and
directory removed. Only opt-in log fixture differs from the preceding751 inputs;
product inputs unchanged, prior successful stages not repeated. Pre-existing
store-data/backup recovery, wider failure/freshness/backpressure, reviewed lifecycle/
IO/deployment/current047 coordinated recovery and enterprise capacity stay open.

## Bounded cancellation and authority review — 2 December 2026

Source review of `sentinel_projection.go`, `logs_worker_receipts.go`,
`telemetry_store.go`, `victorialogs.go`, and the related reliability tests found
these current boundaries:

- Native metric projection reserves a two-minute SQL lease before external I/O.
  The store request has a ten-second child deadline. If the parent is canceled,
  the request can have an ambiguous outcome and the subsequent SQL result write
  uses the canceled parent context; the claim can therefore remain until lease
  expiry. The stable original and unchanged projection offset allow replay. This
  avoids claiming a failed write as indexed, but delays retry and may repeat a
  write whose first response was lost.
- After a successful metric write, the worker rechecks receipt generation,
  lease, current agent/certificate authority and approved configuration before
  advancing the offset. If that fence fails, it does not publish indexed
  progress; the metric store may already contain the sample. A later retry is
  consequently at-least-once.
- Log indexing similarly commits accepted custody before store I/O and checks
  native source authority again afterward. If that authority changed during the
  write, the receipt is quarantined; a write already accepted by VictoriaLogs
  cannot be rolled back by that SQL outcome.
- Native projection timestamps retain the producer's observed time. The reviewed
  path does not establish an age/freshness SLO. SQL admission is reserved before
  VM I/O, while failed admission leaves the offset unchanged and produces a
  retry state; existing component tests do not qualify sustained external-store
  backpressure.

Existing `logs_worker_reliability_test.go` covers cancellation, expired and
superseded claims with the in-memory backend. The VM/VL process cohorts exercise
real clean process outages and retry deadlines, but neither cancels the worker
while an actual store request is in flight or changes authority at that point.
These are review findings, not actual-store verification.

Next bounded case: use the owned authenticated PG17/current047 and VM1.154.0
fixture to block a real accepted write at a private test barrier, cancel the
worker context, and verify no false indexed offset, exact original retention,
claim expiry/recovery and duplicate-safe stable identity. A separate authority
case should revoke current authority while a write is blocked and confirm the
post-write fence preserves SQL authority state without claiming rollback of any
external sample. Record the actual write/query result independently from SQL
receipt state. Preserve defaults, store authentication, lease/backoff and
current-schema recovery fences.
