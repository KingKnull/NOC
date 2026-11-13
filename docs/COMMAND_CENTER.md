# AETHER ATLAS operational command center

Implemented foundation · 4 November 2026 · schema 020.

The overview now prioritizes response ownership, acknowledgement deadlines, paging problems and collection gaps. It retains the React/TypeScript/Vite console, graphite surfaces and mint/cyan emphasis. The leading fault pairs the current observation with an owner and a proposed next action. No external component inspiration, remote assets or new UI framework was used.

## Current behavior

`GET /api/v1/workspaces/{ws}/command-center` returns an atomic, current-authority summary. Workspace/site restrictions apply to every category. Totals cover all matching authorized records; each category transfers at most eight metadata records. A critical fault outside the snapshot's first 200 records can therefore appear first. This bounds response size; it does not prove database latency at the enterprise target.

| Category | Current meaning |
| --- | --- |
| Active faults | Firing alerts ordered by severity, missing owner and oldest occurrence |
| Awaiting acknowledgement | Firing, unacknowledged alerts, oldest first |
| Unowned faults | Firing alerts without a recorded owner |
| Overdue acknowledgements | Original stage-zero notification deadlines that have passed, attached to a currently visible, firing, unacknowledged alert |
| Paging attention | Retry/dead-letter/blocked or failed/ambiguous delivery records attached to a currently visible, firing, unacknowledged alert |
| Collection gaps | Enabled collectors never seen, carrying invalid/future clocks, or exceeding their freshness budget. Valid configured Telegraf budgets are honored; invalid budgets and other collectors use 120 seconds |
| Major response | Open incidents with active major command, commander and next communication time |
| Service evidence | Recorded down, degraded or unknown service states |
| Recent updates | Latest alert/incident update timestamps in the preceding 15 minutes, merged chronologically |

The UI refreshes on snapshot changes and every 30 seconds, so time-based deadlines advance without a new event. Failed queries produce an unavailable/retry state rather than partial healthy totals. Requests have a five-second server context deadline.

Positive field projection excludes evidence bodies, histories, credentials, collector settings and arbitrary delivery error bodies. Source observations remain explicitly missing or future-dated when appropriate. An empty alert queue does not declare the estate healthy. Paging counts describe records requiring attention, not a count of unique failed people or unique outages.

Recorded service names provide context. The queue is severity/ownership/age ranked; it is not yet ranked by discovered service blast radius. Recent updates are not a complete configuration/change ledger. Major communication times are not a complete aggregate of workstream, review and restoration commitments.

## Navigation and links

Eight primary modes replace the previous flat set of 22 destinations: Command center, Alerts, Incidents, Services, Assets, Response, Knowledge and Administration. Supporting destinations appear within the active mode; the navigation palette still reaches them directly. Existing retention visibility restrictions remain.

Console links preserve workspace, view, search, applicable filter, selected record, page cursor and a bounded previous-page trail. Browser history is updated for navigation/selection/paging; search and filter edits replace the current entry. Returning to a visited view restores its context within the current console session.

Selected records are fetched again through the canonical API under current authority. URLs carry no entity bodies, mutation versions or drafts. Obsolete requests are aborted, and cached snapshots/selections/page results are tied to their authority and query context. Older responses do not overwrite a newer selected-record version. Invalid lookup fields are discarded; an inaccessible workspace cannot restore a foreign record/search/cursor.

The console now uses [whole-query server ordering and account-separated personal views](QUEUE_VIEWS.md), with sort preserved in URLs and one validated saved-query restore. Omitted/id API sorting retains legacy UUID behavior. Investigation width and initial response/ownership/paging/related-record presentation are implemented in [the response cockpit](RESPONSE_COCKPIT.md); incident workstream/communications deadlines and recorded recovery/closure requirements appear through [response readiness](RESPONSE_READINESS.md). Shared views/synchronization, broader panel state, fully qualified bulk triage, complete paging-attempt/evidence history and discovered dependencies remain open. Current cursor plus previous-page history is limited to 6,000 characters and 100 trail entries.

## Verification and remaining proof

Three focused backend race tests pass. They cover scoped totals, priority beyond 200 records, current-alert paging bindings, stage-zero deadlines, freshness budgets, invalid clocks, metadata exclusion and bounded UTF-8 text. The exact generated SQL also executes in PostgreSQL 17 standalone mode against the same scenario. This is query evidence, not live pgx/RLS/concurrency qualification.

Fourteen frontend regression tests cover real TSX/React static markup, button callback delegation, missing/future evidence, recorded commitments, escaped summaries, navigation groups and URL/query/page transitions. They run with Node's test runner and esbuild, and are included in the root test command. They do not qualify real browser event handling, Back/Forward, accessibility, screen-reader behavior, responsive rendering or request/reconnection races.

TypeScript, production Vite build, Go vet, API build and the API route contract pass. See [verification](../artifacts/verification/command-center-020.json), [task status](../task.md) and [operator design requirements](OPERATOR_EXPERIENCE.md). The environment denies socket listeners; live installation/browser/identity/collector/paging qualification remains open.
