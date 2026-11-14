# Atlas Sentinel: real filesystem exhaustion failure

14 November 2026. **Byte-exhaustion recovery failed.** The installed Telegraf
1.40.3 native WAL became corrupt under actual kernel storage exhaustion and
could not restart after capacity returned. Inode-exhaustion recovery passed for
the original two-metric batch. This is a release-blocking finding, not a passed
Linux durability milestone or production qualification.

Follow-up: [the isolated WAL candidate](ATLAS_SENTINEL_WAL_CANDIDATE.md) now
recovers the original durable batch in both real exhaustion cases. It remains
unsigned/uninstalled and reports dropped new metric instances under byte
pressure. This report retains the unpatched installed binary's failed result.

The [Linux milestone](ATLAS_SENTINEL_LINUX_MILESTONE.md) and
[commit/crash recovery](ATLAS_SENTINEL_COMMIT_RECOVERY.md) remain evidence for
their narrower recorded cases. They cannot establish full-filesystem recovery.

## Actual experiment and results

The new [harness](../scripts/qualify-collector-filesystem.py) freezes and archives
the selected repository source, then runs separate disposable containers against
the installed static Telegraf executable. Each container has a private **10 MiB
tmpfs with 256 inodes**, a non-root OS account, no network, a read-only root,
all capabilities dropped, no privilege escalation, one CPU, a 512 MiB memory
limit and a 96-process limit. These container limits are isolation settings, not
measured agent resource consumption.

Configuration, control records, logs and archives are on a separate filesystem
from the WAL. Only owned pressure files on the private tmpfs are filled. No
operational filesystem, service, API, database or numeric store is used.

The fixture uses Telegraf file input and an exec output that fails until recovery.
It captures the original two-metric unacknowledged batch before exhaustion. Empty
input on restart prevents regathering that original batch. Exact metric values,
tags, timestamps and multiplicity are required for the recovery assertion.

| Case | Independent kernel observation | Outcome |
| --- | --- | --- |
| Byte exhaustion | A private writer receives errno 28 (`ENOSPC`); filesystem available bytes reach zero | Telegraf reports nine overflow warnings totaling **144 dropped metric instances**. The managed guard stops it, fences restart and refuses low-capacity resume. After capacity restoration, native startup rejects the WAL as corrupt. The original batch does **not** replay. |
| Inode exhaustion | Private file creation receives errno 28; available inodes reach zero while bytes remain available | A separate cold WAL startup fails with an explicit native `ENOSPC` log. The managed guard stops the original collector and fences restart. After owned pressure files are removed and current-event resume passes, the original batch replays unchanged. No metric-drop warning is observed. |

The byte test deliberately uses a permitted 10-second guard poll and supplies
16 larger fixture points repeatedly, forcing the unsafe allocation interval
before the guard stops collection. The inode case uses a 250 ms poll. This
demonstrates a failure under these declared settings; it does not measure the
smallest safe stop margin or prove that a shorter poll eliminates the race.

The byte log exposes buffer overflow, rather than the native write syscall's
errno. `ENOSPC` is independently proven by the private filesystem writer. The
144 reported instances are not 144 independently identified unique events, and
their loss does not prove that every original durable record was destroyed.

## Preserved corruption evidence

Before restoring capacity or attempting restart, the harness archives every
observed native WAL file. It checks that pressure-file removal and managed resume
leave those files unchanged. The final byte case contains a 4,096-byte segment;
the existing read-only exporter rejects its framing with
`native_record_budget_or_truncation`. Telegraf independently rejects it with:

```text
creating buffer failed: wal file is corrupt
```

The inode archive contains a 1,003-byte segment with two valid frames. Its exact
original metrics subsequently reach the successful fixture sink. A three-second
stable-output observation is retained; **live queue emptiness remains unverified**.

No original WAL segment was deleted, truncated, rebuilt or replayed through an
alternate ingestion path. Telegraf's suggestion to manually delete the corrupt
WAL was not followed. Preserved corrupt bytes are evidence, not a guarantee that
all records can be decoded or safely recovered. The existing exporter rejects a
truncated segment as a whole; existing repair tools must not be described as
already qualifying this corruption case.

## Source and evidence pins

The retained final run is `collector-kernel-filesystem-attempt-010.json`. The
source manifest SHA-256 is
`a1a911ca7cf3348e38bbd67058266e497d67e15dcb0057b043e6c2a7b431e4f1`.
Telegraf is `1.40.3 (git: HEAD@41b45388)` with binary SHA-256
`a2654e3fa00b96700c95ef909b0b0ace30f442c371c34e5eab4ef76c1f164964`.
The cached Python image is pinned to
`sha256:9c900dea9e8fb7e16277c179b555cc72d29a352dbc33cff48ad5a0412fd5bfc7`.

The source snapshot, launcher and installed binary remain unchanged during the
run. Both containers finish without OOM termination and are removed successfully.
The byte container exits 1, the inode container exits 0, and the top-level runner
exits **1** with `kernel_exhaustion_confirmed_recovery_failed`. A successful inode
case cannot qualify the failed combined run. Cleanup success does not change the
recovery result.

Retain the following files together. They are local, gitignored artifacts; these
pins provide integrity against a trusted copy of this report, not signatures,
immutable organizational custody or qualification of the current shared tree.

