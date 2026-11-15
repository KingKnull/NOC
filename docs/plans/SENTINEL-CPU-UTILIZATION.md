# SEN-CPU-001 — native aggregate/per-core CPU utilization

Full Sentinel objective continues; SEN-STORAGE-006 changed code/evidence/records
and is progress. Keep full Linux/platform IN_PROGRESS/UNQUALIFIED.

Reuse `SystemCollector`, exact `cpu.time` counters, shared sample validation,
existing approved system source scope, encrypted metric outbox/receipts and VM
projection. No new store/endpoint/dependency/migration or dashboard.

1. Add `cpu.utilization`, gauge/percent, `cpu` label total or actual core ID,
   `cpu_utilization` capability. Ratio is100*(user+nice+system+irq+softirq+steal)
   delta / sum(user,nice,system,idle,iowait,irq,softirq,steal) delta. Guest ticks
   already included in user/nice; validate nesting and never add again. Preserve
   exact raw counters/deltas; compute bounded exact integer/rational arithmetic
   and round half-up to six decimal places, normalized decimal strings.
2. Require complete same-layout CPU rows, same observed online core topology,
   known boot, increasing wall/monotonic interval and continuous counters.
   Withhold affected values on baseline/reset/unknown/zero total or gaps; reject
   intervals over twice configured collection interval and wall/monotonic jumps
   greater than one second. Topology/layout changes suppress one baseline window.
   Measurement limits must never evict raw evidence to make room for derived
   gauges. Cancellation/publication failure clears the next counter baseline.
3. Extend existing receiver source allowlist and shared validation to reserve the
   new metric/source and recompute every submitted gauge from its complete exact
   same-event basis. Preserve old sample bytes/config hashes. Receiver-first
   upgrades are required because old receivers reject the new capability.
4. Unit/property cases include >2^53 raw counters, sum beyond uint64, guest/IOwait,
   exact rounding, core topology/layout, boot/reset/read/cancel/publish/time gaps,
   zero delta, budgets and malformed/unsupported/misleading basis. Real TLS
   fixture API negatives must preserve receipt/original/domain state.
5. Actual native daemon with approved configuration → durable queue → mTLS →
   non-owner PostgreSQL30 original/receipt → actual VM query must prove full
   aggregate/per-core percentages agree with their raw interval basis. Restart
   preserves historical percentages/identity/receipts and new baseline omission;
   lost committed replies retry exactly. Use source freeze/hashes, clean exits,
   zero required live skips and owned disposable cleanup. Run related races,
   static/build/schema checks; retain failures and scope exclusions.
6. Update existing task/backlog/status/build/audit/runbooks and source-bound report.
   Production/estate/security/service/fleet/signed release/actual coordinated
   recovery/full regression remain separate unfinished requirements.

Implementation IMPLEMENTED; scoped verification PASSED; bounded qualification
PILOT_VALIDATED; blocker NONE for this increment. [Report](../reports/SENTINEL-CPU-UTILIZATION.md)
retains native395/API127 race passes, named exclusions, actual installed003one
required pass/zero skips, parser/API/regeneration/formatting and owned cleanup.
Failed installed002 remains FAILED; its exact spool failure was not captured.
Final installed acceptance verifies a settled publication/checkpoint crash only.
Next: [interrupted-publication recovery](SENTINEL-INTERRUPTED-PUBLICATION.md), then
remaining Linux/estate/security/release/actual recovery requirements. Full goal
remains IN_PROGRESS/UNQUALIFIED.
