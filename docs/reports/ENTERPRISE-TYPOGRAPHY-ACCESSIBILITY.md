# Enterprise typography accessibility and operator review

Date: 17 November 2026. Scope: UI-TYPE-002, React 19/Vite console. This is an
independent agent engineering review and an executed native accessibility bridge
probe. It is not independent human operator acceptance or a screen-reader user's
speech/braille assessment. [Main audit](ENTERPRISE-TYPOGRAPHY.md).

## Executed engineering review

The existing `http://127.0.0.1:9258` console uses real local-auth API reads and
explicitly non-training PostgreSQL workspace snapshots. Both available active
workspaces initially contain no assets, collectors or alerts. Log reads disclose
the unconfigured local log store with HTTP 503. No API fixtures, acknowledgements,
incident creation, enrollment/configuration/ingestion, original downloads or
exports were used by this review. The browser request guard allows same-origin
GET/HEAD and one login; no blocked operational request occurred. Existing login
and ordinary read/query bookkeeping retain their server audit semantics.

The initial current-console engineering run003 exits 0 with a PARTIAL evidence result:
seven keyboard/semantic flows pass and 24 WCAG-tagged scans have zero violations.
The scans cover command center, alerts, assets, metrics, logs and audit in both
themes and both LTR/RTL layouts at 1366×768 with 200% root text sizing. No document
overflow was found in this declared scope. Chrome 157.0.8103.78/Playwright/axe 4.14.0
are the executed browser tools. Seven inspected source identities were unchanged
through this run; retained identities in the result identify the precise input.

| Executed flow | Observed result |
| --- | --- |
| Skip link → main | Tab reaches visible named skip link; Enter focuses main |
| Navigation palette | Named native dialog; search is initially focused; background controls remain inert; Escape restores trigger |
| Ctrl+K and query navigation | Keyboard search, live destination count and ArrowDown/Enter navigation work |
| Log query | AX tree exposes named multiline textbox; suggestions reference existing IDs; keyboard completion and Ctrl+Enter retain query focus/value |
| Metric picker | Named expanded combobox/listbox; Escape closes suggestions and retains field focus; missing collectors remain explicit |
| Wallboard | Named modal opens with keyboard; Escape closes it and restores trigger |
| Mobile navigation | At 320px and200% text, navigation controls stay inside the opened sidebar; Tab cycles within navigation, Escape restores the trigger |

Native HTML dialogs may reach browser chrome in their Tab sequence. In the
observed palette cycle, BODY became the document's active element once while
`document.hasFocus()` was false; no background application control received focus.
Browser controls remain accessible. This is not classified as a product focus
escape. The retained run002 used an overly strict DOM containment assertion;
run001 used an incorrect exact accessible name for the navigation trigger, whose
actual name also includes its shortcut. Those reviewer failures and downstream
checks are retained separately, rather than erased or reported as product fixes.

Evidence: [run003 result](../../artifacts/typography-accessibility-20261117/run003/result.json),
[review runner](../../artifacts/typography-accessibility-20261117/review.mjs),
[AX trees and screenshots](../../artifacts/typography-accessibility-20261117/run003/).
Browser exceptions were absent; expected initial anonymous 401 and log-service 503
resource responses remain in the evidence. Populated asset/alert/metric/log
accessibility is not proven by these empty-state results.

## Executed native AT-SPI and Orca probe

Orca 48.1 and AT-SPI 2.56.2 are installed. The existing desktop AT-SPI read probe
showed a stale/missing socket warning, and no Orca process was running. An owned
probe therefore uses a separate D-Bus session, private runtime/configuration/Orca
preferences/browser profile and `GSETTINGS_BACKEND=memory`. Speech, braille,
sound and mouse review are disabled. It draws one owned Chrome window on the
existing X11 display; it does not change the user's global screen-reader settings
or replace a running user screen reader. No new dependency was installed.

The initial native002 probe exits 0/PASSED. Its accessibility bus resides inside its
private runtime directory, and the real AT-SPI tree exposes 458 command-center
nodes, 240 palette nodes and 327 log-query nodes, including document/landmark,
heading, named native dialog, query entry/listbox and status roles. Orca starts
on this bus and processes the owned browser's accessibility events; it exits 0.
The browser and Orca are closed, and a `/proc` scan finds no remaining process
with that owned runtime marker. The initial native001 attempt refused a bus
outside the private runtime before starting Orca; configuring isolation on the
D-Bus daemon's environment corrected the probe setup. These are harness changes.

