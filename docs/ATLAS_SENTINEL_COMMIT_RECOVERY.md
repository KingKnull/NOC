# Atlas Sentinel: collector commit and API crash recovery

14 November 2026. The existing Telegraf → ATLAS → VictoriaMetrics path passed
two additional live failure cases under the Go race detector. This extends the
[Linux milestone](ATLAS_SENTINEL_LINUX_MILESTONE.md); native Sentinel identity,
mTLS and enterprise production qualification remain open.

The subsequent [real filesystem exhaustion experiment](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md)
found WAL corruption and failed byte-exhaustion recovery. This report's successful
commit/crash retries do not close that separate release blocker.

## What passed

The API ran in separate test executable processes using the actual application
handler, authorization, ingestion and PostgreSQL transaction code. Installed
Telegraf 1.40.3 sent two explicitly synthetic metrics through trusted HTTPS and
its synchronized native disk WAL. PostgreSQL 17/schema 021 ran with a non-owner,
non-superuser, non-BYPASSRLS application role. The disposable numeric store used
the cached VictoriaMetrics v1.154.0 image with authenticated private transport
and configured 1 ms deduplication.

| Failure | Observed behavior |
| --- | --- |
| PostgreSQL rejects `COMMIT` after VictoriaMetrics acceptance | A deferred constraint trigger raises SQLSTATE `23514` during the actual commit. The API returns HTTP 500. All 51 catalogued workspace tables remain unchanged; the separate attempted-write admission reservation remains charged. Original samples are independently exported from VictoriaMetrics before retry. |
| API receives SIGKILL after VictoriaMetrics acceptance | A test-only wrapper pauses after the actual store response and before the operational transaction begins. The parent observes the acceptance barrier, kills and reaps the API process, then independently exports the original stored samples before retry. It restarts the API with the same trusted TLS identity and PostgreSQL state. Workspace records and freshness remain unchanged after the crash. |
| Automatic retry after either failure | Telegraf restarts from its nonempty disk WAL and resubmits the original two-metric batch. The API acknowledges it. Operational heartbeat/sample clocks equal the original source timestamps, rather than the retry time. |
| Three further exact retries per case | Each receives HTTP 204. Complete operational snapshots remain unchanged. Authenticated store exports contain one logical sample per original series/millisecond timestamp with the original values. |

Five API processes and five collector processes were started and reaped. The
exact live Go test, its package, the disposable-lab launcher and the outer frozen
source launcher all completed successfully with exit 0. PostgreSQL/database/role
and container cleanup passed. No skipped test qualifies this run.

Snapshots enumerate every public table with a `workspace_id` column. They exclude
only `telemetry_admission_buckets` and `telemetry_series_registry`, whose retained
attempt costs are checked separately using SQL balances, clocks, series counts,
the configured policy and original byte/sample cost. This is an operational
rollback assertion, not a claim that an attempted write has no durable metadata.

## Source and evidence preservation

The outer launcher copies the Go/SQL module, Python scripts and declared lab
configuration into a private source snapshot. It verifies the original files
did not change during copying, archives those exact bytes, then runs the lab from
the copy. Before/after qualification checks bind source and tool identities;
the outer launcher also checks its own identity and the snapshot after execution.
Concurrent edits to the shared tree therefore cannot change the tested source.

The accepted source manifest is
`40139b1f151f6612d5081fba19db33ce74112acbe5308c436dd36c41d5743cc8`.
The snapshot record includes the complete archived-file manifest. The qualification
record includes the selected build/runner manifest and actual executable hashes.
The archived snapshot contains uncommitted changes present at capture time; it
does not imply that the current shared tree or a Git HEAD has been qualified.

Retain all four files together. These local artifacts are gitignored. SHA-256
pins provide byte integrity through a trusted copy of this report; they are not
release signatures or a substitute for an organization-owned artifact archive.

