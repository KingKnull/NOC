# AETHER ATLAS — queue ordering and personal views

Implementation 0.1.0 · schema 020 · 4 November 2026. This extends the existing [command center](COMMAND_CENTER.md) and alert queue without a new navigation mode, database table or migration. Matching console/API builds are required. Shared views, synchronization across browsers and complete browser/enterprise qualification remain unfinished.

## Whole-queue ordering

The earlier control reordered only the current UUID page. The console now sends an explicit `sort` to the collection endpoint; PostgreSQL orders the complete authorized query before keyset pagination. Page size remains bounded to 200. Search and filters apply before ordering and paging; restricted timeline bodies are excluded from search.

| Order | Meaning |
| --- | --- |
| Response priority | Pending acknowledgement before acknowledged firing faults, then other states; recorded severity/priority, missing owner, deadline evidence and occurrence age break ties |
| Oldest first | Creation time ascending; missing/invalid clocks remain explicit rather than treated as recent observations |
| Owner | Unassigned first, then recorded owner name, severity and age; names use the first 256 Unicode characters and deterministic byte ordering, not locale-specific collation |
| Recently updated | Latest valid update time first; missing/invalid update clocks last |
| Acknowledgement deadline | Alerts only: untrusted deadline evidence first, earliest valid original deadline next, then no scheduled deadline and no pending acknowledgement |
| Record identifier | Existing UUID ordering for legacy clients and links |

Every order ends in a deterministic record-ID tie-break. Timestamp ordering uses PostgreSQL microsecond precision without changing retained source clocks. Invalid or future occurrence ages are labeled explicitly in the console. Ordering is based on recorded facts; it does not calculate discovered blast radius, prove ownership eligibility/engagement, change maintenance/routing policy or infer service availability.

The collection API retains UUID behavior when `sort` is omitted or `id`. Explicit `priority`, `age`, `owner` and `updated` apply to current collections; `deadline` is rejected for other collections. Results from ordered pages include `sort` and `as_of`. Queries have a five-second server deadline and fail without a partial result when that deadline expires. This is a bounded request, not proof of the one-second enterprise latency target.

## Original paging deadline evidence

Ordered alert rows include transient `queue_order` metadata: sort, original acknowledgement deadline, deadline status, basis and evaluation time. The projection is not written back into the alert.

Only stage-zero notifications from the same workspace and exact alert/site, readable under current site scope and not already acknowledged, contribute. Later escalation stages cannot replace the original deadline. A valid earliest deadline can be scheduled or overdue. Invalid/missing clocks on an applicable notice make the evidence untrusted. An alert with no qualifying notice says `not_scheduled`; an acknowledged or non-firing alert says `not_applicable`. Mixed valid/invalid notice evidence retains the known deadline while marking confidence untrusted.

The SQL aggregates scoped notification metadata once before joining alerts. It does not repeatedly scan all notification histories for every queue row. Actual query plans, latency, sustained data growth and concurrent operator load still require measurement on the supported installation.

## Pagination and workflow continuity

Ordered pages use bounded `q1.` continuations containing ordering keys and a query/authority fingerprint. They bind workspace, collection, caller identity/role/state/site scope, search, filters and sort. They are lookup bookmarks, not credentials, secret storage, signatures or immutable snapshots. Authorization is checked again on every request. Malformed, foreign or changed-query continuations fail with `400 invalid_cursor`.

A deleted boundary row does not invalidate its retained ordering key. Mutable records may move after acknowledgement, reassignment or other edits; live pagination cannot promise an immutable, exactly-once traversal. Refresh the query to inspect the latest ordering. Snapshot export and broad concurrency/capacity guarantees remain separate requirements.

Sort is preserved in the URL and per-view session state alongside workspace, query, selected record, cursor and investigation width. Changing search, filter or sort returns to page one while retaining the open investigation. A saved-view restore clears the old selected record and paging trail. Legacy links with a UUID continuation and no explicit sort retain identifier order. Current cursor plus previous-page trail is limited to 6,000 characters and at most 100 trail entries so links stay bounded.

Current-authority query responses include sort in their cache binding. Obsolete requests are aborted. A rejected continuation returns the console to page one with an explicit review message; no old page is presented as a successful new query. Bulk selection clears when query/order/page/authority changes or a saved view restores. [Explicit bulk response](BULK_ALERT_TRIAGE.md) now implements captured versions, bounded acknowledgement/assignment and per-record outcomes; browser and installed-path qualification remain open.

Cache bindings use structured account, workspace, role, state and site-scope fields, plus the complete query. Delimiters in site names/search cannot alias another scope. Late responses are checked against the current query before acceptance, and obsolete pages cannot update the selected investigation. These cache bindings grant no server authority.

Search is bounded to the server's 256-byte UTF-8 budget without splitting characters; invalid NUL-bearing lookup text is discarded. Server-filtered collection pages are displayed directly rather than filtered a second time with different browser substring semantics. Local presentation settings remain usable when browser storage is unavailable; personal saved-view writes still report their own failures.

## Personal views on this browser

The existing personal-view prototype is now account/workspace separated. It stores at most twelve named query definitions containing view, search, filter and sort. Definitions contain no record bodies, mutation versions, selected records, credentials or paging tokens. Loading rejects malformed/oversized definitions and unsupported fields/queries. The previous workspace-only storage key is not automatically imported across accounts.

Opening a saved view performs one validated state transition under the current readable membership. Inaccessible destinations cannot be restored after role/state changes. Requests still use current server scope; a definition grants no access or cached totals. Named definitions can be updated or removed, and storage failures never produce a success message or silently evict the oldest view.

Other-tab storage changes trigger reload. Before writing, the console checks the latest stored definitions and asks the operator to review detected drift. Browser storage does not provide a transactional shared-view service; simultaneous-tab behavior still needs browser qualification. Shared views, installation-side persistence, synchronization across devices, governance and audit of shared definitions remain explicit open work.

## Verification and remaining acceptance

The [verification record](../artifacts/verification/queue-order-020.json) records the final backend/frontend/contract/build checks and inspected static previews. Tests cover priority beyond the first UUID page, stable ties, complete scoped traversal, query/identity/site changes, deletion of a boundary record, malformed continuations, original deadline bindings, invalid clocks, newest-update direction, metadata-only search and current HTTP authorization. The exact SQL executes in PostgreSQL 17 standalone mode against model expectations, including Unicode names and microsecond clock boundaries.

Frontend tests exercise actual TSX presentation, URL round trips, legacy ordering, bounded history, atomic restore, invalid definitions/account keys, revoked destinations and explicit clock/deadline labels. Static native Chrome renders at 900/320 pixels are layout evidence only. Hydrated browser/keyboard/accessibility/reconnection/history/storage races, real pgx/RLS/identity, live alert/paging workflows and enterprise performance remain open under [acceptance](TESTING_AND_ACCEPTANCE.md) and [task status](../task.md).

The current [browser fixture suite](../frontend/e2e/console.spec.ts) adds complete restore, history/reload, rejected continuation, delayed-query and storage-failure/event cases. Playwright discovers seven cases. Chromium launch is blocked by the authoring sandbox (`setsockopt: Operation not permitted`); no completed browser interaction or accessibility pass is claimed. API fixtures do not qualify installed systems or actual simultaneous-tab writes.
