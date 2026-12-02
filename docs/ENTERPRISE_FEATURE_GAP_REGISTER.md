# AETHER ATLAS — Enterprise Feature Gap Register v1.0

Initial catalogue source review: 2026-11-05; latest catalogue update: 2026-12-02. Production readiness is not established.

Consolidated inventory of the supplied enterprise gap audit, current source implementations, original F-001–F-045 requirements and AC-01–AC-44 release gates. Optional expansions remain explicit; no production capability or vendor compatibility is certified.

This register contains **311 features**: 64 implemented foundations, 106 partial implementations and 141 missing features. All remain unqualified for their full declared release scope. Architectural gaps are an additional classification, not a fourth mutually exclusive implementation state.

The [complete JSON](feature-register/enterprise-feature-gap-register.v1.json) and [CSV](feature-register/enterprise-feature-gap-register.v1.csv) contain every requested field for every row: dependencies, security, API/database work, acceptance, milestone, complexity, competitive reference and completion evidence. The [catalogue](feature-register/catalogue.json) is the editable source; regenerate with `python3 scripts/generate-feature-register.py` and verify with `python3 scripts/generate-feature-register.py --check`. The [current validation record](../artifacts/verification/telemetry-workload-021.json) records artifact identities and the limits of these checks. The [initial 5 November validation](../artifacts/verification/enterprise-feature-register-020.json) remains historical evidence for that catalogue snapshot.

## Evidence and scope rules

- Missing, partial and implemented describe code scope. Qualification is a separate state; no row is qualified for its complete enterprise release scope.
- Architectural gaps identify missing engine-level capabilities; they can overlap implementation and qualification gaps.
- Current source references are authoritative pointers, not an independent security certification or proof of every requirement in a referenced document.
- Passing fixtures, static screenshots and local component checks are retained evidence with their actual limits; they do not replace real supported device, identity, gateway, failover or restoration tests.
- Keep observations, inference, operator validation, external confirmation and uncertainty distinguishable in stored evidence, APIs and presentation.
- Preserve original requirements and release gates; optional expansion does not convert the on-premises installation into hosted SaaS.
- Require measured workload envelopes separately for devices/interfaces, metric samples, logs, alert events, notification attempts, queries, sessions, data volume and backlog drainage.
- Owners remain unassigned until actual people accept responsibility; relative complexity and priorities are planning judgments, not promised delivery dates.
- Exports retain overlapping gap_kinds; a partial implementation can also be unqualified and an architectural gap. Qualification activities are assurance work, not missing functional modules.

Complexity is a preliminary relative estimate: S = bounded single-component work; M = several coordinated components; L = a substantial integration/workflow; XL = a new engine or distributed assurance programme. These are not calendar estimates. Re-estimate after pilot scope and engineering capacity are known.

The JSON/CSV include explicit feature-ID prerequisites alongside domain dependencies. A prerequisite describes a capability needed for full acceptance, not a requirement to postpone all design or implementation. Empty prerequisite lists do not waive the domain's security, operating or evidence requirements. Related F/AC references are domain-level context and must be refined against each row's exact acceptance scope during implementation.

Original [F-001–F-045 requirements](PRODUCT_REQUIREMENTS.md), [AC-01–AC-44 acceptance](TESTING_AND_ACCEPTANCE.md) and [execution gates](EXECUTION_ROADMAP.md) remain authoritative. References provide requirement context; they do not establish that a broad acceptance scenario is covered or passed by a feature row.

The JSON/CSV `gap_kinds` array preserves overlapping classifications: a partial implementation can also be unqualified and an architectural gap. The existing `gap_kind` field remains a single primary label for compatibility; use `implementation`, `qualification`, `architectural_gap` and `gap_kinds` together for audit decisions. A missing feature has no operational implementation to qualify yet.

## Corrections to the supplied audit

- The current workspace includes Go, React, migrations and tests; the ZIP-only limitation in the supplied assessment does not describe this review's available evidence.
- Basic RTL direction, light/dark theme and density preferences exist. Arabic localization and fully qualified RTL behavior remain missing or unqualified.
- Native SNMP trap/inform ingestion is missing; it is not an implemented trap adapter awaiting only qualification.
- Telegraf's generic SNMP/vSphere/probe templates are implemented foundations, not vendor/model/firmware support packs.
- SMTP, SMS and voice are external gateway commissioning targets. The current application implements a fixed HTTPS paging contract, not native provider-specific adapters.
- Incident, problem, major-incident, on-call/calendar/replacement and reviewed-resend workflows already exist; completing integration and qualification takes priority over rebuilding them.
- Current inventory source drift is not network-device configuration drift. NOC database backup is not device configuration backup.
- Same-tab pending-batch reload/reauthentication recovery and complete-result validation now have focused Chromium evidence; full-console accessibility and installed workflows remain open.
- Watchdog readiness now requires challenge-v1 freshness. Gateway/separate-host commissioning remains open and TLS/nonce evidence cannot establish service recovery or collector truth.
- TanStack, Radix/Tailwind/ECharts, chi/sqlc/goose, Redis HA and other architecture-table choices must not be mistaken for current application dependencies or deployed services.
- The 14 November decision audit confirms migrations through 021, but Go backup/census/proof/reconciliation checks still require schema 020 while updated SQL recovery gates require 021. Recovery rows remain partial pending compatibility implementation and genuine current-schema restore evidence.
- 14 November source increment: REP-006 acknowledgement cohorts and REP-007 separately reviewed restoration/resolution outcomes are now partial implementations with scoped API/console/exports. Full installed qualification remains open; later verification is deferred by user instruction.
- 14 November shared-view increment: UI-007 now has governed workspace/site definitions and a retained version lifecycle. Current source schema is 022; matching migration/grants/rollout and verification remain deferred.
- 2 December reconciliation: replaced archived React paths with active Svelte 5 console/test paths and updated NET-003/005/007, TEL-009/010/011/015/023/024, DET-008, UI-008/009/010/021, and REP-025 against verified backend/frontend code; installed and production qualification remain open.
- 2 December engineering increment: implemented native SMTP paging transport (PAG-010), VictoriaMetrics hold/floor-enforced telemetry purge endpoint (TEL-006 progress), metric rate-of-change detection (DET-007), service availability interval engine, governed SLO lifecycle, error budgets, and multi-window burn evaluation (INT-009 through INT-012), plus dedicated Svelte 5 SVG charts/workspaces (TimeSeriesChart, ServiceSLOPanel, RetentionWorkspace, ReportsWorkspace, PlatformHealthWorkspace, SnmpDiscoveryWorkspace, TopologyHistoryPanel, LogIntelligence, LogExplorer, P0Workspaces). Installed/live hardware, IdP, relay, and browser acceptance remain unqualified.
- 2 December second engineering increment: added burn-rate alert trigger/recovery (POST /services/{id}/evaluate-burn-alert, INT-012), read-only maintenance blast-radius simulator over approved service links and 1-hop topology (POST /maintenance/simulate-impact, INT-014), deterministic SLA compliance cohort report and CSV export (GET /reports/sla, INT-013), deterministic AI-free causal root-cause ranking (GET /incidents/{id}/root-cause, INT-001/003/004), and explainable suppression projection (GET /suppressions, DET-011) with corresponding OpenAPI specs and Svelte 5 console integrations. Installed/live hardware, periodic burn-scheduler workers, multi-hop transitive simulation, and browser acceptance remain unqualified.
- 2 December third engineering increment: implemented discrete enum_state and Kleene 3-valued compound metric conditions (DET-009) across live ingest and historical backtesting with Svelte MetricConditionsPanel authoring/validation; added deterministic MTTD (GET /reports/mttd, REP-005), alert noise and event-receipt occurrence deduplication (GET /reports/noise, REP-009/REP-010), and paging delivery/engagement (GET /reports/paging, REP-011) JSON/CSV cohort reports wired into ReportsWorkspace.svelte; aligned REP-002/003/004 with GET /reports/sla. Cross-connector compounds, explicit alert false-positive disposition labels, and installed qualification remain open.

## Engine boundaries

