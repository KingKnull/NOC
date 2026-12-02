# Metrics and logs response reliability — 2 December 2026

**Subsequent native-client verification:** [authenticated native-library projection](DATABASE_NATIVE_VM.md)
reproduces/fixes the optional fixture authentication prerequisite recorded at the
end of this report and passes its actual SQL/VM branch. This report's NOT_RUN,
source identities and full-suite results remain historical to this increment;
standalone-daemon delivery and the full mandate remain unqualified.

Phase 4 continuation of the [database mandate](DATABASE_AUDIT.md), following
[native capacity observations](DATABASE_NATIVE_CAPACITY.md). The frozen Phase 1
assessment remains historical. Current schema remains **047**; migrations
001–047 are unchanged. No operating service, store, credential, queue, checkpoint,
retention rule or production data was changed.

| Field | Outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded VictoriaMetrics response-completion correction; complete Phase 4 and six-phase mandate remain `IN_PROGRESS` |
| Verification | `PASSED` for the declared HTTP/race, actual disposable PostgreSQL/VM, actual disposable VL and backend regression scopes; complete mandate remains `PARTIAL` |
| Qualification | `UNQUALIFIED` for native-producer-to-VM delivery, exhaustive dependency/freshness/backpressure, sustained capacity, coordinated047 recovery and production |
| Blocker | `NONE` for continued controlled reliability/lifecycle/recovery work |
| Migration | None; no dependency, API code/status, configuration or store-layout change |
| Next action | Extend the dependency outage/cancellation/restart/backpressure and freshness matrix; separately qualify native projection to real VM, reviewed lifecycle, operation/deployment budgets and coordinated047 SQL/original/key/VM/VL recovery |

## Verified defect and correction

`backend/internal/platform/telemetry_store.go:VictoriaMetrics.Write` previously
ignored the error returned while draining a successful HTTP response. A short
declared body or response-body deadline after a 200 header returned success.
The existing Telegraf route subsequently returned204 and committed source
freshness despite an ambiguous transport result. The reproduction retained an
actual false204, not merely a source-level suspicion. A response exceeding the
existing4096-byte drain was also silently accepted.

The adapter now drains through a4097-byte limit and rejects either a read error
or more than4096 bytes with its existing safe unavailable error. Complete2xx
responses remain supported, including the actual store's204 and the exact4096-byte
compatibility boundary. The ten-second HTTP client deadline, shorter caller
contexts, Basic authentication, approved origin, disabled proxy, redirect refusal,
bounded request callers and retry ownership remain unchanged. No application
retry was added to the adapter.

`collectors.go:ingestTelegraf` already reserves attempted-write cost before store
I/O and commits operational evidence afterward. A rejected/ambiguous adapter
result follows its existing503 path, retaining the cost and withholding
operational acceptance. An external store may nevertheless already contain the
samples. The fix establishes transport completion within a bounded response; it
does **not** establish exactly-once writes, query visibility, filesystem durability
or cross-store atomicity. Native projection uses the same adapter and has its own
retry/offset fences; this increment does not claim actual native-to-VM qualification.

Production correction: `backend/internal/platform/telemetry_store.go` only.
New regressions: `telemetry_store_response_test.go` and
`telemetry_store_response_live_test.go` in that directory. The scoped
[plan](../plans/DATABASE-VM-WRITE-AMBIGUITY.md) records acceptance and limits.

## Executed evidence

Evidence root: `artifacts/verification/database-vm-response-20261202/`.
All lab stores and identities were newly owned disposable fixtures. No installed
Splunk, PostgreSQL, VictoriaMetrics, VictoriaLogs or retained capture state was
operated. The unrelated Splunk missing-input restoration remains unfinished.

| Scope | Actual outcome |
| --- | --- |
| `baseline/` | Pre-fix race reproduction exits1:6 pass events/5 failure events. Oversized response, truncated200 and deadline-after-headers falsely succeed; the parent response test and false204 ingress test fail. Original evidence retained |
| `functional/` | First corrected-adapter run exits1:130 passes/3 skips/1 failure. The new fixture wrongly compared admission state that must change on an attempted write; retained rather than relabelled as a product regression |
| `functional-corrected/` | Race checks exit0:131 test/subtest passes,4 explicit live opt-in skips,2 package passes. Response boundaries/cancellation/auth/redirects, complete operational-memory snapshot except separately asserted admission costs, explicit unchanged retry, existing scope/partial/malformed/zero/missing/freshness/capacity and VL component contracts |
| `native-lab/` | Actual race test and package exit0:1 test passes, zero skips/failures, on PG17.12/current047 plus VM1.154.0. Wrapper result parsing fails; independent reconstruction described below verifies the completed run without rerunning it |
| `vl-current/` | Existing actual VL race scenario exits0:1 test passes, zero skips/failures, on VL1.54.0; ingestion/verification, exact retry deduplication, workspace/site denials, stable pagination, exact totals/analytics and bounded health contract |
| `regressions/` | Current backend `go vet ./...`, `go test ./... -count=1 -json -timeout=6m`, and `go build ./...` all exit0:3151 test/subtest passes,128 explicit test skips,32 package passes and7 packages without tests |

