# Native SENTINEL certificate continuity verification

14 November 2026. **Ordinary manual renewal and startup reconciliation now pass the controlled process/store pilot. The complete Linux release remains unqualified.** This continues the implementation described by [ADR-016](../decisions/SENTINEL_CERTIFICATE_CONTINUITY.md), [the plan](../plans/SENTINEL-CERTIFICATE-CONTINUITY.md) and [the operator runbook](../sentinel/RENEWAL.md).

Subsequent [genuine-expiry evidence](SENTINEL-CERTIFICATE-EXPIRY.md) independently qualifies startup-due automatic renewal and scheduled activation retry after real prior expiry, with retained HTTP/2 telemetry denial and expired-unreceived restart preservation. It supersedes the corresponding pending follow-up below only within its declared source002/schema29 scope. This report's original manual/startup/schema28 evidence and limitations remain historical.

| Field | Declared status |
| --- | --- |
| Implementation | `IMPLEMENTED` for same-agent issuance/activation, retained capture history, restartable queue metadata and manual/startup reconciliation; overall SENTINEL remains `IN_PROGRESS` |
| Verification | `PASSED` for the exact frozen-source checks below; all failed attempts and excluded skips are retained |
| Qualification | `PILOT_VALIDATED` for this manual/startup mTLS/process/PostgreSQL28/VM/VL path; automatic scheduled expiry and the production release remain `UNQUALIFIED` |
| Blocker | `NONE` for the declared slice; remaining installed storage, expiry, resource, packaging and coordinated recovery gates are open |
| Evidence | [Aggregate summary](../../artifacts/verification/sentinel-renewal-final-001.json), archived sources002/003 and passing [live014](../../artifacts/verification/sentinel-renewal-live-014.json) |

## Behavior and authority

`POST /api/v1/sentinel/{ws}/agents/{id}/certificates/renew` requires the current unexpired mTLS certificate and a signed new-key CSR. A stable request UUID binds its previous fingerprint and CSR digest. Matching retries recover the persisted issuance; changed requests conflict. The pending key can activate only its own issuance through `POST .../certificates/activate`. Activation atomically selects the new generation and retires prior transport authority after current workspace/source/asset checks. The operator agent view returns redacted certificate history; endpoint-reported renewal health remains separate from committed authority.

Protected `renewal.json` retains intent, key and validated issuance through ambiguous replies. The protected identity manifest is the local credential commit. Metric/log metadata conversion is restartable; it preserves encryption keys, original ciphertext, event IDs, producer/sequence and checkpoints. Old queued records retain their capture fingerprint and configuration. Admission and projection independently check activated same-agent history plus current authority. Retired credentials cannot send telemetry, even on a retained connection. A capture timestamp remains an endpoint assertion.

Schema028 is additive and uses forced RLS, scoped references, immutable issuance/receipt fields and deferred atomic-generation constraints. It permits64 retained certificates per agent,6400 per workspace, one pending next generation and one renewal per hour after the initial generation. History exhaustion stops issuance explicitly. The runtime/recovery migration-set gate advances to028. Database downgrade and old binaries reading v2 queue/identity state are unsupported; back up matching database authority/history, local keys/queues/pending state and originals before a production upgrade. This pilot applied migrations only to its disposable databases.

## Resolved qualification failures

The previous query check exhausted100 attempts at100-ms intervals. Raw export could contain the historical counter while the instant query remained empty. An isolated VictoriaMetrics1.154.0 diagnostic showed the query empty at10 seconds and visible at20 seconds. The final pilot then measured query visibility at**10,063ms,51 attempts**: just beyond the old polling budget.

The check now has a45-second deadline and context-aware200-ms polling. It retains normal store settings, including the default30-second latency offset, and queries an explicit historical one-minute window. Malformed responses, unexpected series count, changed tenant/agent/unit/kind and wrong values fail. No forced flush, reduced latency offset or export-only substitute is used. This establishes eventual query visibility for the declared workload, not a production latency SLO.

The first corrected-query run progressed to a previously hidden RLS-test error: `Store.With(LabWorkspace)` attempted to create a UI cursor for a workspace absent from the disposable database and failed its foreign key before reading certificate history. The negative now queries under a transaction-local foreign scope using the same non-owner runtime pool. The real RLS query returns zero rows. Certificate mutation/deletion and generation rewind separately fail with PostgreSQL`42501`; migration028 replay succeeds.

## Executed checks

The environment used Go1.26.10, PostgreSQL17 and separately selected VictoriaMetrics1.154.0/VictoriaLogs1.54.0 executables. The runner creates its own authenticated loopback PostgreSQL cluster and non-owner runtime role. The real Sentinel runs as a separate child process and communicates over verified TLS1.3/mTLS sockets with the API in a Go test server. Store HTTP uses isolated authenticated loopback instances. Fixture operator identities are not human commissioning or production OIDC.

