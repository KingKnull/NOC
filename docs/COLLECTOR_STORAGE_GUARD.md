# Managed collector storage stop and resume

Implemented bounded Linux control; enterprise qualification remains open. The existing capacity inspector and watchdog alarms already report pressure. This increment adds the missing managed stop and durable restart block, preserving the existing collector/repair architecture. [Verification record](../artifacts/verification/collector-storage-guard-021.json).

**Confirmed recovery limitation:** [real tmpfs byte exhaustion](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md)
produces metric-drop warnings and a corrupt Telegraf 1.40.3 WAL that cannot restart
after capacity returns. Inode-exhaustion recovery passed for the original fixture.
The guard preserves restart control and original files; capacity-only resume does
not establish WAL integrity. Preserve the whole affected WAL and diagnose it
through the reviewed recovery procedure before attempting operational resume.
Do not follow a native error's suggestion to delete the WAL as automatic recovery.

## Source, dependencies and implementation plan

[collector-host.py](../scripts/collector-host.py) retains the collector-wide lease, private control namespace, pinned configuration/executable, PIDFD signalling and repair/release checks. The storage protocol reuses [the read-only capacity inspector](../scripts/check-collector-buffer.py). It needs Linux PIDFD/flock/memfd, Python 3.11+, libc `prctl` and the reviewed Telegraf 1.40.3 ELF executable. No new package, service, database migration or architecture is introduced.

The implementation sequence is an explicit complete policy enrollment, immutable event/state lineage, fresh inspection before launch, periodic pressure/unverified stop intent, supervisor-death containment and explicit inspected resume. Unit/process, existing repair/release regressions and a separately labelled installed-Telegraf synthetic exercise verify that bounded behavior. Actual filesystem quota, systemd/service-user, device/HTTP/store/outage and measured-loss acceptance remain separate.

## Policy and enrollment

Commission a disk collector using the existing approved configuration and service identity. Independently review its actual arrival/allocation rate, scan cost, shutdown latency and available storage before enabling the guard. Place a complete private policy file outside the WAL, owned by the effective collector service user with mode 0600. [The example](../deployment/collector-storage-policy.example.json) declares a 1 GiB usage ceiling, 256 MiB filesystem reserve, 16 MiB stop headroom and 64 MiB resume headroom. These are configuration examples, not measured capacity or supported outage budgets.

The policy accepts exactly eight integer fields: version 1, `storage_budget_bytes`, `reserve_free_bytes`, `stop_headroom_bytes`, `resume_headroom_bytes`, `poll_milliseconds`, `scan_milliseconds` and `max_entries`. Stop headroom must be below resume headroom, which must be below the storage budget. Byte limits are positive and at most 2^50; polling is 250–10,000 ms, scan budget 100–1,000 ms and traversal at most 100,000 entries. Duplicate/unknown/missing fields, float/boolean aliases, oversized files, unsafe owners/permissions and links are rejected.

Run as the commissioned service identity using the same protected binding values as the managed unit:

```bash
python3 /opt/aether-atlas/scripts/collector-host.py storage-enroll \
  --config /etc/telegraf/telegraf.conf \
  --collector "$NOC_COLLECTOR_ID" --revision "$NOC_CONFIG_REVISION" \
  --configuration-sha256 "$NOC_CONFIGURATION_SHA256" \
  --control-root /var/lib/telegraf-noc/control \
  --storage-policy /etc/telegraf/noc-storage-policy.json
```

Enrollment requires the exclusive managed lease, no unreleased repair fence and verified resume headroom. Memory configurations are rejected. One immutable `storage-protocol.json` retains the exact policy, binding and lock identities. Retrying the same enrollment returns the retained state and never clears a stop. Changed policy/configuration needs a separate reconciliation design; this increment supplies no reset, disable or replacement endpoint. An interrupted enrollment with incomplete records fails closed and needs investigation; rerunning does not recreate missing authoritative state.

Once enrolled, every managed launch loads retained policy automatically. Omitting a command-line policy cannot bypass it. Existing collectors without enrollment keep their current managed behavior. Preserve the entire control namespace alongside collector configuration and WAL evidence; deleting metadata is not a supported reset or restore procedure.

## Stop semantics and recovery

The guard calculates headroom as the smaller of declared WAL allowance and observed filesystem availability above the reserve. At or below stop headroom, zero available inodes, unsafe/incomplete traversal or unavailable inspection, it publishes an immutable `stop_requested` event and atomically advances the state pointer **before** sending SIGTERM. The existing bounded shutdown escalates to PIDFD SIGKILL when necessary. Neither action deletes, repairs, truncates, rebuilds or discards WAL records.

