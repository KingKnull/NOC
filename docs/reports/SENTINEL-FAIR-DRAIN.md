# Sentinel fair input delivery — 16 November 2026

SEN-DRAIN-035 continues the active finish-Sentinel goal. The full product remains
IN_PROGRESS/PARTIAL/UNQUALIFIED. [Plan](../plans/SENTINEL-FAIR-DRAIN.md) and
[ADR-035](../decisions/SENTINEL_FAIR_LOG_DELIVERY.md) define the bounded increment.

## Source finding and implementation

Both native and standalone log transports previously selected eight records by
copying/sorting the entire metadata map, ordered lexically by input/generation/
offset. An actual component rejection scenario attempted only one of 23 inputs
in three delivery selections while retaining eight rejected early originals.
The failure is retained in `starvation-baseline-002.log`; baseline001 instead
failed before compilation because the canonical scratch directory did not exist.

Delivery now uses `Store.PendingFair`: bounded heads per pending input and a
volatile round-robin attempt cursor. The collector still authenticates/decrypts
selected originals and removes only individually confirmed receipts. Legacy
ordered `Pending`, startup/recovery, source checkpoints, encrypted originals,
accounting, authentication and API/database formats are unchanged. The cursor
resets on reopen; this is input-attempt fairness, not global FIFO, source admission
fairness, poison disposition, fleet or elapsed-time service guarantees.

`selection-003.log` passes blocked-input coverage, hot replenishment, lexical
generation/offset ordering, unchanged original/checkpoint reopen and corruption
refusal. Two prior selection attempts retain a duplicate-generation fixture
defect and a nonexistent default-config helper compile error. The installed test
was explicitly skipped in selection003; that command is component evidence only.

On AMD Ryzen9 7945HX, Go1.26.10/GOMAXPROCS2, metadata-only 10,000-entry selection:

| Selector | Time/batch | Bytes allocated/batch | Allocations |
| --- | ---: | ---: | ---: |
| Previous ordered | 7.220111 ms | 18,055,241 | 23 |
| Fair bounded heads | 0.868398 ms | 76,296 | 30 |

This benchmark excludes original decrypt/read/fsync and HTTP/SQL/index work; it
does not establish endpoint throughput or overall capacity.

## Read-only operating baseline

[live-derived001](../../artifacts/verification/sentinel-drain-20261116/live-derived-001.json)
pins the unmodified live001 observation. Thirteen samples span60.253741 seconds;
health clocks span60.00005 seconds. The same PID4100100/start ticks remain and
counters are monotonic. Captures540/ACK535 are approximately9.00/8.92 per health
second; queue9995→9998 stays near10000. Sampled peak RSS66,668KiB and CPU32.08%
of one core apply to that sample interval only. Independently timed queue/health
reports cannot be treated as a simultaneous conservation equation. The revision5
profile, 413225164-byte archive fence, processes, sources, credentials and original
queue were preserved. No claim of live backlog drain or capacity qualification.

## Installed verification and retained continuation

`scripts/run-sentinel-fair-drain.py --disposable-lab` freezes backend and lab
inputs, builds actual native/helper executables, starts a new private loopback
PostgreSQL17 cluster and runs the explicitly selected native/mTLS/non-owner SQL/
actual VictoriaLogs test. All23 selected input IDs participate in labelled
synthetic sources; apt multiline and a reduced synthetic archive prefix remain
separate from the real source bytes/fence. An isolated container gets a root-owned
synthetic ELF journal-output helper. The host journalctl, journald and operating
endpoint remain untouched; actual journald is not qualified by this helper.

Current implementation/verification/qualification and final results must be read
with the task entry. Installed001 is a retained preliminary run. Final acceptance
requires queue10000, lost committed replies, SIGKILL/reopen,180 actual one-second
arrival ticks across23 inputs, bounded real receiver rejection without starving
other inputs, and exact complete15,640 original/provenance/receipt/index census.
Sources/keys/originals are retained privately in the final runner's runtime path;
native/container/VL/PG children must be stopped and disposable SQL roles absent.
Failures/skips are never promoted to qualification.

Scoped frozen checks002 passed689 native/logcollector/CLI race events, with two
named skips (`TestSoftwareInventoryActualHostComparison`,
`TestNativeQueueStoragePressure`) and13 explicit Installed/Kernel exclusions in
[checks002](../../artifacts/verification/sentinel-drain-20261116/checks-002.json).
Scoped vet exited0. Checks001 had687 pass events and one actual test failure:
the snapshot omitted `docs/sentinel/example.yaml`; it was fixed in checks002.
Current owned runtime source identities match; later installed harness/independent
recovery changes are disclosed as drift rather than inheriting qualification.

Installed001 FAILED after847.59 seconds: its eight-minute post-producer drain
wait expired. Latest persisted health had all15,640 records captured in total
(10,000 before restart plus5,640 after),9,058 ACKs after restart and6,582 queued.
That report clock precedes the actual timeout; it is not the final simultaneous
queue count. The preliminary test used Go temporary directories, which its owned
cleanup removed; frozen source/command/error evidence remains. PostgreSQL stopped
and password removed. No complete original/receipt/index census or pilot pass is
claimed. It overlapped installed002 on this already loaded host, so duration
cannot be presented as isolated capacity. The failed eight-minute envelope stays
failed even if a later longer integrity/fairness exercise completes.

Installed002 FAILED after856.42 seconds at the same original wait. Latest
persisted health had5,640 post-restart captures,9,700 ACKs and5,940 queued. Private
runtime/source/key/original/queue data is retained under
`.local/atlas-build/sentinel-fair-drain-installed-002/runtime`; the DB cluster and
container stopped. There is no completed original/receipt/index census. Source
snapshot remained unchanged. Installed003 now uses the same workload and64KiB/s
budget with a20-minute post-arrival integrity wait/35-minute scenario, preserving
the earlier failed envelope. No other owned full-profile lab is running. Its
intermediate resources/input attempts/receiver timings and base64 original
reference are retained before final census, so partial outcomes remain inspectable.

