# Enrolled log and typed kernel-pressure recovery — SEN-STORAGE-006

15 November 2026. Implementation **IMPLEMENTED** for the installed harness and
qualification runner; verification **PASSED** in the declared scopes;
qualification **PILOT_VALIDATED** for six bounded enrolled cases. Blocker **NONE**.
Full ENG-002/Linux/platform remains **IN_PROGRESS / UNQUALIFIED**.
No product behavior, database migration, dependency, endpoint or production operation
was introduced in this increment.

## Implemented work and reused contracts

Added `backend/internal/platform/sentinel_families_pressure_live_test.go`,
[plan](../plans/SENTINEL-LOG-TYPED-KERNEL-PRESSURE.md) and this report. Extended the
existing `scripts/run-sentinel-storage-pressure.py` with guarded `families` mode
and `tests/integration/test_sentinel_pressure_evidence.py` with completeness,
store, kernel and cleanup qualification negatives. Updated task/backlog/status/
build/audit and Sentinel operating records. Inherited changes are outside this
increment's file claim.

Reuses native enrollment/independent approval, mTLS, heartbeat, `/logs` per-item
receipts and `/records` canonical typed receipts; PostgreSQL schema030 operational
state, existing encrypted originals and existing VictoriaLogs projection/search.
The API/domain and fixture reviewers run inside the test process behind actual
TLS sockets; the endpoint is a separate native executable.

All six cases run non-root in an immutable Docker image with a private
**32MiB / 512-inode tmpfs**, logical queue capacity still available. Only that
owned mount is filled until the kernel returns **ENOSPC**. Identity and idle
metric spool remain outside the pressure target. The image ID is
`sha256:9c900dea9e8fb7e16277c179b555cc72d29a352dbc33cff48ad5a0412fd5bfc7`. Actual VictoriaLogs executable SHA256 is
`46aaf57c79c30c81dd047f150fcedff065f182369fb9e65a0de4032f91d40005`.

File logs use two distinct test-authored occurrences with exact non-UTF8/CRLF
bytes. This is file-source evidence, not actual SSH/security-event qualification.
Software reads actual image dpkg inventory; FIM reads one explicitly allowed
file. Only the tested telemetry route gets503; control communication remains
available. A settled writer is stopped before pressure, then resumed.
Byte exhaustion reports durable refusal attempts; inode publication failure
stops explicitly with exit1 without inventing refusal counts. Originals, key/
producer/identity, sequence and log checkpoints are retained. A stopped **copy**
is inspected using the authenticated readers; fixture ACKs walk only that copy.
The inspection identity lock and all close outcomes are checked before restarting
real delivery.

After releasing only test-created pressure files, the same native identity/spool
restarts. One committed receipt reply is deliberately malformed. Exact retries
retain existing durable SQL receipt identity and protected originals. Newly
readable log bytes/new snapshots reach receipts and local ACK progress. Every
case retains one unclean restart and sticky uncertainty; graceful SIGTERM exits0.
Logs also invoke the existing indexing routine and query actual VictoriaLogs,
including foreign-workspace denial. This does not qualify a standalone worker.
The SQL runtime is non-owner/non-superuser/non-bypass-RLS; fixtures clean up their
databases/roles. No insecure TLS or unrestricted endpoint actions are enabled.

## Executed evidence

Final installed003 has **seven passing test/subtest events, zero skips**, all six
complete evidence records, test/runner/build/vet exits0, no timeout, confirmed
container cleanup and **829 unchanged frozen inputs**. Command:
`go test -race ./internal/platform -run '^TestSentinelFamiliesKernelPressureInstalled$' -count=1 -timeout=12m -json`.
Full frozen `go vet ./...` and API/native builds pass. Runner timeouts kill/reap
the owned process group; nonzero exits, truncated/malformed/duplicate observations,
missing cases, skips or unverified cleanup cannot qualify acceptance.

