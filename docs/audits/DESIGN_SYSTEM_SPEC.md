# Aether Atlas · Operator console design system

**Pass 2 · proposed for sign-off · 2026-11-20.** Applies to the console at `08ef2c8`. Inputs: [Pass 1 audit](UI_UX_AUDIT.md) and [remediation register](UI_UX_REMEDIATION_ROADMAP.md). Values below are normative **targets**, not a description of all current screens. No implementation or browser qualification is implied.

**Decision:** keep the current stack, fonts and compact workspace. Fix the meaning of a count before changing its appearance. On every critical surface an operator must be able to answer: *what happened, to which resource, in whose scope, as of when, and what can I safely do next?* No aesthetic simplification may remove an outage, deadline, source clock, data gap or authorization limitation.

## 1 · Ownership and contracts

Use the existing `frontend/src/console.css:1–22` cascade. `tokens.css` owns primitive values, dark/light roles, density metrics and compatibility aliases. `typography.css` applies type roles and bidi/number rules. `design-system.css` owns shared component states; domain sheets own layout and data geometry, not private palettes. The utilities layer may adapt layout, user preferences, forced colors and focus visibility, not redefine severity. Keep `main.tsx:7` theme selection before paint and current preference keys. File citations below without a directory refer to `frontend/src/`.

Use current React components, native elements and SVG; no new router, kit, chart package, icon set or external font service. Extend `Badge` / `entityTone` (`ResourceTable.tsx:5–36`) with a shared presentation mapping by **dimension and verified value**, not a single function that infers everything from `state`. Mapping produces label + tone; keep source value and domain accessible in the detail view. Do not change stored enums, APIs, query predicates or thresholds to match colors.

## 2 · Color contract

All hex values below are opaque sRGB unless explicitly a shadow. Canonical names are CSS custom properties. A component consumes a role, never a literal. Aliases must be recomputed at `:root`, `.theme-dark` and `.theme-light` boundaries as in `tokens.css:277`; no second source of theme values.

|Role|Dark|Light|Use|
|---|---|---|---|
|`--bg`|`#090D14`|`#F3F5F8`|Canvas, wallboard|
|`--shell-bg`|`#111827`|`#FAFBFD`|Persistent chrome|
|`--surface-deep`|`#0E1520`|`#EBEFF5`|Field/code well|
|`--surface`|`#111827`|`#FFFFFF`|Tables, panels, plot|
|`--surface-raised`|`#1B2433`|`#F8F9FC`|Sticky header, floating panel|
|`--hover`|`#263345`|`#E2E7F0`|Enabled row/control hover, not selection|
|`--border-card`|`#334155`|`#C8D1E0`|Decorative dividers; **not** essential outlines|
|`--border-control`|`#94A3B8`|`#606D80`|Necessary field edge, checkbox, splitter|
|`--text`|`#F1F5F9`|`#0F1420`|Primary labels and data|
|`--subtle`|`#CBD5E1`|`#283142`|Supporting text|
|`--muted-fg`|`#94A3B8`|`#475569`|Metadata, placeholder, axis text; never reduce with opacity|
|`--accent`|`#20D6C2`|`#0C6A62`|Action ink, focus, primary fill, never “healthy”|
|`--accent-hover`|`#5DE8D9`|`#115E59`|Hovered primary fill|
|`--on-accent`|`#090D14`|`#FFFFFF`|Ink on primary fill|
|`--selected-bg`|`#103832`|`#CCFBF1`|Selection + 2px accent edge/check; not alert severity|

`--focus-ring`, `--accent-fill`, `--selected-fg` → `--accent`; `--border-strong` → `--border-control`; `--text-secondary` supplies `--muted-fg`; `--disabled-bg` → `--surface-deep`, `--disabled-fg` → `--muted-fg`. Do not lower whole-control opacity. Read-only fields remain legible/selectable. Link = accent + underline in prose; hover is not the only affordance. Focus = 2px solid ring, 2px offset against the surrounding surface, inset at clipped scroll edges. On filled controls keep a surface-colored separation between fill and ring. In forced colors retain native highlight/outline and explicit selected/checked text.

