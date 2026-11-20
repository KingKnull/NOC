# AETHER ATLAS platform UI/UX architecture audit — 20 November 2026

Scope: the user-authorized master directive, beginning with repository discovery
and incremental frontend implementation. Baseline `27a6881`, clean worktree.
This report supplements the historical [frontend audit](FRONTEND-AUDIT.md) and
[design system specification](../audits/DESIGN_SYSTEM_SPEC.md); it does not
certify production. [Execution plan](../plans/PLATFORM-DESIGN-SYSTEM.md).

## Current architecture, inspected before implementation

React **19.2.0**, React DOM 19.2.0, TypeScript 5.9.3, Vite 7.3.7. Only React is
a runtime dependency. Routing is the existing `useConsoleLocation` hook with
query-string `workspace`, `view`, query/filter/sort, cursor/trail, record and
inspector width, integrated with browser history. No React Router or Next.js.
`App.tsx` owns authentication, scoped snapshot/SSE, authority fences, navigation
and queue commands. Specialized workspaces load with React.lazy/Suspense;
`InvestigationDetail` and `ResourceTable` are already extracted.

CSS: `console.css` defines cascade layers (tokens/base/components/typography/
utilities) and imports 20 stylesheets. The inspected 129 TS/TSX/CSS source files
include **9,920 CSS lines**, **166 shadow declarations** and only **one remaining
gradient expression** (a mask). Do not repeat obsolete claims that neon gradients
are pervasive. The real issue is accumulated specificity, shadows and geometry
overrides. `tokens.css` is the single palette/type/spacing source; semantic aliases
are recomputed at theme boundaries. `typography.css` applies centralized roles.
Light/dark preferences initialize before paint and synchronize the document root.

Local/offline Inter and JetBrains Mono variable fonts; IBM Plex Sans Arabic and
Cairo 400–700 subsets, 21 WOFF2s with hashes/licenses. No runtime font CDN.
Hand-maintained `Icon` SVG library; native SVG charts and graph controls; no chart
package, icon service, analytics or remote rendering dependency. Metric series
have units, UTC time windows, rate/reset handling, statistics and zoom. Log
histograms have query-bound counts, severity stacks and equivalent interval/table
controls. Topology provides keyboard selection and a relationship-list alternative.
These are evidence views, not inferred blast radius or general-purpose graph analytics.

Tables: shared `ResourceTable` uses native table semantics, labeled scroll region,
row opening, server search/filter/sort/cursor paging in App, and version-bound bulk
triage. Specialized log, Sentinel, metric, inventory, history and flow tables have
separate schemas. Logs already have field visibility, expansion and saved queries;
Sentinel has client sorting on returned fleet data. None of this establishes
million-record virtualization or arbitrary server sorts. Shared tables lack column
resizing/visibility. Default comfortable and compact preferences already exist.

API: Go HTTP `/api/v1`, same-origin cookie identity, CSRF/version/idempotency headers
on mutations, membership/site-scoped collections, PostgreSQL operational state,
Telegraf/VictoriaMetrics and deterministic logs/VictoriaLogs. `api.ts` handles
non-JSON gateways, 204, expiry, safe text copying and formatting. Resource queries
and inspectors fence stale scope/results; UI controls do not replace backend RBAC.
Discovery and SNMP retain plan/approval/run contracts. This task changes no API,
schema, stored enum, response authority, thresholds or backend behavior.

Accessibility baseline: skip link, labeled controls and tables, native dialogs/
popovers, focus return/trap in mobile navigation, bounded keyboard queue commands,
splitter keyboard controls, forced colors and reduced motion. Some historical
reports claim AccountMenu is the live sidebar: current App actually renders
AccountPreferences, which hardcodes local identity. Sibling navigation is incorrectly
marked as a tablist without arrow/roving focus behavior and omits the active Logs
destination. These need correction, not a new navigation framework.

