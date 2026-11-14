# AETHER ATLAS — Enterprise NOC Source Audit

Policy supersession, 14 November 2026: optional AI recommendations in this audit are retired under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Preserve the findings as historical inspection evidence; current product scope is strictly AI-free. Use [PROJECT-STATUS.md](PROJECT-STATUS.md) to reconcile later source changes before acting on this snapshot.

Reviewed 12 November 2026 against the available workspace. **Production readiness is not established.**

The supplied assessment's central finding is supported: substantial response and trust foundations exist, while reliable collection, discovered topology, service intelligence and installed enterprise acceptance remain unfinished. The next deliverable already exists as the [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md); this review validates and refines that register rather than creating a competing backlog.

## Evidence boundary

This workspace contains Go API/worker/CLI source, React/TypeScript components, PostgreSQL migrations, deployment definitions, tests and retained verification artifacts. The supplied assessment's “64 Markdown documents and no application source tree” restriction describes its ZIP, not the evidence available here.

This is a targeted source review and catalogue validation. It does not independently certify every implementation, perform a penetration test, or prove real infrastructure operation. Current source was inspected for inventory, collector templates/admission, telemetry access, service context, paging and identity; other findings use the documented implementation inventory and retained evidence with their stated limits. Application tests were not rerun in this documentation increment. Existing test results remain historical evidence for their recorded source and scope.

Original [requirements](PRODUCT_REQUIREMENTS.md), [acceptance criteria](TESTING_AND_ACCEPTANCE.md), [build status](BUILD_STATUS.md), [implementation gaps](IMPLEMENTATION_GAP_REGISTER.md), [execution roadmap](EXECUTION_ROADMAP.md) and [pilot matrix](PILOT_SUPPORT_MATRIX.md) remain the baseline. The [validation snapshot](../artifacts/verification/enterprise-noc-source-audit-2026-11-12.json) records what was checked in this increment and the identities of the reviewed/generated files.

## Four distinct findings

| Finding | Meaning | Example in the register | Evidence needed to close |
| --- | --- | --- | --- |
| Missing feature | Functional implementation is absent in the reviewed scope | NET-008 automatic topology; CFG-001 device configuration acquisition | Implement the declared workflow, then demonstrate exact acceptance |
| Partial implementation | Code exists, with material functional work remaining | TEL-003 disk buffering; INT-005 dependency intelligence | Complete the missing behavior and qualify its failure/recovery contract |
| Unqualified feature | Implementation exists but full operational acceptance has not been established | OPS-001 incidents; PAG-005 escalation; SEC-002 RLS definitions | Reproducible installed-path evidence and accountable review |
| Architectural gap | An engine-level capability is missing or insufficient | INT-009 availability engine; INTEG-001 connector SDK | Establish the engine boundary and required data/security contracts, then qualify the selected scope |

These findings overlap. For example, INT-005 is partial, unqualified and an architectural gap. Exports now retain those labels together in `gap_kinds`, alongside independent implementation/qualification fields and the architectural flag. The legacy `gap_kind` remains a primary label for existing consumers.

The inventory contains **309 capability and assurance work items: 59 implemented foundations, 73 partial and 177 missing; 16 carry an architectural-gap flag.** None is qualified for its full declared enterprise release scope. Qualification exercises such as GOV-001 and UI-013 are acceptance work, not absent incident-management or screen-reader software. Domain-level F/AC references preserve all 45 requirements and 44 gates; they do not claim exact feature-to-scenario coverage.

## Five largest gap families