| Artifact | SHA-256 |
| --- | --- |
| [Run record](../artifacts/verification/collector-kernel-filesystem-attempt-010.json) | `75c2993b4008569cfd37efee14bd7719fc5c5020c8ea60be265a56c12d0a2b01` |
| [Source archive](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.source.tar.gz) | `d49fd9ff1b8efac92f09b356ede5218bd06076b8b3b4c4d398218f88c2de2001` |
| [Byte case record](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-bytes.json) | `9be0b996e24998891f5a8f08bff2352624d2eb0d1bcfedd794b4333c5ee510a4` |
| [Byte collector log](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-bytes.log) | `b1767e06c88123d048177f789566e542c2c804031b91bcaee2e4c79004052bb1` |
| [Original byte-case native files](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-bytes.native.tar) | `9b6f5a60f16d1b657f73df9daac5f35d366de9e7dd31db82614c9a9e77a3347f` |
| [Byte unacknowledged batch](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-bytes.offline.json) | `dcc58f81b01ce8d5f0e6d6954f682dc6535838e7a2ecc24f0f4546c43bfccdfa` |
| [Byte container log](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-bytes.container.log) | `5d28a90f4498a81461efbaf6f628a19d9778390bb5c81a393dd936181cc3d826` |
| [Inode case record](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.json) | `1bc87cd6a4e8c6f70f11aa30a0f29dee016c7ae76d9ec8aedd88653c8af5f5fc` |
| [Inode collector log](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.log) | `37c7ad74691f4d459e85d17e72629c018ddb93b7c557de987340dd2f1086c175` |
| [Original inode-case native files](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.native.tar) | `f9a403e60dd8b9ee8959f4282ef17011c0359d68799172cc2b6f99b3d82a1861` |
| [Inode accepted batches](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.accepted.jsonl) | `55153a3634d4c9cb74eb2fb74ffa76bb939ee2242ca1262fb36e272bbd0ff8ac` |
| [Inode unacknowledged batch](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.offline.json) | `079734a9c1c8374579b86cfef7008802b1de884561d60b8ca669b34c8f9c48f1` |
| [Inode container log](../artifacts/verification/collector-kernel-filesystem-attempt-010.json.case-inodes.container.log) | `9c514ad11fd431dc46fb84ceda4ecd5fca1c8701422884a5431c7889ccd48c13` |

Earlier attempts are retained as development/failure evidence. Initial failures
included incorrect managed-host binding argument names, an absent container OS
account that contaminated the strict version check, an overly specific expected
native error string, and incomplete case diagnostics. Later attempts reproduced
corruption. None qualifies a successful full-filesystem recovery. These were
harness corrections; no production launch/security check was relaxed.

## Implementation and verification

| Change | Purpose |
| --- | --- |
| New `scripts/qualify-collector-filesystem.py` | Bounded real kernel exhaustion, native WAL preservation/framing inspection, exact original replay checks and failed combined-run reporting |
| New `tests/integration/test_collector_filesystem_runner.py` | Nine adversarial checks for altered values/clocks/tags, multiplicity, malformed records, incomplete append handling, honest observation scope, corruption and combined-run failure |
| This report; Linux milestone, audit, commit report and storage-guard runbook updates | Record the release blocker, exact evidence and narrower historical test scope |

No production API, schema, dependency, collector template, authentication,
authorization or telemetry backend was changed. Security controls remain the
existing configuration/binary binding, managed lease, durable storage events,
restart fencing and fresh-capacity resume checks. The disposable harness adds
isolation and frozen source; synthetic revision labels are not central approval.

```bash
python3 -m unittest tests.integration.test_collector_storage_guard tests.integration.test_collector_filesystem_runner -v
python3 scripts/qualify-collector-filesystem.py --run \
  --evidence artifacts/verification/NEW-filesystem-run.json
```

The combined Python command passed **24 tests, zero skips, exit 0**. These include
existing synthetic managed-process/repair-fence regressions; they do not certify
native recovery. The live command above currently returns **exit 1** because the
byte recovery case fails. Use a new evidence basename; archives are not overwritten.
Go production files were unchanged by this increment, so earlier Go race/build
evidence is not presented as newly executed testing.

## Work required before closing durability acceptance

1. Diagnose and correct native WAL behavior when appends cannot complete. Evaluate
   a reviewed upstream fix or dependency change in isolation before adoption.
   Establish recovery of previously durable records without deleting originals,
   accepting truncated frames or manufacturing acknowledgements.
2. Add an integrity gate to the reviewed stopped-writer recovery procedure.
   Capacity restoration alone currently permits a managed launch of a corrupt
   WAL; failed native startup fences it again. Preserve restart control and the
   whole source while diagnosis/disposition is reviewed.
3. Commission dedicated storage/reserves and measure the actual stop/write/loss
   envelope. Periodic inspection cannot reserve capacity atomically or stop every
   arbitrary concurrent writer. Persist an explicit gap/health result for dropped
   new observations; a collector log alone is not control-plane loss reporting.
4. Rerun the original-preserving byte and inode cases after the corrective change,
   then qualify actual filesystem `EDQUOT`, ext4/XFS failures, control-filesystem
   exhaustion, power loss, malformed backlog, sustained drain and fleet replay.

Native Sentinel identity/enrollment, mTLS and certificate lifecycle, signed
configuration, inventories, Windows and signed distribution remain unfinished.
`production_ready`, `full_g1_accepted` and `loss_free_recovery_qualified` stay false.
