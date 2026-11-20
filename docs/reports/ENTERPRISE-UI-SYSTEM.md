# Enterprise UI/UX system — UI-SYSTEM-012

20 November 2026. Implementation and verification record for the requested
application-wide design system. [Plan](../plans/ENTERPRISE-UI-SYSTEM.md),
[34-route inventory](ENTERPRISE-UI-ROUTES.md),
[browser evidence](../../artifacts/enterprise-ui-20261120/).

## Discovery and UX audit

The actual console is React 19.2, TypeScript 5.9 and Vite 7.3; React and React DOM
are the only runtime dependencies. Existing code uses lazy domain modules and
a separate React vendor chunk. The backend is Go/PostgreSQL with existing
workspace/site/RBAC boundaries. This change preserves all endpoints and mutation
payloads. No Next.js, component framework, chart library or table dependency is
needed. No external inspiration capture is needed for the supplied detailed brief.

The six established navigation groups expose 34 registered destinations. The
inventory records every route instead of presenting the proposed IA as delivered
features. `consoleLocation.ts` retains deep links, sort/search/filter, cursor
history and investigation width. `navigation.ts` retains role-dependent retention
visibility. `App.tsx` retains membership, current-authority and mutation fences.

Shared architecture: `ResourceTable`, `OperationalStatus`, `WorkspaceSelector`,
`OperatorPreferences`, command palette, queue filters/saved/shared views,
investigation splitter/detail, dialogs, error boundary and resource-state helpers.
Specialized components own logs, metrics, Sentinel, network evidence, flow,
topology, response and dashboards. `console.css` layers tokens/base/components/
typography/utilities. Before this change 22 CSS files contained 10,032 lines;
color literals were already centralized, but values and geometry diverged from
the requested identity and late rules competed with earlier component styling.

Locally bundled Inter and JetBrains Mono already include licenses, hashes and
script subsets under `frontend/public/fonts`; Arabic fallbacks remain supported.
Technical fields retain LTR isolation and tabular numerals. Icons use the existing
single local SVG stroke family; no icon CDN or additional package is introduced.

Charts are native SVG/CSS. The metric explorer supports real multi-series time
data, units, readouts, brush/range zoom and a readings table. Log analytics owns
histograms, stacked severity volumes and interval selection. Topology owns the
network graph and keyboard controls. Backtest and flow analytics retain their
existing data/accessible summaries. Generic chart types are not added without
corresponding operational data.

Tables are native semantic HTML with bounded API pagination. The shared resource
table already owns column visibility, keyboard/pointer resizing, row selection,
bulk triage, sticky headers and scroll regions. Search/sort, personal/shared saved
views and continuation live in the shell and backend. Logs/Sentinel have their
specialized field and sort controls. They remain integrated rather than replaced
by an overlapping client-side dataset model. Nominal row heights are minimums;
wrapping evidence remains readable and can increase actual height.

Audit findings addressed:

- Palette drift: blue/teal/indigo aliases and over-bright borders competed with
  severity. Exact semantic colors now own all shared component styling.
- Excessive control sizes, radii, inset shadows and translucent topbar diluted
  hierarchy. The workbench uses solid surfaces, 34px controls and thin structure.
- Table density had only two global modes and resource rows repeated timestamps.
  Three local densities preserve the old saved-view contract; last observation
  and deadline stay visible, with first/update clocks in an expandable section.
- Generic state styling could make registration or completed workflow seem
  healthy. Separate health, severity, connection, incident, device, source and
  integration components enforce distinct meanings. Stale devices say Stale.
- An installation-label dot implied operational health. A server icon now marks
  installation type; live updates use blue and describe their snapshot boundary.
- System-light startup contradicted the specified dark default. Initial paint,
  login, saved theme and authenticated console now agree.
- Bare chart overlays used green and amber as arbitrary series. Shared series
  1–7 are independent of severity; metric overlays now consume that palette.
- Inventory technical addresses lacked an adjacent copy action. A shared
  `CopyField` preserves the visible value and reports actual clipboard failure.

## Design system specification

`tokens.css` remains the sole color authority. `--color-*` variables contain the
exact supplied dark and light foundation, text, border, brand, severity, health,
domain and seven-series palettes. Existing aliases consume those variables so
all operational modules adopt the theme without API or markup rewrites. Additional
light semantic backgrounds and accessible domain/series variants are derived for
the independently tested light presentation.

Accessibility exceptions are explicit rather than silently replacing primitives:

| Use | Dark | Light | Reason |
| --- | --- | --- | --- |
| Brand button foreground | `#0B0F14` | `#FFFFFF` | White on dark brand blue is only 3.20:1; inverse text passes AA |
| Bare link foreground | `#6AA2FF` | `#1D4ED8` | Small text must remain readable on hover/elevated surfaces |
| Bare critical foreground | `#FF7777` | `#B91C1C` | Critical text on general surfaces needs 4.5:1 |
| High text foreground | `#F97316` | `#9A3412` | Supplied light orange is too faint for small text |
| Medium text foreground | `#EAB308` | `#854D0E` | Supplied light amber is too faint for small text |
| Low text foreground | `#60A5FA` | `#1D4ED8` | Maintain readable labels across light surfaces |
| Bare healthy foreground | `#22C55E` | `#166534` | Small text needs contrast on the light hover surface |
| Form-control boundary | `#8291A5` | `#64748B` | An input needs 3:1 identification; structural borders stay subtle |
| Placeholder foreground | `#A0ADBD` | `#465568` | Placeholder text remains readable at compact sizes |

