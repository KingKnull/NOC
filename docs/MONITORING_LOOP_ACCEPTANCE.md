# Controlled monitoring-loop component acceptance

15 November2026: **the controlled live component scenario passes all nine stages**
with Telegraf1.40.3, trusted HTTPS, real authenticated VictoriaMetrics and
non-owner PostgreSQL17/schema030. Separate Linux outage/replay, interrupted COMMIT,
full platform database recovery and real-API browser checks also pass their
[declared scopes](reports/ROADMAP-INSTALLED-LOOP.md). These frozen technical labs
do not close GOV-001/full G1, organizational estate, independent human delivery/
review, production identity or coordinated multi-store/release gates.

The earlier [v2 preflight](../artifacts/verification/monitoring-loop-evidence-preflight-021.json)
records denied loopback TCP and absent services; earlier
[transport evidence](../artifacts/verification/monitoring-loop-transport-020.json)
records denied Unix sockets. Those historical failures and unexecuted scopes
remain unchanged, rather than becoming passing evidence retroactively.

The [evidence-integrity increment](../artifacts/verification/monitoring-loop-evidence-021.json) corrects a runner defect: nine ordered stages with empty details could previously pass. The v2 validator requires connected, current-run evidence and fails closed on malformed details. Historical harness records remain evidence only for their original source and scope.

The [Go scenario](../backend/internal/platform/monitoring_loop_live_test.go) uses real Telegraf 1.40.3 → trusted HTTPS application ingress → authenticated VictoriaMetrics, with operational state in disposable PostgreSQL under a non-owner runtime role. Actual event/paging worker functions run in-process. The HTTP target, gateway, requester/reviewer and recipient identities are controlled fixtures. Passing establishes this component path for recorded versions; organizational delivery, IdP, real-device/service recovery, deployment and production acceptance remain unqualified.

## Scenario and allowed conclusions

| Step | Required evidence | Allowed conclusion |
| --- | --- | --- |
| Enrollment | API-issued credential; separate SQL reviewer approves collector/policy; self-approval rejected | Fixture separation works; independent humans and federation remain unqualified |
| Baseline | Actual Telegraf HTTP 200 batch determines complete retained identity tags | This exact controlled measurement is understood |
| Fault | Fresh HTTP 503 samples breach 500 for a four-second sampled window; one occurrence | Controlled server error detected; no service-availability or root-cause inference |
| Paging acceptance | Worker sends one authenticated HTTPS request; test gateway returns 202 | Acceptance only; delivery/acknowledgement absent |
| Replay | Stop Telegraf, send identical serialized failure batch three times via HTTPS; capture retained admission state after every attempt | One occurrence/page; heartbeat/sample clocks and numeric state unchanged; exact sample/byte attempt debits and refill; repeated store writes remain separate |
| Delivery/engagement | Unauthorized callback rejected; separate delivered/acknowledged callbacks; original deadline preserved | Callback processing for fixture recipient; no independently confirmed delivery/human engagement |
| Response | Console acknowledgement establishes eligible owner; incident investigating → monitoring | SQL fixture actions work; source remains firing |
| Numeric clear | Actual HTTP 200 samples satisfy separate four-second window | Same alert recovers; incident remains monitoring without restoration evidence |
| Assessment | Separate HTTP client verifies status/body; evidence-free resolution rejected; assessment retained through closure | Controlled-target recovery observed and scripted assessment retained |
| Store/audit | Real store query validates 503/200 with exact scope; normal telemetry API succeeds; durable audit matches one firing/recovery, two callbacks, four incident transitions | Queryable evidence matches controlled workflow |

The exported configuration changes only for a two-second collection interval, one-second flush and ephemeral trusted CA path. Approved revision/output remain intact; TLS verification stays enabled. The API uses development authentication with SQL sessions, not production OIDC. A test-only one-second store query validates both short-lived states; the unchanged operator query uses a 60-second step and may omit the brief fault. No buffering outage, fallback deadline, store outage, restart/HA, credential rotation, RLS negative isolation, browser or scale acceptance is claimed.

## Disposable prerequisites

Use a socket-enabled host with cached Go dependencies, Telegraf 1.40.3 and dedicated PostgreSQL 17/VictoriaMetrics. PostgreSQL requires a **literal loopback address, explicit port and base database `noc_acceptance_lab`**. Host/database/user/service/options overrides are rejected. The administrator needs database/role creation permissions. The test creates random `noc_loop_*` resources, migrates only that new database, uses a non-owner/non-superuser/non-bypass-RLS runtime and drops the random resources on exit. The administrator's base database is never migrated or seeded.

