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
   Verify corrupt accounting cannot rewrite an orphan checkpoint or recreate
   missing state, and a one-slot recovery starts a disclosed new baseline whose
   surviving lower bounds can resume authenticated central contact.
5. Retain source/result hashes and update task, build, status, audit and runbook.

Implementation IN_PROGRESS; verification NOT_RUN; qualification UNQUALIFIED;
blocker NONE. No database migration or production change. Long/fleet replay,
log/typed accounting, representative resource benchmarks, signed releases and
coordinated recovery remain separate gates.

## Closure — 15 November 2026

All five scoped steps are complete. Implementation `IMPLEMENTED`, verification
`PASSED` for installed004/component004/platform004/kernel004 and auxiliary002;
qualification `PILOT_VALIDATED` for the bounded metric path; blocker `NONE`.
[Report](../reports/SENTINEL-CAPACITY-ACCOUNTING.md) retains24 direct pins and
aggregate155 companion hashes, failed startup baseline/auxiliary history,
source scopes and limitations. Final installed three pass events/zero skips,
332 library race events/two itemized exclusions, three platform races/zero skips,
six kernel cases/zero skips, eight frontend and23 API/two parser tests pass;
scoped vet/builds and frozen API regeneration pass. No migration/production change.

Next: extended bounded offline replay with actual stores, fresh-data fairness
and resource bounds, then log/typed checkpoint-aware accounting. Full Linux,
media/coordinated recovery and signed release remain unqualified.

## SEN-STORAGE-003-RECOVERY closure — 15 November 2026

The [independent recovery report](../reports/SENTINEL-CAPACITY-RECOVERY.md)
closes accounting inspection preservation and one-slot recovery/contact for its
final native/kernel/platform/installed archives. Implementation `IMPLEMENTED`,
verification `PASSED`, bounded qualification `PILOT_VALIDATED`, blocker `NONE`.
The actual byte-pressure daemon preserves positive refusal counts/time under a
new uncertain baseline, resumes SQL contact and delivers new samples. Native332
race events/two exclusions, platform three races/zero skips, kernel six cases and
installed three events/zero skips pass, with scoped vet/builds. Four archives and
49 companion hashes preserve final and prototype scopes. No migration or
production operation. The next reliability action remains extended bounded
offline replay with actual stores/fresh-data fairness/resource bounds.
