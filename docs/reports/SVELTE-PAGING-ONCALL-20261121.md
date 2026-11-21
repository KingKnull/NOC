# Svelte paging and on-call continuation — 21 November 2026

## Outcome and boundary

Implementation: **IMPLEMENTED for the bounded ordinary-duty/paging continuation**;
the full UI-015 migration remains **IN_PROGRESS**. Verification: **PASSED** for
the component/unit, isolated production-browser and existing backend contract
checks below. Qualification: **UNQUALIFIED** for installed paging delivery,
PostgreSQL persistence/concurrency, real responder commissioning and production.
Blocker: **NONE** for this bounded increment.

This restores three served Svelte routes: Paging outbox, On-call coverage and
Paging routes. All product reads and writes use existing authorized Go APIs.
No backend, schema, worker, gateway, collector, credential or deployment was
changed by this increment. No operational configuration writes were sent to the
local installation. Test records, responders and screenshots are fixtures.

## Implemented behavior

- **Outbox:** scoped search and site selection; cursor navigation; current
  notification version; recorded attempts, deadline and acknowledgement state;
  separate current/retired delivery revisions; gateway acceptance versus
  gateway-reported delivery versus human engagement; paged retained events.
  A missing event or unbound historical reference does not establish delivery.
- **On-call:** explicit UTC day bounds with a seven-day or 31-day horizon;
  primary/secondary at the server evaluation clock; approved occurrences,
  coverage gaps, ambiguous duty and unavailable responders. Daily bars show
  returned interval duration, with exact textual interval/state alternatives.
  Membership and gateway readiness are not inferred from scheduled duty.
- **Coordination controls:** propose ordinary absolute shifts using two
  distinct current eligible responders; propose gateway-owned primary/fallback
  routes and acknowledgement timeout; review current stored configuration;
  independent approval and explicit cancellation review. Every action binds
  the current record version, CSRF and stable submission identity. A confirmed
  response is followed by an authorized current-record read before success.
  Unconfirmed submissions retain their exact payload/key for explicit retry;
  conflicts, malformed replies and failed read-backs do not report success.
- **Route integrity:** exclusive Svelte route branches replace duplicate views
  hidden with CSS. Shared headers and errors remain visible. Route and
  authority keys unmount stale workspaces; aborted/superseded shell reads cannot
  replace the selected workspace. Inactive snapshots and refused permission
  disable configuration. Closed mobile navigation is hidden from focus, supports
  Escape and exposes expanded state. Desktop content starts at the top of its
  grid instead of centering vertically beside the long navigation.

The shared request type now correctly permits structured JSON bodies without
intersecting them with `RequestInit.body`. A pre-existing non-void textarea
closing-tag warning was corrected without changing detector settings or actions.
The service list now requests supported `sort=updated`, replacing the unsupported
`sort=name` found during contract inspection.

## Verification and evidence

Environment: Node 26.13.0, installed Chrome 157.0.8103.78, Linux. The Go runner
uses the backend module's selected Go 1.26.0 toolchain. The isolated production preview
uses port 9263 and aborts all unknown fixture API requests; no test falls through
to an operating backend.

| Check | Actual result and scope |
| --- | --- |
| `npm --prefix frontend run check` | Passed; TypeScript module check |
| `npm --prefix frontend test` | 38 passed, zero failures/skips; nine new paging/duty tests include actual parsing, bounds, scope, confirmation, request headers and Svelte compilation |
| `npm --prefix frontend run build` | Passed; Svelte production compilation and Vite bundling |
| Current Chromium suite | 53 passed, zero failures/skips; 19 paging/duty cases plus existing explorer, rule, detector and neighboring route regressions |
| Accessibility/layout | No serious/critical axe violations in the covered main workspace; keyboard proposal and mobile navigation/Escape; 390px layout without document overflow; 1280px top alignment and seven-column coverage; desktop/mobile screenshots inspected |
| Existing Go handler contracts | Nine top-level tests, 13 pass events including subtests, zero failures/skips; in-memory API scope/version/independent approval, overlap/invalid-route rejection, calendar scope/ambiguity/budget, paging history/authorization/retired callbacks and uncertain acceptance |
| `git diff --check` | Passed |

Chromium command:

```sh
PATH=/home/maverick/.local/share/mise/installs/node/26.13.0/bin:$PATH \
NOC_UI_PORT=9263 NOC_UI_PRODUCTION=1 NOC_UI_VIDEO=off \
NOC_CHROME_BIN=/usr/bin/google-chrome \
NOC_UI_OUTPUT_DIR=../artifacts/verification/svelte-duty-20261121/regression \
npm --prefix frontend run e2e -- --workers=2
```

Backend command, from `backend/`:

```sh
PATH=/usr/local/go/bin:$PATH go test ./internal/platform \
  -run '^(TestOncallCreationApprovalScopeAndOverlap|TestRouteApprovalRejectsOverlapURLDestinationsAndScopedGlobalCoverage|TestCalendarProjectionUsesSitePrecedenceGapsAndCurrentAuthority|TestCalendarProjectionRejectsAmbiguityAndOversizedResults|TestPagingEvidence.*)$' \
  -count=1 -v
```

Relevant files: `frontend/src-svelte/DutyWorkspace.svelte`, `PagingEvidence.svelte`,
`duty.ts`, `App.svelte`, `api.ts`, `app.css`, `frontend/tests/duty.test.mjs` and
`frontend/e2e/svelte-duty.spec.ts`. Retained local evidence is under
`artifacts/verification/svelte-duty-20261121/`, including fixture screenshots
`oncall-desktop.png` and `oncall-mobile.png` and a source/check manifest.

Initial runs exposed ambiguous select labels, test selector ambiguities,
offscreen focusable mobile navigation, vertical centering and a conflicting
generic form-field class. These were corrected before the passing final run;
no failed cases were disabled or security requirements relaxed. The earlier
"Chromium unavailable" migration limitation is superseded by the installed
Chrome run above, not by a browser download or dependency change.

## Remaining migration work

Recurring-shift proposal/editing, replacement gap-impact review/withdrawal,
notification reconciliation/acknowledgement controls, gateway test/simulation
and real delivery commissioning are not completed by this continuation. Existing
recurrence and replacement records remain visible; the ordinary form blocks
replacement actions instead of bypassing their separate contract.

Continue with shift handover and maintenance, then the remaining governance,
discovery, dashboard-builder and route/action parity. Earlier service/topology,
response and wallboard prototypes still require exact response-projection and
metric-completeness review before operational acceptance. Retain the prior-console
archive until feature parity and representative installed acceptance are proven.
Neither successful fixtures nor the presence of navigation establishes completion
of all 44 audited screens.
