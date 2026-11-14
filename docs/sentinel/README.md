# AETHER SENTINEL native Linux core

This is the native collector/lifecycle implementation under [ADR-012](../ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection). It reuses the existing Go module and provides real Linux observations, an encrypted durable sample outbox and an enrolled mTLS client. The complete endpoint and installed Linux qualification remain unfinished. Existing Telegraf host/device deployments remain intact.

## Implemented behavior

`backend/internal/sentinel` contains a collector interface, bounded Linux system sources, strict versioned YAML configuration and a context-aware scheduler. `backend/cmd/aether-sentinel` supplies local `check-config`, `collect-once` and `observe` commands. Observations are written to stdout; they are explicitly `unenrolled`. No local command invents tenant/site/asset identity, successful registration, central receipt or durable delivery.

Optional [process and read-only systemd service collectors](PROCESSES-SERVICES.md) require explicit approved scope and independent schedules. All enabled collectors participate in the same local/enrolled factory. Their absence preserves legacy configuration hashes; state/source gaps remain explicit, and process command lines are excluded by default.

Optional [enrolled file/journald logs](LOGS.md) reuse the existing checkpointed encrypted log queue and central originals/receipts/VictoriaLogs. Per-event identity/config provenance, bounded partial acknowledgments and separate log health are integrated; the [real-store crash/replay report](../reports/SENTINEL-ENROLLED-LOGS.md) qualifies its explicit lab scope.

Optional [native dpkg software inventory](SOFTWARE-INVENTORY.md) adds read-only exact package observations, an independently provisioned encrypted typed queue, committed receipts and reviewed complete-snapshot publication. [Installed evidence](../reports/SENTINEL-SOFTWARE-INVENTORY.md) separates actual native-process/mTLS/PostgreSQL behavior from synthetic delta/browser fixtures and full-release qualification. Local numeric `collect-once`/`observe` do not emit typed inventory.

Optional [explicit-file integrity](FILE-INTEGRITY.md) reads bounded SHA256/metadata under central approval plus exact endpoint-owned path authority. It reuses typed originals/receipts and independently reviewed baselines at schema030. [Installed evidence](../reports/SENTINEL-FILE-INTEGRITY.md) verifies real file changes, failure/restart/replay and SQL authorization/atomicity; recursive watching, attributed actors and automatic incidents remain unfinished.

Optional [TCP, selected DNS, verified certificate and HTTPS probes](NETWORK-PROBES.md) add exact host/IP/resolver allowlists, literal-address pinning, real status/latency and bounded failure states. Existing Telegraf/device probe ownership and qualification remain intact.

Explicit `enroll` and `run` commands add persistent private Ed25519 identity, CA-pinned HTTPS/mTLS, durable encrypted samples, exact acceptance receipts, heartbeat and centrally managed configuration. See [enrollment, transport and queue operation](TRANSPORT.md) for trust settings, commands, storage/retry boundaries and remaining release gates. Component fixtures exercise real TLS sockets; they do not establish central installed authorization or production acceptance.

Same-agent [certificate renewal](RENEWAL.md) retains immutable capture history through new-key activation and restartable metric/log queue metadata conversion. The [schema028 manual/startup pilot](../reports/SENTINEL-CERTIFICATE-CONTINUITY.md) passes separate-daemon mTLS, lost replies, exact historical originals, actual metric/log store visibility and restricted SQL checks. Automatic scheduled expiry and complete Linux production qualification remain open.

The native system collector reads the actual configured proc/sysfs roots:

| Source | Measurements and boundaries |
| --- | --- |
| CPU/process | Aggregate/per-core CPU ticks by reported mode, context switches, processes created, running/blocked tasks and boot epoch |
| Memory/swap | Total/free/available memory, swap total/free and reported buffer/cache/dirty/writeback bytes; Linux `kB` means 1024 bytes |
| Load/uptime | Exact reported load windows, runnable/thread counts and uptime seconds |
| Disk I/O | Major/minor/device-scoped reads, writes, merges, sectors, durations and in-progress operations. Sectors retain the kernel's 512-byte unit; partitions and whole devices are distinct series and must not be summed as independent traffic. |
| Filesystem capacity | Explicit configured local mountpoints: total/free/available/used bytes and total/free inodes. Known remote/FUSE entries are refused from bounded mountinfo before opening/probing; unsupported or missing mounts are unavailable. |
| Network | Interface and sysfs ifindex-scoped receive/transmit counters, errors and drops. Missing ifindex prevents a misleading continuous series across interface replacement. |

Values cross JSON as decimal strings. Integer counters preserve all uint64 bits; no float64 projection is used. Deltas require a previous successful observation of the same series and boot, increasing collection time and a non-decreasing counter. Initial values, source gaps, boot changes, counter resets, unknown boot identity and unordered clocks expose baseline/reset/unknown states and withhold deltas. In-process elapsed intervals use Go's monotonic clock when available; timestamps retain UTC wall time.

CPU ticks use the kernel's reported accounting unit; no fixed clock-tick frequency or percentage is invented. Guest and guest-nice ticks are already included in user/nice accounting and must not be added again when a central calculation combines modes. Aggregate CPU idle can exceed wall uptime on multicore machines.

Each source reports available, explicitly disabled or unavailable with a bounded code. Unreadable, missing, malformed or over-budget sources produce no substituted zero metrics. A recovered source starts a fresh baseline. Kernel reads and counts are bounded; special files and final symlinks are refused and Go directory roots prohibit symlink escape. Configured source roots/mounts and endpoint administrators remain trusted; kernel I/O cannot be forcibly interrupted by Go context. This is a sequential observation across files, not an atomic kernel/mount snapshot.

## Configuration and local operation

Create a YAML file owned by the service administrator without group/other write permissions:

