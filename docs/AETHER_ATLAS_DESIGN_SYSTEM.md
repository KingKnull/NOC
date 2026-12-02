# AETHER ATLAS design system

**Status:** Phase 2 global shell implemented and verified at the declared fixture scope; route-specific consolidation continues  
**Source baseline:** [frontend/src-svelte/app.css](../frontend/src-svelte/app.css:1-16), [frontend/src-svelte/App.svelte](../frontend/src-svelte/App.svelte:145-181)

This document turns the visual requirements in the engineering directive into a reviewable UI contract. It complements the existing stylesheet; it does not replace the active shell or introduce a second theme system.

## Visual intent

AETHER ATLAS should stay calm under pressure. Blue carries navigation and selected state, cyan carries telemetry and collection, red/orange/amber carry measured severity, green is reserved for verified healthy evidence, violet carries analytics, and grey means unknown or unavailable. Empty data must remain neutral or uncertain rather than being colored green.

## Tokens

The active token source is imported by `app.css:1-2`. New components should use semantic variables so theme changes do not require selector-wide rewrites.

| Role | Dark value | Use |
| --- | --- | --- |
| Background | `#0B0F14` | Application canvas |
| Surface | `#111720` | Panels and cards |
| Elevated | `#1C2632` | Inputs, selected rows, raised controls |
| Border | `#293747` | Default separators |
| Strong border | `#394B60` | Focused/selected boundaries |
| Text | `#E6EDF5` | Primary content |
| Secondary | `#A0ADBD` | Supporting content |
| Muted | `#64748B` | Metadata and unavailable values |
| Brand | `#4C8DFF` | Navigation and selected controls |
| Telemetry | `#22B8CF` | Collection and data movement |
| Critical | `#F05252` | Active critical records |
| High | `#F97316` | High severity |
| Medium | `#EAB308` | Caution/degraded |
| Healthy | `#22C55E` | Verified healthy only |
| Unknown | `#94A3B8` | Missing, stale or unsupported evidence |
| Analytics | `#A78BFA` | Derived analytics |

Phase 2 activates the canonical `frontend/src/tokens.css` and offline `frontend/src/fonts.css`, followed by the active `theme.css` and `shell.css`. Shared and component semantic colors now reference those tokens. Small metadata uses the accessible secondary foreground; the canonical muted swatch is retained for non-text uses. Topology reciprocal/fresh state uses cyan because relationship/freshness is not infrastructure health.

## Type and spacing

- Inter is the primary UI face; JetBrains Mono is for IP/MAC/host identifiers, timestamps, log messages, queries and evidence IDs.
- Page titles are 24px, section headings 16px, body 13px, table text 12px and metadata 11px. KPI values may use 26–32px with tabular numerals.
- Use the 4px foundation: 4, 8, 12, 16, 20, 24 and 32px. Standard panel padding is 16px; controls are 34px high; the shell target is a 232px expanded sidebar and 64px compact sidebar.
- Keep line height readable and preserve focus outlines. Do not use font weight or color alone to communicate a state.

## Components

The shared shell already supplies navigation, topbar, panels, buttons, notices, loading panels, empty states, tables and drawers ([app.css](../frontend/src-svelte/app.css:14-16)). New route work should compose these primitives and add local styles only for a route-specific information model.

Every data surface needs:

- a loading state that does not imply health;
- an error state that identifies a retryable scoped read;
- an empty state that distinguishes no records from no measurement;
- a focus state and keyboard path;
- explicit timestamps/freshness and source scope where available.

## Shell contract

The shell is composed by `App.svelte`, `SidebarNavigation.svelte` and `ShellToolbar.svelte`. It has 232px expanded navigation, a 64px rail, a 56px topbar and independent content/navigation scrolling. All 43 route IDs and the `sentinel`→`forwarders` alias are retained. Navigation groups collapse; per-user browser preferences are versioned, validated and bounded. Native mobile and page-finder dialogs preserve focus. Theme selection toggles canonical `.theme-light`; blocked browser storage cannot prevent bootstrap.

## Operational semantics

Infrastructure health, collection health and ingestion health are separate dimensions. A connected collector is not proof of fresh measurements, and an empty query is not proof of zero activity. This language is already used in the P0 workspaces and must remain consistent when new cards/charts are added.

## Accessibility and responsive rules

