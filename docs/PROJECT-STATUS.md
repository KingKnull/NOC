# AETHER ATLAS — project-status index

Updated: 15 November 2026. This is a navigation and continuity index, not a second implementation registry or a production certification. Read current source and the evidence relevant to the active task; historical summaries can lag ongoing development.

## Engineering policy

Root [AGENTS.md](../AGENTS.md) and the [Principal Engineer charter](PRINCIPAL-ENGINEER-SPEC.md) govern repository work. The product is strictly AI-free under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Prior optional AI feature IDs remain historical records and are excluded from implementation. One primary agent works within the current user-authorized task.

## Authoritative records and architecture entry points

The local development console now loads the configured Log Intelligence store
and protected spool from `.local/logs-dev`. [The deployment guide](log-intelligence/DEPLOYMENT.md)
documents provisioning and subsequent startup; [LOG-LOCAL-001](../task.md#log-local-001--local-log-store-and-protected-spool--14-november-2026)
records passing authenticated empty-store health/search/analytics, access denials
and retained credential/permission checks. The subsequent
[local Sentinel API-log setup](sentinel/LOCAL-API-LOGS.md) now enrolls this host
and collects actual API logs, with exact original/index visibility and normal
restart/key/queue preservation checked through the existing development approval
accounts. [SENTINEL-LOCAL-001](../task.md#sentinel-local-001--enrolled-local-api-log-collection--15-november-2026)
retains that bounded pilot; fleet, recovery/capacity and production qualification
remain separate.

The SEC503 localhost/offline increment now includes a shared incident network
window, reviewed Zeek/Suricata metadata, owned findings, coverage disclosures,
advisory record-size baselines and scored original exercises. Its installed/native
and browser evidence, limits and reproducible commands are in
[the local SEC503 runbook](LOCAL_SEC503_PILOT.md). This is bounded pilot validation,
not qualification of the complete platform or production sensors.

The [SEC503 real-store follow-up](reports/SEC503-REAL-STORE.md) now qualifies the
declared offline metadata path through actual VictoriaLogs and the built console,
including historical clock correction, controlled missing-index replay repair,
API/journal reopen and current site revocation. The original indexing test-double
evidence remains historical. Next SEC503 action: an operator completes the fresh
worksheet and obtains independently reviewed acceptance. The [guided entry](LOCAL_SEC503_PILOT.md#guided-operator-entry)
now prompts for those answers with one local command, preserves exact/unknown
values and prepares a pending hash-bound review; fixture/tooling checks do not
complete human acceptance. The four newly named
Elastic screenshots were rechecked in [the existing assessment](reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md);
The subsequent authorized [operator exploration increment](reports/OPERATOR-EXPLORATION-REFINEMENTS.md)
implements query-bound log histograms/fields/columns, scoped alert rule health and
filters, a Telegraf Linux CPU/memory grid/table, and reviewed incident templates
with persistent queue filters. Its separate localhost PostgreSQL/VM/VL/browser
pilot passed actual queries, template persistence and retirement. Frozen-source
component and regression evidence belongs to OPS-UI-001 in [task.md](../task.md),
not to the earlier SEC503 pilot or concurrent Sentinel work. Native/fleet grid
support, closure-cohort summaries, general index rebuild and independently
reviewed human acceptance remain open.

| Need | Existing record and role |
| --- | --- |
| Current implementation/session work | [task.md](../task.md); authoritative implementation/session registry |
| Detailed remaining capability work | [MISSING_FEATURE_TASKS.md](../MISSING_FEATURE_TASKS.md); inspect current source before using older baseline rows |
| Complete capability inventory | [Feature register](ENTERPRISE_FEATURE_GAP_REGISTER.md); [editable catalogue](feature-register/catalogue.json), generated JSON/CSV; preserve IDs and generator contract |
| Changes and verification history | [BUILD_STATUS.md](BUILD_STATUS.md), task increments, [verification artifacts](../artifacts/verification/summary.json), and subsystem ledgers |
| System architecture and integrations | [ARCHITECTURE.md](ARCHITECTURE.md), [decisions](ARCHITECTURE_DECISIONS.md), and actual consumers in `backend/internal/platform/` |
| Database/API contracts | [DATA_MODEL_AND_API.md](DATA_MODEL_AND_API.md), [OpenAPI](../api/openapi.json), migrations in `backend/db/migrations/` and runtime/recovery validators |
| Security | [THREAT_MODEL.md](THREAT_MODEL.md), [deployment/security](DEPLOYMENT_AND_SECURITY.md), [log security](log-intelligence/SECURITY.md) |
| Logs | [Log module overview](log-intelligence/README.md), [architecture](log-intelligence/ARCHITECTURE.md), [implementation/qualification ledger](log-intelligence/IMPLEMENTATION.md) |
| Native endpoint agent | [AETHER SENTINEL audit](AETHER_SENTINEL_AUDIT.md), [native implementation](sentinel/README.md), [log receipt/restart evidence](reports/SENTINEL-LOG-RECEIPTS.md), [enrolled real-store log evidence](reports/SENTINEL-ENROLLED-LOGS.md), [native ownership ADR-012](ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection); Linux release remains unqualified |
| Native storage pressure/replay | [Known-staging/kernel report](reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md), [enrolled metric pressure report](reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md), [runbook](sentinel/STORAGE-PRESSURE.md); bounded pilot only, durable rejection/fleet/release gates remain open |
| Collector storage failure/fix evidence | [Installed filesystem failure](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md), [isolated WAL candidate](ATLAS_SENTINEL_WAL_CANDIDATE.md); original recovery with reported drops is not loss-free acceptance |
| Audits and delivery order | [Project gap audit](PROJECT_GAP_AUDIT.md), [enterprise source audit](ENTERPRISE_NOC_SOURCE_AUDIT.md), [execution roadmap](EXECUTION_ROADMAP.md) |
| Release requirements and acceptance | [Product requirements](PRODUCT_REQUIREMENTS.md), [testing/acceptance](TESTING_AND_ACCEPTANCE.md), [pilot support matrix](PILOT_SUPPORT_MATRIX.md) |
| Installation and operation | [README](../README.md), [development/commissioning](DEVELOPMENT.md), [installation/upgrades](INSTALLATION_AND_UPGRADES.md) |

## Source reconciliation and limits

The inspected source uses Go/pgx/PostgreSQL, React19/TypeScript/Vite, Telegraf/VictoriaMetrics and deterministic log/journal/VictoriaLogs. Native control-plane027, certificate history028 and typed software records029/FIM030 extend the same architecture. Common schema compatibility declares30 with complete ordered migration-set admission. Earlier schema evidence retains its original scope. [Software inventory evidence](reports/SENTINEL-SOFTWARE-INVENTORY.md) proves its native-process/mTLS/PostgreSQL slice and typed SQL archive/restore; it does not certify coordinated endpoint/original/metric/log-store recovery. See the [recovery contract](RECOVERY_SCHEMA_COMPATIBILITY.md) and exact source manifests before applying any qualification to current shared code.

The feature inventory retains 309 rows, but older summaries have differing implementation counts. Use the editable catalogue and generator consistency check for catalogue totals, then reconcile new source increments against the affected rows. Do not copy baseline counts into new claims or automatically mark capability acceptance passed.

Application source changes and untracked implementation work were already present during adoption. They were preserved; this documentation work did not qualify them. The [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md) records the exact scope and documentation checks. Existing live identity/RLS/device/paging/restore/HA/capacity release gates remain subject to their own evidence; this adoption closes none.

## Active work and next executable action

**ENG-002 — build the entire platform:** active, with agents explicitly authorized by the user. [Full build plan](plans/FULL-PLATFORM-BUILD.md) and [task.md](../task.md) retain the entire requirement/capability/release scope. Recovery integrity and bounded approved discovery have retained installed lab evidence. Native Linux system/process/service/probe scheduling, encrypted outbox and direct mTLS/enrollment/configuration/receipt source now exist; central installed verification is underway. The [native console/listener runbook](sentinel/DEPLOYMENT.md), [discovery report](reports/NETWORK-DISCOVERY-VERIFICATION.md) and [native component ledgers](sentinel/README.md) distinguish their exact scope. Remaining families, certificate renewal, unified logs, packaging/updates, enterprise workflows and production gates remain required.

Frontend typing,162 tests and eight hydrated native-console fixture checks passed. Python regression ran364 tests with122 skips, exit0; skips are not verification. Full backend suite, vet and seven-binary/frontend build passed in their recorded snapshots. Frozen schema027 native installed acceptance passed15 test events/0 skips using actual PostgreSQL17 and VictoriaMetrics1.154.0; [the retained report](reports/NATIVE-DISCOVERY-INTEGRATION.md) separates exact originals, receipts, query values and later request-budget regressions. Subsequent certificate028 source has its own pending qualification. The NET-001 catalogue remains partial, with broad supported-estate/protocol/identity and production acceptance still open.

**ENG-001 — adopt the principal engineering guidance:** complete within its documentation scope. Implementation and passing documentation verification are recorded in [task.md](../task.md) and the [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md). Product qualification is not applicable to this documentation-only task.

The native log receiving slice now passes controlled actual-daemon crash/restart/replay into protected originals and non-owner PostgreSQL27; [its report](reports/SENTINEL-LOG-RECEIPTS.md) pins sources/results and excludes actual VictoriaLogs/enrolled-log/fleet/storage/release qualification. Next: finish current installed recovery/discovery verification, integrate the reusable log runtime into the native enrolled daemon/configuration/health path, and run actual VictoriaLogs/tenant/restart negatives before extending backlog acceptance. Preserve unrelated ongoing work, keep implementation and qualification separate, and continue the full-project objective across sessions. The former schema020/021 mismatch remains historical; current integrity fixes enforce complete migration ledgers and nonblocking protected-file validation.

Native enrolled log forwarding now passes an actual separate Sentinel process through TLS1.3/mTLS, protected originals, non-owner PostgreSQL27 and VictoriaLogs1.54.0, including two SIGKILLs, deliberately lost replies and scope isolation. [The final report](reports/SENTINEL-ENROLLED-LOGS.md) pins source002,344 library/CLI and68 platform passing race test events, all four skipped external paths and independent live002 acceptance. Full Linux release remains unqualified. Next native identity dependency: certificate renewal/fingerprint history and retained-provenance replay, followed by native storage/fleet/resource and signed package/update qualification.

Schema028 now has independent [certificate-history database recovery evidence](reports/RECOVERY-CERTIFICATE-HISTORY-028.md): actual encrypted PostgreSQL archive/independent-key restore retained active/retired/pending history and old-fingerprint receipt metadata. Frozen installed races passed22 events/0 skips; full schema/recovery races129 events/0 skips;3 actual SQL upgrade/fingerprint/guard checks and scoped vet passed. These SQL fixtures do not qualify endpoint private-key possession, authenticated restored renewal, protected originals or metric/log store restoration. Next: complete the separately owned native renewal process/store acceptance and coordinated key/original/store recovery; full ENG-002 and production recovery remain IN_PROGRESS/UNQUALIFIED.


Native certificate continuity now passes the [schema028 manual/startup process/store pilot](reports/SENTINEL-CERTIFICATE-CONTINUITY.md): lost issuance/activation replies, retired-transport denial, unchanged queued provenance/keys/producer, exact historical originals and actual VM/VL visibility. Live014 runner/Go exit0, zero skips, no timeout, frozen source unchanged and cleanup complete;124 library/12 platform race events,26 SQL/API and7 frontend checks pass, with four excluded external component skips and scoped vet/builds. The report pins source archives and34 artifacts/history hashes. This supersedes the pending ordinary-renewal qualification above; genuine scheduled expiry, CA/expired-unissued recovery, native disk/fleet/resources, typed remaining families, signed distribution/update and coordinated actual keys/originals/store recovery remain open. Next: installed genuine-expiry and automatic-renewal-outage acceptance plus the existing typed-family plan; full ENG-002 and Linux release remain IN_PROGRESS/UNQUALIFIED.


Native genuine certificate expiry now passes [the source002/schema29 follow-up](reports/SENTINEL-CERTIFICATE-EXPIRY.md): two real daemon/mTLS tests verify same-HTTP2 configuration/telemetry denial after expiry, fresh handshake denial, persisted startup-due automatic renewal through activation outage beyond prior expiry, exact historical original/actual VM query and retained-connection denial after committed revocation. Lost issuance followed by expiry preserves pending/backlog but cannot restart ordinarily (exit1/no handler requests). Runner/Go exit0, zero live skips, no timeout, unchanged frozen source and cleanup complete;25 scoped race events pass with six itemized excluded external skips; vet/native/API builds and two parser tests pass. This supersedes the corresponding pending expiry follow-up above only within its declared archived scope; subsequent shared-tree changes and software inventory remain independently unqualified. Next identity dependency: approved same-agent expired-unreceived recovery retaining immutable backlog and fencing prior authority. Native disk/fleet/resource, remaining collector, signed distribution/update and coordinated actual key/original/store gates remain open; full ENG-002/Linux release stays IN_PROGRESS/UNQUALIFIED.


Native lost-issuance recovery now passes [the source003/schema29 follow-up](reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md). It retrieves only an already-issued valid pending certificate with the matching retained key/intent through current operator approval/export, then ordinary new-key activation and unchanged historical replay. Real deferred export-COMMIT failure and revocation after export are denied. Runner/Go exit0, three required live tests/zero skips, no timeout, unchanged source/cleanup complete;236 scoped passing race events with nine excluded external skips; vet/native/API builds and25 API/parser checks pass. Source/result/failure hashes are pinned; concurrent tree/software/UI work keeps independent evidence. This supersedes the bounded existing-valid-pending portion of the expired-unreceived gap above; unissued/expired candidates, key-loss and CA recovery remain absent. Next native release action: actual queue storage-pressure/restart qualification with retained original/backlog identity and explicit loss accounting. Fleet/resources, remaining collector qualification, signed distribution/update and coordinated actual key/original/store recovery remain open; full Linux/platform stays IN_PROGRESS/UNQUALIFIED.


Native typed software inventory029 now has a [source-bound integration report](reports/SENTINEL-SOFTWARE-INVENTORY.md) and [runbook](sentinel/SOFTWARE-INVENTORY.md). Final actual-process/dpkg2039/mTLS/non-owner PostgreSQL pilot passes crash/orphan replay, independent retries while numeric delivery continues, exact receipts, independent review and current scope/site/RLS/atomic publication negatives. Native213/scoped platform19/corrective25 race events pass; eight external platform skips are excluded. Actual encrypted schema029 archive/restore19 events preserves typed SQL metadata with unusable original references; four real SQL checks,23 API,177 frontend tests,17 hydrated offline cases, typing/build and complete frozen backend vet/build pass. Full four-package race001 timed out10m after two fixture failures and remains FAILED/incomplete; corrective runs do not turn it into full verification. The bounded inventory slice is IMPLEMENTED/PASSED/PILOT_VALIDATED; full ENG-002/Linux/platform stays IN_PROGRESS/UNQUALIFIED. Next native action: typed read-only FIM/policy/baseline integration, alongside independently retained storage/fleet/full-regression/release and actual key/store-recovery gates. Concurrent approved identity recovery remains separately owned.


Native known failed-staging recovery now passes [the source-bound storage lab](reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md): six actual tmpfs metric/log/software byte/inode ENOSPC cases preserve admitted originals/keys/checkpoints through SIGKILL/reaped writers and new-process restart, then local fixture ACK/next-sequence behavior. Kernel003 test/Docker/runner exit0, zero skips/no timeout and cleanup confirmed. Native003 passes312 scoped race events/two explicit excluded skips plus vet/native build; baseline old-writer failures and concurrent FIM export regression/correction are retained. [SEN-STORAGE-001](../task.md#eng-002--sen-storage-001--native-known-failed-staging-and-kernel-pressure--15-november2026) and [runbook](sentinel/STORAGE-PRESSURE.md) declare the component-only scope and artifact hashes. This supersedes the pending known-staging/native-kernel portion of the disk gate above; it does not qualify media/power/host/key loss, enrolled pressure/delivery, long/fleet/resource drain or continuous collection. Next native reliability action: enrolled bounded pressure and long offline replay with actual stores, live/historical fairness and durable rejection/loss reporting. Separate FIM and full Linux/platform release work remain IN_PROGRESS/UNQUALIFIED.


### Explicit native file integrity — 15 November 2026

[Integration report](reports/SENTINEL-FILE-INTEGRITY.md) and [runbook](sentinel/FILE-INTEGRITY.md): bounded explicit-file hashing/metadata, independent endpoint path authority, shared typed originals/receipts and additive030 current reviewed baselines now integrate with the existing daemon, SQL and React console. Installed002 passes actual separate process/mTLS/non-owner PostgreSQL30 real file changes/parent replacement/partial failure, orphan/SIGKILL/restart/exact receipts and atomic/authority/RLS/category negatives; one required test, zero skips, unchanged source and cleanup. Native301/platform73 race events pass with one/nine itemized exclusions. Actual encrypted SQL archive/restore19 events/zero skips preserves SQL FIM metadata; no actual original/store/key restore claim. Frontend188/check/build,19 offline hydrated cases,26 API checks, three SQL checks and complete frozen backend vet/native/API builds pass. Retained runtime-fixture/export/API failures were fixed without weakened bounds. [Aggregate](../artifacts/verification/sentinel-fim-final-030-001.json) pins artifacts and four archives; full backend races remain separately FAILED/incomplete. This slice is IMPLEMENTED/PASSED/PILOT_VALIDATED; full Linux/platform IN_PROGRESS/UNQUALIFIED. Next: independently active enrolled pressure, then deterministic native security/event and reviewed FIM incident/evidence contracts. Recursive watches, intermediate/actor claims, fleet/storage/resources, signed releases and coordinated actual recovery stay open.


### Enrolled native metric storage pressure — 15 November 2026

[Installed pressure report](reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md) and
[SEN-STORAGE-002](../task.md#eng-002--sen-storage-002--enrolled-native-metric-pressurereplay--15-november2026)
now qualify two bounded actual native/private-tmpfs byte/inode ENOSPC and restart
cases through mTLS, non-owner PostgreSQL30 receipts/protected originals and actual
VictoriaMetrics queries. Final installed004 runner/test exit0, three pass events,
zero skips/no timeout/confirmed cleanup; component004318 scoped race events with
two itemized excluded skips, kernel004 six cases and two parser tests pass.
Failed runner003 is retained and remains unqualified. Final source797-file archive
and16 direct/47 aggregate artifact hashes bind this metrics-only embedded-API
pilot. Concurrent runtime/software changes remain outside that qualification.
Implementation IMPLEMENTED, verification PASSED, declared scope PILOT_VALIDATED;
full Linux/platform IN_PROGRESS/UNQUALIFIED. This supersedes the pending enrolled
bounded metric pressure portion above only. Next reliability action: implement
durable capacity/rejection/loss accounting with explicit disk-full semantics,
then qualify log/typed/long/fleet replay fairness/resources. Standalone API/proxy,
signed packaging/update/rollback and media/power/host/key/coordinated actual
store recovery remain open. Preserve independently active FIM/operator work.

### Explicit file-comparison investigation — 15 November 2026

[Report](reports/SENTINEL-FIM-INCIDENTS.md), [operating contract](sentinel/FILE-INTEGRITY-INCIDENTS.md)
and [SEN-FIM-INCIDENT-030](../task.md#eng-002--sen-fim-incident-030--explicit-fim-investigation-incident--15-november2026)
record real protected-original comparison→ordinary incident integration, exact
retry after baseline advancement and current-authority/provenance fences. Final
native/mTLS/non-owner PostgreSQL30 installed005 passes one required test/zero
skips with COMMIT rollback and reviewer/disable/revoke negatives; platform00598
scoped race events pass with ten explicit external exclusions. Frontend191 tests,
eight hydrated offline checks, typing/build,26 API checks and complete frozen
backend vet/build pass. Three archives and58 artifact hashes retain exact sources
and failed attempts. The separate software timestamp fix passes real SQL/query
fixtures through nanoseconds/second rollover, without an installed software claim.
No migration or production operation. This FIM incident slice is
IMPLEMENTED/PASSED/PILOT_VALIDATED; full ENG-002/Linux/platform remains
IN_PROGRESS/UNQUALIFIED, and earlier full-backend races remain FAILED/incomplete.
Next: finish/qualify independently active durable metric capacity accounting
(SEN-STORAGE-003), then reviewed deterministic events/rules and remaining
replay/fleet/resources/signed-release/coordinated actual recovery gates. Generic
incident enum validation is recorded as a separate bounded follow-up.