The checked-in [example configuration](example.yaml) contains the same defaults and explicitly enables system collection. It grants no enrollment or transport authority.
When using it directly, remove any group/other write bits first (for example, `chmod go-w docs/sentinel/example.yaml`); the CLI reports the specific configuration rejection reason.

```yaml
schema_version: 1
revision: 1
system:
  enabled: true
  interval: 10s
  timeout: 5s
  proc_root: /proc
  sys_root: /sys
  max_read_bytes: 1048576
  max_cpus: 128
  max_devices: 128
  max_interfaces: 128
  max_measurements: 4096
  filesystems: ["/"]
```

`schema_version` and a positive `revision` are required. System collection is disabled unless explicitly enabled. Omitted collection settings take the shown defaults. Intervals are 1 second to 1 hour; timeout is 100 milliseconds through the configured interval. Reads are 4096 bytes to 4 MiB, CPU/device/interface bounds are 1–1024, and measurements are 32–32768. Configure at most 32 distinct absolute filesystem mountpoints; `filesystems: []` explicitly disables capacity collection. The complete configuration is at most 64 KiB.

The YAML parser rejects unknown/duplicate keys, aliases/anchors/merge keys, custom tags, implicit scalar coercion, unsupported versions, multiple documents, invalid roots and incompatible limits. Configuration hashes cover normalized `schema_version`, `revision`, `system` and present optional collectors, including defaults. Absent optional sections preserve existing hashes. Endpoint-owned `control_plane`, `queue`, `log_queue` and `records_queue` settings are excluded and refused in remotely delivered configuration. Equal effective collector configurations have equal hashes despite YAML comments/key ordering. A local hash is not an approved central configuration or proof against host-administrator tampering. Configuration files must be regular, readable, unchanged during loading and not symlinks; parent directories remain trusted.

From `backend/`, using the supported Go toolchain:

```bash
go build -o /tmp/aether-sentinel ./cmd/aether-sentinel
/tmp/aether-sentinel check-config --config /path/to/sentinel.yaml
/tmp/aether-sentinel collect-once --config /path/to/sentinel.yaml
/tmp/aether-sentinel observe --config /path/to/sentinel.yaml
```

`observe` samples periodically with startup jitter and no overlap per collector. Context cancellation stops the scheduler; a failed stdout publication cancels local observation and returns failure. The generic scheduler allows at most ten collector schedules, bounded concurrency and cancellation deadlines; collector/sink implementations must cooperate with context. It emits partial collection health when sources are unavailable. Ordinary local stdout success proves neither central acceptance nor endpoint persistence.

CLI output has at most one outstanding write. An unresponsive pipe causes a bounded unconfirmed-publication failure and stops further output. A blocked writer can remain outstanding until process exit; partial JSON output must not be interpreted as an accepted event. This local observation mode provides no persistence guarantee.

## Integration contracts and remaining endpoint work

`Collector` exposes `Name()`, `Collect(context.Context) (Collection, error)` and `Close()`. `Runner` accepts scheduled collectors, a context-aware `Sink`, configuration revision/hash and a concurrency limit. A `Sample` contains format `aether/sentinel-sample/v1`, collector, process-local sequence string, local identity state, config provenance and `Collection` with UTC time, boot identity, measurements and source capabilities.

Process-local sequences from local output are not persistent event IDs and must not be used for central deduplication. The enrolled outbox replaces them with a persisted producer UUID/monotonic sequence and stable event UUID, adding immutable agent/certificate identity. Local observation commands still provide no persistence. Counter baselines reset after process restart; no persisted rate continuity is claimed.

Remaining requirements include complete installed central/production-identity integration, scheduled certificate-expiry/outage and approved expired-unissued/CA recovery, broader native inventory, all ten collector families, signed packages/update/rollback and installed distribution/resource/storage/coordinated recovery acceptance. Separate metric/log heartbeat health and ordinary manual/startup renewal have bounded pilot evidence. Enrolled Linux logs reuse the current `logcollector` pipeline; extended native journal/distribution/storage/fleet qualification remains required. The full [SENTINEL audit](../AETHER_SENTINEL_AUDIT.md) remains the requirement/acceptance map.

## Verification scope

[Native storage-pressure/restart evidence](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md)
now verifies the known failed-staging fix under real byte/inode ENOSPC for
metric/log/software queues, SIGKILL/reaped writers and new-process recovery with
unchanged admitted originals/keys/checkpoints. [The runbook](STORAGE-PRESSURE.md)
states the local synthetic receipt and tmpfs boundaries; this does not qualify
continuous collection, enrolled delivery under pressure, media durability or the
full Linux release.

Native fixture tests cover exact values above 2^53, real unit conversion, source failure/recovery, counter/boot/interface transitions, malformed/over-limit inputs, symlink/FIFO refusal and cancellation. Scheduler tests cover deadlines, bounded concurrency, publication failure and honest local provenance. CLI tests cover configuration validation, exact revision strings and failure exits. These are component tests; they do not qualify the complete enrolled endpoint, a production operating-system matrix or the target RSS/CPU envelope.

14 November 2026: component/race checks, static analysis and CLI build passed on Go 1.26.10. The local Linux CLI produced 471 exact-string measurements across eight available sources, matched boot identity/memory/filesystem totals, emitted two ordered samples with counter intervals, exited 0 on SIGTERM and exited 1 for an intentionally stalled stdout pipe. Observed RSS was 8,376 KiB for that short two-sample process; this is not sustained fleet/resource acceptance. The scoped command/results and source identities are retained in `docs/sentinel/verification.json`.

That file preserves the earlier local-core source snapshot. Subsequent transport source identities, executed outcomes, failed host/sandbox prerequisites and component limitations are recorded separately in [transport verification](verification-transport.json).
