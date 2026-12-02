# AETHER ATLAS page specifications

**Status:** route-level specification and implementation map; populated-data acceptance remains open.  
**Route source:** [frontend/src-svelte/routes.ts](../frontend/src-svelte/routes.ts:1-48)

The primary-interface column describes the target information architecture; it does not assert that every listed feature is implemented. Each route must keep a distinct operational purpose. The table below records the primary information architecture and evidence boundary for the current 43 route IDs. A shared component is acceptable when the workflow remains distinct and the route-specific fields/actions are explicit.

| Route | Primary interface | Evidence boundary / next acceptance |
| --- | --- | --- |
| `overview` | Command attention queue, response deadlines, collection gaps and recent activity | Snapshot and command-center projections; verify populated operator review |
| `dashboards` | Searchable directory of built-in operational destinations and governed saved definitions; purpose categories, browser-local favorites/recent | `DashboardsWorkspace.svelte`; bounded current dashboard inventory and current server capability registry |
| `custom_dashboards` | Saved-definition inventory, sharing/owner/revision/state, authorized preview and management, immutable history | `DashboardsWorkspace.svelte`, `DashboardEditor.svelte`, `DashboardPreview.svelte`; versioned shared-view dashboard endpoints |
| `wallboard` | High-density attention, incident, collection and service display | Command-center projection; verify fullscreen/readability |
| `alerts` | Triage table, filters, ownership, acknowledgement and bulk outcomes | Alerts/bulk-triage with version/idempotency fences |
| `incidents` | Incident queue, timeline, ownership, SLA and closure evidence | Incident coordination/outcome handlers |
| `investigation` | Selected record, related entities, evidence and notes | Authorized investigation/detail endpoints |
| `response_dashboard` | Open work, SLA, paging delivery and escalation summary | Alerts/incidents/notifications reads |
| `notifications` | Paging outbox delivery, retries and receipts | Notification and paging-evidence handlers |
| `oncall_schedules` | Current duty, upcoming coverage and gaps | Calendar/membership reads; verify timezone/DST cases |
| `handovers` | Open work, pending tasks, notes and acknowledgement | Handover packet/change handlers |
| `maintenance` | Maintenance windows, scope, status and impact | Versioned maintenance approvals and audit |
| `notification_routes` | Destinations, severity routing and escalation chain | Authorized route configuration and delivery tests |
| `assets` | CMDB table, filters, column policy and detail drawer | Assets, coverage, history and service relations |
| `infrastructure` | Host selection and CPU/memory/storage/network time series | VictoriaMetrics-backed telemetry; missing/stale remains unknown |
| `inventory_candidates` | Discovery review queue with approve/reject/merge where supported | Bounded discovery candidates and authorized actions |
| `flows` | Traffic totals, top talkers, protocol distribution and flow table | Bounded flow evidence; no traffic inference from empty results |
| `network` | Sensor health, detections and suspicious relationship context | Zeek/Suricata source and finding contracts |
| `metrics` | Query builder, label filters, range and visualization | VictoriaMetrics query contract and explicit status/freshness |
| `logs` | Query editor, histogram, event table, fields and inspector | Existing bounded log search/cursor/original contracts |
| `log_dashboard` | Event volume, severity/source rankings and ingestion health | Log analytics endpoints; no raw JSON as primary view |
| `anomalies` | Deterministic anomaly queue, confidence/evidence and disposition | Anomaly list/history/validation contracts |
| `sources` | Source inventory, freshness, error and ingestion state | Log source reads; transport health separate from ingestion |
| `detection_rules` | Versioned rule library, validation and history | Rule configuration/action handlers |
| `anomaly_detectors` | Detector inventory, scope, evaluation history and findings | Detector configuration and history contracts |
| `baselines` | Baseline reference period, current value and deviation | Baseline records/evaluation history |
| `saved_searches` | Query library, ownership, visibility and execution metadata | Saved-search endpoints |
| `collection_dashboard` | Heartbeats, freshness, latency, failed sources and missing data | Collector/log health; transport, collection and ingestion distinct |
| `connectors` | Integration directory, config metadata, health and diagnostics | Connector inventory/config/diagnostic endpoints; secrets hidden |
| `forwarders` | Splunk forwarder host/version/last event and source health | Forwarder contract; independent from Sentinel records |
| `monitoring_templates` | Template library, platform, metrics, thresholds and version | Template reads/mutations and qualification state |
| `quarantine` | Quarantined event reason, retention and release/reprocess state | Supported inspection/release actions only |
| `service_dashboard` | Service health, availability, criticality and dependencies | Service catalogue and measured availability |
| `services` | Service inventory/detail, components, ownership and history | Service component/catalog history endpoints |
| `topology` | Interactive observed graph, filters, node/link detail and provenance | `/topology/graph` fixed generation/cursor contract; implemented in `TopologyGraph.svelte` |
| `runbooks` | Runbook library, preconditions, versions and guidance | Documentation unless execution is explicitly supported |
| `problems` | Problem/known-error records, workarounds and related incidents | Problem investigation/link endpoints |
| `reports` | Evidence/report inventory, verification and retention | Report handlers; preserve evidence scope |
| `audit` | Actor/action/entity timeline and verification metadata | Append-only audit read; no UI bypass |
| `policies` | Classification versions, preview/approval/activation history | Policy handlers with distinct approver |
| `retention` | Retention matrix, legal holds and deletion ledger | Evidence retention/checkpoint actions |
| `lifecycle` | Workspace state, provisioning, suspension and recovery history | Lifecycle transitions and audit |
| `platform` | Backend/database/metric/log/storage/worker diagnostics | Diagnostics endpoints with secret redaction |

