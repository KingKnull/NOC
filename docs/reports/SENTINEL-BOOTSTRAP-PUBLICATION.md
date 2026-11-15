# Initial queue publication recovery — SEN-STORAGE-007

15 November 2026. Initial state/key/marker implementation **IMPLEMENTED**,
verification **PASSED** for the source-bound component and kernel scopes below.
Arbitrary installed bootstrap syscall interruption and filesystem estate remain
**UNQUALIFIED**. Existing enrolled pressure compatibility alone is
**PILOT_VALIDATED**. Complete SEN-STORAGE-007 and ENG-002/Linux/platform remain
**IN_PROGRESS / PARTIAL / UNQUALIFIED**; blocker **NONE** for continued development.
No migration, new API/store/dependency or production operation.

[Plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md),
[ADR-027 design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) and the prior
[log report](SENTINEL-LOG-PUBLICATION.md) retain the broader recovery requirements.

## Change and security

Created shared `backend/internal/spoolpublish/bootstrap.go` and its tests,
`backend/internal/sentinel/bootstrap.go`, `bootstrap_test.go`,
`bootstrap_kernel_test.go`, `backend/internal/logcollector/bootstrap.go` and
`bootstrap_test.go`, the bootstrap probe fixture, syscall runner and evidence
parser tests. Modified metric `outbox.go`, typed `records_outbox.go`, log
`store.go` and the existing pressure runner. Existing task/status/audit/plan/
design/README/storage runbook/build history now record this increment; inherited
unrelated changes are preserved.

Before publishing an initial file, startup writes/fsyncs a complete private
`bootstrap-pending-v1.json` bundle through an O_TMPFILE inode, exclusive
unprivileged proc-fd link and directory fsync. Its exact initial file bytes and
owner binding carry a domain-separated HMAC-SHA256 under the proposed queue key.
Metric state holds its new key/producer; typed state and initialized marker share
the caller's persistent producer; logs bundle buffer key and empty namespace
state. Owner validators require initial sequence1, no receipt/ACK, empty log
positions/active map, expected identity and allowed capture history/marker/key.
Metric/typed/log domains remain separate; the endpoint's tenant/site binding
continues to come from authenticated enrollment and server-side authorization.

Recovery first validates the entire intent and directory without mutation. The
lock path must name the exact owned private regular single-link locked inode and
must be empty. Only the bundle's initial files, pending intent, optional matching
completion seal and lock are admitted. Every existing file must equal its exact
initial bytes. Unknown legacy staging, telemetry originals, prior accounting,
changed files, foreign bindings, invalid owners, unsafe files and corrupt bundles
fail preserved. Scans use batches of64; there is no recursive scan or queue reset.

Recovery publishes only missing initial bytes and never overwrites existing
files. After all files are synced, it publishes/fsyncs permanent
`bootstrap-complete-v1.json`, authenticating the exact intent/key hashes. Pending
intent removal and directory fsync happen before accounting or collection can
start. Completed queues validate the seal under their actual owner/key. The seal
never authorizes rebuilding missing state/key/marker, including a drained queue.
Legacy finished queues without seals retain their existing validation; unknown
legacy initialization cannot be converted into a new queue.

The bundle temporarily duplicates private key material under the existing0600/
owned0700 boundary. Stopped bundles/keys remain private in disposable labs;
exported evidence contains hashes, file sizes and nonsecret metadata only.
A key-owning endpoint administrator can forge local files; HMAC is not remote
attestation or forensic source-truth proof. No plaintext telemetry transmission,
root helper, management interface, arbitrary execution or production fault switch
is added. Unsupported anonymous publication fails without an unsafe fallback.

Existing checkpoint, encrypted-original, receipt and operational accounting
formats remain. API contracts stay the existing native metrics/logs/typed-record
submission and heartbeat/configuration contracts, including durable matching
receipts and current authorization. Log shared-collector ingestion remains
unchanged. PostgreSQL, VictoriaMetrics and VictoriaLogs integration is reused.
Old binaries refuse the new seal/intent directory entries; downgrade requires a
reviewed compatibility procedure, not deletion of those fences.

## Executed verification

