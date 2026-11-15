# Log event and checkpoint publication recovery — SEN-STORAGE-007

15 November2026. Log-owner implementation **IMPLEMENTED**, verification **PASSED**
for the source-bound component/kernel scopes below. Enrolled settled-crash/pressure
compatibility is **PILOT_VALIDATED**; arbitrary installed syscall interruption,
filesystem estate and full recovery remain **UNQUALIFIED**. Overall SEN-STORAGE-007
and ENG-002/Linux/platform stay **IN_PROGRESS / PARTIAL / UNQUALIFIED**. Blocker
**NONE** for continued development. No production operation/migration/new store/
API/dependency. [Plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md),
[ADR-027](../ARCHITECTURE_DECISIONS.md#adr-027--anonymous-linux-record-publication-and-explicit-checkpoint-recovery)
and [design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) retain the full objective.
The [metric/typed report](SENTINEL-INTERRUPTED-PUBLICATION.md) retains previous scopes.

## Implementation and security

Created `backend/internal/logcollector/publication.go`, `publication_test.go` and
`publication_kernel_test.go`, the log checkpoint Go probe fixture and
`test_sentinel_log_publication_evidence.py`. Modified existing `store.go` owner,
shared `spoolpublish/publication.go` private reader and both publication/pressure
runners. The existing native kernel fixture now exercises a changed log checkpoint.
Other inherited changes are not claimed by this increment.

API contracts remain the existing native mTLS
`POST /api/v1/sentinel/{workspace}/agents/{agent}/logs`, complete indexed/accepted
item receipts and existing agent heartbeat/configuration contracts. The shared
standalone collector still uses `POST /api/v1/logs/ingest/batch`. Native tenant/site
association comes from authenticated enrollment and server authorization. These
paths and their receipt validators are reused, not changed; raw logs stay in the
existing original journal/VictoriaLogs integration, with operational receipts in
PostgreSQL.

Log events now fill/fsync an unnamed O_TMPFILE inode, link the exact inode
exclusively through unprivileged proc-fd linking, and fsync the pinned private
directory before successful publication. Existing destinations are never
overwritten. A fully written conflict remains under `.publish-conflict-*` when
possible and requires inspection; there is no unsafe fallback when O_TMPFILE or
proc linking is unavailable. Initial key/state bootstrap still uses the legacy
writer and is a separate unfinished gate.

State replacement reuses complete `.replace-v1~target~prior-hash~content-hash~HMAC`
candidates and the existing buffer key. Its distinct source/namespace/agent
binding prevents borrowing metric/typed or another log owner's recovery authority.
The owner pins the directory for original/key/state reads, scanning, event
publication and deletion. Reads require bounded owned private regular files with
one link and no symlink; directory scanning batches64 entries. Unknown files,
legacy staging, foreign/malformed/competing candidates, unsafe files or invalid
state fail closed without cleanup.

Startup validates current state and history, every retained original, namespace/
source/generation/input relationships, active/superseded maps, exact file metadata/
offsets or journal cursor/boot fields, observation time and contiguous event
progress before any accounting mutation or candidate promotion. A candidate
cannot remove generations, change identity, regress history/offsets, resurrect a
superseded source or advance a cursor without authenticated retained-event basis.
One Begin generation can persist its configured initial offset and active/
supersession relationship; event advancement and history-only changes remain
separate. Normal Begin also rejects invalid positions, pre-superseded sources
and duplicate generation IDs without overwriting state.

Only after validation does the owner open/authenticate accounting and recheck
exact prior/candidate files at commit. Promotion or verified duplicate removal
then fsyncs the directory. Further replay/history repair persists through the same
primitive, retaining exact previous bytes until success. Invalid read-only
inspection preserves every file; later failed recovery writes stop the instance
and disclose accounting uncertainty. HMAC assumes the buffer key is protected;
it cannot attest a compromised endpoint.

Cursor progress is not ACK proof. The existing log state has no distinct local
receipt marker, so recovery retains/replays all originals through normal durable
server deduplication. Normal confirmed delivery alone authorizes deleting its
specific original. If state bytes are unchanged, save skips an unnecessary
checkpoint write; ACK can finish on full tmpfs without allocating a checkpoint
inode. No new receipt, cursor, ciphertext, plaintext-event, identity, schema or
storage format is introduced. Source paths/readers and approved configuration
retain their current contracts.

## Executed verification

| Evidence | Actual result |
| --- | --- |
| crashes002 |142 preserved SIGKILL/reaped cases:71 file and71 journal; every case opens with validated raw/cursor/active progress and stable second restart |
| checkpoints001 |All124 metric/typed publication/recovery regressions pass again on the new shared-library source |
| native003 |505 race test/subtest pass events; four named exclusions; native/library vet/build exit0 |
| recovery-kernel001 |Eight actual private32MiB/512-inode tmpfs file/journal byte/inode repair/candidate cases; no skips |
| kernel002 |Six metric/log/software byte/inode ENOSPC + reaped restart/original/accounting regressions; no skips |
| platform001 |Three actual TLS-handler enrollment/lifecycle/accounting race tests, no skips; platform vet/API/native builds exit0 |
| installed001 |Two enrolled metric native/mTLS/non-owner PostgreSQL30/VM pressure cases; three pass events/zero skips |
| families001 |Six enrolled log/software/FIM native/mTLS/non-owner PostgreSQL30 cases; actual VictoriaLogs for file logs; seven pass events/zero skips |
| parsers001 |19 frozen publication/checkpoint/pressure/evidence negatives pass |
| cleanup001 |Owned postmaster verified/stopped and socket removed; zero disposable databases/roles/native/probe children; password stays private |

Log crash phases include unnamed creation/write/file-sync/link/directory-sync/
close, complete candidate partial writes/promotion/duplicate removal, offset/cursor
repair, Begin/rotation/supersession, approved certificate history and actual ACK
unlink boundaries. Before an exclusive event link there is no newly admitted
original. After linking, the same ciphertext survives and authenticates against
the source identity. Only the normal ACK fixture's actual unlink removes an
original. Checkpoint/history/rotation recovery cannot infer ACK from a cursor.
The qualifier requires every declared tuple once, preserved stopped originals,
exact unacknowledged ciphertext and canonical event/raw identity, approved history,
expected cursor/active maps, confirmed stop/SIGKILL/reap, clean inspection and a
stable second restart. Missing, partial, skipped, changed or orphaned observations
cannot qualify recovery.

All eight new full-byte/inode cases preserve two originals. A complete candidate
can reconcile on full tmpfs. Repair needing a new inode returns actual ENOSPC,
preserves checkpoint/originals without visible truncated staging, discloses
uncertainty and resumes at the exact final cursor after release. Journal payloads
and cursor producers are fixtures; this is not actual journald access/vacuum or
distribution qualification. Existing installed tests use uninstrumented native
builds, embedded API and test-owned identity with actual receipt/index persistence
and settled restart; they establish pressure compatibility, not native syscall
death or production acceptance.

The four library exclusions are `TestSoftwareInventoryActualHostComparison`,
`TestNativeQueueStoragePressure` (separately six cases),
`TestCheckpointKernelRecovery` (prior separate ten-case metric/typed evidence) and
`TestLogCheckpointKernelRecovery` (separately eight cases). Skips do not count as
passes. Earlier full-backend race failures remain **FAILED/incomplete**. Final
commands/wrappers exit0 without timeouts; owned containers are removed.

## Retained failures and source limits

Direct001 logcollector/spoolpublish races passed, but its Sentinel package failed
strict source-root validation and a FIM fixture panicked: TMPDIR/GOTMPDIR contained
a lexical `/../` component. The frozen runner uses canonical absolute scratch
paths; no source-root or security validation was relaxed. That direct run is not
qualification. Intermediate native001496/native002505 and log crashes001142 are
retained; final native003 includes the last fixture correction.

Kernel001 passed five cases but failed log-byte pressure: its old fixture expected
ACK to rewrite an already saved cursor. The new no-change save correctly avoided
that write, so ACK succeeded without ENOSPC. Kernel002 requires actual ENOSPC on
a changed Begin checkpoint while retaining the original, preserving all prior
pressure, refusal, uncertainty and restart requirements. The eight new recovery
cases independently exercise changed checkpoint repair. This corrects the
exercise to the actual durability boundary; it does not weaken evidence or restore
unnecessary product writes to obtain a pass.

Crash002/checkpoints001 capture467 baseline/472 overlay inputs; final standard
captures843 identities include379 inherited backend-local cache entries, not843
Go sources. Source-alignment001 shows only the unused Sentinel kernel fixture
differs in crash002/recovery-kernel001/platform001; current checkpoints/native003/
kernel002/installed/families match all captured inputs. Product log/primitive
source agrees. Three original-source reconstructions preserve uninstrumented
inputs, including earlier store versions.408 stopped queues across log001/log002/
metric-typed regression remain private and local; archives contain source/fixtures,
not queues/keys. Frozen test overlays contain the observers; production code has
no pause/fault environment switch or remote execution interface. Local artifact
hashes do not establish remote custody, release signing or media durability.

Run `python3 scripts/run-sentinel-publication-crashes.py --mode log-recovery --name UNIQUE --go /absolute/path/go --disposable-lab` for142 component cases.
Run `python3 scripts/run-sentinel-storage-pressure.py --mode log-checkpoint-kernel --name UNIQUE --go /absolute/path/go --disposable-tmpfs` for eight kernel cases.
Both refuse unsafe/existing names and require an explicitly owned disposable lab.
Always preserve state/key/lock/originals/candidates together; never delete unknown
staging or reset identity to make startup pass. Finished formats remain compatible;
older agents refuse new unfinished candidates, so rollback requires successful
reconciliation first.

## Pinned evidence

Aggregate001 pins1319 companions, including unsuccessful/intermediate runs, exact
source/observed/original archives, logs, parser negatives and owned cleanup.

| Artifact | SHA256 |
| --- | --- |
| [crashes002](../../artifacts/verification/sentinel-log-publication-crashes-002.json) | `ac9eebd55ee398ea18b941683cccd2625261fc538dc89e72b795675d900deea9` |
| [observed source archive](../../artifacts/verification/sentinel-log-publication-crashes-002-source.tar.gz) | `d3bce1e08791faa34296af266b22a4f6c36eef7cc690783e75453801353f05a8` |
| [metric/typed regressions](../../artifacts/verification/sentinel-log-publication-checkpoints-001.json) | `c605bf17075c8a3eaeb043f59f164b2f590b200855a319451f044394c2203298` |
| [native003](../../artifacts/verification/sentinel-log-publication-native-003.json) | `9e42eb86edf370f109bc4c6bbfd0d3a227380848cf144c4c49fe65cce32c4837` |
| [recovery-kernel001](../../artifacts/verification/sentinel-log-publication-recovery-kernel-001.json) | `0932dcf0e8a2b0904fa6643e5dccc48ccc0a92183165ab547bd76a7ee7db3da8` |
| [kernel002](../../artifacts/verification/sentinel-log-publication-kernel-002.json) | `ddb7645a80d69a0003e6f1fbb85f88883c6fc86b0f3366f55a33b0d1264fe4fe` |
| [platform001](../../artifacts/verification/sentinel-log-publication-platform-001.json) | `c8a1c33a284980fc041b273290f4d24efe4e3098ff8901bf8fc8cf5f49a551ab` |
| [installed001](../../artifacts/verification/sentinel-log-publication-installed-001.json) | `4bb87c8101ab4f7f6df3d9cf3617465720076c3393c0c2838e51bac8184bd673` |
| [families001](../../artifacts/verification/sentinel-log-publication-families-001.json) | `c1e12e03b94262f571a71846c6a0b50c23ca5b4ac0bd402802ac91159be30be5` |
| [parsers001](../../artifacts/verification/sentinel-log-publication-parsers-001.json) | `fb4eedc9540f0e5bc914541b1f613fb9daff55787e9d6a5f378f516920df0cba` |
| [cleanup001](../../artifacts/verification/sentinel-log-publication-cleanup-001.json) | `5b0397d2b3e191a23363a1aa3999f083421948ba7ba457b7be77f6a11b921d8c` |
| [original reconstruction](../../artifacts/verification/sentinel-log-publication-source-reconstruction-001.json) | `d14abc4a41ae9f5a7ba599f6bc86cc282fadd2d7265616540448d3938185acff` |
| [source alignment](../../artifacts/verification/sentinel-log-publication-source-alignment-001.json) | `347d2d0466c4910fa6e9efba768acbd631d9a29d7a0b713086d83eadf4cb776d` |
| [aggregate001](../../artifacts/verification/sentinel-log-publication-final-001.json) | `c6b5df62900bad4bc0157c012b746a3766774b100c8e307f22b5d1abb779f0a0` |

## Remaining work

Next executable action: authenticated initial metric/typed/log state/key/marker
bootstrap, with explicit never-used intent and preserved ambiguous state; then
identity/enrollment/configuration/renewal publication under their own authority
fences. Do not infer an empty new queue from missing legacy state. Filesystem/
proc/service estate, quota/journal/media/power/host/key loss and arbitrary installed
interruption still need independent verification. Security events/systemd, whole
network/fleet/resources, supported Linux packages, signed releases/update/rollback/
uninstall and coordinated actual originals/keys/PostgreSQL/VM/VL recovery remain
open. The full user-authorized Sentinel objective remains active and unqualified.


The [final handoff inspection](../../artifacts/verification/sentinel-log-publication-doc-check-001.json)
checks affected documentation links/40 Markdown pins,1319 companions, original/
observed archives and408 retained private stopped spools without extending
product qualification. Its [frozen inspector](../../artifacts/verification/sentinel-log-publication-handoff-inspector.py)
is SHA256 `d3dac707b4dfaca6dd3ab6b0080a2e0b80e7d72c6eb1940bdd05f77bf047182d`.