### Status is not one axis

For each stem below define `--{stem}-fg` (also stroke/dot/border) and `--{stem}-bg` (badge fill). Text is mandatory; a 6px dot is decorative. Ratios are fg on the paired fill, dark / light. No translucent backgrounds for required cues.

|Stem|Meaning|Dark fg / bg|Light fg / bg|Contrast D / L|
|---|---|---|---|---:|
|`critical`|Critical severity / confirmed down|`#FCA5A5` / `#351E2A`|`#B42338` / `#FDE6EA`|8.07 / 5.46|
|`high`|Major / confirmed degraded|`#FDBA74` / `#3B2619`|`#9A3412` / `#FFEDD5`|8.43 / 6.38|
|`warning`|Minor / warning|`#FBBF24` / `#322D1D`|`#7E5207` / `#FFF3D6`|8.23 / 6.15|
|`maintenance`|Approved maintenance / muted routing|`#93C5FD` / `#182D4B`|`#155B9E` / `#E5EFFD`|7.68 / 5.99|
|`status-ok`|Measured healthy / up|`#4ADE80` / `#123025`|`#126944` / `#DCF5E8`|8.17 / 5.84|
|`unknown`|Unknown / unverified reachability|`#CBD5E1` / `#263449`|`#475569` / `#EBEFF5`|8.47 / 6.57|

Keep separate fields visible: **Critical · Firing · Acknowledged · Maintenance** is valid; neither acknowledgement nor muted routing clears the fault. Green recovery describes the *signal*, not the estate. “Unreachable” without corroboration is gray; a verified current down observation is red. A stale source is labelled with clock, not silently painted down. Registration `active`, accepted jobs and empty queues are not healthy measurements. A nonzero wallboard count takes critical styling only for an evidenced critical condition; explicit overdue deadline describes response, not device state. Informational text uses neutral ink and an “Info” label. Keep topology dashes for unresolved/one-sided edges, warning for observed conflict, exact labels for interface bindings and detector transitions. Never tint an adjacency graph as inferred blast radius.

Map existing `--suppressed*` roles to maintenance blue in **routing** uses; decouple syntax/series first so they do not inherit routing semantics. `--healthy-fg/bg` alias `--status-ok-fg/bg`; replace undefined `--status-degraded-fg` with the *meaning of its consumer* (overdue deadline at `design-system.css:2083` is a response alert, not device degradation). Use outlines/patterns and text, not gradients or glows, to encode status.

### Contrast verification (calculated, not rendered)

WCAG 2.2 AA SC 1.4.3: require ≥4.5:1 even for our large labels; SC 1.4.11: ≥3:1 for necessary control/state/graphic cues against adjacent color. For an 8-bit channel let `s = channel/255`, `v = s/12.92` if `s ≤ .04045`, else `((s+.055)/1.055)^2.4`. `L = .2126R + .7152G + .0722B` in linear channels; contrast `(Lmax+.05)/(Lmin+.05)`. Values below are minimums over the allowed pairs, rounded **after** testing. “Planes” = canvas, shell, deep, surface, raised and hover from the table above.

|Allowed foreground / background|Dark min|Light min|Gate|
|---|---:|---:|---:|
|Primary, supporting, metadata ink / planes|4.99|6.11|4.5:1|
|Link or focus / planes|6.98|5.20|4.5:1|
|Selected foreground / selected fill|7.01|5.73|4.5:1|
|On-accent / primary base and hover|10.62|6.45|4.5:1|
|Disabled ink / disabled fill|7.14|6.57|4.5:1|
|Essential edge / planes and selected fill|4.99|4.23|3:1|
|Status ink / planes (when used without badge fill)|6.74|5.23|4.5:1|
|Categorical series / plot|9.61|5.36|3:1|

Card dividers, shadows and disabled controls aren't relied on for necessary state contrast. No blanket accessibility claim: alpha blending, antialiasing, focus clipping, chart overlap and actual adjacency must be checked after implementation. Do not put muted text on a colored fill unless that pair is separately measured.

