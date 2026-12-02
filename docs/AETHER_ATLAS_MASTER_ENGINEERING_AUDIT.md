# AETHER ATLAS master engineering audit

**Audit date:** 2026-12-02  
**Scope:** current checkout, active Svelte console, Go HTTP surface, OpenAPI contract and migration inventory  
**Status:** Phase 0 source discovery recorded; Phase 1 source migration verified; full platform implementation remains in progress

This audit is based on the current source tree. A route registration, OpenAPI entry or historical report is treated as a capability reference only; an operational capability is counted as implemented only when its active frontend, backend contract, authorization and verification evidence agree.

## Architecture overview

AETHER ATLAS is one Go backend with a Svelte 5/TypeScript/Vite operator console. PostgreSQL holds operational state and authorization data, VictoriaMetrics stores time-series samples, VictoriaLogs stores the searchable log projection, and protected artifacts retain recovery/evidence material ([README.md](../README.md:44-62)). The product is explicitly AI-free and uses deterministic rules, thresholds, statistics and state machines ([README.md](../README.md:15-23)).

The backend server owns HTTP routing, authentication, telemetry/log dependencies and topology cursor state in one `platform.Server` ([backend/internal/platform/server.go](../backend/internal/platform/server.go:27-54)). Route registration is split across domain files and then mounted by `NewServer` ([backend/internal/platform/server.go](../backend/internal/platform/server.go:108-118)). This keeps the current storage and authorization architecture intact and avoids adding a competing store.

The Phase 1 continuation census has 43 active route definitions, 19 active Svelte components and 249 OpenAPI paths. The current migration directory contains 44 SQL files because a separate concurrent database task added migration 044; the earlier Phase 0 census had 43. The frontend migration did not add or modify a database migration. These are source-discovery counts, not capability or qualification claims; exact frontend identities are retained in the [verification evidence](../artifacts/verification/svelte-runes-20261202/source-identities.json).

## Frontend architecture

The served entry point is `frontend/src-svelte/main.ts`, with the application shell and authentication/session bootstrap in `frontend/src-svelte/App.svelte`. The shell reads `/api/v1/auth/config`, `/api/v1/me` and a workspace snapshot before rendering a route ([frontend/src-svelte/App.svelte](../frontend/src-svelte/App.svelte:1-119)). Route identity and navigation grouping are centralized in `frontend/src-svelte/routes.ts` ([frontend/src-svelte/routes.ts](../frontend/src-svelte/routes.ts:1-48)).

The active shell dispatches specialized components for alert, incident, asset, operations, logs, duty, change, detection and maturity workflows ([frontend/src-svelte/App.svelte](../frontend/src-svelte/App.svelte:168-181)). It also clears session state on a 401 event through the shared request helper ([frontend/src-svelte/api.ts](../frontend/src-svelte/api.ts:9-29)). Reads are scoped by workspace and use explicit loading, error and unknown-value states.

The current stylesheet imports the shared token and font files, but still defines many component dimensions and colors directly in one compact stylesheet ([frontend/src-svelte/app.css](../frontend/src-svelte/app.css:1-16)). The visual language is already dark, telemetry-oriented and responsive, but token activation and component primitives need consolidation before the full route set can be considered one design system.

## Backend architecture and boundaries

The API uses `http.ServeMux` patterns with domain registration for logs, discovery, SNMP, link claims, interface/VLAN entities, osquery, Zeek, topology and Sentinel ([backend/internal/platform/server.go](../backend/internal/platform/server.go:108-118)). Core workspace reads and mutation routes are registered in the same server, including snapshot, dashboards, command center, stream, audit, lifecycle, retention and operational resources ([backend/internal/platform/server.go](../backend/internal/platform/server.go:185-260)).

Authentication and authorization are backend concerns. The README records OIDC/local development separation, RBAC, workspace/site/audience authorization, versioned changes, approvals and audit requirements ([README.md](../README.md:141-150)); the threat model identifies the browser/API, identity, collector, database, worker, administrator and release trust boundaries ([docs/THREAT_MODEL.md](THREAT_MODEL.md:5-12)). The frontend must therefore never treat visibility or a successful render as permission to mutate.

## Route inventory

The active registry contains the following 43 route IDs in `frontend/src-svelte/routes.ts`:

| Group | Routes |
| --- | --- |
| Command | `overview`, `dashboards`, `custom_dashboards`, `wallboard` |
| Security operations | `alerts`, `incidents`, `investigation`, `response_dashboard`, `notifications`, `oncall_schedules`, `handovers`, `maintenance`, `notification_routes` |
| Infrastructure | `assets`, `infrastructure`, `inventory_candidates`, `flows`, `network` |
| Observability | `metrics`, `logs`, `log_dashboard`, `anomalies`, `sources`, `detection_rules`, `anomaly_detectors`, `baselines`, `saved_searches`, `collection_dashboard`, `connectors`, `forwarders`, `monitoring_templates`, `quarantine` |
| Service intelligence | `service_dashboard`, `services`, `topology` |
| Governance | `runbooks`, `problems`, `reports`, `audit`, `policies`, `retention`, `lifecycle`, `platform` |

Each route has a purpose and description in the registry ([frontend/src-svelte/routes.ts](../frontend/src-svelte/routes.ts:3-48)). Current rendering is intentionally grouped by supported workflow rather than by route count. `MaturityWorkspace.svelte` provides the shared source-backed read/write scaffolding for several governance and catalogue destinations; those pages still require independent workflow acceptance.

## API contract inventory

The repository OpenAPI document has 249 paths. The active Go server exposes the following relevant families:

| Capability | Contract/source evidence | Active console consumer |
| --- | --- | --- |
| Authentication and session | `/api/v1/auth/config`, `/api/v1/me`, local/OIDC login and logout ([server.go](../backend/internal/platform/server.go:160-184)) | `App.svelte`, `api.ts` |
| Workspace state | `/snapshot`, command center, dashboards and stream ([server.go](../backend/internal/platform/server.go:185-200,233-235)) | `App.svelte`, `MaturityWorkspace.svelte` |
| Alerts/incidents/response | queue, bulk triage, response context and coordination registrations ([server.go](../backend/internal/platform/server.go:201-243)) | `AlertQueue.svelte`, `IncidentWorkspace.svelte`, `OperationsWorkspace.svelte` |
| Logs | search, bounded tail, event detail/original, analytics, catalogue, evidence and investigations ([logs_api.go](../backend/internal/platform/logs_api.go:16-43)) | `LogExplorer.svelte`, `LogIntelligence.svelte` |
| Topology | graph, link detail, profiles, batches and history ([topology_profiles.go](../backend/internal/platform/topology_profiles.go:16-28)) | `TopologyGraph.svelte` |
| Metrics and flow evidence | telemetry, flow and network-source handlers in `P0Workspaces.svelte` and the matching OpenAPI paths | `P0Workspaces.svelte` |

The topology graph response is a bounded page with `generation_id`, revision, fixed `as_of`/expiry, nodes, links, cursor, total and limitations ([api/openapi.json](../api/openapi.json:53696-53756)). The handler validates exact query keys and limits, signs cursors, rechecks membership/current authority on every page, and returns only authorized reported relationships ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:331-433)).

## Database and storage boundaries

The source architecture keeps operational state in PostgreSQL, metrics in VictoriaMetrics, logs in VictoriaLogs plus a protected original journal, and evidence in protected artifacts ([README.md](../README.md:44-60)). Migration files are under `backend/db/migrations/`; the current migration count is 43. Topology retention is represented by typed batches, links and graph generations, and the graph handler reads a fixed generation rather than mutating history during refresh ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:384-423)).

No new storage dependency is required for the current parity correction. The graph is rendered in the browser from the existing API response; it does not invent relationships or persist UI state.

## Existing design system

The active stylesheet already supplies shared shell classes, dark/light surface variables, typography roles, loading/error/empty states, responsive breakpoints and operational severity colors ([frontend/src-svelte/app.css](../frontend/src-svelte/app.css:1-16)). `app.css` imports token and font resources ([frontend/src-svelte/app.css](../frontend/src-svelte/app.css:1-2)). The target palette, type scale and spacing rules are recorded separately in [AETHER_ATLAS_DESIGN_SYSTEM.md](AETHER_ATLAS_DESIGN_SYSTEM.md).