| Evidence | Actual scope/result |
| --- | --- |
| crashes003 |170 SIGKILL/reaped cases:97 initial and73 recovery boundaries across metrics, typed software and standalone logs; every case reopens with exact initial identity/bytes, zero events/initial sequence or empty cursor maps, validated completion seal and stable second restart |
| kernel001 |Six actual byte/inode ENOSPC cases on existing non-root private32MiB/512-inode tmpfs; failed recovery preserves intent/key/state/lock and resumes exact never-used identity after pressure release; zero skips |
| native003 |580 race test/subtest pass events and five named environment exclusions; scoped vet/native build exit0 |
| platform001 |Three API enrollment/mTLS lifecycle/accounting race tests, zero skips; scoped vet/API/native builds exit0 |
| installed001 |Two actual enrolled native/mTLS/non-owner PostgreSQL30/VictoriaMetrics byte/inode recovery regressions, three pass events/zero skips |
| families001 |Six actual enrolled log/software/FIM byte/inode native/mTLS/non-owner PostgreSQL30 cases, seven pass events/zero skips; actual VictoriaLogs for file logs |
| checkpoints001 / logs001 |124 existing metric/typed and142 log checkpoint publication/recovery SIGKILL cases pass again on current readers; exact originals/receipts/cursor/history preserved |
| parsers002 / publication-parsers001 |Three bootstrap matrix/evidence-negative tests and seven existing publication/log compatibility parser tests pass |
| cleanup001 |Owned PostgreSQL verified/stopped, socket removed, zero disposable databases/runtime roles/owned native/probe children; all runner-owned containers absent |
| source-alignment001 |All eight final captures match all465 current non-cache backend file identities; no current product-source drift |

Creation/write/partial-write/file-sync/link/directory-sync/close boundaries are
observed for pending intent, each initial state/key/marker file and completion
seal. Cleanup covers before unlink, after unlink and removal-directory sync.
Recovery starts from a separately killed/fsynced pending intent and interrupts
all later publication/cleanup boundaries again. Before the first intent link,
no persistent key/producer exists to preserve and no event was admitted; later
boundaries retain exact key/producer/namespace and file bytes. Fixture observations
and overlays exist only in frozen test sources, never in the product executable.
Native unit tests also exercise Sentinel-bound and standalone log bootstrap,
partial file subsets, exact first admission/normal receipt/restart, previously
used/foreign/advanced/corrupt states and byte-for-byte failed-inspection retention.

The five native exclusions are `TestSoftwareInventoryActualHostComparison`,
`TestNativeQueueStoragePressure`, `TestCheckpointKernelRecovery`,
`TestLogCheckpointKernelRecovery` and `TestBootstrapKernelRecovery`.
The new bootstrap test executes separately in kernel001; installed001/families001
execute actual enrolled pressure regressions. Prior checkpoint-kernel/native
pressure evidence remains historical and is not silently requalified by a skip.
Actual package-manager host-comparison qualification remains separate.
Earlier full-backend race failures remain **FAILED/incomplete**; this is a scoped
race result, not a passing full backend suite.

All final required runners/commands exit0 with no supervisor timeout and reaped
children. Installed API/domain is embedded in the lab; native agents and store
processes are real. These regression pilots verify normal initialization and
settled pressure/restart/receipt compatibility, not an arbitrary syscall kill
inside an uninstrumented installed bootstrap. They do not establish a standalone
API/proxy/network/fleet or production filesystem estate.

## Retained failed and intermediate attempts

`native001` found that delivery enumeration had not admitted the new completion
seal: startup succeeded, but metric Next/typed Peek failed integrity checks.
Both consumers now recognize the authenticated seal, and native002 passed483
race events/four exclusions before the expanded final580-event suite.
`direct001` retained a log test-helper name compilation error; direct002 passes75
bootstrap race events, including the corrected log tests. No security requirement
was relaxed to pass these checks.

`crashes001` retained170 successful reopen/identity/initial-byte observations but
failed its stability assertion because it compared the intentional accounting
revision writes across clean reopen byte-for-byte. The corrected check compares
exact initial state/key/marker/seal files and owner-validated ledger reopen;
crashes002 passes170 cases. Final crashes003 adds explicit never-used state/seal
checks and archives both exact uninstrumented sources and the observed overlay.
`parsers001` incorrectly demanded a metric sequence from the first sorted log
case, whose schema has cursor maps. Parsers002 tests the sequence on a numeric
family and retains the failed attempt. These failures are preserved, not erased
or advertised as qualifying results.