| Case | Retained originals | Reported refusal lower bound | Failure exit |503 requests / lost-ID attempts including503 |
| --- | ---: | ---: | ---: | ---: |
| logs / bytes | 2 | 302 | 137 | 6 / 8 |
| logs / inodes | 2 | 0 | 1 | 1 / 3 |
| software / bytes | 3 | 30 | 137 | 5 / 7 |
| software / inodes | 3 | 0 | 1 | 2 / 4 |
| file_integrity / bytes | 3 | 28 | 137 | 5 / 7 |
| file_integrity / inodes | 3 | 0 | 1 | 2 / 4 |

Logs-byte last blocked range is64–96, with **302 attempts /9664 attempted bytes**;
the first two originals remain distinct despite identical content. Typed byte
counts are **30 software /28 FIM** refused snapshot attempts. Inode cases retain
zero ordinary refusal counts and disclose an uncertain restart after publication
failure. These are attempted observations, not distinct events lost or an exact
source-loss count. All admitted originals are verified centrally; recovered
collection exceeds the retained-original count.

Native001 passes **372** library race test/subtest events, scoped vet/native build.
Its two excluded tests are `TestSoftwareInventoryActualHostComparison` (separate
opt-in host/dpkg comparison) and `TestNativeQueueStoragePressure` (separate
component-only tmpfs harness); installed003 instead executes the six required
new enrolled kernel-pressure cases. Platform001 passes **106** scoped API race
events, vet/API/native builds. Its **15 installed exclusions** are listed below;
the new six-case test runs independently in installed003 with zero skips.
Auxiliary001 passes five frozen Python evidence/parser tests and Go formatting.
Parser-compatibility002 additionally passes seven frozen shared pressure/log-accounting
evidence/API-consumer tests. Its first snapshot omitted the required OpenAPI file
and failed one schema check; failed001 is retained and the corrected five-input
capture supplies that prerequisite without changing any test or product contract.
Product inputs in native/platform captures are unchanged relative to installed003;
the new installed-only test has later inspection-close assertions and is separately
executed in its final source capture. No unrelated frontend suites were needed:
this increment changes no UI/product/API/schema.

Owned cleanup001 confirms zero disposable databases/runtime roles remaining,
verified postmaster ownership, stop exit0, absent pidfile and removed socket
directory. Private cluster state/password is retained locally; credentials are
not exported. Setup and PostgreSQL logs are retained with hashes.

### Exclusions and failures retained

- `TestSentinelLogPostgresDurableReceipts`.
- `TestSentinelExpiryPostgresAutomaticPendingRecovery`.
- `TestSentinelExpiryPostgresLostIssuanceRetainsBacklog`.
- `TestSentinelFamiliesKernelPressureInstalled`.
- `TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences`.
- `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`.
- `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay`.
- `TestSentinelLogAccountingPostgresVictoriaLogsCrashReplay`.
- `TestSentinelRenewalPostgresVictoriaStoresCrashReplay`.
- `TestSentinelMinimumBandwidthInstalled`.
- `TestSentinelStoragePressureInstalled`.
- `TestSentinelExpiryPostgresApprovedLostIssuanceRecovery`.
- `TestSentinelExtendedReplayInstalled`.
- `TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences`.
- `TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal`.

Installed001 failed all six recovery cases because the test held its inspection
identity lock while restarting the real daemon. The daemon correctly refused
with `sentinel_instance_active`. Installed002 then passed all six; installed003
adds checked inspection closes and reruns the final harness. Log provenance is
compared using the existing canonical metadata string, and lost reply IDs map
receipt indexes back to producer occurrence IDs. Container cleanup is not retried
after confirmed removal; successful Docker listing is required to prove absence,
so a daemon error cannot masquerade as removal. Initial disposable PostgreSQL
startup failed because its Unix socket path exceeded107 bytes; a short owned
socket directory fixed the setup. All failures and snapshots remain retained.
Earlier full-backend race failures/timeouts remain **FAILED/incomplete**;
these scoped results do not turn them into a full-suite pass.

## Pinned handoff

The aggregate pins **57** companions, including successful sources/logs,
failed001 and intermediate002. Gitignored artifacts are local handoff evidence;
the hashes below identify their bytes, and do not claim remote publication,
signing or archival custody. Source archive/manifest pins survive working-tree
changes; qualify only the declared archived scope.

