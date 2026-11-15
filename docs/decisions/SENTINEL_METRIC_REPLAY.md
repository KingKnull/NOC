# Bounded native metric replay — ADR-025

Accepted for implementation, 15 November 2026. Scope: existing native metric
queue delivery and accepted-source freshness under the full project goal.
This decision authorizes safe code/lab work, not production changes.

The current daemon retries one oldest metric until confirmed, with a single
backoff. A historical permanent or prolonged transient rejection can delay all
new observations. Historical replay also overwrites the agent's latest source
timestamp with an older observation even though receipt and capture are distinct.

Use two in-memory scheduling lanes over the same encrypted spool. Freeze its
next sequence before collectors start: lower sequences are startup backlog;
subsequent sequences are current-run admissions. Each lane keeps ascending exact
uint64 sequence order and retains its head on any unconfirmed send. Alternate
opportunities with at most eight historical attempts before a current-run
opportunity. Retry delay is independent per lane, starts at one second with
existing jitter and caps at60 seconds. Successful receipt resets only that lane.
Pace metric attempts at no more than16 per second without catch-up bursts;
retain existing shared byte pacing and request deadlines. No concurrency is
added, and certificate transition still quiesces delivery under its existing lock.

Both eligible lanes progress; an empty or backed-off lane yields its opportunity.
The current-run lane is a process-start admission classification, not a promise
that a source clock is current. Restart moves every retained original into the
new startup backlog and permits subsequent admissions their own opportunities.
No durable queue metadata is changed or synthesized. Whole-spool enumeration
continues to validate names/counts with bounded memory; the selected original
must authenticate before send. Unknown files or accounting/key corruption still
fail closed. Only an exact durable receipt removes the original.

Keep existing typed delivery independent of metric retry delay and keep its
existing typed backoff. The common HTTP client still bounds concurrent requests
and total bandwidth. Separate dispatch cannot create spare queue capacity: a
full spool rejects new samples through existing refusal accounting. Sustained
live arrival must fit its reserved service rate; workload qualification must
measure this, oldest retained age, new receipt latency and resource use.

On central sample admission, retain the maximum valid observed timestamp and its
corresponding accepted sample ID. Historical and exact-duplicate acceptance must
not replace this pair. Retain the maximum reported observation across heartbeat
and sample capture, with the existing clock bounds. Actual receipt/contact time
still records server activity. These are endpoint clock assertions, not device
truth, outage durations or independently verified health. Update console labels
and contracts for these existing fields; no new API shape/table is needed.

Strict FIFO for every record was simpler but permits head-of-line starvation.
A separate live spool would add keys/storage/migration and can split atomic
capacity accounting. Skipping or deleting rejected records would erase retained
evidence. Full parallel delivery would complicate renewal fences and bandwidth
without a demonstrated need. This bounded scheduler keeps the existing stores.

Compatibility/recovery: canonical records, sequence producer, key/cert history,
capacity metadata and receipt contracts stay unchanged. Previous agents can read
the spool but restore the prior FIFO scheduling limitation. Newest-source display
semantics apply prospectively; historical timestamps are not reconstructed from
an unbounded receipt scan. Preserve the existing backup/recovery boundaries.

Acceptance requires queue/race/retry/corruption/restart tests, actual mTLS
out-of-order/freshness and scope negatives, then an actual process/PostgreSQL/VM
extended-backlog pilot with explicit workload/resource limits and retained hashes.
Log/typed fairness, representative fleet resources, signed release/update and
coordinated actual key/store recovery remain separate unqualified gates.
