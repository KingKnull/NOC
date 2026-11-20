# Command Center operator efficiency — UI-COMMAND-005

20 November 2026. Scope: the existing React/Vite Command Center, shared semantic
tokens, its canonical alert queue and investigation controls. No API, database,
identity, collector or deployment changes.

Design direction: a dense, restrained operational console for NOC/SOC responders;
compact availability/evidence strip, severity-led fault rows, incident commitments
beside the queue, and contextual investigation. Inter/JetBrains Mono roles remain.
The requested obsidian surfaces and teal interaction accent replace cyan; green
only communicates confirmed health. Motion communicates refresh/focus only. The
signature is a continuous operational strip above the prioritized queue.

## Inspected boundaries

- `App.tsx` owns membership, URL filters/cursors, snapshot, SSE invalidation,
  canonical page reads, selected direct record reads and versioned response actions.
- `CommandCenter`/`useCommandSummary` read `/command-center` independently:
  bounded eight-record groups with full scoped counts, six estate previews and
  separately verified asset/collector aggregate evidence.
- `/alerts` returns `items` and `next_cursor`, without a filtered total. Snapshot
  counts are unfiltered; summary priority alerts count firing records. Never label
  a loaded page as a total or extrapolate a denominator from previews. Exact
  filtered totals are only knowable for a first page with no next cursor, or from
  a matching existing aggregate; otherwise explicitly unavailable.
- Existing working tree has unrelated staged transports and shell/CSS merge
  conflict resolution occurring during inspection. Retain existing changes;
  baseline copies and hashes are in `artifacts/command-center-ux-20261120/baseline`.

## Acceptance and failure risks

1. Queue and first fault visible at 1366×768, 1600×900 and 1920×1080; readable
   narrow/tablet layouts, scrollable wide operational tables, accessible controls.
2. Default Command Center query selects active faults. Search, severity, recovery
   history and canonical Alerts navigation remain functional. Explicitly explain
   filters and summary/list races; preserve visible scoped summary priorities when
   a list read fails or disagrees, without inventing full record evidence.
3. Pending/error/empty/retained states remain distinct. Query and authority fences
   reject stale/foreign results. Manual refresh and SSE refresh both page/summary.
4. Availability/service health totals without measured contracts remain unknown.
   CPU/memory/storage use existing verified Telegraf queries; network percentage
   is unavailable without a bandwidth denominator. No production fixtures.
5. Retain RBAC, tenant/site/audience authority, action versions, approval controls,
   bulk journal and response cockpit. Surface existing response actions near the
   observation rather than replacing them.

## Verification

Run frontend check, component regressions, typography/assets lint and production
build. Run browser fixtures for loading, populated, empty, failed reads, mismatch,
filters/cursors, live invalidation/disconnect and role/workspace fences; retain
target screenshots and axe checks. Inspect backend contracts and run relevant
Command Center/queue/response scope tests. Record fixture/component evidence
separately from any actual installed service checks; no production qualification.
