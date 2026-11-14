# Native SENTINEL and discovery integration

14 November 2026. ENG-002 remains active for the complete platform. This report records a delivered integration increment and its boundaries; it does not certify a production release.

## Implemented behavior

Bounded, independently approved discovery now honors explicit exclusions and probe-start limits, records real TCP/ICMP capability results and stages inventory for review without automatic adoption or inferring absence from silence. [Discovery evidence](NETWORK-DISCOVERY-VERIFICATION.md) retains its installed schema025 scope.

Native Linux system, process, read-only service and selected TCP/DNS/TLS/HTTPS probes share strict managed configuration, bounded scheduling and encrypted endpoint buffering. The direct TLS1.3 listener enrolls actual CSR identity against existing asset/site/source authority. Desired configuration, endpoint application reports and durable sample acceptance remain separate. Accepted originals are encrypted and fsynced before committed PostgreSQL receipts; existing VictoriaMetrics receives a retryable float64 projection. Source/receipt IDs remain stable across ambiguity and restart.

The React operator console reuses the existing operations styling. Its paired desired/reported revision strip makes pending application explicit; enrollment/configuration need independent review and provisioning tokens remain only in page memory. Native and discovery routes are included through generator helpers in the existing OpenAPI contract. Existing Telegraf/device collectors are preserved.

Primary integration files include `backend/cmd/noc-api/main.go`, `backend/internal/platform/server.go`, `sentinel_listener.go`, `sentinel_projection.go`, `sentinel_live_test.go`, `sentinel_body_limits_test.go`, `frontend/src/SentinelPanel.tsx`, `sentinelEvidence.ts`, `sentinel.css`, `frontend/tests/sentinel.test.mjs` and the discovery/SENTINEL OpenAPI helpers. See the [listener/runbook](../sentinel/DEPLOYMENT.md), [central contracts](../sentinel/CONTROL-PLANE.md) and [next-family plan](../plans/SENTINEL-NEXT-FAMILIES.md).

## Executed evidence

| Check | Actual outcome and scope |
| --- | --- |
| Frozen native installed snapshot005 | [JSON](../../artifacts/verification/sentinel-native-installed-027-005.json), [event log](../../artifacts/verification/sentinel-native-installed-027-005.jsonl):15 passing test/subtest events,0 failures,0 skips; unchanged frozen source. Actual PostgreSQL17/schema027/non-owner RLS and native TLS1.3 client, encrypted orphan on deliberate SQL failure, exact restart/retry/outbox producer, independent configuration approval/application distinction, secret redaction, immutable receipt/certificate fences and revocation. Actual VictoriaMetrics1.154.0 write and uncached query verified the projected value. |
| Exact value preservation | Protected original retains `9007199254740993`; metrics correctly projects its float64 representation, `9007199254740992`. Query visibility/value is tested separately from exact-original integrity. |
| Complete backend component suite | `go test ./... -count=1` passed. Installed opt-in environments were not enabled in this full run; they do not inherit installed claims. |
| Static analysis and builds | Full Go vet, all seven CLI binaries and frontend production build passed. The frontend retains the existing chunk-size warning; its main JS bundle is735.64KiB. |
| Frontend |162 tests passed,0 skips; typecheck passed. [Native browser evidence](../../artifacts/verification/sentinel-console-browser.json) passed8 hydrated synthetic scenarios with source hashes and1100/420/320 layouts. Discovery separately passed13 hydrated scenarios and4 SSR checks. Browser fixtures do not qualify live backend authority or source truth. |
| Python |364 tests ran,122 skipped, exit0. Skips remain unverified; [retained log](../../artifacts/verification/atlas-native-discovery-python_suite-027.log) lists them. Generated API contract23 checks passed separately. |
| Request-budget correction after complete-suite snapshot | `go test -race ./internal/platform -run '^TestSentinelEnrolled\|^TestNativeListener' -count=1` passed,8.932s. A real file reader/outbox/client/mTLS batch above256KiB preserved every original. Native and legacy log routes now honor their1MiB contract; ordinary requests remain bounded separately. This later focused check does not relabel the earlier full suite as testing every subsequent change. |

[Integration manifest and retained logs](../../artifacts/verification/atlas-native-discovery-integration-027.json) identify artifacts and named source files. Failed native attempts001–004 remain retained: trigger/generated-column issues, approval-status expectation, shared quota-label mismatch and cached/time-rounded query visibility were resolved before005 passed. Native query testing uses the exact capture clock and `nocache=1`; indexing alone is insufficient proof of query visibility.

## Current limits and continuation

The disposable VictoriaMetrics container was stopped after acceptance. PostgreSQL test databases/roles were created and cleaned by guarded helpers; shared cluster/data were preserved. No production deployment occurred.

Concurrent certificate history/renewal work has advanced current source to schema028 after the frozen027 acceptance. That newer work requires its own compatibility, installed/replay and package evidence. Schema027 proof must never be relabeled as schema028 or full multi-store recovery. The current log-enrollment owner retains its separate [installed report](SENTINEL-ENROLLED-LOGS.md).

NET-001 remains partial; native Linux and the complete platform remain unqualified for production. Supported-estate protocols/topology, remaining typed security/inventory/file-integrity/container/database families, certificate continuity, retention/forensic export, resource/fleet/storage failures, signed packages/updates, full multi-store backup/restore, HA/PITR and measured RPO/RTO remain required. The [full build plan](../plans/FULL-PLATFORM-BUILD.md) and `task.md` retain the complete objective and next executable work.
