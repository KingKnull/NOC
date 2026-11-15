# Durable typed snapshot refusal accounting — SEN-STORAGE-004

15 November 2026. Implementation **IMPLEMENTED**; verification **PASSED** for the
declared final scopes; qualification **PILOT_VALIDATED** for the bounded Linux
native/mTLS/PostgreSQL loop. Blocker **NONE**. Full ENG-002/Linux/platform remains
**IN_PROGRESS / UNQUALIFIED**. No production operation or database migration.

Software inventory and explicit-file integrity now persist separate refusal
lower bounds in their existing shared typed outbox. Refusal does not advance its
FIFO sequence or replace an admitted original. The existing two preallocated
authenticated slots use the typed queue's independent key/domain binding;
original metric serialization is unchanged. Failed writes/fsync stop the writer
with uncertainty; accounting-close failure propagates to the daemon result.
Startup validates accounting before checkpoint repair, acknowledged-original
unlink or certificate-history adoption. Legacy metadata, unclean sessions and
one-slot recovery disclose gaps; both-invalid/missing-state inspection preserves
evidence. See [plan](../plans/SENTINEL-TYPED-CAPACITY.md),
[ADR-023 extension](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md) and
[operating contract](../sentinel/STORAGE-PRESSURE.md).

## Integration and actual verification

The existing heartbeat accepts optional `records_queue`; operator agent responses
retain `reported_records_queue`. Its optional `typed_capacity_accounting` reports
software and file-integrity snapshot refusals once for the shared stream.
Current mTLS identity/producer/configuration authority, UTC/future bounds,
canonical uint64 strings, same-baseline monotonic counters/last-rejection time and
sticky uncertainty are enforced in the existing contact/audit transaction.
Missing old-agent reporting is unavailable. Update strict receivers first; old
writers are not an accounting-preserving rollback. Collector health keeps its
existing nested queue shape. The console displays counts and limitations beside
the receipt/contact evidence without counting packages or files as lost events.

The installed004 test runs a separate non-root native daemon with actual read-only
dpkg collection and one explicitly configured disposable file. A controlled
typed-route503 leaves control communication available. A one-record logical
queue fills; its reported lower bounds are **29 software snapshots /31 file-integrity
snapshots**, with five503 attempts. Settled SIGKILL and reaping preserve the
encrypted original, producer and counters. Reopening reports one unclean restart
and sticky uncertainty, retaining the baseline and last refusal time. A new
daemon replays the exact original through actual mTLS/non-owner PostgreSQL30 and
protected original storage under unchanged current authority. Separately reviewed
configuration2 then disables both collectors; another daemon continues reporting
the shared accounting. Both restarted daemons exit0, and the stopped local queue
is empty in this run. This is a bounded logical-capacity exercise, not kernel
ENOSPC at the enrolled ingestion boundary or a whole-network outage.

Disabling a collector still fences new acceptance of historical first submissions.
The harness replays before disabling; it does not weaken that existing policy.
Unacknowledged records stay retained when authority is disabled.

| Capture / command | Actual outcome and scope |
| --- | --- |
| native002: four native/control/typed/log libraries, `go test -race`, vet and native build |358 passing test/subtest events; two named external skips excluded. Mixed-category refusal, cancellation/invalid requests, concurrency, overflow, restart, slot corruption/domain rejection, failed write/fsync/close and checkpoint preservation pass. |
| kernel001: existing isolated non-root Docker tmpfs runner | Six cases pass with actual byte/inode ENOSPC, SIGKILL/reaped writers and local fixture ACKs. Software cases additionally retain typed refusal/gap accounting. All exits0; zero skips; owned container absent after cleanup. No enrolled-store claim for these cases. |
| platform004: `go test -race ./internal/platform -run '^TestSentinel'` |89 passing test/subtest events,13 named external skips excluded; current mTLS/API persistence, malformed/regressing/omitted/wrong-lane/future/producer/configuration/revocation negatives and ordinary receipt preservation pass. Scoped vet/API/native builds pass. |
| installed004: new required actual native/PostgreSQL test | One pass, zero skips, runner/Go/build/vet exit0, no timeout, reaped children;823 frozen inputs unchanged. |
| Full `go vet ./...` on installed004 source | Exit0. This is static analysis, not full backend regression qualification. |
| Shared-tree frontend |196 tests/zero skips, typing and build pass; nine focused Sentinel tests pass. Build retains the existing large-chunk warning. Input identities were captured after execution, not a pre-run archive. |
| Python schema/parser/API suite in private workspace scratch |29 tests/zero skips pass. No schema change is introduced; upgrade checks are regression fixtures. |
| Isolated API regeneration, parser/help, formatting/diff | Only SentinelAgent/Heartbeat and the two typed schemas change; paths unchanged. Parser/help and scoped diff checks pass. |