This proves executed native accessibility exposure and screen-reader engine
compatibility in the declared local empty/error interface scope. It does not prove
spoken pronunciation, useful announcement timing, browse-mode task completion,
braille rendering, or subjective/operator readability. No human participant
listened or approved the interface. Native tree capture omits password values.

Evidence: [native result](../../artifacts/typography-accessibility-20261117/native002/result.json),
[AT-SPI trees and Orca debug trace](../../artifacts/typography-accessibility-20261117/native002/),
[isolated native runner](../../artifacts/typography-accessibility-20261117/native-review.mjs).

## Actual-host populated review

The owned console at `http://127.0.0.1:39649` uses a private authenticated session
and the commissioned local workspace `10000000-0000-4000-8000-000000000001`.
This environment contains one real local host (`debian`,192.168.97.47), two
connectors, actual collected CPU measurements and 112 durably ingested CPU log
lines, with 100 stored events returned to the table. One deliberately low CPU
threshold creates a labeled exercise alert. These are actual host measurements
and persisted API/store reads. The exercise is not production or a representative
multi-device/busy-alert workload. This reviewer requests no operational mutations;
ordinary reads/query bookkeeping may retain normal server audit semantics.

The populated001 run retained nine passing keyboard checks and 17 of 24 route
scans before a Chrome full-document raster failed on a roughly 92,000px log page.
It confirmed two product defects: closing asset investigation lost its opener
focus, and eight long log facet values scrolled independently without keyboard
focus. The metric readout failure was a reviewer omission of the required
**Run query** action. The runner now submits that action and takes viewport
screenshots; full browser AX trees and independent document/row geometry remain
captured. [Initial populated summary](../../artifacts/typography-accessibility-20261117/populated001/summary.json).

The subsequent populated002 run used final-v3 resources `index-Cv_Fvarf.js` and
`index-B4l3rklb.css`. All24 route/theme/direction scans had zero WCAG-tagged
violations or document overflow. Asset close restoration passed. It displayed 31
exact CPU readings,100 stored log rows and one exercise alert. Eight additional
actual device/log-detail scans found two further product defects: device coverage
values inherited dark-only colors in the light theme (1.4:1/2.36:1 contrast), and
the full long log message scrolled without keyboard focus semantics in both
themes/directions. The later log Escape check failed because the newly added
preference scans had moved reviewer focus outside the drawer; the runner now
refocuses its close control before Escape. This harness omission is distinguished
from the two product findings. [Retained v3 summary](../../artifacts/typography-accessibility-20261117/populated002/summary.json).

The corrected-v4 populated004 run exits 0 with `PARTIAL` overall evidence and
`PASSED` for its declared technical scope: all 11 keyboard flows pass, and all 24
route plus8 actual-detail WCAG-tagged scans have zero violations or document
overflow. Eleven inspected frontend source identities remain unchanged during
this run. The exact served resources are `index-9GqoY1dT.js` and
`index-U2n4cg6b.css`, matching the implementation agent's staged build. The
intervening populated003 failure is retained: its exact nested-select label
assertion failed when choosing24h; partial label matching corrects the reviewer
selector without changing product source.

| Actual final technical check | Observed result |
| --- | --- |
| Asset investigation close | Returns keyboard focus to the originating record |
| Device coverage panel at 200%, both themes and directions | All4 scans pass; light-theme coverage contrast corrected |
| Exercise alert | Keyboard select/unselect passes; one actual exercise record |
| Log detail at 200%, both themes and directions | All4 scans pass; full message is a named keyboard scrolling region |
| Log drawer close | Escape with focus inside drawer restores originating message opener |
| Log table keyboard End at 320px | All100 rows retained;497px scrolling region; column header remains inside region at bottom |
| Measured CPU query | Explicit24h window; one exact returned reading in populated004; keyboard slider retains focus |
| Audit table | 200 returned audit rows |
| Browser errors/request guard | No JavaScript exceptions or blocked operational requests; two telemetry 503 resource errors retained |

