# Atlas Sentinel: Linux collection reliability milestone

14 November 2026. This increment verifies the existing Telegraf collection path
through actual ATLAS API/domain code, PostgreSQL and VictoriaMetrics. It does not
implement or certify the proposed native Atlas Sentinel agent.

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

- [Linux host reliability under race](../artifacts/verification/sentinel-linux-reliability-race-002.json)
- [Its disposable lab profile](../artifacts/verification/sentinel-linux-reliability-race-002.json.lab.json)
- [Controlled detection-to-recovery under race](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json)
- [Its disposable lab profile](../artifacts/verification/sentinel-linux-monitoring-loop-race-001.json.lab.json)
- [Installed synthetic storage exercise](../artifacts/verification/sentinel-linux-storage-attempt-001.json)

The 33 Python evidence cases, three new Go regressions, Go vet and API/worker/CLI
builds passed. The first full backend race run hit its cumulative five-minute
package deadline after 462 passing tests and seven skips, with no individual test
failure or race report. A larger-deadline run is recorded separately; its actual
result must be read before treating it as a passing full-suite check.

Native Sentinel identity/enrollment, agent mTLS/certificate lifecycle, signed
configuration/polling, Linux service/process/package inventory, Windows, release
packaging and actual footprint benchmarks remain implementation work. Generic
inventory/heartbeat ingress still has its development-only production boundary.

Actual production OIDC, the deployed Caddy/API/worker topology, service-user and
systemd operation, actual disk exhaustion/power loss, hard quotas, oldest-backlog
measurement, sustained outage/drain budgets, supported-estate detection and
independent recipient acceptance remain unqualified. `production_ready` and
`full_g1_accepted` remain false in every installed record.
