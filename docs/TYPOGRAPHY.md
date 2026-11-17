# Enterprise typography implementation

The application now uses centralized typography roles, locally bundled Inter
and JetBrains Mono, an 11px information floor, and isolated technical values.
The operator audit standardizes Arabic on bundled Cairo 400/500/600/700,
without a machine-dependent installed-font preference. The console stays left-to-right after the user removed its RTL layout
preference. Independent human/production qualification
remains separate from local browser verification.

## Audit and architecture decision

This checkout contains React 19.2, TypeScript 5.9, Vite 7 and plain CSS. There is
no Wails, Svelte or Tailwind implementation to extend. The existing React
components and CSS token architecture were retained; no framework, dependency,
backend, data transformation, permission rule or API contract was changed.

The audit inspected all frontend source modules, navigation destinations, theme
and density rules, forms, tables, dialogs and diagnostic output. The original
stylesheet had 392 typography declarations, including superseded declarations,
7–10px sizes, 450/550/650 weights, varying responsive font sizes, and monospace
on ordinary UI copy. Existing readability overrides corrected some earlier
rules, but the cascade still had conflicting definitions. Those declarations
were consolidated into `typography.css`; `styles.css` retains layout, spacing,
colors and its decorative zero line height.

The current cool-slate console separates blue interactive controls from green
healthy observations and includes critical, high, warning, info and suppressed
foreground/background/border tokens in both themes. `console.css` declares the
cascade layers before importing feature layouts, centralized typography and
accessibility/density rules. Technical strings can wrap anywhere outside
scrollable exact-value tables; prose uses normal word boundaries.

## Tokens and component roles

The existing `tokens.css` owns the primitive and semantic tokens. Sizes use rem,
with the equivalent px values below at the browser's default 16px root. The
application does not set a reduced root size. Existing `--font`, `--mono` and
`--text-*` aliases resolve to the same system.

| Role token | Default size | Weight | Leading |
| --- | --- | --- | --- |
| `--type-display` | 36px | 600 | 1.25 |
| `--type-page-title` | 24px | 600 | 1.25 |
| `--type-section-title` | 18px | 600 | 1.25 |
| `--type-subsection` | 15px | 600 | 1.25 |
| `--type-component-title` | 14px | 600 | 1.25 |
| `--type-body` | 13px | 400 | 1.5 |
| `--type-body-emphasized` | 13px | 500 | 1.5 |
| `--type-navigation` | 13px | 500 | 1.5 |
| `--type-table` | 13px | 400 | 1.4 |
| `--type-table-header` | 12px | 600 | 1.4 |
| `--type-secondary` | 12px | 400 | 1.5 |
| `--type-metadata` | 11px | 500 | 1.4 |
| `--type-button` | 13px | 500 | 1.5 |
| `--type-kpi` | 28–36px fluid | 600 | 1.25 |
| `--type-code` | 12px | 400 | 1.6 |

Brand lettering retains its existing bold role. Component heading levels stay
semantic: an h2 in a small panel uses the component-title role, rather than
becoming an 18px page section. Technical content inside tables uses table leading;
standalone code/diagnostic output uses 1.6. Arabic body, headings and tables use
1.8, 1.5 and 1.7 respectively to allow shaping and diacritics.

Inter serves descriptive UI text with tabular numerals and cv05/cv08 character
disambiguation. JetBrains Mono serves KPI values, code, technical identifiers,
IP addresses, measurement
values, explicit time elements, numeric rules JSON and generated configuration.
Code ligatures are disabled to keep operators and network syntax unambiguous.
Table names, states, owners and descriptive columns stay sans serif. Runbook
prose uses Inter even when rendered in a preformatted block.

## Application coverage

| Requested area | Existing implementation covered |
| --- | --- |
| Shell / sidebar / navigation | Brand, workspace chooser, preferences, identity, breadcrumb, footer, nav items and subitems |
| Command center / dashboards | Counters, priority faults, evidence, ownership, service attention and recent changes |
| Inventory | ResourceTable, discovery review, batch import, device addresses, source IDs and long names |
| Monitoring / telemetry | Collectors, metric conditions, template library, asset coverage, coverage history and monitoring timeline |
| Alerts / incidents / problems | Queue, bulk triage, investigation, response cockpit, major incident, readiness and problem management |
| Change management | Existing maintenance planning and expiry forms; no separate change-management application exists |
| On-call / escalation | Calendars, replacement review, routes, paging reconciliation and deadlines |
| Service management | Service context, asset relationships and priority matrix |
| Reporting / analytics | Operational reports, report metrics, report tables and provenance |
| Configuration / administration | Collector configuration, classification policies, template governance, retention and workspace lifecycle |
| Authentication | Existing local/OIDC sign-in, account/password controls and branding |
| Dialogs / forms / tables | Shared modal, command palette, resource forms, secondary help, error copy, semantic table headers and cells |
| Empty / error / notification states | Shared empty/loading states, warnings, form errors, toast and retained-evidence banners |
| Terminal / diagnostics | Existing evidence, credential and generated TOML/JSON blocks; no standalone terminal emulator is present |

The final source audit counts 101 explicitly isolated timestamp render sites and
111 explicit technical spans. Source-only numbers do not establish browser
rendering or a complete operational workflow acceptance result.

## Arabic, bidirectional text and accessibility

Arabic is selected by `lang="ar"` or an Arabic language subtag, with IBM Plex Sans
Arabic first in the stack and bundled Cairo next. Explicit language boundaries
recompute typography tokens; a nested `lang="en"` returns to Inter. Arabic glyphs
also fall back correctly in otherwise English UI text.

