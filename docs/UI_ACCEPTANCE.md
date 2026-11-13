# Console UI acceptance

This checklist is the release boundary for the AETHER ATLAS operator console.
The TypeScript check and Vite build prove that the console compiles; they do
not prove that an operator can use it safely.

## Implemented in the console

- Local Inter and JetBrains Mono assets; no CDN font dependency. Cairo Arabic is an explicit fallback; IBM Plex Sans Arabic remains an open requirement. See [typography status](TYPOGRAPHY.md).
- Readable operational type scale and 44px interactive targets.
- Skip-to-content link, labelled tables and native labelled dialogs.
- Keyboard `/` search and platform-aware `Ctrl K`/`⌘ K` command shortcut.
- Mobile navigation scrim, Escape closing and focus restoration for dialogs.
- Command-center attention counters and highest-priority response record.
- Personal query views separated by account and workspace in this browser; complete query restore clears previous selection and paging. Shared installation-side views remain unfinished.
- Server ordering of the complete authorized query by response priority, age, owner, update and original alert acknowledgement deadline; query/authority-bound continuations.
- Explicit up-to-50 alert selection with captured versions, bounded acknowledgement/assignment, current-authority checks and complete per-record outcomes. Uncertain requests retain their retry identity through navigation, reload and same-account reauthentication in the same tab. Incomplete success bodies preserve uncertainty; duplicate submits are fenced. Installed/full-console browser qualification remains unfinished. See [bulk response](BULK_ALERT_TRIAGE.md).
- Loading skeletons, light theme, RTL layout direction and density preference.

Run `npm run check:ui-assets` to verify the local font files and reject remote
font or stylesheet dependencies.

The twelve Playwright cases in [console.spec.ts](../frontend/e2e/console.spec.ts)
cover login/axe checks and queue restore, reload/history, invalid continuation,
delayed queries, browser storage error/event behavior, partial bulk outcomes
and uncertain-batch navigation/reload/reauthentication, unavailable pending
storage and duplicate/incomplete-success recovery using API fixtures.
Test discovery succeeds; execution is unqualified because native Chromium
launch fails on the authoring sandbox's socket permission restriction. These
fixtures do not qualify installed identity, RLS, paging, SSE reconnection or
actual simultaneous-tab storage writes. Run `npm run test:ui` on a permitted
local test host after installing its Playwright browser; alternatively select
an installed supported Chromium with `NOC_CHROME_BIN=/usr/bin/google-chrome`.
Retain the exact browser/version and results in the release evidence.

A separate local-file hydrated React fixture passed eight checks in native
Chromium 157, including actual page reload/sessionStorage, duplicate-submit
fencing and incomplete-result/cleanup/refresh recovery. Run
`node scripts/smoke-triage-recovery.mjs` on a permitted host; the `--prepare`
option generates the fixture without launching a browser. See
[its evidence and limits](../artifacts/verification/triage-recovery-020.json).
This is component-boundary evidence with fixture transport, not full-console
accessibility, installed identity or gateway qualification.

## Required browser evidence before release

- Run the console in Chrome and Firefox at 320px, 375px, 768px, 1024px and
  1440px widths.
- Complete keyboard-only login, navigation, search, saved-view, alert
  selection, acknowledgement, incident creation and dialog dismissal flows.
- Confirm focus returns to the opening control after every dialog closes.
- Run axe or equivalent WCAG 2.2 AA checks against login, command center,
  alert investigation, incident detail, modal, empty, error and disconnected
  states.
- Test at 200% zoom and with a screen reader. Live changes should announce
  state transitions, not every incoming event.
- Capture visual regression screenshots for the same states and widths.
- Verify light/dark, compact/comfortable and LTR/RTL preferences survive a
  reload and do not hide operational records.
- Exercise a live update while a row is selected and while a bulk selection is
  active; no record may be silently acted on outside the explicit selection.

## Release rule

Do not mark the console production-qualified from a successful build alone.
Attach browser logs, accessibility output, screenshots and the tested browser,
OS, viewport, workspace role and data fixture to the release evidence bundle.
