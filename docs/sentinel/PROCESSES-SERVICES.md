# Native process and service collection

This phase adds two actual `Collector` implementations to the shared scheduler used by local `collect-once`/`observe` and enrolled `run`. Sources remain read-only. Samples use the existing exact numeric measurement contract; process inventory, security events and arbitrary execution are outside this phase.

## Configuration and compatibility

Both sections are optional and disabled when absent. Absent sections remain nil/omitted from canonical JSON, preserving existing schema-version-1 configuration hashes exactly. The legacy enabled-system/default hash remains `c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda`; the test freezes the pre-phase binary result. Adding an explicit section, including a disabled section, changes the managed configuration and needs a new approved revision. Its normalized defaults enter the hash. Old clients that do not know these sections reject them; distribute collector support before assigning such configuration. Existing sample/enrollment/receipt wire contracts are unchanged.

The managed hash covers schema/revision/system plus present process/service sections. Trust/identity/queue remain local and excluded. Unknown/duplicate keys, implicit types, unsupported scopes and invalid limits fail validation. `ManagedYAML` round trips effective defaults and duration units.

Add only approved process/service scopes to the normal YAML. The system collector can independently remain enabled or disabled:

```yaml
processes:
  enabled: true
  interval: 10s
  timeout: 5s
  proc_root: /proc
  names: [postgres, aether-sentinel]
  pids: []
  uids: []
  all: false
  include_command_line: false
  max_read_bytes: 65536
  max_enumerated: 4096
  max_processes: 128
  max_measurements: 4096
services:
  enabled: true
  interval: 10s
  timeout: 5s
  units: [systemd-journald.service, postgresql.service]
  max_read_bytes: 65536
  max_units: 16
  max_measurements: 4096
```

These names are examples, not evidence that the corresponding process/unit exists or is available. Process names, numeric PIDs and real UIDs are exact OR scopes. Enabled process collection requires at least one configured selector or explicit `all: true`. Up to 128 names/PIDs/UIDs are allowed; no patterns or implicit broad scope. Names match the kernel comm field, which may be truncated by Linux. PID selectors do not silently follow a new process name and need operator ownership of scope.

Each collector independently schedules 1 second–1 hour, with a timeout from 100ms through its interval. Process per-file reads are 4–256 KiB, numeric enumeration is capped at 1–65,536 entries, selected processes at 1–512 and total measurements at 8–4096. A selected-process bound cannot exceed the enumeration bound. Service configuration permits 1–16 exact canonical `.service` units and 4–256 KiB combined stdout/stderr per query. Each selected process consumes four measurements; each available unit consumes four or five. Cardinality/read/timeout limits report gaps and omit unobserved data, rather than substituting zero or silently claiming full coverage.

## Process source and privacy

The collector streams numeric proc entries, sorts the bounded candidate set, pins each proc directory and reads `stat`/`status`. It checks PID, kernel start ticks and comm again after gathering the observation. Exit/reuse/exec-name races discard the inconsistent observation and report a gap. Stable labels include PID, start ticks, comm name and real UID. State is an exact kernel letter on resource gauges. CPU counters omit mutable state labels; name/UID changes create a fresh series baseline.

`process.cpu_user` and `process.cpu_system` retain exact kernel accounting ticks with boot/series-aware deltas. No clock-tick rate or CPU percentage is invented. `process.rss` multiplies the reported RSS pages by the actual OS page size; `process.threads` retains the reported count. Snapshots across stat/status are sequential, not an atomic process snapshot. A process that vanishes is omitted; no synthetic exited-state event or zero RSS is emitted.

Boot change, counter decrease, missing/denied/malformed source, source gap, unknown boot and unordered time expose baseline/reset/unknown states. Reused PID with new start ticks never inherits previous CPU rates. Enumeration/cardinality gaps are explicit. No matching configured process reports `no_matching_process`; it does not imply that the application is healthy or stopped globally.