Use semantic headings, labels and table headers. Keyboard users must reach filters, graph nodes/links, drawers and actions in a predictable order. Preserve visible focus and support reduced motion. Verify at 1280×800, 1440×900, 1600×1000 and 1920×1080, plus the mobile breakpoints already defined in `app.css:15-16`.

## Adoption sequence

1. Keep the current token/font imports and remove duplicate literal colors only after visual comparison.
2. Extract shell controls and table states before refactoring route pages.
3. Add reusable chart/graph wrappers only when an existing backend contract needs them; one visualization library per purpose.
4. Re-run `svelte-check`, frontend tests, production build and browser checks after each batch.

## Phase 1 preservation and Phase 2 visual findings

The runes migration preserves the existing dark operational surfaces, typography and queue/detail hierarchy. Only the changed asset and incident detail headers received local padding/wrapping repairs after the 1280px review; no global palette or typography redesign is included. Eight fixture captures of those two routes were inspected at 1280×800, 1440×900, 1600×1000 and 1920×1080 ([verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-1-verification)). Detail controls and data remain readable, with no document-width overflow in those cases.

The captures also establish outstanding Phase 2 work: page titles exceed the requested 24px scale, expanded navigation makes the full document unnecessarily tall, sidebar collapse/group controls are absent, and the topbar's green marker lacks separate connection/collection/ingestion evidence. Correct these through shared tokens and shell primitives, then verify keyboard behavior, mobile layout, reduced motion, contrast and the four desktop sizes. This bounded review does not establish complete WCAG 2.2 AA or all-route visual acceptance. No external visual inspiration or new visualization dependency was used for Phase 1.

## Phase 2 acceptance — 2 December 2026

The compact operational direction is implemented in native Svelte 5 with local SVG icons and no added dependency. Blue selection boundaries identify current navigation; workspace, route and snapshot provenance remain visible. Page titles are 24px, sections 16px, body 13px, table text 12px and metadata 11px. Shared `StatusNotice` and `ReadState` components now serve the existing shell read/session states. Existing tables, filters and detail workflows retain their native structures; purpose-built route work continues in later phases.

The toolbar finder searches only the 43 pages. Environment labels come from actual development/training flags and otherwise say environment unspecified. Shell status says manual snapshot, offline, reading or unavailable; it does not claim a live subscription or healthy ingestion. The local clock is labeled browser time. The paging badge means snapshot records, including valid zero, never unread. Session details omit CSRF and credentials.

All 129 Chromium cases and 61 unit cases pass, with zero skips/flakes; 24 components pass the runes gate and zero Svelte diagnostics. Eight dark/light desktop captures, mobile dark/light/navigation and the finder were visually reviewed. Automated WCAG 2.0/2.1/2.2 AA-tag checks pass for the covered shell, dialogs and states. The visual review found and repaired a mobile brand/context overlap. This is scoped accessibility evidence, not a complete product WCAG certification. [Evidence](../artifacts/verification/svelte-shell-20261202/summary.json). No external inspiration reference was needed.

## Phase 3 command composition

CommandWorkspace applies the shared system to two purposes: an operator attention/estate review and a compact wallboard with real fullscreen and standard/large display scale. Server totals are separate from eight-item ranked samples. Small five-/six-bucket health/collector sets use readable definition lists, and bounded asset evidence uses an actual table; these comparisons do not need decorative charts or a new visualization library. Assessment, observed state, freshness and coverage remain distinct columns. The wallboard attention list scrolls independently to keep estate context closer to view.

The asset table is a labeled keyboard-focusable horizontal scroll region. Its targeted Svelte warning suppression documents this required scroll affordance; actual keyboard scrolling and automated accessibility pass. Visual review also corrected the refresh select's numeric/string selection and confirmed Manual/30s states in a regression. No external inspiration or dependency was added. [Verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-command-center-and-wallboard-verification).

## Phase 3 dashboard workspaces — 2 December 2026

The dashboard directory uses purpose/category cards with owner, modification and browser-local favorite affordances; the saved-dashboard route uses a dense, horizontally contained management table plus separate definition/history and authorized-data panels. The structured editor is a native modal dialog with bounded controls and focus restoration. Widget totals use tabular numerals; observation notes and scope stay adjacent to values so a count is not mistaken for health. The four desktop viewport sizes and a narrow light-mode directory were reviewed from focused captures; mobile scrolling, keyboard behavior and covered WCAG2.2 checks pass. See [Phase 3 dashboard verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-dashboard-directory-and-saved-dashboards).
