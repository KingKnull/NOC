# DB-AUD-002 — retained-notification query bounds

Date:2 December2026. Scope: continuing the attached database mandate after the
saved Phase1 baseline and verified044 runtime repair. Do not modify concurrent
frontend/agent-fork work or any installed service/production database.

The actual dispatcher first runs ReevaluateRouting, which loads full alerts,
maintenance, policies and notification history, then escalation reloads notices,
then DispatchOne reloads/sorts all notices. Route/schedule selection also uses
All. Fixing only the last call would leave the measured history allocation.

Acceptance: capture the original full path at100/1000/10000 terminal history
rows using an admitted runtime role in a fresh private PG cluster. Retain raw
latency/allocation/CPU/query row evidence; use the same fixture/hardware for
comparison. Preserve exact acknowledgement-deadline/created/ID priority,
including RFC3339Nano instants and missing/invalid-time behavior, held-record
progress, maintenance/security exceptions, policy ambiguity, escalation/root
uniqueness, current member/route checks, stable delivery identity, leases,
callbacks, retry ambiguity and recovery fences.

Use bounded keyset record pages and targeted live notice/root cohorts rather
than retaining whole collections in Go. Keep the current logical workspace
routing transaction atomic; a complete sweep still has work proportional to
alerts/relevant active state, so do not claim constant cycle latency or a
bounded lock duration. Profile that separate risk under DB-AUD-003. Any index
or immutable clock helper requires measured query plans, an additive migration,
complete-set/recovery compatibility and a documented lock/backup/rollback path.
Do not add storage/brokers or persist a competing authoritative queue.

After source changes, run actual SQL selection/behavior/concurrency tests,
pre/post controlled measurements, upgrade/replay and relevant paging/routing/
policy/on-call/recovery regressions, vet and full appropriate checks. Record
all failures/skips, source identities and owned cleanup. Keep the full six-phase
objective active and distinguish synthetic component performance from installed
or production capacity.

## Measured adjustment: native alert lookup projection

The first045 expression-cohort index remained unused by the admitted runtime
lookup (10000 rows/2040 buffers still scanned); the priority index did work.
Retain that failed optimization evidence. Add046 rather than rewriting045:
nullable UUID `notifications.alert_id` is a derived index projection, never a
second authority. A BEFORE INSERT/UPDATE trigger and validated consistency
CHECK keep it equal to a canonical UUID reference in original JSON; malformed
legacy references stay unchanged in JSON and project NULL. Preserve original
columns/data/version/history exactly; verify the new column separately.

Backfill only mismatches, by existing workspace with transaction-local context;
restore the prior context and never disable RLS. Replace only045's nonunique
expression lookup index with a native workspace/alert/id index; preserve it on
replay. This is a physical update of valid-reference rows plus a validation/index
scan, not a metadata-only upgrade. Estimate WAL/disk/lock time and use the existing
verified backup plus an authorized maintenance window before live execution.
No online/concurrent-index protocol or production duration is qualified here.

Exercise retained043/044/045 cohorts, unknown JSON preservation, invalid-reference
fallback, direct attempted projection tampering, INSERT/UPDATE synchronization,
workspace isolation and readiness drift. Full older backups are not relabelled;
046 advances complete-set/recovery guards and additive planning support only.

The actual terminal-root and mutable-alert cohort plans then still scanned10000
rows (10.9ms/3.4ms,2002 buffer hits each). Add the two exact matching partial
indexes in046 and retain before/after plans. Active/unacknowledged and write-heavy
workloads still need separate capacity measurements; empty-cohort speed is not a
universal throughput claim. Legacy callback/console acknowledgement SQL is also
paged at64; the existing exact-site1000-record conflict limit remains unchanged.

## Recorded outcome — 2 December 2026

[Report](../reports/DATABASE_PAGING_BOUNDS.md) records the measured comparison,
failed index attempts, current181-event SQL/race success, exact upgrade/replay/
custom-object preservation, full vet and explicit broader interrupted-suite limit.
046 now refuses unowned projection objects/custom UUID columns and exact
same-shape custom expression indexes, preserving them on transaction rollback.
All owned clusters stopped/removed. This closes the bounded implementation/
qualification slice, not active/sustained capacity, transaction occupancy,
production migration or coordinated046 recovery. The [next log-work plan](DATABASE-LOG-WORK-PLANS.md)
has32 runtime/RLS observations and remains a measured correction task.
