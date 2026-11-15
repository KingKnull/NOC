# Initial accounting ledger publication — SEN-STORAGE-007

15 November 2026. Initial ledger bootstrap implementation **IMPLEMENTED**;
verification **PASSED** for the final source-bound component/kernel scopes below.
Enrolled normal-initialization/settled-pressure compatibility is **PILOT_VALIDATED**.
Arbitrary installed syscall death, media/power-loss and filesystem estate remain
**UNQUALIFIED**. Full SEN-STORAGE-007 and ENG-002/Linux/platform stay
**IN_PROGRESS / PARTIAL / UNQUALIFIED**; blocker **NONE** for continued development.
No migration/API/store/dependency or production operation.

[ADR-027 design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) and the
[plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md) define the independent owner
fences. The preceding [file bootstrap report](SENTINEL-BOOTSTRAP-PUBLICATION.md)
retains its historical state/key/marker scope and unfinished accounting gate;
this increment closes the new first-use ledger publication path in named scopes.

## Established failure

The frozen baseline kills/reaps18 actual first-write cases across metric, typed
software and standalone log accounting. Nine partial-header/first-slot/partial-
second-slot states refuse restart because their locked file length is incomplete;
nine before-write/complete-write/file-sync states reopen. Failed inspections retain
all files exactly. This establishes a concrete source-level first-use failure,
not a claim about unavailable historical CPU spool state or every installed crash.
Baseline runner exit0 qualifies the expected observations only; the nine refusals
are not passing functional recovery paths.

## Implementation, contracts and security

Created `spoolpublish/bootstrap_locked_test.go`,
`sentinel/ledger_bootstrap_test.go`, `sentinel/ledger_bootstrap_kernel_test.go`,
`scripts/run-sentinel-ledger-bootstrap-crashes.py` and its evidence parser tests.
Modified shared `spoolpublish/bootstrap.go`, metric/typed/log bootstrap owners,
capacity/log accounting binding helpers and the three queue startup/verification
consumers. Modified the test-only bootstrap Go probe, existing pressure runner
and three legacy accounting fixtures. Existing task/backlog/status/build/audit/
plan/design/README/storage runbook now record this increment. Other inherited
work remains preserved; no frontend or operational API changes are introduced.

New initialization uses bootstrap record schema2 under the existing publication-
v1 filenames. Before any key/state/marker or initial accounting write, the complete
pending bundle includes the exact two inactive initial slots and locked filename,
protected by the existing owner/identity/key/domain-bound HMAC. Metric and typed
scopes remain distinct; log slots bind source/namespace/agent separately. Owner
validation requires revisions2/1, identical valid UTC baseline, inactive session,
zero counts/restarts, no receipt, sequence1/empty positions, correct key/marker/
identity and allowed capture history. Encoding and reading reuse existing slot
formats, JSON validators and ledger bindings.

The shared primitive validates the whole directory, exact initial file bytes and
same owned private single-link locked inode before mutation. The locked content
must be either empty or an exact prefix of authenticated initial bytes, bounded
to4096 bytes. It appends only the missing suffix and fsyncs the same inode. It
never truncates, replaces the flocked file, overwrites a prefix or chooses an
initial baseline from arbitrary partial accounting. Guard checks are repeated
before sealing, and the second filesystem read is bounded independently.

After all initial files and accounting bytes are synced, the schema2 completion
seal binds lock name/initial-slot hash as well as intent/key hashes. A visible
seal during pending recovery requires exact full initial accounting and files;
missing or truncated completed accounting cannot be reconstructed. Ordinary
completed startup validates the seal and exact expected locked filename, requires
a full private ledger and then runs its existing authenticated slot/session
recovery. Pending removal is synced before any active session or collection.
A later ordinary slot overwrite keeps its existing backup/uncertainty behavior.

