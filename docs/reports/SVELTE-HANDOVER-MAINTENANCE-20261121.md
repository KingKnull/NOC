# Svelte shift handover and maintenance — 21 November 2026

## Outcome and scope

Implementation: **IMPLEMENTED for this bounded two-route continuation**;
UI-015 and the full 44-screen audit remain **IN_PROGRESS**. Verification:
**PASSED** for the component/unit, isolated browser and existing backend handler
checks below. Qualification: **UNQUALIFIED** for installed persistence,
concurrent authority changes, real shift operations and production acceptance.
Blocker: **NONE** for this continuation.

The served Svelte Shift handover and Maintenance routes now provide actual
preparation, evidence review and versioned actions through existing APIs.
The Go backend remains authoritative for capture, authorization, approval,
audit, suppression and expiry. This increment changes no backend/API/schema,
dependency, source configuration or deployed service, and sends no live
handover or maintenance writes. Browser records and screenshots are fixtures.

## Behavior and design

The existing graphite surfaces and typography are retained. The distinguishing
elements are the frozen-packet category view and the maintenance target/expiry
rail. Controls and evidence reflow for mobile and use native forms, buttons,
disclosures and keyboard focus. No external component inspiration was needed.

**Shift handover** includes scoped/paged history, analyst summary, a descriptive
incoming shift label, server-compiled packet creation and incoming-analyst
acceptance. Saved packets separate incidents, alerts, maintenance, problems,
incident commitments and corrective tasks. Category contents page locally in
groups of 20. Missing older categories remain not captured; malformed data is
unavailable rather than empty. Current bounded context and collection-gap counts
are displayed separately from captured evidence.

The site label on a handover does **not** narrow the existing backend capture:
creation freezes the current permitted membership scope. The UI states that
boundary. The incoming label is descriptive; acceptance records the signed-in
analyst, who must differ from the outgoing analyst. It does not assign authority
to a typed name or rewrite the packet. Both mutation acknowledgement and stored
read-back must preserve the same immutable captured content before success.

**Maintenance** includes a calendar of windows on the current results page,
an authorized asset search/picker with cursor navigation, a proposal form,
current ownership and exact UTC target/bounds, independent approval and explicit
cancellation review. Proposals end in the future and span at most seven days.
Site is inherited by the API from the selected asset, not supplied as an
independent user-controlled maintenance binding. Picker lookup/page changes
clear the selected target and require review again.

Stored state and evaluated window eligibility are distinct: requested,
scheduled, approved-in-progress, expired, cancelled and unverifiable intervals
are shown explicitly. Expiry is evaluated at the displayed context-read clock,
not presented as continuously live. Invalid absolute clocks stay unverified.
Expired requests cannot be approved through this UI. Requesters cannot approve
their own windows; approval is limited to lead/admin, while current operational
writers retain the existing cancellation authority.

Fault evidence remains visible. Current asset-alert routing comes from the
bounded authorized context and only attributes suppression to a window when
both routing and maintenance identity match. Security paging is not treated as
suppressed by maintenance. Eligibility, cancellation and gateway delivery are
different facts; cancellation does not undo earlier routing or promise a page.

Both routes reuse scoped record/page parsing, exclusive authority-keyed mounts
and the shared API client. Versioned actions bind the reviewed record version,
CSRF and a stable idempotency key. Unknown outcomes retain the exact submission
for explicit retry. There is no automatic write retry. Refused permissions,
conflicts, malformed acknowledgements, changed packets and failed stored reads
cannot yield a success notice. Superseded detail/picker/context reads and late
mutation replies are discarded on route/workspace changes.

## Executed verification

Environment: Linux, Node 26.13.0, installed Chrome 157.0.8103.78, backend's
module-selected Go toolchain. Production browser tests use isolated preview
port 9264; fixture routing aborts every unknown API request.

