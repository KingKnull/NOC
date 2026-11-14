# Atlas Sentinel: Linux collection reliability milestone

14 November 2026. This increment verifies the existing Telegraf collection path
through actual ATLAS API/domain code, PostgreSQL and VictoriaMetrics. It does not
implement or certify the proposed native Atlas Sentinel agent.

**Release blocker:** the later [real filesystem exhaustion experiment](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md)
confirmed Telegraf WAL corruption and failed replay after byte exhaustion. Inode
recovery passed for the original fixture. The combined live command exits 1;
these historical outage/restart results do not qualify full-filesystem recovery.

[The isolated WAL candidate follow-up](ATLAS_SENTINEL_WAL_CANDIDATE.md) now
records original-batch recovery in both real exhaustion cases, with 160
reported new metric-instance drops under byte pressure. It is unsigned and
uninstalled. [The latest native-agent audit](AETHER_SENTINEL_AUDIT.md) covers
AETHER SENTINEL's current specification and remaining Linux release gaps.

Follow-up: [collector COMMIT/API crash recovery](ATLAS_SENTINEL_COMMIT_RECOVERY.md)
now has separate-process live evidence from an archived source snapshot, with
actual deferred PostgreSQL commit rejection, API SIGKILL and automatic WAL retry.
This extends the tested cases without changing the historical records below.

## Result and scope

The installed Linux reliability scenario and the controlled detection-to-recovery
scenario passed under the Go race detector. Both disposable labs completed
cleanup. The supported conclusion is limited to the recorded host, versions,
source snapshots and controlled failure cases.

| Component | Exercised profile |
| --- | --- |
| Host | Debian GNU/Linux 13, Linux amd64; normal invoking user |
| Collector | Installed Telegraf 1.40.3, native experimental disk WAL with synchronization |
| Control plane | Actual Go API/domain code in-process; separate SQL requester/reviewer sessions |
| Operational state | Temporary PostgreSQL 17, schema 021, non-owner/non-superuser/non-BYPASSRLS runtime |
| Numeric store | Cached VictoriaMetrics v1.154.0 image, pinned to its local immutable image ID, authenticated private loopback transport |
| Agent transport | HTTPS with an explicitly trusted ephemeral API certificate and verification enabled |
| Test changes | Two-second collection, one-second flush, private temporary revision-separated spool and CA path |

The running operational collector and application deployment are not modified by
the launcher. Each lab creates a random temporary PostgreSQL cluster and database,
private secret files, ephemeral loopback ports and one uniquely named container.
The image is already cached: the launcher uses `--pull=never` and records its ID.
Only its own temporary services and files are removed during cleanup.

## Verified behavior

1. Independently approved Linux configuration produces CPU, memory, filesystem,
   disk-I/O, network, uptime and internal-agent measurements through the actual
   ingestion handler and scoped operator queries.
2. An injected API HTTP 503 prevents admission; an injected HTTP 503 between the
   actual API and actual store produces a delivery failure. Neither failed path
   advances the connector's heartbeat or sample freshness.
3. The test SIGKILLs its collector after failed delivery and observes nonempty
   native WAL files. Restart restores every original metric in the selected
   failed numeric batch, including its values, tags and nanosecond source clocks.
4. Three independently submitted exact batch retries are acknowledged without
   advancing current heartbeat/sample freshness. Batch bytes are preserved.
5. Authenticated raw store export contains the original source samples with exact
   scoped identities and millisecond storage clocks. Values have an explicit
   relative/absolute decimal representation tolerance of at most `1e-12`.
6. Wrong credentials, endpoint-supplied workspace labels, an operator outside the
   collector's site, a rotated old token and a disabled token are rejected. The
   new rotated credential is accepted before disablement.
7. The existing controlled probe scenario separately demonstrates fault → one
   occurrence → gateway acceptance → explicit delivery/engagement callbacks →
   sampled clear → operator assessment → retained incident closure. The probe,
   recipient identities and gateway are controlled lab fixtures.
8. The installed synthetic storage exercise demonstrates managed storage stop,
   inspected resume, original WAL preservation and supervisor-crash containment.
   This uses a synthetic pressure file, not an actual full filesystem.

| Verified metric | Unit |
| --- | --- |
| `telegraf_cpu_usage_idle` | percent |
| `telegraf_mem_used_percent` | percent |
| `telegraf_disk_used_percent` | percent |
| `telegraf_diskio_reads` | operations |
| `telegraf_net_bytes_recv` | bytes |
| `telegraf_system_uptime` | seconds |
| `telegraf_internal_agent_metrics_gathered` | metrics |

