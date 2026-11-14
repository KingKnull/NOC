# Collector disk buffering and restart recovery

14 November managed storage guard increment: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](COLLECTOR_STORAGE_GUARD.md), [verification](../artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

13 November telemetry admission increment: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](TELEMETRY_ADMISSION.md), [verification](../artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

B-41 now includes an independently approved, optional native Telegraf disk buffer. The implementation target is **Telegraf 1.40.3**. Upstream still marks this feature experimental. This delivery provides restart persistence for admitted metrics; staged rollout/rollback, bounded outage budgets, automated backlog repair, filesystem exhaustion and real HTTP/store/power-loss qualification remain open.

The production path remains Telegraf → authenticated AETHER ATLAS ingress → local VictoriaMetrics. Collection mode and review evidence are retained in the connector's approved definition and authenticated by its configuration hash. This buffering increment introduced no migration; the current PostgreSQL migration set ends at 021.

## Select and review the buffer

In the collector enrollment or configuration proposal, choose **Unsent sample storage → Disk** and record the collector owner's reserved-storage, monitoring and restart evidence. A different lead or administrator reviews this alongside the monitored asset, input target, heartbeat budget and profile replacement. Disk proposals without nonblank evidence, evidence longer than 4,000 characters and unknown modes are rejected. Approval revalidates the decision and current asset/site binding.

The local API fields are `buffer_mode` (`memory` or `disk`) and `buffer_evidence`. Omitted mode inherits the active approved choice and, when omitted too, its evidence. An older client cannot silently downgrade an existing disk buffer. First enrollments and legacy approved definitions without a mode keep memory behavior. Selecting memory retains the 10,000-metric memory limit and its restart-loss behavior. Selecting disk emits:

```toml
[agent]
  buffer_strategy = "disk"
  buffer_disk_sync = true
  buffer_directory = "/var/lib/telegraf-noc/buffer/COLLECTOR_UUID/APPROVED_DEFINITION_HASH"
```

The actual export supplies the UUID and hash. Operators cannot supply arbitrary spool paths or disable synchronization through enrollment fields. Each approved revision uses its own directory; another collector or revision cannot consume the previous revision's backlog accidentally. Telegraf creates a further output-plugin-ID directory inside this location. Changing output settings or credentials can change that ID; those changes require a backlog-aware commissioning plan.

The generated config contains credential-variable references. It never includes the saved ingress credential or upstream passwords. Local configuration export checks current scope, definition integrity and the reviewed buffer policy, then records an audit event. The returned metadata includes the directory and qualification target.

## Reserve storage and install

Follow [Telegraf enrollment](TELEGRAF_COLLECTION.md) for identity, target configuration, TLS and installation. The supplied [systemd unit](../deployment/telegraf-noc.service) creates `/var/lib/telegraf-noc` with mode 0700, owned by the assigned service user, and permits that state directory under `ProtectSystem=strict`. `UMask=0077` protects newly created buffer files. For direct launches outside systemd, provision the equivalent private service-owned directory before starting collection. An optional [managed commissioning path](COLLECTOR_HOST_FENCING.md) now holds an inherited collector-wide lease, retains a restart fence and wraps native capture with live lock verification. Its separate unit is not activated by this increment; direct launchers are outside the managed scope.

Reserve and monitor a dedicated local filesystem or a separately enforced filesystem quota for this collector state. **`metric_buffer_limit` does not cap the disk WAL.** A quota protects the host filesystem; it does not guarantee samples survive quota exhaustion. Establish measured arrival rate, available space, maximum admitted backlog age and recovery drain rate for the actual plugin/device estate. Monitor `telegraf_internal_write_buffer_size`, output write errors, oldest delivered sample clocks and local storage headroom independently of central delivery. Central alarms cannot report new collector disk state during a disconnected site.

The [local capacity inspector](../scripts/check-collector-buffer.py) now measures file logical/allocated bytes, directory allocation and filesystem bytes/inodes available to its execution identity. Run it on the collector host using the exported disk configuration and your declared byte limits; this example uses a 1 GiB usage ceiling and a 256 MiB filesystem reserve:

```bash
python3 scripts/check-collector-buffer.py \
  --config /etc/telegraf/telegraf.conf \
  --storage-budget-bytes 1073741824 \
  --reserve-free-bytes 268435456 \
  --output /path/to/new-private-capacity-report.json
```

Exit 0 means only `capacity_within_declared_limits` at the observation interval; exit 1 means `capacity_attention`; exit 2 means `unverified` or the evidence file could not be written. An unreadable/missing spool, invalid configuration, symlink, repeated inode, special file, nested filesystem or incomplete scan cannot produce a within-limits result. Scans admit at most 10,000 entries, 16 nested levels and a five-second best-effort deadline; blocking filesystem calls are not forcibly interrupted. Reports expose identities/digests and aggregate measurements, with no WAL contents, filenames, endpoint URLs or credentials. New evidence files are private and existing files are never overwritten. The tool neither sends pages nor stops/restarts collection, rewrites spools or enforces a quota.

Logical size is included conservatively for sparse files; reported headroom is an upper bound under declared limits and current filesystem availability, not reserved capacity or a measured outage/drain envelope. Filesystem observations are not an atomic snapshot and other processes can consume space afterward. A configuration digest binds inspected bytes but cannot establish organizational approval. Queue emptiness and sample age always remain `unverified`: neither zero bytes nor file modification time establishes either fact. Local scheduling/gateway/host-permission qualification, actual quota enforcement, backlog age and real exhaustion/power-loss qualification remain open. [Capacity evidence](../artifacts/verification/collector-capacity-020.json) includes the isolated installed-Telegraf WAL exercise; [local alarm evidence](../artifacts/verification/collector-capacity-watchdog-020.json) covers the new durable alarm path.

### Durable local capacity alarms

The [watchdog](WATCHDOG.md) now supports optional collector-host `capacity_probes`. A separate [collector-capacity service](../deployment/noc-collector-capacity.service) uses the Telegraf service identity to inspect its private spool and keeps its own SQLite state/outbox. It can report storage pressure or an unverified inspection through an independent gateway while the central NOC is unavailable. The existing separate-host outage watchdog remains required for failures of the collector host itself.

Commission the [capacity example](../watchdog/collector-capacity.example.json) with the actual exported configuration SHA256, collector UUID, approved revision and byte budgets. Example zero digests and the example UUID are placeholders. Each observation checks all three identities before opening the spool. A changed config, missing/unreadable spool, unsafe entry or incomplete scan yields `capacity_unverified`, never a healthy result.

Three failed cycles fire by default; two complete within-limit inspections recover the same episode. Persisted retries use a stable notification UUID, and recovery waits behind the firing message. `collector_capacity_watchdog` payloads contain collector/configuration identities and a bounded error class; they exclude paths, filenames, WAL data and secrets. Gateway acceptance remains distinct from recipient delivery or human engagement.

Install the reviewed watchdog under `/opt/aether-atlas/watchdog/watchdog.py` **and** its bundled inspector under `/opt/aether-atlas/scripts/check-collector-buffer.py`. Use `/etc/noc-collector-capacity/config.json`, the configured local CA, a dedicated root-owned `0600` gateway token and the new systemd unit. The unit provides a private writable monitor-state directory; `ProtectSystem=strict` leaves the collector's spool read-only to this service. Check exact user/group, state ownership and gateway support on the collector host before activation.

Read monitor state with `--status`; this reads SQLite only and performs no probes, spool inspection or dispatch. `--once` can send real pages. New capacity policy, collector identity, config path/hash/revision or budgets change the durable routing fingerprint: stop and reconcile retained episodes/outbox before commissioning that policy. Do not discard pending alarms to force a configuration update.

This is a scheduled alarm, **not a hard quota or write-admission guard**. Polling can miss rapid growth; remote probe and filesystem delays extend the cycle. The monitor cannot emit new alarms when its host/storage/process is down, and its own outbox needs reserved capacity and external freshness monitoring. Retain an enforced filesystem quota/dedicated-storage plan and qualify real shortage, permissions, TLS/gateway delivery and restart behavior independently.

Validate with the protected environment available:

```bash
telegraf --config /etc/telegraf/telegraf.conf --test
```

`--test` checks input collection and parsing; upstream substitutes a discard buffer in this mode. It does **not** exercise WAL persistence, successful delivery or restart recovery. Start only the selected collector unit, then inspect heartbeat/source samples and current configuration identity in the console.

## Outages, retries and changes

During a network/API/store outage, successful native WAL writes retain metrics with their original source clocks. Restarting the same approved configuration reopens its backlog. Synchronized writes reduce process-crash loss; they do not prove power-loss durability for an unqualified storage device. A failed native WAL write, corrupt WAL, exhausted storage or failed input can still lose or stop collection. Record and escalate such gaps; do not infer healthy inventory from a running process.

Ingress remains at least once. HTTP 204 follows store acceptance and coverage commit; interruption can require another delivery of an already stored sample. Existing timestamp/series deduplication and source-clock coverage semantics apply. Replayed old data cannot refresh heartbeat to delivery time or recover a currently silent stream.

The existing ingress age budget is 24 hours. Wrong-revision and expired batches are rejected and Telegraf retries those HTTP errors by default. Native buffering does not provide automatic dead-letter handling: one such batch can obstruct later delivery. Monitor lag well before that boundary. If it is crossed, stop collection and retain the exact private spool/configuration for an independently reviewed repair procedure. The [replay review](COLLECTOR_REPLAY_REVIEW.md) now checks a supplied serialized batch against current approval without delivering or changing it; the separate [native-WAL exporter](COLLECTOR_WAL_EXPORT.md) now supplies bounded offline review batches. The [repair control workflow](COLLECTOR_REPAIR.md) now provides admission fencing and independent disposition/report/release reviews. The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now uses signed current host claims and preserves exact originals through an atomic exchange. Its operating qualification, selected rebuilding/replay, journal-bound local release/rollback and automatic expiry quarantine remain required. No feature in this delivery silently discards, re-tags, migrates or deletes a rejected backlog. Do not configure Telegraf's `non_retryable_statuscodes` as a repair mechanism: upstream returns success while explicitly losing those metrics.

Drain and verify the current backlog **before approving a replacement configuration or rotating credentials**. New approval changes the accepted revision, so an older revision's batch will no longer be admitted. Export/deploy the new config and commission its fresh clocks. Preserve the retired spool under the installation's evidence policy; automated rollout acknowledgements, rollback across outstanding revisions and collector-spool retention/holds are not implemented.

## Installed-binary verification

On a build host with the approved Telegraf binary and Python 3.11+, run the committed test:

```bash
cd backend
NOC_TEST_TELEGRAF=/usr/bin/telegraf go test ./internal/platform \
  -run '^TestCollectorNativeDiskBufferCrashRecovery$' -count=1 -v
```

The test generates an approved disk config, then the [isolated smoke harness](../scripts/smoke-telegraf-buffer.py) reuses its agent, revision tag and JSON settings. It substitutes a deterministic file input and a failing command sink in a private temporary directory. No command input/output is added to production templates. After observing an output failure and a native WAL, the harness kills Telegraf with SIGKILL, changes the input sample, restarts the same config and verifies the recovered metrics equal the original serialized batch. A memory-mode control proves the old sample disappears after the same crash. Every temporary process is reaped.

The Go test then feeds each actual recovered JSON batch through NOC normalization and authenticated, approved-revision ingress. Exact original identities must all survive; only identical repeated copies are allowed under the at-least-once contract. The test advances the clock until both heartbeat/sample alarms fire and repeats the old retained batches, verifying both alarms remain firing. Store writes in this part use an explicit test double; this is not a real VictoriaMetrics receipt. See [the collector-buffer verification record](../artifacts/verification/collector-buffering-020.json).

Run the harness separately with a downloaded approved disk-mode Linux-host config for a private synthetic report:

```bash
python3 scripts/smoke-telegraf-buffer.py \
  --telegraf /usr/bin/telegraf \
  --config /path/to/approved-telegraf.conf \
  --report /path/to/new-private-buffer-report.json
```

The harness never launches the downloaded config's real HTTP endpoint or real device inputs. Qualification must additionally cover actual service permissions, HTTP/TLS response/retry behavior, store deduplication/restart, credential changes, backlog age, filesystem exhaustion, corruption, power loss, outage capacity and local alarms before operational reliance. See [build status](BUILD_STATUS.md) and [the implementation gap register](IMPLEMENTATION_GAP_REGISTER.md).

Upstream references: [configuration and experimental status](https://github.com/influxdata/telegraf/blob/v1.40.3/docs/CONFIGURATION.md), [native WAL implementation](https://github.com/influxdata/telegraf/blob/v1.40.3/models/buffer_disk.go) and [buffer selection](https://github.com/influxdata/telegraf/blob/v1.40.3/models/buffer.go).

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. Installed Telegraf restores the selected record from an isolated copy; the source remains restart-fenced. Journal-bound local release/rollback, custody/holds, quotas, actual source delivery and full operating qualification remain open.

13 November original-preserving backout increment: [separate current backout authority](COLLECTOR_BACKOUT.md) now binds exact retained original evidence and the actual current spool snapshot. Independent proposal/approval fences admission and increments generation; a fresh signed claim gates a synchronized original/current directory exchange, preserves both identities and keeps the managed fence. Read-only interruption inspection resumes no claim. [Evidence](../artifacts/verification/collector-backout-020.json) includes source/race/filesystem checks and installed Telegraf after managed selected replay with test keys/API claim double. Consumed-backout review/retry, postbackout reconciliation/restart, duplicate/rejected-record disposition, custody/holds, quotas and live production qualification remain open; B-41/TEL-003/TEL-020 are incomplete.
