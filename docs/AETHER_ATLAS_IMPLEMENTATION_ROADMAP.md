# AETHER ATLAS implementation roadmap

**Status:** active, staged execution  
**Authority:** master engineering directive, current source audit and `task.md`

The repository is an existing operational platform. Work proceeds in bounded batches with source inspection, contract alignment, implementation, verification and documentation after each batch.

## Phase 0 — discovery

**State:** implemented for the current checkout.  
**Evidence:** [master audit](AETHER_ATLAS_MASTER_ENGINEERING_AUDIT.md), [page specifications](AETHER_ATLAS_PAGE_SPECIFICATIONS.md), [API matrix](AETHER_ATLAS_API_CAPABILITY_MATRIX.md), route/API/migration counts and active entrypoint inspection.

## Phase 1 — controlled Svelte 5 migration

**State:** source migration IMPLEMENTED; declared frontend/compiler/unit/build/fixture-browser verification PASSED. All 19 active components use runes; 18 were migrated in the six batches below. This closes the syntax/reactivity batch, not the complete 43-route feature or installed acceptance scope. Evidence: [verification report](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-1-verification).

1. Keep `svelte-check` in the normal frontend verification command.
2. Refactor active components in small batches to runes (`$state`, `$derived`, `$effect`, `$props`) while preserving the existing compatibility components.
3. Add regression coverage for route dispatch, session expiry, bounded reads and mutation outcomes.
4. Require zero diagnostics, frontend tests and production build after every batch.

### Current controlled batches — 2 December 2026

- Batch 1: migrate AlertQueue, AssetWorkspace and IncidentWorkspace to runes. Correct the source-proven relationship/coordination response mismatches, reject malformed or foreign-parent evidence, cancel superseded requests and expose existing bounded history cursors. Acceptance: retry identity remains unchanged; filters/selection remain reactive; current and retained evidence stays distinct; zero Svelte diagnostics; unit/build/browser verification and the four specified viewport sizes.
- Batch 2: migrate App, InvestigationDrawer and HandoverPacket. Preserve login/deep links, workspace/session boundaries, version/CSRF/idempotency controls, dialog focus and frozen-packet category paging. Run the complete production-preview Chromium suite after this batch; keep installed identity/store/production qualification separate.
- Batch 3: migrate LogExplorer, LogEventDetail and LogIntelligence. Preserve applied query/cutoff/cursors, guarded rolling refresh, masked event/original separation, digest checks and dialog cleanup. Use immutable state for returned telemetry and a native effect for refresh scheduling.
- Batch 4: migrate AnomalyDetectors, DetectionRules and P0Workspaces. Preserve current configuration/version review, role refusal, bounded telemetry queries and the existing rule/detector/flow regressions.
- Batch 5: migrate DutyWorkspace, ChangeWorkspace and MaintenanceAssetPicker. Preserve exact proposal/approval/cancellation identities, frozen-versus-current evidence, UTC calendars, site-bounded asset lookup and late-response guards.
- Batch 6: migrate PagingEvidence, OperationsWorkspace and MaturityWorkspace. Preserve separate delivery/engagement history, route-driven reads, opaque cursors and distinct report/retention responses. Finish with a compiler-backed inventory of every active Svelte component, zero diagnostics, unit/build/browser checks and a visual review. Route completeness and installed/production qualification remain later gates.
- Design direction for these batches: dense operational queues and adjacent evidence panels for NOC responders; calm dark surfaces and existing Inter/mono typography; restrained semantic accents; state changes communicated without decorative motion. Preserve the current visual system while making the selected record, evidence revision and uncertainty explicit. Shell typography, sidebar containment/collapse and live-status corrections remain Phase 2 work.
- No backend, dependency, schema, storage or operating-service change is planned for these two migration batches. Inspect the actual Go response contracts and preserve the current authorization boundaries.

## Phase 2 — design system and shell

**State:** IMPLEMENTED for the global token/shell batch; frontend/compiler/unit/build/fixture-browser/visual verification PASSED. Twenty-four active runes components, zero diagnostics, 61 unit cases and 129 Chromium cases pass with zero skips/flakes. Canonical tokens/fonts, 24px titles, 232/64/56 geometry, independent scrolling, native navigation/finder dialogs, themes and truthful manual snapshot semantics are active. [Plan](plans/AETHER-ATLAS-PHASE2-SHELL.md), [evidence](../artifacts/verification/svelte-shell-20261202/summary.json). Installed/full-route/production qualification remains open.