Current gaps are consistency and activation: individual components still carry local styles, the shell has no reusable icon/navigation primitive, and not every route has a distinct information architecture. The graph implementation added in this phase uses the same shell variables and semantic state colors without adding a charting or graph dependency.

## Missing frontend capabilities

- Topology previously rendered an asset-service table and did not consume the existing graph endpoint. This phase replaces it with `TopologyGraph.svelte`, including real pagination, site/state/freshness filters, zoom/pan, node/link selection, revision/expiry metadata and explicit limitations.
- Metric exploration and flow workspaces have source-backed reads but still need richer time-series and ranking visualizations where the backend provides points or aggregates.
- The live stream endpoint is registered (`server.go:233-235`), but the active console does not yet maintain a reconnecting stream client; snapshot refresh remains the authoritative fallback.
- Several catalogue/governance routes share `MaturityWorkspace.svelte` and need route-specific interactions, mutation authorization evidence and visual acceptance.
- High-volume tables need a documented pagination/virtualization strategy per route. Browser-only unlimited retrieval is not acceptable.

## Backend/frontend parity gaps

The principal confirmed gap was topology: `OperationsWorkspace.svelte` previously requested `asset_service_links`, while the backend's governed topology contract is `/topology/graph`. The new component reads only the governed graph contract and treats unresolved nodes as observation-derived opaque nodes, matching the OpenAPI description ([api/openapi.json](../api/openapi.json:53540-53695)).

Other parity work must be done per page by inspecting the handler, JSON tags, OpenAPI schema, authorization and errors before adding fields. The shared `Entity` type is intentionally open-ended for existing heterogeneous endpoints ([frontend/src-svelte/api.ts](../frontend/src-svelte/api.ts:1-5)); new page-specific response types should be introduced where a contract is stable enough to enforce.

## Security and authorization considerations

The graph UI does not provide mutation controls. It sends only bounded, whitelisted filters, follows signed cursors returned by the server, and displays unresolved nodes without attempting to resolve or open hidden assets. Backend authorization remains authoritative; graph page refreshes are reauthorized by `topologyGenerationCurrent` ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:185-220)).

Across the console, session expiry is handled centrally, workspace IDs are encoded in paths, and mutation components pass CSRF/version/idempotency metadata through `api.ts` ([frontend/src-svelte/api.ts](../frontend/src-svelte/api.ts:9-29)). Remaining security work is operational qualification of OIDC, real RLS, installed collector identities, evidence exports and production deployment; the repository threat model explicitly keeps those gates open ([docs/THREAT_MODEL.md](THREAT_MODEL.md:42-66)).

## Performance risks

- The graph response is capped at 1,000 links server-side and 100 links per page. `TopologyGraph.svelte` consumes at most ten sequential pages and keeps an immutable map of nodes/links, avoiding unlimited fetches.
- SVG is appropriate for the current bounded graph, but larger future limits require a measured rendering decision; do not add Cytoscape or a second graph library without a contract and bundle/performance review.
- `App.svelte` loads a workspace snapshot for every route. A live stream or cache must preserve snapshot scope and cursor semantics before replacing this behavior.
- Existing CSS is compact but broad, and the production bundle is already a meaningful artifact; verify visual breakpoints and bundle budgets as the route set grows.

## Testing gaps

The active frontend suite covers Svelte entrypoint/navigation contracts, P0 contract strings, workflow behavior and triage parsing. `svelte-check`, unit tests and Vite production build pass with Node 24 in this checkout. Browser visual acceptance, real identity/RLS, populated telemetry, topology pagination under mutation, stream reconnection and installed production qualification remain open. Go tests and vet could not run in this environment because `go` is not on `PATH`.

The topology regression now asserts that the operations workspace mounts the graph component and that the component uses `/topology/graph`, cursor pagination, relationship filters and limitations (`frontend/tests/svelte-console.test.mjs`). The backend's existing topology live tests cover authorization, paging and current-authority fences ([backend/internal/platform/topology_live_test.go](../backend/internal/platform/topology_live_test.go:140-250)).

## Implementation roadmap

