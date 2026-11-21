# UI-LOG-011 — Log explorer refinement

The 20 November React implementation below is historical under ADR-050. The
[21 November active Svelte continuation](#active-svelte-explorer-continuation--21-november-2026)
records the current bounded implementation and its separate evidence; historical
feature coverage must not be read as full current-console parity.

20 November 2026. Implementation **IMPLEMENTED**; frontend verification
**PASSED**; installed/production qualification **UNQUALIFIED**; blocker **NONE**.

The existing React 19/Vite explorer retains its dark surfaces, teal primary search,
active tabs and toggles. The direction is a quiet operational workspace with
compact status and restrained technical typography. No external component
inspiration or new framework/dependency was used.

The page now has a 24px title, 16px section headings, 13px body/technical data and
12px explorer metadata. All messages, timestamps, IPs and path previews use the
existing local monospace font. Two-line message previews open the complete event
in the existing drawer; path tokens remain together. Field distributions keep
complete values, clamp previews and offer independent keyboard-accessible expand
controls, even when a value cannot be used as a filter.

The duplicate module tab and trailing title slash are removed. Connection,
automatic refresh, stream controls, one global clock and duty share the top-right
status bar. Workspace/index snapshot timestamps remain available on hover;
disconnection remains visible there without a duplicated banner/clock. The result
summary combines exact count, duration and calculated page count, with explicit
unknown/incomplete outcomes. Applied interval/order metadata remains available
in a disclosure. Pagination is grouped under the bounded table. Host cells show
source and hostname on one line without an em-dash placeholder. Empty or unknown
parse states never become an “all parsed” success claim.

The histogram fills its available width using the same real bins and severity
values, uses more of the plot for bars, and adds gridlines and baseline axes.
Its SVG viewport is 100px instead of 130px, with tighter heading/legend/axis
spacing. Pointer narrowing and equivalent interval buttons are preserved.
Neutral outlined export/save actions, raised secondary contrast, 4% error/warning
row tints, row hover and visible keyboard focus complete the refinement. Cards use
8px radii and 24px insets. The multiline query editor now uses its native textbox
semantics with suggestions; Fields is a level-two heading.

## Verification and evidence

All commands ran locally using Node 24.16.0. Browser checks used the production
Vite build and installed Google Chrome 157.0.8103.78 on a disposable port 9361;
this is fixture evidence, not installed telemetry or production acceptance.

| Check | Actual result |
| --- | --- |
| `npm --prefix frontend run check` | PASS, TypeScript |
| `npm --prefix frontend run build` | PASS, final TypeScript/production build |
| `node --test --test-isolation=none frontend/tests/*.test.mjs` | PASS, 290 tests, zero skips/failures |
| `node scripts/check-console-assets.mjs --dist` | PASS, typography and 21 local WOFF2 integrity/license/production checks |
| `npm --prefix frontend run e2e -- --workers=2 log-intelligence.spec.ts log-density.spec.ts operator-exploration.spec.ts` with documented environment | PASS, 38 Chromium tests, zero skips/failures |
| `git diff --check` | PASS for the final implementation |

Browser coverage includes dark/light desktop/mobile and 200% text density;
keyboard scroll/detail restoration, query/filter/export permissions, retained
original access denial, streaming/freeze/custody, cursor/as-of paging, histogram
intervals, truthful parsing states, full path/value retention, focus and Axe scans.
The retained visual case contains explicitly named fixture events and counts.

[Desktop capture](../../artifacts/verification/log-explorer-20261120/explorer-desktop.png),
[mobile capture](../../artifacts/verification/log-explorer-20261120/explorer-mobile.png),
[source/result manifest](../../artifacts/verification/log-explorer-20261120/summary.json)
and [plan](../plans/LOG-EXPLORER-REFINEMENT.md) retain the scope.

Earlier browser attempts exposed renamed-label/selector assumptions, a field-value
sort assumption, native focus-visible modality, unsupported existing textarea
combobox semantics and a skipped heading level. They are retained as failed
attempts; final checks passed after correction. The initial default isolated Node
run reported files rather than declared test cases, so the recorded full suite
uses `--test-isolation=none`. Two full-suite failures (the old combobox expectation
and a component-local hex color) were corrected to native query semantics and the
existing centralized token policy. No checks were weakened or skipped.

Concurrent work was present initially and the shared repository HEAD advanced
from `2de6816` to `3a79b53` while this work ran, including an external commit of
some initial refinement files. Current files were preserved and rechecked; this
session did not reset, publish, deploy or operate production services. There is no
backend/API/schema/migration/data/dependency change. Backend suites were not
required for this visual scope. Human review with representative installed data
is the next separately authorized action.

## Active Svelte explorer continuation — 21 November 2026

Implementation **IMPLEMENTED**; verification **PASSED** for the bounded scope
here; full migration/operational detection/production qualification
**UNQUALIFIED**; blocker **NONE**. This continues the original log-workflow task
on the existing active Svelte entrypoint, preserving concurrent migration work.

The active explorer uses the existing search API with explicit query, relative
or custom interval (maximum 31 days), order, case setting and 50/100/200-row pages.
Unsubmitted edits remain separate from the applied result. Next/Previous preserve
the exact UTC interval, flags and receipt cutoff; malformed or changed-cutoff
replies fail visibly. Counts distinguish rows shown, exact matching totals,
unmeasured totals and incomplete results. Host/source/severity pivots use quoted
values and preserve applied bounds. Message expansion renders untrusted content
as text with shared technical-font tokens.

Ten-second refresh rolls only the applied relative interval on the first page.
It pauses for message/detail inspection, hidden/offline state, pagination and
draft edits. Aborted or old-scope responses cannot repopulate the explorer.
The native detail dialog reads the masked `/logs/events/{id}` projection and
restores focus on close. Admin/lead/auditor original controls call the separate
audited `/original` API only on explicit request. Responses are event-bound,
SHA-256 checked and preview-bounded; originals are cleared before another read,
after denial, on close and on scope destruction, without persistent UI storage.
Checksum consistency does not prove source truth or recovery.

| Executed check | Outcome |
| --- | --- |
| `npm --prefix frontend run check` | PASS, final TypeScript |
| `npm --prefix frontend test` | PASS,20 tests/zero failures or skips;9 new search/component checks |
| `npm --prefix frontend run build` | PASS, production build/zero component accessibility warnings |
| Production Chromium: shell, rules and explorer, one worker | PASS,20 cases/zero failures or skips:11 explorer,8 rules,1 shell |
| Actual authenticated local masked search | PASS,100 rows/page from 303,377 exact matches; Next/Previous preserved applied parameters and receipt cutoff |
| Actual rule-record preservation | PASS,33 records unchanged before/after the local search check |

Browser tests use intercepted API fixtures that abort unknown reads. They cover
mobile keyboard scrolling, escaped messages, shared font sizing, an explorer Axe
scan, refresh/inspection pauses, stale-workspace cancellation, honest failures,
original digest mismatch/denial clearing and focus restoration. The shell case
also verifies the five existing P 0 route branches. Original-read success/denial
evidence is fixture evidence; no protected operating original was read.

The local UI used existing development authentication and actual search/index
data. Three successful reads measured 522/581/533 ms; this is point evidence, not
a load benchmark. Event messages and credentials are excluded from its manifest
and clipped control/summary captures. Search GETs produce ordinary audit and
per-user search-history records. No test logs were injected or rules activated.
The prior Enable/Disable and 19 mapped/14 unmapped ATT&CK rule page, backend
handler, package identity and compatibility archive are preserved by hashes.

Earlier attempts are retained: explorer 10/11 before correcting native-select
locators; broader 19/20 before reconciling obsolete generic-alert assertions.
A subsequent 20/20 preceded final integration review, which found the neighboring
P 0 render branch had been dropped in the explorer replacement. It was restored;
the final TypeScript/unit/build/20-case browser run includes navigation coverage.
The archived React 13 px-font/toolbar-wrapper failures remain historical failures;
the active typography and refresh controls now have independently passing tests.
This does not close enlarged-text/global accessibility or full parity acceptance.

Node 26.13.0 and local Google Chrome were used; README Node 24, Firefox/WebKit,
full backend/repository checks, detector accuracy, new actual-store finding writes,
capacity and recovery were not run or qualified. There is no backend endpoint,
schema, dependency or migration change and no service restart or deployment by
this increment. Histogram, interactive export/save, streaming and incident/evidence
handoff parity remain open. Next candidate: scope those retained contracts and
representative installed operator acceptance before further parity claims.

[Plan](../plans/SVELTE-LOG-EXPLORER-PARITY.md),
[source/results and failed attempts](../../artifacts/verification/svelte-log-explorer-20261121/summary.json),
[local metadata](../../artifacts/verification/svelte-log-explorer-20261121/live-ui-result.json),
[controls](../../artifacts/verification/svelte-log-explorer-20261121/live-search-controls.png),
[result summary](../../artifacts/verification/svelte-log-explorer-20261121/live-search-summary.png).