This is selected field coverage, not verification of every field offered by each
plugin. Numeric retry checks select schema-valid batches; observed fragments are
retained in the accepted/503 evidence trace. The increment adds no text-only,
inventory or log ingestion contract. Matching selected samples does not prove
that the entire queue is empty or establish its oldest queued event.

## Source review clarifications

A follow-up source review distinguishes existing controls from live qualification:

- Ingress rejects clocks more than one minute ahead of server time and samples
  older than 24 hours. These bounds cannot establish that an authorized endpoint
  reports truthful measurements or that its clock is accurate within that window.
- The API limits the JSON body to 256 KiB, each batch to 100 metrics and 2,000
  numeric samples, and each metric to 32 tags and 128 fields. Tag values are
  bounded and only approved tag names are retained. Durable workspace/collector
  admission budgets enforce attempted sample/byte rates and active-series limits.
  They do not establish measured fleet replay capacity or global concurrent-request
  limits. The ingress parser does not implement gzip decompression.
- A schema-invalid metric rejects the whole batch before store I/O. Text/null
  fields are intentionally omitted from this numeric protocol. Neither behavior
  qualifies malformed-WAL recovery: permanently rejected backlog needs explicit
  preserved-batch diagnosis and authorized disposition, not endless retry or
  silent deletion.
- Ingress checks the current credential and approved binding before store I/O
  and again before the operational commit. Unit tests exercise rotation,
  disablement and binding changes during a store write, with operational rollback.
  A store write already in progress can still leave numeric samples behind.
  Actual PostgreSQL commit failure, process crash and HTTP/2 revocation timing
  remain live qualification work.
- Retry freshness uses approved configuration/check/source-clock identities,
  rather than the raw JSON body hash. Preserving bytes in this harness verifies
  unchanged retransmission and its attempted-byte cost. It does not prove semantic
  conflict handling for different values at the same series and storage timestamp.
- VictoriaMetrics samples use float64 and millisecond clocks. The decimal
  tolerance is not an exact uint64 guarantee. Explicit counter-rate rules retain
  decimal uint64 baselines and use integer/rational arithmetic for operational
  threshold decisions; their charts/store samples remain floating-point values.
- A supplied revision label binds admission to an approved definition, but is
  not runtime attestation. Signed configuration alone cannot prove what a host
  administrator is actually executing or whether required inputs remain enabled.
- Telegraf uses an actual loopback TCP/TLS server in the live harness. In-process
  API execution still leaves separate-process failures, deployed Caddy behavior,
  service-user limits and representative connection exhaustion unqualified.

The follow-up targeted Go race command completed with exit 0. It exercised current
unit tests for mid-write binding/credential changes, operational rollback,
strict parsing, template/clock rejection, capacity accounting and exact counter
thresholds. This is unit-test evidence, not rerun qualification of the deployed
collector/store path. Real tmpfs byte and inode exhaustion have since been
exercised in the linked failure report; byte recovery failed. EDQUOT, production
filesystem recovery, malformed-WAL disposition, whole-queue drain, prolonged
replay and fleet load remain open.

## Defects fixed during live execution

- The existing lab identity insert reused one prepared-statement parameter for
  UUID and text values. Separate typed parameters allow real pgx enrollment setup.
- The HTTP test helper compacted `json.RawMessage` during replay, changing the
  original wire bytes and the independent byte-admission calculation. It now
  submits serialized bodies unchanged.
- Go `test2json` splits large output lines into several events. The runner now
  reconstructs complete lines before validating stage JSON, and rejects missing
  endings or cross-test continuations.
- Failed qualification lacked useful safe diagnostics. The runner retains source
  locations, known literal errors and bounded HTTP failure codes without retaining
  dynamic credential-bearing messages or raw stderr.

The final records preserve earlier failed attempts separately. Failures do not
become passing qualification simply because a later attempt succeeds.

## Files created and modified

| File | Change |
| --- | --- |
| `backend/internal/platform/linux_collector_live_test.go` | Opt-in actual Linux input, durable outage/restart, source-clock, store-query and credential/site negative scenario |
| `backend/internal/platform/linux_collector_evidence_test.go` | Regression checks for unchanged retry bytes, complete original replay, exact scope/clocks and bounded decimal precision |
| `backend/internal/platform/monitoring_loop_live_test.go` | Correct prepared-statement identity types and preserve serialized retry bodies |
| `scripts/qualify-linux-collector.py` | Linux evidence validator using the shared bounded runner, complete trace, current source/executable binding and explicit units/precision |
| `scripts/qualify-monitoring-loop.py` | Shared scenario selection, fragmented-output reconstruction, safe diagnostics and opt-in live race execution |
| `scripts/run-collector-lab.py` | Reproducible disposable lab, cached immutable image selection, private secret files and checked cleanup |
| `tests/integration/test_linux_collector_runner.py` | Eight adversarial synthetic evidence cases; no live qualification claimed |
| `tests/integration/test_monitoring_loop_runner.py` | Fragmentation/incomplete-line/cross-test and secret-diagnostic regression cases; 25 cases total |
| `docs/ATLAS_SENTINEL_AUDIT.md` | Link to this follow-up while preserving initial audit conclusions |
| This runbook | Actual completion status, reproduction commands, evidence and remaining work |

