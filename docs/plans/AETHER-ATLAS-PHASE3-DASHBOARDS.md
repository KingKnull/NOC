# AETHER ATLAS — Phase 3 Dashboard Directory and Saved Dashboards

Date: 2 December 2026. Authority: the full retained `audit ui ux` directive and active roadmap. The prior command/wallboard batch made concrete source/evidence progress. This batch covers `dashboards` and `custom_dashboards`; later phases remain active.

## Actual contracts and problem

MaturityWorkspace currently presents a static directory and a generic saved list with raw details. The actual `dashboards.go` / `shared_views.go` contracts support version-2 definitions, two approved widget kinds, bounded sources/layout, current permissions, exact versioned data, create/PATCH, audited apply, retire/restore and retained history. List query supports only `state`, not generic `limit`/cursor. It returns `complete:true`, `limit:100`, `as_of` and permitted items. History is20 revisions per page with `next_before_version`, checked against current and original site authority. Mutations accept exact string fields, CSRF and current If-Match; they do not implement atomic idempotency keys or permanent deletion.

## Direction and implementation

Use native runes components and the existing shared tokens/icons/notices. Directory: purpose/category search, built-in console destinations and actual saved definitions, personal browser favorites/recent entries, source ownership/sharing/modified dates and authorized create/edit controls. Saved: an explicit management table, state/owner/sharing/version/modified/permission context, exact open/duplicate/rename/edit/retire/restore and immutable history. An editor uses approved capabilities, a maximum12-widget list, stable IDs, kinds/sources/titles/width and supported refresh choices; never store observations, arbitrary queries or credentials. Preview renders real revision-bound count/list widgets rather than JSON.

Favorites/recent store only bounded opaque route/dashboard IDs and browser timestamps, per actor/workspace. Label them browser-local and handle corrupt/blocked storage without blocking reads. Categories derive from registered purpose/sources; do not invent persisted category fields.

## Acceptance and safety

- Validate list/definitions/current flags, workspace/site/identity/version, capabilities, complete bounds, actual widget shapes, history ordering/continuation and source metadata. Keep zero, missing/error and unavailable states distinct. No unlimited retrieval or invented pagination.
- Preserve exact current definition on rename; duplicate creates a new definition owned by the caller. Use server flags plus current membership/workspace/CSRF checks. Open re-reads current metadata, posts audited apply with If-Match, verifies its exact response, then reads data for that revision/current scope. Retired definitions never produce an operational preview.
- Create/edit/lifecycle writes require review/reason and execute once. A lost/ambiguous response never triggers automatic mutation replay or false success; retain the intent and expose explicit read/reconciliation. Conflicts/authority failures remove write capability until an explicit current read/review. History revisions remain read-only.
- Abort/discard superseded scope/detail/history/data replies. Native dialogs preserve focus and clean up. Optional revision-fenced polling uses the stored approved interval, pauses offline/hidden, stops on error and cleans up.
- Tests: parser/permission/draft/preferences/mutation outcomes; actual list query, create/edit/duplicate/retire/restore/history/apply/data headers, malformed/foreign/revoked/late/lost/conflict cases, browser storage failures, keyboard/mobile, dark/light, four desktop sizes and covered accessibility. Re-run the full frontend suite and selected Go dashboard/command contracts after the now-observed concurrent fixture repair; separate disposable/fixture evidence from installed/production.
- Maintain the six reports and existing task/build/status/backlog records with exact source identities/results/limits and next work. No new dependency, backend/API/storage/schema/service change is planned; preserve concurrent work. If actual contracts require repair, document and verify that scope before changing it.

## Inspected contract documentation drift

The actual capability registry advertises `critical_unacknowledged`, `active_incidents` and `monitoring_failures`, but both published dashboard source enums omit them. Correct those two enum lists to match already-supported behavior and add a Go regression comparing the actual registry to both published lists. This is contract-documentation alignment, not a new backend API capability or architecture change. The older command-center schema also omits newer estate/groups; retain that separate finding in the existing backlog for its focused contract correction.

## Existing installed acceptance adaptation

The repository has an isolated PG17/non-owner/HTTPS/browser runner and a current-schema guard, but its browser script still targets archived React controls and its output says schema30. Adapt the browser steps to real Svelte create/edit/open/history, preserve all persistence/RLS/revision/revocation/lifecycle/audit checks, report the actual installed schema/PostgreSQL version and remove only the stopped test-owned cluster/password. Preserve frozen source/evidence. Also restore workspace-bound dashboard URLs and reloads under current membership validation; route/workspace changes clear stale dashboard intents. No operating installation is used.