## 3 · Type and numbers

Keep the local Inter UI and JetBrains Mono technical stacks and font fallback metrics (`fonts.css:4`, `tokens.css:5–7`); do not fetch fonts from a CDN. UI falls back to IBM Plex Sans Arabic/Cairo for Arabic and system sans otherwise. Use tokens as `rem` against the user's root size, never lock the root to 16px. Below, px equivalents assume 16px; leading is unitless and scales with zoom.

|Role|Face|Size px / rem|Weight|Leading|
|---|---|---|---:|---:|
|Page h1 / wallboard section title|UI|24 / 1.5|600|1.25|
|Section h2|UI|18 / 1.125|600|1.25|
|Subsection h3 / panel title|UI|15 / .9375|600|1.4|
|Body / emphasized body|UI|13 / .8125|400 / 500|1.5|
|Navigation / button|UI|13 / .8125|500|1.4|
|Queue summary / table cell|UI|13 / .8125|500 / 400|1.4|
|Column header / badge|UI|12 / .75|600 / 500|1.4|
|Secondary, axis, clock label|UI|12 / .75|400|1.5|
|Ancillary metadata only|UI|11 / .6875|500|1.4|
|IP, metric cell, timestamp, hash|Mono|12 / .75|400|1.4|
|Raw syslog, CLI, query, config block|Mono|13 / .8125|400|1.6|
|Count / wallboard count|Mono|24 / 1.5; 56 / 3.5|600|1.25|
|Wallboard record / supporting text|UI|18 / 1.125; 16 / 1|600 / 400|1.4|

Heading tracking −.012em for Latin titles, 0 for data/body/buttons; reserve +.025em for short Latin category labels. No uppercasing long incident text. Do not use metadata size for severity, deadline, actionable label or the sole identity of a node. For Arabic UI use 1.8 body, 1.5 title, 1.7 table leading, zero tracking and logical start/end; do not reduce font size to fit. Keep technical tokens isolated (`<bdi dir="ltr">`, `typography.css:228–246`), human prose in its own direction.

Set `font-variant-numeric: tabular-nums` on live counters, timestamps, sortable quantities, percentages and axis/readout values. Disable ligatures on technical strings. Right-align **quantities** with header, separate or consistently suffix units; left/start-align **identifiers** including IPs (not decimal numbers). Keep source precision in exact reading/detail, keep time zone in headings and absolute time available alongside relative age. Never change B to b/s, or infer utilization from bytes. Raw logs/config preserve whitespace and copying of the original; wrap or provide a named keyboard-scrollable region. Runbook prose stays UI, with mono only for literal commands.

## 4 · Geometry and elevation

|Tokens (in `tokens.css`)|Values and rule|
|---|---|
|`--space-0`, `--space-half`, `--space-1…8`|0, 2, then 4/8/12/16/20/24/28/32px. Use half only for optical edges; 4px inline label gaps, 8px related controls, 12px panel rhythm, 16px section separation. 24/32px for spatial separation, not padding every nested card.|
|`--radius-none/xs/sm/md/lg/xl/pill`|0/4/6/8/12/16/999px. Square adjoining rows; 4px badges, 6px fields/buttons, 8px panels, 12px dialogs. Pill only for a true chip.|
|`--edge`, `--state-edge`, `--focus-width`, `--focus-offset`|1/2/2/2px respectively. Use borders/outlines rather than shadows for essential boundaries.|
|`--control-height-compact`, `--control-height`, `--target-touch`|30/36/44px minima. Icon buttons same minimum width as height. At ≤960px or coarse pointer use 44px interactive targets in either density. Noninteractive rows need not become 44px tall.|
|`--shadow-color`|Dark `#02061766`, light `#0F192D24`; only use via elevation.|
|`--elevation-card`, `--elevation-hover`, `--inset-well`|`none`; show hierarchy via surface/edge. Replace whole compound shadow declarations referencing missing inset vars; do not insert `none` as one item in a comma-separated shadow list.|
|`--elevation-popover`, `--elevation-drawer`, `--elevation-dialog`|`0 4px 16px var(--shadow-color)`; `0 8px 24px var(--shadow-color)`; `0 16px 48px var(--shadow-color)`. Only floating surfaces cast a shadow. Modal backdrop dark `#090D14CC`, light `#0F142066`; all interactive content on opaque surfaces.|

