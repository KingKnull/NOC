# Native aggregate/per-core CPU utilization — SEN-CPU-001

15 November 2026. Implementation **IMPLEMENTED**; verification **PASSED** for
the named component, API and installed scopes; qualification **PILOT_VALIDATED**
for the bounded native/kernel/mTLS/PostgreSQL/VictoriaMetrics path. Blocker **NONE**
for this increment. Full ENG-002/Linux/platform remains **IN_PROGRESS / UNQUALIFIED**.
No database migration, new endpoint/store/dependency or production operation.

## Change and integration

Created `backend/internal/sentinel/cpu_utilization.go`, its unit/kernel tests,
`backend/internal/platform/sentinel_cpu_test.go` and the installed native CPU test.
Extended existing system collection, baseline cleanup in Runner, shared protocol
validation and the receiver in `sentinel_native.go`. Updated the bootstrap test,
existing storage qualification runner/parser, OpenAPI source/generated contract,
[plan](../plans/SENTINEL-CPU-UTILIZATION.md), ADR-026 and operating/task records.
Inherited dirty-tree work is outside this increment's file claim.

The [CPU contract](../sentinel/CPU-UTILIZATION.md) defines `cpu.utilization`,
gauge/percent, exactly one canonical `cpu` dimension and `cpu_utilization` source.
Exact raw uint64 subtraction, arbitrary-width totals and six-decimal half-up
rounding avoid float64 counter cancellation. Guest ticks are not counted twice;
idle/iowait are excluded and steal included. Baseline/boot/reset/read/clock/gap/
topology/budget/publication conditions withhold unsupported percentages.

Reuse existing independently approved configuration, direct mTLS, canonical
`/samples` requests, encrypted endpoint outbox/central originals, durable
PostgreSQL30 receipts and asynchronous VictoriaMetrics projection. The server
recomputes same-event ratios and fences approved source interval/CPU counts.
Negative TLS requests preserve agent state, receipt count and original absence.
Tenant association comes from current authenticated agent authority.
Existing configuration hashes/sample shape remain; receiver-first upgrades are
required. Consistency checking does not attest a compromised endpoint.

## Executed verification

| Evidence | Result and scope |
| --- | --- |
| native002 | 395 library race test/subtest pass events; two excluded environment tests; scoped vet/native build exit0 |
| platform002 | 127 API race test/subtest pass events; 16 named installed exclusions; vet/API build exit0 |
| installed003 | One required race test pass/zero skips; separate actual native daemon, TLS1.3/mTLS, non-owner PostgreSQL30, protected originals and actual VM queries; full frozen vet/API/native builds exit0 |
| auxiliary001 | Eight frozen parser/log-health checks, 23 API checks, byte-stable OpenAPI regeneration and affected Go formatting pass |
| cleanup001 | Zero disposable databases/runtime roles/owned native children, verified owned postmaster stop, absent pidfile and removed socket directory |

Unit cases exercise >2^53 source values, sums beyond uint64, rounding, guest/idle/
iowait, zero ticks, boot/reset/read/cancel/publication/time gaps, core topology/
layout and measurement bounds. The actual-kernel unit test observes 33 rows
(aggregate plus 32 cores). TLS API negatives cover inconsistent/noncanonical/
negative ratios, units/source/labels, missing mode/boot/aggregate, reset, mixed/
long intervals, zero ticks, guest nesting, false coverage and CPU-count excess.

Installed command:
`go test -race ./internal/platform -run '^TestSentinelCPUUtilizationInstalledNativePostgresVMRestart$' -count=1 -timeout=3m -json`.
The existing runner's `--mode cpu` requires an explicit disposable lab, private
password file, absolute actual VM executable and frozen native build. Required
evidence, clean top-level exit, unchanged inputs and zero live skips qualify it;
logs from a failed/timed-out wrapper cannot substitute for completion.

Final installed003 retains three admitted originals, three fresh receipts,
33 aggregate/core VM results, two503 attempts and two lost-ID attempts.
The child is SIGSTOP-confirmed at a checkpoint matching the published sample
count, with no unknown staging, before SIGKILL/reap. Inspection and synthetic
ACKs affect only a stopped copy. Historical percentages/producer/identity/exact
originals and durable receipt identity survive real restart/lost committed reply;
the first new sample omits the process-local CPU baseline. Graceful restart exits0.
Projection values agree with the exact rounded basis within 0.0000005 percentage
points; raw VM projection remains float64/ms, not lossless uint64/ns storage.

Each main capture contains **834 file identities**, including **379 inherited
backend local-cache files** and 455 other captured inputs; these are not 834 Go
source files. Seven main archives and the auxiliary capture retain their actual
bytes. Final installed source is unchanged during execution; product source
matches native002/platform002. The installed-only settled-crash test and parser
are later and are verified in installed003/auxiliary001.