| Finding | Current source evidence | Material work remaining | Register IDs / priority |
| --- | --- | --- | --- |
| Infrastructure discovery and topology — critical | [Inventory](../backend/internal/platform/inventory.go) stages and reconciles source-neutral snapshots; [bulk import](../backend/internal/platform/inventory_bulk.go) provides reviewed adoption. These are consumers of inventory observations, not native network discovery. | Approved scan producers, ARP/FDB and LLDP/CDP acquisition, stable port/link identity, graph history, cycles and redundant paths, service propagation | NET-001/003–005/007–009/017; P1, with history P2 |
| Collector and telemetry reliability — critical | [Collector templates and admission](../backend/internal/platform/collectors.go) implement approved Telegraf collection and external-store writes followed by revalidated operational admission. [Capacity inspection](../scripts/check-collector-buffer.py) is read-only. | Enforced disk reserve/quota, sustained admission/cardinality budgets, oldest queued sample age, explicit loss/repair semantics, drain envelope, staged rollout/rollback and real store/network/device failure evidence | TEL-003–008/018–021; core reliability P0; staged rollout P1 |
| Production deployment and HA — critical | [Compose](../deployment/compose.yaml), [configuration generation](../deployment/configure.mjs), [bundle verification](../backend/internal/bundle/bundle.go) and [recovery tooling](../backend/internal/recovery/backup.go) are foundations. | Supported release BOM, clean disconnected install/upgrade/rollback, qualified multi-node failover/fencing, PITR, complete isolated restoration, independent release and measured RPO/RTO | DEP-001–015/018–021; P0 |
| Service intelligence and SLOs — high | [Service context](../backend/internal/platform/service_context.go) implements approved owners, manual component links and impact/urgency priority assessments. | Dependency/redundancy calculation, reproducible availability intervals, unknown-data policy, approved SLIs/SLOs, budgets/burn alerts and historical reports | INT-005/008–013; REP-002–004; P1 |
| Integration ecosystem — high | [Telemetry adapter](../backend/internal/platform/telemetry_store.go) integrates local VictoriaMetrics; [paging](../backend/internal/platform/paging.go) implements a fixed gateway dispatch contract. | General connector lifecycle/SDK, capability/schema/version contracts, isolated credentials, test harness and selected NetBox/ITSM/syslog/flow/configuration/notification adapters | NET-016; INTEG-001–006/009/013–015; TEL-009–015; selected scope P1 |

The collector's transaction boundary is especially important: external VictoriaMetrics writes can survive a rejected operational admission. Raw samples therefore cannot establish accepted coverage, detector recovery or service health. The [collector-admission record](../artifacts/verification/collector-admission-020.json) documents focused transaction-harness evidence and leaves installed pgx/RLS/concurrency/transport qualification open.

## Corrections and priority decisions

- Native SNMP traps/informs are missing (MON-003), rather than an existing receiver needing only qualification. The generated SNMPv3 interface OIDs are generic collection foundations; they do not establish Cisco, MikroTik, Fortinet, Huawei or other model/firmware compatibility. See [collector templates](../backend/internal/platform/collectors.go) and [the pilot matrix](PILOT_SUPPORT_MATRIX.md).
- Basic RTL styling and theme/density preferences exist in [console styles](../frontend/src/styles.css). Arabic translation and complete bidirectional workflow acceptance remain open (UI-015/016). Do not report all RTL implementation as absent.
- Paging uses authenticated HTTPS dispatch and callbacks. SMTP, SMS and voice are gateway commissioning targets, not native provider-specific adapters. [Transport](../backend/internal/platform/paging.go) and [callbacks](../backend/internal/platform/callbacks.go) distinguish gateway acceptance, delivery and human acknowledgement; real destination/fallback engagement remains open (PAG-005–012/020).
- Inventory source drift is not device configuration drift. NOC database backup is not network configuration backup. Preserve CFG-001–012 as a distinct subsystem, integrated with existing assets and change records.
- Incident, problem, known-error, major-incident, on-call, rotations/replacements and reviewed-resend foundations already exist. Integrate and qualify them rather than rebuilding their modules (OPS-001–006/013–018; PAG-001–009).
- The [selected technology stack](TECH_STACK.md) explicitly separates planned libraries/services from current dependencies. Redis HA applies to a release that actually uses Redis; a planned dependency must not be added merely to make an architecture table look complete.
- Privileged execution, approved destinations/actions, credential isolation, containment and fencing are P1 prerequisites to P2 remediation (AUT-001–007 before AUT-008/009). The supplied P2 placement of the execution gateway conflicts with its own safety dependency order.
- Product priorities may advance a specific P1 capability into the pilot when that estate needs it. Arabic/RTL, configuration backup or topology can be pilot requirements without making every optional integration a universal release blocker.

## Qualification exits that control release

Each exit needs the actual installation/device/protocol versions, configuration/build identities, named executor and independent reviewer, UTC traces, failure results, measured limits and residual-risk decision. Owners remain **unassigned** until actual people accept responsibility.