A separate actual filesystem baseline (`acknowledgement-001.log`, three batches)
measured21.715255ms for eight normal per-item ACK removals, excluding capture/setup.
This bounded microbenchmark does not measure the operating full queue or receiver;
it supplies no evidence to weaken/coalesce durable removal. No ACK boundary changed.

Installed003 FAILED the total scenario deadline during indexing. Complete finite
capture/drain was observed at930.300 seconds. All15,640 originals/receipts passed
the source case's comparison before its index loop, but the full case has no pass
or final evidence marker. Last inspected state was11,340 indexed/4,280 accepted/
20 indexing, not a final simultaneous timeout count. Two read-only owned SQL
snapshots retain actual data; the later6,077,053-byte dump and metadata are pinned
in `.local/atlas-build/sentinel-fair-drain-installed-003/index-backup-record.json`.
Originals, byte-safe reference, native keys/state and VL data remain privately
retained. PG/VL/native/container children stopped; passwords removed after stop.

`sentinel-fair-retained-index-001` is a separate frozen003-code/added-case restore
and completion run. It uses the actual retained SQL dataset, same protected
originals and restarted actual VL; it does not create substitute records. Its
restricted runtime validates the full original/receipt/current-authority census
before completing index visibility/tenant checks. Verification is IN_PROGRESS;
no full native or index pass is claimed before it completes. A stopped restored
private SQL cluster will be retained. Earlier eight-minute/35-minute envelopes
remain FAILED regardless of this independent case's outcome.

## Final retained verification and limits

[Combined evidence](../../artifacts/verification/sentinel-drain-20261116/summary.json)
pins11 owned source files, frozen full native003 and separate retained-index001
sources/results. Retained-index001 PASSED its actual race-enabled test without
skips; scoped platform vet exited0. It restores the actual6,077,053-byte SQL dump
into a new PostgreSQL17 cluster with installer ownership/original ACLs and a
restricted runtime role, restarts actual VL on retained data, rereads all15,640
originals/receipts/current authority and verifies every index identity. All23
inputs have680 originals each; workspace/site denials and non-owner/no-superuser/
no-bypass runtime checks pass. Index reconciliation plus complete visibility took
130.055668 seconds after the original/current-authority census. The restored SQL
cluster and actual protected originals/VL data remain privately retained; all
owned native/container/VL/PG children are stopped. No operating endpoint or
production change; no migration or product dependency.

This PASSED scope is separate from three FAILED full native scenarios. Native003
observed complete capture/drain in930.300 seconds, with its full byte/receipt
comparison reached before indexing, but its35-minute total deadline failed during
indexing. It has no full-case pass. Eight-minute envelopes remain FAILED. The
separate retained case does not retroactively promote native003 or qualify fresh
native end-to-end timing, production recovery, supported journald/estate, source
admission fairness, fleet or sustained capacity.

Retained native003 progress contains990 resource samples across two confirmed
PID/start-tick pairs: sampled peak RSS42,028/55,960KiB, average38.33%/8.25% of one
core over141.36/912.97 seconds. Both processes are absent. These are sampled native
process measurements for this labelled logs-only shape, not full-enabled-agent/
API/host resource bounds.1,857 normal receiver samples have median0.430473 seconds
for eight-item requests, median6,214-byte body. The embedded API is race-enabled;
this is an investigation input, not a production API capacity promise. The event
limit10000 was full; the64MiB byte limit was not. Persisted heartbeat/native
periodic diagnostics still reported527 queued at23:00:23Z before final queue-file
and receipt completion; no zero-queue heartbeat claim is made.

Implementation IMPLEMENTED for bounded input attempts and retained verification
harnesses. Verification PARTIAL overall: component/retained scopes PASSED; native
full envelopes FAILED. Qualification bounded PILOT_VALIDATED for retained actual
original/SQL/current-authority/VL reconciliation only; full Sentinel/Linux/platform
IN_PROGRESS/PARTIAL/UNQUALIFIED. Blocker NONE for continued safe engineering.
Next: profile stage/current-authority/original publication/acceptance commit with
an actual production-build API under the same declared load, then fix measured
costs while preserving per-item durable receipts, current-authority and checkpoint
fences. Actual source admission/fleet/estate/family/release/full recovery gates
remain separate. No unrelated dashboard, PITR or roadmap work was implemented.

## Actual standalone API continuation

[Standalone report](SENTINEL-STANDALONE-INGEST.md) and
[results](../../artifacts/verification/sentinel-standalone-20261116/summary.json)
retain the new actual non-race API/native/SQL17/VL finite case: PASSED/zero skips
for15,640 byte-exact originals/receipts/current authority/index identities and
680/input, tenant denials/restricted runtime. Capture/drain429.732s;1852 normal
eight-item requests median0.150333401s. It uses the actual API index worker,
HTTPS discovery fixture/SQL test sessions and a disposable same-certificate TLS
relay. It does not promote the three failed envelopes or isolate race overhead.
Independent direct missing-workspace denial FAILED with500; late publication
trace FAILED zero calls. Overall PARTIAL; bounded finite synthetic pipeline alone
PILOT_VALIDATED, full Sentinel UNQUALIFIED. All owned services stopped; private
actual final SQL dump/originals/keys/VL/source/failures retained. Next:SEN-AUTH-036,
then bounded indexing above the current nominal20/workspace/s ceiling versus23/s
producer, preserving authority/claim/rule/durability; stage attribution still open.