### Exclusions and retained failures

Native exclusions: `TestSoftwareInventoryActualHostComparison` and
`TestNativeQueueStoragePressure`; they are separately guarded actual-host/kernel
tests, not required CPU successes. Platform exclusions:

- `TestSentinelLogPostgresDurableReceipts`.
- `TestSentinelCPUUtilizationInstalledNativePostgresVMRestart`.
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

The required CPU exclusion is executed separately in installed003 with zero skips.
Earlier native001/platform001/installed001 remain retained, not additional
qualification of later test code. Installed002 **FAILED**, exit1, with
`sentinel_queue_integrity` while opening the stopped inspection copy. Its harness
killed immediately on a visible third sample. Interrupted staging/checkpoint
publication is a plausible cause, but the temporary spool was already cleaned;
the exact failing directory state was not captured, so causation is unproven.
Installed003 explicitly qualifies a settled publication boundary and adds safe
metadata-only diagnostics. No unknown staging was deleted and no integrity check
was weakened. This correction does **not** close arbitrary-write crash recovery.
The attempted relative VM-binary invocation was rejected before capture/test
execution; the successful runner uses an absolute executable path.
Earlier full-backend race failures remain **FAILED/incomplete**; scoped passing
results do not supersede them.

## Pinned handoff

The aggregate pins **63 companions**, including all seven main archives/results/
logs, failed002, auxiliary capture, cleanup/setup logs and inspectors. Artifacts
are local gitignored evidence; hashes identify bytes and do not assert remote
publication, signing or custodial retention. Apply qualification only to archived
source, not automatically to a changing shared tree.

| Artifact | SHA256 |
| --- | --- |
| [installed003](../../artifacts/verification/sentinel-cpu-installed-003.json) | `c8bb4c56853fb905a61cc8140ec1c15ae830a5ceb2b0be775c1312b6759ae8fc` |
| [installed source manifest](../../artifacts/verification/sentinel-cpu-installed-003-source.json) | `fab7becaef9f830fdb4c5291a3d18fc844a98ad8e164b3b7cb9507fe9278e28a` |
| [installed source archive](../../artifacts/verification/sentinel-cpu-installed-003-source.tar.gz) | `5f7c1badb43342c16275258790692adf3d4248145c2189814346745d2314931a` |
| [native002](../../artifacts/verification/sentinel-cpu-native-002.json) | `778988e7c6375b3e60b9c83180950cf35eab0d62d3140858d68c5736067c545e` |
| [platform002](../../artifacts/verification/sentinel-cpu-platform-002.json) | `ba417fbc46d7f5b237b1f66a4dfe87aace7472ba5eee89297389a4e7fa25ac2f` |
| [auxiliary001](../../artifacts/verification/sentinel-cpu-auxiliary-001.json) | `0d49e7f16ebf808336aa201a261e4ceaa43aab90ebdbecfff73dccdfe27aa9f1` |
| [cleanup001](../../artifacts/verification/sentinel-cpu-cleanup-001.json) | `791e22792c310b1730f850c85b09004119b60c1cc021117e0d825d1c051ac10c` |
| [failed installed002](../../artifacts/verification/sentinel-cpu-installed-002.json) | `f71d46dc0e6bf548526fa3cfeae428e560e6e80001e78751057d216b636c7df1` |
| [aggregate001](../../artifacts/verification/sentinel-cpu-final-001.json) | `c29b2c7f9c28a1481404fc9dd9e448dc3192dfaad601df379b2b77ca84ab156b` |

## Remaining requirements and next action

This closes native aggregate/per-core percentage collection/validation and one
bounded installed path. It does not qualify all supported Linux distributions,
standalone API/reverse proxy, an entire network outage, fleet/long-replay resource
budgets, production PKI/IdP or actual systemd/security-event producers. Signed
packages/update/rollback/uninstall, full regression and coordinated actual
originals/keys/PostgreSQL/VM/VL restoration remain open. A local-root-reported
configuration hash is not execution attestation.

Next executable reliability action is [SEN-STORAGE-007](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md):
capture deterministic interruptions across private publication boundaries and
design authenticated, non-destructive restart reconciliation. Current unknown
staging fails closed; the successful CPU test cannot be used to claim automatic
recovery from arbitrary filesystem-write interruption. Preserve this gap and
failed002 while continuing the full authorized Linux objective.


The [final handoff inspection](../../artifacts/verification/sentinel-cpu-doc-check-001.json)
checks affected links, direct/companion hashes, all eight source archives and
declared current-source alignment. Its [inspector](../../artifacts/verification/sentinel-cpu-handoff-inspector.py)
is pinned as SHA256 `3ead4387eef2ec273e2e5adce146bed0354ec61e69f348278fd9bcd5107315d3`; this is documentation/evidence integrity, not an additional product test.
