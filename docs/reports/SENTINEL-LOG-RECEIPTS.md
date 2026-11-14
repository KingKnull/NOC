# Sentinel log receipts: implementation and verification

14 November 2026. The native log sender now works with the existing ATLAS receiving contract. A controlled actual-daemon/TLS/PostgreSQL restart test passed. **The complete enrolled Linux Sentinel release remains unqualified.**

Implementation: **IMPLEMENTED** for this receiving compatibility slice. Verification: **PASSED** for the declared executed scopes below; external skipped paths are excluded. Qualification: **PILOT_VALIDATED** only for the controlled source-token log daemon → receiver → protected-original/PostgreSQL receipt boundary. No production deployment, installed-service replacement or customer credential change was performed.

## What changed

- Existing single/batch log routes accept `raw_base64` and typed `collector_metadata` as emitted by the Linux sender. Exactly one raw representation, strict outer fields, byte/metadata/span limits and future-observation bounds apply. Non-UTF-8 originals are preserved.
- Receipt identity binds exact original bytes and canonical provenance. Offsets above 2^53 survive reopen because canonical metadata is stored as an encrypted JSON string. Retries and worker reconciliation check its hash. Distinct identical occurrences retain different event IDs.
- Full collector cursors/offsets remain in protected originals. Search/index projections retain hashes and collection flags. Backfill/incomplete records cannot drive live operational log rules.
- Invalid item content and identity conflicts receive permanent item rejection; response loss and unconfirmed storage outcomes cannot acknowledge queued originals. Unsupported content encodings receive 415; gzip is not decompressed.
- Real PostgreSQL exposed a pre-existing defect: log admission used `logs:workspace`/`logs:source:<uuid>`, but migration021's check allowed only metric keys. Migration026 adds exactly those log scopes and preserves existing metric budgets, grants, fences and forced RLS. The common schema advanced to026; the independently implemented enrollment migration027 subsequently advanced it to027. No destructive downgrade is supported.
- The disposable runner owns timed-out process groups and reaps their leaders. Its log scenario builds and executes the actual `noc-log-collector` daemon, preserving failure evidence and cleanup results.
- The API generator documents native log fields and the four already implemented network point-evidence routes. These additions expose existing behavior; they do not introduce ingestion/storage services.

The receiving decision is [SENTINEL_LOG_RECEIPTS.md](../decisions/SENTINEL_LOG_RECEIPTS.md); the detailed contract is [LOG_INGESTION_CONTRACT.md](../LOG_INGESTION_CONTRACT.md).

## Files and contracts

Created: `platform/logs_collector_contract.go`, its contract/live tests, `logintel/collector_projection_test.go`, migration026, `tests/integration/test_log_receipt_runner.py`, and the receiving decision/report.

Modified: `platform/logs_ingest.go`, `logs_worker.go`, `logs_worker_receipts.go`, `logintel/victorialogs.go`, shared `dbschema/schema.go`, `scripts/run-ipfix-pilot.py`, `scripts/log_openapi.py`, the generated OpenAPI, and the existing PostgreSQL schema test. Existing concurrent network/collector/control-plane changes were retained. The earlier outage-test cleanup fix remains separately recorded in the audit.

API contracts used: existing `POST /api/v1/logs/ingest` and `/batch`, source creation/independent enable/disable and operational receipt records. Authentication remains the current source bearer credential over verified TLS in this slice; it is **not** proof of enrolled-agent mTLS. Workspace/site/asset identity comes from authenticated server records, never collector metadata.

## Executed checks

Go checks ran from the archived source006 backend with Go 1.26.10, `GOMAXPROCS=2`, workspace Go cache/scratch, `GOPROXY=off`, `-p=2`, and race detection for concurrent tests. Socket scenarios ran with sandbox approval. No skipped test qualifies its path.

| Check | Actual result and scope |
| --- | --- |
| Real daemon/API/PostgreSQL | `python3 scripts/run-ipfix-pilot.py --run --scenario sentinel-logs --race --evidence …/sentinel-log-postgres-live-005.json`: runner exit0, Go exit0, one required test passed, no skip/timeout, cleanup complete, frozen source unchanged |
| Platform log/readiness regression | `go test -race -p=2 -json ./internal/platform -run '^TestLog\|^TestRuntimeRequiresCompleteDeclaredEmbeddedSchema\|^TestRuntimeSchemaReadinessRejectsLedgerGapAtSameCountMaximum' -count=1 -timeout=3m`: exit0; 60 passed test/subtest events, one skipped readiness case |
| Log libraries/schema/recovery | `go test -race -p=2 -json ./internal/logintel ./internal/logcollector ./internal/dbschema ./internal/recovery -count=1 -timeout=3m`: exit0; 373 passed test/subtest events, three skipped external cases |
| Static analysis | `go vet -p=2 ./internal/platform ./internal/logintel ./internal/logcollector ./internal/dbschema ./internal/recovery ./cmd/noc-log-collector`: exit0 |
| Builds | `go build -p=2 ./cmd/noc-api ./cmd/noc-worker ./cmd/noc-log-collector`: exit0; this does not qualify installed binaries |
| Auxiliary source-bound checks | Separate archived SQL/API/runner inputs: 27 Python tests passed, zero skips, exit0, source unchanged. Includes actual schema025→026 upgrade with existing balances, repeated migration, invalid scopes, preserved grants/catalog RLS; process-group timeout; all23 API source-contract regressions |

The actual daemon test collects two identical byte sequences including non-UTF-8/CRLF, persists them during an API503 outage, observes SIGKILL and reaps the daemon, reopens its encrypted outbox, and restarts it after reconnection. Both occurrences commit separate PostgreSQL receipts and drain the known fixture outbox. Exact originals and collector observation timestamps survive replay. Confirmed duplicate submission does not change admission balances. Disabled source yields no accepted IDs. A live non-owner/non-superuser/non-BYPASSRLS PostgreSQL connection rejects cross-workspace quota writes with SQLSTATE42501. `synchronous_commit`, `fsync` and `full_page_writes` were on.

