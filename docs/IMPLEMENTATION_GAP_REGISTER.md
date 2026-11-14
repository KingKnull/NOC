# Current implementation gaps and qualification audit

14 November telemetry workload increment: the offline `nocctl telemetry-workload` command now computes exact declared live/retry costs, retained series, synchronized first bursts, conservative outage WAL growth, shared-filesystem headroom and conditional recovery after ongoing arrivals. [Model and acceptance](TELEMETRY_WORKLOAD_MODEL.md), [verification](../artifacts/verification/telemetry-workload-021.json). Go race/admission interoperability and actual CLI denial/export/exit checks pass. This is a planning model, not measured capacity or quota enforcement; TEL-005/TEL-020 remain partial, DEP-019 remains missing, and G1/G4/release approval remain open. No dependency, migration or architecture change is introduced.

14 November managed storage guard increment: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](COLLECTOR_STORAGE_GUARD.md), [verification](../artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

14 November monitoring-loop evidence increment: v2 stages now bind current run/source/executable identities and complete connected raw ingress, replay costs and recovery facts. [Acceptance contract](MONITORING_LOOP_ACCEPTANCE.md), [source/fixture verification](../artifacts/verification/monitoring-loop-evidence-021.json). GOV-001 remains missing assurance work and unqualified; no live supported-estate or release approval is established.

13 November telemetry admission increment: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](TELEMETRY_ADMISSION.md), [verification](../artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

Checked against the working code and specifications on 4 November 2026. This register distinguishes missing implementation, partial implementation, planned extensions and unverified deployment behavior. It audits the supplied A–E list; it does not declare every optional platform a mandatory deployment dependency or change the product into SaaS.

The consolidated [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md), reviewed on 5 November, now supplies stable IDs and complete planning fields for the full enterprise audit and existing source foundations. This document remains the earlier focused A–E analysis; later source corrections and current evidence are recorded in the consolidated register and [build status](BUILD_STATUS.md).

Most of the list is accurate. The later 22-area maturity checklist is assessed in [maturity review](MATURITY_REVIEW.md); unchecked rows are not an absence inventory, and P0 is scoped to the supported release/pilot. Documented local APIs, a limited development training mode, basic responsive UI, internal stakeholder-update records and recurring on-call calendars already exist. Strict frontend type checking and production builds pass. Database tests include real standalone PostgreSQL SQL alongside in-memory fixtures. New Telegraf collector code adds partial collection coverage; its real deployment and platform support remain unqualified. Live PostgreSQL/pgx/RLS, actual identity/gateway/device behavior and production recovery remain unqualified.

The response cockpit now adds explicit owner assignment, scoped paging/incident context, linked adjustable investigation width and initial transfer-state tests. [Implementation and remaining qualification](RESPONSE_COCKPIT.md) distinguish source facts, operator decisions and delivery/engagement evidence. Full backend race and frontend source tests do not prove live identity/commit races or browser operation.

The [response-readiness update](RESPONSE_READINESS.md) adds complete permitted workstream/communications totals, exact next known deadlines, recorded recovery/closure states and current grouped-validation/command-stand-down requirements. Earlier-cycle evidence remains historical after reopening. Native offline Chromium screenshots verify limited static presentation; full paging history, browser interactions, discovered impact and real recovery proof remain open.

## A. Collection and discovery

The supported collection path is [Telegraf enrollment and local VictoriaMetrics](TELEGRAF_COLLECTION.md), with fixed host/vSphere/SNMPv3/HTTP/TCP templates, independent approval and heartbeat/sample alarms. Approved [numeric conditions](METRIC_CONDITIONS.md) add exact-series thresholds/hysteresis, sampled windows and uncertainty/retirement controls. Optional [per-rule missing/untrusted-evidence alarms](NUMERIC_EVIDENCE_COVERAGE.md) now close that bounded implementation gap; real profile qualification, rates, compound/enum logic and guided configuration remain open. Telegraf supplies protocol plugins; no NOC-owned host agent, native network scanner or container inventory discovery is claimed. OpenTelemetry is deferred until application traces are needed. Live commissioning remains open.

| Requested capability | Current state | What remains |
| --- | --- | --- |
| NOC-owned lightweight agent | Missing native endpoint agent; partial third-party collector support | Telegraf enrollment, approved templates, sample storage and heartbeat alarms exist. Optional reviewed native disk WAL and installed crash/restart checks are now implemented; bounded outage/expiry repair, central rollout and real plugin/device/health/storage qualification remain. See [collector buffering](COLLECTOR_BUFFERING.md) |
| Network scanning, LLDP/CDP and ARP/MAC discovery | Missing native collectors; partial inventory foundation | Source-neutral complete snapshots support reviewed appearance/drift/absence and imports, but no current Telegraf discovery producer is implemented. Active network scans and protocol-derived neighbor/MAC/ARP relationships are absent |
| VM, host and cluster appearance/disappearance | Partial generic source inventory | Retained generic inventory snapshots can populate a review queue; Telegraf resource discovery/mapping is not implemented. Hypervisor-native resource discovery, VM-to-host/cluster relationships, migrations and resource-specific lifecycle handling are absent |
| Docker, Kubernetes and public-cloud discovery | Missing | Local authenticated connectors, resource identity/ownership, lifecycle reconciliation and approved account/cluster scopes; public-cloud support is optional for an on-premises deployment |
| Real-user/end-user experience monitoring | Partial synthetic probe templates; real-user monitoring missing | Telegraf HTTP/TCP templates are present. Real-user instrumentation, privacy/access controls, qualified probe locations and measured experience semantics remain; source health checks do not provide this |
| Wireless controller/AP detail | Missing qualified vendor profiles | Controller/AP inventory, radio/client/capacity/HA metrics, firmware/API matrix and representative failure/recovery exercises |
| UPS/generator/environment/door sensors | Missing qualified profiles | Device/protocol matrix, sensor units/thresholds, power-state interpretation and real local facility failure/recovery evidence |
| Inventory-wide certificate/licence expiry | Missing | Certificate/licence metadata sources, expiry ownership, warning windows and reconciliation. Application HTTPS trust/diagnostics already exist but do not provide inventory-wide expiry tracking |

The [connector support plan](CONNECTOR_ENGINEERING.md) identifies these monitoring families. The existing [qualified-template framework](MONITORING_TEMPLATES.md) and [periodic check evidence](MONITORING_COVERAGE.md) can govern operator-defined source checks; they do not certify each device family without its implemented, commissioned and tested profile.

## B. Device/platform coverage

Every family below currently lacks complete, qualified platform coverage. Generic source alerts/checks can supply evidence where configured; Telegraf now has a basic vSphere metric template and generic SNMP interface template in the working tree. Those are insufficient to claim native inventory, operations or complete health semantics.

| Family | Missing qualification/implementation |
| --- | --- |
| VMware/vSphere | Basic Telegraf VM/host CPU, memory and VM network metric configuration exists. vCenter/ESXi/datastore/snapshot inventory, HA/vMotion events, permissions and the real failure/version matrix remain |
| Hyper-V, Proxmox and KVM | Native host/VM/cluster discovery, lifecycle/events, profile/version compatibility |
| Vendor firewalls | HA, tunnels, sessions, resource usage, licences and vendor/model/firmware profiles |
| Load balancers/ADCs | Pools, members, virtual services, redundancy, capacity and service impact |
| Storage/SAN | Arrays, volumes, paths, ports, capacity, replication and failure interpretation |
| Backup systems | Native job/missed-backup/restore-test ingestion and freshness/ownership. NOC database backup/recovery code is a separate capability |
| Databases/key applications | External database/application profiles, dependencies and service signals; the NOC's own PostgreSQL health checks do not cover external applications |
| SD-WAN/ISP/BGP | Circuit/peer/tunnel inventory, state, traffic, redundancy and provider dependency qualification |
| Directory/DNS/DHCP/NTP | External service monitoring and dependency profiles. Local OIDC/DNS/time/CA configuration is not service-family monitoring qualification |

The [local scope and device matrix](IMPLEMENTATION_ROADMAP.md) must name the first pilot's actual manufacturers/models/versions and expected checks. Support cannot be inferred from a generic asset type or a successful SNMP response.

## C. Roadmap timing and missing extensions

| Capability | Verdict against current roadmap/code |
| --- | --- |
| Topology/impact | Planned in M8/v1, B-31; qualified topology/redundancy-aware impact is absent. Owned service catalogues, reviewed component links and recorded incident impact/urgency are already implemented |
| Syslog/log/trace/flow investigation | Planned v1, B-34; dedicated ingestion/correlation/investigation is absent |
| Configuration backup/diff/restore | Planned v1, B-33; absent for network/device configurations. Existing application backup artifacts do not substitute |
| Privileged diagnostics gateway | Planned v1, B-37; absent. Local redacted doctor/support export is already implemented and grants no arbitrary device execution |
| Change management | Local ITSM sync is planned under B-36; native change approval, risk, scheduling, implementation/backout and post-review are absent. Native change management requires an explicit extension beyond the sync contract |
| NetBox/IPAM sync | Planned v1, B-32; field authority/conflict-aware synchronization is absent |
| SLO/availability reporting | Planned B-35, with B-27 prerequisites; scoped incident/observation reports and preliminary metrics exist. Validated service SLIs, SLOs, error budgets and availability semantics remain unfinished |
| gNMI/streaming telemetry | Planned v2 connector; absent |
| Auto-remediation | Planned v2, B-38; approved isolated automation/rollback remains absent |
| Capacity/trend forecasting | Missing forecasting; bounded reporting and platform backlog gauges exist. Neither forecasts nor the 10,000-device/100-operator capacity target are qualified |

M8 placement is a roadmap choice, not evidence these features are unnecessary for a particular NOC. If first-pilot operations depend on topology, device configuration recovery, change control or circuit/provider context, those capabilities need an earlier supported scope and acceptance gate. Existing M0–M7 milestones are not evidence that the complete enterprise specification has been delivered.

## D. Operator and platform features

| Capability | Corrected current state |
| --- | --- |
| Mobile on-call/acknowledgement | Partial: responsive navigation and normal alert/page acknowledgement exist. Dedicated mobile on-call interaction, push/poor-link behavior and browser/device qualification are absent |
| Teams/Slack/Telegram or more channels | No native qualified chat adapters. Current primary/fallback HTTPS paging gateways can own external destinations; a configured gateway reference alone does not qualify a chat integration |
| Custom dashboards/wall mode | Server-ranked priority command center and queue/detail UI now exist, with eight primary navigation modes and linked search/filter/selection/page state; saved layouts/custom widgets/dedicated wall-screen mode are absent. See [command-center scope](COMMAND_CENTER.md) |
| Status/stakeholder communications | Internal major-incident command, issued-update records and reviewed workstreams exist. Recipient directory, actual stakeholder delivery and published status page are absent. Public status publishing is separate product scope |
| Public API/webhooks | Partly implemented: [documented OpenAPI](../api/openapi.json), authenticated local operator/source APIs, paging HTTPS dispatch and gateway callbacks exist. General outbound event subscriptions, integration-oriented service accounts and webhook management are absent. These APIs do not imply anonymous/public-internet access |
| Arabic/RTL | Arabic localization is missing. Basic LTR/RTL direction preference exists; fully qualified bidirectional layouts, Arabic terminology and browser/operator acceptance remain open |
| Training/simulation | Partial: a labeled local development training workspace and synthetic fault/recovery actions exist. Full scenario simulation, scoring/replay and a production training lifecycle are absent |
| Carrier/supplier tickets | Missing native workflow; reviewed incident references can record local external-system links |
| Incident recurrence/trends | Owned problem investigations, known-error records and linked-incident cohorts exist. Automatic recurrence detection/statistical trend analysis are absent |
| Recurring on-call calendars | Implemented after the initial audit: [weekly calendars](ONCALL_CALENDARS.md), alternating weeks, explicit timezone/DST decisions, reviewed skipped/hour exceptions, separate replacement shifts and scoped duty projections. [Atomic replacements](ONCALL_REPLACEMENTS.md) now add exact cutover/withdrawal and explicit source-duty loss review. Current Go/domain evidence does not qualify live pgx, browser, gateway or mixed-version installation |

Evidence: [operator console](../frontend/src/App.tsx), [server routes](../backend/internal/platform/server.go), [on-call/dispatch selection](../backend/internal/platform/oncall.go), [response coordination](RESPONSE_COORDINATION.md), [major incidents](MAJOR_INCIDENTS.md) and [problem management](PROBLEM_MANAGEMENT.md).

## E. Qualification and operating ownership

| Claim | Verdict |
| --- | --- |
| Database/OIDC/paging only tested with fakes | Partly correct. Domain/HTTP/race tests use an in-memory repository and source/gateway fixtures. Real standalone PostgreSQL migration/constraint/control/recovery SQL also runs. This does not prove live pgx/RLS/pooling/concurrency. Actual OIDC and paging delivery remain unverified |
| Real collector/proxy/gateway commissioning | Correct live gap: installed Telegraf host-input/JSON and native WAL crash/restart exercises are recorded, using isolated output/store substitutes. No complete real Telegraf/vSphere/SNMP/probe/store/paging installation is qualified |
| Real failover/PITR/restore exercises | Correct qualification gap. Complete logical backups, crypto-tool storage plumbing, quarantine and raw original-row/reference recovery checks are implemented. Live restore/reference tests and genuine GnuPG remain explicitly skipped; PITR/HA/external recovery and operational release remain unfinished |
| Frontend build/browser smoke | Strict TypeScript checking, Vite production build and 29 frontend TSX/markup/callback/state regressions pass. Native offline Chromium screenshots of actual TSX were inspected at 900/320 pixels. Protocol/DOM/keyboard automation fails on socket restrictions; connected browser flows, accessibility, live updates and clean disconnected installation remain unqualified |
| Named accountable owners | Correct deployment gap: workflow ownership fields/selected users exist, but templates and role names do not establish commissioned organizational accountability. Names and accepted responsibilities must come from the organization |
| Staffing/training/supplier governance | Correct: procedures/templates exist, not approved staffing coverage, completed operator training or executed supplier agreements |

The [collector verification record](../artifacts/verification/telegraf-collection-020.json) includes the complete backend race snapshot (226 passed/six skipped), final eight collector race checks, Python checks (54 passed/42 skipped), strict frontend build and schema-020 binary builds. Earlier on-call/recovery records remain in [verification history](../artifacts/verification/summary.json). Live Telegraf/plugins/store/browser and enterprise qualification remain open. The original operating scope is preserved; collection recommendations now follow the selected Telegraf architecture.

## Build and acceptance consequences

Qualify the implemented recurring on-call calendars and continue existing core reliability work. Establish a pilot support matrix for the actual estate, then implement and commission the required source/device profiles; track the discovery/telemetry/operator extensions above individually. Keep real database/identity/paging/browser/offline-installation/recovery and load gates open until measured host evidence exists. Preserve [the full product requirements](PRODUCT_REQUIREMENTS.md) and [acceptance register](TESTING_AND_ACCEPTANCE.md); do not redefine completion around the current foundation.