No production endpoint, dependency, database migration, collection backend or
architecture decision is introduced by this increment.

## API contracts used

All paths already exist in the repository. Enrollment/configuration operations
use operator sessions, current workspace/site authorization, CSRF, version checks
and independent approval. The agent metric request uses a connector-scoped token;
the server resolves workspace and asset association.

| Operation | Existing contract |
| --- | --- |
| Create collector and asset | `POST /api/v1/workspaces/{ws}/connectors` and `/assets` |
| Propose/review collector | `POST /api/v1/workspaces/{ws}/connectors/{id}/collector-propose` and `/collector-approve` |
| Retrieve approved export | Operator-scoped `GET /api/v1/workspaces/{ws}/connectors/{id}/collector-config` |
| Submit numeric telemetry | `POST /api/v1/ingest/{connector}/telegraf`; exact JSON batch and nanosecond source clocks; successful store/domain acceptance returns 204 |
| Query scoped series | `GET /api/v1/workspaces/{ws}/connectors/{id}/telemetry?metric=...` |
| Rotate/disable credential | `POST /api/v1/workspaces/{ws}/connectors/{id}/rotate-credential` and `/disable` |

Store writes and operational commits remain separate transactions. At-least-once
delivery and deduplication do not become an exactly-once or atomic cross-system
guarantee. Original clocks cannot substitute for current source health.

## Reproduce

Use a socket-enabled Linux build host with PostgreSQL 17 executables, Docker
access, installed Telegraf 1.40.3, Go 1.26.10 and the cached VictoriaMetrics image.
Set `NOC_GO` to your Go executable if needed. `NOC_PG_BIN`, `NOC_TEST_TELEGRAF` and
`--vm-image` select the declared installed versions; the Go scenario checks the
required PostgreSQL/schema and Telegraf versions rather than accepting arbitrary
substitutions. Always choose a new evidence filename.

```bash
python3 scripts/run-collector-lab.py --run --race \
  --scenario linux-reliability \
  --evidence artifacts/verification/my-linux-reliability-001.json

python3 scripts/run-collector-lab.py --run --race \
  --evidence artifacts/verification/my-monitoring-loop-001.json
```

Without explicit `--run`, the launcher creates no services. Exit zero requires the
exact uncached Go test and package pass, validated connected stage evidence,
unchanged source/executable identities, and successful lab cleanup. A skipped test
cannot qualify the path. `.lab.json` records image identity, launcher source and
cleanup separately; both the scenario record and lab profile must be reviewed.

For the separate synthetic managed-storage check:

```bash
python3 scripts/smoke-collector-storage.py \
  --report artifacts/verification/my-storage-001.json \
  --log artifacts/verification/my-storage-001.log
```

## Verification records and remaining work

Final installed records:

- [Machine-readable milestone summary](../artifacts/verification/atlas-sentinel-linux-milestone-001.json)
- [Linux host reliability under race](../artifacts/verification/sentinel-linux-reliability-race-002.json)
- [Its disposable lab profile](../artifacts/verification/sentinel-linux-reliability-race-002.json.lab.json)
- [Controlled detection-to-recovery under race](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json)
- [Its disposable lab profile](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json.lab.json)
- [Installed synthetic storage exercise](../artifacts/verification/sentinel-linux-storage-attempt-001.json)

Evidence file digests are pinned below. Verify transferred files against these
digests using a trusted copy of this document. Hashes detect changed bytes;
they are not evidence signatures, an artifact archive or current-source qualification.