VictoriaMetrics needs an explicit literal-loopback HTTP origin, disposable data volume, username `noc` and 24+ character password. Its metrics endpoint must identify VictoriaMetrics. Store HTTP is private loopback; API/gateway use trusted HTTPS. Unique connector/asset scope prevents previous-run reuse. Samples remain until the disposable volume is discarded; the runner never deletes production series.

The optional [Compose file](../deployment/monitoring-loop.lab.yaml) supplies only these two dependencies. Select reviewed locally available PostgreSQL 17 and VictoriaMetrics OCI digests through `NOC_LAB_POSTGRES_IMAGE` and `NOC_LAB_VICTORIAMETRICS_IMAGE`. This file has not started here and is not a production topology. Keep its project separate from operational deployments.

Create separate disposable secrets outside tracked source:

```bash
python3 - <<'PY'
import os, secrets
from pathlib import Path
directory = Path('/tmp/noc-monitoring-loop-lab-secrets')
directory.mkdir(mode=0o700, exist_ok=True)
for name in ('postgres', 'telemetry'):
    path = directory / name
    with path.open('x') as stream:
        os.chmod(path, 0o600)
        stream.write(secrets.token_hex(32) + '\n')
PY
export NOC_LAB_POSTGRES_PASSWORD_FILE=/tmp/noc-monitoring-loop-lab-secrets/postgres
export NOC_LAB_TELEMETRY_PASSWORD_FILE=/tmp/noc-monitoring-loop-lab-secrets/telemetry
```

Existing files are preserved. Supply reviewed image digests, then start only the lab:

```bash
docker compose -p noc-monitoring-loop-lab -f deployment/monitoring-loop.lab.yaml up -d
export NOC_TEST_MONITORING_LOOP=disposable-lab
export NOC_TEST_ADMIN_URL='postgres://noc_lab_admin@127.0.0.1:55432/noc_acceptance_lab?sslmode=disable&connect_timeout=5'
export NOC_TEST_MONITORING_TELEMETRY_URL='http://127.0.0.1:58428'
export GOCACHE=/tmp/noc-go-cache
```

The runner loads private files into its child environment without printing passwords or embedding one in the URI. Ensure container identities can read mounted files. Alternative port variables are `NOC_LAB_POSTGRES_PORT` and `NOC_LAB_TELEMETRY_PORT`; update test endpoints accordingly. Existing dedicated lab services can use an encoded URI password or protected `PGPASSWORD`, plus `NOC_TEST_MONITORING_TELEMETRY_PASSWORD`. File values take precedence. Keep these endpoints confined to disposable infrastructure.

## Execute and retain

Use the [runner](../scripts/qualify-monitoring-loop.py) from the project root with a new evidence filename for each attempt:

```bash
python3 scripts/qualify-monitoring-loop.py --run \
  --evidence artifacts/verification/monitoring-loop-lab-attempt-001.json
```

Omit `--run` for socket/tool/settings preflight; it contacts no database or gateway. Exit **0** requires the exact uncached live test/package pass, all nine ordered stages, no skips and successful cleanup. Exit **2** means not executed/preflight incomplete; exit **1** means attempted but failed. Timeout/interruption terminates the Go process group and records failure. After forced termination inspect the dedicated lab for remaining random resources. Failed/skipped runs never qualify the component path.

JSON retains source/migration hashes, timestamps, bindings, alert/page/incident snapshots and validated store results. Tokens/passwords are excluded. This is not signed independent provenance. Retain actual dependency image/version digests and named reviews alongside it before accepting its limited scope. Every result keeps `full_g1_accepted: false` and `production_ready: false`.

## Evidence v2 contract and acceptance criteria

The [runner](../scripts/qualify-monitoring-loop.py) emits `monitoring-loop-run-v2`. Each Go stage emits `monitoring-loop-stage-v2` with exactly `format`, `run_id`, `source_manifest_sha256`, `stage`, `recorded_at` and a nonempty `detail`. The runner generates a fresh 64-hex run identifier; stage UTC clocks must be canonical and ordered within that process's start/finish window. Previous-run stages and v1 records cannot qualify this run.