Loading/error/empty/freshness: boot errors and retry; scoped snapshot loading,
stream connection state, per-queue errors, unknown health, bounded summaries,
log parse/query errors and empty results, stale metric/evidence states, permission
errors and immutable custody. Generic fixture responses can legitimately produce
domain validation errors; they must not become false success. Existing component
tests use Node/esbuild/static markup; Playwright covers interactions and axe.
Fixtures are browser-only and explicitly labeled; installed runners are separate.

Machine-readable inspected file identities, exports, headings and request patterns:
[discovery.json](../../artifacts/platform-design-20261120/discovery.json).

## Existing route and screen inventory

Every row is a current destination in `navigation.ts`, dispatched by App. URL form:
`/?workspace=<permitted-id>&view=<id>`. Labels below are baseline labels.
No additional route is created to satisfy the proposed IA. Login, startup failure,
no-workspace state, modal wallboard and record inspector are shell states.

| View | Screen | Functional domains | Actual source/data boundary |
| --- | --- | --- | --- |
| overview | Command center | NOC, Monitoring, Incident Management | CommandCenter, scoped command-center summary and alert queue |
| dashboards | Dashboard directory | NOC, Reporting | DashboardWorkspace, directory of current views |
| custom_dashboards | Saved dashboards | Observability, Reporting | CustomDashboards, governed saved definitions/widgets |
| alerts | Alert queue | NOC, SOC, Monitoring | ResourceTable, scoped alerts and bulk response/inspector |
| incidents | Incidents | Incident Management, SOC | ResourceTable, closure/templates, response/versioned evidence |
| response_dashboard | Response overview | Incident Management, Automation | DashboardWorkspace, recorded paging/major response; no arbitrary playbook runner |
| notifications | Paging outbox | Incident Management, Administration | ResourceTable, retained delivery/reconciliation contracts |
| oncall_schedules | On-call coverage | Incident Management, Administration | ResourceTable/OncallCalendarPanel, approved calendars/replacements |
| handovers | Shift handover | Incident Management | ResourceTable, frozen commitments and accepted handovers |
| maintenance | Maintenance | Infrastructure, Administration | ResourceTable, planned intervals, asset scope and cancellation |
| notification_routes | Paging routes | Administration | ResourceTable, reviewed gateway routes |
| assets | Asset inventory | Asset Management, Infrastructure, NOC | ResourceTable, CMDB links/coverage, InfrastructureMetrics, entity inspector |
| infrastructure | Infrastructure metrics | Infrastructure, Monitoring | cached bounded verified collector telemetry, no universal hypervisor/storage coverage |
| inventory_candidates | Discovery review | Network, Asset Management | DiscoveryPanel, bounded reviewed candidates/import |
| flows | Flow analytics | Network, Observability, SOC | FlowWorkspace/IPFIX exporter page, retained traffic evidence |
| network | Network security | SOC, Network | NetworkWorkspace, enabled Zeek/Suricata metadata sources and evidence |
| metrics | Metric explorer | Observability, Monitoring | MetricExplorer, scoped connector telemetry and native SVG |
| logs | Log Intelligence | SIEM, SOC, Observability, Detection Engineering | LogIntelligence, actual deterministic search, source/rule/anomaly/evidence subtabs |
| collection_dashboard | Collection health | SIEM, Monitoring | DashboardWorkspace, heartbeat/coverage evidence with limits |
| connectors | Collectors & integrations | Administration, Observability, SIEM | ResourceTable/CollectorPanel, enrollment, replay, repair, backout; Sentinel/SNMP panels |
| sentinel | Sentinel fleet | Infrastructure, SOC, Asset Management | SentinelPanel/Fleet, enrolled hosts, certificates/configuration/FIM/software/transport |
| monitoring_templates | Monitoring templates | Monitoring, Detection Engineering | immutable template revisions, approved device bindings |
| quarantine | Event quarantine | SIEM, Administration | rejected retained intake, scoped quarantine API |
| service_dashboard | Service overview | NOC, Monitoring | recorded service state/ownership and fault context |
| services | Services | Infrastructure, NOC, Asset Management | ResourceTable/ServiceContext/Diagnostics, owned links and stages |
| topology | Topology | Network, NOC | TopologyPanel, admitted LLDP/CDP graph, history, originals, source/SNMP governance |
| runbooks | Runbooks | Incident Management, Automation | permitted runbook library; guidance, not unrestricted executable automation |
| problems | Problems & known errors | Incident Management | owned investigation, cause confidence and corrective tasks |
| reports | Evidence reports | Reporting | OperationalPanels, scoped restoration/evidence reports |
| audit | Audit trail | Administration, Identity and Access Management | retained actions/resource/actor/time, audit API |
| policies | Classification policies | Detection Engineering, Administration | deterministic versioned source/condition severity policy |
| retention | Evidence retention | Administration, SIEM | RetentionPanel, legal hold/review/cleanup; admin/auditor whole workspace only |
| lifecycle | Workspace lifecycle | Administration, Identity and Access Management | controlled activation/suspension/archive readiness |
| platform | Local platform | Administration, Monitoring | PlatformPanel, actual local dependency/runtime health |

