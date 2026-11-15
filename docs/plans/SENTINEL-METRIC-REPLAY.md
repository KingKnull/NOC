# SEN-REPLAY-001 — bounded native metric replay and fresh progress

15 November 2026. Continue TEL-003/TEL-020 and the entire ENG-002 objective after
the bounded metric-capacity pilot. [ADR-025](../decisions/SENTINEL_METRIC_REPLAY.md)
defines the scheduling and freshness semantics before implementation.

1. Classify pending metric sequences below the daemon startup frontier as retained
   backlog, and subsequently admitted sequences as the current-run lane. Retain
   FIFO within each lane, immutable producer/event/sequence/canonical bytes and
   explicit matching durable-receipt deletion. Never discard a failed head.
2. Give both lanes bounded opportunities: at most eight historical attempts
   before a current-run opportunity, independent jittered exponential retry
   delays capped at60 seconds and at most16 metric attempts per second. Preserve
   the client's shared bandwidth/deadline, current identity and renewal pause.
   Empty/backed-off lanes do not prevent the other lane from making progress.
3. Preserve independent typed delivery, configuration and heartbeat progress;
   stop on local queue/acknowledgment integrity failure. No parallel transport,
   new queue/storage format, remotely executable controls or database migration.
4. Accept out-of-order source observations without regressing the newest accepted
   source timestamp/ID or newest reported observation clock. Keep receipt/contact
   time separate and describe the existing console fields accurately.
5. Verify meaningful queue/race scenarios: ongoing new arrivals, old-head failure,
   retry budgets, exact originals, invalid receipts, restart and integer precision.
   Then run a bounded actual native-process/mTLS/non-owner PostgreSQL/actual VM
   offline-and-replay lab with retained workload, measured service/arrival rates,
   fresh receipt latency, original/hash identity, restart and resource observations.
   Qualification applies only to the declared workload and sources.
6. Retain source/results/failures and update existing task/status/build/runbook.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the
[report](../reports/SENTINEL-METRIC-REPLAY.md)'s frozen scoped checks and two
bounded installed cases. Qualification: `PILOT_VALIDATED` for those cases only.
Blocker: `NONE` for safe implementation. Signed releases, complete
fleet/estate resources, log/typed fairness/accounting and coordinated actual
store/key recovery remain required elsewhere in the full platform plan.

The current-run lane denotes sequence admission after startup, not proof of
source-time freshness. Live arrival rate must fit its reserved service and total
queue capacity. A full queue can still reject new observations with the existing
durable lower-bound accounting. Availability/restore and total source-loss claims
are outside this scheduler. Preserved failing heads still require operator review.
