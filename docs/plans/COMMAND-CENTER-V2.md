# UI-COMMAND-008 — Command Center V2

User-authorized operational redesign, 20 November 2026. One engineer.

## Audit and direction

React 19/TypeScript/Vite, lazy workspaces, URL-backed workspace/query/selection
state, shared CSS tokens and local Inter/JetBrains Mono remain. Go/pgx/PostgreSQL
owns operations. The scoped command summary, server-paginated queues, saved/shared
views, durable bulk-triage journals, response cockpit, reviewed service
relationships, periodic check coverage and audited incident coordination already
exist. SSE snapshot refresh and the existing background-aware summary fallback
timer remain. No second architecture or duplicate polling.

Problems: duplicated priority and queue presentations, decorative overlapping
status strip, domains buried below the queue, generic idle investigation steps,
mixed infrastructure/observability navigation and absent global coverage totals.
Bounded snapshot arrays cannot establish estate health.

Direction: dense charcoal/navy console, restrained cyan pivots, semantic severity,
readable existing typography, minimal motion. Signature: an evidence-qualified
health strip above the real paginated queue, with adjacent response accountability
and collection blind spots. Desktop 1600×1000/1920×1080 and responsive reflow.
No targeted external component inspiration is needed.

## Implementation and acceptance

1. Extend the existing summary additively (ADR-046): bounded scoped estate,
   current asset availability and approved periodic-check coverage; active
   incidents and critical unacknowledged groups. Reuse batched check evidence.
2. Compose the existing queue into the center. Retain server search/sort/pages,
   saved/shared views, keyboard selection and audited bulk actions. Remove the
   duplicate alert preview and decorative posture strip.
3. Expose infrastructure/service context, collector gaps and response ownership.
   Unsupported measured availability, ingestion latency/jobs/drift stay unknown.
4. Group each existing route once under command, operations, infrastructure,
   observability, service intelligence and knowledge/governance; keep route IDs.
5. Add selected-record evidence and dependency pivots to the existing inspector.
   Reuse its actual actions, timeline, notes and response confirmation.

Current healthy assets require recent normal availability evidence, a verified
enabled collector binding and complete approved checks. Collector availability
does not prove telemetry completeness or service health. Missing, stale, partial,
loading and errors stay explicit. Estate scan overflow yields unavailable
aggregates rather than partial totals. Positive projections exclude credentials
and narrative history. Existing workspace/site/RBAC/CSRF/version/audit boundaries
remain. No migration, dependency, service restart or production operation.

## Verification and evidence

Run typography/color lints, frontend types/tests/build, backend tests/vet and SQL
parity, Python schema/integration suite and browser route/loading/empty/stale/
scope/selection/stream checks. Capture comparable screenshots where supported.
Record actual results and prerequisite skips separately in the
[report](../reports/COMMAND-CENTER-V2.md) and existing task/build/status records.
Installed populated acceptance and production qualification remain distinct.
