# Platform UI architecture and design system — 20 November 2026

User-authorized incremental execution of the UI/UX master directive. Baseline
revision: `27a6881`; initial worktree clean. Single engineer; no deployment or
backend/data migration. Current source takes precedence over historical redesign
reports. [Audit and inventory](../reports/PLATFORM-UI-UX-AUDIT.md).

## Direction

1. Operators and analysts need fast movement from a scoped signal to evidence.
2. Calm, precise, compact; graphite/navy surfaces and blue interaction cues.
3. Queues precede supporting summaries; reserve width for technical data.
4. Retain local Inter/JetBrains Mono/Arabic stacks and centralized type roles.
5. Separate interaction, severity, workflow, health and telemetry freshness.
6. Restrained 150ms feedback, reduced-motion and forced-color support.
7. Signature: an evidence-first operational workbench with explicit scope,
   clocks and uncertainty adjacent to the records that drive action.

## Execution and acceptance

| Phase | Concrete scope | Acceptance |
| --- | --- | --- |
| 1 Discovery | Route/API/component/CSS/test inventory and prioritized findings | Source-backed inventory; baseline captures; missing capabilities explicit |
| 2 Foundation | Primitive palette → existing semantic aliases; neutral chart series; geometry/motion/layer tokens | Dark/light contrast, offline assets, typography gates |
| 3 Shell | Workflow/domain labels, correct sibling-navigation semantics, truthful identity and connection context | Existing URLs/grants preserved; keyboard/mobile navigation |
| 4 Shared components | Extend ResourceTable with bounded local column visibility/width preferences and pointer/keyboard resizing | Selection, record opening and server paging preserved; storage failures safe |
| 5 NOC | Apply shared table and shell improvements to assets/services/collection; preserve drilldowns and unknown health | Existing NOC tests and representative browser layouts |
| 6 SOC | Apply to alert/incident queues; preserve clocks, severity, triage and response authority | Existing triage/incident/browser regressions; no invented SOC capabilities |
| 7 Search | Neutral chart colors, consistent workbench chrome, preserve actual query grammar and evidence | Existing log/query/network/flow tests; no query contract change |
| 8 Accessibility/responsive | Native navigation/disclosures, labeled resize controls, touch targets, local overflow | Axe on changed shared surfaces; 320–2560px layouts, both themes |
| 9 Performance/regressions | Keep lazy boundaries and existing dependencies; bounded table preferences | Type/component/build/font/color gates; measure bundle; fixture regressions |
| 10 Final audit | Inspect all existing destinations and retain screenshots/results | Accurate evidence and limitations; installed acceptance remains separate |

## Risks and follow-on work

Color changes affect every screen: validate semantic foreground/surface pairs,
favicon and SVG series. Keep enum names and backend predicates intact. Table
preferences are presentation-only, keyed by screen and version, contain no
records/identifiers, capped to known columns and bounded widths. They do not
alter persisted saved/shared query contracts. Empty/loading/error states must
remain visible. No new dependencies, font downloads, API endpoints or migration.

The directive's large-data, complete screen-reader/manual operator acceptance,
advanced tables across specialized workspaces, and absent backend modules need
subsequent evidence-backed increments. Do not claim all ten broad phases fully
complete because a foundation reaches all routes. Keep their exact boundaries in
the task registry and report.