The 24h choice preserves actual collected history in a supported query window.
The backend currently has a separately diagnosed cached query-window timestamp
alignment/strict-bound-validation limitation that can return telemetry 503. It is
not repaired by typography changes, hidden, counted as a browser pass, or
replaced with generated data. Only one evaluation point was returned in the
selected series during populated004; that run does not prove multi-point temporal
navigation. The later native004 query returns two points as collection continues.
Neither result establishes busy dashboard capacity, source sampling intervals,
current health or production qualification.

Evidence: [final populated summary](../../artifacts/typography-accessibility-20261117/populated004/summary.json),
[complete results/AX/screenshots](../../artifacts/typography-accessibility-20261117/populated004/),
[retained reviewer selector failure](../../artifacts/typography-accessibility-20261117/populated003/summary.json).
A real-data contrast comparison is available in
[before device detail](../../artifacts/typography-accessibility-20261117/populated002/actual-device-detail-light-200.png)
and [after device detail](../../artifacts/typography-accessibility-20261117/populated004/actual-device-detail-light-200.png).
This reviewer changes only this report and its evidence/tooling; product fixes
are owned by the implementation agent.

## Executed native review of actual data

Native003 and the additional exact-table native004 probes both exit0/PASSED
against the corrected-v4 owned console. Native004 opens Exact readings with
keyboard, focuses its named scrolling region and captures the actual AT-SPI
table, columns and units. It then opens a stored event and focuses the named
full-message region. This corrects the earlier probe's limited coverage of the
collapsed exact-reading table. Its six native snapshots expose 513 command-center,
240 palette,376 slider,403 exact-table,2353 log-query and 2421 log-detail nodes.
The observed focused native roles include query completion, Inspect reading,
Exact metric readings and Full log event message. Two exact CPU evaluation
readings and 100 stored log rows are present in this later run.

Native004's private AT-SPI bus, memory-only GSettings and disabled speech/braille
remain isolated as described above. Orca exits 0 and its trace contains 3989
Chrome/focus/text-related matches. Separate `/proc` checks after native003 and
native004 find no remaining process with either owned runtime marker. Trees are
bounded to 6000 nodes, depth 18 and 100 children per node; the largest observed
capture is 2421 nodes. Browser AX captures provide the separate broader tree
record. This executed native bridge/engine evidence does not replace human
speech/braille, pronunciation, announcement-timing or task judgment.

Evidence: [final native summary](../../artifacts/typography-accessibility-20261117/native004/summary.json),
[native trees/Orca trace](../../artifacts/typography-accessibility-20261117/native004/),
[native003 result](../../artifacts/typography-accessibility-20261117/native003/result.json),
[owned-process cleanup](../../artifacts/typography-accessibility-20261117/native004/cleanup.json),
[artifact identities](../../artifacts/typography-accessibility-20261117/manifest.json).
Per-run runner copies preserve the expanded executed helper versions; the current
manifest supersedes the initial provisional helper hashes. Initial failure and
empty-state evidence remain intact.

## Final v5 repeat

After the final control/detail reflow and constant-series tick adjustments,
fresh populated005 and native005 runs use served `index-Fj_YZZQs.js` and
`index-C-WFoRoV.css`. Populated005 exits 0 with `PARTIAL` overall evidence and
`PASSED` for the declared technical scope: 11/11 keyboard flows and all 24 route
plus 8 actual-detail scans pass with zero WCAG-tagged violations or document
overflow. All 11 inspected frontend source identities stay unchanged during the
run. The results contain 100 stored log rows, one exercise alert, 200 audit rows
and two exact CPU evaluation readings in the explicit 24h query window. Keyboard
End still preserves all 100 log rows and the sticky header inside the 497px
scrolling region. No JavaScript exceptions or blocked operational requests occur;
four backend telemetry 503 resource responses remain a separate recorded
operational limitation.

