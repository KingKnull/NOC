# Native SENTINEL genuine certificate-expiry verification

14 November 2026. **Genuine certificate expiry, persisted automatic renewal through an activation outage, and retained HTTP/2 denial pass the controlled Linux pilot. The production release remains unqualified.** This extends [ordinary renewal evidence](SENTINEL-CERTIFICATE-CONTINUITY.md), [ADR-016](../decisions/SENTINEL_CERTIFICATE_CONTINUITY.md) and [the existing plan](../plans/SENTINEL-CERTIFICATE-CONTINUITY.md).

| Field | Declared status |
| --- | --- |
| Implementation | `IMPLEMENTED` for this expiry qualification harness; native Linux release remains `IN_PROGRESS` |
| Verification | `PASSED` for frozen-source live002 and the separately scoped source001 component/static checks below |
| Qualification | `PILOT_VALIDATED` for the stated daemon/mTLS/PostgreSQL29/VictoriaMetrics path; complete Linux release `UNQUALIFIED` |
| Blocker | `NONE` for the declared pilot; expired-unreceived identity recovery remains unavailable |
| Evidence | [Aggregate](../../artifacts/verification/sentinel-expiry-final-001.json), [live002](../../artifacts/verification/sentinel-expiry-live-002.json), retained source archives and exact Go output |

Subsequent [lost-issuance recovery work](../plans/SENTINEL-LOST-ISSUANCE-RECOVERY.md) adds explicit approval/export and native activation for an existing valid pending certificate. This historical report still describes ordinary restart without that operator recovery; its archived tests and limits are unchanged.

## What actually passed

The fixture enrolls an actual native agent with a signed certificate expiring approximately15 seconds later. Only the initial issuance uses the existing test clock offset, `-30 days + 1 minute + 15 seconds`. The test CA is valid from31 days before the run through one year ahead. The offset resets immediately after enrollment; subsequent TLS validation, PostgreSQL operations, daemon scheduling and expiry assertions use real wall time. Committed expiry fields, machine clocks and TLS verification are not changed.

`TestSentinelExpiryPostgresAutomaticPendingRecovery` starts a separate actual CLI daemon already due for renewal. Issuance succeeds and the new key/validated issuance persist locally, while activation returns503. The old signed leaf expires with generation1 still current. A connection authenticated before expiry must then return401 for both configuration and actual telemetry POST requests. HTTP tracing checks that these are the very same HTTP/2 connection. A fresh connection using the expired key fails its TLS handshake without reaching the handler.

The activation outage releases after real expiry. The running daemon's ordinary30–33-second retry activates generation2, resumes delivery and replays the queued historical metric. PostgreSQL independently confirms that generation2's activation committed after generation1's genuine expiry. The original ciphertext, capture fingerprint, timestamp, producer and exact accepted original survive. Non-owner SQL history/RLS/immutability checks and complete current migration replay pass. A normal historical VictoriaMetrics query becomes visible after**10,734ms,54 attempts**, within the45-second budget, with the default30-second store latency offset. Graceful daemon shutdown returns0.

The newly active certificate first authenticates over HTTP/2. After an operator revocation commits, both configuration and telemetry requests on that retained connection return401. This establishes per-request current authority after committed revocation. It does not demonstrate retroactive cancellation of already accepted telemetry or every possible concurrent in-flight transaction.

`TestSentinelExpiryPostgresLostIssuanceRetainsBacklog` commits server issuance but replaces its reply with malformed JSON. The daemon retains its unconfirmed intent while the prior certificate genuinely expires. After graceful shutdown, restart exits1 without reaching the HTTP handler. Pending bytes and original metric ciphertext remain unchanged; server history retains generation1 active and generation2 pending. No issuance is falsely treated as locally received. This verifies preservation and fail-closed behavior; **it does not implement recovery for that stranded identity**.

The agent begins already renewal-due. This verifies automatic startup initiation followed by scheduled outage retries, not a weeks-long daemon crossing its renewal threshold. Collector/delivery workers pause during unresolved renewal; successful retained-record replay does not establish uninterrupted collection during that pause. Metrics/identity are exercised here; earlier log/VictoriaLogs proofs retain their own scope.

## Executed checks and environment

