# UI-LOG-012 — repository-aligned investigation workflow

20 November 2026. Scope: apply all four accepted engineering-prompt corrections
and complete the bounded host → logs → original → incident-evidence handoff.
This is an implementation report supporting the existing task registry, not a
replacement roadmap or an enterprise release certification.

## Decisions and implementation

The [existing engineering plan](../plans/ENTERPRISE-OBSERVABILITY-LOG-WORKSPACE.md#accepted-engineering-brief--20-november-follow-up)
now contains the corrected execution brief and ten-module source crosswalk.
The actual React 19/TypeScript/Vite, Go/PostgreSQL, Telegraf/VictoriaMetrics and
encrypted-journal/VictoriaLogs architecture remains the baseline. ADR-011's
strict AI-free policy applies to every module, including deterministic anomaly
and correlation work. Existing local fonts/tokens and module routes are reused.

`InvestigationDetail` now links reviewed asset IDs and affected-alert asset IDs
into scoped Log Explorer queries. Incident records open the existing incident
log timeline without requiring the operator to retype an incident ID. The
explicit return action restores the current log investigation.

`logInvestigationState.ts` owns only an in-memory snapshot of the query, filters,
exact applied UTC interval, server cursor/trail, selected event references,
drawer event and incident IDs. State is discarded on an actor/workspace/role/
site/state authority change, and stale callbacks cannot repopulate another
authority. It is not persisted to browser storage or added to shareable URLs.
No result payload, original bytes, credentials or evidence manifests are retained.
Returning re-fetches through the normal authorized APIs; streaming and automatic
refresh stay paused until explicitly chosen.

The existing event drawer now offers a direct single-event handoff to the
existing link/preserve-evidence form. Linking retains the backend's current
incident-version and CSRF controls. Preservation continues through the audited
original-acquisition endpoint with reason/custody metadata and a server manifest.
Neither a selected reference nor a browser notification is proof of preservation.

Two defects surfaced during implementation:

- The actual incident timeline endpoint has no global `from`/`to`, although the
  UI and earlier browser fixtures assumed those properties. Opening a timeline
  event now reuses a containing applied window, otherwise explicitly selects
  ±5 seconds around the recorded event. The timeline describes retained
  references instead of implying an API-supplied search interval.
- Re-submitting an unchanged custom search could fail to execute because its
  request URL was unchanged. An explicit execution now advances its refresh
  attempt, allowing an actual retry after storage failure. Unchanged custom
  bounds retain their original timestamp strings, including fractional seconds,
  instead of being rounded by the minute-resolution input presentation.

A scoped Log Explorer toolbar wrapping repair keeps runtime controls reachable
when shared header styling would otherwise place them outside the viewport.
Source/hostname cells now shrink their text inside the actual clickable controls,
so a long source label cannot leave the hostname button clipped and unreachable.
No global style, font, store, API contract, dependency, schema or migration is
introduced by this increment. Existing unrelated source/style/backend changes
in the shared checkout were preserved.

## Verification evidence

Retained commands, actual exit codes, timestamps and before/after source hashes
are under [the evidence directory](../../artifacts/verification/investigation-workflow-20261120/).
`run-check.py` reproduces named checks; outputs receive distinct attempt numbers.
It always labels the evidence as component/browser fixtures and leaves installed
and production qualification false. Failed attempts remain retained.

Final executed results:

| Check | Actual outcome and evidence |
| --- | --- |
| Frontend type checking | PASS; `typecheck-01.json` |
| Complete frontend component/unit suite | PASS, 339 cases, zero skips; `frontend-05.json`, including nine new state/interval cases |
| Production frontend build | PASS; `build-05.json` |
| Scoped backend security/evidence regressions | PASS, 11 top-level tests / 39 pass events, zero skips; `backend-01.json` |
| Same scoped backend suite with race detector | PASS, 11 top-level tests / 39 pass events, zero skips; `race-02.json` |
| `go vet ./internal/platform` | PASS; `vet-02.json` |
| New production-build Chromium workflow suite | PASS, seven cases, zero skips; `workflow-browser-05.json` |
| Typography and production font assets | PASS, 21 local WOFF2 integrity/license checks; `ui-assets-02.json` |
| Broader Chromium log/investigation regression run | PARTIAL: 32 passed, two failed; `browser-03.json` and retained trace/context artifacts |

The broader run is not a complete passing acceptance suite. The two remaining
cases concern the shared-font assertion and enlarged-text navigation overlap,
and are recorded under UI-014/DASH-UI-001 in the existing backlog. They were not
skipped, weakened or silently marked passing. The subsequent narrower seven-case
run establishes only the new workflow's declared scope, not a pass for those
two cases. No unchanged-checkout baseline run attributed their origin.
Concurrent shared styles changed after the first passing workflow run; the final
build and seven-case workflow were repeated with the current styles and retained
their source hashes. The final browser run also hashes its production assets
before/after execution to detect a concurrent build. The recorded broader run
was not repeated after those later shared-style edits, and remains partial for
its own exact source snapshot.

The initial broader Chromium run passed all four
new successful workflows but exposed the fixed custom-query retry defect,
unreachable runtime controls, a shared-font assertion mismatch (13px expected,
14px rendered) and a separate enlarged-text asset-coverage case. None of those
initial failed checks is counted as a pass. The first Go test attempt was blocked
by the sandbox's read-only cache; a permitted retry also corrected the new test's
expected version-conflict status from 409 to the existing contract's 412. New
pagination fixture attempts also exposed inaccurate select-label targeting and
the clipped hostname action; the final pointer-driven paginated round trip
passes after correcting the locator and the actual control layout. Fixture
analytics now echoes the applied query/time/cutoff and matching bucket totals.

The backend regression uses actual HTTP handlers and an encrypted temporary
journal with in-memory application/search stores. It verifies asset-ID search,
redacted versus original reads, stale incident-version rejection, manual linking,
manifest verification after ordinary original deletion, current viewer denials
and explicit search-store outage. It does not prove PostgreSQL persistence,
VictoriaLogs visibility, native collection, crash recovery or production behavior.

Browser checks route explicitly labeled fixture responses through the production
Vite build and installed Chrome. Successful workflow tests exercise all four
requested desktop sizes, fresh original authorization after navigation, context
restoration, exact link/CSRF headers, the actual timeline shape and incident-bound
preservation. Unit cases cover fractional bounds, cursor/selection snapshots,
scope changes, stale callbacks and rejection of malformed reference/interval input.

## Enterprise acceptance and remaining qualification

Use the existing [acceptance contract](../LOG_INTELLIGENCE_ACCEPTANCE.md#quantified-workload-and-recovery-profile)
and [release gates](../LOG_RELEASE_GATES.md), rather than another competing sizing
or qualification definition. Their initial proposed profile includes:

| Gate | Existing proposed target | Required measurement; current limit |
| --- | --- | --- |
| Sustained/burst intake | 1,000 new events/s for 60 minutes; 5,000/s for 15 minutes | Durable receipts versus attempted/retried items, source mix and retained census; not measured here |
| Retention/outage | 30 days searchable/redacted plus protected-original policy; 24-hour buffering | Actual disk/inode/index/encryption amplification, reserves and reconciliation; not measured here |
| Receipt/searchable delay | Receipt p95 ≤500ms/p99 ≤2s; searchable p95 ≤5s/p99 ≤30s | Exact host/store/version profile, receipt-to-projection identities; not measured here |
| Search latency | 1-hour p95 ≤1s/p99 ≤3s; 24-hour p95 ≤5s/p99 ≤10s, 100 concurrent sessions | Representative declared queries, exact-count cost, errors/timeouts/fairness; not measured here |
| Process recovery | Zero acknowledged-receipt loss on qualified retained volumes; service RTO ≤5min | Kill/restart, original/hash/receipt reconciliation and active authority; not measured by deletion test |
| Coordinated recovery | Host-disaster RPO ≤5min; installation RTO ≤60min | Coordinated PG/journal/index/keys/holds restore and independently checked evidence; not run here |
| Investigation acceptance | Host → scoped logs → authorized original → incident evidence | Current fixture/component verification below; representative installed-source acceptance remains open |

Targets remain proposals, not measured capacities or installation promises. Do
not treat a passing browser, surviving preserved bundle, process heartbeat or
bounded index query as a release qualification. Search outage is unavailable;
successful zero results do not establish absence of source activity.

Next executable qualification action: on an explicitly commissioned disposable
installation, retain exact binary/configuration/source hashes and use a real
collector's representative event to repeat the host/original/incident workflow
under allowed, site-denied and revoked identities. Reconcile its source bytes,
receipt/index membership, incident linkage, audit and independently verified
manifest after restart. Execute the separately declared load/outage/recovery
profile before advertising the corresponding enterprise guarantees. This task
does not authorize production changes or silently start the remaining modules.