The API is a real Go handler in a TLS test server, rather than a separate installed API/reverse-proxy daemon. The log collector is a separate actual process. Indexing uses a test double, so this run establishes neither actual VictoriaLogs visibility nor reverse-proxy/TLS/fleet capacity.

## All skipped final regression paths

| Test | Exact missing prerequisite; excluded qualification |
| --- | --- |
| `TestRuntimeSchemaReadinessRejectsLedgerGapAtSameCountMaximum` | `NOC_TEST_ADMIN_URL` absent in the generic race command; live migration-ledger readiness not rerun there |
| `TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics` | `AETHER_LOG_TEST_URL` and `AETHER_LOG_TEST_PASSWORD` absent; real VictoriaLogs behavior unqualified |
| `TestBackupLivePGXExportedSnapshotRestoreAndTamper` | `NOC_TEST_ADMIN_URL` absent; actual exported-snapshot backup/restore excluded |
| `TestStorageLiveGnuPGIndependentKeyRecoveryAndIntegrity` | `NOC_TEST_GPG` not enabled; genuine GnuPG custody/recovery excluded |

The separate receipt scenario supplies its own disposable PostgreSQL and qualifies only its required receipt test. It does not retrospectively qualify those skipped recovery/readiness tests.

## Failures retained and resolved within scope

Live001 failed PostgreSQL readiness before executing the Go scenario. The initial diagnostic was insufficient to prove its cause; TCP-only temporary PostgreSQL and retained private diagnostics were added. Live002 then reached the real application and exposed the quota check failure, fixed by migration026. Live003 reached successful replay but failed an incorrect fixture expectation that a valid207 with zero acknowledged items must return a transport error; the fixture now checks acknowledgments, receipt counts and unchanged quotas. Live004 failed on incomplete concurrent enrollment source/grants; the complete source006 live005 passed. Those earlier records are not overwritten.

Initial standalone quota testing incorrectly asserted live RLS enforcement; that check moved to the actual non-owner connection. A later migration027 correctly prevented replaying026 over its newer recovery guards, so the upgrade test now creates its own true schema025 cluster and tests025→026. An initial API source-contract run found missing network routes; generated contracts now pass all23 checks. Failed schema/API logs remain retained beside their successful successors.

## Evidence pins and source limits

Artifacts are locally gitignored. Transfer the report together with the archived source and listed evidence; hashes alone do not make files available, sign them, establish trusted custody or freeze a production release. The archive and exact pins make this scope reproducible without pretending the shared working tree is immutable.

| Artifact under `artifacts/verification/` | SHA-256 |
| --- | --- |
| `sentinel-log-receipts-final.json` | `ca17a04d820d15b7bbc4ab0ca662d4b32006796d0038093a58fd451249a82624` |
| `sentinel-log-contract-source-006.json` | `15e1542f5d5c45eaea606dcabc6f9c7c96d89c4535bb1ae2f78c8574581bb81d` |
| `sentinel-log-contract-source-006.tar.gz` | `e7056c5de3b87d2403077e092942e6277edb2d8b0e946a1964d1dce9c0c6ce9a` |
| `sentinel-log-postgres-live-005.json` | `40e9043ef988ac1a23b022d5781f799183313dfdbbc3d0226448a09f5eadd459` |
| `sentinel-log-api-regressions-006.jsonl` | `0bc5140e6d174bd5de0e8316ceb3f4f6629e5f212202d3bf87aa786885445d7c` |
| `sentinel-log-library-regressions-006.jsonl` | `2cecd9f835ba5758074f386aec662ec8438433b60a8e73ad1cf25463947997f5` |
| `sentinel-log-auxiliary-final.json` | `0f0e48bd4852a78a287b86cc7cba4451c5ae6345d459a63e2f72398ba83eb0a1` |
| `sentinel-log-auxiliary-source-final.tar.gz` | `b7ecf5b262b069ff7ae96949959c42eafc3a7388f231d49a61b9ffe18f91d19b` |
| `sentinel-log-auxiliary-final.log` | `04ecca7fdf9106fd0626719000287ae6303e4ca9722a90a0448e19aecac87cec` |

At summary capture, receiving Go files and migration026 still matched source006. The runner had gained an independent network-metadata scenario, and12 captured files differed overall. The summary itemizes drift. These source006 results are preserved evidence for their stated boundary; they do not qualify the entire later shared tree. The auxiliary archive independently pins its final changed Python/API inputs.

## Remaining gaps and next executable work

1. Integrate this reusable log runtime with native enrolled Sentinel identity, approved configuration and shared agent health. The independent native metrics/enrollment code has its own ledger; its presence does not qualify enrolled log transport.
2. Run actual VictoriaLogs indexing/search/tenant isolation and original/receipt/index failure recovery, including crash between independent durability boundaries. Acknowledgment of originals does not prove search visibility.
3. Preserve/quarantine permanently rejected items while allowing fair progress; the current sender retains them, so a persistent rejection can stall its bounded pending batch. Qualify sustained backlog, live-data fairness, bandwidth/resource limits and fleet reconnects.
4. Exercise real endpoint disk-full/inode exhaustion, corruption, log rotation/journald vacuum, power/host loss and safe overflow behavior. Existing Telegraf WAL evidence is separate and still reports drops under pressure.
5. Complete authorized security event mappings, remaining collectors, certificate lifecycle, least-privilege signed packages/update/rollback, declared distribution tests and realistic resource acceptance. The first Linux release must satisfy all DoD items, not just this receipt slice.