| Check | Actual result | Evidence |
| --- | --- | --- |
| Manual renewal/startup/history/store pilot, source002 | Runner/Go exit0;1 passing test;0 skips; no timeout; unchanged source; complete cleanup | [live014](../../artifacts/verification/sentinel-renewal-live-014.json) |
| Complete Sentinel/control/log-collector/CLI/schema library races, source003 | Exit0;124 passing test/subtest events;0 failures;0 skips | [summary](../../artifacts/verification/sentinel-renewal-libraries-003.json), [events](../../artifacts/verification/sentinel-renewal-libraries-003.jsonl) |
| Platform `^TestSentinel` races, source002 | Exit0;12 passing test/subtest events;0 failures;4 external skips excluded | [summary](../../artifacts/verification/sentinel-renewal-platform-002.json), [events](../../artifacts/verification/sentinel-renewal-platform-002.jsonl) |
| Scoped Go vet and native/API/worker/log-collector builds, source002 | Both exit0; no timeout; unchanged source | [static summary](../../artifacts/verification/sentinel-renewal-static-002.json) |
| PostgreSQL standalone027→028 upgrade/replay, schema fingerprint/recovery guards and23 API contracts, source002 |26 tests passed;0 skips; exit0 | [summary](../../artifacts/verification/sentinel-renewal-python-002.json), [log](../../artifacts/verification/sentinel-renewal-python-002.log) |
| Frontend TypeScript and native certificate/history component checks, source002 | Type checking exit0;7 tests passed;0 skips; exit0 | [summary](../../artifacts/verification/sentinel-renewal-frontend-002.json) |

The passing live run retains two deliberate failed `renew` commands after lost issuance/activation replies; both exit1 and are reaped. The daemon subsequently reconciles the persisted pending activation under the same agent/producer. One historical metric ciphertext, two log ciphertexts and the log key survive renewal unchanged. It replays two log occurrences through PostgreSQL receipts and actual VictoriaLogs with exact non-UTF-8 originals, stable accepted-event freshness, tenant/site denial and two SIGKILL/restarts. PostgreSQL selects generation2 with generation1 retired and retains the original metric capture digest. The actual VictoriaMetrics historical query returns the expected series/value.

The original counter is the exact decimal`9007199254740993`. Its metric-store projection/query is float64`9007199254740992`. This pilot verifies that distinction; **it does not claim exact uint64 storage in VictoriaMetrics**. The encrypted original remains authoritative for exact-value evidence. Normal metric-store acknowledgement and query visibility do not establish loss-free multi-store crash recovery.

The component renewal tests additionally cover changed-CSR/idempotency conflicts, wrong agent/workspace/previous identity, parallel pending generation, pending-key heartbeat denial, old-key activation denial, retained-connection rejection, manifest publication failure, interrupted cleanup and revocation preserving backlog. The expired local identity test uses a genuinely expired leaf and permits loading only with a valid durable pending issuance. The server-side previous-expiry activation case is a memory fixture with changed persisted expiry; it does **not** qualify wall-clock certificate expiry on the installed PostgreSQL/mTLS path.

### Excluded skips

| Skipped platform test | Exclusion |
| --- | --- |
| `TestSentinelLogPostgresDurableReceipts` | Dedicated legacy log daemon/PostgreSQL environment absent from component run; earlier receipt evidence keeps its historical scope |
| `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection` | Separate installed-native environment absent; schema027 historical evidence is not relabeled028 |
| `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay` | Separate enrolled-log environment absent from component run; live014 independently exercises the shared enrolled-log path with renewal |
| `TestSentinelRenewalPostgresVictoriaStoresCrashReplay` | Explicit renewal lab absent from component run; the same test passes independently in live014 |

The summary retains every skipped name and original reason. No skipped test contributes to qualification. This is scoped verification; no new full-tree/full-suite or browser certification is claimed.

### Retained unsuccessful attempts

Attempts001–013 remain failed:001 failed disposable schema preparation;002 failed compilation with incomplete concurrent network-test dependencies;003–012 failed metric-query visibility, with011/012 additionally reporting changed sources;013 passed query visibility but failed the incorrect UI-cursor/RLS fixture. All report Go exit1 and complete cleanup; none qualifies renewal. The initial library snapshot002 also failed `TestExampleConfigLoads` because its archive omitted`docs/sentinel/example.yaml`. Source003 adds that fixture while preserving every source002 backend/test byte; its library run passes. Earlier files are never overwritten.

## Source identities and changed areas

Base Git revision is`f832b43` with preserved uncommitted work. Source002 archives506 declared files. Source003 archives507 and adds only the example-YAML fixture. All declared source bytes matched the shared tree when the final summary was captured; both frozen runs remained unchanged. The source002→003 backend identity comparison is retained. Later shared-tree work requires its own verification.

The implementation spans the existing CLI, identity/client, protocol, scheduler, metric/log outbox metadata, platform enrollment/admission/projection/operator view, authority and schema/grants. Added implementation files are`internal/sentinel/renewal.go`, its tests,`internal/platform/sentinel_renewal.go`, its component/live tests,`internal/sentinelcontrol/authority_test.go` and`db/migrations/028_sentinel_certificates.sql`, under`backend/`. Supporting additions are ADR-016, the certificate-continuity plan, renewal runbook and this report.