| Engine | Owns |
| --- | --- |
| Discovery | Assets, resource discovery, source reconciliation, topology and relationships |
| Monitoring | Collectors, telemetry, device/protocol packs, deterministic detection and coverage |
| Intelligence | Correlation, probable cause, service impact, availability/SLOs and operational measurements |
| Operations | Incident/problem/change workflows, paging, controlled execution and operator presentation |
| Trust | Identity, isolation, evidence, retention, security, installation and recovery |

These are ownership boundaries within the existing modular architecture, not a mandate to create five services or five new navigation modules.

## Inventory summary

Counts include the operating-assurance and qualification activities retained in the catalogue. They measure backlog scope, not readiness or engineering completion percentages.

| Engine | Implemented foundations | Partial | Missing | Total | Architectural gaps |
| --- | --- | --- | --- | --- | --- |
| Discovery | 3 | 8 | 11 | 22 | 4 |
| Monitoring | 16 | 24 | 46 | 86 | 3 |
| Intelligence | 5 | 21 | 14 | 40 | 5 |
| Operations | 30 | 22 | 48 | 100 | 4 |
| Trust | 10 | 31 | 22 | 63 | 0 |

Priorities: P0: 121; P1: 131; P2: 52; P3: 7. All full-scope qualification remains open.

The [source audit](../docs/ENTERPRISE_NOC_SOURCE_AUDIT.md) explains the five critical gap families, corrections to the supplied assessment and concrete qualification exits.

The [current project gap audit](../docs/PROJECT_GAP_AUDIT.md) is the decision view checked on 2026-11-14. It verifies catalogue counts and selected source claims, records historical source findings and subsequent corrections and fixes documentation drift. It does not rerun the test suite or qualify any release gate.

## Feature inventory

### A. Discovery, topology and asset intelligence

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| NET-001 | Active network discovery engine | partial | Bounded independently approved literal-IP/CIDR TCP and IPv4 ICMP scans now retain runs and stage reviewed inventory; installed schema25 HTTPS/PostgreSQL evidence covers TCP/exclusions/approval/retry/adoption/RLS. Supported-estate ICMP, broader discovery protocols, stable device identity reconciliation and production acceptance remain open. | P1 / v1 | XL |
| NET-002 | Reviewed source-neutral inventory import | implemented | Installed source ingestion, absence semantics and operator review remain unqualified. | P0 / Pilot | M |
| NET-003 | ARP and MAC discovery | partial | Deterministic ARP/FDB reconciliation join, identity-candidate routing, grouped endpoint reads and governed SNMP execution fences exist on the backend. Svelte UI parity, real vendor ARP/FDB polling across estates and installed qualification remain open. | P1 / v1 | L |
| NET-004 | LLDP and CDP neighbor discovery | partial | Governed normalized LLDP/CDP originals, retained graph reconciliation and bounded Linux passive acquisition with observer-scoped stable rows, private durable exact HTTPS delivery and current-authority denial are implemented. NET-TOPOLOGY-004 adds measured unsigned32 reset-window socket counters, truthful retained summaries and explicit unknown/failure states; synthetic namespace/API/PG evidence is bounded and does not prove total network loss. Remote SNMP polling, actual vendor/device estates, fleet operations and production qualification remain open. | P1 / v1 | L |
| NET-005 | Physical and logical link mapping | partial | Versioned link claims, scoped link graph, interface entities and VLAN membership entities exist on the backend. Svelte UI consumption, automated port/cable discovery and installed qualification remain open. | P1 / v1 | L |
| NET-006 | Inventory source drift review | implemented | Live source conflict/authority and lifecycle qualification remain open. | P0 / Pilot | M |
| NET-007 | Topology history and change tracking | partial | Retained source-observation snapshot history and deterministic comparison endpoints exist. Svelte history/compare UI, physical graph diffing and estate qualification remain open. | P2 / v2 | L |
| NET-008 | Automatic network topology | partial | Real approved reported-neighbor graph generations, filters/list/detail/keyboard views and retained source/governance evidence are implemented. The bounded native passive producer feeds that contract. NET-TOPOLOGY-004 adds reauthorized Previous paging, bounded zoom/fit/reset and keyboard/list focus without changing historical-evidence semantics. ARP/FDB and complete interface/cable/circuit/VLAN/dependency discovery, commissioned estate topology and full automatic network acceptance remain open. | P1 / v1 | XL |
| NET-009 | Redundancy-aware topology and impact | missing | No path/redundancy evaluation for alternate links or HA members. | P1 / v1 | XL |
| NET-010 | VMware inventory and migrations | partial | Generic inventory and vSphere metrics lack datastore/snapshot/HA/vMotion discovery. | P1 / v1 | L |
| NET-011 | Native hypervisor resource discovery | missing | No resource-specific VM/host/cluster discovery producer. | P1 / v1 | XL |
| NET-012 | Hyper-V discovery | missing | No supported Hyper-V host/VM/cluster acquisition. | P2 / v2 | L |
| NET-013 | Proxmox and KVM discovery | missing | No Proxmox/libvirt resource discovery or lifecycle adapter. | P2 / v2 | L |
| NET-014 | Docker discovery | missing | No container inventory producer. | P2 / v2 | L |
| NET-015 | Kubernetes discovery | missing | No cluster/node/workload/service relationship discovery. | P2 / v2 | XL |
| NET-016 | NetBox and IPAM synchronization | missing | No field-authority/conflict-aware NetBox adapter. | P1 / v1 | L |
| NET-017 | Resource relationship and migration mapping | partial | Reviewed service links exist; automatic resource relationship/migration inference is absent. | P1 / v1 | L |
| NET-018 | Hardware lifecycle and warranty intelligence | missing | No warranty/EOL/EOS source and lifecycle warning workflow. | P2 / v2 | M |
| NET-019 | Network path analysis | missing | No bounded diagnostic path model or route evidence. | P1 / v1 | L |
| NET-020 | Public-cloud discovery | missing | No optional approved-account cloud resource adapter. | P3 / Optional | XL |
| NET-021 | IP address management and conflict detection | missing | No native prefix/address allocation, utilization or conflict engine. | P1 / v1 | L |
| NET-022 | Atomic reviewed fleet import batches | implemented | Bounded import/repair exists; installed concurrency/browser/large-estate qualification remains open. | P0 / Pilot | M |