Previously used, active/nonzero/revised/foreign slots, wrong prefixes, unknown
originals/staging, changed files and corrupt/unsafe metadata fail preserved.
Replaying an old pending intent against a used ledger cannot reset it. Version1
file-only intents retain their empty-lock restriction and do not gain authority
to salvage legacy partial accounting. Legacy finished/migration gap contracts
remain unchanged and explicit; schema2 zero/truncated completed ledgers cannot
enter those migration paths. Downgrade needs review; do not erase seals/ledgers
to force an old binary to start.

Existing native metrics/logs/records submissions, matching durable receipts,
heartbeat/configuration and enrollment/tenant/site authorization are unchanged.
Source/category/producer/key identity and original bytes remain with their owning
queues. PostgreSQL, VictoriaMetrics and VictoriaLogs remain the actual stores;
no second ingestion/identity system or remote execution is added. The temporary
bundle retains private key/initial bytes under existing0600/0700 ownership. Stopped
keys/queues remain private; exported evidence carries hashes and nonsecret
observations. Local key-owning administrators remain a trust boundary, and HMAC
is not attestation of a compromised host. Unsupported anonymous publication fails
without an unsafe fallback.

## Executed verification

| Evidence | Actual scope/result |
| --- | --- |
| baseline001 |18 preserved/reaped initial write observations; nine explicit restart refusals and nine opens; baseline-only qualification |
| crashes003 |36 final SIGKILL cases:18 initial and18 recovery across three families; exact initial prefix/key/producer/namespace, UTC baseline/zero counts and stable second restart |
| files002 |All170 existing initial/recovery file-publication boundaries pass on the schema2 owner flow |
| kernel002 |18 real byte/inode ENOSPC cases: pending creation, suffix/seal recovery and completed duplicate cleanup in each family; private32MiB/512-inode non-root networkless tmpfs; zero skips |
| native002 |646 scoped race test/subtest pass events, six itemized environment exclusions; scoped vet/native build exit0 |
| platform002 |Three enrollment/mTLS lifecycle/accounting API races, zero skips; scoped vet/API/native builds exit0 |
| installed002 |Two actual native/mTLS/non-owner PostgreSQL30/VictoriaMetrics enrolled byte/inode pressure/recovery cases; three pass events/zero skips |
| families001 |Six actual enrolled log/software/FIM native/mTLS/non-owner PostgreSQL30 byte/inode cases; seven pass events/zero skips; actual VictoriaLogs for file logs |
| checkpoints002 / logs001 |124 metric/typed and142 log checkpoint/original/receipt/cursor/history crash regressions pass on current readers |
| parsers001 / publication-parsers001 |Six bootstrap/ledger matrix and evidence-negative tests plus seven publication/log parser regressions pass |
| cleanup001 |Owned PostgreSQL verified/stopped and socket removed; zero disposable databases/runtime roles/native/probe children; owned containers absent |
| source-alignment001 |All nine final captures match468 current non-cache backend file identities; no final product-source drift |

Ledger boundaries cover before write, first16-byte header, complete first2048-byte
slot, partial second header, full write and fsync. Recovery starts from a separately
killed pending initialization immediately before ledger write, then kills each
boundary again. Final observations validate preserved initial UTC baseline and
zero refusal/restart counters explicitly. File publication includes the additional
original/key/marker/seal/cleanup boundaries. All test-only syscall overlays remain
outside product binaries.

Kernel recovery may safely finish the authenticated suffix before completion-seal
publication gets actual ENOSPC. That failure preserves pending intent/key/state
and an exact initial prefix, rather than pretending the failed operation made no
progress. After headroom returns, normal startup completes. An already completed
pending duplicate can reconcile on full tmpfs without allocating another inode.
Actual kernel pressure does not certify arbitrary journal/media failures.

Unit/component tests reject authenticated but active/count-bearing/revised/foreign
initial slots, nonmatching/over-limit prefixes, unknown data, foreign lock names,
legacy-reader recovery, missing/truncated completed accounting and old pending
intent replay against used ledgers. They verify initial state/key/marker bytes,
zero-count health and same inode across repair and second restart. Existing
normal original/receipt behavior is covered by races and actual enrolled tests.

