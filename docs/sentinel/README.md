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
| CPU/process | Aggregate/per-core CPU ticks and exact valid-interval utilization percentages, context switches, processes created, running/blocked tasks and boot epoch |
| Memory/swap | Total/free/available memory, swap total/free and reported buffer/cache/dirty/writeback bytes; Linux `kB` means 1024 bytes |
| Load/uptime | Exact reported load windows, runnable/thread counts and uptime seconds |
| Disk I/O | Major/minor/device-scoped reads, writes, merges, sectors, durations and in-progress operations. Sectors retain the kernel's 512-byte unit; partitions and whole devices are distinct series and must not be summed as independent traffic. |
| Filesystem capacity | Explicit configured local mountpoints: total/free/available/used bytes and total/free inodes. Known remote/FUSE entries are refused from bounded mountinfo before opening/probing; unsupported or missing mounts are unavailable. |
| Network | Interface and sysfs ifindex-scoped receive/transmit counters, errors and drops. Missing ifindex prevents a misleading continuous series across interface replacement. |

Values cross JSON as decimal strings. Integer counters preserve all uint64 bits; no float64 projection is used. Deltas require a previous successful observation of the same series and boot, increasing collection time and a non-decreasing counter. Initial values, source gaps, boot changes, counter resets, unknown boot identity and unordered clocks expose baseline/reset/unknown states and withhold deltas. In-process elapsed intervals use Go's monotonic clock when available; timestamps retain UTC wall time.

CPU ticks use the kernel's reported accounting unit; no fixed clock-tick frequency or percentage is invented. Guest and guest-nice ticks are already included in user/nice accounting and must not be added again when a central calculation combines modes. Aggregate CPU idle can exceed wall uptime on multicore machines.
The [CPU utilization contract](CPU-UTILIZATION.md) defines the new derived
percentages, withheld baseline/reset/gap behavior, same-event exact basis and
receiver-first upgrades. VictoriaMetrics raw projection remains float64/ms.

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

