# AETHER ATLAS — queued enterprise NOC/SOC dashboard transformation

> **Supersession for the active goal — 2 December 2026:** the newer master directive
> retained in `audit ui ux` uses Phase 0 discovery, Phase 1 runes migration and
> Phase 2 design-system/shell work, and explicitly authorizes continued verified
> batches through the complete platform definition of done. Use the
> [current roadmap](../AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md) and
> [verification](../AETHER_ATLAS_VERIFICATION_REPORT.md#phase-1-verification).
> This older queued brief and its audit-only approval gate remain historical;
> they do not pause the newer authorized roadmap. Production/destructive actions
> retain the repository's separate explicit-approval requirements.

Recorded 21 November 2026 from the user's enterprise transformation master
prompt. This is the retained requirements brief for work **after** the existing
[Svelte migration](SVELTE-CONSOLE-MIGRATION.md). It is not the Phase 1 audit,
a claim that migration is complete, or authorization to skip phase gates.
Implementation/session status remains in [task.md](../../task.md).

## Sequence and mandatory gates

1. Finish and verify the already authorized migration, preserving working
   routes, backend operations, authentication, authorization, workspace/site/
   audience isolation, ingestion and query contracts. Resolve actual parity
   gaps rather than treating navigation coverage as migration completion.
2. Begin enterprise **Phase 1 only**: audit the repository as it exists at that
   point and produce the reports below. Do not edit `.svelte`, `.ts` or `.css`
   files as part of Phase 1. Do not begin design-system implementation.
3. Present the Phase 1 findings and **STOP**. Wait for the user's explicit
   **“Proceed to Phase 2”** before enterprise frontend implementation.
4. Inspect `package.json` and actual visualization use during Phase 1. Reuse
   existing libraries. If none exist, propose exactly one lightweight
   time-series/chart library and one graph library in the report; wait for
   approval before installing. Examples in the user prompt are candidates,
   not approved dependencies. Do not silently install a collection of libraries.
5. Execute no more than one phase in a turn. A phase may span several turns.
   During Phases 3–6, implement at most **2–3 modules per commit/turn**, with
   complete workflow depth and verification for that batch.
6. Before marking any Phase 2–7 complete, run `npx svelte-check` with **zero
   errors**, run a successful `npm run build` from `frontend/`, and verify
   **zero `export let`, `$:` or `<slot>` compatibility syntax in modified
   files**. Use Svelte 5 runes/snippets, strict TypeScript and appropriate
   tests; a `tsc` pass alone is not a Svelte-check pass. Record actual commands,
   failures, skips, artifact identities and verification scope.

These gates do not imply additional approval requirements beyond those the user
specified or the repository's concrete production/destructive-operation rules.
No production deployment is authorized by the transformation brief.

## Required reports

Create and maintain these repository-root deliverables during the program:

| File | Required content |
| --- | --- |
| `AETHER_MODULE_INVENTORY.md` | Every actual sidebar item and route, owning components/layouts, purpose, primary operator workflow, required data, charts/tables, verified endpoints/contracts and missing functionality |
| `AETHER_DASHBOARD_DESIGN_SPEC.md` | Shared design system and a separate purpose-built information architecture for every module; required states, interactions and evidence boundaries |
| `AETHER_TELEMETRY_GAP_ANALYSIS.md` | Real/incomplete/not-configured/stale/unavailable data by field/source; missing collectors, API operations, aggregation, health clocks, authorization and diagnostic dependencies |
| `AETHER_IMPLEMENTATION_ROADMAP.md` | Ordered phases, dependencies, 2–3-module batches, acceptance criteria and unresolved decisions, linked to the existing task/feature records |
| `AETHER_DASHBOARD_TEST_REPORT.md` | Baseline and per-batch verification, all route/filter/chart/table/action/drill-down/state/accessibility/isolation checks, commands, artifacts, failures and remaining limits |

Phase 1 must deliver at least the inventory, telemetry-gap analysis and roadmap,
plus the planned module specification. The test report can record the inspected
baseline and genuinely executed checks; future phase checks remain NOT_RUN.
Do not create placeholder reports now that could be mistaken for an executed
audit. These deliverables support, rather than replace, the existing task
registry, capability catalogue, ADRs and status/build records.

For every completed module record: changes and modified files, endpoints,
displayed fields, new/reused components, interactions, missing backend
capabilities, executed tests and remaining limitations. Keep implementation,
verification and installed/production qualification separate.

## Phase 1 audit requirements

Inspect the entire frontend source tree and all sidebar routes, dashboards,
pages, shared layouts/components, visualization libraries, query/filter/search
and table interactions. Inspect the backend endpoint implementations, actual
response contracts, consumers, authentication/authorization and telemetry
sources; source presence does not prove an installed integration works.

Identify real telemetry, incomplete data, placeholders, generic/duplicated
layouts, broken navigation, inconsistent structures, duplicate components and
working functionality that must survive. Inventory actual routes even when the
sidebar count differs from the 43 requested modules or the earlier 44-screen
screenshot audit. Preserve stable route identities and existing extra routes.

The functional references are Splunk Enterprise, Elastic Security, Datadog,
Grafana, CrowdStrike Falcon, Zabbix, Kentik, ServiceNow and Linear. Use their
workflow quality as references, not copied templates, unsupported protocol/query
claims or reasons to introduce overlapping architecture.

### Narrow preflight observations, not Phase 1 completion

At brief capture, `frontend/package.json` lists Svelte 5.39.5 as the sole runtime
dependency. It does not list Tailwind, a chart/graph library or `svelte-check`.
The `check` script is `tsc --noEmit`; Vite uses the Svelte plugin. Several active
components still use `export let` and `$:` compatibility syntax. Reinspect all
of this at Phase 1; these observations are not a full code/API/route audit.

The target is Svelte 5 runes, strict TypeScript and Tailwind CSS v4 as requested.
If Tailwind or check tooling is still absent, record the actual baseline and
plan the necessary approved-phase integration; do not claim it is already
installed. No dependency is installed by recording this brief.

## Global design system

Use one enterprise obsidian visual identity without giving unrelated workflows
the same page template. Tokens:

| Purpose | Value |
| --- | --- |
| Canvas | `#090C10` |
| Primary surface | `#0F141B` |
| Secondary surface | `#151C26` |
| Elevated surface | `#1B2432` |
| Active surface | `#172536` |
| Borders | `rgba(255,255,255,0.07)` and `rgba(255,255,255,0.12)` |
| Primary text | `#F0F4F8` |
| Secondary text | `#9AA7B8` |
| Muted text | `#637083` |
| Primary interaction | Blue `#3B82F6` |
| Telemetry/information | Cyan `#38BDF8` |
| Healthy | Green `#10B981` |
| Warning | Amber `#F59E0B` |
| Critical | Red `#EF4444` |
| Analytics/correlation | Purple `#A78BFA` |

Semantic colors express actual meaning, not decoration. Use Inter for the UI;
JetBrains Mono for clocks, IPs, metrics, identifiers, queries and logs; tabular
numerals throughout relevant data. Titles 20–24px, section headings 14–16px,
table content 12–13px, metadata 11–12px, KPI values 23–28px.

Layout: fixed 48px top navigation; 240px expanded/56px collapsed sidebar;
top-aligned content; 16–20px content padding; responsive 12-column grid; dense
readable tables, sticky headers, 8px panel radius and resizable panels where
useful. Avoid oversized headings, huge gaps, unnecessary scrolling, repeated
card grids, gradients, decorative charts and excessive animation.

## Purpose-built module requirements

The following is the requested target specification, **not an assertion that
these capabilities or data contracts already exist**. Phase 1 must crosswalk
each row to real routes/endpoints, required fields, visualizations, tables and
gaps. Unsupported operations require proper implementation and authorization,
not a decorative control or fabricated result.

| # | Module | Operational workspace requirements |
| --- | --- | --- |
| 1 | Command Center | Five-second global view: infrastructure/security posture, incidents, alerts by severity, monitored assets, online/offline agents, EPS/ingestion, traffic, service availability, collectors, critical events/problems/detections/investigations. Health grid, real time series, severity distribution, availability/ingestion trends and activity, with meaningful pivots. |
| 2 | Dashboard Directory | Searchable category-filtered catalogue: names, descriptions, categories, owners, update time, tags, favorites, visibility and working creation. |
| 3 | Saved Dashboards | Owned/shared/favorite/recent dashboards with modified time; duplicate, edit, delete and share against actual operations. |
| 4 | Operations Wallboard | Dedicated NOC display, distinct from the normal console: large health/availability, critical alerts, network traffic, services, incidents, collectors/EPS; fullscreen and configurable refresh. |
| 5 | Alert Queue | Severity counts including critical/high/medium/low where actually mapped; workflow states, ownership, aging/SLA. Dense table: severity, detection/rule, host/source/destination IP, user, timestamp, ATT&CK, confidence, state/analyst. Search, advanced filters/sort, bulk triage, assignment, status, suppression, escalation, incident creation and investigation drawer where supported. |
| 6 | Incidents | Severity/status/priority, analyst, assets, source, first/last observations and measured MTTA/resolution. Full timeline, alerts/entities, evidence, notes, tasks, response actions and relationships. Preserve distinct restoration/resolution/closure semantics. |
| 7 | Investigation Workspace | Flagship timeline, event correlation, entity/attack-chain/process/network relationships and evidence; IP/user/process/DNS/connection/alert/ATT&CK context; notes and pivots by IP, hostname, user, hash or process. Graphs must expose provenance and uncertainty. |
| 8 | Response Overview | Executed/pending/completed/failed response history; endpoint isolation, IP blocking, file quarantine, account disabling and playbooks only when implemented; execution state, duration and audit evidence for every action. |
| 9 | Paging Outbox | Pending/delivered/failed notification evidence, recipient/channel/severity, retries, last attempt and measured latency. Intent, gateway acceptance, reported delivery and human acknowledgement stay distinct. |
| 10 | On-call Coverage | Current analyst, primary/secondary rotations, calendar/upcoming shifts, escalation coverage and handover status with current membership/time-zone evidence. |
| 11 | Shift Handover | Active incidents, unresolved alerts/investigations, pending responses, infrastructure problems, notes, incoming/outgoing identity and acknowledgement; automatically compiled context with explicit capture/current boundaries. |
| 12 | Maintenance | Scheduled windows, exact affected assets, owner, expected impact, actual state and related incidents; visible suppression expiry, approval, cancellation and retained evidence. |
| 13 | Paging Routes | Routing and severity/team/escalation policies, destinations and actual routing-test evidence; preserve governed route/rotation bindings. |
| 14 | Asset Inventory | Server/workstation/network/VM/cloud-where-supported/unknown/offline inventory. Host/IP/MAC/OS/type/vendor/location/agent/last-seen/CPU/memory/disk/risk columns. Detail: hardware, OS, interfaces, software, services/processes when available, posture, metrics, alerts and collectors. |
| 15 | Infrastructure Metrics | Real host monitoring: monitored/online/offline hosts, measured CPU/memory/disk/throughput and problems. CPU user/system/idle/core/load/saturation/top hosts; memory available/cache/swap/pressure; capacity/I/O/IOPS/latency/filesystems; network in/out/pps/utilization/drops/errors/status/top hosts; uptime/processes/services/temperature/hardware when supported. Time/host/interface/metric selectors, host comparison, thresholds, historical comparisons and drill-down. Never synthesize absent percentages. |
| 16 | Discovery Review | Newly discovered/unknown devices, source, first/last seen, IP/MAC/fingerprint, classification/confidence and approval; efficient classify/approve workflow preserving reviewed identity/provenance. |
| 17 | Flow Analytics | Actual NetFlow/IPFIX/sFlow where implemented: traffic in/out, source/destination/top talkers, applications/ports/protocols, east-west/north-south and bandwidth. Time series, distributions, relationships and traffic matrix with safe filters and pivots. |
| 18 | Network Security | NDR-style suspicious connection/scan/DNS/beaconing/unusual/lateral/external-destination evidence, JA3/JA4 where available, Zeek/Suricata detections. Threat/DNS/anomaly timelines, suspicious destinations/connections and IP/host/domain/alert pivots. |
| 19 | Metric Explorer | Actual metric search/catalogue/query builder, time/aggregation/group/filter/labels/metadata/dimensions; line/area/bar/single-value/histogram/table views, bounded query controls and correct units. |
| 20 | Log Intelligence Explorer | Flagship SIEM workspace, detailed below: actual query language, interactive volume, field explorer, dense configurable results, safe event/original inspector, analytics/source health and investigation/evidence pivots. |
| 21 | Log Intelligence Dashboard | Separate ingestion/EPS/source/severity/host/application/collector/parsing/latency/anomaly/storage analytics with real time series and breakdowns; do not duplicate search UI. |
| 22 | Anomalies | Algorithm/entity/severity/baseline/observed/deviation/first-last/confidence/disposition; timeline, baseline comparison, score distribution and entities. Statistical anomalies are not confirmed detections or probabilities of compromise. |
| 23 | Log Sources | Inventory/type/protocol/host/collector/connection/last received/rate/parsing/configuration, with real onboarding and diagnostics. |
| 24 | Detection Rules | Rule ID/name/type/severity/ATT&CK/state/triggers/counts and measurable false-positive rate; editor/validation, historical testing, supported simulation, version history, enable/disable and execution health. |
| 25 | Anomaly Detectors | Deterministic statistical detector name/method/source/features/learning period/state/last evaluation/anomaly count/threshold; preserve the AI-free product policy. |
| 26 | Baselines | Entity/type/historical/current behavior/deviation/confidence/update time for supported network/user/authentication/DNS/host/resource families, with actual retained samples and readiness. |
| 27 | Saved Searches | Name/query/owner/created/last execution/duration/description/tags; edit, duplicate/share and scheduling only where implemented. |
| 28 | Collection Health | Actual pipeline Source → Collector → Buffer → Parser → Processing → Storage → Query; active/offline collectors, rate/received/dropped/buffer/queue/latency/parsing/retry/backpressure/last success. Locate missing evidence and failure at its actual stage. |
| 29 | Collectors & Integrations | Installed/available integrations, versions/health/heartbeat/hosts/sources/ingestion/configuration; organize OS/network/firewall/application/database/cloud/security integrations without claiming catalogue presence is commissioned coverage. |
| 30 | Splunk Forwarder | Forwarder host/version/connection/heartbeat/events/throughput/configuration/failures/last event. Distinguish Universal Forwarder, Atlas receiving endpoint and data received by Atlas; do not imply Splunk indexing. |
| 31 | Monitoring Templates | Library/category/platform/metrics/required collectors/version/assigned hosts/configuration, with governed application to eligible assets. |
| 32 | Event Quarantine | Counts/reason/source/time/type/parser/validation/duration; authorized inspect/reprocess/release/discard/evidence export, each auditable and preserving originals. Unsupported recovery must not report success. |
| 33 | Service Overview | Service health/availability/latency/errors/dependencies/problems; overview, actual availability timeline and provenance-backed dependency graph. |
| 34 | Services | Name/type/host/port/protocol/state/availability/latency/check clock/owner; detail health and dependencies from actual contracts. |
| 35 | Topology | Interactive server/network/application/service/interface/dependency graph; health/connections/traffic where available, metadata and critical paths; zoom/pan/filter/select. Distinguish observed, configured and inferred relationships. |
| 36 | Runbooks | Name/category/trigger/owner/version/modified/incidents, readable procedural detail and actual execution tracking/approvals. |
| 37 | Problems & Known Errors | ID/title/severity/services/incidents/root cause/workaround/owner/state/update time; preserve hypothesis, confirmation and reviewed workaround distinctions. |
| 38 | Evidence Reports | Actual reports/investigations/sources/author/time/classification/integrity; structured generation from authorized retained evidence. |
| 39 | Audit Trail | Timestamp/actor/action/resource/operation/result/source IP/request ID/evidence/integrity verification; filtering and detail, with genuine tamper-evidence boundaries. |
| 40 | Classification Policies | Policy/classification/scope/retention/access/resource assignments/state, aligned with actual event-classification policy contracts. |
| 41 | Evidence Retention | Policy/category/period/location/expiry/legal hold/integrity/state; governed destructive operations and deletion evidence. |
| 42 | Workspace Lifecycle | Workspace inventory/owner/state/created/activity/assets/retention/lifecycle policy; preserve existing lifecycle/recovery authorization and consequences. |
| 43 | Local Platform | Atlas's own API/database/storage/worker/scheduler/query/ingestion/collector/job health, CPU/RAM/disk/connections/query latency/storage/queues/failures/API response/uptime, diagnostics/errors/resource charts and supported diagnostic actions. Empty API responses never establish healthy components. |

## Flagship log explorer requirements

- Actual total events, EPS, indexed events, ingestion rate, parsing failures,
  active sources, drops and query duration; no guessed counters or freshness.
- Large interactive event-volume histogram with actual volume/spikes/time and
  supported severity breakdown. Brushing/clicked intervals update the search
  bounds and results without silently changing query semantics.
- Full-width query editor exposing the backend's real language, validation,
  execution/history/saved searches and supported syntax/field suggestions.
  Do not invent SPL compatibility or expose unrestricted store queries.
- Add/remove applicable time/severity/host/source-IP/destination-IP/user/app/
  service/source/type/dataset/environment/collector filters without losing the
  applied context or authorization/receipt/cursor fences.
- Dense timestamp/severity/host/source/application/type/message/source-IP/
  destination-IP table with supported column customization/sort/resize,
  extraction/expansion/copy/include/exclude/pivots/export and server pagination
  or virtualization. Preserve query, interval and cutoff across pages.
- Right-side event inspector: raw/original/parsed/normalized/ECS fields where
  available, identities/clocks, host/source/collector and parsing metadata,
  structured/JSON views and field copy. Protected original access remains a
  separately authorized/audited operation with appropriate integrity evidence.
- Field explorer: actual fields, occurrence/unique/top-value/type evidence and
  value-to-search pivots; no frontend sample statistic presented as a total.
- Analytics by severity/host/application/source/type/collector, event frequency,
  parsing and ingestion anomalies. Separate query-result scope from pipeline
  health and source configuration.
- Source health: source/type/host/collector/last-event/EPS/ingestion/parsing/
  drops/connection and silent-source diagnostics.
- Working pivots to alerts/incidents/assets/network events and related host,
  user or IP searches; preserve meaningful time/scope, saved queries and
  governed evidence export.

## Shared components and cross-module interaction

Build/reuse typed primitives where useful: `StatCard`, `TimeSeriesChart`,
`BarChart`, `DonutChart`, `Histogram`, `DataTable`, `FilterBar`, `QueryEditor`,
`LogStream`, `EventInspector`, `MetricSelector`, `HostSelector`, `StatusBadge`,
`SeverityBadge`, `Panel`, `SlideOver`, `Timeline`, `TopologyGraph`, `EmptyState`,
`LoadingSkeleton` and `ErrorState`. Share tokens/interaction contracts, not one
universal page template. Reuse one API client and approved chart/graph tooling.

Time controls, where meaningful: 15m, 1h, 6h, 24h, 7d, 30d, custom and live.
Respect each backend's actual range/query limits; never silently coerce an
unsupported window. Applicable filters: workspace/site/host/environment/
severity/source/collector. Preserve selected actor/scope/time across legitimate
pivots and discard superseded or no-longer-authorized evidence.

Every meaningful chart/KPI/table drill-down must work: CPU to ranked hosts,
critical alerts to the filtered queue, a source to source health, suspicious IP
to network investigation and offline collector to diagnostics. Do not make
nonfunctional elements look interactive. Charts require titles, axes, units,
legends, tooltips, clock/range, responsive sizing and honest empty/error states.

## Data integrity, security and acceptance

Never fabricate CPU/RAM/disk/traffic/EPS/counts, agent/collector/service health,
availability or detections. Distinguish **zero, unknown, not collected, not
configured, stale, degraded, offline and failed**. Missing data must explain
the actual missing source/collector and offer only supported configuration or
diagnostic actions. Fixture data stays labelled and isolated from production.

Use actual APIs/collectors, strict typed/bounded requests and current backend
authentication/RBAC/workspace/site/audience enforcement, version fences, audit,
idempotency and response confirmation. Preserve ingestion and query capabilities.
Do not rewrite working backend systems, replace real integrations with demos,
add overlapping dependencies or introduce fake success/partial-result claims.
Keep the product AI-free: explicit rules, statistics, thresholds, graphs and
state machines, including detector/baseline work.

Each module needs its own purpose/title, contextual metrics/charts/tables,
applicable search/filters, actual drill-down/detail, loading/empty/error/degraded
states, real data and enforced permissions. Do not add a chart simply to fill
space when its telemetry is absent. A sidebar link or compiling stub is not a
completed dashboard.

## Execution phases after the migration

| Phase | Scope |
| --- | --- |
| 1 | Repository/API/route/component/telemetry audit and required reports; STOP for explicit “Proceed to Phase 2” |
| 2 | Shared design tokens, typography, navigation and reusable primitives; approved tooling/library decisions; Svelte/runes/build gates |
| 3 | Core NOC: Command Center, Infrastructure Metrics, Asset Inventory, Flow Analytics, Network Security, Service Overview and Topology; 2–3 modules per batch |
| 4 | SIEM/observability: flagship Explorer, separate Log Intelligence Dashboard, Metric Explorer, Sources, Collection Health, Collectors, Rules, Anomalies, Baselines and Quarantine; include remaining category modules in the route inventory/batches |
| 5 | SOC: Alerts, Incidents, Investigations, Response, Paging/On-call and Shift Handover; preserve maintenance and paging-route parity |
| 6 | Governance/platform and all remaining modules from the audited inventory |
| 7 | Every route/dashboard/filter/chart/table/drill-down/action, responsive/keyboard/accessibility, load/error/degraded/empty/partial data, API failures, workspace isolation and authorization; TypeScript, Svelte checks, applicable lint/tests and production build |

Do not mark a module complete until purpose-built workflow, real data,
meaningful visuals, tables, filters, drill-downs, honest error states,
authorization and applicable validation all hold. Record genuine installed
acceptance separately from unit/component/browser fixtures. The goal is one
operational NOC/SOC environment with distinct task-specific workspaces and a
consistent identity, with functionality and data integrity preceding decoration.