| Source-level criterion | Verification | Operational limit |
| --- | --- | --- |
| Source identity remains stable | Hash every backend Go file, module manifest/checksum, database SQL file, runner and lab YAML before/after; compare selected Go and Telegraf executable paths/hashes | Before/after comparison is not independent signing or continuous tamper detection; store/database image custody remains a review prerequisite |
| Installed profile is explicit | Require PostgreSQL 17, the current declared schema and complete ordered migration ledger, generated disposable database/runtime role, non-owner/non-superuser/non-bypass-RLS flags and separate approval identities | Standalone runtime-query/grant checks do not prove pgx transport, pooled isolation or RLS row filtering |
| Workflow facts connect | Bind collector/policy fingerprints, asset/connector, sampled rule/windows, occurrence, notification/recipient/deadline, numeric recovery and separately retained incident assessment/closure | Controlled probe/gateway and SQL identities do not establish actual service recovery or human delivery |
| Original input supports sampled windows | Retain complete accepted raw ingress strings with exact UTF-8 size/hash, status, sequence and post-response receipt clock; verify scope and original breach/recovery endpoints | At most 512 frames; evidence is controlled HTTP and internal-agent telemetry, not arbitrary plugin support |
| Replay attempts consume exact credits | Bind three replay frames to their unchanged raw hash/size/normalized sample cost; derive integer sample/byte debit/refill independently from retained workspace/collector clocks and policy; require unchanged series counts | MemoryStore fixture proves validator interoperability only; live PostgreSQL reservation/concurrency qualification remains open |
| Store observations match the resource | Require finite ordered points, the exact approved identity/scope/measurement and both 503/200 values | One-second test query supports short controlled states; the normal 60-second operator query can miss them |
| Invalid or excessive evidence cannot pass | Reject duplicate/nonfinite/depth-over-64 JSON, missing/wrong types, foreign stages, skips, nonzero exits, failed cleanup, changed/unavailable post-run identity; bound stdout to 16 MiB and stderr to 1 MiB during a 360-second runner deadline | Pipe errors terminate the process group; stderr is retained only as consumed byte count/hash, with no raw content; forced termination can leave disposable resources |

The [Go-produced synthetic fixture](../tests/integration/fixtures/monitoring-loop-stage-v2.json) tests actual serialization, normalization and quota accounting against the independent Python validator. Its scope is explicitly **SYNTHETIC**. Mocked runner success is confined to temporary files and its console output is captured by the test; it is never published as installed qualification. Real child-process tests exercise pipe limits and timeout termination without contacting infrastructure.

These criteria govern the harness increment. Full G1 still requires representative supported infrastructure, real identity and paging paths, independent recipients/operators, restart/silence/duplicate failures and named release review. Approval remains open; a component test cannot grant it.

For diagnosis, run the exact Go case with `-v` on the lab host using the same child-secret environment. A direct Go skip can return zero; only the runner's evidence checks qualify this component path. First execution may expose compatibility/workflow failures that compilation cannot detect.

After retaining evidence, remove **only this disposable project and its volumes**:

```bash
docker compose -p noc-monitoring-loop-lab -f deployment/monitoring-loop.lab.yaml down -v
```

G1 additionally needs named supported estate, commissioned identity/gateway paths, independently confirmed recipients and real operators validating service recovery, with accepted residual risks in the [pilot matrix](PILOT_SUPPORT_MATRIX.md). This exercise prepares that work.

## Current-schema runner repair — 15 November 2026

The monitoring-loop, Linux collector and commit-failure runners now read
`dbschema.Current` and require exactly the ordered migrations1 through that
version in both source and database evidence. Current source declares030.
The Go lab captures the database version, complete ledger and role properties
in one read-only repeatable-read transaction. A matching highest version alone
cannot qualify a missing, duplicate, reordered or unsupported migration ledger.

The historical schema021 synthetic fixture remains unchanged. The separately
generated `monitoring-loop-stage-current-v2.json` exercises current Go/Python
serialization; both remain labelled fixtures. Old stage-v2 database evidence
without the complete ledger requires a fresh installed run before current
qualification. Production backup formats and runtime endpoints are unchanged.
See [the non-Sentinel recheck](reports/NON-SENTINEL-ROADMAP-RECHECK.md) for executed
checks and remaining installed prerequisites. No live monitoring-loop acceptance
is established by this repair.
