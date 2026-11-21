# Bounded active log explorer continuation

21 November 2026. Continue the original log-workflow task on the existing active
Svelte entrypoint, preserving rule controls/ATT&CK references and concurrent
migration work. This is a bounded explorer parity increment under ADR-050, not
authorization to execute the entire migration or enable operating detections.

1. Inspect authoritative search/detail/original contracts and the active shell.
2. Restore explicit query/range/order/page-size controls, honest count/completeness
   summaries and cursor/as-of preservation. Add masked-message expansion and
   auto-refresh that pauses on inspection, pagination, hidden/offline state.
3. Add an authority-scoped event dialog using the existing masked detail and
   separately audited original APIs. Originals stay ephemeral; revoked reads
   clear previous data. Preserve cancellation, focus and scoped permissions.
4. Verify helpers/component compilation, production browser behavior, rule
   regressions and a bounded actual local masked search. Retain exact source and
   outcome evidence; update existing operating/task/build/backlog records.

Acceptance: no invented totals, failed query shown as empty success, stale-scope
response, changed cursor query or exposure of an original after denial/close.
The applied query and exact UTC interval remain distinct from unsubmitted edits.
Use existing technical-font tokens and accessible refresh-control names instead
of the retired React selectors. No new backend endpoint, store, migration,
framework/dependency, live test logs or rule activation. Histogram, saved-search,
export, streaming and incident-evidence parity remain separately tracked.

Evidence: `artifacts/verification/svelte-log-explorer-20261121/`.

## Completed bounded increment

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the helper/component,
production-browser and actual local masked-search scope below. Qualification:
`UNQUALIFIED` for full migration, operational detection accuracy and production.
Blocker: `NONE` for this increment.

`LogExplorer.svelte`, `LogEventDetail.svelte` and `logSearch.ts` now implement
the listed controls, honest summaries, applied-query/cursor fences, paused
refresh, authority-scoped masked detail and explicit ephemeral original reads.
Original reads verify identity and SHA-256, bound the preview and clear earlier
content on denial or close. A matching digest establishes byte consistency only.
The shell retains the neighboring P 0 routes and independent rule-control page.

Final TypeScript, all 20 frontend tests and the production build pass. All 20
selected Chromium cases pass:11 explorer,8 rules and one shell case including
the five neighboring P 0 routes. Mobile keyboard scrolling and an explorer Axe
scan are included. Actual local authenticated search returned 100 rows from
303,377 exact matches and completed Next/Previous with unchanged query, UTC
bounds, flags and nanosecond receipt cutoff. All 33 operating rule records were
unchanged. Ordinary search audit/history records are expected read side effects;
no original reads, log injection or rule activation occurred in the local check.

Retained intermediate failures include a select locator assumption and stale
generic-alert assertions. Final integration review also found and restored a
neighboring P 0 branch dropped during the explorer replacement; the final build
and browser run include that correction and navigation assertions. Node 26.13.0
was used; README's Node 24 and other browser engines were not run. No backend,
schema, dependency, migration, restart or production operation was required.

Next executable candidate: scope the remaining histogram/export/saved-search/
streaming/incident-evidence parity against the archived contracts. Those features
and representative installed operator acceptance remain open; this increment
does not certify the whole migration. See the [current report](../reports/LOG-EXPLORER-REFINEMENT.md#active-svelte-explorer-continuation--21-november-2026)
and [source/results manifest](../../artifacts/verification/svelte-log-explorer-20261121/summary.json).
