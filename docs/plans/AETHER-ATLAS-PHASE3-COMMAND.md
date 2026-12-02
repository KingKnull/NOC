# AETHER ATLAS — Phase 3 Command Center and Operations Wallboard

Date: 2 December 2026. Authority: full retained master directive; Phase 2 frontend shell verification is complete at its declared fixture scope. This batch covers `overview` and `wallboard`; remaining Phase 3 routes continue afterwards.

## Source-proven problem and direction

`App.svelte` overview currently uses sparse snapshot fields as attention/estate indicators. `OperationsWorkspace.svelte` wallboard reads `/command-center` but assumes flat counts and `attention`/`alerts`. Actual `command_center.go:263` returns twelve nested `groups`, each with exact permitted `total`, at most eight metadata `items`, `limit` and `more_available`. `command_estate.go:117` supplies bounded estate health/coverage/collectors/types and six asset/service summaries, or an explicit `unavailable` aggregate while attention stays valid. Replace these incorrect assumptions with one dedicated native runes command workspace that supports two purposeful display modes.

Use calm, compact attention-first composition: exact critical/alert/incident/collection attention totals, server-ranked selected queue with source/evidence/deadlines, response commitments, separate infrastructure/periodic coverage/collector/ingestion states and recorded service context. Tables communicate the small categorical count sets better than decorative charts. Preserve missing/unknown/future clocks and actual backend-qualified healthy states; never infer uptime or ingestion from registration. A wallboard adds actual browser fullscreen, display scale and explicit bounded polling/manual status, not a fabricated stream.

## Implementation and acceptance

1. Strictly validate workspace/site scope, as-of, nested group identities/bounds/totals/continuations and estate aggregate coherence. Preserve explicit aggregate unavailability while attention remains usable; malformed success becomes an error, never empty success. Positive metadata projection excludes secrets and arbitrary narratives.
2. Read the existing fixed `/command-center` contract with no invented query keys. Abort superseded/unmounted reads, reject foreign scope, retain exact versions for authorized drawer reads and route estate summaries through existing inventory/service destinations.
3. Compose `overview`/`wallboard` through a dedicated reusable Svelte workspace; remove the obsolete flat wallboard branch from OperationsWorkspace. Keep CSRF/version/idempotency authorization behavior in existing drawers/backend. No backend/schema/storage/dependency change planned.
4. Poll only selected bounded intervals (off/30/60/120 seconds), pause hidden/offline, prevent overlapping reads and stop after an error until explicit retry. Clean up interval/listeners/requests. Show projection clock separately from shell snapshot/local clock and ingestion status. Fullscreen follows actual browser state/errors.
5. Verify parser invalid/foreign/bounded/zero/partial cases, populated/empty/error/overflow modes, exact counts above returned sample size, record context, stale response cleanup, permission preservation, refresh/polling/fullscreen, four desktop sizes plus mobile/dark/light and covered accessibility. Run selected existing Go command contracts with their documented disposable-test prerequisites.
6. Update the six required docs and existing task/build/status records with source identities, actual commands/results, fixture versus disposable/installed qualification, limitations and next route batch. Keep full directive active.

## Boundaries

No deployment, live operational mutation, migration or service restart. Snapshot shell status remains manual. Persistent SSE/WebSocket protocol/reconnect qualification, general metric time-series, actual service availability, full route functionality and installed/production qualification remain separate gates. Preserve all concurrent database/collector changes.