Dark critical badges retain `#F05252` on `#35191D`. Light critical badges use
`#B91C1C` on the light critical background: `#DC2626` there measured 4.41:1.
Muted/disabled primitive colors are preserved but essential evidence consumes
secondary text. Recessed light input wells use the secondary surface; actual
canonical light elevated/background tokens retain white. Domain colors identify
modules and never replace severity. Missing, stale and unavailable are never
rendered as zero or verified healthy.

Typography: 32/40 display, 24/32 page title, 16/24 section, 14/20 subsection,
13/18 component, 14/21 body-large, 13/19 body, 12/17 compact/table, 11px metadata,
10/14 micro and 26/32 KPI. Values are rem equivalents at 16px; browser text
preferences remain effective. Arabic text retains its language-specific line
height. Wallboard typography remains deliberately larger for distance viewing.

Spacing: 0/4/8/12/16/20/24/32/40/48/64px; the existing 28px compatibility token
remains for established layouts. Buttons use 12px horizontal padding, desktop
controls 34px, compact controls 30px, standard inputs 36px token. Tables expose
32/38/44px minimum rows; detail-rich alert rows grow rather than clipping evidence.
Card/panel padding is 16/20px. Page padding is 24px horizontal / 20px vertical.

Radii: 3/4/6/8/10px and full for status pills. Structural surfaces have no shadow.
Popover/modal shadows are 0 8px 24px at .28 / 0 16px 48px at .35. Sidebar dimensions
are 232px expanded and 64px collapsed; topbar target is 56px at ordinary desktop
text scale. Touch layouts retain 44px targets. Feedback tokens are 100/150/180ms;
reduced motion disables animation/transition. Query highlighting keeps its
transparent textarea overlay and visible caret.

Shared library: existing `.button` primary/secondary/subtle/danger plus ghost/
tertiary variants, native labeled inputs/selects/checks/radios/textareas, native
date/time controls, query editor, `CopyField`, separate status components,
`ResourceTable`/column tools/density, investigation splitter, dialogs, empty/error/
loading states and dashboard freshness. Existing module-specific forms and
validators retain their meaningful controls; no inactive showcase components are
presented as working product capabilities.

## Phase implementation and verification

The following phase table is updated with final executed evidence after checks.
All functionality listed as preserved uses the existing backend and authorization.

| Phase | Modified files/components | Preserved functionality | Verification / inspected screenshots | Outstanding scope |
| --- | --- | --- | --- | --- |
| 1 Discovery | This audit, plan, route inventory, enterprise browser harness | Every registered route and API boundary | Unchanged build and before captures; initial malformed calendar fixture retained | Production/populated estate acceptance |
| 2 Foundation | `tokens.css`, startup/theme preferences | Saved theme, local fonts, language direction | Token contrast regressions; dark/light captures | Human readability review |
| 3 Shell | `App.tsx`, `navigation.ts`, shared workbench | Workspace/site scope, route IDs, palette, account, paging | Keyboard, collapse, mobile navigation and route checks | Environment selector requires actual deployment support |
| 4 Components | `OperationalStatus`, `ResourceTable`, `CopyField`, table preferences | Selection, column settings, bulk versions, saved-view contracts | Status/density/clipboard/resize checks | Rich evidence rows intentionally grow |
| 5 Overview | Shared workbench / command-center consumers | Health completeness, critical priorities, response context | Populated command-center suite and screenshots | Production health qualification |
| 6 NOC | Shared workbench, metric chart stylesheet | Inventory, infrastructure, metric/flow/topology evidence | NOC browser flows and representative captures | Device-native qualification unchanged |
| 7 SOC/SIEM | Shared workbench, separate status/domain semantics | Alert triage, Sentinel, network security and logs | Existing populated security/log suites | Deterministic detection accuracy unchanged |
| 8 Investigation/charts | Metric palette, technical fields, existing investigation | Search validation/history/saved queries, evidence, chart readouts | Search/detail/brush/keyboard tests | No unsupported chart/search feature invented |
| 9 Accessibility/reflow | Shared workbench, language roles, browser matrix | Focus, labels, safe scrolling, touch targets | Route scans, responsive and 200% text matrices | Independent screen-reader/user acceptance |
| 10 Regression/performance | Browser harness, status/preference tests, evidence manifest | Runtime/backend/API contracts | Final results below | Production workload qualification |

## Verification results

IN_PROGRESS. Final results, failed attempts, source identities, screenshot review
and measured bundle/navigation observations will be recorded here before handoff.
Browser fixtures are explicitly labeled and never write operational records.
No deployment, database migration, credential or service configuration operation
is part of this change.