Map old 6px padding to 4 or 8px according to density; `log-explorer-refinement.css:16` → `--radius-md` and panel padding below, not 24px per nested child. `design-system.css:49` → flat control edge. Name layout-specific dimensions from §5 by purpose (e.g. `--sidebar-width`, `--plot-height`); do not create a general spacing step for each arbitrary px value. Preserve functional bounds such as splitter width, SVG viewBox, dash patterns, pointer hit regions and data-proportional widths: these are geometry, not spacing tokens. No animated counter interpolation or flashing fault backgrounds. For nonessential hover transitions use ≤120ms; remove transitions for reduced motion.

## 5 · Component contracts

|Surface and owner|Geometry & hierarchy|Interaction & evidence rules|
|---|---|---|
|Navigation (`App.tsx:875–947`, `WorkspaceSelector.tsx:7`)|Expanded 15.75rem / rail 4.5rem at desktop; compact/normal item min 30/36px, 8px icon gap, 2px selected start edge. At ≤960px use existing mobile navigation, not a second navigation tree.|Always expose current workspace by name and a named switch even on rail. Group button uses `aria-expanded`; exactly the current destination uses `aria-current="page"`. Sibling routes are labelled navigation, not tabs without panels. Preserve skip link, Back, permitted destinations, palette, mobile focus loop, Escape and trigger restoration. Only verified counts in nav.|
|Telemetry tables (`ResourceTable.tsx:82`, `App.tsx:1483–1539`)|Sticky opaque header, 1px bottom rule. Compact cells 4px block × 8px inline; normal 8 × 12px. Single-line noninteractive row targets 28/36px minimum, **not fixed heights**; a row containing a control grows to fit that control plus padding. Top-align wrapped summaries. Keep severity, state, owner/deadline and selected count in the scanning path.|Semantic table, scoped headers, named row/open/selection controls, mixed state on partially selected page. Keep sort/filter and cursor pagination server-backed; state the loaded count vs scoped total. Named focusable horizontal scroller; no document-level clipping or removal of operational columns. Keep 50-item bulk bound, human label/site + ID/version in review, exact same-batch retry and per-record outcomes. No bulk silence.|
|Cards, KPIs, wallboard (`App.tsx:1160`, `OperationsWallboard.tsx:46`)|Flat surface, 1px decorative edge, 8px radius, 8px compact / 12px normal padding, 8px gap. One count, scope and clock per summary group; no segment rails for ordinary counts. Queue and filter bar before templates/management panels. Wallboard: 16px outer gutter, 8px tile gaps, persistent top line for scope, freshness and all six counts.|Zero means a verified zero; “— · unavailable” is not zero. Keep highest-priority record visible and every returned deadline/priority reachable. Budget height before enlarging tile padding at 1920px. A noninteractive card has no lift/pointer cursor; a drill-down label says exactly which cohort opens.|
|Buttons & forms (`CreateDialog.tsx:255`, `BulkAlertTriage.tsx:122`)|Min heights per §4, 12px horizontal button inset, 8px icon gap, 16px icons; use accent fill + on-accent for primary, surface + essential edge for secondary. Field: deep surface, essential edge, 8px inline padding, label above with 4px gap, groups separated by 12px. Destructive action has verb + scope and critical ink on critical fill.|Native buttons/labels/fieldset. Expose busy, disabled reason and field errors in text (`aria-describedby`, `aria-invalid` where relevant). Keep drafts after rejection. Show timezone in input labels and exact UTC window before submission. Scoped searchable pickers paginate; duplicate names require site/ID. Denied, pending, failed and empty rosters are distinct; no default self-assignment on fetch failure.|
|Drawers & modals (`ConsoleDialogs.tsx:21`, `App.tsx:1558`, `consoleLocation.ts:14`)|Nonmodal inspector initial 420px, current 300–760px bounds, narrow width ≤viewport minus 16px, scrollable body and keyboard splitter. Modal max 36rem normal / 48rem evidence review, max height `calc(100dvh - 2rem)`, 16px internal gutter; sticky actions must not cover focused fields.|Inspector is a named aside, not a focus trap. Modal uses named native `dialog.showModal()`, background inert, meaningful initial focus and return to opener or same-scope fallback. For cancel-window review show site, exact asset, interval and routing effect; initial focus on safe action. Escape/back before confirmation sends no write. One-time credentials need deliberate dismissal, not forced copying or retained secrets.|
|Status badges (`ResourceTable.tsx:203`)|One short text label per dimension, 4px radius, 1px semantic edge, 2px block × 6px inline (4px + half step); dot optional, 4px gap. No fixed height; no glow.|For “critical, firing, muted” keep all three facts; never replace severity with routing or let selection erase a status edge. Icon/label, not hue alone; decorative dot hidden from screen readers. Use a live region for meaningful state changes, not every polling tick.|
|Time-series (`MetricExplorer.tsx:85–138`)|Opaque surface; plot height target 16rem, min 12rem; 2px series strokes, 1px grid, 2px cursor. Legend adjacent to plot with series name, pattern, unit. Categorical `--chart-1…4` dark `#67E8F9/#C4B5FD/#F0ABFC/#E2E8F0`, light `#0E7490/#6D28D9/#A21CAF/#334155`; solid / 8–4 / 2–4 / 10–3–2–3 dashes.|Show unit, absolute bounds, step and freshness. Shared cursor at one evaluation clock across compatible overlays; missing points break path and readout says missing. Hover/focus exposes exact timestamp/value per series; keep keyboard slider, exact table, keyboard zoom and reset equivalent to drag. Only draw a labelled threshold for a verified matching rule/unit; mark visual guides separately. No decorative health colors or smoothing over missing data.|
|Topology & timeline (`TopologyPanel.tsx:180–211`, `MonitoringTimelinePanel.tsx:41`)|Retain graph/list pair, 2px default edge, 3px conflict, 4px selection/focus; show textual legend, selected site and identity at ≥12px unscaled outside SVG. Timeline uses timestamp + type + before/after labels.|Keyboard and pointer select the same authorized evidence; stale/expired generation must not enable a write. Node/edge is reported adjacency, not proven service impact. Service relationship pivot must say which evidence it opens.|

