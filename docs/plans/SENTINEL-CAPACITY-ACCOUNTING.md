# SEN-STORAGE-003 — metric capacity refusal accounting

Continue the completed enrolled pressure pilot under
[ADR-023](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md).

1. Implement two fixed authenticated preallocated lock slots, bounded monotonic
   refusal counters and session/uncertainty recovery using the existing spool
   identity/key/lock. Preserve originals, state formats and receipt deletion.
2. Record valid metric sample admission refusals for event/byte/free-space
   limits; fail closed on accounting write uncertainty. Exclude cancellation,
   invalid samples and unsupported source-loss attribution.
3. Integrate canonical decimal lower bounds and uncertainty into existing
   native queue heartbeat, authorized persistence, API contract and console.
   Retain compatibility for old agents with absent accounting.
4. Run scoped races, failure/corruption/restart tests, actual private tmpfs
   cases, actual enrolled heartbeat/store acceptance and frontend/API checks.
   Fix related regressions without weakening identity or durability.
5. Retain source/result hashes and update task, build, status, audit and runbook.

Implementation IN_PROGRESS; verification NOT_RUN; qualification UNQUALIFIED;
blocker NONE. No database migration or production change. Long/fleet replay,
log/typed accounting, representative resource benchmarks, signed releases and
coordinated recovery remain separate gates.
