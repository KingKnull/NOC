# Native original capacity observations — 2 December2026

DB-AUD-006/007; [plan](../plans/DATABASE-NATIVE-CAPACITY-OBSERVABILITY.md),
[preceding native lifecycle](DATABASE_PAYLOAD_LIFECYCLE.md) and
[flow qualification](DATABASE_FLOW_STORAGE.md). Implementation **IMPLEMENTED**;
verification **PASSED** for the declared scopes below; qualification
**UNQUALIFIED** for live shared-directory truth, freshness, filesystem/content
health, retention, enterprise capacity, coordinated recovery and production.
Full database mandate remains **IN_PROGRESS/PARTIAL/UNQUALIFIED**. Blocker **NONE**
for continued safe development.

## Evidence and design boundary

The native journal already performs a complete metadata scan at startup and
before admitting a new original. It did not expose retained usage. Putting that
scan in `/metrics` would introduce directory-size work and journal-lock contention
into scraping. The isolated pre-change baseline measures five warm scans each
over1/1000/10000 prepopulated, authenticated encrypted opaque-file fixtures.
Median complete scan time is0.030629/3.140603/31.630184ms respectively. These
fixtures exercise metadata/crypto layout, not native protocol, crash durability,
estate traffic or enterprise capacity.

The implementation copies observations produced by the existing complete scans
and confirmed append, rather than adding a scrape scan, periodic scanner or
new authoritative counter. Admission still obtains the existing kernel lock,
scans real files and applies the same record/byte/filesystem-reserve limits.
The observation is never consulted for admission, deletion or receipt decisions.
This is fixed-size process memory, not another storage owner or durable ledger.

## Changed behavior and files

| File | Actual change and risk boundary |
| --- | --- |
| `backend/internal/sentinelcontrol/capacity_observation.go` | Mutex-protected fixed-size copied observation: encrypted file lengths, files, conservative pending paths, configured limits, actual observation time and validity. No path, raw content, identity or error labels |
| `sentinelcontrol/journal.go` | Existing complete scan records its metadata result. Successful publication updates the observation only after existing directory synchronization. Failed/incomplete scans or a failure after creating a publication temporary invalidate the observation. Existing encryption, names, quota source, kernel lock, fsync/publication, exact retry and cleanup behavior remain |
| `platform/native_capacity_metrics.go`, `platform/metrics.go` | Nine fixed, installation-level series through the existing independent bearer-protected exporter. The native observation-rendering portion performs no filesystem/SQL operation or journal kernel-lock acquisition |
| `sentinelcontrol/capacity_observation_test.go`, `platform/native_capacity_metrics_test.go` | Original/typed/retry/reopen/quota/pending/unknown/concurrency and protected observation regressions, including an actual isolated child file-size write failure |

No migration, new configuration/listener/dependency, durable field or journal
layout change. Existing originals, keys, receipts, queues and checkpoints are
unchanged. Ordinary source rollback requires no data conversion. No operating
service/database/credential/permission/retention operation was executed.

Exact retry reads/synchronizes the existing original but does not perform a
quota scan, so it does not refresh the observation timestamp. Another handle can
append without changing this handle's memory. Reopen/startup performs the same
authoritative scan and establishes that new handle's observation. A subsequent
new admission always rescans actual storage, even if its old cached point showed
space. Pending and orphan paths remain conservatively counted and are not
removed by observation or metrics.

## Metrics and interpretation