Native metric admission-refusal accounting now persists lower bounds and recovery
gaps in bounded preallocated authenticated lock metadata. Existing heartbeat,
SQL and console reporting preserve exact decimal counts and distinguish unknown
source loss. [The source-bound report](../reports/SENTINEL-CAPACITY-ACCOUNTING.md)
qualifies short actual private-tmpfs/native/mTLS/PostgreSQL30/VM byte/inode restart
cases and scoped regressions. [Operational semantics](STORAGE-PRESSURE.md#metric-admission-refusal-accounting)
require preserving lock/state/original/key evidence and receiver-first upgrade.
This does not qualify total loss, log/typed accounting, prolonged/fleet resources,
signed releases or full Linux production acceptance.

The subsequent [log accounting report](../reports/SENTINEL-LOG-ACCOUNTING.md)
qualifies bounded native/mTLS/PostgreSQL30/VictoriaLogs logical pressure,
checkpoint-aware source uncertainty, exact restart receipts and reviewed
disablement. [Log reporting/recovery semantics](LOG-ACCOUNTING.md) distinguish
retryable unread bytes from source loss and preserve lock metadata with originals
and keys.372 native/106 API/nine CLI race events, six separate kernel cases and
197 frontend/31 Python checks pass in their declared scopes; all exclusions and
failed attempts remain explicit. Enrolled log/typed kernel pressure, whole-network/
fleet/real-journald/resources, signed releases and actual coordinated recovery
remain separate gates. Full Linux/platform remains IN_PROGRESS/UNQUALIFIED.


The [enrolled family pressure report](../reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md)
now qualifies six bounded byte/inode kernel-ENOSPC cases for file logs, actual
image software inventory and explicit-file FIM through native/mTLS/PostgreSQL30
originals/receipts, plus actual VictoriaLogs for logs. Final installed003 has
seven pass events/zero skips/clean exits/829 unchanged inputs/owned cleanup;
scoped native/API/parser verification and all exclusions/failures remain pinned.
This closes enrolled family-pressure/restart only. Whole-network/fleet/resources,
actual journald/systemd/OS estate, explicit CPU/core percentages, security mappings,
signed packaging/update/rollback and coordinated actual recovery remain open.
Full Linux/platform stays IN_PROGRESS/UNQUALIFIED.

The [CPU report](../reports/SENTINEL-CPU-UTILIZATION.md) supersedes the absent
native percentage gap above: aggregate/core gauges, exact counter derivation and
receiver consistency checking now exist. Native395/API127 scoped race passes and
installed003one required pass/zero skips qualify33 actual kernel→native→mTLS→
PostgreSQL→VM CPU rows and settled-publication crash/lost-reply replay. Failed002,
all exclusions and63 companion pins remain explicit. Unknown staging after an
arbitrary interrupted write still requires inspection; next is the
[reconciliation plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md). Security-event/
systemd/estate/fleet/resources/signed-release/coordinated actual recovery gates
and full Linux/platform IN_PROGRESS/UNQUALIFIED remain.


The [interrupted-publication report](../reports/SENTINEL-INTERRUPTED-PUBLICATION.md)
now records51 preserved baseline boundaries and anonymous metric/typed exclusive
record writes. All16 component record boundaries reopen correctly;10 checkpoint
staging cases remain refused. Queue records require a tested Linux filesystem
supporting O_TMPFILE and service access to unprivileged `/proc/self/fd` linking;
unsupported mechanisms fail explicitly without a named-staging fallback. Existing
ciphertext/identity/receipts remain compatible. Native397/API3 races, kernel six
and actual enrolled metric/family pressure regressions pass in their declared
scopes; all failures/exclusions remain pinned. Component overlays are not installed
syscall-death qualification. Next is authenticated checkpoint/log/bootstrap/
identity/configuration/renewal reconciliation, then remaining estate/release gates.
Full task and Linux/platform remain IN_PROGRESS/UNQUALIFIED.


The subsequent metric/typed checkpoint increment in the
[publication report](../reports/SENTINEL-INTERRUPTED-PUBLICATION.md) implements
complete HMAC-bound candidates with exact target/prior/content/key/identity
fences. Owner originals/receipt/sequence/history/marker/accounting validation
precedes promotion or confirmed deletion; invalid inspection preserves all files.
Recovery-write failures stop collection and retain uncertainty.124 preserved
component crashes/recoveries and ten actual byte/inode full-tmpfs recovery cases
pass; eight enrolled pressure regressions verify compatibility separately.
These results are not an arbitrary installed syscall-death or filesystem-estate
claim. Log publication/bootstrap/identity/configuration/renewal recovery remains
unimplemented; legacy unknown staging remains preserved/refused. Never delete
unknown files, reset queue state or infer safe recovery from a heartbeat.
Keep candidate/state/lock/marker/originals/keys together during protected backup
or diagnosis. Finished ciphertext/checkpoint/receipt formats stay compatible;
older agents refuse unfinished new candidates, so rollback requires successful
reconciliation first. Unsupported O_TMPFILE/proc linking has no unsafe fallback.
Next is log owner recovery and its exact occurrence/cursor/accounting gates.
Full task/Linux/platform remains IN_PROGRESS/UNQUALIFIED.


The [log publication follow-up](../reports/SENTINEL-LOG-PUBLICATION.md) now
implements unnamed events and authenticated complete cursor candidates with a
distinct source/namespace/agent/key binding and pinned private single-link reads.
Original/position/active/history/accounting validation precedes promotion; cursor
progress does not authorize ACK deletion.142 controlled log/124 metric-typed cases,
eight new log kernel recovery cases and eight actual enrolled pressure cases pass
in named scopes. Unchanged cursor saves avoid unnecessary checkpoint allocation.
Initial key/state/marker bootstrap, identity/configuration/renewal and legacy
unknown staging remain unfinished/preserved; never reset or delete unknown data.
Next is authenticated never-used bootstrap intent/recovery. Arbitrary installed
syscall death, filesystem/proc/service estate and full Linux/platform are still
UNQUALIFIED. No production operation is implied.


The [bootstrap follow-up](../reports/SENTINEL-BOOTSTRAP-PUBLICATION.md) now
implements complete private never-used initialization intents for metric state,
typed state/marker and log key/state. Startup resumes exact missing initial bytes
only while the owner, whole directory and empty locked inode validate. A permanent
completion seal forbids treating missing completed state as new setup. Unknown
legacy staging and prior accounting/originals remain preserved; old binaries
refuse the new seal and downgrade needs review. Existing receipt/API contracts
remain. Locked-inode accounting initialization, identity/configuration/renewal,
installed arbitrary interruption, filesystem estate and full Linux release remain
open. The runbook/report record exact source-bound verification and limitations.


The [ledger initialization follow-up](../reports/SENTINEL-LEDGER-BOOTSTRAP.md)
now includes exact inactive initial accounting slots in bootstrap schema2,
retaining the outer publication-v1 filenames. Recovery appends only a missing
exact initial suffix to the same owned locked inode. It never truncates, replaces
or resets that ledger. A schema2 completion seal binds the locked filename/initial
slot hash and requires a full ledger before normal slot validation. Legacy v1
file-only intents remain restricted to an empty lock; unknown legacy partial
ledgers stay preserved. Identity/configuration/renewal publication, installed
arbitrary syscall death, filesystem estate and full Linux qualification remain
open. Earlier reports retain their historical scope.


## Initial enrollment interruption

[The scoped report](../reports/SENTINEL-ENROLLMENT-PUBLICATION.md) records anonymous initial `pending.json`/`identity.json`
publication and exact retained CSR/key retry validation. A matching completed
initial intent is reconciled during identity loading without replacing credentials.
Unknown legacy staging, unsafe files, orphan applied/renewal state or mismatched
identity/CSR/key fail preserved. Keep these files for inspection; do not remove
them or re-enroll to bypass the fence. Renewal/configuration replacement and
production/filesystem-estate qualification remain separate open gates.

```bash
python3 scripts/run-sentinel-enrollment-crashes.py \
  --name sentinel-enrollment-new-crashes --go /path/to/go --disposable-lab
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-enrollment-new-kernel --go /path/to/go \
  --mode enrollment-kernel --disposable-tmpfs
```

The runners accept an existing `GOCACHE` environment override for disposable build
storage. Go1.26 testing.TempDir prefers GOTMPDIR; FIM fixtures need a canonical
path outside `/dev`. Preserve the agent's physical-storage reserve during labs;
compilation/cache pressure must not be mistaken for successful ingestion.


## Interrupted renewal publication

[The renewal report](../reports/SENTINEL-RENEWAL-PUBLICATION.md) defines independent
next-key/request/issuance/history/activation-receipt fences. Ordinary identity load
can reconcile a complete validated proposal. Never delete unknown staging, pending
keys or receipts, or re-enroll to bypass failure. A mismatched cached manifest after
ambiguous publication requires restart; current central activation/revocation is
still checked. Old binaries refuse the optional local `activation` field and new
candidate names, so downgrade needs review of any unfinished transition.

```bash
python3 scripts/run-sentinel-renewal-crashes.py \
  --name sentinel-renewal-new-crashes --go /path/to/go --disposable-lab
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-renewal-new-kernel --go /path/to/go \
  --mode renewal-kernel --disposable-tmpfs
```

The crash runner uses a private task `/dev/shm` compilation directory and preserves
stopped state under the workspace-owned lab. Certificate/receipt fixtures cannot
qualify installed central/store operations. Preserve source archives and private
keys/spools; compressed test binaries require decoded-hash verification on restore.

## Approved configuration cache recovery

[Configuration evidence](../reports/SENTINEL-APPROVED-CONFIGURATION.md) records
issuer signatures, online legacy adoption, disconnected signed-cache restart and
independent publication recovery. Identity loading inspects a candidate without
applying it; collector/local-policy validation precedes promotion. Preserve unknown
candidates and exact prior state. See [deployment](DEPLOYMENT.md) and
[transport](TRANSPORT.md) for upgrade/downgrade behavior.

```bash
python3 scripts/run-sentinel-configuration-crashes.py \
  --name sentinel-configuration-new-crashes --go /path/to/go --disposable-lab
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-configuration-new-kernel --go /path/to/go \
  --mode configuration-kernel --disposable-tmpfs
```

Use unique evidence names, a non-root account, permitted disposable localhost
listeners, the documented Go toolchain and the existing `python:3.11-slim` Docker
image for kernel checks. Private workspace scratch and stopped-state evidence are
retained. Component signatures/receipts and syscall overlays do not qualify
installed SQL/stores, media loss, filesystem estate or production operation.

## Signed offline package lifecycle

[Release runbook](RELEASES.md) and [scoped report](../reports/SENTINEL-SIGNED-RELEASES.md)
cover independently pinned publisher signatures, inert Debian executable/service
packages, retained compatible rollback, non-destructive uninstall and explicit
pending-operation resume. `aether-sentinel version` needs no configuration;
`inspect-installation --config PATH` validates policy/lock paths without opening
credentials or queues. Disposable Debian13/amd64 acceptance is separate from
commissioned account/system-manager/enrollment/estate/publisher/production gates.


## Per-input log observations

The negotiated `input_status` format1 reports each configured input as `pending`
(no completed poll), `available` (one completed poll), or `attention` (a completed
poll with bounded known issues). The console displays the poll clock and separates
queue admission pressure from file checkpoint/source, journal cursor/access,
rewrite, oversized-record, integrity and unconfirmed outcomes. Several issues can
coexist. No paths, log contents or arbitrary error text enter this report.

A pending input remains `input_unavailable` in the legacy summary. Legacy reports
carry no verified per-input poll clock or reason; their available/unavailable
labels alone cannot diagnose access or confirm the first poll. A fresh runtime can
return to pending with a newer report clock. Replays cannot erase a completed poll
at the same clock. Completed polls do not attest coverage, delivery receipts or
absence of historical gaps. Durable accounting remains independent and may retain
source-gap uncertainty after access recovers.

The native client starts with the legacy heartbeat body and requests
`log_input_status=1`. It sends details after a validated format1 advertisement.
A failed network heartbeat resets negotiation; downgrade can produce one
unconfirmed heartbeat before legacy recontact. The receiver advertises support
only when requested, preserving strict older responses. Queues, identities and
original/checkpoint/receipt durability are unchanged. Reports publish on the
existing status/heartbeat schedules; observation clocks can precede contact.

The disposable qualification runner requires an ordinary non-root account,
PostgreSQL17 executables, the documented Go toolchain, and an existing actual
VictoriaLogs binary. It creates a new private loopback cluster and test-owned
children; it does not use or modify the running endpoint. Set
`NOC_TEST_VICTORIALOGS_BINARY` to a provisioned absolute executable path when the
local development default is absent. Use a unique name to preserve prior evidence:

```bash
python3 scripts/run-sentinel-log-health.py --disposable-lab \
  --name sentinel-health-new-lab --go /path/to/go
```

The full declared lab workload is384 labelled non-UTF8 records in three finite
files, with a128-event queue, an outage, temporary source-name absence, an
ambiguous committed reply and one SIGKILL/restart. Exact originals, per-input
receipts, actual VictoriaLogs visibility and non-owner SQL receiver denials are
checked. See the [health report](../reports/SENTINEL-LOG-HEALTH-DRAIN.md) for exact
source identities/results. This workload does not qualify continuous arrivals,
the running10000-event queue, sustained fairness, fleet capacity or production.