## Topology specification

The topology page uses the existing `GET /api/v1/workspaces/{ws}/topology/graph` contract. The server caps a page at 100 links and a current graph at 1,000 links, signs cursors, fixes an evaluation clock, rechecks current authority and returns explicit limitations ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:331-433); [api/openapi.json](../api/openapi.json:34744-34835)). The UI consumes all bounded pages, renders only returned nodes/links, supports site/relationship/freshness filters, and shows revision, timestamps, expiry, evidence references and unresolved-node limitations.

## Completion rule

A route is complete only after its handler/schema/authorization are inspected, its actual data path is exercised, loading/error/empty states are reviewed, actions preserve version/audit boundaries, and the appropriate frontend/backend/browser checks pass. Route registration alone is insufficient.

## Verified Phase 1 increment

| Route/component | Actual changed behavior and data | Verification | Still open |
| --- | --- | --- | --- |
| `alerts` / AlertQueue and InvestigationDrawer | Runes selection/review; exact existing bulk and individual versions/CSRF/retry identity; stale/foreign context remains blocked | Fixture bulk conflicts, lost replies, individual exact replay, read-only controls, stale version, foreign response and focus restoration | Full queue paging/filter/column and populated operator acceptance |
| `assets` / AssetWorkspace | Reactive loaded-page search; authorized service relationships in pages of 50; real `service_name`, scope/qualification/observation fields; abort/identity guards | Unit malformed/foreign/duplicate/bounds cases, browser search/paging/retry/late-selection cases and four desktop sizes | Inventory server paging, column/saved-view policy, history and representative installed sources |
| `incidents` / IncidentWorkspace | Actual major command, communications lead, workstreams and audience-filtered coordination `items`; pages of 200 using `before_version`; changed history revisions require resynchronization | Unit identity/revision/cursor checks; browser command/history/late-selection/resynchronization and four desktop sizes | Complete incident timeline, SLA/outcome/actions, evidence and installed operator acceptance |
| Remaining active components | All use runes; immutable returned datasets, reactive form drafts and independent applied filters; existing routes/contracts retained | Compiler gate plus the complete 114-case production-preview Chromium suite | Per-route feature, real-data, accessibility, performance and release acceptance |

The backend handlers remain authoritative for workspace/site/audience authorization. This increment adds no backend endpoint, schema or production operation. The full 43-route definition of done remains active.

## Phase 2 shared route frame — 2 December 2026

All 43 destinations now share the extracted runes navigation and toolbar, actual workspace/group/page breadcrumb, 24px title, description and existing refresh action. The navigation/browser test selects every canonical ID and the forwarder alias, preserving exactly one route button and active selection per destination. This establishes shell dispatch, not complete route functionality.

Covered interactions: expanded/rail modes, collapsible groups, validated per-user preferences and storage failure recovery, keyboard tooltips, bounded page finder, actual workspace/session/environment context, snapshot/outbox provenance, theme/clock, native mobile dialog/focus restoration and reduced motion. Eight dark/light desktop captures plus 390×844 mobile and finder were reviewed. Existing queue/detail/maintenance/duty/log regressions still pass in the 129-case suite. [Shell evidence](../artifacts/verification/svelte-shell-20261202/summary.json).