A `stop_requested` event is an intent, not proof that a process stopped. `status` separately reports whether the managed lease is available. Inherited holders can keep it unavailable during shutdown. `running` is a retained launch intent; it also blocks a subsequent launch after interruption. All global source quiescence, queue emptiness, sample age and service-recovery fields remain unverified.

Guarded launches set Linux parent-death SIGKILL before exec and verify the parent identity. The main Telegraf process therefore stops if its supervisor is killed. Setuid/setgid and file-capability executables, unavailable capability inspection and embedded threaded launchers are refused for this path. This does not contain arbitrary privileged/direct launchers or establish that every external descendant has stopped; the inherited lease continues to control managed resume.

The managed process returns exit 2 after a guarded stop/exit. The existing [systemd profile](../deployment/telegraf-noc-managed.service) already has `RestartPreventExitStatus=2`; it does not automatically undo a storage stop. Actual unit/reboot/service-user behavior still needs installed qualification.

Inspect the current state with the existing `status` operation, preserve its evidence, investigate pressure or uncertainty and restore verified headroom through the separately authorized operating procedure. Use the current `storage_guard.event.event_id` for explicit resume:

```bash
python3 /opt/aether-atlas/scripts/collector-host.py storage-resume \
  --config /etc/telegraf/telegraf.conf \
  --collector "$NOC_COLLECTOR_ID" --revision "$NOC_CONFIG_REVISION" \
  --configuration-sha256 "$NOC_CONFIGURATION_SHA256" \
  --control-root /var/lib/telegraf-noc/control \
  --storage-event-id CURRENT_EVENT_UUID
```

Resume reacquires the exclusive lease and coordination lock, rechecks the exact current event/policy/configuration, requires at least resume headroom and preserves every existing repair/release requirement. Stale events and running holders cannot resume. The new immutable receipt references the previous event/hash; all original events remain. Resume permits a subsequent managed launch; it does not start collection, release a repair fence, prove delivery or authorize spool changes. Same-event retries recheck fresh headroom and return the retained resume receipt.

## Acceptance criteria and evidence limits

| Criterion | Required verification |
| --- | --- |
| Explicit immutable enrollment and safe defaults | Exact private policy parsing; memory/low-space/unsafe inspection rejection; same-policy retry preserves state; changed/missing/corrupt state blocks launch |
| Bound stop and restart | Actual process stops on pressure/unverified scans; immutable intent precedes signalling; lease availability remains separate; restart cannot bypass retained policy |
| Explicit recovery | Current event, exact configuration, exclusive lease and fresh resume margin; stale/low-space/live-holder attempts rejected; original WAL/control events retained |
| Preserve repair security | Storage resume cannot remove or bypass an existing repair fence or release provenance checks |
| Crash behavior | Failed launch leaves its intent blocked; SIGKILLed supervisor stops guarded main child; reviewed resume requires fresh inspection |
| Installed native persistence | Telegraf 1.40.3 with synthetic file input/failing exec sink stops under a synthetic pressure file; guard resume leaves native files unchanged; restart emits the exact original batch from WAL with empty synthetic input |

[Process tests](../tests/integration/test_collector_storage_guard.py) use a labelled ELF fixture, Linux locks and real signals. [The installed exercise](../scripts/smoke-collector-storage.py) runs in a temporary WAL and never fills the host filesystem or contacts operational targets:

```bash
python3 scripts/smoke-collector-storage.py \
  --report artifacts/verification/collector-storage-installed-attempt-001.json \
  --log artifacts/verification/collector-storage-installed-attempt-001.log
```

Periodic observation cannot reserve space atomically or stop an arbitrary concurrent writer. Growth can exceed the remaining allowance between inspections and during shutdown; an unexpected allocation, full control filesystem or inspection/coordination delay can prevent a durable result. The retained launch/stop state blocks normal restart, but samples not yet persisted and new observations during a halt can be lost. Commission hard filesystem quotas/reserved storage and measure the allocation/shutdown/loss envelope independently. `enforces_quota` stays false.

The private namespace, deployment identity and clock remain trusted. Events check the current event hash/inode and immediate predecessor hash/sequence/clock, not independent signatures, complete-history custody or restore provenance. Restore, policy reconciliation, event retention budgets, real disk exhaustion/power loss, arbitrary descendants, systemd containment, rejected backlog/credential repair, oldest queued age, sustained drain and real service recovery remain unqualified. TEL-003/TEL-005/TEL-020, B-41 and G1/G4 stay open; this increment grants no release approval.
