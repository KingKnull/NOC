# AETHER ATLAS — project-status index

Updated: 14 November 2026. This is a navigation and continuity index, not a second implementation registry or a production certification. Read current source and the evidence relevant to the active task; historical summaries can lag ongoing development.

## Engineering policy

Root [AGENTS.md](../AGENTS.md) and the [Principal Engineer charter](PRINCIPAL-ENGINEER-SPEC.md) govern repository work. The product is strictly AI-free under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Prior optional AI feature IDs remain historical records and are excluded from implementation. One primary agent works within the current user-authorized task.

## Authoritative records and architecture entry points

The SEC503 localhost/offline increment now includes a shared incident network
window, reviewed Zeek/Suricata metadata, owned findings, coverage disclosures,
advisory record-size baselines and scored original exercises. Its installed/native
and browser evidence, limits and reproducible commands are in
[the local SEC503 runbook](LOCAL_SEC503_PILOT.md). This is bounded pilot validation,
not qualification of the complete platform or production sensors.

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
| Native endpoint agent | [AETHER SENTINEL audit](AETHER_SENTINEL_AUDIT.md), [native implementation](sentinel/README.md), [log receipt/restart evidence](reports/SENTINEL-LOG-RECEIPTS.md), [native ownership ADR-012](ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection); Linux release remains unqualified |
| Collector storage failure/fix evidence | [Installed filesystem failure](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md), [isolated WAL candidate](ATLAS_SENTINEL_WAL_CANDIDATE.md); original recovery with reported drops is not loss-free acceptance |
| Audits and delivery order | [Project gap audit](PROJECT_GAP_AUDIT.md), [enterprise source audit](ENTERPRISE_NOC_SOURCE_AUDIT.md), [execution roadmap](EXECUTION_ROADMAP.md) |
| Release requirements and acceptance | [Product requirements](PRODUCT_REQUIREMENTS.md), [testing/acceptance](TESTING_AND_ACCEPTANCE.md), [pilot support matrix](PILOT_SUPPORT_MATRIX.md) |
| Installation and operation | [README](../README.md), [development/commissioning](DEVELOPMENT.md), [installation/upgrades](INSTALLATION_AND_UPGRADES.md) |

## Source reconciliation and limits

The adoption review found Go/pgx/PostgreSQL, React19/TypeScript/Vite, Telegraf/VictoriaMetrics and deterministic log/journal/VictoriaLogs subsystems. The active build adds native SENTINEL, discovery migration025, log quota-scope repair026 and native control-plane027. Common Go schema compatibility now declares27 with complete ordered migration-set admission. Earlier schema021/023/025 evidence retains its original scope. Check current migrations and source-bound installed evidence before recovery claims; the log receipt pilot at27 does not qualify full backup/restore. See the updated [recovery contract](RECOVERY_SCHEMA_COMPATIBILITY.md).

The feature inventory retains 309 rows, but older summaries have differing implementation counts. Use the editable catalogue and generator consistency check for catalogue totals, then reconcile new source increments against the affected rows. Do not copy baseline counts into new claims or automatically mark capability acceptance passed.

Application source changes and untracked implementation work were already present during adoption. They were preserved; this documentation work did not qualify them. The [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md) records the exact scope and documentation checks. Existing live identity/RLS/device/paging/restore/HA/capacity release gates remain subject to their own evidence; this adoption closes none.

## Active work and next executable action

**ENG-002 — build the entire platform:** active, with agents explicitly authorized by the user. [Full build plan](plans/FULL-PLATFORM-BUILD.md) and [task.md](../task.md) retain the entire requirement/capability/release scope. Recovery integrity and bounded approved discovery have retained installed lab evidence. Native Linux system/process/service/probe scheduling, encrypted outbox and direct mTLS/enrollment/configuration/receipt source now exist; central installed verification is underway. The [native console/listener runbook](sentinel/DEPLOYMENT.md), [discovery report](reports/NETWORK-DISCOVERY-VERIFICATION.md) and [native component ledgers](sentinel/README.md) distinguish their exact scope. Remaining families, certificate renewal, unified logs, packaging/updates, enterprise workflows and production gates remain required.

Current frontend typing,157 tests and eight hydrated native-console fixture checks passed. Python regression ran364 tests with122 skips, exit0; skips are not verification. Earlier schema25 backend/build snapshots remain historical. Current backend integration tests found reserved-ID replacement and migration trigger record-field bugs; corrected source is undergoing native installed verification with disposable PostgreSQL17 and VictoriaMetrics1.154.0. Retain the final source-bound outcomes after integration stabilizes. The NET-001 catalogue is now partial, with broad supported-estate/protocol/identity and production acceptance still open.

**ENG-001 — adopt the principal engineering guidance:** complete within its documentation scope. Implementation and passing documentation verification are recorded in [task.md](../task.md) and the [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md). Product qualification is not applicable to this documentation-only task.

The native log receiving slice now passes controlled actual-daemon crash/restart/replay into protected originals and non-owner PostgreSQL27; [its report](reports/SENTINEL-LOG-RECEIPTS.md) pins sources/results and excludes actual VictoriaLogs/enrolled-log/fleet/storage/release qualification. Next: finish current installed recovery/discovery verification, integrate the reusable log runtime into the native enrolled daemon/configuration/health path, and run actual VictoriaLogs/tenant/restart negatives before extending backlog acceptance. Preserve unrelated ongoing work, keep implementation and qualification separate, and continue the full-project objective across sessions. The former schema020/021 mismatch remains historical; current integrity fixes enforce complete migration ledgers and nonblocking protected-file validation.