See [series contract](../PLATFORM_METRICS.md#native-original-capacity-observations).
The configured flag describes this process's journal, not global service health.
Configured byte/file ceilings remain visible independently of observation
validity. Observed bytes/files/pending values are emitted only when the latest
complete metadata observation/confirmed append is valid. An invalid observation
retains the real last good timestamp/age and omits usage values; unknown does
not become zero. An old valid observation keeps its original timestamp.

These are encrypted file lengths and conservative path counts, not disk blocks,
free space, unique original/accepted-receipt counts, decryption/authentication
proof, current shared-instance state or permission to admit. There is no periodic
refresh; an idle process may legitimately retain an old observation. Operators
must evaluate actual age, ownership and separate storage/ingestion/freshness
evidence rather than converting the valid flag to a healthy state. No UI status
or automatic alert threshold is changed. The worker-only exporter does not own
a native journal and truthfully reports configured0.

Other existing `/metrics` components still have their documented SQL/log-journal
probes. Only the new native-capacity portion is memory-only; no hard whole-scrape
latency guarantee is asserted for synchronous OS/database calls elsewhere.

## Executed verification

Evidence: `artifacts/verification/database-native-capacity-20261202/`.
Revision `2b4dc3f73a9e5adedcd82b8e4a935a1058b4ac80` plus recorded worktree.
Four current-source manifests agree on749 backend Go/SQL/JSON/module inputs.
The source archive is member-hash verified; the pre-change journal source and
baseline overlay retain their exact identities. All001–046 migrations remain
byte-identical to HEAD;047 retains its frozen hash.

| Scope | Actual result |
| --- | --- |
| `baseline/` |1 pre-change race case, zero skips/failures; complete scan cost over1/1000/10000 encrypted metadata fixtures; production source unchanged during baseline |
| `functional/` |15 race test/subtest events, zero skips/failures; existing original/typed crypto/retry/capacity and new observer/metrics cases |
| `scan-qualified/` |1 current race case, zero skips/failures; full scans and10000 fixed-memory copies per size; zero snapshot-copy heap allocations |
| `native-sql/` |3 current metric/software/FIM native/mTLS/non-owner PG47 cases, zero skips/failures. Exact original/replay/SQL-failure/review/revocation assertions retained; extra final owned-file comparison and real protected HTTPS metrics checks pass |
| `regressions/` |`go vet ./...`, `go test ./... -count=1 -json -timeout=5m`, `go build ./...` all exit0:3140 test/subtest passes,127 explicit opt-in skips;32 package passes/7 packages without tests |

The existing producer binary is reused with its exact hash and all actual local
Go/module dependency hashes checked against its earlier build. Changed server
journal/platform packages are not producer dependencies; no unchanged producer
build is repeated. Acceptance tests compile the current server code. Test-only
overlays add final read-only observations/HTTPS assertions without removing the
original acceptance checks or changing production code.

Current native observation/file totals agree: metric1 file/805 bytes; software12
files/2264849 bytes; FIM14 files/1756798 bytes. These scenario totals include
retained originals/orphans and are not unique accepted receipts or cross-run
growth ratios. Each HTTPS scrape leaves the actual observation unchanged and
exposes no private scope, path or token values. The actual optional VM projection
branch remains explicitly **NOT_RUN** without a disposable VM URL. These three
cases do not qualify the full metric-store/recovery pipeline.

The real publication fault runs only in an owned child process, setting/restoring
its file-size limit. The kernel returnsEFBIG; the observer becomes invalid and
the confirmed original ciphertext/plaintext remains exact. Parent/operating
process limits are unchanged. Other tests preserve unknown/pending paths,
reject incomplete/truncated scans without inventing zero, retain last good time,
avoid fake healing on duplicate retry and prove stale memory cannot bypass
actual admission after another handle filled the journal. Concurrent readers/
writers are race-clean. A held real journal flock does not block snapshot
reads or the native metrics case; copied snapshots allocate no heap in the
measured getter and do not refresh their own time.

| Files | Current complete scan median ms, five warm samples | Copied observation ns/read, amortized10000 reads | Copy allocations |
| ---: | ---: | ---: | ---: |
|1|0.025478|174.999|0|
|1000|4.166680|194.905|0|
|10000|37.530404|176.727|0|

Baseline/current scan medians differ under local/concurrent qualification load;
this is not an admission speedup. A historical memory copy and a complete live
scan perform different work. These are warm race-build point observations, not
latency percentiles, CPU/IO/WAL envelope, throughput or production sizing.

All owned SQL databases/roles/native children are cleaned and the owned cluster
is stopped/removed. No failing test was suppressed or passing stage repeated
without a relevant source change. Two inherited evidence-label limits are
recorded: the scan runner's descriptive scope string mentions functional/EFBIG
work, while its actual command/output prove only the scan/copy case; baseline
summary `started_at` was written at summary creation, so Go JSON event times
define that run window. Neither limit changes the retained command exits/data.

## Remaining full mandate

Native/flow reviewed expiry/reclamation still needs current holds, dependencies,
reviewed bases, replay/tombstones, original custody and recovery ordering. No
deletion is authorized by these metrics. Startup/admission full scans and
synchronous filesystem IO budgets remain separate work; this increment does
not remove that existing cost or prove current disk availability/content health.

Continue lifecycle and capacity-policy work, actual VM/VL failure/backpressure/
query/freshness, per-operation/deployment budgets and coordinated047 SQL/original/
key/VM/VL recovery/capacity qualification. Do not mark the six-phase goal complete
or enterprise-ready from these observations.
