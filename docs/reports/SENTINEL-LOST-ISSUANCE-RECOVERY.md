# SENTINEL recovery after a lost issuance reply

15 November2026. **An expired endpoint can now recover its exact still-valid replacement certificate when the server already committed issuance and the matching key/intent survived locally.** The source-bound process/store pilot passes; the complete Linux release remains unqualified. See [ADR-019](../decisions/SENTINEL_LOST_ISSUANCE_RECOVERY.md), [the plan](../plans/SENTINEL-LOST-ISSUANCE-RECOVERY.md) and [the runbook](../sentinel/RENEWAL.md#explicit-recovery-of-a-lost-pending-issuance).

| Field | Declared status |
| --- | --- |
| Implementation | `IMPLEMENTED` for existing pending issuance approval/export and native recovery commands; full SENTINEL `IN_PROGRESS` |
| Verification | `PASSED` for frozen source003 live and separately scoped source001 library/platform/static/API checks |
| Qualification | `PILOT_VALIDATED` for the declared native/mTLS/PostgreSQL29/metric path; full Linux release `UNQUALIFIED` |
| Blocker | `NONE` for this slice; unissued/expired-pending/key-loss/CA recovery remains unavailable |
| Evidence | [Aggregate](../../artifacts/verification/sentinel-recovery-final-001.json), [live003](../../artifacts/verification/sentinel-recovery-live-003.json), retained sources/results/failures |

## Implemented behavior

The existing session API adds `POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/certificates/{request}/recover-issuance`. A current site-scoped lead/admin explicitly approves the exact previous fingerprint, CSR digest and nonempty reason, with CSRF. Inside the existing transaction it rechecks workspace/asset/source/agent authority, expired current identity, pending next generation, immutable issuance/history and current provisioned-CA validity. It returns only the original public `RenewalResponse` after committing a safe approval/export audit. Export creates no certificate or generation and changes no transport authority. Repeated exports recheck current state and audit again; stale/mismatched intent conflicts use the existing412 response.

The stopped endpoint's `recovery-request` command prints public intent identifiers/digests. `recover-renewal --issuance-file` reads a bounded private owned regular file under the existing identity lock. Explicit historical manifest validation grants no expired transport authority. Import must match the retained key/signed CSR, agent/workspace/site/asset/source, unchanged CA, previous fingerprint and complete fingerprint history. It durably saves the validated issuance before normal new-key mTLS activation. Success requires an activation acknowledgment and atomic local identity commit. Failed/ambiguous activation preserves pending state; ordinary `renew`/`run` can reconcile it. The daemon subsequently reconciles queue metadata and replays unchanged originals/producer.

This is one current operator approval, not independent two-human review or a signed offline approval envelope. A public import alone proves no operator approval: the earlier committed issuance already authorized that key, while actual activation independently checks current server authority. Expired old TLS never retrieves a certificate; revoked identity cannot resurrect through recovery.

Created: `backend/internal/sentinel/renewal_recovery.go`, `backend/internal/platform/sentinel_renewal_recovery.go`, its component test, `sentinel_recovery_live_test.go`, ADR019, plan and this report. Modified: the existing CLI, local expiry/import tests, route registration, bounded failed-store test diagnostics, native OpenAPI generator/contract and three-test expiry runner. Existing runbook/audit/task/status records carry continuity. No production operation, new migration, identity store, enrollment token, CA override or remote-execution facility was introduced.

## What the live pilot proved

Three required tests pass without skips, with runner/Go exit0, race enabled, no timeout, unchanged frozen source and complete cleanup. Separate actual Sentinel processes use verified TLS1.3/mTLS sockets with the real Go API/domain in a test process, non-owner PostgreSQL17/schema29 and VictoriaMetrics1.154.0. Only initial enrollment issuance is backdated to obtain a signed leaf expiring about15 seconds later; all subsequent certificate validation, scheduling, PostgreSQL and recovery use actual wall time.

The existing automatic-outage and fail-closed ordinary restart tests still pass. The new recovery test commits issuance, deliberately loses its reply, waits for genuine old-leaf expiry and runs the actual inspection/recovery commands. A wrong import makes no handler request or pending-state change. A blocked activation exits1 but retains validated issuance; retry activates generation2. The restarted daemon replays the old-fingerprint metric with the same producer, original timestamp, ciphertext and exact protected original. The actual historical query is visible after**10,313ms,52 attempts**, within45 seconds with normal store settings. Current migration replay, SQL history/immutability/RLS fences also pass.

A disposable deferred PostgreSQL trigger rejects COMMIT after the approval/audit code executes. The API returns500, exposes no approved issuance and retains zero approval audit rows. After removing only that test trigger, exact approval/export commits without advancing generation. A separate genuine-expiry agent obtains an export, is then revoked, and fails activation despite possessing the valid replacement key/certificate. Its old manifest, backlog and revoked generation1 remain unchanged. The trigger/databases/processes belong only to the disposable lab.

The original counter is `9007199254740993`; VictoriaMetrics projects/query-returns float64 `9007199254740992`. Exact originals remain separate authoritative evidence. This pilot does not qualify exact uint64 metric storage, multi-store atomicity, continuous collection or resource targets.

| Check | Actual result | Evidence |
| --- | --- | --- |
| Stronger expiry/recovery/COMMIT/revocation pilot, source003 | Three required tests pass, zero skips, clean exit0 and cleanup | [live003](../../artifacts/verification/sentinel-recovery-live-003.json), [Go output](../../artifacts/verification/sentinel-recovery-live-003.json.go.jsonl) |
| Sentinel/control/log/CLI library races, source001 |220 passing test/subtest events; zero failures; one external skip excluded | Logs and command in [checks](../../artifacts/verification/sentinel-recovery-checks-001.json) |
| Platform `^TestSentinel` races, source001 |16 passing events; zero failures; eight external skips excluded | Same checks summary |
| Scoped vet and native/API builds, source001 |Both exit0, no timeout, unchanged snapshot | Same checks summary |
| Existing API and runner-parser regressions, source001 |23 API plus two parser tests pass; no skips; exit0 | [Python evidence](../../artifacts/verification/sentinel-recovery-python-001.json) |

### Nine excluded component skips

| Test | Missing prerequisite / separate scope |
| --- | --- |
| `TestSoftwareInventoryActualHostComparison` | Explicit actual-host dpkg comparison opt-in absent; no software qualification here |
| `TestSentinelLogPostgresDurableReceipts` | Dedicated legacy log/PostgreSQL lab absent |
| `TestSentinelExpiryPostgresAutomaticPendingRecovery` | Explicit expiry lab absent in component run; independently passes live003 |
| `TestSentinelExpiryPostgresLostIssuanceRetainsBacklog` | Explicit expiry lab absent in component run; independently passes live003 |
| `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection` | Separate installed-native database/environment absent |
| `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay` | Separate native/VictoriaLogs environment absent |
| `TestSentinelRenewalPostgresVictoriaStoresCrashReplay` | Separate VM/VL ordinary-renewal lab absent |
| `TestSentinelExpiryPostgresApprovedLostIssuanceRecovery` | Explicit recovery lab absent in component run; independently passes live003 |
| `TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences` | Separate installed-software/native/PostgreSQL environment absent |

Original names/reasons are retained in the aggregate/logs. No skipped event qualifies a path. This is scoped verification, not a full backend-suite or frontend qualification.

## Failed attempts, source identity and handoff

The initial component attempt expected409 instead of the existing412 conflict mapping; the test expectation was corrected without changing production errors. Source001 live passed the initial recovery assertions. Source002 added COMMIT and post-export revocation checks but failed both metric projection checks. Its exact Go/private/PostgreSQL output remains retained; it had no timeout and cleaned up. The original failure did not retain VictoriaMetrics logs, so its underlying store failure is unproven. Standalone actual imports passed on both `/tmp` and workspace scratch. Source003 adds bounded failed-store logs and runs with owned workspace `TMPDIR`, initially2,473,914,368 free bytes, retaining normal store settings. Live003 passes all stronger checks. Native pressure resilience remains unqualified; no failed run is relabeled passing.

Each archive contains406 declared files from base Git `f832b43dd8852a23be13c3d32d7fe3883ead5b8f` plus preserved uncommitted work. Source002 changes only the live recovery test relative to001;003 changes only the existing live-store diagnostic helper relative to002. All production runtime bytes are identical across these sources. Archive entries/manifests/frozen trees match. The aggregate lists three files already diverged in the shared tree at capture; later concurrent changes receive no qualification. Current schema29 replay does not qualify independently active software/UI work.

The aggregate pins24 source/result/log/diagnostic artifacts. Copy them and the archives with this report, preserving permissions on private diagnostics. SHA256 pins provide integrity, not independent signatures or external retention.

| Artifact | SHA256 |
| --- | --- |
| [Aggregate](../../artifacts/verification/sentinel-recovery-final-001.json) | `4eb38ba96b4b4f9344000bc821a5616d88604e789e3154719db4e83bf2ab4459` |
| [Source001 manifest](../../artifacts/verification/sentinel-recovery-source-001.json) | `74befdc3ee7b904dbf80d16d2e69d19cd88e0d7a696350f5fc37b33b83801edb` |
| [Source001 archive](../../artifacts/verification/sentinel-recovery-source-001.tar.gz) | `9db640ae3c288a88734f6dd4d2959a2c01584f0a04d2b4630df6051ca45b90fd` |
| [Source003 manifest](../../artifacts/verification/sentinel-recovery-source-003.json) | `48209b3dd085ef1254e26c715aecbcfaf6e37cceb5aac9e0395cedf31d812c87` |
| [Source003 archive](../../artifacts/verification/sentinel-recovery-source-003.tar.gz) | `6a6f6be0f42722d204b6a1f443d3c5ae5eb2bbcd223e245a399837bead1856cc` |
| [Live003](../../artifacts/verification/sentinel-recovery-live-003.json) | `bb2714c4434e1b9c193d909b8501e9c17b3616bfeb9028cbb426d62e7564c9c3` |
| [Live003 Go output](../../artifacts/verification/sentinel-recovery-live-003.json.go.jsonl) | `4d67fa6a6967d59be31a2fa89b16299580eea3dd6814a9cd8134aa8c3fcb8f3a` |
| [Scoped checks](../../artifacts/verification/sentinel-recovery-checks-001.json) | `84ce110ffc96e51cdb48a74150e5924d41eff0c4de801093869db53660b305a8` |
| [Python checks](../../artifacts/verification/sentinel-recovery-python-001.json) | `07a3a5ca8ff51dd66859e91854505add9f2e69a80612fecba983491c2d31e0aa` |

Use the [runbook](../sentinel/RENEWAL.md#verification)'s `sentinel-expiry --race` command from source003 with an explicit owned `TMPDIR` and real VM binary. The runner requires all three tests, `go test -timeout=3m`, its owning240-second process-group bound, clean exits and cleanup. Choose new artifact names; do not overwrite evidence.

## Remaining work

This resolves only lost replies with an existing valid issuance and retained key/intent. Unissued or expired candidates, lost/corrupt keys, CA replacement/compromise and history reclamation remain unsupported. Native ENOSPC/EDQUOT/inode/power/host loss, long/fleet replay fairness, poison-item progress, resource targets, signed distribution/update/rollback and coordinated actual endpoint/original/metric/log-store restoration remain open. Earlier enrolled-log and SQL-history recovery reports retain their own scope.

Next executable release work: qualify the native queues under actual storage pressure and restart with exact backlog preservation and explicit loss accounting. Complete the independently active collector work under its own tests; neither this recovery command nor a heartbeat proves Linux production readiness.