Command lines are never opened by default. Explicit `include_command_line: true` reads at most 1024 bytes and adds a normalized NUL-separated argument string only to resource-gauge labels. It can include sensitive arguments, so opt-in scope belongs to deployment approval and access/retention controls. Oversized/malformed/denied command lines are omitted with a separate capability gap while other valid resources remain observable. No environment, executable path, files, descriptors, memory contents or command execution is collected.

## Read-only systemd source

Service collection requires a systemd PID 1 and local systemd runtime. Non-systemd, missing runtime, denied access, untrusted/missing helper and unknown units/states remain explicit unavailable/partial outcomes. This phase does not replace another init manager or infer application reachability from a unit state.

The only production helper is fixed `/usr/bin/systemctl`. Its parent paths and ELF inode must be root-owned and not writable by group/others. The collector opens it without symlink traversal and executes its pinned descriptor with sanitized locale/pager environment. Arguments are fixed `show`, no pager/no password prompt, an explicit property list, `--`, and one configured safe unit name. No shell, patterns, caller-selected path, environment-derived D-Bus endpoint or start/stop/restart/update action is exposed. Cancellation kills the helper process group; output and post-cancellation pipe wait are bounded.

Properties are `Id`, `LoadState`, `ActiveState`, `SubState`, `Result`, `NRestarts`, `ActiveEnterTimestampMonotonic`, `StateChangeTimestampMonotonic` and `InvocationID`. Duplicate/missing/unknown properties and mismatched canonical unit identity fail closed. Old systemd versions without required properties are not silently treated as supported. Use canonical unit IDs; aliases with a different reported `Id` are refused.

`service.active` is 1 exactly for reported `ActiveState=active`; `service.failed` is 1 exactly for `failed`. Other known states produce 0 for those narrow flags while retaining exact active/sub/result labels. This does not assert successful health checks, application availability or incident cause. `service.restarts` is the exact manager-reported restart counter with observed resets/gaps; it is not a historical count of every operator restart.

`service.state_change_monotonic` preserves the reported state-change timestamp. `service.active_uptime` exists only for an active unit with a valid activation time, using actual `CLOCK_MONOTONIC` to match systemd. `/proc/uptime` includes suspension and is not substituted. Missing/future/incompatible activation time omits uptime and marks that unit partial. These are observed state/property snapshots; intermediate transitions between polls are not reconstructed or called an event history.

Unit-specific capability sources are `service_unit.` followed by the first 16 hex SHA-256 characters of the exact configured unit name. The configuration and each measurement's `unit` label provide the mapping. Aggregate `services` capability and unit-specific gaps disclose partial scope without fabricated unit measurements.

## Verification and remaining work

Component tests include exact CPU values above 2^53, RSS page conversion, permission/malformed/exit/reuse/reset/gap cases, default command-line exclusion and explicit opt-in budget, real current-process and ephemeral-child observations, state/failure/restart/monotonic uptime fixtures, safe unit/helper trust, real helper subprocess cancellation/output limits, canonical hash compatibility, CLI collection, and actual encrypted queue/mTLS receipt delivery. The enrolled daemon test exercises all three enabled collector schedules, persists managed configuration and buffers after disconnection.

The service success data in fixture tests is clearly test data. This workspace has PID 1 `codex`, and its `/usr/bin/systemctl` inode is not root-owned; real service collection must report unavailable. No successful installed systemd/application qualification is claimed. See [this phase's evidence](verification-processes-services.json), while [earlier transport evidence](verification-transport.json) and [local-core evidence](verification.json) retain their historical source snapshots.

Production/resource/installed qualification remains **UNQUALIFIED**. Remaining gates include distribution-specific proc/systemd permission behavior, large-process/cardinality/RSS/CPU benchmarks, suspend/reboot/unit lifecycle/manager reset tests, current central authorization/projection/UI, install/update/rollback and end-to-end storage recovery. Native inventory/security/log families need their own typed contracts and retained bytes where applicable; they are not encoded as decorative numeric measurements to satisfy a feature count.