Next route batch is Command Center and Operations Wallboard. Inspect the actual nested `groups` and bounded `estate` command-center projection; the existing flat snapshot and wallboard field assumptions do not satisfy the target operational model. Keep aggregate unavailability separate from valid attention totals, and preserve backend-defined scope/health/coverage provenance.

## Phase 3 batch A — Command Center and Operations Wallboard

| Field | Implemented behavior and evidence boundary |
| --- | --- |
| Routes / purpose | `overview`: scoped attention and estate review. `wallboard`: compact operational display with actual fullscreen/scale. |
| Components | CommandWorkspace, strict command-center parser, existing StatusNotice/ReadState/NativeIcon and owning record drawer. App retains session/workspace remount fences. |
| Data source | Existing Go `/command-center`, fixed server-ranked groups and bounded estate aggregate. No backend/dependency/schema change. |
| Attention | Exact critical/firing/incident/collector totals, selectable twelve-group sample, response ownership/deadlines, paging ambiguity/failure, major incidents and recent alert/incident update context. Groups overlap and are not summed. |
| Estate | Backend-assessed health, raw observed state/freshness, periodic coverage, collector buckets, service context and up to six asset/service metadata summaries. Aggregate overflow remains unavailable without erasing valid attention. |
| Controls | Explicit manual/30/60/120 polling with offline/hidden/error pause and cleanup; real fullscreen and standard/large scale; existing owning queues/detail reads. Viewer receives no mutation controls. |
| Verification | 68 unit cases, 146 full Chromium cases,8 additional visual cases, zero frontend skips/flakes/diagnostics; populated top/estate/table views at all four desktop sizes, mobile dark/light and fullscreen reviewed. |
| Remaining limits | Current Go package-test compilation is blocked by concurrent collector changes. No installed identity/stores, live stream, measured host-performance/service-availability integration or full-product qualification is claimed. |

[Plan](plans/AETHER-ATLAS-PHASE3-COMMAND.md), [source identities and results](../artifacts/verification/command-workspaces-20261202/summary.json). Next is Dashboard Directory and Saved Dashboards against the actual dashboard/shared-view/capability/version contracts, followed by the remaining Phase 3 routes and later phases.

## Phase 3 batch B — Dashboard Directory and Saved Dashboards

| Field | Implemented behavior and evidence boundary |
| --- | --- |
| Routes / purpose | `dashboards` discovers built-in operational views and real saved definitions; `custom_dashboards` manages retained definitions and exact revisions. |
| Components | `DashboardsWorkspace.svelte` with purpose/category search, ownership/sharing, browser-local favorite/recent filters, saved inventory, details/history, plus separate editor and data preview components. |
| Data source | Existing `GET /dashboards`, `GET /dashboard-widgets`, current definition reads, audited `/apply`, revision-bound `/data`, history, create/PATCH, retire and restore routes over retained shared-view storage. No API or storage changes. |
| Integrity and controls | Strict capability/list/definition/data parsers; current workspace/site/role/CSRF/server flags and version checks; exact read-back before success; no automatic replay on ambiguous writes; rename preserves definition/scope; duplicate gets a new identity; retired records do not open. Widget reads preserve true zero and explicit errors, cap lists at eight, and never imply health from empty results. |
| History and browser state | Twenty-revision server pages remain read-only. Local preferences persist only bounded route/dashboard identities and browser clocks under actor/workspace keys; corrupt or blocked storage is surfaced without blocking the directory. |
| Verification | 79 frontend unit cases, zero Svelte diagnostics, production build and 31 focused production-preview Chromium cases pass with zero skips/failures. Covered actual request headers/paths through fixtures, permission refusal, conflicts/lost/malformed replies, workspace/site isolation, URL reload, polling cleanup, keyboard/mobile/light/dark and four desktop sizes. Captures are retained under `artifacts/verification/saved-dashboards-20261202/`. |
| Remaining limits | The focused Go dashboard contract did not execute because package compilation stopped in concurrent `sentinel_live_test.go:359` on undefined `sentinelVMWriteBoundary`. No installed PostgreSQL/RLS/persistence or production qualification is claimed. |

[Batch plan](plans/AETHER-ATLAS-PHASE3-DASHBOARDS.md), [verification details](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-dashboard-directory-and-saved-dashboards), [captured test evidence](../artifacts/verification/saved-dashboards-20261202/).