### B/C. Infrastructure, host and protocol monitoring packs

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| MON-001 | Linux host monitoring | partial | Telegraf host templates lack full installed profile/failure qualification. | P0 / Pilot | M |
| MON-002 | SNMPv3 interface monitoring | partial | Generic templates are not model/firmware-qualified interface packs. | P0 / Pilot | L |
| MON-003 | SNMP traps and informs | missing | No native trap/inform receiver, authentication or durable acknowledgment. | P1 / v1 | L |
| MON-004 | BGP monitoring | missing | No peer/session/route profile and freshness semantics. | P1 / v1 | L |
| MON-005 | OSPF monitoring | missing | No adjacency/area/route profiles. | P2 / v2 | L |
| MON-006 | VPN tunnel monitoring | missing | No supported tunnel identity/state/traffic profiles. | P1 / v1 | L |
| MON-007 | SD-WAN monitoring | missing | No overlay/underlay/link-quality or controller profiles. | P2 / v2 | L |
| MON-008 | ISP and circuit monitoring | missing | No circuit/provider dependency and signal pack. | P1 / v1 | L |
| MON-009 | Wireless controller monitoring | missing | No supported controller health/capacity/HA profile. | P2 / v2 | L |
| MON-010 | Wireless access point detail | missing | No AP/radio/client detail or replacement reconciliation. | P2 / v2 | L |
| MON-011 | Load balancer and ADC monitoring | missing | No virtual-service/pool/member/HA profiles. | P1 / v1 | L |
| MON-012 | Firewall HA monitoring | missing | No supported firewall cluster/failover profile. | P1 / v1 | L |
| MON-013 | Firewall sessions and licences | missing | No supported session utilization or licence-state pack. | P2 / v2 | M |
| MON-014 | SAN and storage monitoring | missing | No array/volume/path/replication profiles. | P1 / v1 | L |
| MON-015 | Backup-job monitoring | missing | No external backup job/last-success/restore-test adapter. | P1 / v1 | L |
| MON-016 | UPS and generator monitoring | missing | No qualified power-system profile. | P2 / v2 | L |
| MON-017 | Environmental and door sensors | missing | No qualified facility sensor profiles. | P3 / Optional | M |
| MON-018 | Certificate expiry monitoring | missing | Application TLS diagnostics do not provide estate-wide certificate inventory. | P1 / v1 | M |
| MON-019 | Licence expiry monitoring | missing | No inventory-wide entitlement source or expiry workflow. | P2 / v2 | M |
| MON-020 | Windows Server monitoring | missing | No approved Windows service/hardware/counter profile. | P1 / v1 | L |
| MON-021 | Hardware health and sensors | missing | No qualified BMC/Redfish/IPMI hardware profile. | P1 / v1 | L |
| MON-022 | Service and process monitoring | partial | Generic checks lack supported process/service identities and restart semantics. | P1 / v1 | M |
| MON-023 | Patch compliance monitoring | missing | No approved patch baseline and package inventory comparison. | P2 / v2 | L |
| MON-024 | VMware metric monitoring | partial | Basic vSphere templates lack full health, datastore and HA qualification. | P1 / v1 | L |
| MON-025 | Hyper-V monitoring | missing | No supported Hyper-V resource/health pack. | P2 / v2 | L |
| MON-026 | Proxmox and KVM monitoring | missing | No supported node/guest/cluster health pack. | P2 / v2 | L |
| MON-027 | Kubernetes monitoring | missing | No qualified cluster/node/workload signal and health model. | P2 / v2 | XL |
| MON-028 | Container resource monitoring | missing | No approved runtime/cgroup resource pack. | P2 / v2 | L |
| MON-029 | Database service monitoring | missing | NOC PostgreSQL readiness does not monitor external database services. | P1 / v1 | L |
| MON-030 | Application performance monitoring | missing | No application request/latency/error instrumentation and investigation pipeline. | P2 / v2 | XL |
| MON-031 | Real-user monitoring | missing | No browser instrumentation or privacy-governed experience model. | P2 / v2 | XL |
| MON-032 | Synthetic monitoring locations | partial | HTTP/TCP templates lack qualified distributed locations and functional service assertions. | P1 / v1 | L |
| MON-033 | DNS monitoring and analytics | missing | No supported recursive/authoritative DNS health profile. | P1 / v1 | M |
| MON-034 | DHCP monitoring | missing | No scope/pool/lease allocation health profile. | P1 / v1 | L |
| MON-035 | NTP and clock synchronization monitoring | missing | Local time configuration does not provide estate clock-drift monitoring. | P1 / v1 | M |
| MON-036 | Disaster recovery site monitoring | missing | No independent secondary-site readiness and dependency pack. | P1 / v1 | L |
| MON-037 | Cisco vendor monitoring pack | missing | No published tested Cisco model/firmware/OID/permission matrix. | P1 / v1 | L |
| MON-038 | MikroTik vendor monitoring pack | missing | No tested RouterOS/model monitoring pack. | P1 / v1 | L |
| MON-039 | Fortinet vendor monitoring pack | missing | No tested FortiOS/model health/HA pack. | P1 / v1 | L |
| MON-040 | Huawei vendor monitoring pack | missing | No tested Huawei model/firmware pack. | P1 / v1 | L |
| MON-041 | Juniper vendor monitoring pack | missing | No tested Junos/model pack. | P1 / v1 | L |
| MON-042 | HPE hardware monitoring pack | missing | No qualified HPE platform/sensor pack. | P1 / v1 | L |
| MON-043 | Dell hardware monitoring pack | missing | No qualified Dell platform/sensor pack. | P1 / v1 | L |
| MON-044 | Monitoring template governance | implemented | Immutable shared/site definitions exist; actual vendor/profile and browser qualification remain open. | P0 / Pilot | M |
| MON-045 | Expected-check profiles and explicit source bindings | implemented | Profile bindings exist; real resource mapping, units and completeness qualification remain open. | P0 / Pilot | M |

### D. Collectors, telemetry and data reliability

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| TEL-001 | Approved Telegraf enrollment and configuration | implemented | Real identity, plugin and operator commissioning remain unqualified. | P0 / Pilot | M |
| TEL-002 | Metric ingestion and local VictoriaMetrics | partial | Bounded returned-series and final export authority/binding validation are implemented; full installed acceptance and store outage qualification remain open. | P0 / Pilot | L |
| TEL-003 | Collector disk buffering | partial | Capture, alarms, signed repair/release/backout controls and reviewed retries exist. Optional immutable local storage policy now stops/fences managed writers on pressure/unverified inspection, contains supervisor death and requires fresh explicit resume without altering WAL. Installed Telegraf synthetic native-restart evidence exists. Hard quotas/reserve, postbackout reconciliation, real authority/custody, API/store delivery and outage/loss/drain qualification remain incomplete. | P0 / Pilot | L |
| TEL-004 | Backpressure and sustained rate budgets | partial | Durable telemetry workspace/collector integer sample/byte reservations now precede external writes, with exact policy parsing, no refunds, explicit temporary/permanent errors and scoped read-only usage. General producer/event quotas, measured multi-replica retry/backpressure and installed outage/drain qualification remain open. | P0 / Pilot | L |
| TEL-005 | Storage capacity and cardinality controls | partial | Attempted-series budgets/expiry/reservations and scoped visibility, storage alarms and opt-in supervised stop/resume are implemented. An offline exact declared model now computes retry/rate/series/burst costs and outage WAL/shared-disk budgets. Neither modeling nor periodic observation enforces disk quotas. Native WAL/disk reserve, measured allocation/loss and actual label-explosion/pressure/service-user/gateway qualification remain incomplete. | P0 / Production | L |
| TEL-006 | Telemetry retention, deletion and legal holds | partial | VictoriaMetrics archived workspace purge (POST /retention/telemetry-purge with archive-floor and legal-hold enforcement) is implemented and race-tested; VictoriaLogs deletion, SQL workspace removal (workspace_removal: unimplemented), and restore-time replay remain open. | P0 / Production | L |
| TEL-007 | Collector freshness and selected-value coverage | implemented | Accepted-source/configuration-bound check freshness and atomic operational admission exist; oldest queued age and installed disconnect/replacement/credential/failure qualification remain open. | P0 / Pilot | M |
| TEL-008 | Collector configuration canary and rollback | missing | No central staged rollout/health gate/automatic bounded rollback. | P1 / v1 | L |
| TEL-009 | Log ingestion and search | partial | Durable encrypted journal, PostgreSQL receipts, VictoriaLogs search/export/tail and Svelte LogExplorer/LogIntelligence exist. Real Splunk UF 29-input migration, log archive custody recovery and installed qualification remain open. | P1 / v1 | XL |
| TEL-010 | Syslog ingestion | partial | RFC5425/BSD syslog parsing, tls-raw UF listener and bounded TLS listener orchestration exist. Commissioned fleet syslog inputs and installed delivery qualification remain open. | P1 / v1 | L |
| TEL-011 | Network flow ingestion and analysis | partial | Bounded Telegraf IPFIX flow ingestion, top-talker aggregation and Svelte flows view exist. NetFlow/sFlow support, richer visualizations and production scale remain open. | P1 / v1 | XL |
| TEL-012 | Distributed tracing pipeline | missing | No span ingestion/store/query or trace-service mapping. | P2 / v2 | XL |
| TEL-013 | NetFlow adapter | missing | No version-qualified NetFlow parser/exporter lifecycle. | P1 / v1 | L |
| TEL-014 | sFlow adapter | missing | No sampled counter/packet ingestion or scaling semantics. | P1 / v1 | L |
| TEL-015 | IPFIX adapter | partial | Bounded Telegraf inputs.netflow IPFIX profile validation and uint64 field ingestion exist. Native enterprise-field/template parsing and real hardware exporter qualification remain open. | P1 / v1 | L |
| TEL-016 | Log, metric and trace correlation | missing | No qualified cross-signal investigation joins. | P2 / v2 | XL |
| TEL-017 | gNMI streaming telemetry | missing | No supported subscription/encoding/path adapter. | P2 / v2 | L |
| TEL-018 | Multi-site collectors and proxies | partial | Site-scoped collectors exist; distributed partition/buffering and repair are unqualified. | P0 / Production | XL |
| TEL-019 | Collector upgrade lifecycle | missing | No staged binary/plugin compatibility upgrade controller. | P1 / v1 | L |
| TEL-020 | Telemetry backlog recovery throughput | partial | Accepted-source freshness, native replay/repair/backout and opt-in storage resume remain distinct from measured oldest queued age. An offline declared model now subtracts ongoing arrivals from successful recovery service and exports conditional drain estimates or explicit non-drain constraints. Postbackout reconciliation/source renewal, custody/holds, duplicate/rejected handling and measured live outage/drain/recovery remain incomplete. | P0 / Production | L |
| TEL-021 | Duplicate, delayed and out-of-order telemetry | partial | The live detector records a delayed sample, an exact replay and a sample inside a refused stretch as condition.evidence_rejected instead of discarding the reason, so a dropped sample is distinguishable from one that never arrived; recording never touches sampled state, so a replay cannot advance the accepted watermark, refresh sustained evidence, reset a counter baseline or clear recorded uncertainty, and the refusals hold after a server rebuild against the same store. The producer (WAL) and time-series store replay contract, operator visibility of rejections and installed qualification remain open. | P0 / Pilot | M |
| TEL-022 | Retained device check evidence history | implemented | Retained accepting-definition history exists; installed provenance/retention/browser/storage qualification remains open. | P0 / Pilot | M |
| TEL-023 | osquery endpoint inventory and posture telemetry | partial | The governed evidence contract, differential/removal engine, signed transport and cmd/noc-osquery-agent foundation exist. Live host scheduling, Svelte console management and installed fleet qualification remain open. | P1 / v1 | L |
| TEL-024 | Zeek network session metadata integration | partial | The offline pilot, zeekintel capture/correlation/incremental/transport packages, cmd/noc-zeek-sensor and migration 044 key-substitution fence exist. Live estate deployment, Svelte management parity and production qualification remain open. | P1 / v1 | L |