1. Map the currently imported tokens/fonts to semantic variables in `app.css`.
2. Extract reusable shell, notice, table, filter, detail and empty/loading primitives.
3. Add sidebar collapse/tooltips and consistent breadcrumb/live status behavior without changing route IDs.
4. Review keyboard/focus, reduced motion and four desktop viewport matrices.

## Phase 3 — workspace and operations

**State:** IN_PROGRESS. Batch A Command Center/Operations Wallboard nested groups/estate integration and Batch B Dashboard Directory/Saved Dashboards are IMPLEMENTED for their declared frontend scopes. Batch A frontend/browser/visual verification passes (25 runes components, 68 unit cases, 146 Chromium cases and 8 extra captures); its selected Go command contracts were blocked by concurrent collector test compilation. Batch B has zero Svelte diagnostics, 79 unit cases, production build and31 focused Chromium cases passing with zero skips/failures; its selected Go dashboard test is blocked before execution by a concurrent `sentinel_live_test.go:359` undefined test symbol. Both qualification scopes remain UNQUALIFIED for installed identity/stores and production. [Command plan/evidence](plans/AETHER-ATLAS-PHASE3-COMMAND.md), [dashboard plan/evidence](plans/AETHER-ATLAS-PHASE3-DASHBOARDS.md) and [dashboard captures](../artifacts/verification/saved-dashboards-20261202/). Next: server-page/filter/sort alert triage, then incident, investigation, response, paging, on-call, handover and maintenance depth. Preserve versions, CSRF, stable retry identities, audit and approval requirements.

## Phase 4 — infrastructure

Finish asset inventory columns/saved views/detail history, infrastructure metric visualizations and discovery review actions. Use server-side bounds and distinguish unavailable/stale telemetry from zero.

## Phase 5 — observability

Finish flow rankings/charts, network security source/finding context, metric explorer visualizations, log dashboard, anomalies, sources, rule/detector/baseline management, saved searches, collection health, integrations, forwarders, templates and quarantine. Preserve current log cursor paging and original-evidence controls.

## Phase 6 — service intelligence

**Topology parity batch:** complete. `TopologyGraph.svelte` now consumes `/topology/graph` with bounded pagination and evidence details. Next work is history/compare and richer detail only where supported by the existing topology contracts. Do not add a graph dependency without a measured need and approval.

## Phase 7 — governance

Give runbooks, problems, reports, audit, policies, retention, lifecycle and platform diagnostics distinct information architectures. Treat documentation-only runbooks as guidance until an execution endpoint exists. Keep secrets and restricted evidence out of the UI.

## Phase 8 — cross-module workflows

Connect alert→incident→investigation→logs→asset→topology→metrics and evidence→audit using existing routes. Each link must preserve workspace/site/audience authorization and an explicit unavailable/ambiguous state.

## Phase 9 — verification and qualification

Run frontend check/test/build, Go test/vet/race where relevant, integration/schema checks and browser tests with their documented prerequisites. Review actual routes at 1280×800, 1440×900, 1600×1000 and 1920×1080. Separate fixture, component, installed and production evidence; do not promote a component pass to operational qualification.

## Batch completion record

The current batch replaces the legacy topology relationship table with a real backend graph read and adds the Phase 0 audit/specification documents. Frontend check, unit tests and build pass with Node 24. Go verification is pending because the environment has no `go` executable on `PATH`. Work remains active for the rest of the directive.

## Phase 1 completion record

All six source batches are implemented. Final acceptance: 19/19 compiler runes metadata, zero compatibility syntax, zero Svelte errors/warnings, eight passing unit-test files, production build and 114 passing Chromium cases with zero skips/flakes. Seventeen selected Go memory/HTTP contract tests and scoped vet pass; one live pgx test is explicitly skipped because `NOC_TEST_ADMIN_URL` is absent. Eight asset/incident desktop captures were reviewed. The detector proxy/structured-clone regression and its failing run remain retained in the evidence folder.

This paragraph records the immediate follow-on at Phase 1 completion; later Phase 2 and Phase 3 records below supersede its next-action pointer. The active master directive continues through the remaining route batches. Full route features, authoritative live-stream handling, installed identity/RLS/stores, all-route WCAG/performance and production qualification remain open.

## Phase 3 dashboard batch record

The directory and saved-dashboard routes now consume the actual governed dashboard capability/list/detail/apply/data/history and mutation contracts. Their bounded features and fixture-browser evidence are recorded in the [Phase 3 dashboard report](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-dashboard-directory-and-saved-dashboards). No new backend/API/storage/schema/dependency or operating-service change was needed. Next: bounded server-side alert queue navigation and filters. Full later-phase route work and installed qualification remain active.