## Evidence pins and remaining work

2631 companion hashes pin final/intermediate/failed logs, manifests and
archives. The final original-source archive contains exact uninstrumented inputs;
overlay/source manifests identify every test-only change. Source-alignment001
compares all final non-cache backend identities against the shared tree. Future
source changes require their own verification; hashes identify local artifacts,
not off-host custody, signatures, retention or host-loss durability.

| Artifact | SHA-256 |
| --- | --- |
| [crashes-003.json](../../artifacts/verification/sentinel-bootstrap-crashes-003.json) | `6cd9a2958e2adb520dca1f93d25f4123f706a4e724e8c308c55ee0bd05ceb5fc` |
| [crashes-003-original-source.tar.gz](../../artifacts/verification/sentinel-bootstrap-crashes-003-original-source.tar.gz) | `43267f406589956c2a6120e61db7eb889dcc985e4e55c88f80cdfaf64b34cfe6` |
| [kernel-001.json](../../artifacts/verification/sentinel-bootstrap-kernel-001.json) | `4512d5e2ec73d30fc6412f6884a9e48de89c048c12399eb5f9b44f68c7fac9e0` |
| [native-003.json](../../artifacts/verification/sentinel-bootstrap-native-003.json) | `f6bcdbb43c9d623d2fd6211e8409ad42d06ee159f25035a4ee37ce66e820356b` |
| [platform-001.json](../../artifacts/verification/sentinel-bootstrap-platform-001.json) | `b6f42986a7c3710ea7810d32594b3b1472e1e16338312c291e7fd7387abf1285` |
| [installed-001.json](../../artifacts/verification/sentinel-bootstrap-installed-001.json) | `153933c44e5c6ce55d98aa9780ddf556627b4917b689920ed69094a4e41d91c1` |
| [families-001.json](../../artifacts/verification/sentinel-bootstrap-families-001.json) | `c6532d7826390afd6a052117128cac624dd62651875e93f3265db5e9f4b5750a` |
| [checkpoints-001.json](../../artifacts/verification/sentinel-bootstrap-checkpoints-001.json) | `f3426187b6a6c88ce98cbba300421f7171308c862c794dc911b7ed6bfcb99ffd` |
| [logs-001.json](../../artifacts/verification/sentinel-bootstrap-logs-001.json) | `eee2662cf0d4aeb33d3b3f14adb5f391f29ea06387060e5db3b5e0468d4ac3cd` |
| [parsers-002.log](../../artifacts/verification/sentinel-bootstrap-parsers-002.log) | `b862c801924ee93bec27dd0130fbcdf88c2cb395a1765ae8113eb4df7133364a` |
| [publication-parsers-001.log](../../artifacts/verification/sentinel-bootstrap-publication-parsers-001.log) | `8cd2ba8ddf4bb68b6a872a4e21ab706112923d212bec4fb8f0a75f668f78df10` |
| [cleanup-001.json](../../artifacts/verification/sentinel-bootstrap-cleanup-001.json) | `4a856d48a0f4f7ceee5587a20e3be1ef8a39ca893bd27be7b621179a6f980826` |
| [source-alignment-001.json](../../artifacts/verification/sentinel-bootstrap-source-alignment-001.json) | `774db71f3459cdbc77d5cc83f99fa485e77a458bce1cbb088cc26cfaa9f0e28c` |
| [final-001.json](../../artifacts/verification/sentinel-bootstrap-final-001.json) | `f87bbf6b9298f6b523316aa413c02fae7ad5d912778bede9508dd951f159316c` |

Next executable action: reproduce interrupted first writes to the existing
locked-inode accounting slots, then implement non-destructive initialization
recovery under separate never-used authority. This increment completes file
state/key/marker setup only; truncating/reinitializing a previously used or
partially initialized accounting ledger is not authorized. Follow with
identity/enrollment/configuration/renewal private writers and their independent
current-generation, CSR/token/key, revision/hash and approval fences.

Arbitrary installed syscall interruptions, all supported filesystems/proc/service
restrictions, actual journald/security/systemd transitions, Linux distro/packages,
whole-network/fleet/failover/resource workloads, signed releases/updates/rollback/
uninstall, Windows/macOS and actual coordinated original/key/SQL/VM/VL recovery
remain release gates. The full objective remains active and unqualified.
