# Enrolled Sentinel log forwarding

14 November 2026. **The enrolled Linux log-forwarding slice is implemented and passed a controlled real-store pilot. The complete production-capable Linux release remains unqualified.** This extends [the receiving-slice report](SENTINEL-LOG-RECEIPTS.md) and [ADR-012's enrolled-log refinement](../decisions/SENTINEL_ENROLLED_LOGS.md). The [log runbook](../sentinel/LOGS.md) documents configuration, receipt, health and recovery semantics.

The prior specification remains an engineering requirement, not a statement that all features exist. This increment connects the real native agent to existing collection, encrypted outbox, central originals/receipts and VictoriaLogs; it introduces no second collector storage engine, broker or identity system.

## Delivered path and security

Optional centrally approved `logs` configuration selects bounded file inputs or fixed-executable/selected-unit journald inputs. Logs are disabled by default. Endpoint-owned `log_queue` limits and directory are excluded from managed configuration/hash. Metric and log payload storage have separate bounds whose aggregate is their sum. Changed file/journal source scope requires a new input ID so persisted checkpoints cannot be reassigned; central proposals compare all retained revisions, and local activation compares the active revision.

`RunEnrolled` prepares/stops/activates collectors with approved configuration, restores the previous runtime if preparation fails, and persists the applied revision before starting new collection. It reuses existing log runtime/readers/checkpoints/encrypted outbox with an injected enrolled transport. Local observation commands reject enabled logs. Separate log queue/input/delivery health is returned in local diagnostics and stored through the existing native heartbeat API, with bounded codes rather than log content or filesystem error text.

Events capture immutable agent/certificate/configuration provenance. Native queue state binds agent and certificate, even when empty; reopening under a different identity fails closed. Old queued events retain their original approved revision/hash. Native delivery uses the existing paced mTLS client and at most eight events/1 MiB of uncompressed JSON. Complete unique indexes, matching deterministic receipt/event UUIDs and per-item `accepted`/`indexed` states are required before acknowledgment. Unknown, truncated, conflicting, duplicate-index and incorrectly counted replies retain all unconfirmed items; a valid partial reply removes only accepted items.

The new `POST /api/v1/sentinel/{ws}/agents/{id}/logs` contract binds actual TLS identity to enrolled workspace/source/asset/site. A source is created lazily only after approved scoped collection; disabled sources are not auto-enabled. Native log sources cannot rotate into bearer credentials, and legacy log ingestion rejects native provenance/source bindings. Existing bearer collectors continue using their own contract.

Receipt staging and acceptance commit each check current identity/source/configuration/input authority. Protected original publication precedes committed PostgreSQL acceptance and audit. The worker checks native authority before reconciliation/indexing and before committing final indexed state, including when a source binding disappears. Revoked/disabled/unapproved native records become quarantined with originals retained. An index write already in flight can leave an external indexed copy when final authority changes; operational quarantine preserves that uncertainty. This is at-least-once delivery across independent stores, not exactly once or an atomic multi-store transaction.

Input IDs/metadata, hostnames and reported hashes remain endpoint assertions. Authentication/configuration hashes do not attest which source actually produced bytes or execution integrity on a compromised host. Detached config signing, certificate renewal/fingerprint history and runtime attestation are not implemented.

## Files and contracts

Created native config/transport/health and test code in `sentinel/logs.go`, `sentinel/logs_test.go`, `logcollector/sentinel_test.go`, `platform/sentinel_logs.go`, `platform/sentinel_logs_test.go` and `platform/sentinel_logs_live_test.go`; created this report and [LOGS.md](../sentinel/LOGS.md).

Modified native config/protocol/client/daemon/CLI; reusable log runtime/store/input/sender modules; collector metadata, log acceptance/worker/source-credential lifecycle; native route/heartbeat/configuration proposal integration; OpenAPI source/generation and the existing disposable runner. The [summary manifest](../../artifacts/verification/sentinel-enrolled-log-summary-002.json) lists exact source identities. Updated existing audit/task/build/status/native documentation. Concurrent changes and commits were preserved.

Contracts: existing enrollment/configuration/approval/heartbeat, existing raw-base64/typed collector provenance and original/receipt stores, plus the implemented native log route and optional heartbeat `logs`. **No migration was introduced by this log slice.** The pilot ran the existing complete schema27 migration set and a non-owner runtime role without superuser/BYPASSRLS powers. Independent concurrent schema/native work is not attributed to this increment.

## Verification

Broad regression Go source: frozen `sentinel-enrolled-log-source-002`, captured after shared HEAD `8a33c26` with working-tree changes. API/Python inputs have a separate complete `sentinel-enrolled-log-api-source-002` archive. Go toolchain:1.26.10; PostgreSQL17 disposable localhost cluster; VictoriaLogs1.54.0 isolated child process, explicitly bounded at64 MiB allowed memory. The runner built the actual native executable, owned timed-out groups, reaped its children and removed its disposable database/services. No installed service or production data was changed.

| Scope | Commands and actual outcome |
| --- | --- |
| Actual native process/real stores | Existing `scripts/run-ipfix-pilot.py --run --scenario sentinel-enrolled-logs --race --evidence …/sentinel-enrolled-log-live-002.json`: runner exit0, Go exit0, required named test passed, no skip/timeout, source unchanged, cleanup complete |
| Library/CLI races | `go test -race -p=2 -json ./internal/sentinel ./internal/logcollector ./internal/logintel ./cmd/aether-sentinel ./cmd/noc-log-collector -count=1 -timeout=3m`: exit0,344 passing test/subtest events, one skipped external test; `noc-log-collector` command package has no tests |
| Platform log/native races | `go test -race -p=2 -json ./internal/platform -count=1 -timeout=3m` with the native/log-prefix selector shown below: exit0,68 passing test/subtest events, three external tests skipped; complete backend suite not claimed |
| Static analysis | `go vet -p=2 ./internal/sentinel ./internal/logcollector ./internal/logintel ./internal/platform ./cmd/aether-sentinel ./cmd/noc-log-collector`: exit0 |
| Builds | `go build -p=2 -o …/sentinel-enrolled-log-binaries-002/ ./cmd/aether-sentinel ./cmd/noc-log-collector ./cmd/noc-api ./cmd/noc-worker`: exit0; binaries are development/test artifacts, not signed releases |
| Python/API | Existing receipt-runner supervision and API-contract suites:26 tests, zero skips, exit0 on complete auxiliary archive |
| Documentation | Local links/example YAML, generated API references, affected whitespace/diff and source/artifact hash checks; final outcomes recorded in task/build entry |

The platform selector was exactly:

```bash
go test -race -p=2 -json ./internal/platform -run '^(TestSentinel|TestLog)' -count=1 -timeout=3m
```

For Go commands, use clean absolute `GOTMPDIR`/`GOCACHE` under the workspace `.cache` directories and execute against the frozen source's backend directory. The live runner additionally uses workspace `TMPDIR` and the explicit isolated `NOC_TEST_VICTORIALOGS_BINARY`. This avoids the nearly full `/tmp` filesystem without weakening source path validation.

The actual process scenario demonstrated:

- Real TLS1.3 bootstrap and enrolled mTLS log forwarding into non-owner PostgreSQL27 and protected originals.
- Offline collection of two identical non-UTF-8/CRLF occurrences, durable checkpoint/outbox and first SIGKILL/restart.
- Accepted original/receipt commits with deliberately truncated replies, no local deletion, and second SIGKILL/restart.
- Correct same-identity replay, queue drain and graceful SIGTERM with exit0; duplicate retries preserve accepted-event count and freshness.
- Exact original bytes/provenance, actual VictoriaLogs write/query, workspace and site isolation, and exclusion of raw originals/full collector metadata from index projections.
- Separate agent log-health metadata in real PostgreSQL.

Component negatives also verify wrong tenant/source/agent/config/input, future collector clocks, native-to-bearer rejection, changed-provenance conflicts, post-original authority rejection/staged retry, disabled-source retention, missing-binding/revoked-worker quarantine, protected queue identity and ambiguous/partial response handling. The journal reader's existing component tests remain distinct from actual enrolled journald/distribution qualification.

### Skips and failed attempts

| Skipped test | Why it does not qualify the final component suite |
| --- | --- |
| `TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics` | Its separate URL/password fixture was not provided. The new live scenario independently verifies the enrolled log/index/isolation path, not this generic analytics suite. |
| `TestSentinelLogPostgresDurableReceipts` | Prior bearer-collector disposable environment/binary not supplied to the component suite; its earlier receipt evidence remains historical. |
| `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection` | Independent native-metric installed environment not supplied; its qualification belongs to its own record. |
| `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay` | Explicit disposable prerequisites absent in component suite. It was separately required, executed and passed in live002. |

Initial compilation found the daemon's cleanup callback type mismatch; it was fixed and tested. An initial non-clean `GOTMPDIR` containing `backend/../` caused strict configured-root rejection; corrected commands use clean paths and leave validation intact. An overbroad race regex selected unrelated collector-authority tests and exhausted3 minutes; it did not qualify the platform. Final named log/native tests exit0. One early vet invocation returned1 with no captured diagnostics; independent repeat and final structured vet/build both exit0. Incomplete Python snapshots first omitted `api/openapi.json`, then a contract test's `server.go` input; those failures are retained and the complete auxiliary snapshot passes. No test/security requirement was disabled.

Live001 passed source001. Review then added malformed/partial client receipt tests, missing-source-binding/disabled-source/foreign-route negatives and strengthened pre-index authority checking. Final source002 was rerun through live002, library/platform races and static checks. Earlier artifacts are not overwritten or substituted for final-source evidence.

## Remaining gaps against the supplied specification

| Priority/dependency | Still required |
| --- | --- |
| Identity/recovery | Certificate renewal, immutable authorized fingerprint history, backlog delivery across renewal, controlled re-enrollment/clone recovery and trust-key lifecycle |
| Native reliability | Actual ENOSPC/EDQUOT/inode exhaustion and corrupted queue recovery; power/host-loss/key backup and restore; explicit reviewed poison/oversized-item disposition |
| Throughput/fairness | Long-offline queues, concurrent live/backfill streams, source priority/fairness, multi-agent replay storms, failover/dedup domain, measured CPU/RSS/disk/network footprint |
| Linux collection | Actual approved journald/audit/SSH/sudo/security-event sources and coverage, richer service transitions/inventory, complete hardware/software/file-integrity/application collectors and system metric semantics |
| Central management/security | Detached configuration signing if required; richer persistent resource/delivery counters and central log-health rendering; stronger runtime integrity evidence; maintenance/update controls |
| Distribution/release | Signed DEB/RPM/service installation, least-privilege commissioning, signed/staged updates, interrupted upgrade/rollback and uninstall/evidence retention on declared Linux versions/architectures |
| Additional platforms | Working/tested Windows and macOS collectors, identities, services and signed installers after Linux release qualification |
| Platform qualification | Separate installed API/listener/network faults, production OIDC/RBAC acceptance, multi-store disaster recovery, operational ownership and independently reviewed release evidence |

Native transport currently uses HTTP/1.1, uncompressed log batches and one configured central origin. This pilot does not certify HTTP/2 in-flight revocation, compression/decompression or multiple-endpoint failover. Per-request current-authority checks are implemented, but those network paths need their own tests before claims.

Next executable action: implement certificate renewal/current-fingerprint history with immutable queued provenance and same-agent replay acceptance, then run expired/revoked/renewed identity negatives before signed Linux packaging and broader resource/storage qualification. The full [specification audit](../AETHER_SENTINEL_AUDIT.md) retains the broader requirement map.

## Pinned evidence and source drift

Hashes establish identity against a trusted copy; they do not provide signatures, artifact availability, organization-owned custody or host-loss durability. Gitignored local artifacts must be transferred together with the source archives to retained evidence storage before handoff/qualification. The report itself cannot reconstruct missing artifacts.

| Artifact | SHA-256 |
| --- | --- |
| [Final summary/source identities](../../artifacts/verification/sentinel-enrolled-log-summary-002.json) | `0b2dc2ef4fb217ce5cb420bbe1c1dbbb5efdeebe21eeebceef6f55308e65024d` |
| [Live002](../../artifacts/verification/sentinel-enrolled-log-live-002.json) | `974f2b3d66c4109a178a3c8b8a09469725f62bcf25a289a36fa5f601f4ef9cdb` |
| [Go source002 archive](../../artifacts/verification/sentinel-enrolled-log-source-002.tar.gz) | `6044dfa4e2380dd191c1157db8b13b587be3a5ce8aeb81fedd19930e81b8bb37` |
| [Auxiliary API/source002 archive](../../artifacts/verification/sentinel-enrolled-log-api-source-002.tar.gz) | `fdddf578effb43569702b438b3d3d8068efca95cba8c4ce022c89579bab574d9` |
| [Library/CLI races](../../artifacts/verification/sentinel-enrolled-log-libraries-002.jsonl) | `f30f22a394c04555609ee32916c8fd23c8928b58856457fb2c7d89abc6fcd799` |
| [Platform races](../../artifacts/verification/sentinel-enrolled-log-platform-002.jsonl) | `027665b2f0e0205f82731dbb51bb3a2765da2d81c328687fb29d196d822e0177` |
| [Vet/build outcomes](../../artifacts/verification/sentinel-enrolled-log-static-002.json) | `fbe493f39bfaef1986e10ce77e9b7ce9c867f6d6681be6a0e94e2d8ab1535b12` |
| [Final Python checks](../../artifacts/verification/sentinel-enrolled-log-python-final-002.log) | `d252941cfeb28096cff3cecf2e78764791abeedf20830fe528fd655c9adf6733` |
| [Historical live001](../../artifacts/verification/sentinel-enrolled-log-live-001.json) | `5a8562390ff8cab312221ecb2390d2340ffffd83bc3958809d007eed0d4a3c1a` |

At summary capture, all23 changed Go implementation/test files in the declared log slice matched source002. Five other captured paths had changed concurrently, including a native configuration test and network investigation code/tooling. The summary itemizes that drift. Final-source results qualify their explicit slice, not the entire later shared tree or a zero-exit full backend suite.

### Final HTTP-budget and CLI supplement

After summary002, a concurrent CLI change exposed bounded configuration diagnostics; seven CLI race test events pass, exit0, with unchanged captured CLI files. A final boundary review then found the outer HTTP wrapper capped native/legacy log requests at256 KiB while the handlers and contract allowed1 MiB. That limit is now corrected for the three exact log routes, preserving other route budgets. The separately captured `sentinel-enrolled-log-body-source-003` contains the final wrapper/CLI and unchanged log implementation. A real enrolled file batch above256 KiB passes, preserves four exact originals, and the native component subset passes eight test events, exit0. Its one skipped live prerequisite is independently executed in body-live003: actual native child, two SIGKILLs, lost replies, PostgreSQL27/VictoriaLogs/isolation pass again, runner/Go exit0, source unchanged and cleanup complete. No production release claim follows.

Source003 supersedes source002 for the outer HTTP wrapper and CLI diagnostic delta. Source002 retains the broad library/platform/static verification above; it did not exercise a log envelope above256 KiB. All25 declared log-slice/wrapper Go files matched source003 at supplementary capture. API listener/reverse-proxy installation, exact upper-limit abuse/fleet throughput and production qualification remain separate gates.

| Supplementary artifact | SHA-256 |
| --- | --- |
| [Supplement/source identities](../../artifacts/verification/sentinel-enrolled-log-supplement-003.json) | `e66b6ddbfcdf2db660c6732ea127b36cc49c71b0f7aff85ae32051a642654c04` |
| [Updated real-store run](../../artifacts/verification/sentinel-enrolled-log-body-live-003.json) | `95832b55a90996e7f0ad6d3b3da0d572d8630102d7abe38eaa800462b3dedd3a` |
| [Large-body/native race checks](../../artifacts/verification/sentinel-enrolled-log-body-checks-003.jsonl) | `6777db9fd9325fea27c460df52b1460cf4cdd51243751db550e7ae917f3e23bc` |
| [Source003 archive](../../artifacts/verification/sentinel-enrolled-log-body-source-003.tar.gz) | `992116b5d256c68c93141c9073b2dc31c8ddb80dfa34b6d31500de1347d1feeb` |
| [CLI regression](../../artifacts/verification/sentinel-enrolled-log-cli-delta-003.json) | `9149dd42cbde787c5d7ab5d05ed3661783068326f604e37f1db20a68daa8b9a0` |
| [CLI delta source](../../artifacts/verification/sentinel-enrolled-log-cli-delta-003.tar.gz) | `94e5f9326681f24ee2d38c9e983fb8ee7c98574fba36d246a582e7905d2e28eb` |
