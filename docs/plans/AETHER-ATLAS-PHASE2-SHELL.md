# AETHER ATLAS — Phase 2 design system and shell

Date: 2 December 2026. Authority: the complete retained `audit ui ux` directive and the current implementation roadmap. Phase 1 source identities were rechecked without drift. Full 43-route and installed qualification remains open.

## Direction

1. Serve NOC/SOC responders reviewing real scoped evidence under time pressure.
2. Keep the interface calm, compact and precise.
3. Use a contained 232px navigation column, 64px icon rail and 56px topbar; route content and navigation scroll independently.
4. Use the existing self-hosted Inter/JetBrains Mono faces, 24px page titles, 16px sections, 13px body, 12px tables and 11px metadata.
5. Activate the existing canonical enterprise palette through semantic aliases; blue identifies navigation, cyan telemetry, and operational states require evidence. Use accessible secondary text for small readable metadata.
6. Limit motion to short navigation feedback and respect reduced motion.
7. Make current workspace, selected route and snapshot provenance consistently visible; use a blue selection boundary rather than decorative colored panels.

## Batches and acceptance

- A: connect the active global stylesheet to existing canonical tokens/fonts, add native shell geometry and normalize shared control/type/spacing roles. Preserve page-specific workflow structures. Check diagnostics, tests and build before shell extraction.
- B: extract native runes navigation and toolbar with reusable SVG icons. Preserve all 43 IDs and aliases. Add expanded/rail modes, collapsible groups, bounded browser preferences, native mobile/search dialogs, keyboard/focus handling, workspace breadcrumbs, a page finder, explicit environment flags, local clock, real paging-outbox navigation and session controls. Keep shell snapshot state separate from stream/collection/ingestion health.
- C: use shared notice/read-state primitives where the shell already has loading/error/empty states, map remaining component semantic colors to canonical variables, and verify representative operator controls. Run the full production-preview browser suite, keyboard/mobile behavior, dark/light themes, reduced motion, contrast checks and 1280×800, 1440×900, 1600×1000, 1920×1080 captures.

Source inspection: `frontend/src/tokens.css` already contains the requested palette and shell dimensions, and `frontend/src/fonts.css` provides offline fonts. The active `app.css` currently overrides those aliases and creates an uncontained 250px sidebar/64px topbar. Legacy React-specific stylesheet selectors remain rollback material; activate the portable token/font foundation with native Svelte primitives rather than blindly importing conflicting archived layouts.

The Go `/auth/config` handler reports development/training flags and version; workspace snapshots authorize read scope and return per-collection counts. There is no general cross-module search endpoint in OpenAPI. The shell finder will explicitly search pages, and the notification action opens the existing paging outbox. No fabricated global-record results or unread counts. Shell snapshots remain manual until a separately verified stream client is implemented; report that fact explicitly.

## Boundaries and risks

No new dependency, API, storage, schema, credential or operating-service change is planned. Keep CSRF/version/idempotency and workspace/site/audience enforcement intact. Preserve current concurrent database/collector changes and the offline rollback archive. Browser fixtures establish interaction evidence only. Actual identity/RLS, operational data, stream recovery, complete all-route WCAG/performance and production qualification remain later gates.

Update the existing task/build/status records and the six required audit/design/page/API/roadmap/verification documents with actual outcomes and the next executable batch. Keep the full goal active.

## Completed evidence — 2 December 2026

Batches A–C are IMPLEMENTED. Global/compiler/unit/build/fixture-browser/visual verification PASSED: 24 runes components, zero diagnostics, 61 unit cases and 129 Chromium cases, zero skips/flakes. All 43 routes/alias retain dispatch and active navigation. Native extracted sidebar/toolbar, local icons, notice/read primitives, token/font/theme consolidation and targeted component semantic-color mappings are in use.

Eight desktop dark/light captures and mobile/finder were reviewed. Accessible label issues, hidden session text matching an older unscoped assertion and the visually discovered mobile brand/context overlap were repaired; initial failures remain retained. The final suite includes WCAG 2.2 AA tags and an explicit overlap/focus assertion. [Summary/source/checks/captures](../../artifacts/verification/svelte-shell-20261202/summary.json).

Qualification stays UNQUALIFIED for installed identity/stores, complete route features, whole-product accessibility/performance and production. No backend/dependency/schema/service change. Next: Phase 3 Command Center/wallboard nested contract integration; persistent live-stream handling remains a separately verified requirement.
