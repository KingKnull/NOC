# Sentinel bounded fair log delivery — 16 November 2026

SEN-DRAIN-035 continues the authorized finish-Sentinel goal. One agent. This
increment fixes input starvation and measures a full 10,000-event queue with
continuous arrivals across the selected 22-file/one-journal profile shape.
Full Sentinel remains IN_PROGRESS/PARTIAL/UNQUALIFIED.

## Cause and scope

Both log transports select eight records from a full-map copy sorted by input,
generation and offset. A permanently rejected early input can occupy every slot;
a continuously replenished early input delays later inputs. Baseline component
tests must demonstrate this failure. Read-only operating observation live001
retains process continuity and 540 captures/535 ACKs near queue capacity; derive
rates from actual clocks, not the nominal 60-second label. Do not change that
endpoint's profile, archive prefix, keys, original queue or process.

Add a separate bounded fair selector for delivery, leaving legacy ordered Pending
and startup/recovery ordering intact. Rotate between input IDs; preserve generation/
offset ordering within each input, rejected originals and item-specific ACKs.
Select only bounded head candidates rather than copying/sorting all metadata.
No durable schema, database, original/checkpoint/receipt, identity or API change.
The volatile scheduling cursor can reset on restart; it is not a durable FIFO,
per-generation poison bypass, source admission fairness or fleet SLA.

## Verification and acceptance

Component tests cover >8 inputs, blocked input retention, successive attempt
coverage, hot replenishment, per-generation order, reopen identity/checkpoint
invariance, empty/invalid bounds and authenticated corruption refusal. Benchmark
10,000 metadata entries separately from fsync/decrypt/network delivery.

Installed lab: frozen actual native executable, normal mTLS enrollment/independent
approval, restricted non-owner PostgreSQL/current schema and actual VictoriaLogs.
Use private disposable container namespace for an explicitly synthetic trusted
ELF journal-output helper: no host journal writes, no claims of actual journald
permissions/vacuum/service qualification. Retain all generated labelled originals;
22 file inputs plus one journal-shaped input, including apt multiline and a
synthetic archive-prefix fence. Shape is representative, not the operating bytes
or the actual 413225164-byte ClickHouse archive fence.

Fill exactly 10,000 durable records during outage; retain ambiguous committed
replies, SIGKILL/reopen/restart and original identities. Produce arrivals during
online backlog drain at a declared bounded rate with per-input counts/clocks.
Measure actual persisted receipts, source capture, queue progression, process
CPU/RSS and per-input attempt/acceptance progression. Keep one early input rejected
for a bounded phase while others progress, then restore real receiver acceptance
without deleting originals. Stop the producer after the sustained phase and
verify every finite generated original/receipt/provenance/index identity. Page
receipt census and index in existing bounded batches. Assert runtime SQL role
and workspace/site denials. Failed attempts, exclusions and cleanup are evidence.

## Failure/recovery and limits

No migration or dependency; downgrade restores old scheduling over unchanged
originals. Corrupt selected records fail preserved. Restart resets only the
scheduler cursor, never capture checkpoints or ACK authority. No production or
operating endpoint operation. The single-host synthetic workload proves its
declared phase only: actual journal estate, multi-source admission guarantees,
representative byte rates, long outages/fleet and production qualification remain
open. Record plan, decision, source hashes, commands/results and next action in
existing task/status/build/runbooks before handoff.

## Measured wait-envelope revision

Preliminary installed001 exceeded its eight-minute post-arrival wait with more
than6,000 records in the latest persisted queue report; it remains FAILED.
Installed002 is independently retained. Both overlapped on the loaded development
host. The final runner allows a bounded20-minute post-arrival integrity census
wait (35-minute total scenario/37-minute Go limit), keeping exactly the same
15,640 originals,23 inputs,180-second arrivals,64KiB/s bandwidth and durability.
This allows complete integrity/fairness measurement; it does not turn the failed
eight-minute drain envelope into a capacity pass. Retain intermediate phase data
and actual receiver request timings, and execute the final case without another
owned full-profile lab running. No operating endpoint changes.

## Retained dataset continuation — 16 November2026

Installed003 completed capture/drain in930.300 seconds and reached the complete
original/receipt census before indexing, then FAILED its35-minute total deadline
during indexing. It remains FAILED. Two read-only pg_dump snapshots pin the actual
owned SQL dataset before cleanup; `index-before-cleanup.dump` SHA256
`c54b8aa71cc0045aa72b9648f96375cd0a00816335dca9cd3714189eaf5ccc7f`
(correct complete identity is in `index-backup-record.json`) and retained originals/
byte-safe reference/VL storage permit independent verification. Native/PG/VL and
container children stopped; original endpoint untouched.

The separate `run-sentinel-retained-index.py --source-lab` runner restores the
actual final SQL snapshot into a new private PostgreSQL17 cluster, recreates the
same restricted role with a new disposable password, retains installer ownership
and original ACLs, and runs frozen003 backend code plus the added retained-index
case. It rereads all15,640 originals/receipts/provenance/current authority, compares
the byte-safe reference/per-input680 counts, reconciles existing index states with
a restarted actual VL over retained storage, verifies every index identity and
workspace/site denial, and rechecks non-owner/no-bypass runtime privileges. It
retains the restored SQL cluster after stopping it. This verifies that actual
retained dataset only; it does not promote native003, inject fresh originals,
qualify a production restore or close the failed capacity envelopes. No product
schema/endpoint/dependency or operating endpoint change.