The six native exclusions are `TestSoftwareInventoryActualHostComparison`,
`TestNativeQueueStoragePressure`, `TestCheckpointKernelRecovery`,
`TestLogCheckpointKernelRecovery`, `TestBootstrapKernelRecovery` and
`TestLedgerBootstrapKernelRecovery`. The new ledger test runs separately in
kernel002; current installed pressure runs exercise actual enrolled byte/inode
failures. Other excluded component/host-comparison paths retain their separate
historical evidence and are not silently counted as current passes. Earlier
full-backend race failures remain **FAILED/incomplete**; scoped green tests do
not establish full suite or release qualification.

All final required commands/runners exit0 without a supervisor timeout and with
owned children reaped. Installed agents/store processes are real, but API/domain
is embedded and enrollment identities are lab-owned fixtures. These runs verify
normal schema2 initialization and settled pressure/replay compatibility. They do
not certify arbitrary interruption inside an uninstrumented installed daemon,
a standalone API/proxy/network/fleet path or the complete Linux estate.

## Retained failures, source identities and storage

`direct001` retained three legacy-fixture failures: the fixtures truncated an
accounting ledger from a newly sealed schema2 queue and expected legacy migration.
The new refusal is required. Fixtures now explicitly model pre-seal legacy state;
new independent completed-damage/used-pending tests verify refusal without
mutation. `direct002` passes163 bootstrap/legacy race events with one explicit
kernel exclusion; native002 is the final whole changed-library scope.
No product security check was disabled to satisfy a fixture.

Initial crashes001/002, kernel001, native001, platform001, installed001 and earlier
file/checkpoint captures remain. Final hardening adds bounds to a second stat/read
and repeats the guard before sealing; final named runs use fresh source captures.
The intermediate-source manifest itemizes that file/test drift and prevents
historical results from being silently extended to the final tree. Source
archives retain exact original and observed code.

Workspace storage reached33MiB free during this qualification. Thirteen completed
owned test binaries were losslessly gzip-retained, decoded/hash-verified and
removed only as redundant local copies after confirming they were not executing.
The binary-retention manifest records original paths/SHA-256/lengths and compressed
artifacts;109166203 bytes were reclaimed. Source archives, current source, stopped
queues/keys and active processes remained unchanged. Decompress a pinned retained
binary to its recorded lab path and verify the original hash before reusing it;
no telemetry or prior evidence was deleted. No kernel case was replaced with
synthetic host pressure.

2914 companion hashes preserve final/intermediate/failed records, logs, manifests,
archives and retained executable bytes. Hash pins prove artifact identity locally,
not off-host custody, signatures, retention, media durability or production
acceptance. Future changes require independent source-bound verification.