**Resource state contract.** Apply per reader, not one global `isLoading` flag. First read → “Reading [resource]…”; verified success with zero → “No [records] in [scope/window]”; filtered zero → offer clear filters. Same-scope refresh → keep allowable evidence, announce refreshing + last successful clock. Transient failure → scoped retry and “Retained as of …” **only if authority still holds**; else unavailable. Lost stream ≠ all devices down. Access denial, revoked membership, changed collector definition or workspace → immediately clear invalid evidence and pending actions; preserve only compatible non-sensitive intent. Separate “write recorded; refresh failed” from “write failed”; never automatically resend an ambiguous mutation. Do not let a successful unrelated snapshot clear a resource error (`App.tsx:428`, `PlatformPanel.tsx:4`).

## 6 · Migration and acceptance (after sign-off only)

Each slice is independently reviewable. Use existing component/API fixtures and browser suites. Keep current routes, deep links, cursor/trail validation, workspace/site filters, approval independence, CSRF, versions, idempotency and all real data bindings. Never expand client permissions, change a backend denominator or fetch unrestricted data to make a panel appear complete.

|Order|Audit IDs and scope|Exit test before continuing|
|---|---|---|
|1 · Correct operator facts before restyling|**NOC-01, NOC-02** · In `App.tsx:1127–1156`, use existing scoped `active_alerts`, `critical_alerts`, `unacknowledged_alerts`, `open_incidents` for those exact labels (`backend/internal/platform/summary.go:14–25`). Derive recovered only from matching evidence labelled with its bounded scope if no total exists. Treat registration and heartbeat separately from availability.|Fixture: acknowledged-but-firing, one unacknowledged, one recovered, critical only past record 200, active-but-unobserved. Correct counts against scoped predicates; no green claim on absent evidence.|
|2 · Fix data and mutation states|**NOC-03, NOC-10, NOC-11, NOC-12** · Separate query intent from read authorization; preserve compatible time intent in memory per authority key (`consoleLocation.ts:8`), collector and definition. Label relative-only flow window; don't silently translate absolute log bounds. Stabilize receipt disclosures. **NOC-04, NOC-05, NOC-06, NOC-07, NOC-15** · page authorized picker/library queries, expose local retry and deliberate cancellation/assignment review.|Delayed revalidation preserves compatible query without exposing invalid readings; denied/switch scope clears data. Find asset/exporter/runbook past 200. Failed runbook read never says empty. Same-name assets disambiguate. First cancel activation sends nothing; one confirmed write with existing version. Roster failure ≠ no peers.|
|3 · Introduce role tokens and migrate a vertical slice|**NOC-09, NOC-13, NOC-17** · Add/repair aliases at both theme boundaries. First adopt in alert queue → inspector → wallboard for the same record, then other consumers; do not blanket-swap all colors or eliminate legacy names before consumer audit.|Snapshot fixtures for critical/major/warning, routing, measured up and missing reachability; named labels agree across all three surfaces. Measure actual computed text/background, control edges, chart strokes and focus. Scan CSS vars for unresolved references including runtime-provided vars.|
|4 · Deliver density and navigation|**NOC-08, NOC-14** · Queue before secondary panels, remove decorative rails; adopt table/card/form specs. Keep rail switch and current route visible. **NOC-16, NOC-18** · Verify actual mounted help/account paths before deduplication, move coverage from inactive menus; aim existing log-source pivot at Sources.|Keyboard from workspace switch → queue → investigation → back, both rail modes. Navigation/history and saved filters unchanged. At 1280×720 and 1920×1080 see status, filter and ≥1 actionable row without scrolling past management panels; compare visible row counts against pre-change for identical records.|
|5 · Specialized tools and follow-through|**NOC-19, NOC-23** · Apply plot/graph standards to metrics, flows, logs, topology, then specialized evidence panels. **NOC-20, NOC-21, NOC-22** · Honest cohort/neighbor pivots, passive-display height budget and deliberate credential dismissal; keep these enhancements separate from P0/P1 delivery.|Inspect long IPv6/Arabic names, long raw events, gaps and mismatched units. Keyboard can inspect same chart interval as pointer. Populated wallboard keeps urgent evidence and freshness visible; full list reachable. No storage of secrets or evidence bodies in navigation state.|

**Verification and rollback.** Before releasing a slice run `npm --prefix frontend run check`, `npm --prefix frontend test`, `npm --prefix frontend run build` and relevant Playwright cases (e.g. `command-center-v2.spec.ts`, `investigation-keyboard.spec.ts`, `log-density.spec.ts`, `topology.spec.ts` under `frontend/e2e/`). Exercise dark/light, both densities, coarse pointer, 200% zoom, keyboard-only, forced colors, reduced motion and permission loss mid-read. Verify modal focus/restoration and sticky headers with screen reader and keyboard; no horizontal page overflow (local telemetry scrollers allowed). Compare identical requests/versions/outcomes pre/post. If a visual migration regresses density or contrast, revert that component slice; retain compatible aliases and verified count/authority fixes. Do not roll back by reintroducing false health or reusing stale authorized data.

**Sign-off requested:** approve the evidence-to-label rules, paired palettes, density minima and migration gates above. Pass 2 verifies specified opaque color pairs arithmetically; application/viewport, assistive technology and operational acceptance checks are future gates. No application code changes are authorized by this document.
