# Sentinel standalone ingestion profile — 16 November2026

SEN-DRAIN-035 continues with the actual non-race `cmd/noc-api` executable and
native executable under the same complete synthetic 23-input workload. The
operating Sentinel and concurrent recovery work are preserved. Full Sentinel
remains IN_PROGRESS/PARTIAL/UNQUALIFIED.

## Implementation and environment

[Plan](../plans/SENTINEL-STANDALONE-INGEST.md),
[`run-sentinel-fair-drain.py --standalone-api`](../../scripts/run-sentinel-fair-drain.py)
and the additional standalone process helper reuse the existing full-case
workload. The API starts with Dev=false, OIDC discovery against a labelled
HTTPS fixture, native direct TLS, a restricted non-owner PostgreSQL17 runtime,
an independently provisioned protected journal key and actual VictoriaLogs.
The API's normal bounded log worker performs indexing; the test never invokes
its embedded index worker in this mode. SQL-created operator sessions and a
same-certificate disposable TLS relay do not qualify an installed IdP or proxy.
Separate direct probes contact the actual native listener without the relay.

The declared profile remains 22 files plus one explicitly synthetic journal
ELF, 500 initial plus 180 actual continuous ticks per input, 15,640 originals
(680/input), a full 10,000-event event limit, 64MiB queue and 64KiB/s transport.
The byte limit is not full. The journal helper does not qualify host journald;
the reduced synthetic archive fence is not the operating ClickHouse fence.
Outage, lost committed replies, SIGKILL/reopen, rejection preservation and other
inputs' progress remain required. No product storage/receipt/checkpoint/auth
change, schema migration, production deployment or operating endpoint operation.

`pg_stat_statements`, I/O and WAL timing are enabled only in a new private lab
cluster. Normalized runtime-role queries and sampled API/native process CPU/RSS
are retained. Nested SQL timings overlap outer function timings; their sum is
not a request duration. Observer transactions and background indexing share the
runtime role. Retained snapshots identify their phase, not exact per-stage
attribution. The API log and final SQL dump stay private. The dump is taken after
owned API shutdown and before test-owned database/role removal.

## Baseline and independent failures

`sentinel-standalone-ingest-001` observed complete finite capture/drain in
429.732 seconds. The full case PASSED in1042.81 seconds with zero skips:
all15,640 byte-exact originals/receipts/current-native-authority/index identities,
680/input, tenant denials and the restricted runtime profile. The actual API
worker completed indexing; its embedded test counterpart was never invoked.
All three builds, scoped vet and database/role cleanup exited0 without timeout.
Frozen sources stayed unchanged; only concurrently edited
`backend/internal/recovery/physical_backup_live_test.go` differs from the working
tree. That unrelated work was preserved. Production runtime sources are unchanged.

[Combined results](../../artifacts/verification/sentinel-standalone-20261116/summary.json)
retain actual command/source/binary identities and the independent failures.
The standalone full envelope is PASSED; overall verification remains PARTIAL
because the direct-denial and publication-observer scopes below FAILED.
Qualification is bounded PILOT_VALIDATED for the complete finite synthetic data
pipeline only. The old three full native envelopes remain FAILED and the earlier
retained-dataset verification remains independently PASSED.

There are1852 normal successful eight-item request samples: median0.150333401s,
p95 0.225503222s and median6214-byte body. Prior embedded race-enabled requests
had median0.430473s, but lacked the actual API's automatic log worker and ran in
a different host interval. These measurements do not isolate race overhead or
qualify representative fleet/long-duration capacity.

Native sampling covers confirmed PID/start pairs242178/13785711 and
251127/13802857:171/428 samples over170.242/428.543 seconds, peak43,748/60,180KiB
RSS and average32.78%/16.26% of one core. The actual API has22 process samples
over1041.354 seconds, peak27,692KiB RSS and average12.92% of one core. These are
sampled logs-only process measurements, not aggregate host or full-enabled-agent
resource promises; peaks between samples are unknown. All three processes are
absent after owned cleanup.

Final cluster WAL counters include68,658 syncs and54.299274 seconds of WAL sync
time; they also include schema/fixture/controller/worker activity, not only log
ingestion. Runtime SQL during native progress includes workspace cursor locking
and repeated membership/configuration/native-authority queries. No per-stage
cost or durability weakening follows from these overlapping measurements.

The stopped API's5,482,227-byte final SQL dump SHA256 is
`255bab805bc78d40b161edaf97223d5b6df94034c5f7a25e15dfe90b90cb6177`.
Its private metadata names the actual database/runtime role. Protected originals,
native queues/keys/source/reference and actual VL data remain retained under the
owned runtime directory. PG/VL/API/native/container children stopped, disposable
SQL database/role removal passed, and the lab administrator password was removed.
A later read-only census attempt correctly found the removed password after
shutdown and did not execute a SQL query; it supplies no additional evidence.
The initial compile-only test invocation skipped the installed case because its
explicit lab flag was absent; that was compilation evidence, not acceptance.
The subsequent full runner executed the named case with zero skips. Final local
verification checked854 links without missing targets, Python compilation/help,
whitespace, all seven current owned source pins and dump identity/mode0600.
The operating collector PID4100100/start13221332 remained present and port8728
listening; no operating source/queue/key/configuration/process change was made.

The separate five direct native denials have status FAILED: anonymous,
forged-header, foreign-source and operator-route denials passed. A current
certificate with a nonexistent workspace returned500 on
`ui_cursors_workspace_id_fkey` before native authorization. No probe accepted
an original. This does not establish an authorization bypass or an existing
foreign-workspace RLS denial. SEN-AUTH-036 records the exact failure and next
safe correction; preserve its failed artifact and source.

The private filesystem-only strace observer attached/detached from the same
owned API PID/start ticks for15.001581 seconds at23:54:29Z, after queue files were
already zero. It selected fsync/fdatasync/flock and read no payload/key buffers.
It observed zero selected calls: the profiling attempt is FAILED and supplies
no original-publication cost attribution. Its interval can affect API indexing
timing; do not treat it as an uninstrumented capacity sample. The downloaded
strace6.13 executable is a private development tool, not a product dependency.

## Measured boundaries and next work

The API worker's current source has one20-receipt batch/workspace per one-second
tick. Its nominal ceiling is20/workspace/second before processing, below this
profile's23 new originals/second. This is a scheduling bound, not measured fleet
capacity. Complete visibility was observed at00:00:31.954667823Z after the exact
original/current-authority census at23:53:55.092237811Z. That396.862-second span
includes waiting for indexing and all individual visibility checks; the harness
does not record a separate exact indexing-completion clock. Do not infer an
indexing-only rate from it.

First correct the missing-workspace response without changing transaction,
serialization or authorization. Then qualify bounded indexing drain scheduling
against this retained baseline, preserving batch/byte/claim/current-authority/
rule budgets. Original-publication/acceptance stage attribution still needs an
observer during active ingestion. Earlier three failed native/race-enabled
envelopes and the separate passed retained-dataset case remain independent.
Long-duration/fleet/admission/estate/families/releases/coordinated actual
original/key/SQL/VM/VL recovery remain open; this is no production qualification.
