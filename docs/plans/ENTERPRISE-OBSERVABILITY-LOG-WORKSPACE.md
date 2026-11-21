# Enterprise observability and Log Intelligence workspace

20 November 2026. User-authorized phases 1–3; extend later modules only over
available real telemetry. Single engineer, existing changes preserved.

## Discovery and direction

Reuse React 19.2/TypeScript 5.9/Vite 7.3, Go 1.26/net/http modular backend,
pgx/PostgreSQL, Telegraf/VictoriaMetrics and encrypted originals/VictoriaLogs.
No additional analytical store, framework, broker or collector is needed.
Existing semantic tokens, local Inter/JetBrains Mono fonts, compact navigation,
tables, SVG charts, evidence-window context, API client, error boundaries and
SSE are the design and architecture foundation.

Operators need precise, calm, dense investigation tools. Keep search and time
above a bounded histogram and results. Use existing restrained dark/light
semantic surfaces and labeled severity. Motion only indicates state changes.
The distinctive interaction is a field-driven drawer that preserves the search
while following recorded identifiers into related evidence.

## Implementation acceptance

1. Retain source-based implementation map for all ten requested modules.
2. Overview distributions and histogram drill into the measured interval.
3. Event drawer safely renders normalized/structured JSON; copy, include,
   exclude, correlation, asset and recorded-alert pivots execute real actions.
4. Presentation-only table columns/widths/page size persist; resizing works by
   pointer and keyboard. Page sorting is explicitly distinguished from server
   event-time ordering. Pagination remains bounded at 200 rows.
5. Actual SSE snapshots support pause/resume, observed-rate reporting, critical
   pause and follow-newest behavior. Explicit post-start errors clear evidence;
   revoked authority stops automatic reconnect. No lossless-delivery claim.
6. Existing saved-search ownership/sharing/history, originals/export RBAC,
   audit, stale-response cancellation and workspace/site isolation remain intact.
7. Type/build, frontend/backend/integration suites and relevant browser checks
   cover 1280×800, 1440×900, 1600×900 and 1920×1080; evidence separates fixtures
   from installed and production qualification.

No schema/migration or production service change. SSE error signaling is an
additive existing-endpoint contract extension recorded in the ADR register.
Live fleet, trace collectors, osquery and broader release qualification remain
external prerequisites, never populated with production-looking fixtures.

## Accepted engineering brief — 20 November follow-up

Apply all four review recommendations within one bounded investigation milestone.
The existing charter, catalogue, task registry and release gates remain authoritative.
This brief supersedes the pasted prompt's assumed Svelte/ClickHouse requirements;
it does not commission a replacement stack or superficial copies of ten modules.

1. Keep React 19/TypeScript/Vite, the Go modular backend, PostgreSQL, existing
   Telegraf/VictoriaMetrics and encrypted journal/VictoriaLogs. Reuse local fonts,
   semantic tokens, native components and current authentication/authorization.
   Product detection/correlation uses explicit rules and statistics only: no AI,
   ML, LLM or optional AI integration under ADR-011. Significant architecture
   changes require a demonstrated gap and the existing ADR process.
2. Reconcile current source before implementing a capability. The Log Explorer
   already exists; inspect and extend its actual data paths. Prior test results
   are historical evidence, not this milestone's current acceptance.
3. Complete host → scoped logs → authorized original → incident evidence using
   the existing endpoints. Preserve query, exact applied UTC interval, filters,
   cursor trail and event references across navigation in authority-scoped memory.
   Re-read evidence under current permissions; never cache protected original
   bytes or restart a live stream as a side effect of returning to the view.
   Distinguish storage failure, successful empty results and access denial.
4. Record implementation, verification and qualification independently. Existing
   [log acceptance](../LOG_INTELLIGENCE_ACCEPTANCE.md) and
   [release gates](../LOG_RELEASE_GATES.md) define proposed workload, retention,
   latency, outage, loss accounting and recovery targets. Record measured values,
   exact environment/source identities and omissions; targets are not capacity
   claims. Installed telemetry, multi-store recovery and production acceptance
   remain open unless actually executed with retained evidence.

### Delivery sequence and acceptance

- Inspect current source/consumers and preserve unrelated working-tree changes.
- Repair only the missing investigation handoffs; no schema/store/dependency or
  global visual redesign is planned.
- Exercise exact-time/context restoration, original permissions, current incident
  versions, link/preservation failures, search failure versus zero results and
  authority changes. Use existing backend security/evidence regressions plus
  browser tests at 1280×800, 1440×900, 1600×900 and 1920×1080.
- Update the existing task/status/build records and retain command outputs and
  source hashes. Report fixture/component evidence separately from installed
  source/store acceptance. End this milestone before unrelated roadmap work.

### Source-based module crosswalk

These are inspected implementation entry points and follow-up boundaries, not a
second capability register or dashboard qualification claim.

| Requested module | Reuse entry points | Work boundary |
| --- | --- | --- |
| Command center | `CommandCenter.tsx`, `DashboardWorkspace.tsx` | Existing overview; retain real-source/unknown distinctions |
| Log Intelligence | `LogIntelligence.tsx`, `LogEventFields.tsx`, `logs_api.go`, `logs_incidents.go`, `logs_evidence.go` | Current milestone: investigation handoffs and current verification |
| Infrastructure | `InfrastructureMetrics.tsx`, `AssetCoveragePanel.tsx` | Reuse collector/host evidence; qualify per integration |
| Network | `NetworkInvestigation.tsx`, `FlowInvestigation.tsx`, platform `zeek.go`, `zeek_transport.go` | Reuse existing intake; real sensor evidence remains separate |
| Endpoint | `SentinelPanel.tsx`, platform `osquery.go`, `osquery_agent.go` | Reuse implemented agent paths; no assumed fleet coverage |
| Security operations | Existing alert queue, log rules/detections, network investigations | Connect retained findings; no invented detection coverage |
| Incident response | `InvestigationDetail.tsx`, `ResponseCockpit.tsx`, `logs_incidents.go` | Existing lifecycle remains authoritative; connect log evidence |
| Application observability | `ServiceContextPanel.tsx`, existing service views | Service context exists; trace collection/APM are separate prerequisites |
| Telemetry pipeline | Existing collection dashboard, collector panels, `/logs/health` | Use measured receive/index/store states; process liveness is insufficient |
| Assets | Existing asset queue/detail and inventory review | Use reviewed asset IDs; no inferred hostname/IP merges |

Paths in the crosswalk are relative to `frontend/src/` or
`backend/internal/platform/` as indicated. Subsequent milestones must name one
complete operator workflow, its supported telemetry and measurable acceptance
before implementation begins.