Go1.26.10, PostgreSQL17, schema29 and VictoriaMetrics1.154.0. The runner owns an authenticated disposable loopback PostgreSQL cluster and non-owner runtime role. Sentinel is a separate OS process; the real API/domain runs in the Go test process behind actual verified TLS1.3/mTLS sockets. VictoriaMetrics is a separately selected actual executable. No standalone production API daemon, proxy, production identity provider or human commissioning is qualified.

| Check | Actual result | Evidence |
| --- | --- | --- |
| Stronger genuine-expiry acceptance, source002 | Runner/Go exit0; two required tests pass; zero skips; no timeout; frozen source unchanged; cleanup complete | [live002](../../artifacts/verification/sentinel-expiry-live-002.json), [Go events](../../artifacts/verification/sentinel-expiry-live-002.json.go.jsonl) |
| Initial expiry acceptance, source001 | Runner/Go exit0; two tests pass; zero skips; original assertions retained | [live001](../../artifacts/verification/sentinel-expiry-live-001.json), [Go events](../../artifacts/verification/sentinel-expiry-live-001.json.go.jsonl) |
| Focused identity/listener/renewal races, source001 | Exit0;25 passing test/subtest events; zero failures; six external skips excluded | [summary](../../artifacts/verification/sentinel-expiry-races-001.json), [events](../../artifacts/verification/sentinel-expiry-races-001.jsonl) |
| Scoped vet and native/API builds, source001 | Both exit0; no timeout; unchanged source | [static summary](../../artifacts/verification/sentinel-expiry-static-001.json) |
| Evidence-parser regressions | Two tests pass; exit0 | Logs/hashes and exact command in the static summary |

The live command runs `go test -race -p=2 -json ./internal/platform -run '^(TestSentinelExpiryPostgresAutomaticPendingRecovery|TestSentinelExpiryPostgresLostIssuanceRetainsBacklog)$' -count=1 -timeout=3m`. The owning wrapper bounds the process group to240 seconds and reaps it. No terminated wrapper or orphan's logs are accepted as a successful run. Reproduction prerequisites and the runner command are in [the renewal runbook](../sentinel/RENEWAL.md#verification).

### Six excluded component skips

| Test | Missing component-run prerequisite and qualification boundary |
| --- | --- |
| `TestSentinelLogPostgresDurableReceipts` | Dedicated PostgreSQL/log-collector lab absent; historical receipt evidence keeps its scope |
| `TestSentinelExpiryPostgresAutomaticPendingRecovery` | Explicit expiry lab absent in component run; independently passes live001/live002 |
| `TestSentinelExpiryPostgresLostIssuanceRetainsBacklog` | Explicit expiry lab absent in component run; independently passes live001/live002 |
| `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection` | Dedicated installed-native database/environment absent; older acceptance is not relabeled29 |
| `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay` | Separate native/VictoriaLogs lab absent; not run in this increment |
| `TestSentinelRenewalPostgresVictoriaStoresCrashReplay` | Separate VM/VL renewal lab absent; ordinary renewal live014 retains its earlier scope |

The aggregate retains every original skipped name/reason. The count increased from the prior renewal component run because the two new expiry tests deliberately require their own disposable environment. No skipped event contributes to qualification; this is not a full backend-suite run.

## Source identities, changed files and handoff

Base Git revision is `f832b43dd8852a23be13c3d32d7fe3883ead5b8f`, with extensive preserved uncommitted work. Source001 archives392 declared files, including the example YAML and Python parser tests beyond the runner's390-file manifest. Source002 derives from001 and changes only `backend/internal/platform/sentinel_expiry_live_test.go`, adding actual telemetry denial and SQL activation-time assertions. All archive entries match their manifests; both frozen trees remained unchanged. Earlier static/component checks keep source001 scope; source002's stronger live test compiled and ran under race. The aggregate lists ten shared-tree files that had already diverged at capture; subsequent shared changes receive no qualification from these runs.

Created: `backend/internal/platform/sentinel_expiry_live_test.go` and this report. Modified: existing CA fixture helper in `sentinel_test.go`, complete migration replay in `sentinel_renewal_live_test.go`, the reusable `scripts/run-ipfix-pilot.py`, and relevant plan/runbook/audit/task/status records. No production runtime behavior, API contract, new migration or security exception was introduced by this increment. Existing renewal/configuration/samples/operator-revocation contracts and current schema readiness are reused. Replaying migrations1–29 does not qualify concurrent typed software inventory.