The four focused skips are the opt-in actual VM-response case, two installed VL
cases and a native installed projection case. The new VM-response case and
existing VL ingestion/search scenario ran separately against their disposable
stores as above. Other skips remain unexecuted; no exhaustive installed claim.

### Actual PostgreSQL/VM ambiguity

The cached binary identifies itself as
`victoria-metrics-20261009-130108-tags-v1.154.0-0-g29c43cd2fe`, SHA256
`777d7596b66d0f1527f9bc2f5cb04b6f092026f42bdfa1bf02a3053e22283162`.
PostgreSQL is17.12. The lab verifies HTTP Basic authentication on VM, uses a real
TLS API, creates/reviews a collector through actual endpoints with separate
fixture identities, and runs the application as a non-owner/non-superuser role
subject to RLS and the complete current ledger.

The producer input is explicitly synthetic Telegraf-format CPU/internal data.
The response gate first forwards its import to actual VM and requires the
normal204 response, then truncates only the downstream reply. Observations:

1. Ingress returns503 rather than false204; no automatic extra import occurs.
2. All **87 compared workspace tables** remain byte-equivalent. Admission tables
   are intentionally excluded from that comparison and inspected separately:
   the collector retains two charged sample tokens and two series registrations.
3. Real authenticated VM export contains the exact normalized samples **before
   retry**. This is an accepted-but-unconfirmed write, not demonstrated data loss.
4. An explicit retry of the identical wire body returns204. Exactly two real
   imports occurred, and PostgreSQL now records the exact source heartbeat and
   sample clocks. No exactly-once or raw duplicate-count claim is made.
5. Real query results pass the existing label/time/finite-value validator and
   preserve numeric zero. A different workspace's missing selector returns an
   empty matrix, distinct from that valid zero.

The native runner's per-`Output`-block JSON parser encounters a record split by
Go's JSON test output and reports `JSONDecodeError` **after** the test/package
have passed. Its original failed `summary.json` is retained. The independent
`native-lab/independent-readback.json` reconstructs complete records by test,
verifies actual pass/exit/source evidence and records the successful scope.
No passing test was rerun for cleaner reporting. The post-test database/role
census was **NOT_RUN** because parsing stopped first; the entire newly owned
cluster was subsequently stopped and its temporary directory removed. Both VM
and PostgreSQL shutdown exit0. This reporting failure is distinct from a failed
SQL/VM scenario and is not hidden.

### Actual VictoriaLogs

Cached binary:
`victoria-logs-20261113-102924-tags-v1.54.0-0-g6433dae586`, SHA256
`549f0fc0c999150c3ac7633e13e2576febdd310479eb71e6788ac06e6a1fe0b1`.
The new private store verifies Basic authentication; the unchanged actual-store
scenario passes. VL process exits0 and its newly owned directory is removed.
This tests the existing adapter contract with synthetic events. It does not
establish source collection, durable originals/SQL worker integration, outage
recovery, backups, production tenancy or enterprise throughput. The checked
`/health` response is not proof of ingestion or source freshness.

## Source binding and remaining work

Native SQL/VM, actual VL and full regression manifests have the same **751**
backend Go/SQL/JSON/module identities. The focused manifest differs only in the
previously skipped live fixture's registry-column spelling, corrected from
`collector_id` to the existing `connector_id` before its actual SQL execution.
All other750 inputs, including every production input and exercised focused
test, agree. Final archive/member verification is retained in
`combined-qualification.json` and `verified-backend-sources.tar.gz`.

The full mandate remains active. Open work includes actual native projection to
VM; broader concurrent dependency failure, client cancellation and process
restart; backpressure and bounded capacity; stale/missing/valid-zero reporting
across consumers; reviewed category-specific retention; operation/IO/deployment
budgets; and coordinated current047 SQL/original/key/VM/VL backup and restore.
No new architecture or lifecycle mechanism is justified by this small correction.

Next native-lab prerequisite found during source inspection:
`sentinel_live_test.go` supplies Basic authentication to the optional VM adapter,
but its separate instant-query request does not set that authentication. The
authenticated optional branch remains **NOT_RUN** here. Reproduce and correct
that fixture before commissioning the native-to-VM scope; do not disable VM
authentication to obtain a passing result. This is a source finding about an
opt-in fixture, not a verified production query defect.