### E1. Deterministic detection and alert policy

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| DET-001 | Event normalization | implemented | Installed producer schema/version and malformed-input acceptance remain unqualified. | P0 / Pilot | M |
| DET-002 | Event deduplication and occurrence identity | implemented | Concurrent live ingress/restart qualification remains open. | P0 / Pilot | M |
| DET-003 | Severity and alert policy governance | implemented | Real policy approval/change and source-version qualification remain open. | P0 / Pilot | M |
| DET-004 | Numeric threshold detection | implemented | Selected real series/units and store failure qualification remain open. | P0 / Pilot | M |
| DET-005 | Hysteresis and sampled windows | implemented | Live timing/jitter/restart and threshold-profile qualification remain open. | P0 / Pilot | M |
| DET-006 | Missing and untrusted evidence alarms | implemented | Live disconnect and per-rule retirement qualification remain open. | P0 / Pilot | M |
| DET-007 | Rate-of-change detection | implemented | Signed and absolute rate_of_change gauge policies with live/backtest parity, explicit rate_baseline/rate_gap/rate_invalid states, and mutual exclusion with counter_rate are implemented and race-tested; installed qualification remains open. | P1 / v1 | M |
| DET-008 | Counter-rate calculations | partial | Exact rational monotonic uint64 counter-rate derivation (counter_baseline, counter_gap, counter_reset, derived) and backtest exist. Real vendor wrap/reset/discontinuity semantics and installed qualification remain open. | P1 / v1 | M |
| DET-009 | Compound and enum conditions | partial | Discrete enum_state rules (value_map, fire_states, clear_states, enum_unmapped safety) and Kleene 3-valued compound policies (all, any, at_least) across sibling policy rules are implemented in live ingest, backtesting, and MetricConditionsPanel; cross-connector compounds and installed qualification remain open. | P1 / v1 | L |
| DET-010 | Alert storm control | partial | Bounded worker/dedup controls do not prove storm fairness and operational throughput. | P0 / Production | L |
| DET-011 | Explainable suppression and maintenance | partial | GET /suppressions and OperationsWorkspace project active/scheduled maintenance windows and alert routing=maintenance_suppressed reasons while keeping security signals pageable; arbitrary source-policy suppression rules and installed acceptance remain open. | P1 / v1 | L |
| DET-012 | Dynamic thresholds | missing | No governed baseline training/threshold revision. | P2 / v2 | L |
| DET-013 | Anomaly detection | implemented | Six deterministic log detectors, definition/site-bound baselines and commit fences, alert/feedback/investigation UI and offline held-out cohort validation are implemented and verified with scoped source/store/browser evidence. Reviewed operational accuracy, sustained workload and multi-replica qualification remain open; no ML by ADR-011. | P2 / v2 | XL |
| DET-014 | Condition proposal, preview and retirement | implemented | Guided authoring, exact validation and bounded historical numeric/gap simulation now exist; native browser, real plugin/units, installed authority/lifecycle and G1 qualification remain open. | P0 / Pilot | M |
| DET-015 | Replay-safe detection through worker restart | partial | Domain checks exist; live transaction/lease/restart proof remains open. | P0 / Pilot | L |
| DET-016 | Monitoring change and detector journal | implemented | Append-only transitions exist; full interval reconstruction and live sequencing remain unqualified. | P0 / Pilot | M |
| DET-017 | Ingress mapping quarantine and reviewed replay | implemented | Repair/replay exists; actual upstream reconciliation and concurrent authority remain unqualified. | P0 / Pilot | M |

### E2/F. Correlation, service intelligence and SLOs

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| INT-001 | Cross-device event correlation | partial | Deterministic temporal, shared-asset, site, and topology proximity signals feed GET /incidents/{id}/root-cause and IncidentWorkspace; standalone multi-resource alert grouping policies and installed acceptance remain open. | P1 / v1 | XL |
| INT-002 | Manual service catalogue and component links | implemented | Installed ownership/link review and source reconciliation remain unqualified. | P0 / Pilot | M |
| INT-003 | Dependency-based correlation | partial | Visible 1-hop topology links/claims (discoverTopologyNeighbors) and approved asset_service_links power maintenance simulation and causal hypothesis scoring; transitive multi-hop grouping/suppression policies and installed qualification remain open. | P1 / v1 | XL |
| INT-004 | Root-cause analysis | partial | Deterministic, AI-free temporal/topology/dependency hypothesis ranking is implemented in GET /incidents/{id}/root-cause and IncidentWorkspace with explicit candidate-cause and limitation bounds; operator confirmation workflows and metric causality remain open. | P1 / v1 | XL |
| INT-005 | Service dependency intelligence | partial | Manual links exist; functional dependencies, redundancy and automatic service state evaluation are absent. | P1 / v1 | XL |
| INT-006 | Probable-cause ranking | missing | No measured ranking and operator feedback loop. | P2 / v2 | L |
| INT-007 | Automatic incident recurrence detection | missing | Problem cohorts exist; automatic recurrence matching is absent. | P2 / v2 | L |
| INT-008 | Service impact assessment | partial | Recorded operator impact exists; automated validated dependency impact is absent. | P1 / v1 | L |
| INT-009 | Service availability interval engine | implemented | Deterministic interval engine (GET /services/{id}/availability) computes available, unavailable, unknown, and excluded maintenance seconds across approved component bindings; historical ledger replay across restores and installed qualification remain open. | P1 / v1 | XL |
| INT-010 | SLI and SLO definitions | implemented | Governed ServiceSLOPolicy propose/independent-approve/retire endpoints and ServiceSLOPanel UI enforce versioned objectives, window days, exclusions, and unknown handling; installed qualification remains open. | P1 / v1 | L |
| INT-011 | Error-budget calculation | implemented | computeSLOBudget calculates allowed, consumed, remaining budget seconds, and null insufficient-evidence percentages with exclude vs count_as_bad denominators; installed qualification remains open. | P1 / v1 | L |
| INT-012 | Error-budget burn-rate alerts | partial | Multi-window slow_burn and fast_burn evaluation plus POST /services/{id}/evaluate-burn-alert trigger/escalation/recovery (origin=slo_burn) and ServiceSLOPanel action are implemented; periodic unattended scheduler execution across restarts and installed qualification remain open. | P1 / v1 | L |
| INT-013 | Historical SLA and service-level intelligence | partial | GET /reports/sla (JSON and CSV) and ReportsWorkspace compute deterministic governed service SLA compliance cohorts (compliant/breached/unverifiable), error budgets, and gap disclosures; multi-period contractual reconciliation, signed exclusion approvals, and installed qualification remain open. | P1 / v1 | XL |
| INT-014 | Maintenance impact simulation | partial | POST /maintenance/simulate-impact and ChangeWorkspace simulate direct/1-hop impacted services, overlapping maintenance windows, active target alerts, and SLO budget exhaustion read-only; multi-hop transitive graph versions and installed qualification remain open. | P1 / v1 | L |
| INT-015 | Independent operational truth model | partial | Several workflows distinguish observations/assessment; uniform API/timeline truth labels remain incomplete. | P0 / Pilot | L |