The native skips are `TestSoftwareInventoryActualHostComparison` and
`TestNativeQueueStoragePressure`; the separate actual dpkg pilot and kernel
capture establish only their declared evidence, without treating skips as passes.
Platform skips are `TestSentinelLogPostgresDurableReceipts`,
`TestSentinelExpiryPostgresAutomaticPendingRecovery`,
`TestSentinelExpiryPostgresLostIssuanceRetainsBacklog`,
`TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences`,
`TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`,
`TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay`,
`TestSentinelRenewalPostgresVictoriaStoresCrashReplay`,
`TestSentinelMinimumBandwidthInstalled`, `TestSentinelStoragePressureInstalled`,
`TestSentinelExpiryPostgresApprovedLostIssuanceRecovery`,
`TestSentinelExtendedReplayInstalled`,
`TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences`, and
`TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal`.
The final installed004 runs the last path independently with zero skips.

## Files and retained failures

Created: native `typed_capacity.go`/`typed_capacity_test.go`, platform
`sentinel_typed_capacity.go`/`sentinel_typed_capacity_test.go`/
`sentinel_typed_capacity_live_test.go`,
[runner](../../scripts/run-sentinel-typed-capacity.py), plan and this report.
Modified: shared capacity ledger, typed outbox, protocol, daemon, software/FIM
runtime health, heartbeat validation, FIM health fixture, kernel pressure test;
frontend Sentinel evidence/types/tests; source OpenAPI generator and its generated
contract; ADR-023/runbook and existing task/backlog/status/build/audit records.
No new endpoint, dependency, storage service or migration.

Failed platform002 used a null package-list fixture; platform003 omitted the
operator's session on its read. Both remain failed. Earlier uncaptured
platform001 has a failed package log and unknown wrapper exit; it is not qualified.
Installed001/002 omitted the required disk reserve and never started a valid
daemon; their timeout assertions remain failed. Corrected fixtures validate
before startup and fail immediately if the child exits. API001's two schema
fixtures used full default `/tmp` and hit real PostgreSQL ENOSPC; API002 passed
all29 in private workspace scratch. No shared scratch was cleaned and no product
security/storage bounds were weakened. Passing installed003 precedes the final
shutdown-error propagation correction; installed004/native002 cover that change.

Platform004's archived harness and daemon differ from final installed004; its
passing API tests qualify its archived scope. The revised installed harness and
daemon shutdown handling have independent final native002/installed004 evidence.
Kernel001's older daemon does not affect its direct queue component scenario.
The final archive identifies the dirty shared source independently of Git HEAD;
unrelated concurrent operator/replay/log work is not assigned release qualification.

## Limits and next action

These are endpoint-asserted refused snapshot attempt lower bounds. They do not
measure distinct source changes, packages/files lost, unread logs or downtime.
Actual typed kernel pressure with enrolled stores, FIM kernel-full behavior,
all-family/fleet/fairness/long-resource tests, supported Linux estate, standalone
API/proxy, signed packaging/update/rollback and coordinated actual keys/originals/
stores/media recovery remain open. Earlier full-backend race failures stay
**FAILED/incomplete**. CPU raw ticks and float64/millisecond VM projection do not
close native aggregate/per-core utilization or exact-counter storage requirements.

Next executable action: implement checkpoint-aware log backpressure/gap accounting
without treating unread retryable bytes as dropped events, then qualify log source
retention/restart and remaining typed enrolled-pressure/fleet/release gates.

## Immutable evidence pins

Local gitignored evidence requires transfer of the referenced artifacts; the
Markdown pins and aggregate detect changed companions but do not provide remote
availability or independent signatures. The aggregate pins73 companions, including
all source manifests/archives, logs and failures.

| Artifact | SHA256 |
| --- | --- |
| [Aggregate](../../artifacts/verification/sentinel-typed-capacity-final-001.json) | `554c5cbd3d895dbee29dc16edf73b1eb11d8fca20f7cb5f031d9f8a56c789d0d` |
| [Final native](../../artifacts/verification/sentinel-typed-capacity-native-002.json) | `fe40f528f96009ce83224a754ff6c03bcb0ca39b943fcbbe08cfb3e83b1be724` |
| [Kernel](../../artifacts/verification/sentinel-typed-capacity-kernel-001.json) | `c5151d127fb66d3542083ceddfe61f83cd9a2a370e09e45dff818521911a8e9d` |
| [API races](../../artifacts/verification/sentinel-typed-capacity-platform-004.json) | `e8a332273af04ebf29081a56349840cb2ee787b48bb49e1a369b7aa5012db354` |
| [Final installed](../../artifacts/verification/sentinel-typed-capacity-installed-004.json) | `17b3d6967ec8eb5c589212d74f27ed79cfa1c898a8bd77976af1ecd4b16e72b3` |
| [Auxiliary](../../artifacts/verification/sentinel-typed-capacity-auxiliary-001.json) | `eac736955b5ce648f5bfeee58bb496a02c88f2d38d7bfcc9ae6ec49efcec4af1` |
| [Handoff inspection](../../artifacts/verification/sentinel-typed-capacity-doc-check-001.json) | `9d1035a2edcaea370bef7f3b84b9ae29dfb4eecf814854812e482b433005a684` |

Handoff inspection verified13 then-existing local links, six primary direct pins,
73 companions, ten archives/8216 file identities and15 owned current inputs.
Final backend/runner identities match current source; only the archived plan
differs, reflecting its closure record. This is inspection evidence, not a new
full-tree or production qualification.
