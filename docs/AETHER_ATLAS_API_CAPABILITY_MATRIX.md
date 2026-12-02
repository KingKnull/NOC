# AETHER ATLAS API capability matrix

**Source of truth:** `api/openapi.json` and the registered Go handlers. The OpenAPI document currently contains 249 paths. This matrix records the console-facing families discovered in Phase 0 and their current implementation status.

| API family | Representative paths | Frontend consumer | Status / evidence |
| --- | --- | --- | --- |
| Session | `/api/v1/auth/config`, `/api/v1/me`, `/auth/login`, `/auth/logout` | `App.svelte`, `api.ts` | Implemented local/OIDC bootstrap; session expiry event in `api.ts:22-27` |
| Workspace snapshot | `/api/v1/workspaces/{ws}/snapshot` | `App.svelte` | Implemented scoped read; unknown/error states preserved |
| Command center | `/command-center`, `/dashboard-widgets` | `CommandWorkspace.svelte`; dashboard capabilities remain separate | Nested attention/estate contract integrated and fixture-verified for overview/wallboard; installed acceptance open |
| Dashboards/views | `GET /dashboards`, `GET /dashboard-widgets`, `/dashboards/{id}` and audited apply/history/data/lifecycle paths; legacy `/shared-views` remains separate | `DashboardsWorkspace.svelte`, `dashboards.ts`, `DashboardEditor.svelte`, `DashboardPreview.svelte` | Governed v2 dashboard definitions use retained shared-view storage; bounded list/capabilities, site-restricted revision data, audited apply, strict write read-back and immutable twenty-revision pages are fixture/browser verified. Go package test currently fails to compile on a concurrent Sentinel test symbol; installed PostgreSQL/RLS qualification remains open. |
| Alerts | `/alerts`, `/alerts/bulk-triage`, response/network context | `AlertQueue.svelte`, drawer | Implemented bounded triage flow; backend authorization remains authoritative |
| Incidents | `/incidents`, coordination, links, outcomes | `IncidentWorkspace.svelte`, drawer | Implemented scoped workflow; closure acceptance open |
| Response/paging | `/notifications`, paging evidence, on-call/calendar | `DutyWorkspace.svelte`, `PagingEvidence.svelte` | Implemented scoped reads/actions; gateway delivery qualification open |
| Assets/services | assets, coverage/history, services/components/catalog history | `AssetWorkspace.svelte`, `OperationsWorkspace.svelte` | Implemented records/detail reads; full CMDB column/saved-view work open |
| Telemetry/metrics | connector telemetry and condition/backtest routes | `P0Workspaces.svelte` | Source-backed bounded read; charting and populated acceptance open |
| Flows | `/flows`, connector/flow evidence paths | `P0Workspaces.svelte` | Source-backed bounded evidence; richer visualizations open |
| Network sources | `/network/sources/{id}`, finding actions | `P0Workspaces.svelte` | Source-backed sensor read; detection/observation distinction preserved |
| Logs | `/logs/search`, tail, events/detail/original, analytics, catalogue, evidence | `LogExplorer.svelte`, `LogIntelligence.svelte` | Existing bounded cursor/search/detail path retained |
| Collectors | connector inventory/config/diagnostics/repair paths | `MaturityWorkspace.svelte`, P0 workspaces | Contract exists; secrets and repair approval require installed qualification |
| Topology | `/topology/graph`, links, profiles, batches, history | `TopologyGraph.svelte` | Graph parity implemented; server contract details below |
| Governance | reports, audit, retention, lifecycle, policy and problem paths | `MaturityWorkspace.svelte`, drawer | Read scaffolding exists; route-specific acceptance open |
| Live updates | `/api/v1/workspaces/{ws}/stream` | No persistent client yet | Backend route registered; reconnecting client is roadmap work |
| Health/metrics | `/health/live`, `/health/ready`, `/metrics` | Launcher/ops | Operational endpoints; frontend does not treat health as telemetry health |

## Topology contract details

`GET /api/v1/workspaces/{ws}/topology/graph` accepts only `site`, `relation_state`, `freshness`, `limit` and `cursor`; the server rejects unknown or repeated query keys ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:331-353)). The response includes fixed-generation metadata, bounded nodes/links, an opaque HMAC cursor and limitations ([api/openapi.json](../api/openapi.json:53696-53756)). Each subsequent page rechecks actor, workspace, membership sites, current topology revision and authority hash ([backend/internal/platform/topology_graph.go](../backend/internal/platform/topology_graph.go:185-220)).