### F. Incident, problem, change and NOC workflows

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| OPS-001 | Incident lifecycle and timeline | implemented | Live source-to-incident and independently validated closure remain unqualified. | P0 / Pilot | M |
| OPS-002 | Problem investigations | implemented | Installed review, linked-incident integration and corrective outcome qualification remain open. | P0 / Pilot | M |
| OPS-003 | Known-error database | implemented | Real recurrence linking/search and access qualification remain open. | P1 / v1 | M |
| OPS-004 | Major incident command | implemented | Actual command staffing, communication delivery and live handover remain unqualified. | P0 / Pilot | L |
| OPS-005 | Owner assignment and response handover | implemented | Real eligibility/commit races and operator handover remain unqualified. | P0 / Pilot | M |
| OPS-006 | Maintenance windows | implemented | Installed overlap/expiry and suppression qualification remain open. | P0 / Pilot | M |
| OPS-007 | Native change-management lifecycle | missing | Maintenance records are not governed native changes. | P1 / v1 | L |
| OPS-008 | Change approval workflow | missing | No independent approval tied to exact change scope/artifacts. | P1 / v1 | M |
| OPS-009 | Change scheduling | missing | No governed change calendar and execution windows. | P1 / v1 | M |
| OPS-010 | Change risk assessment | missing | No evidence-backed risk assessment or review policy. | P1 / v1 | L |
| OPS-011 | Change collision detection | missing | No shared-resource/dependency collision evaluation. | P2 / v2 | L |
| OPS-012 | Supplier and carrier tickets | missing | External links exist; supplier ticket ownership/sync/deadlines are absent. | P2 / v2 | L |
| OPS-013 | Runbook guidance and reviewed completion | implemented | Installed procedure quality, operator completion and recovery linkage remain unqualified. | P0 / Pilot | M |
| OPS-014 | Scheduled workers and response commitments | implemented | Real concurrent transaction/fencing and restart qualification remain open. | P0 / Pilot | M |
| OPS-015 | Bulk triage and safe replay | implemented | Focused browser checks exist; installed full-console and cross-device attempt recovery remain open. | P0 / Pilot | M |
| OPS-016 | Incident link and evidence governance | implemented | Installed restricted-evidence and stale-reference qualification remain open. | P0 / Pilot | M |
| OPS-017 | Training and simulation lifecycle | partial | Labelled development training exists; production-safe scenarios/scoring/replay are absent. | P2 / v2 | L |
| OPS-018 | Incident response-readiness projection | implemented | Permitted totals/deadlines exist; installed workflow and complete recovery validation remain unqualified. | P0 / Pilot | M |

### G. Network configuration management

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| CFG-001 | Network configuration acquisition engine | missing | No supported device configuration collector or protected repository. | P1 / v1 | XL |
| CFG-002 | Versioned configuration repository and snapshots | missing | No immutable device configuration versions or snapshot retention. | P1 / v1 | L |
| CFG-003 | Configuration comparison and diff | missing | No structured or redacted configuration comparison. | P1 / v1 | M |
| CFG-004 | Configuration drift detection | missing | Inventory drift does not compare device configuration against approved baseline. | P1 / v1 | L |
| CFG-005 | Change attribution and history | missing | No device change provenance/actor linkage. | P1 / v1 | M |
| CFG-006 | Approved configuration deployment | missing | No governed device write adapter or execution gateway. | P1 / v1 | XL |
| CFG-007 | Configuration compliance policies | missing | No governed device baseline/compliance evaluator. | P2 / v2 | L |
| CFG-008 | Configuration backup scheduling | missing | No scheduled device collection with missed-backup alarms. | P1 / v1 | M |
| CFG-009 | Configuration restoration | missing | No reviewed device restore or independently checked functional outcome. | P1 / v1 | XL |
| CFG-010 | Pre-change and post-change validation | missing | No declared device/service pre/post validation contract. | P1 / v1 | L |
| CFG-011 | Configuration secret redaction | missing | No protected configuration parser/redaction policy. | P1 / v1 | M |
| CFG-012 | Rollback verification | missing | No exact prior-state rollback execution and independent service validation. | P1 / v1 | L |

### H. Diagnostics, automation and local AI

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| AUT-001 | Privileged execution gateway | missing | No isolated remote execution service with enforceable target/action authority. | P1 / v1 | XL |
| AUT-002 | Vault-backed credential retrieval | missing | Environment/local secret references do not provide governed per-action vault retrieval. | P1 / v1 | L |
| AUT-003 | SSH device diagnostics | missing | No approved device SSH command adapter. | P1 / v1 | L |
| AUT-004 | Audited device sessions | missing | No device session transcript/custody lifecycle. | P1 / v1 | L |
| AUT-005 | Approved remote commands | missing | No immutable approved remote action definition. | P1 / v1 | L |
| AUT-006 | Execution isolation and containment | missing | No remote execution sandbox, resource bounds or containment. | P1 / v1 | XL |
| AUT-007 | Execution timeout and stale-holder fencing | missing | No downstream device operation authority/fencing enforcement. | P1 / v1 | L |
| AUT-008 | Automated remediation | missing | No approved bounded automation using qualified recovery actions. | P2 / v2 | XL |
| AUT-009 | Remediation rollback | missing | No approved backout orchestration or service verification. | P2 / v2 | XL |
| AUT-010 | Local platform diagnostics and support export | implemented | Installed permission/redaction and actual deployment checks remain unqualified. | P0 / Pilot | M |
| AUT-011 | Local AI investigation assistant | missing | No optional authorized retrieval/model/evaluation workflow. | P3 / Optional | XL |
| AUT-012 | AI-assisted remediation with approval | missing | No evaluated AI proposal path bound to governed execution. | P3 / Optional | XL |
| AUT-013 | Predictive operational analytics | missing | No validated predictive model and uncertainty reporting. | P3 / Optional | XL |

### I. Paging, on-call and stakeholder delivery

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| PAG-001 | On-call schedules and eligible duty selection | implemented | Real identity/availability and installed route selection remain unqualified. | P0 / Pilot | M |
| PAG-002 | Weekly and alternating rotations | implemented | Installed calendar/browser and mixed-version qualification remain open. | P0 / Pilot | M |
| PAG-003 | Timezone and DST decisions | implemented | Live operator/timezone data compatibility remains unqualified. | P0 / Pilot | M |
| PAG-004 | Exceptions and atomic replacement shifts | implemented | Real commit races/cutover and coverage-loss qualification remain open. | P0 / Pilot | M |
| PAG-005 | Primary, secondary and fallback paging | implemented | Actual recipient delivery/engagement and independent fallback remain unqualified. | P0 / Pilot | L |
| PAG-006 | Acknowledgment deadlines and escalation | implemented | Live acknowledgment/escalation races and restart qualification remain open. | P0 / Pilot | M |
| PAG-007 | Retry, lease and ambiguous outcome handling | implemented | Real accepted-but-response-lost and stale-worker gateway tests remain unqualified. | P0 / Pilot | L |
| PAG-008 | Authenticated gateway callbacks | implemented | Actual gateway authentication/replay and ordering qualification remain open. | P0 / Pilot | M |
| PAG-009 | Reviewed final-fallback resend | implemented | Real duplicate-risk review and recipient evidence remain unqualified. | P0 / Pilot | M |
| PAG-010 | SMTP delivery through local gateway | implemented | Native SMTPPager (STARTTLS, SMTPS, dev loopback, AllowedHosts SSRF fence, CRLF sanitization, X-Aether-* idempotency headers, local_smtp routing via PagingFromEnv) is implemented and race-tested against a local TLS/SMTP harness; live external relay/recipient delivery remains unqualified. | P0 / Pilot | L |
| PAG-011 | SMS delivery through local gateway | partial | No native SMS adapter or commissioned SMS recipient path. | P0 / Pilot | L |
| PAG-012 | Voice calling through local gateway | partial | No native voice adapter or qualified responder engagement. | P0 / Pilot | L |
| PAG-013 | Telegram integration | missing | No declared native or gateway-owned Telegram connector qualification. | P1 / v1 | M |
| PAG-014 | Microsoft Teams integration | missing | No declared native or gateway-owned Teams connector qualification. | P1 / v1 | M |
| PAG-015 | Slack integration | missing | No declared native or gateway-owned Slack connector qualification. | P1 / v1 | M |
| PAG-016 | Mobile push notifications | missing | No device registration/revocation or push delivery workflow. | P2 / v2 | L |
| PAG-017 | Native mobile on-call application | missing | No dedicated mobile app or offline/poor-link interaction lifecycle. | P2 / v2 | XL |
| PAG-018 | Actual stakeholder communication delivery | missing | Internal issued-update records do not deliver to stakeholder recipients. | P1 / v1 | L |
| PAG-019 | Public status page publication | missing | No approved public publication boundary or status service. | P2 / Optional | L |
| PAG-020 | Gateway readiness freshness commissioning | partial | challenge-v1 code exists; matching real API/gateway TLS and separate-host commissioning remain open. | P0 / Pilot | M |

