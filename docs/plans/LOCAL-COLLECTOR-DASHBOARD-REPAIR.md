# Local collector and dashboard repair — 20 November 2026

Scope: the reported development-stack shutdown when Sentinel is terminated,
and missing dashboard/log readings. Preserve identities, approvals, queues,
protected originals, existing database and unrelated concurrent edits.

Observed causes: the launcher shuts down all siblings on any collector exit;
the logs-only approved profile disables system metrics; the native log queue is
at 10,000 events; central search fails because grouping complete payloads across
the 24-hour result set exceeds VictoriaLogs' 307 MB query memory allowance.
The development frontend/launcher disappeared during diagnosis while API and
VictoriaLogs remained orphaned. One asset, two disconnected connectors and zero
alerts/services/incidents were returned by authenticated API reads.

Acceptance:

- TERM/KILL or startup failure of Sentinel leaves API/console available, with
  an explicit collection-unavailable report. Core process failure still stops
  the stack and ordinary whole-stack shutdown still cleans its child groups.
- Exact-count, scoped log pagination selects narrow identity keys first, then
  groups payloads only for that bounded selection. Retain duplicate/conflict,
  ordering, authority, query, cursor and response-budget validation.
- Run targeted Node and Go regressions, scoped vet and a real local query.
  Restore only the local development stack after checking process ownership.
  Do not claim CPU metrics exist when the approved collection profile disables
  them; no automatic configuration approval or replacement of retained keys.
- Recheck fresh contact, queue progress, log visibility and frontend HTTP.
  Record any remaining collection or recovery blocker with exact evidence.

No schema migration, security relaxation, new store or production deployment.
Recovery: revert the narrow source changes and restart the development launcher;
all existing data, original keys, queues and configuration history are retained.