| Artifact | SHA-256 |
| --- | --- |
| [baseline-001.json](../../artifacts/verification/sentinel-ledger-baseline-001.json) | `0c0a026629008b9177c6302f59811f0fc75e78daa8f6db10fa402d8f5240697d` |
| [crashes-003.json](../../artifacts/verification/sentinel-ledger-crashes-003.json) | `c4f1d07d859cb8a5efb39fd007f722ff098f296c41e9cfa21a98923049bcf0ff` |
| [crashes-003-original-source.tar.gz](../../artifacts/verification/sentinel-ledger-crashes-003-original-source.tar.gz) | `973658cd753678b29b39d3242b43ff4cb37cc7e579413e60a12188ef56876d83` |
| [files-002.json](../../artifacts/verification/sentinel-ledger-files-002.json) | `d0739bf18c6c1b7cf30e44a733c6ed4a3dbf84be6ff64698e407230dcf34c803` |
| [kernel-002.json](../../artifacts/verification/sentinel-ledger-kernel-002.json) | `fc7944ecda091997199100758d7ddc59592bbb2952d8d0300fe3209d2fc5281c` |
| [native-002.json](../../artifacts/verification/sentinel-ledger-native-002.json) | `c3764280d60ec829b2fb20becac65111af429d94d42b3a706902800ecaa781f7` |
| [platform-002.json](../../artifacts/verification/sentinel-ledger-platform-002.json) | `5bcd3ee2624eaab1f079217cddb1b85a8d5ace053969294ddd73a7bc5df7a6a8` |
| [installed-002.json](../../artifacts/verification/sentinel-ledger-installed-002.json) | `e7e0e2a23db62df876c5d9f175b3d0b033b945f1251e40f602a2fc766426a0e3` |
| [families-001.json](../../artifacts/verification/sentinel-ledger-families-001.json) | `97597621101a3bc8f925df7fbb88fdfd254598f6b26e88dc43ce9906319a807f` |
| [checkpoints-002.json](../../artifacts/verification/sentinel-ledger-checkpoints-002.json) | `b252779b05d39e9527dff961ec6489c5e26ced79e26e949a8bff0eaa5c657b2b` |
| [logs-001.json](../../artifacts/verification/sentinel-ledger-logs-001.json) | `95411ad7656807cc510bcb5171ef7599469080881f5afe1ddf9f71b773b23e9d` |
| [parsers-001.log](../../artifacts/verification/sentinel-ledger-parsers-001.log) | `bcaa20fa0821e3915014db0ef6ad81f8793f531ed0ef4b1562e2ff1cba20ebe3` |
| [publication-parsers-001.log](../../artifacts/verification/sentinel-ledger-publication-parsers-001.log) | `20320c6351795609343f71ea4f14007cd8f81cd630848ed69318fa8c2003ee14` |
| [cleanup-001.json](../../artifacts/verification/sentinel-ledger-cleanup-001.json) | `bc8674e8a599ff6adfe4c61983dc074b723290418d795c1d5493a6c4e6402c89` |
| [source-alignment-001.json](../../artifacts/verification/sentinel-ledger-source-alignment-001.json) | `2a2449aa74627ba467715afed3c17067f314fc0b9db56c0f79b00b77da02da1c` |
| [intermediate-source-001.json](../../artifacts/verification/sentinel-ledger-intermediate-source-001.json) | `60e84d1ca2b911c11fb34065bdb55d4f641f87d885ca8e71268b5285fffb1862` |
| [binary-retention-001.json](../../artifacts/verification/sentinel-ledger-binary-retention-001.json) | `324edd394927e9d5dfb8f9aa9e8b764397d5449c59222333ae8ba3c9398d1523` |
| [final-001.json](../../artifacts/verification/sentinel-ledger-final-001.json) | `b63eb0b37a1feceb138894d81461513e513516e5c5e915f7cc83124510f4a9a4` |

## Remaining work

File/key/marker and exact first-use accounting publication now have implemented,
verified component recovery. The full SEN-STORAGE-007 remains incomplete: next
inspect and fault-test identity/enrollment/configuration/renewal private writers,
then implement their non-destructive publication under independent current-
generation, CSR/token/key and approved revision/hash fences. Do not borrow queue
bootstrap authority for arbitrary enrollment/configuration metadata.

Actual installed syscall interruption, filesystem/proc/service restrictions,
actual journald/security/systemd transitions, supported Linux/native packages,
whole-network/fleet/failover/resource workloads, signed releases/updates/staged
rollout/rollback/uninstall, Windows/macOS and actual coordinated original/key/
SQL/VM/VL recovery remain release gates. Bootstrap intent is independently bounded
to64KiB; telemetry admission bytes/reserved metadata do not establish a hard
physical filesystem quota during initialization. Keep actual filesystem headroom
and account for transient metadata when sizing deployment storage. The full
objective stays active and unqualified; no production action is implied.