### J. Operator console and portals

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| UI-001 | Priority command center | implemented | Installed operators, live update and response prioritization remain unqualified. | P0 / Pilot | M |
| UI-002 | Alert investigation and response cockpit | partial | Context panels include provenance/freshness and request-bound telemetry evidence; full linked investigation/recovery browser workflow remains unqualified. | P0 / Pilot | L |
| UI-003 | Navigation palette and dashboard navigation | implemented | Installed keyboard/focus and operator usability remain unqualified. | P1 / v1 | S |
| UI-004 | URL state and deep-link restoration | implemented | Full browser reconnect/authorization and link restoration remain unqualified. | P0 / Pilot | M |
| UI-005 | Server-side whole-query queue sorting | implemented | Live pagination/concurrency and operator acceptance remain unqualified. | P0 / Pilot | M |
| UI-006 | Personal browser-local saved views | partial | Local views exist; governed account-side synchronization is absent. | P1 / v1 | M |
| UI-007 | Shared saved views | partial | Versioned workspace/site definitions, owner/lead lifecycle and ownership transfers, authorized exact restoration and scoped history are implemented. Tests, accessibility and installed qualification are deferred. | P1 / v1 | M |
| UI-008 | Custom dashboards | partial | Governed schema-v2 dashboard definitions and Svelte DashboardsWorkspace/DashboardEditor/DashboardPreview exist. Richer widget visualizations and installed RLS/persistence qualification remain open. | P1 / v1 | L |
| UI-009 | Dashboard widget framework | partial | Versioned dashboard-widgets capability contract (record_count and attention_list schema v1 widgets) and Svelte editor/preview exist. Custom query/chart widget schemas and installed acceptance remain open. | P1 / v1 | L |
| UI-010 | Wallboard mode | partial | CommandWorkspace wallboard mode implements freshness, access/session failures, fullscreen and focus restoration, alongside governed dashboard definitions. Dedicated wall-display session controls and installed display acceptance remain open. | P1 / v1 | M |
| UI-011 | Responsive mobile operator experience | partial | Responsive foundations exist; dedicated poor-link/touch workflow remains unqualified. | P1 / v1 | L |
| UI-012 | Keyboard navigation qualification | partial | Focused fixture checks exist; all installed console workflows lack keyboard acceptance. | P0 / Production | M |
| UI-013 | Screen-reader qualification | missing | No complete screen-reader acceptance evidence. | P0 / Production | M |
| UI-014 | Accessibility acceptance | partial | Semantic foundations exist; installed WCAG/operator acceptance remains open. | P0 / Production | L |
| UI-015 | Arabic localization | missing | English text has no complete Arabic resource/translation lifecycle. | P1 / v1 | L |
| UI-016 | RTL layout and bidirectional content | partial | Basic direction preference exists; complete Arabic/bidirectional qualification is absent. | P1 / v1 | L |
| UI-017 | Theme and density preferences | implemented | Installed contrast/viewport/identity persistence remain unqualified. | P1 / v1 | S |
| UI-018 | Pending-batch recovery and verified results | implemented | Same-tab fixture evidence exists; full installed/cross-device attempt recovery remains open. | P0 / Pilot | M |
| UI-019 | Multi-tenant customer portal | missing | No delegated customer portal or customer lifecycle model. | P2 / Optional | XL |
| UI-020 | Executive service-health portal | missing | No business-facing governed service-health portal. | P2 / Optional | L |
| UI-021 | Scoped live streams and reconnect continuity | partial | Backend /stream SSE endpoint, cursor/collector context guards and LogExplorer bounded tail SSE exist; the Svelte console shell currently uses manual snapshot refresh and bounded polling rather than a persistent global /stream client, and installed reconnect/revocation acceptance remains open. | P0 / Pilot | M |
| UI-022 | Monitoring evidence and change-history investigation | implemented | Lazy history panels exist; complete browser paging/focus/permission acceptance remains open. | P0 / Pilot | M |

### K. Reports, operational KPIs and capacity analytics

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| REP-001 | Scoped metadata reports and CSV export | implemented | Installed query budgets, authorization and spreadsheet handling remain unqualified. | P0 / Pilot | M |
| REP-002 | Historical SLA reports | partial | GET /reports/sla and ReportsWorkspace compute bounded interval SLA target compliance across approved services with JSON/CSV output; multi-period signed exclusion approvals and installed qualification remain open. | P1 / v1 | L |
| REP-003 | SLO compliance and error-budget reports | partial | GET /reports/sla and GET /services/{id}/availability compute governed SLO compliance, remaining error budget seconds, burn states, and denominator exclusions; scheduled executive report delivery and installed acceptance remain open. | P1 / v1 | L |
| REP-004 | Historical availability reports | partial | GET /reports/sla and GET /services/{id}/availability aggregate available, unavailable, unknown, and excluded maintenance seconds from approved observation/alert intervals; historical archive replay across restores and installed acceptance remain open. | P1 / v1 | L |
| REP-005 | Mean time to detect (MTTD) | partial | GET /reports/mttd and ReportsWorkspace compute exact nanosecond observed_at to detected_at lags while separating source_event, source_sample, and local_evaluation clocks and missing/invalid observations; estate clock synchronization qualification remains open. | P1 / v1 | M |
| REP-006 | Mean time to acknowledge (MTTA) | partial | Retained first-detection clocks, earliest exact-site human acknowledgement cohorts, exact duration/rational means and scoped API/console/CSV are implemented. Full installed acceptance, scale and final verification remain open. | P1 / v1 | M |
| REP-007 | Mean time to restore or resolve (MTTR) | partial | Independent restoration/resolution proposals and approvals, current response-episode/group binding and separate exact report denominators with scoped console/exports are implemented. New workflow verification, uniform truth-model coverage and installed acceptance remain open. | P1 / v1 | M |
| REP-008 | Mean time between failures (MTBF) | missing | No qualified operating-time and failure recurrence model. | P2 / v2 | M |
| REP-009 | Alert noise and false-positive analytics | partial | GET /reports/noise and ReportsWorkspace classify incident-linked and human-acknowledged alerts against maintenance_suppressed, detector_retired, and auto_recovered_unactioned cohorts; explicit alert false-positive adjudication labels and installed scale remain open. | P1 / v1 | L |
| REP-010 | Deduplication effectiveness analytics | partial | GET /reports/noise reconciles scoped event_receipts against unique (connector_id, condition_key, occurrence_id) occurrences in [from,to) to report coalesced_events and dedup_reduction_pct; identical-source_event_id retry rejection counters and installed qualification remain open. | P1 / v1 | M |
| REP-011 | Paging delivery and engagement analytics | partial | GET /reports/paging and ReportsWorkspace separately report gateway_accepted_count, delivered_callback_count, ambiguous/retry/dead_letter failures, per-channel counts, and human responder acknowledgements; live external gateway scale qualification remains open. | P1 / v1 | L |
| REP-012 | Coverage completeness and collector-health KPIs | partial | Scoped coverage/backlog metrics exist; estate eligibility and complete KPI reporting remain incomplete. | P0 / Pilot | M |
| REP-013 | Recovery verification rate | missing | No independently verified recovery cohort reporting. | P1 / v1 | M |
| REP-014 | Incident recurrence analytics | missing | Manual problem cohorts lack automatic trend/recurrence reporting. | P2 / v2 | L |
| REP-015 | Operator workload analytics | missing | No eligible queue/action/task-time workload model. | P1 / v1 | M |
| REP-016 | Capacity forecasting | missing | No validated historical workload/capacity forecast. | P2 / v2 | L |
| REP-017 | Network bandwidth forecasting | missing | No qualified counter-rate history and forecast. | P2 / v2 | L |
| REP-018 | Storage growth forecasting | missing | No verified storage/retention growth model. | P2 / v2 | L |
| REP-019 | CPU and memory trend forecasting | missing | No approved host resource trend/forecast model. | P2 / v2 | L |
| REP-020 | Infrastructure utilization reports | missing | No qualified multi-resource utilization aggregation. | P1 / v1 | M |
| REP-021 | Scheduled PDF and executive reports | missing | No background rendering, scheduling or governed report delivery. | P2 / v2 | L |
| REP-022 | Cross-site comparison | missing | No comparable per-site metric/cohort normalization. | P2 / v2 | M |
| REP-023 | Custom report builder | missing | No governed custom formula/query definition builder. | P2 / v2 | L |
| REP-024 | Platform SLIs and backlog metrics | partial | Authenticated gauges exist; release SLIs and sustained envelopes are unproven. | P0 / Production | M |
| REP-025 | Network traffic and top-talker analytics | partial | Bounded IPFIX top-talker flow queries and Svelte flows projection exist. Flow-backed scheduled reports, NetFlow/sFlow attribution and production scale remain open. | P2 / v2 | L |