Native005 exits 0/PASSED, with the same six native roles/trees and named focused
slider, exact-reading table and full event-message region verified above. Its
query has two exact readings and 100 stored log rows. Orca exits 0; the retained
trace has 3803 Chrome/focus/text matches. A separate owned-runtime `/proc` check
finds no remaining process. Speech/braille stay disabled. The v4 report byte copy,
manifest, results and artifacts are retained; this repeat adds current v5
evidence and changes no human acceptance outcome.

Current evidence: [populated005 summary](../../artifacts/typography-accessibility-20261117/populated005/summary.json),
[route/detail AX trees and screenshots](../../artifacts/typography-accessibility-20261117/populated005/),
[native005 summary](../../artifacts/typography-accessibility-20261117/native005/summary.json),
[native trees/Orca trace/cleanup](../../artifacts/typography-accessibility-20261117/native005/).

## Human operator and screen-reader acceptance worksheet

Use a commissioned permitted workspace with real assets, collected measurements,
stored log events and active/recovered alerts. Keep the run read-only: open,
search, sort, select, resize and inspect; do not acknowledge, change configuration,
create incidents or download protected originals. Required participants are an
operator who did not implement this change and a screen-reader user/reviewer.
One person may hold both roles if the accountable acceptance policy permits it.

Record participant name/role, date, environment and source/evidence revision,
browser/OS, screen reader/version, speech language/voice or braille device,
workspace/site permission scope, theme, viewport and text/zoom settings. Essential
operational values must be judged at 1366×768 as well as the larger workstation
resolutions. Test both100/200% text and dark/light themes. Fill each outcome with
PASS, FAIL or NOT_RUN plus observed wording/task result; attach issue/evidence IDs
for a failure. No row is pre-approved by this engineering report.

| Task and expected judgment | Human outcome/evidence |
| --- | --- |
| Reach main from the skip link, identify the current workspace/page and distinguish navigation from operational content | NOT_RUN — participant not yet recorded |
| Navigate by landmarks/headings and explain page/section/card hierarchy without relying on visual position | NOT_RUN |
| Open/close the palette and wallboard with keyboard; confirm modal name, focus, Escape and restoration are clear | NOT_RUN |
| Traverse a populated alert queue, hear column headings/state/owner/deadline, distinguish critical/recovered/stale records without color | NOT_RUN |
| Select/unselect one alert without acknowledging it; confirm selection count and controls are announced without ambiguity | NOT_RUN |
| Open a real device, identify complete IP/hostname/interface/technical ID and return to the originating record | NOT_RUN |
| Search stored logs with multiline query/suggestions; hear selected completion, query status and exact accessible labels | NOT_RUN |
| Read a real log event, distinguish event and received UTC clocks, inspect message punctuation/identifiers, close and recover opener focus | NOT_RUN |
| Reach horizontally hidden log/table columns with keyboard at the smaller viewport and confirm complete evidence remains available | NOT_RUN |
| Inspect a measured chart using the slider and exact-reading table; correctly identify value, unit, precision, clock and missing/stale uncertainty | NOT_RUN |
| Type during background updates; verify focus/value stay stable and announcements are useful without repeatedly interrupting speech | NOT_RUN |
| At200% and both themes, complete those tasks without overlapping/clipped essential text or lost controls; review Arabic fallback if required | NOT_RUN |

The user deferred the human review (“later will do that”). These rows remain
NOT_RUN; no participant request is repeated and no agent judgment is substituted.
Operator decision: NOT_RUN — user-deferred. Screen-reader decision: NOT_RUN — user-deferred. Accountable approver,
accepted scope, exceptions and remaining issues: not yet recorded. A sub-agent's
review or an executed Orca process cannot replace these judgments.

Implementation: `IMPLEMENTED` for review tooling/worksheet. Verification:
`PASSED` for the declared 11 keyboard flows, 32 actual-state WCAG-tagged
AX/contrast/reflow scans and native AT-SPI/Orca-engine scopes; `PARTIAL` for
broader operational/human acceptance. Qualification: `UNQUALIFIED` for independent
human or production acceptance. Blocker for human qualification: user-deferred
participant review. Representative multi-device/busy-alert operation and the
separate telemetry 503 backend limitation remain outside this declared passing
scope. Next: preserve the recorded engineering evidence, track the backend query
limitation in the existing task records, then complete the user-deferred operator
and speech/braille worksheet when accountable participants are available.