`TopologyGraph.svelte` uses `limit=100`, follows at most ten returned cursors (the server's 1,000-link cap), merges immutable node/link records, and displays the server's revision/as-of/expiry/limitations. It never fabricates nodes, edge health or asset identity for unresolved nodes.

## Dashboard contract details

`backend/internal/platform/dashboards.go` exposes only registered widget kinds/sources and a 12-widget maximum. Dashboard definitions are strict version-2 shared-view values, not arbitrary SQL or scripts. The list is complete but bounded to 100 retained shared views; history is cursor-bounded to 20 records. `GET /dashboards/{id}/data` requires `If-Match` and rechecks the current definition and reader's authority; a saved site always narrows the data query to that site. `POST /dashboards/{id}/apply` is audited and returns the exact active revision. Mutations require current CSRF/If-Match/reason and rely on backend role/owner/site checks; there is no permanent-delete or cached mutation replay contract ([backend/internal/platform/dashboards.go](../backend/internal/platform/dashboards.go), [backend/internal/platform/shared_views.go](../backend/internal/platform/shared_views.go), [OpenAPI](../api/openapi.json:32213-33860)).

The active frontend validates capability metadata, exact list and definition shapes, current session/workspace/site authority, history order, and data-to-definition identity before rendering ([frontend/src-svelte/dashboards.ts](../frontend/src-svelte/dashboards.ts)). Browser preferences contain only bounded route/dashboard IDs and timestamps; they are scoped to actor and workspace. Focused browser fixture tests cover create/rename/duplicate/retire/restore, ambiguous writes, history, site restrictions, exact apply/data revisions, bounded polling and workspace reload. Fixture coverage does not prove database persistence or installed authorization.

## Contract alignment rules

Before adding a route field, inspect the Go handler, JSON tags, nullable behavior, authorization, workspace/site scope, OpenAPI schema and actual errors. Use explicit page types for stable contracts; keep `Entity` open only for genuinely heterogeneous legacy surfaces ([frontend/src-svelte/api.ts](../frontend/src-svelte/api.ts:1-5)).

Errors must remain safe and actionable: 401/403/404/409/422/429/503 distinctions belong to the backend, while the UI presents a bounded message and retry path without leaking SQL, secrets or cross-workspace details.

## Phase 1 contract corrections

| Contract | Actual shape and bounds | Current consumer |
| --- | --- | --- |
| `GET /assets/{id}/services?limit=50&cursor=…` | `as_of`, `items`, `next_cursor`, `scope_limited`, `definition`; each relationship includes `asset_id`, `service_id`, `service_name`, `component`, `scope_conflict`, `catalog_qualification_current`. Backend allows 1–100; this UI requests 50. Both parent authorities apply. | AssetWorkspace validates the requested asset/component identity, versions, list shape and page bound; it exposes returned continuation without accumulating an unlimited list. |
| `GET /incidents/{id}/coordination?before_version=…` | `incident_id`, `incident_version`, `major`, `workstreams`, audience-filtered `items`, `next_cursor`, `as_of`; up to 200 workstreams/history entries. Entries use `action`, `author`, `at` and `incident_version`. | IncidentWorkspace validates identity/current-or-newer revision, rejects malformed/foreign evidence, pages retained history and requires refresh if the incident revision changes while paging. |
| Existing bulk/individual response actions | Original CSRF, If-Match, stable retry identity and backend role/site/audience controls remain in force. | Runes queue/drawer browser fixtures exercise conflicts, unconfirmed outcomes, exact replay, foreign/stale context and late replies. They do not prove live identity/RLS or delivery. |

Authoritative sources: [serviceRelationships](../backend/internal/platform/service_context.go:421), [incidentCoordination](../backend/internal/platform/major_incidents.go:546), [frontend validation](../frontend/src-svelte/operational-details.ts:1). Existing OpenAPI paths are reused; no API contract or schema migration was introduced by the frontend increment.

## Phase 2 shell consumers — 2 December 2026

`ShellToolbar.svelte` consumes only the existing auth config, current user/membership and authorized workspace snapshot passed by App. `environmentState` reads explicit `development`/`training_data` booleans from `/api/v1/auth/config` (`server.go:160–161`). `snapshotCount` accepts only safe nonnegative integer counts from `/snapshot` (`server.go:766` onward), including zero. `notifications` is a scoped record total, not an unread count. The outbox action navigates to the existing `notifications` route; the finder searches static route metadata because no general cross-module record-search API exists in the inspected contract. No new request, mutation, endpoint or schema is introduced by shell extraction. Persistent SSE/WebSocket consumption remains open; manual snapshot status is explicit.

## Command Center / Wallboard contract integration

`GET /api/v1/workspaces/{ws}/command-center` accepts no query fields and authorizes backend read scope (`command_center.go:263`). It returns `workspace_id`, `workspace_state`, `as_of`, `site_scope`, twelve `groups`, `estate`, a 900-second recent-update window and measurement definitions. Each group has exact `total`, up to eight safe metadata `items`, `limit:8` and `more_available`; totals can exceed the loaded sample and overlap other groups. Records carry `kind`, identity/version and explicit observation provenance. Deadlines are evaluated against the returned server clock, not the browser clock.

`command_estate.go:117` bounds each estate family to 2,000 records and asset/service summaries to six. `status:unavailable` carries a reason and budget while the attention groups remain valid. Available health buckets must sum to asset total; collector buckets sum to collector total; periodic-check and type totals remain separate. Backend-qualified health does not establish ingestion, historical uptime or service availability. `parseCommandProjection` rejects foreign/malformed/expanded scope, incoherent counts, false continuation and oversized/duplicate metadata rather than showing zero/empty success.

The frontend performs manual reads or explicitly selected 30/60/120-second polling. It pauses hidden/offline, stops on error until manual retry, prevents overlapping subscriptions/reads and aborts superseded scopes. Metadata opens the exact existing owning detail; version/CSRF/permission controls remain in the backend and existing drawer. Estate summaries without versions navigate to inventory/services instead of inventing a mutation identity. No backend contract or migration changed. Selected backend tests remain unexecuted because current concurrent collector test compilation fails; source inspection and fixtures are not installed acceptance.