| Artifact | SHA-256 |
| --- | --- |
| [Qualification record](../artifacts/verification/collector-commit-recovery-attempt-003.json) | `5eb0f97cb474cf8a6704b38195c60ce3205b73ae20db20f96844390260a76d9c` |
| [Disposable component/cleanup profile](../artifacts/verification/collector-commit-recovery-attempt-003.json.lab.json) | `9e8dee68b10dee1da3f352a4ba79098b0a141c0e555bbb36046975840411ad0a` |
| [Frozen source and outer-runner record](../artifacts/verification/collector-commit-recovery-attempt-003.json.snapshot.json) | `0d1b3afb4efa49b0ed4d4c42f3bd841842e4c3099251dce5043db9001bec07fa` |
| [Exact archived source](../artifacts/verification/collector-commit-recovery-attempt-003.json.source.tar.gz) | `b2a713eed588b68871d43e016719b56f82e0fd829d7253a21af8798ea98a1e81` |

The first attempt could not inspect Docker inside the sandbox and did not run a
qualification test. The second live attempt failed because Telegraf's default
precision rounded the supplied timestamps. The corrected fixture explicitly sets
`precision = "1ns"`; an independent installed-collector exercise confirmed exact
preservation with that setting. Both earlier attempts remain separate failed
records. Production collector defaults were not changed.

## Implementation and verification

| File | Change |
| --- | --- |
| `backend/internal/platform/collector_commit_live_test.go` | Separate-process HTTPS API helper, actual deferred-commit failure, API SIGKILL, Telegraf native-WAL retry, complete operational/attempt snapshots and raw store export checks |
| `scripts/qualify-collector-commit.py` | Reuses the bounded existing runner; independently validates stage identity, original bytes/clocks, exports/deduplication, admission debits, rollback and child cleanup |
| `scripts/run-collector-commit-lab.py` | Consistent source capture, exact source archive, bounded outer runner and checked snapshot/component results |
| `scripts/run-collector-lab.py` | Adds the `commit-recovery` scenario to the existing disposable launcher |
| `tests/integration/test_collector_commit_runner.py` | Eight adversarial synthetic evidence/archive tests; these unit fixtures qualify no live system |
| This report and the Linux milestone | Actual outcomes, artifact pins, reproduction and remaining limits |

Existing operator connector/asset creation, proposal, independent approval and
configuration export contracts are reused. Telemetry still uses
`POST /api/v1/ingest/{connector}/telegraf`; authentication resolves workspace/asset
association server-side. Failure injection is confined to test code and temporary
database objects. No production endpoint, schema migration or dependency changed.

Executed checks: the opt-in live scenario under race with clean exit 0, eight new
Python evidence/archive tests, 25 shared runner regressions, Go vet, Python
compilation, scoped whitespace checks and evidence/archive/link integrity checks.
The initial unconfigured Go invocation compiled the new test code and skipped its
opt-in scenarios; it is not live acceptance evidence. This targeted successful
run does not retroactively qualify the older full-suite command that exited 143.

## Reproduce

Use an ordinary Linux user with PostgreSQL 17 executables, installed Telegraf
1.40.3, Go 1.26.10, Docker access and the cached VictoriaMetrics image. The lab
uses new private temporary services, a random loopback port and a unique container;
it never pulls an image or changes an operational collector/database/deployment.

```bash
python3 scripts/run-collector-commit-lab.py --run --race \
  --evidence artifacts/verification/my-commit-recovery-001.json

python3 -m unittest discover -s tests/integration \
  -p 'test_collector_commit_runner.py'
```

Always choose a new evidence basename. Qualification requires the scenario JSON,
lab profile and snapshot record to pass together; a preserved partial log or
nonzero top-level command cannot qualify the path.

## Remaining limits

This is bounded recovery with unchanged approved configuration and credentials.
The two stores still commit separately. If the collector never retries, its
backlog expires, or a retired configuration/credential blocks delivery, numeric
samples can remain without their operational projection. There is no new durable
cross-store outbox, exactly-once guarantee or general orphan reconciliation.

The controlled input is `usage_idle=42.5` and `metrics_gathered=2`, both exactly
representable as float64. It does not prove host collection or real agent health.
Source clocks remain nanoseconds in request/operational evidence; VictoriaMetrics
timestamps remain milliseconds. Exact uint64 storage, conflicting values at the
same series/timestamp and nanosecond collisions remain outside this test.

Production OIDC, Caddy, service-user/systemd limits, HA, HTTP/2 revocation timing,
database/storage power loss, ENOSPC/EDQUOT/inode exhaustion, WAL corruption,
whole-queue drain, sustained fleet replay and signed enterprise releases remain
unqualified. `production_ready` and `full_g1_accepted` remain false.