### L. Identity, isolation, evidence and security governance

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| SEC-001 | Workspace membership, RBAC and site scoping | implemented | Live API/worker/concurrent authority qualification remains open. | P0 / Pilot | L |
| SEC-002 | Forced PostgreSQL RLS and runtime roles | implemented | Standalone SQL exists; live pgx/pool/concurrent worker qualification remains open. | P0 / Pilot | L |
| SEC-003 | Local OIDC and MFA federation | partial | Token validation exists; actual local IdP/MFA/session lifecycle is unqualified. | P0 / Pilot | L |
| SEC-004 | AD and LDAP identity integration | missing | No direct LDAP adapter; local OIDC federation to AD/LDAP is unqualified. | P1 / v1 | L |
| SEC-005 | Session revocation and recovery access fencing | implemented | Installed identity/cache/worker revocation races remain unqualified. | P0 / Pilot | L |
| SEC-006 | Credential and secret lifecycle | partial | Connector rotation/revocation and in-flight collector hash/generation rechecks exist; production key/secret lifecycle, custody and installed concurrent rotation qualification remain open. | P0 / Production | L |
| SEC-007 | Certificate and PKI lifecycle | partial | TLS trust configuration exists; managed issuing/rotation/revocation lifecycle is incomplete. | P0 / Production | L |
| SEC-008 | Privileged access management | missing | No governed elevation/session lifecycle beyond current roles. | P1 / v1 | L |
| SEC-009 | Just-in-time administrative access | missing | No time-bound reviewed elevation mechanism. | P1 / v1 | L |
| SEC-010 | Audit trail and scoped evidence | implemented | Installed protected storage/export and completeness qualification remain open. | P0 / Pilot | M |
| SEC-011 | Audit export and cryptographic verification | partial | Bounded proofs exist; complete archive export/custody/omission model is incomplete. | P0 / Production | L |
| SEC-012 | Retention tiers, holds and deletion ledger | partial | Governed inventory/control-plane retention exists; all data classes/external copies remain incomplete. | P0 / Production | L |
| SEC-013 | Signed source and access checkpoints | implemented | Separate-key evidence exists; live custody/publication/restore acceptance remains unqualified. | P0 / Production | L |
| SEC-014 | Recovery evidence reconciliation and quarantine | partial | Current-schema Go/SQL recovery uses common exact migration-set admission; inventory/access reconciliation and quarantine foundations exist with scoped PostgreSQL restore evidence. Complete held/deleted-content reconciliation across all stores and independently reviewed operational release remain unqualified. | P0 / Production | XL |
| SEC-015 | Production key custody and rotation | partial | Signing/encryption tooling exists; named custodians, recovery and rotation remain unqualified. | P0 / Production | L |
| SEC-016 | SSRF and DNS rebinding resistance | partial | Approved destinations/TLS bounds exist; adversarial DNS/network qualification remains open. | P0 / Production | L |
| SEC-017 | Supply-chain scanning and dependency controls | partial | Dependency/bundle checks exist; continuous vulnerability handling and operating review remain incomplete. | P0 / Production | M |
| SEC-018 | SBOM and artifact provenance | partial | Signed bundle foundation exists; complete offline SBOM/provenance qualification remains open. | P0 / Production | L |
| SEC-019 | Independent penetration testing | missing | No independent installed assessment and findings acceptance evidence. | P0 / Production | L |
| SEC-020 | Security policy and compliance reporting | missing | No governed control mapping and evidence-based compliance reports. | P2 / v2 | L |
| SEC-021 | Vulnerability exposure integration | missing | No authorized scanner/feed asset exposure adapter. | P2 / v2 | L |
| SEC-022 | Workspace activation, pause and archive | implemented | Installed lifecycle/current-authority and full removal acceptance remain unqualified. | P0 / Pilot | M |
| SEC-023 | Workspace removal and complete purge controls | partial | Archive and bounded inventory compaction exist; complete removal across all stores is absent. | P0 / Production | L |
| SEC-024 | Evidence integrity versus source truth | partial | Cryptographic foundations exist; complete declared omission/provenance assurance argument remains open. | P0 / Production | M |
| SEC-025 | Restricted operational notes and independent reviews | implemented | Audience/approval foundations exist; installed export/revocation and separation-of-duty remain unqualified. | P0 / Pilot | M |

### M. Installation, upgrades, HA and recovery

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| DEP-001 | Linux deployment and release bill of materials | partial | Compose/CLI exist; supported installed OS/topology/BOM remain unqualified. | P0 / Pilot | L |
| DEP-002 | Disconnected offline installation | partial | Bundle tooling exists; clean genuinely disconnected installation is unqualified. | P0 / Production | L |
| DEP-003 | Signed artifact verification | implemented | Installed trust/custody and tamper/downgrade rejection remain unqualified. | P0 / Production | M |
| DEP-004 | Upgrade management | partial | Migration/bundle foundations lack qualified mixed-version and failure lifecycle. | P0 / Production | L |
| DEP-005 | Application and database rollback | partial | No complete qualified binary/schema/data rollback path. | P0 / Production | L |
| DEP-006 | Multi-node deployment and API/worker failover | partial | Target HA architecture exists; complete supported deployment/failure qualification is absent. | P0 / Production | XL |
| DEP-007 | PostgreSQL HA and fencing | missing | No qualified shipped Patroni/etcd failover topology or stale-writer fencing. | P0 / Production | XL |
| DEP-008 | Redis HA and dependency behavior | missing | Planned Sentinel/HA dependencies are not qualified deployed services. | P0 / Production | L |
| DEP-009 | Database backup integrity | implemented | Backup tooling exists; genuine installed backup/reference qualification remains open. | P0 / Production | L |
| DEP-010 | Backup encryption and key recovery | partial | Genuine PostgreSQL archive/GnuPG encryption and recovery with an independently retained test-key copy have scoped installed evidence. Production key custody/rotation, endpoint/original keys and coordinated external-store recovery remain unqualified. | P0 / Production | L |
| DEP-011 | Independent backup verification | partial | Current-schema logical archive/restore, complete table/schema fingerprints and declared tamper rejection have scoped PostgreSQL evidence. Independently operated complete restoration/reference review across every declared data class remains unqualified. | P0 / Production | L |
| DEP-012 | Point-in-time recovery | missing | No commissioned WAL/archive/PITR qualification. | P0 / Production | XL |
| DEP-013 | Complete isolated disaster restoration | partial | Common current-schema Go/SQL admission and scoped PostgreSQL logical archive/restore are implemented. Coordinated restoration of metric/log stores, protected originals, evidence, configuration and independently held keys with verified service recovery remains incomplete and unqualified. | P0 / Production | XL |
| DEP-014 | Recovery quarantine and reviewed release | partial | Current-schema exact migration-set admission, durable quarantine, access/data reconciliation and recovery-review tooling exist with scoped PostgreSQL fence evidence. All-workspace complete data/service reconciliation and independent operational release remain unqualified. | P0 / Production | XL |
| DEP-015 | Measured RPO and RTO | missing | Targets exist; real loss/recovery timing evidence is absent. | P0 / Production | L |
| DEP-016 | Monitoring the NOC and authenticated readiness | implemented | Readiness/metrics fixtures exist; installed dependency health/freshness remain unqualified. | P0 / Pilot | M |
| DEP-017 | Independent external watchdog | partial | Freshness-bound endpoint watchdog and optional local capacity alarms exist; actual separate-host/systemd/gateway/power-loss qualification remains open. | P0 / Pilot | L |
| DEP-018 | Supported deployment compatibility matrix | partial | Pilot matrix documents exist; declared device/OS/IdP/gateway configurations lack accepted evidence. | P0 / Pilot | M |
| DEP-019 | Measured enterprise capacity envelope | missing | 10,000-device/100-operator/event-rate targets remain unproven. A bounded offline declared telemetry model exists; it does not measure combined database/query/operator/page/log/service or failure/recovery capacity. | P0 / Production | XL |
| DEP-020 | Degraded-mode correctness | partial | Individual fail-closed paths exist; full component/site/identity degraded contract remains unqualified. | P0 / Pilot | L |
| DEP-021 | Recovery evidence preservation requirements | partial | Common exact schema admission, protected recovery readers and original-row preservation have bounded regression and PostgreSQL archive/restore evidence. Complete integrity, retention/holds, audit, custody and recovery guarantees across all declared stores remain unqualified. | P0 / Production | L |