1. **Phase 0 — discovery (complete):** preserve this audit, route/API inventory, design-system baseline and verification record.
2. **Phase 1 — Svelte migration:** continue controlled rune adoption in new/refactored components, retain legacy compatibility only where migration is not yet safe, and keep `svelte-check` at zero diagnostics.
3. **Phase 2 — design system:** move colors, spacing, focus, table and shell primitives into shared tokens/components; verify 1280, 1440, 1600 and 1920 widths.
4. **Phase 3–5 — operational workspaces:** finish route-specific directory, triage, inventory, metrics, flow, log, collector and quarantine interactions against their real handlers.
5. **Phase 6 — service intelligence:** extend the graph detail panel and history/compare workflows only where supported by the existing topology endpoints; retain provenance and authorization boundaries.
6. **Phase 7–8 — governance and cross-module workflows:** connect alert→incident→investigation→logs→asset→topology→metrics and evidence→audit using existing actions and audit records.
7. **Phase 9 — qualification:** run frontend/backend/integration/browser checks with declared prerequisites, then perform installed representative-data review. Update `task.md`, `docs/BUILD_STATUS.md` and `docs/PROJECT-STATUS.md` with actual scope and evidence.

The roadmap is intentionally staged. The current repository is not declared complete merely because all 43 route IDs exist.

## Phase 1 continuation — controlled Svelte migration

The complete retained directive is `audit ui ux` (34,787 characters; digest in the [evidence summary](../artifacts/verification/svelte-runes-20261202/summary.json)). It authorizes continued verified phases; the older queued transformation's audit-only pause does not govern this newer directive. Eighteen compatibility components were migrated in six batches of three; the existing runes-based topology component was preserved. The compiler-backed [inventory](../artifacts/verification/svelte-runes-20261202/component-inventory.json) confirms all 19 active components use runes with zero warnings. The normal check/build command now enforces that boundary ([gate](../frontend/scripts/check-svelte-runes.mjs:1), [manifest](../frontend/package.json:9)).

Source inspection found and corrected two additional contract defects. Asset relationships return `service_name`, scope/qualification flags, component observations and a UUID cursor; absent lists must not become empty dependencies ([Go handler](../backend/internal/platform/service_context.go:421), [validated contract](../frontend/src-svelte/operational-details.ts:27)). Incident coordination returns `major`, `workstreams`, `items`, `incident_version` and a `before_version` continuation, rather than the previous assumed `command`/`entries` fields ([Go handler](../backend/internal/platform/major_incidents.go:546), [validated contract](../frontend/src-svelte/operational-details.ts:48)). Both detail views now cancel superseded reads, preserve explicit errors and expose bounded paging.

A migration regression demonstrated why returned evidence and reviewed snapshots use immutable raw state: deep proxying detector settings broke the existing `structuredClone` validation before a mutation was sent ([review state](../frontend/src-svelte/AnomalyDetectors.svelte:15), [body validation](../frontend/src-svelte/logDetectors.ts:84)). The eight failing browser cases were retained, corrected and rerun; the final full suite passes 114 cases. Applied site filters deliberately capture a reviewed value independently of draft controls; they are not derived from unsubmitted edits.

The remaining findings stay open: the shell's page-title scale and full-height navigation need Phase 2 consolidation; its green control-plane marker is not ingestion evidence ([shell](../frontend/src-svelte/App.svelte:165)). Several operations/log overview reads still use permissive response fallbacks and need stricter page-specific validation and request cleanup ([operations](../frontend/src-svelte/OperationsWorkspace.svelte:29), [logs](../frontend/src-svelte/LogIntelligence.svelte:29)). Metric/flow/log visualizations, complete topology interaction/history/layout acceptance, live-stream resynchronization, high-volume table behavior and the populated 43-route workflows remain later-phase work. Passing migration fixtures does not close those requirements.

## Phase 2 source and verification continuation — 2 December 2026

The active console now has 24 runes components. `app.css:1–7` activates the canonical token/font foundation plus scoped theme/shell layers. `theme.css:1` defines the active type scale and readable semantic aliases; `shell.css:1` contains the 232/64/56 shell and independent scrolling. `SidebarNavigation.svelte:1` and `ShellToolbar.svelte:1` implement native navigation/dialogs, local SVG icons, bounded preferences/page search and actual workspace/session/environment context. `App.svelte` composes those controls and separates sign-out errors from data-read status. The Phase 0 observations about absent collapse/tooltips and a green connection marker are superseded for the shared shell. Route-specific completion remains open.