| Record | SHA-256 |
| --- | --- |
| [atlas-sentinel-linux-milestone-001.json](../artifacts/verification/atlas-sentinel-linux-milestone-001.json) | `4a22407245e14a9d872613f6be90793cc1eb9e3cec582babd817ccd80262f9f3` |
| [sentinel-linux-reliability-race-002.json](../artifacts/verification/sentinel-linux-reliability-race-002.json) | `f14f04f90c85b8cb4d8b61e7df9fa48052bce4a9b9f0afedcbb9d76ff7702aa5` |
| [sentinel-linux-reliability-race-002.json.lab.json](../artifacts/verification/sentinel-linux-reliability-race-002.json.lab.json) | `3af506b5d90b9dbadef2946b2d68278883abe98460a96eb5547251590fadf256` |
| [sentinel-linux-monitoring-loop-race-001.json](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json) | `4a9691e62b6b04d5902822c11a7a7008ea025ac9b7d9e2fa3da85bee71fbf9f3` |
| [sentinel-linux-monitoring-loop-race-001.json.lab.json](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json.lab.json) | `0ae5fb000003dacf163557c4a040c0cf7490c959659ccda9d6190cb88c8998e0` |
| [sentinel-linux-storage-attempt-001.json](../artifacts/verification/sentinel-linux-storage-attempt-001.json) | `ce21d534771130f9e88b314f63d2a0f375edab220f5b70ea5284437135f314f4` |
| [sentinel-linux-backend-race-002.jsonl](../artifacts/verification/sentinel-linux-backend-race-002.jsonl) | `9a25b3dcbf8da9c8aac866f9ba99c7a0cc4870699d806aaf42507ea988072e90` |

The 33 Python evidence cases, three new Go regressions, Go vet and API/worker/CLI
builds passed. The first full backend race run hit its cumulative five-minute
package deadline after 462 passing tests and seven skips, with no individual test
failure or race report. The [larger-deadline backend race log](../artifacts/verification/sentinel-linux-backend-race-002.jsonl)
contains 873 passing test/subtest events and 12 skipped tests. Every backend
package has a terminal pass or no-test skip, with no test failures or race reports.
The command wrapper exited 143 while its Go child continued to completion; this
is evidence of package results, not a zero-exit full-suite command.

The 12 skipped test names and their declared gates in that larger-deadline log:

| Test | Missing opt-in/dependency |
| --- | --- |
| `TestBackupLivePGXExportedSnapshotRestoreAndTamper` | `NOC_TEST_ADMIN_URL` |
| `TestAlertBatchLivePGXSavepointsRetryAndAuthority` | `NOC_TEST_ADMIN_URL` |
| `TestStorageLiveGnuPGIndependentKeyRecoveryAndIntegrity` | `NOC_TEST_GPG` |
| `TestCollectorNativeDiskBufferCrashRecovery` | `NOC_TEST_TELEGRAF` |
| `TestConsoleLivePGXBrowserKeyboardReloadAndAccessibility` | Explicit disposable console-lab opt-in |
| `TestInstallationLivePGXCensusStoredCaptureAndCurrentAccess` | `NOC_TEST_ADMIN_URL` |
| `TestLinuxCollectorReliabilityLiveInstalledComponents` | Explicit disposable collector-lab opt-in |
| `TestMonitoringLoopLiveInstalledComponents` | Explicit disposable collector-lab opt-in |
| `TestDutyReplacementLivePGXAtomicCutoverRollbackAndWithdrawal` | `NOC_TEST_ADMIN_URL` |
| `TestPagingReconciliationLivePGXRollbackRetiredCallbacksAndIdentity` | `NOC_TEST_ADMIN_URL` |
| `TestPreservationLivePGXCurrentHoldsSharedSnapshotRawRestoreAndTamper` | `NOC_TEST_ADMIN_URL` |
| `TestRecoveryLivePGXQuarantineAccessRollbackAndRetry` | `NOC_TEST_ADMIN_URL` |

The first run timed out before reaching the latter five tests; seven was its
observed skip count, not the expected skip count of a completed suite. The two
collector scenarios have separate opt-in passing live records above. None of
the other skipped live scenarios is qualified by either broad race log.

Concurrent work has changed files since the live runs. Their before/after source
and executable checks passed during execution, but these historical records do
not qualify the current shared tree. The summary records subsequent source drift
and hashes the evidence files. Local verification artifacts are gitignored;
retain them separately when transferring this handoff.

Native Sentinel identity/enrollment, agent mTLS/certificate lifecycle, signed
configuration/polling, Linux service/process/package inventory, Windows, release
packaging and actual footprint benchmarks remain implementation work. Generic
inventory/heartbeat ingress still has its development-only production boundary.

Actual production OIDC, the deployed Caddy/API/worker topology, service-user and
systemd operation, actual disk exhaustion/power loss, hard quotas, oldest-backlog
measurement, sustained outage/drain budgets, supported-estate detection and
independent recipient acceptance remain unqualified. `production_ready` and
`full_g1_accepted` remain false in every installed record.