| Exit | Minimum concrete proof | Register / authoritative gate context |
| --- | --- | --- |
| Supported operational loop | One real approved signal breaches, deduplicates, pages an actual destination, establishes responder engagement, creates/coordinates an incident, clears under the declared rule and closes after separately recorded restoration validation. Repeat duplicate, silence and restart negatives. | GOV-001; TEL-001/007; DET-001–006; OPS-001; PAG-005–008; G0/G1 |
| Collector loss and capacity contract | Exercise store/network outage, process/power failure, credential/configuration replacement and disk pressure. Prove bounded storage/loss policy, trustworthy backlog age, sustained fairness and measured drain/recovery. A heartbeat or empty-looking directory cannot substitute for sample/queue evidence. | TEL-003–007/018–021; G1/G2/G4 |
| Isolation and identity | Run non-owner PostgreSQL/pgx/RLS reads/writes, pooled and concurrent authority changes, cross-workspace/site negatives, real OIDC/MFA exchange, revocation and IdP outage/recovery. | SEC-001–005; G2 |
| Paging and fallback | Prove recipient delivery/engagement, no-ack escalation, duplicates/ambiguous retry, expired lease rejection, authenticated callbacks and a genuinely independent fallback/watchdog path. | PAG-005–012/020; DEP-017; G1/G2 |
| Offline lifecycle | Install from verified complete artifacts with public internet disconnected; exercise normal work/local identity/paging, supported migration, failed upgrade and tested application/database rollback. Retain the actual release BOM. | DEP-001–005/018; SEC-018; G4 |
| Restore and HA | Restore genuine encrypted/protected content in isolation, verify retained original/reference evidence, reconcile authority/holds in quarantine and independently authorize release. Exercise PITR and partition/fencing; measure declared RPO/RTO. A signed manifest or metadata fixture cannot prove complete restoration. | DEP-006–015/021; SEC-014/015; G4 |
| Operator acceptance | Complete the actual console workflow with keyboard and screen reader, conflict/reconnect/reload behavior and supported mobile widths. Measure task time/errors with operators; focused component screenshots are narrower evidence. | UI-002/004/011–014/018/021; GOV-014; G2/G4 |
| Enterprise capacity | Retain hardware, distribution/cardinality, retention, sample/log/event rates, concurrency, duration and failure schedule. Measure the separate ingestion/query/backlog workloads against the declared target. | DEP-019; TEL-004/005/020; DET-010; REP-024; G4 |

The original targets remain unproven: 10,000 devices, 20 sites, five isolated workspaces, 100 operators, 50 sustained events/s and 500 burst events/s; receipt p95 below 500 ms, list p95 below one second and burst recovery below ten minutes. Device counts and application events/s alone do not specify the telemetry/storage envelope.

## Investment sequence

1. **P0:** qualify the real monitoring-to-recovery loop; complete collector budgets, isolation/identity, destination paging, operator accessibility and the promised release's offline/restore/HA/security/capacity exits. Code qualification and functional completion proceed together.
2. **P1:** discovery/topology, selected vendor packs, device configuration history/diff/verified restore, explainable event grouping, service availability/SLOs, required NetBox/ITSM/DNS/DHCP/NTP/database/log/flow integrations and justified Arabic/RTL/dashboard work. Establish controlled privileged execution before remediation.
3. **P2/P3:** broaden virtualization/containers/APM/tracing, forecasting, governed remediation, mobile/supplier capabilities, then measured local AI/federation/marketplace differentiation.

Use LibreNMS/Zabbix for discovery/monitoring references, SolarWinds/Oxidized for device configuration history, ScienceLogic/BigPanda for dependency/correlation, Datadog for SLO/observability, ServiceNow/NetBox for owned service/CMDB data and PagerDuty for escalation. These are functional reference points, not tested compatibility or claims of feature parity.

Keep the five engines as ownership boundaries inside the existing architecture: Discovery, Monitoring, Intelligence, Operations and Trust. Expand capabilities where they complete the operating loop; engine ownership does not require five new services or more navigation modules.

## Register handoff

The [Markdown register](ENTERPRISE_FEATURE_GAP_REGISTER.md) provides a readable inventory and engine counts. The [JSON](feature-register/enterprise-feature-gap-register.v1.json) and [CSV](feature-register/enterprise-feature-gap-register.v1.csv) retain every requested per-row field: stable ID/domain/status, missing functionality, feature/domain dependencies, security, API/database requirements, acceptance, priority/milestone, relative engineering complexity, competitive reference and completion evidence.

Edit the [catalogue](feature-register/catalogue.json), regenerate with `python3 scripts/generate-feature-register.py`, then run `python3 scripts/generate-feature-register.py --check`. Complexity is relative S/M/L/XL, not an estimated calendar commitment. No feature changes qualification state as a consequence of this audit or of artifact regeneration.
