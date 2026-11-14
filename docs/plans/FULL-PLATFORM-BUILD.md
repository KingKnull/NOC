# AETHER ATLAS — full platform build

Started: 14 November 2026. Active user goal: **build the entire project**. The user explicitly permits delegated agents. This plan keeps the complete goal; a delivered increment does not redefine product completion.

## Requirements and evidence

Root [AGENTS.md](../../AGENTS.md), the [Principal Engineer charter](../PRINCIPAL-ENGINEER-SPEC.md), [F-001–F-045 requirements](../PRODUCT_REQUIREMENTS.md), [AC-01–AC-44 acceptance](../TESTING_AND_ACCEPTANCE.md), [capability catalogue](../feature-register/catalogue.json), [detailed backlog](../../MISSING_FEATURE_TASKS.md), and the [native SENTINEL audit](../AETHER_SENTINEL_AUDIT.md) define scope. Preserve every active requirement, the charter's 43 capability areas and catalogue IDs. [ADR-011](../ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) excludes former AI scope; [ADR-012](../ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection) requires the actual native agent, not a renamed Telegraf component.

Task/session state stays in [task.md](../../task.md). Catalogue `missing`/`partial`/`implemented` flags describe source scope, while verification and installed/production qualification remain independent. Completion requires current source and operational evidence for every active requirement, including integration, failure/recovery, security and supported deployment gates. Fixture or package checks cannot certify the full product.

## Initial source reconciliation

The source is Go/pgx/PostgreSQL with React/TypeScript/Vite, Telegraf/VictoriaMetrics and deterministic encrypted-journal/VictoriaLogs logs. Migration 024 and recent flow/log/UI changes are present. Older schema020/021 recovery findings and catalogue counts require rechecking; Go recovery already uses the common schema24 contract at the start of this run.

Existing uncommitted work belongs to the user and other active engineering sessions. Preserve it. Root integrates shared routes/navigation/runtime grants and task/evidence records. Delegated work has explicit file ownership; coordinate before shared-file changes. No production deployment or live-infrastructure modification is part of ordinary implementation authorization.

## Delivery order

| Workstream | Required result and integration | Evidence to retain |
| --- | --- | --- |
| P0 correctness/recovery | Exact migration-set admission; safe protected-file reads; current-schema capture/restore, metadata and evidence preservation; no loss of existing log/flow state | Negative ledger/file tests, actual disposable PostgreSQL backup/restore, tamper/authorization/recovery traces |
| Native endpoint foundation | Real Linux metrics/collectors, strict versioned YAML, lifecycle and bounded scheduling; then enrolled identity/mTLS, durable queue/receipts, configuration/health, complete ten-family scope and packaging | Source-bound component/race checks, actual kernel observations, transport outage/retry/restart tests, installed supported-distribution/key/cert/config/package/update evidence |
| Discovery/topology | Independently approved bounded scans, retained actual observations, reviewed inventory admission; then SNMP/LLDP/CDP/ARP/MAC, links/history and dependency impact | Real disposable probes, approval/revocation/tenant negatives, SQL/RLS checks, API-backed console, actual supported-estate discovery/recovery |
| Ingestion and observability | Finish logs/metrics admission, replay, source coverage, selective lifecycle/holds and evidence; selected traces/APM/flow/database/container/virtualization/packet/environment workflows | Producer → accepted receipt → query/detection → incident/evidence traces; exact accounting, corruption/storage outage/drain tests and installed coverage |
| Operational workflows | Correlation, alerts, incidents, service dependencies, availability/SLIs/SLOs, capacity, reporting, wallboard and enterprise integration | Deterministic interval/rule/graph tests; actual notification/ownership/response/recovery flows; browser/accessibility and operator acceptance |
| Enterprise operations | CMDB/assets, IPAM/config/change/maintenance, runbooks/controlled automation, backups/DR/recovery evidence, vulnerability/compliance/access governance, multi-site | Per-capability data/API/UI and scope tests; installed approved actions/rollback, source/evidence contracts and responsible operator sign-off |
| Supported production release | Secure offline installation/updates, signed packages/SBOM/provenance, compatible migrations/rollback, monitoring of AETHER, HA/PITR, capacity and continuity | Measured failure domains/RPO/RTO, complete restore, enterprise load/soak, independent security/operator review and explicit production approval |

These are workstreams, not replacements for the row-level requirements. Unfinished functionality remains executable backlog; external installed acceptance prerequisites are recorded independently. Continue safe implementation while an unrelated qualification environment is unavailable.

## Current delegated boundaries

- Recovery agent: `internal/dbschema`, `internal/recovery`, runtime database admission and focused tests. Own the common schema bridge once new migration025 is finalized.
- SENTINEL agent: new `internal/sentinel`, `cmd/aether-sentinel` and `docs/sentinel`; real Linux core, then shared protocol, encrypted queue and mTLS client. It owns minimal `yaml.v3` dependency additions.
- Discovery agent: new discovery engine, platform discovery handlers, migration025 plan/run schema and dedicated console/tests/docs. Root owns shared route/navigation/grant integration.
- Root: repository audit, full-project integration and checks, secure native control-plane contracts, authoritative task/status/evidence records and next executable work.

## Architecture and changes

Continue the existing backend, identity/workspace controls and telemetry stores. Discovery metadata and agent identity/config/receipts belong to PostgreSQL. Samples use purpose-built telemetry storage; exact original native envelopes and their receipt hashes must retain a defined integrity/retention boundary. The endpoint outbox and central original journal have separate acknowledgement and recovery responsibilities.

New migrations must update the common schema/checkpoint contract, exact SQL recovery admission and runtime grants together. Preserve historical additive schemas without authorizing an old full backup as a current restore. A non-destructive migration file is implementation; actual migration and rollback/recovery compatibility need disposable installed checks.

Strict YAML needs a real parser. Reuse cached `gopkg.in/yaml.v3 v3.0.1`, with existing checksums, bounded reads and rejection of unknown fields, duplicate keys, aliases/anchors, custom tags and excessive depth. This avoids inventing an incomplete YAML subset. [ADR-013](../ARCHITECTURE_DECISIONS.md#adr-013--bounded-native-discovery-and-strict-sentinel-configuration) records the dependency and discovery integration rationale.

## Verification and environment

Run relevant component tests continuously and complete combined type/vet/test/build checks after integration stabilizes. Actual disposable PostgreSQL on localhost supplies non-owner/RLS and archive/restore checks; credentials remain in private temporary files and are never printed. Local HTTP/TLS/socket tests require the tool's approved network permissions.

Retain commands, outcomes, file hashes, exact environment and limitations. Existing concurrent changes can invalidate a source snapshot; gather final evidence against stable named files rather than silently reusing an older result. Do not treat a skipped live test, missing source, unimplemented control or unknown metric as success.

## Completion and continuation

The active goal remains the entire product. Before marking it complete, audit every active requirement/capability and release gate against actual current implementation and matching executed evidence. Missing/partial/unqualified items keep the goal active. Each increment updates implementation, verification, qualification, blockers and the next executable task; use subsequent goal turns to continue the remaining work.