Modified existing paths include`backend/cmd/aether-sentinel/{main.go,main_test.go}`,`internal/sentinel/{client.go,protocol.go,daemon.go,outbox.go,logs.go,config_test.go}`,`internal/logcollector/{runtime.go,store.go}`,`internal/sentinelcontrol/authority.go`,`internal/platform/{sentinel_native.go,sentinel_logs.go,sentinel_operators.go,sentinel_projection.go,sentinel_runtime.go,sentinel_store.go,server.go}`,`internal/dbschema/schema.go` and`db/runtime_grants.sql`. Existing generated API contracts,`scripts/sentinel_openapi.py`, the reusable pilot runner, frontend Sentinel evidence/panel/tests, SQL tests and native/task/status documents carry the integration. Other network/recovery changes in the shared workspace are preserved and have independent ownership/evidence. This continuation corrected the live test's visibility budget and RLS negative, then froze, verified and documented the pending renewal slice.

SHA256 pins below bind the Markdown handoff to gitignored artifacts. The aggregate summary pins34 result/source/history artifacts; per-check summaries pin their logs. Copy the referenced artifacts and archives with the report for a complete handoff. Hashes do not provide independent signatures or guarantee an external retention service.

| Artifact | SHA256 |
| --- | --- |
| Final summary | `b8d6cc211ba5edcb8d1525fadf1255cbd4d9051a771a15d8ad730a06e0981fba` |
| Source002 manifest | `4618bc95996d17ead878c567bef2aeff96140c7c2e3c96b15538dbf3eae4717b` |
| Source002 archive | `0777da1180cebb51d9d5ef93be523001fce48398bf26d24170e6f718f2076165` |
| Source003 manifest | `020f0411d128925d71067a6b5ac2adf14b7a1503bc66912ee4792ca40179fe8a` |
| Source003 archive | `1f848e159945ba771c040bb52581e067bdd0ff2dd49b3ade012e00d8937b1c29` |
| Live014 | `69bb849e3fed5bbf3686fc46e5e4b5a23bd4360cd57cf14ccadd42333ea51983` |
| Libraries003 summary | `97623ddde29807a4b7f3a3b6565b6b5c579384d87bc580a9307c7d1a6c2bb66a` |
| Libraries003 events | `73287493aa5a658c6490d39b9f0c984adca4a5d1ca5d4620eee83c21f50ab71e` |
| Platform002 summary | `40fc5b91b6e77a0ba37fb013db7ba9c8895110e33fe72bf9fa2837f6c7dc71e0` |
| Platform002 events | `26f57758633559ad39d1a1e9976817eea4a67b44a898df83c079a9f2fe283778` |
| Static002 summary | `ae337f8f4cb75e411395ed31fd3c8616611442a168ff77581182122811d8a547` |
| Python002 summary | `d4d48534bce0cd73da84de49a42c8061673bdaa6f8cc5cf555896d46c1c3b595` |
| Frontend002 summary | `e325cbfef3ac7a52afa8905c3585b0912ce082ffb96ab31338e9616d989abecd` |

Reproduce the process/store pilot with the [runbook command](../sentinel/RENEWAL.md#verification) from its retained source snapshot. Component commands are recorded verbatim in their summaries: `go test -race -json -p=2 ./internal/sentinel ./internal/sentinelcontrol ./internal/logcollector ./cmd/aether-sentinel ./internal/dbschema -count=1 -timeout=3m`, and platform`-run '^TestSentinel'`. Go test timeout is3 minutes and the owning wrapper bounds the process group to240 seconds. Successful top-level exits are required.

## Remaining gates and next action

Automatic scheduling exists in source but its wall-clock expiry/outage lifecycle remains unqualified. Add installed tests for expiry on retained connections and a new handshake, due automatic renewal with an outage, and valid-pending activation after genuine prior expiry. Expired unissued or pending-expired recovery, CA replacement/compromise and history reclamation require explicit recovery contracts; no disabled TLS verification or automatic reenrollment is provided.

Native ENOSPC/EDQUOT/inode exhaustion, power/host loss, long/fleet backlog, poison-item fairness, bandwidth/resource targets and supported Linux distribution packages remain open. Typed inventory/security/FIM and remaining collector families follow [the next-family plan](../plans/SENTINEL-NEXT-FAMILIES.md); approved logs do not establish security-event completeness. Signed packages/updates/staged rollout/rollback, installed direct API/proxy/production identity and human commissioning are unfinished.

The independently verified [schema028 encrypted database archive/restore](RECOVERY-CERTIFICATE-HISTORY-028.md) preserves SQL history/receipt metadata only. Coordinated restoration of actual endpoint/pending/outbox keys, protected originals and VictoriaMetrics/VictoriaLogs is still required before recovery/RPO/RTO claims. No production deployment, credential change or destructive production operation occurred.