| Check | Result and limits |
| --- | --- |
| `npm --prefix frontend run check` | Passed TypeScript module check |
| `npm --prefix frontend test` | 48 passed, zero failures/skips; ten new domain/component cases |
| `npm --prefix frontend run build` | Passed Svelte compilation and Vite production build |
| Current Chromium suite | 81 passed, zero failures/skips; 28 new change-workflow cases and all existing 53 console/paging/log cases |
| Existing Go handler regressions | Seven top-level tests passed, zero failures/skips; in-memory API scope/auth, immutable handover commitments, restricted-note filtering, independent approval, absolute expiry and rerouting |
| Accessibility and layouts | No serious/critical axe violations in the covered selected handover/maintenance main workspaces; native keyboard packet expansion and cancellation review; 390px document overflow checks; inspected 1280px/390px fixture screenshots |
| `git diff --check` | Passed |

The browser cases cover successful capture/acceptance, exact asset proposals,
independent approval, operator cancellation, self-action denial, read-only roles,
unknown historical categories, local packet pagination, text escaping, expired
windows, malformed/foreign evidence, lookup target clearing, cursor filters,
permission refusal, conflicts, ambiguous retries, packet mismatch, failed
read-back and late replies after workspace changes.

The first targeted run had 23 passing cases and two test selector failures:
one matched both an action error and a permission alert; one focused the text
inside a disclosure instead of its native summary. Both selectors were fixed
without weakening behavior or accessibility requirements. The final full suite
passes all cases. Existing live-source work by other tasks was preserved.

Exact browser command:

```sh
PATH=/home/maverick/.local/share/mise/installs/node/26.13.0/bin:$PATH \
NOC_UI_PORT=9264 NOC_UI_PRODUCTION=1 NOC_UI_VIDEO=off \
NOC_CHROME_BIN=/usr/bin/google-chrome \
NOC_UI_OUTPUT_DIR=../artifacts/verification/svelte-changes-20261121/regression \
npm --prefix frontend run e2e -- --workers=2
```

Exact handler command, from `backend/`:

```sh
PATH=/usr/local/go/bin:$PATH go test ./internal/platform \
  -run '^(TestMaintenanceAbsoluteExpiryWithoutSweeperAndSelfApprovalDenied|TestMaintenanceExpiryReroutesOnceAndRecoveryCancelsPending|TestRestrictedNotesFilteredInReadsMutationResponsesAndHandovers|TestMajorIncidentWorkstreamsReviewClosureAndArchiveBlockers|TestProblemAcceptedRiskClosureRestrictedTasksAndArchiveReadiness|TestIncidentRestrictedGroupedRestorationEvidenceStaysRestricted|TestPermissionsCSRFRevocationAndSessionCookie)$' \
  -count=1 -v
```

Relevant source: `frontend/src-svelte/ChangeWorkspace.svelte`, `changes.ts`,
`HandoverPacket.svelte`, `MaintenanceAssetPicker.svelte` and `App.svelte`.
Tests: `frontend/tests/changes.test.mjs` and
`frontend/e2e/svelte-changes.spec.ts`. Local logs, source SHA-256 identities,
browser outputs and fixture screenshots are under
`artifacts/verification/svelte-changes-20261121/`.

## Remaining work and next action

Live context is bounded to at most 200 returned records per collection; history
and asset lookups use 50-record pages. The calendar is explicitly a projection
of the loaded history page. Frozen packets retain their actual captured content
but are filtered by current permitted audience/sites when read. None of those
surfaces establishes whole-estate completeness or a replayable historical query.

The existing packet contract does not capture collector failures or a complete
change/audit ledger. Current collection gaps are separate live context. A full
before/after maintenance health comparison and dedicated immutable audit ledger
are not provided by this continuation. Representative installed identity,
PostgreSQL/persistence, suppression workers, gateway and operator acceptance
still require qualification; Firefox/WebKit and all-screen accessibility were
not run.

Next: reconcile the earlier Command Center/wallboard projection and completeness
contracts before further operational acceptance, then continue discovery,
dashboard-builder, templates and governance route/action parity. Keep the
prior-console archive until functional parity and representative acceptance are
proven. Navigation coverage alone does not complete the audit.
