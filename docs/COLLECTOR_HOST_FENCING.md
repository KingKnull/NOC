# Managed collector host fencing and capture

14 November managed storage guard increment: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](COLLECTOR_STORAGE_GUARD.md), [verification](../artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

B-41 now has an optional Linux managed launch path for Telegraf 1.40.3. It holds a collector-wide lease across configuration revisions, retains a durable restart fence and captures supported native WAL files while retaining the managed lease and coordination lock. [Verification](../artifacts/verification/collector-host-fence-020.json) includes filesystem/process tests and two exercises with installed Telegraf and a failing synthetic command sink. Production readiness and TEL-003/TEL-020 acceptance remain open.

The [API repair fence](COLLECTOR_REPAIR.md) blocks central admission. This host tool is a separate local maintenance control: it does not authenticate API approval, perform spool replacement/replay or release a fence. [Signed current authority snapshots and one-use claims](COLLECTOR_AUTHORIZATION.md) now exist as a separate foundation. The complete local repair/release lifecycle and installed authorization qualification remain unfinished.

## Managed scope and identities

[collector-host.py](../scripts/collector-host.py) implements `run`, `fence`, `status` and `capture`. `run` uses the exact reviewed configuration SHA256, collector UUID, definition revision and ELF binary SHA256. It verifies the pinned executable reports Telegraf 1.40.3. This version string is a compatibility check; the reviewed hash binds the executable. The tool supports memory or synchronized disk buffering; native capture requires disk mode.

The collector's private control directory contains `locks.json`, `coordination.lock`, `lease.lock`, `running.json`, `fence.json` and separately named fence observations. Lock files are created only by the atomic namespace initializer. Existing missing, replaced, hardlinked, symlinked or unsafe locks/registry fail closed. Interrupted initialization requires investigation; rerunning never recreates lost locks. Persisted running/fence records also bind lock device/inode identities. Preserve this directory alongside spool/configuration evidence.

The lease is shared across all revisions of one collector. Telegraf inherits its open-file description, so killing only the Python supervisor leaves the child holding the lease. Another managed launcher cannot start while any holder retains it. Configuration bytes are supplied through a sealed memfd; changes to the source file do not alter those launched bytes. The executable is launched from its reviewed open inode. Configuration is limited to 64 KiB, executable inspection to 512 MiB with elapsed/read bounds; individual filesystem operations are not forcibly interrupted.

`fence` records intent before signaling or awaiting the lease. It verifies boot identity, process start ticks, PIDFD identity and the inherited lease descriptor before signaling a saved supervisor or orphaned Telegraf. A stale PID file never authorizes a numeric-PID signal. The supervisor forwards TERM and, after five seconds, KILL to its owned child. The fence waits at most 15 seconds for the managed lease; a timeout retains the intent. A retry for the same repair and configuration retains the original nonce and fence bytes. Conflicting identities fail closed.

`capture` holds both locks throughout the exporter operation and verifies the retained exclusive locks through Linux `/proc/self/fdinfo`. It checks the configuration, registry, named lock and fence identities at entry, after decoding and immediately before archive publication. A JSON observation cannot substitute for the live guard. The manifest adds scoped `managed_fence.capture_start` and `capture_end` observations; exact source bytes and the [exporter's bounds](COLLECTOR_WAL_EXPORT.md) still apply.

These controls cover **managed launchers and inherited lease holders only**. A direct Telegraf launch, other WAL consumer, privileged host changes, a different control root or external writer can bypass that scope. Establish ownership of every writer and restart path separately. The evidence always retains `source_quiescence=not_established`, unverified live queue age/emptiness and unverified service recovery. Acquiring a local lock does not prove the complete source tree is globally quiescent.

## Commissioning template

[telegraf-noc-managed.service](../deployment/telegraf-noc-managed.service) is an optional commissioning template. The existing [direct service](../deployment/telegraf-noc.service) remains the default; no service is installed or activated by this increment. The managed unit conflicts with the two conventional direct service names, which does not cover custom launchers or manual processes. Its restart policy stops on host-control exit 2, including a durable fence or invalid binding.

On the permitted qualification host, deploy the reviewed `collector-host.py`, `check-collector-buffer.py` and, for capture, `export-collector-wal.py` together under `/opt/aether-atlas/scripts`. Review their source/build identities and install the reviewed Telegraf/decoder artifacts. Retain the existing credential-variable environment in `/etc/telegraf/noc.env`; the managed unit reads it as well as the new identity file. Populate `/etc/telegraf/noc-host.env` from the [example](../deployment/noc-host.env.example) with exact collector/configuration/binary hashes. The operating user must be able to read the approved configuration; no group/other write access is allowed. Control directories/files must be owned by the operating identity with modes 0700/0600. Use the same identity and absolute control root for every command.

Validate the supported Linux/Python 3.11+ PIDFD, memfd sealing, `/proc` and filesystem/flock behavior. Independently stop and commission all original restart paths before using the optional unit. Preserve affected evidence before maintenance. Systemd activation, service-user permissions, reboot behavior, power loss and the unit's actual containment still require installed qualification; the synthetic process exercises do not establish these outcomes.

The control root must lie outside the entire configured `buffer` tree. Do not delete/recreate locks, move control directories, use a fresh control root or edit `fence.json` to resume. There is deliberately no local unfence/release command. An API release does not release this host fence. Keep the commissioning scope bounded to environments with an independently approved preservation/recovery procedure until signed current release and retained-original rollback are implemented.

## Fence, status and capture

Replace placeholders with the retained identities. These commands run under the managed collector's operating identity:

```bash
python3 scripts/collector-host.py fence \
  --config /etc/telegraf/telegraf.conf \
  --collector COLLECTOR_UUID --revision APPROVED_DEFINITION_SHA256 \
  --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control --repair-id REPAIR_UUID
```

`run` and `fence` may initialize a new control namespace. `status` and `capture` are read-only with respect to the control namespace and refuse a missing/uninitialized namespace. Status requires the same configuration binding; its lease-availability observation applies only at that instant. Retain the returned nonce and independently hash the private fence observation/control files for review.

```bash
python3 scripts/collector-host.py status \
  --config /etc/telegraf/telegraf.conf \
  --collector COLLECTOR_UUID --revision APPROVED_DEFINITION_SHA256 \
  --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control

python3 scripts/collector-host.py capture \
  --config /etc/telegraf/telegraf.conf \
  --collector COLLECTOR_UUID --revision APPROVED_DEFINITION_SHA256 \
  --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control --fence-nonce RETAINED_FENCE_NONCE \
  --decoder /path/to/reviewed/noc-wal-decode --decoder-sha256 DECODER_SHA256 \
  --output /path/to/protected/new-managed-capture.tar
```

Exit 2 means the operation did not complete. Preserve the intent, originals and any uncertain published artifact, then investigate the specific failure. A stopped managed writer does not authorize repair. New capture destinations refuse overwrite and must be outside the buffer tree. Archives can contain configuration secrets; apply the existing custody/retention policy and independently retain their SHA256.

## Verification and open work

The process fixtures test revision-wide exclusion, durable restart blocking, orphan leases, PID identity guards, startup cleanup, sealed configuration, unsafe/replaced lock/control paths and changed state during capture/publication. The fixture is a purpose-built ELF test process and provides no Telegraf compatibility evidence.

The separate [installed exercise](../scripts/smoke-collector-host.py) uses Telegraf 1.40.3, deterministic file input and a failing `outputs.exec` sink. It covers a live supervisor and a SIGKILLed supervisor with orphaned Telegraf. Both retained the native WAL, fenced/stopped the managed holder, captured the exact two original metrics/configuration/segments and blocked restart. This does not qualify device collection, HTTP/TLS/VictoriaMetrics, systemd, signed approvals, real delivery, quotas, disk exhaustion, corruption repair, live oldest queued age or sustained drainage.

```bash
python3 scripts/smoke-collector-host.py \
  --telegraf /usr/bin/telegraf --config /path/to/approved-linux-host.conf \
  --decoder /path/to/reviewed/noc-wal-decode \
  --report /path/to/protected/new-host-smoke.json
```

The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now consumes a fresh claim under the same managed locks, preserves the original spool through an atomic exchange and retains the restart fence. Selected rebuilding and the [local release executor](COLLECTOR_LOCAL_RELEASE.md) now have process and installed managed-spool evidence under test authority. Next P0 work remains full spool backout, custody/holds, quotas and actual API/store/backlog/drain/recovery qualification. No spool is moved, consumed, truncated or rebuilt by these commands.

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. The subsequent [local release executor](COLLECTOR_LOCAL_RELEASE.md) now verifies the actual repaired spool and enables installed managed replay under test authority. Original-bound spool backout, custody/holds, quotas, live API/store delivery and full operating qualification remain open.
