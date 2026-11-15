# Native CPU utilization contract

`SystemCollector` now emits `cpu.utilization`, a gauge in `percent`, alongside
exact raw `cpu.time` counters. The single `cpu` label is `total` or a canonical
kernel core ID such as `cpu0`. The source/capability is `cpu_utilization`.
This follows the existing approved `system` configuration; no new YAML field,
endpoint or storage system is required. [ADR-026](../ARCHITECTURE_DECISIONS.md#adr-026--native-cpu-interval-percentages-with-exact-retained-basis)
and the [source-bound report](../reports/SENTINEL-CPU-UTILIZATION.md) retain scope
and verification. Full Linux support remains unqualified.

The percentage is:

`100 * delta(user + nice + system + irq + softirq + steal) / delta(user + nice + system + idle + iowait + irq + softirq + steal)`

Each counter is subtracted separately as uint64. Sums and division use exact
integer arithmetic, including sums larger than uint64. Only the final percentage
rounds half-up to six decimal places, represented as a normalized decimal string.
Guest and guest-nice ticks are already included in user/nice and are never added
again. Their current, previous and delta nesting is checked. Idle and iowait are
excluded from busy time; steal is included. This is the declared non-idle
accounting convention, not a measurement of application productivity.

No percentage is fabricated for the first observation or after boot uncertainty,
counter reset, incomplete/malformed source, zero elapsed ticks, topology/layout
change, unordered clocks, an interval exceeding twice the configured schedule,
or wall/monotonic disagreement exceeding one second. Canceled collection and
failed publication clear the next baseline. Affected CPUs can be withheld with
partial coverage; derived measurement pressure retains raw counter evidence.
Inspect capability state/code when percentages are absent; absence is not zero.

The shared receiver/client validator recomputes each percentage from complete
continuous raw counters/deltas in the same event. The server additionally fences
approved interval and CPU-count limits. It rejects missing/false coverage,
wrong source/labels/unit and incompatible ratios before durable acceptance.
This proves mathematical consistency within an endpoint's claim, not independent
clock/topology truth or resistance to a local administrator fabricating counters.

Raw originals retain exact decimal values and source clocks. VictoriaMetrics
projection still uses float64 and millisecond timestamps. Query comparison permits
0.0000005 percentage points for the rounded gauge; it does not claim exact raw
uint64 storage in VictoriaMetrics or nanosecond indexing.

Upgrade the receiver before agents. Existing sample bytes and approved config
hashes are unchanged, but old strict receivers reject the new capability. Drain
or retain queued new-format captures under a compatible receiver before rolling
back the receiver. Never rewrite originals to remove the capability or change
capture provenance. An older agent creates no derived gauges for new observations;
historical originals and receipts remain independently retained.

The installed pilot crashes only at a verified settled publication/checkpoint
boundary. Unknown staging after an arbitrary interrupted write still fails closed
and needs inspection; this CPU result does not qualify automatic recovery at every
filesystem write boundary. See [storage semantics](STORAGE-PRESSURE.md) and the
[next recovery plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md).