| Artifact | SHA256 |
| --- | --- |
| [sentinel-families-pressure-installed-003.json](../../artifacts/verification/sentinel-families-pressure-installed-003.json) | `1842f10c9ff6e8187fd55d9d280afefe7fcb7450d99cf571b3e7993fd088c9c7` |
| [sentinel-families-pressure-installed-003-source.json](../../artifacts/verification/sentinel-families-pressure-installed-003-source.json) | `e6d798e084123204d90c3c9066ff6eafb3feeae098f58a8404b9e3ea5829a6a7` |
| [sentinel-families-pressure-installed-003-source.tar.gz](../../artifacts/verification/sentinel-families-pressure-installed-003-source.tar.gz) | `461cd770963fc6b7f3e9224b246da99984612c19cc5c86d5b329110e6dc69386` |
| [sentinel-families-pressure-native-001.json](../../artifacts/verification/sentinel-families-pressure-native-001.json) | `fb2fed0408bb4b31db17c1912792c2643e7f7dc8eee6d6e639393aec7303c626` |
| [sentinel-families-pressure-platform-001.json](../../artifacts/verification/sentinel-families-pressure-platform-001.json) | `0f0343aef4a3ede44d315efad1ed40c48a6cd810f6e1b6dc1b5775067aee0555` |
| [sentinel-families-pressure-auxiliary-001.json](../../artifacts/verification/sentinel-families-pressure-auxiliary-001.json) | `3e764512e4af9ce0e21aaf092a2db3349502bf6bb3d2eec74dda3704e2e21535` |
| [sentinel-families-pressure-cleanup-001.json](../../artifacts/verification/sentinel-families-pressure-cleanup-001.json) | `d360b419d2aea624e32efea4636edd7aa5de72baa0732c4ed770f07e7d0d0f48` |
| [sentinel-families-pressure-final-002.json](../../artifacts/verification/sentinel-families-pressure-final-002.json) | `9aeab15e589bbd1f40adbca771de8377160ee02585761bf6696e6f69281cdf32` |
| [sentinel-families-pressure-parser-compatibility-002.json](../../artifacts/verification/sentinel-families-pressure-parser-compatibility-002.json) | `b047f64fc21d26739df2f31cee4cff70bc90c3fce3261b49bf59b4c808670f9b` |

## Remaining work

[Storage semantics](../sentinel/STORAGE-PRESSURE.md) and
[log accounting](../sentinel/LOG-ACCOUNTING.md) retain the no-silent-deletion
contract. This closes bounded **enrolled log/software/FIM kernel ENOSPC and
restart** qualification only. It does not qualify journald vacuum/distributions,
EDQUOT, physical filesystem/journal/media/power/host/key loss, whole-network
outage, multi-endpoint failover, long/fleet replay resources, every collector or
supported OS estate. tmpfs survives process restart but is volatile storage.
Signed Linux packages, release/update trust/staging/rollback, actual systemd
estate, security-event mappings, full-regression and coordinated actual
original/key/PostgreSQL/VM/VL restore remain release gates. Authenticated approved
configuration hashes do not attest an endpoint controlled by its local root.

Next executable collector action: the already-recorded native aggregate/per-core
CPU utilization gap—derive percentages only from complete valid counter
intervals, avoid guest-tick double counting, preserve exact raw counters, withhold
values after baseline/boot/reset/gap/unordered time, then qualify the actual
kernel→native→receipt/store path. Do not mark the full Linux objective complete.


The [final handoff inspection](../../artifacts/verification/sentinel-families-pressure-doc-check-002.json)
(SHA256 `163942d9f56801f5ce23997329826e01c8fb29e7d245a3f5dd1ebd70000e29c3`) confirms85 affected-document
links, nine primary pins,57 companions and seven archives/4154 file identities.
Final backend/runner/parser match current source; only the archived plan's status
closure differs. The earlier inspection and compatibility failure remain retained.