The original integer is `9007199254740993`; VictoriaMetrics projects/query-returns float64 `9007199254740992`. Exact protected originals remain authoritative for that integer. Query visibility is not exact uint64 storage, multi-store atomicity or a production latency guarantee.

SHA256 pins bind this report to the locally retained artifacts. The aggregate pins14 source/result/log files. Copy them and both archives with the report; hashes alone supply neither independent signatures nor external retention.

| Artifact | SHA256 |
| --- | --- |
| [Aggregate](../../artifacts/verification/sentinel-expiry-final-001.json) | `1bbb477da4e08a257872825f6ea14e607f6c8f0597a4a8f6547a4c873371ff8d` |
| [Source001 manifest](../../artifacts/verification/sentinel-expiry-source-001.json) | `e2be2b505f9b509b888ca6f7f90ff86628b561a6e51a6c2ef8f251c061b87545` |
| [Source001 archive](../../artifacts/verification/sentinel-expiry-source-001.tar.gz) | `d1c199191b4c5683ee56813c011ab760689858c0af290524c2bd96f61c4c9df9` |
| [Source002 manifest](../../artifacts/verification/sentinel-expiry-source-002.json) | `e62f526e4a5a727eb7a92139680d3d0800819ea711fb49be43f0e1ae820dfd41` |
| [Source002 archive](../../artifacts/verification/sentinel-expiry-source-002.tar.gz) | `eaa3736097189aee5cf515ed2d96c341d5631da011fd5de8a5ccda42ffcf2627` |
| [Live001](../../artifacts/verification/sentinel-expiry-live-001.json) | `d45437a91d2b04169a4799c5ff75f9cac72c079d1086e84f42e55accf52da860` |
| [Live001 Go events](../../artifacts/verification/sentinel-expiry-live-001.json.go.jsonl) | `09b1c09ecfd4932b9dc4e53ca051aa5036efc059ebb2f62d1b3357aa79132422` |
| [Live002](../../artifacts/verification/sentinel-expiry-live-002.json) | `1c30f0e23223b064f4f952f651318d90ff508986d3ece455dad8c76eadd19204` |
| [Live002 Go events](../../artifacts/verification/sentinel-expiry-live-002.json.go.jsonl) | `a2bb2cf0ab20b31342590c2f900799ac136972984257e322c31761d55ffacba4` |
| [Race summary](../../artifacts/verification/sentinel-expiry-races-001.json) | `c7cc2b20d18d9690e88298c8ee83148d7bf4ffeaaaca5d37590a3b36cda7edb9` |
| [Race events](../../artifacts/verification/sentinel-expiry-races-001.jsonl) | `c24051d32706724fceb81840e260a6571eb9fe88f4c5fe7573ebe0eb212d61b3` |
| [Static summary](../../artifacts/verification/sentinel-expiry-static-001.json) | `16dd776d710aa4b5bc866bda85c6e2c0e62f05b139d609d6ba9e79a9216596bd` |

## Remaining release gaps and next action

Approved expired-unreceived/expired-pending identity recovery, CA replacement/compromise and bounded history reclamation remain unimplemented. Preserve manifests, intent, keys and backlog when stranded; do not delete/re-enroll/relax TLS as a test workaround.

Native ENOSPC/EDQUOT/inode exhaustion, power/host loss, fleet/long-backlog fairness, poison-item handling, bandwidth/resources, Linux distribution/service packaging and signed update/rollback remain unqualified. Security-event/FIM/hardware and remaining typed families follow [the existing family plan](../plans/SENTINEL-NEXT-FAMILIES.md). Coordinated restoration of actual endpoint/pending/outbox keys, protected originals and VictoriaMetrics/VictoriaLogs remains separate from [SQL-only certificate-history recovery](RECOVERY-CERTIFICATE-HISTORY-028.md).

Next identity action: define an approved same-agent recovery contract for expiry before a validated issuance reaches the endpoint, with old authority fenced and immutable backlog provenance retained. Native disk/fleet qualification and the independently active typed-family work continue under their own scope. No production deployment, credential change or destructive operation occurred.