There are **34 destinations in six modes**. Historical documents mentioning eight
modes or 29 destinations do not describe this revision. Nested major screens:
alert/incident/asset/service/collector investigation; ResponseCockpit; evidence
timeline; discovery and inventory batch; approved SNMP; topology source/history/
original; log search/sources/rules/anomalies/investigations/custody; Sentinel host
drawer/FIM/software/log configuration/transport; custom dashboard definition/history;
retention/legal holds; on-call replacement; major coordination; problem tasks.

Missing proposed modules: dedicated user/role management console, traces/APM,
full SIEM pipeline editor/correlation suite, standalone cases, threat intelligence,
arbitrary playbooks/actions, compliance analytics, Sankey/geographic views and
general hypervisor/VM/firewall/capacity dashboards. Some underlying contracts and
integrations exist; this inventory does not promote them to complete screens.
Consult the existing capability backlog for implementation dependencies.

## Prioritized audit and implementation

| Priority | Finding and operator impact | Current increment |
| --- | --- | --- |
| P1 | Local identity hardcoded in live sidebar can misdescribe OIDC session | derive identity label from actual auth mode; explicit unavailable fallback |
| P1 | Tab semantics/active Logs omission make sibling navigation misleading | native navigation with current page; retain all sibling destinations |
| P1 | Connection/deployment dots can resemble verified infrastructure health | neutral registration/live transport, explicit stream scope; retain failures |
| P2 | Teal interaction plus inconsistent module colors blur proposed domain/severity hierarchy | blue interaction, independent domain aliases, semantic foreground pairs |
| P2 | Shared record tables cannot adapt width/columns to investigation needs | extend existing ResourceTable; mandatory identity/actions/selection remain |
| P2 | 252px sidebar and repeated header descriptions consume operational width/height | compact shell tokens; preserve mobile/touch behavior and contextual actions |
| P2 | Many pane shadows/rounded treatments compete with signal state | reduce card elevation centrally, compact controls/panels; preserve overlays |
| P2 | Generic chart series use warning/orange for neutral measurements | blue/cyan/indigo categorical series; severity stacks retain severity tokens |
| P2 | Dense controls at small widths need verified target and overflow handling | browser geometry, keyboard, both themes, 320–2560px sampling |
| P3 | Specialized table behaviors differ; no unified large-data validation | follow-on by actual schema/API budgets; no new table/chart dependency |
| P3 | Local browser fixtures cannot establish installed/fleet usability or capacity | keep production qualification open and define representative acceptance |

Initial audit acceptance: actual route inventory and baseline desktop screenshots,
source architecture and capability boundaries; no working screen replaced. Test
execution, design specification, per-phase changed files and remaining work are
recorded below after implementation.