Verification: zero diagnostics/compiler warnings, 61 passing unit cases and 129 passing Chromium cases, zero skips/flakes. Eight dark/light desktop captures, mobile/finder and automated shell/dialog accessibility checks are covered. Initial accessible-name/hidden-content failures and the mobile visual overlap repair remain retained in [evidence](../artifacts/verification/svelte-shell-20261202/summary.json). No backend/dependency/schema/service change by this batch; unrelated ongoing database/collector work is excluded from the claim.

A source-proven Phase 3 gap remains: App's overview uses sparse snapshot fields, while OperationsWorkspace's wallboard assumes flat command-center counts/lists. `backend/internal/platform/command_center.go:263` actually returns nested `groups` with exact totals and up to eight metadata entries, plus `command_estate.go:117` bounded estate aggregates. The next batch must consume that contract and its explicit unavailable state instead of fabricating zero or health.

## Phase 3 command projection batch — 2 December 2026

The source-proven flat-shape gap is repaired for `overview` and `wallboard`. `frontend/src-svelte/CommandWorkspace.svelte:1` now renders the real `/command-center` response; `frontend/src-svelte/command-center.ts:36` validates workspace/site scope, projection clock, all twelve groups, exact totals and eight-record bounds, plus coherent estate health/coverage/collector/type counts or explicit aggregate unavailability. App mounts it for both routes; OperationsWorkspace no longer has the obsolete flat wallboard branch.

The interface separates assessed availability from raw observed state/freshness, periodic-check coverage, collector status and ingestion. It exposes server-ranked attention, acknowledgement deadlines, ownership, major incidents, paging failures, service context and bounded asset summaries. No uptime, host-performance point or measured service-availability value is invented. Explicit off/30/60/120 polling and actual browser fullscreen are implemented; shell snapshot status stays independent.

The active inventory is now 25 runes components. Zero diagnostics, 68 unit cases and146 Chromium cases pass with zero skips/flakes, plus eight focused viewport/estate capture cases. Desktop top/estate/asset views, mobile dark/light and real fullscreen were reviewed; covered automated WCAG2.2-tag checks pass. Selected Go command contracts did not execute: package compilation first failed on a concurrent missing `io` import, then on concurrent `aether_collectors_test.go:64` (`f.now`). Both attempts are retained; no collector file was edited by this task. [Actual evidence](../artifacts/verification/command-workspaces-20261202/summary.json). Overall backend/installed/production qualification remains open.

## Phase 3 dashboard-directory batch — 2 December 2026

The two dashboard destinations now have separate operational purposes. The directory merges six registered built-in destinations with the actual bounded saved-definition list and supports search, source-derived categories, ownership, favorites and recent entries. The management view exposes sharing scope, owner, state, current revision, authorized actions and read-only historical revisions. Favorites/recent persist only opaque route/dashboard IDs and timestamps in actor/workspace-scoped browser storage.

`frontend/src-svelte/dashboards.ts` validates exact definitions/capabilities, complete list bounds, widget source/kind/version, data/revision/site scope and history continuations. The editor limits authors to the backend registry and bounded 12 widgets. The preview renders only exact revision-bound backend counts and metadata; true zero remains zero and errors/empty lists remain distinct from healthy status. Writes require current session/workspace/site/server flags and reasons; the component relies on backend CSRF, If-Match, audit and authorization, checks current read-back before success, and does not replay ambiguous writes. `backend/internal/platform/dashboards.go` and `shared_views.go` confirm no new backend surface was required.

Node24 `svelte-check` reports zero errors/warnings; 79 unit cases, production build and31 focused Chromium cases pass with zero skips/failures. Captures cover the directory, current data/management view and mobile light mode at the four requested desktop sizes plus keyboard/focus and accessibility assertions. The initial compiler-discovered History API shadow was corrected and all final browser/build results are after that fix. The selected Go dashboard contract command could not execute: package compilation stopped at the concurrent `sentinel_live_test.go:359` undefined `sentinelVMWriteBoundary` reference. [Evidence](../artifacts/verification/saved-dashboards-20261202/). Installed identity/RLS/persistence and production qualification remain unproven. Next: make alert triage use the backend's bounded cursor/sort/filter contract, then deepen incident and responder workflows.
