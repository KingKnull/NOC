# Bounded native metric replay — SEN-REPLAY-001

15 November2026. Implementation **IMPLEMENTED**, verification **PASSED** for
the frozen scopes below, qualification **PILOT_VALIDATED** for the two bounded
installed metric cases. Full ENG-002/Linux/platform remains **IN_PROGRESS /
UNQUALIFIED**. No migration, new endpoint/store/dependency or production operation.

## Behavior and scope

[ADR-025](../decisions/SENTINEL_METRIC_REPLAY.md) and
[plan](../plans/SENTINEL-METRIC-REPLAY.md) define two delivery lanes over the
existing encrypted spool. The daemon's startup next-sequence frontier separates
retained history from subsequent admissions. Each lane preserves exact uint64
FIFO order and its failed head. At most eight historical attempts precede a
current-run opportunity; empty/backed-off lanes yield. Independent exponential
retry waits include jitter and are capped at60 seconds. Attempts are paced from
completion at no more than16/sec, without accumulated burst credit. Existing
shared byte budgets, typed dispatch and renewal quiescence remain enforced.
Only an exact durable receipt permits deletion; rejected originals remain.

The receiver preserves the newest accepted sample timestamp/ID and maximum
reported observation across out-of-order samples and older heartbeats. Projection
already fences state updates by sample ID. Console labels and existing OpenAPI
descriptions now distinguish these fields from receipt/contact time. No wire
shape changes. The current-run lane records local admission after startup, not
proof of source-time freshness. Endpoint clock assertions are not device truth.

Created metric delivery/component tests, newest-source helper/TLS tests and the
installed replay harness. Integrated daemon/outbox selection, receiver, console
labels and OpenAPI descriptions; extended the existing storage runner/parser.
Inherited and later shared-source changes retain their independent evidence.

## Executed verification

| Capture | Result and limits |
| --- | --- |
| native002 |349 library race pass events/two named external exclusions; scoped vet/native build exit0. Continuous64 historical/eight current admissions, failed head independence, actual jitter cap, pacing/cancellation, exact originals/restart, uint64 precision and invalid receipt/unknown file preservation. |
| platform001 |76 Sentinel API race pass events/11 named installed exclusions; vet/API/native build exit0. Includes actual mTLS out-of-order exact originals/duplicate receipts, older heartbeat, nanosecond rollover, enrollment, capacity, renewal, logs, software and FIM regressions. In-memory domain fixtures, not installed SQL qualification. |
| installed004 |Root plus recovered/blocked cases: three pass events, zero skips, runner/test/build/vet exit0, no timeout, unchanged captured source and reaped owned writers. Actual separate native process/restart, TLS1.3/mTLS, non-owner PostgreSQL17 schema30 originals/receipts and actual VictoriaMetrics query. Embedded API; bounded system collector profile. |
| auxiliary001 |195 frontend tests/zero skips, typing/build,23 API/four parser tests and byte-stable regeneration exit0 against its frozen source. Later unrelated console/API changes inherit no qualification. |
| backend001 |**FAILED** during full race compilation because the workspace filled; all three commands exit1, zero executed test events. Frozen failed logs remain. The5.2GB disposable Go cache was cleared with tool approval; sources/evidence/spools/keys were preserved. |
| backend002 |Terminal **FAILED**:2172 passing race events/49 exclusions/six configuration-fixture failures; vet/build exit0, no timeout. Corrected issuer/local-log-policy fixtures and current configuration tests pass separately in [configuration component evidence](SENTINEL-APPROVED-CONFIGURATION.md). Historical full-backend result remains failed; no later-source full pass claimed. |

| Installed mode | Offline duration | Historical originals | First current receipt after restart | Historical drain after restart | Native peak RSS |
| --- | --- | --- | --- | --- | --- |
| recovered |31.170s |32 |0.869s, after one historical receipt |12.099s |19,013,632 bytes |
| blocked |31.110s |32 |0.745s, before any historical receipt |11.914s |20,062,208 bytes |

Both streams collect at a configured one-second interval, use8MiB/s shared byte
pacing and admit five offline failed attempts. Historical drain averages about
2.64 and2.69 originals/sec over the declared restart windows; these include
startup, retry and ongoing collection, not isolated maximum capacity. Freshness
is SQL accepted receipt latency, not guaranteed end-to-end detection latency.
The actual historical memory metric is queried after projection. Both cases
retain each original's hash, producer, event and observed timestamp, exercise a
lost committed reply, confirm real receipt deletion before shutdown and compare
the SQL newest-source pair after projection. GOMEMLIMIT64MiB/GOMAXPROCS2 and
128MiB native RSS ceiling remain unchanged.

The resource monitor execs before forking the native child: Linux wait4 otherwise
includes the race parent's inherited pre-exec memory. It validates native executable
identity, measures/reaps that child, forwards termination and uses parent-death
SIGKILL. Monitor baseline must stay below16MiB; the native128MiB gate is unchanged.

## Exclusions, failures and evidence

Native exclusions are `TestSoftwareInventoryActualHostComparison` and
`TestNativeQueueStoragePressure`. Platform exclusions are:

- `TestSentinelLogPostgresDurableReceipts`.
- `TestSentinelExpiryPostgresAutomaticPendingRecovery`.
- `TestSentinelExpiryPostgresLostIssuanceRetainsBacklog`.
- `TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences`.
- `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`.
- `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay`.
- `TestSentinelRenewalPostgresVictoriaStoresCrashReplay`.
- `TestSentinelStoragePressureInstalled`.
- `TestSentinelExpiryPostgresApprovedLostIssuanceRecovery`.
- `TestSentinelExtendedReplayInstalled`, separately executed in installed004.
- `TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences`.

Installed001 fails harness compilation on wrong existing API names. Installed002
fails the original RSS measurement; an isolated fork/exec probe establishes
wait4's inherited-parent discrepancy. Corrected installed003 passes before the
final retry-cap change; installed004 verifies that change. Initial platform001
listener denial and its passing approved rerun remain separately recorded.
No failed or skipped result becomes qualification. Historical full-backend
timeouts/failures remain retained alongside new backend001 ENOSPC failure.

[Aggregate](../../artifacts/verification/sentinel-replay-final-001.json) pins
all retained replay companions, final manifests/archives/logs and exact current
source drift. Each final archive is decoded and checked against its manifest.
Qualification applies to those captured bytes; later shared changes require their
own verification. Artifacts are local gitignored evidence, not signed releases
or externally retained custody.

## Remaining work

This finishes the bounded metric scheduler/freshness slice. Full queue capacity
can still reject new observations with lower-bound accounting. Sustained arrival
must fit reserved service and capacity; preserved failing heads require reviewed
resolution. Hours/fleets, whole-network outages, telemetry-family fairness,
standalone API/proxy, supported estate, security events/systemd/journald, signed
distribution/update/rollback and coordinated actual originals/keys/SQL/VM/VL
recovery remain gates in the full platform plan. Independent minimum-bandwidth,
CPU, log/typed accounting and publication work retains its own reports.

Next executable action: installed signed-configuration/legacy/renewal-before-apply
acceptance from the [configuration report](SENTINEL-APPROVED-CONFIGURATION.md),
then verified deterministic security-event mappings through existing approved log
sources and detection contracts. Historical full-backend failures remain recorded.