### Additional integrations, connector ecosystem and product extensions

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| INTEG-001 | Connector SDK and extension architecture | missing | Documented contracts lack a shipped versioned SDK and governed extension lifecycle. | P1 / v1 | XL |
| INTEG-002 | Connector lifecycle and compatibility | partial | Collector approvals exist; general connector compatibility/upgrade/retirement lifecycle is absent. | P1 / v1 | L |
| INTEG-003 | Connector schema and capability declarations | partial | Fixed template schemas exist; general validated capability registry is absent. | P1 / v1 | M |
| INTEG-004 | Connector test harness | partial | Fixed collector fixtures exist; general vendor adapter qualification harness is absent. | P1 / v1 | L |
| INTEG-005 | General outbound webhooks | missing | Paging/callback transport does not provide managed event subscriptions. | P1 / v1 | L |
| INTEG-006 | Local ITSM synchronization | missing | No supported conflict-aware local incident/change/CMDB adapter. | P1 / v1 | XL |
| INTEG-007 | Authenticated documented local API | implemented | OpenAPI/local source/operator paths exist; installed integration acceptance remains open. | P0 / Pilot | M |
| INTEG-008 | Integration service accounts | partial | Collector credentials exist; general narrowly scoped integration identity lifecycle is absent. | P1 / v1 | M |
| INTEG-009 | CMDB synchronization | missing | No general field-authority/lifecycle CMDB adapter. | P1 / v1 | L |
| INTEG-010 | Packet capture integration | missing | No approved bounded packet acquisition/artifact investigation workflow. | P2 / Optional | L |
| INTEG-011 | Multi-site federation | missing | Multi-site collectors do not provide independent-installation federation. | P3 / Optional | XL |
| INTEG-012 | API integration marketplace | missing | No governed reusable connector distribution/catalogue. | P3 / Optional | XL |
| INTEG-013 | Connector credential isolation | partial | Local reference/scoping foundations lack general per-adapter credential isolation qualification. | P0 / Pilot | L |
| INTEG-014 | Connector health and failure/recovery contracts | partial | Heartbeat/freshness exists; complete general adapter failure/capacity contracts remain open. | P0 / Pilot | L |
| INTEG-015 | Connector configuration approval | partial | Telegraf independent approval exists; generic adapter change governance is absent. | P1 / v1 | M |

### Operating assurance and release acceptance

| ID | Feature | Implementation | Gap to close | Priority / milestone | Complexity |
| --- | --- | --- | --- | --- | --- |
| GOV-001 | Live operational-loop pilot qualification | missing | Controlled component lab and v2 runner now require current source/executable/run bindings, connected stage evidence, original accepted ingress and independent replay debit checks. Source/fixture checks only; no completed live execution or real supported collect/detect/page/ack/recover/verify trace. | P0 / Pilot | XL |
| GOV-002 | Failure semantics and allowed conclusions | partial | Controlled lab assertions now distinguish replay, acceptance/delivery/engagement and numeric clear/assessment; live and comprehensive multi-failure outcome qualification remain incomplete. | P0 / Pilot | L |
| GOV-003 | Deterministic CI fault and race tests | partial | Substantial tests exist; full simultaneous-failure/installed-path coverage remains incomplete. | P0 / Pilot | L |
| GOV-004 | Multi-node qualification chaos | missing | No realistic multi-node partition/storage/simultaneous-failure qualification. | P0 / Production | XL |
| GOV-005 | Controlled production resilience experiments | missing | No approved bounded experiment/abort/rollback operating programme. | P2 / v2 | L |
| GOV-006 | Formal alert occurrence model | missing | No checked formal occurrence state-machine model. | P1 / v1 | L |
| GOV-007 | Formal notification obligation model | missing | No checked deadline/ambiguity/escalation model. | P1 / v1 | L |
| GOV-008 | Formal lease and fencing model | missing | No checked stale-holder authority model. | P1 / v1 | L |
| GOV-009 | Formal workspace isolation model | missing | No bounded checked request/job/worker authority model. | P1 / v1 | L |
| GOV-010 | Formal recovery and quarantine model | missing | No checked reconciliation/release state machine. | P1 / v1 | L |
| GOV-011 | Formal evidence verification model | missing | No checked integrity/omission/provenance model with explicit trusted references. | P1 / v1 | L |
| GOV-012 | Independent security assurance argument | missing | Threat model exists; independent mission/threat/assurance review remains open. | P0 / Production | L |
| GOV-013 | Residual-risk register and release acceptance | partial | Templates exist; named acceptance/expiry and release decisions are absent. | P0 / Production | M |
| GOV-014 | Operator cognitive load and task acceptance | missing | No measured real-operator triage/response/recovery study. | P0 / Production | L |
| GOV-015 | Operational staffing, training and ownership | partial | Workflow roles/templates exist; actual organizational coverage and accepted ownership remain unproven. | P0 / Pilot | L |
| GOV-016 | Exit-based roadmap and supported release control | partial | Roadmap/gates exist; accepted scope/owner/evidence transitions remain open. | P0 / Pilot | M |
| GOV-017 | Supplier and local dependency governance | partial | Procedure templates exist; real support/ownership/failure obligations remain unproven. | P1 / v1 | M |

## Build order and release control

P0 closes the supported installation's detection-to-response-to-verified-recovery loop, isolation/identity, actual paging, collector budgets, browser operation and applicable offline/HA/restore/security/capacity gates. A lab check is not an installed pilot acceptance.

P1 adds the required discovery/topology, selected vendor packs, configuration history, explainable correlation, service intelligence and justified local integrations. Bring a P1 capability into the pilot when its declared failure contract needs it. P2/P3 expansion remains demand-driven and retains privileged-execution prerequisites.

The local qualification candidate is Debian 13.7, PostgreSQL 17.11 and Telegraf 1.40.3 in the authoring environment. It does not establish Ubuntu 24.04 support, real network-device/gateway/identity acceptance or a commissioned production topology. Device, gateway, IdP and operational owners are still unassigned.

Mark a row complete only after its exact acceptance criterion and applicable original requirements pass with reproducible installed evidence, current source/build/configuration identities, measured workload/failure limits and an accountable review. A test count, checked task, architecture diagram or generic vendor response is insufficient.