The existing RTL layout preview remains independent of font selection. An
English page remains Inter when its direction is switched. Initial Arabic
document language selects the existing RTL layout. A language-attribute observer
synchronizes the existing shell direction when an external locale integration
changes document language at runtime. No translated locale picker or translation
catalog was added. A future locale integration must set document language and
HTML direction together; the shell follows Arabic language changes.

IP addresses, technical inputs, code, timestamps and identifiers use LTR
isolation. Dynamic inventory names use automatic direction. Technical strings
retain punctuation and source order inside Arabic paragraphs. RTL table and
navigation text align to the logical start; the existing 195px sidebar breakpoint
now has matching RTL content offsets.

All essential type is at least 11px. Long inventory text wraps, identifiers have
wrap opportunities, and tables retain their own horizontal scroll. The short
audit reference retains its full ID in both its accessible name and tooltip.
Browser zoom/preferred font size can scale rem tokens. Keyboard focus, semantic
headings, table scopes, labels, dialog focus handling and live regions remain.
Severity still includes text, icons/dots and color rather than weight alone. The
decorative slash in page titles is now hidden from assistive technology.

Twenty-one selected essential-text color pairs passed the 4.5:1 contrast
calculation across dark/light surfaces. This is a token/palette calculation,
not a full rendered WCAG audit. Light dim text is mapped to the existing muted
color on the relevant essential labels; dark palette values were preserved.

## Files created and modified

Created:

- `frontend/src/fonts.css`, `frontend/src/typography.css`.
- 29 WOFF2 files, `inter-OFL.txt`, `jetbrains-mono-OFL.txt`, `cairo-OFL.txt`,
  `manifest.json` and `README.md` under `frontend/public/fonts/`.
- `frontend/tests/typography.test.mjs`.
- `scripts/check-font-rendering.py`.
- This report and the typography verification artifacts.

Modified infrastructure:

- `frontend/src/tokens.css`, `frontend/src/styles.css`, `frontend/src/main.tsx`.
- `frontend/index.html`, `package.json`, `scripts/check-console-assets.mjs`.
- `frontend/e2e/console.spec.ts`, `frontend/public/fonts/OFL.txt`.
- Current font references in `docs/BRAND_IDENTITY.md`,
  `docs/OPERATOR_EXPERIENCE.md` and `docs/UI_ACCEPTANCE.md`.

Modified presentation in existing components:

- `App.tsx`, `AssetCoveragePanel.tsx`, `BulkAlertTriage.tsx`.
- `CollectorPanel.tsx`, `CollectorReplayPanel.tsx`, `CommandCenter.tsx`.
- `CoverageHistoryPanel.tsx`, `InventoryPanels.tsx`, `InventoryBatchPanel.tsx`.
- `MajorIncidentPanel.tsx`, `MetricConditions.tsx`, `MonitoringTemplateLibrary.tsx`.
- `MonitoringTimelinePanel.tsx`, `OncallCalendarPanel.tsx`, `OncallReplacementPanel.tsx`.
- `OperationalPanels.tsx`, `PagingReconciliationPanel.tsx`, `ProblemManagementPanel.tsx`.
- `ResponseCockpit.tsx`, `RetentionPanel.tsx`, `ServiceContextPanel.tsx`.

Components without individual changes inherit the shared roles. Timestamp edits
wrap existing rendered values in semantic bdi elements; formatting and backend
business logic are unchanged.

## Historical initial verification (superseded by UI-UX-003)

See [the verification result](../artifacts/verification/typography/results.json)
for commands and actual outcomes, and [the font inventory](../frontend/public/fonts/README.md)
for licensing, provenance and the strict Arabic gate.

Completed checks include typography lint, TypeScript, production build, source/
built asset byte identity, WOFF2 headers/checksums/licenses, 78 frontend tests,
Playwright test discovery and seven native font/shaping cases. Native rendering
loaded all 29 WOFF2 faces through FreeType, unpacked temporary SFNTs for Pango,
checked zero missing glyphs and verified that every rendered run came from a
bundled face. Mixed Arabic/technical runs had the expected odd/even bidi levels.
Only temporary native test copies were converted; packaged fonts are unchanged.

The attempted Playwright run failed before tests started because its development
server could not bind a socket in this environment. Native Chrome independently
failed with `setsockopt: Operation not permitted`. Therefore browser font loading,
light/dark screenshots, zoom/reflow, all-module visual inspection, dialogs,
keyboard interaction, screen-reader behavior and responsive layouts remain
unverified. The three new browser cases are discoverable, but have not passed.
They exercise blocked external requests, loaded font faces, dense IPv6 inventory,
themes, density, Arabic boundaries, 320–1920px widths and rem scaling.

The definition of done remains open for genuine IBM Plex Sans Arabic packaging
and actual browser qualification. The strict Arabic gate intentionally fails.
Arabic localization, native-speaker review and a locale selection flow remain
future integration work; this change prepares typography and bidi infrastructure.
No full WCAG conformance or complete application-offline behavior is claimed.

## Operator audit follow-up (UI-UX-003)

Buttons use 13px medium text; table headers use 12px semibold text and subtle
tracking. Dense desktop targets are 28–32px with 6px/10px cells; comfortable and
coarse-pointer modes retain 44px targets. Touch inputs use at least 16px to avoid
iOS focus zoom. Inline code/time remains inline. Wallboard KPI/title/metadata
scales are 56–80px / 22–28px / 16–18px using clamp(). The production entry point
preloads normal Latin Inter and JetBrains Mono. The existing backend no-store policy for WOFF2 remains a separately deferred
backend follow-up. See [plan](plans/OPERATOR-UX-003.md) for acceptance scope.
