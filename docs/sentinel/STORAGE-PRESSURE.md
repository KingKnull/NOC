# Native queue storage pressure and restart

The [source-bound report](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) verifies
the metric, log and typed software queues against real kernel byte and inode
ENOSPC in an isolated tmpfs. This is component/process evidence; the complete
enrolled Linux release remains unqualified.

The native atomic writer now removes only its own exclusively created staging
file when write/fsync/close fails before any link/rename attempt, then syncs the
directory and returns the original and cleanup errors. The calling metric/typed
instance still fails closed. It never removes an admitted original, prior
checkpoint, unknown historical staging or a publication with an ambiguous
outcome. Existing log publication/checkpoint behavior is reused.

When byte headroom or the configured event/byte limit is insufficient, admission
rejects the new observation. Admitted backlog is retained. Inode exhaustion can
fail creation despite available blocks. The tmpfs lab verifies failed typed/log
ACK checkpoints retain the pending original; metric checkpoint failure exercises
the actual protected writer directly. After restoring headroom and restarting,
the same pending data, key, producer and checkpoint reopen, and a local matching
receipt permits drain without resetting sequence. These lab receipts are
synthetic; central durable acceptance is qualified separately.

Do not interpret rejected observation counts as a persisted loss ledger. Metrics
may need recollection; log sources may retain unread data only until their own
rotation/retention removes it. Long outage fairness, durable centrally reported
loss, host/key loss and filesystem/media durability remain release work.

For an integrity failure, stop the writer and preserve its identity, queue key,
state, marker/checkpoints, admitted originals and all unknown files with their
ownership/modes. Restore storage headroom without deleting queue data. An
ordinary restart can recover this known failure only if startup integrity checks
succeed. Unknown staging or corruption needs review and reconciliation; no
automatic salvage or deletion is authorized by this runbook. A SIGKILL before
cleanup can still leave unknown staging and must fail closed.

The reproducible lab requires Linux, Docker with the locally available
`python:3.11-slim` image and the Go toolchain documented in the root README:

```bash
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-pressure-new-kernel --go /path/to/go \
  --disposable-tmpfs
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-pressure-new-native --go /path/to/go --mode native
```

Run from the repository root. Names must be unique; existing evidence is never
overwritten. The runner snapshots sources and itself, retains manifests/archives
and command logs, and requires all six kernel cases with clean exit0 and zero
skips. It runs UID65534 without network/capabilities and with a read-only root
filesystem; test writes are confined to a private32MiB/512-inode tmpfs.
The test refuses other storage mounts.
Each writer is SIGKILLed and reaped after the failure barrier, then a distinct
process checks restart and local receipt semantics. No host filesystem or
production service is filled, and no database migration is involved.

EDQUOT, ext4/xfs journal faults, fsync/close failure injection, crash during
publication, power/host loss, an enrolled daemon/control-plane outage, large or
fleet backlog and sustained resource benchmarks are outside this lab.

## Enrolled metric pressure and actual store replay

The [enrolled follow-up](../reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md)
separately tests an actual native process in retained private tmpfs against
approved enrollment/configuration, real mTLS sockets, non-owner PostgreSQL and
dedicated VictoriaMetrics. Both byte and inode cases retain spare event/queue
byte capacity, so the kernel resource causes the admission failure. A settled
checkpoint barrier briefly SIGSTOPs only the test-owned writer while the helper
fills its tmpfs, then SIGCONT resumes normal admission checks.

Byte pressure keeps the writer running with retained backlog and reports
`capacity` through an authenticated heartbeat; inode write failure stops it with
exit1. The byte case then SIGKILLs/reaps its writer. Restoring only the helper's
pressure files and restarting inside the same tmpfs replays exact old
event/producer/hash/time, survives a deliberately lost committed reply, receives
actual durable acknowledgments and continues fresh collection. Independent
actual-store projection/query is checked after endpoint delivery. Receipt
acceptance remains distinct from metric projection.

Run only against the guarded disposable acceptance lab and locally available
Docker image. These commands create/remove test-owned databases/roles,
containers and store processes; they preserve the shared lab cluster:

```bash
python3 scripts/run-sentinel-storage-pressure.py \
  --mode installed --name sentinel-pressure-new-installed --go /path/to/go \
  --disposable-lab --disposable-tmpfs \
  --admin-url 'postgres://noc_build_admin@127.0.0.1:55489/noc_acceptance_lab?sslmode=disable&connect_timeout=5' \
  --password-file /path/to/private/lab-password \
  --vm-binary /path/to/victoria-metrics-prod
python3 -m unittest discover -s tests/integration \
  -p test_sentinel_pressure_evidence.py -v
```

Installed containers use host networking solely to reach the pinned loopback
fixture. Identity/configuration and small inspection copies use a test-owned
bind directory; pressure affects only the private tmpfs queue. Docker's archive
API omits that tmpfs, so the stopped container copies its queue through the bind
directory. Synthetic matching ACKs inspect only that disposable copy; live queue
deletion requires actual server receipts. No raw key/ciphertext is emitted as
test output.

The runner reconstructs complete Go output lines per test, bounds evidence
lines, rejects malformed/truncated/duplicate evidence, excludes skips and
requires both scenarios plus clean test/runner exit0. The report retains failed
harness attempts. The workload is three queued samples per final case and a
short outage, with bounded observed retries; it does not establish long/fleet
fairness, a durable rejected/loss ledger, installed log/typed pressure or
standalone API/proxy/production qualification.

## Metric admission-refusal accounting

The native metric outbox now retains bounded refusal lower bounds in two fixed
2KiB authenticated slots within its private, exclusively locked `instance.lock`.
The file is allocated and synchronized before admission. Logical queue and
free-space refusal writes update an existing slot and fsync before ordinary
capacity is returned. Accounting needs no new file/inode during those writes;
COW, quota or filesystem/fsync faults may still fail and stop the writer.
Metadata reserve is16KiB. Encrypted samples, producer/sequence, keys, captured
provenance and receipt deletion stay unchanged.

Preserve `instance.lock` with `state.json`, originals and keys during backup or
inspection. Do not delete, truncate or edit it to release a lock or clear counters.
An existing zero-length lock is a legacy accounting baseline with uncertainty.
One invalid slot can recover alongside a valid authenticated slot, starting a
new explicitly uncertain baseline with surviving lower bounds. Neither-valid
or malformed metadata stops unchanged for inspection. SIGKILL/unclean restart
retains an uncertainty gap; graceful close clears only its active-session marker.

The existing authenticated queue heartbeat reports `capacity_accounting` with
`rejected_samples_lower_bound`, `rejected_measurements_lower_bound`, UTC `since`
and optional `last_rejection_at`, `unclean_restarts` and `uncertain`. Counter
values are canonical uint64 decimal strings. They count valid sample admission
refusals, including repeated attempts; they are not distinct lost source events.
Invalid/cancelled collection, unread logs, typed sources and downtime are not
counted. Baseline time can import earlier surviving counters and does not define
a source-observation window. Same-baseline counters/gaps cannot decrease; a new
recovered baseline must disclose uncertainty. Missing reporting is unavailable.
The console shows these distinctions beside accepted receipts.

Upgrade the receiving API before agents using the optional field. Existing
queue/state formats stay intact, but old agents do not preserve the accounting
contract and are not an accounting-preserving rollback. A close-accounting
failure now propagates to the native command's failure result.

[ADR-023](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md),
[implementation plan](../plans/SENTINEL-CAPACITY-ACCOUNTING.md) and
[source-bound report](../reports/SENTINEL-CAPACITY-ACCOUNTING.md) retain scope,
qualification and commands. Full Linux release, exact loss, log/typed accounting,
long/fleet fairness/resources and media/power/host/key recovery stay separate.

The [accounting recovery follow-up](../reports/SENTINEL-CAPACITY-RECOVERY.md)
independently verifies that failed corrupt-accounting inspection leaves orphan
checkpoints and missing state untouched. Its byte-pressure pilot corrupts one
stopped private-spool slot and resumes native/mTLS/SQL contact and new receipts
with surviving positive counts, original last-refusal time and a new uncertain
baseline. Preserve the entire spool for inspection when neither slot is valid;
do not delete metadata or reset counts to make contact succeed.

## Typed snapshot refusal accounting

The shared native software/file-integrity outbox now uses the same bounded
two-slot mechanism with its independent key and a typed domain binding. Its
`instance.lock` must be preserved with `state.json`, `initialized.json`, retained
records and keys. Existing metric serialization and typed original/receipt
formats remain unchanged. Do not truncate lock metadata or downgrade to an old
writer expecting accounting continuity. Upgrade the strict receiver first.

The heartbeat's optional `records_queue` and operator's `reported_records_queue`
report `typed_capacity_accounting` once for the shared stream. Separate
`rejected_software_snapshots_lower_bound` and
`rejected_file_integrity_snapshots_lower_bound` count valid refused snapshot
attempts, including partial/unavailable observations and repeated attempts.
They do not count distinct changes, lost packages/files, unread logs or downtime.
UTC baseline/rejection times, canonical uint64 strings, unclean restarts and
sticky uncertainty follow the metric accounting contract. Missing reporting is
unavailable. The receiver rejects same-baseline decreases, concealed accounting,
wrong lanes and future accounting clocks under current identity/producer authority.

Logical byte/event/free-space refusal synchronizes accounting before ordinary
capacity. A failed write/fsync fails closed; closing-accounting failure propagates
to the daemon result. Corruption validation precedes orphan checkpoint repair,
acknowledged-original unlink and certificate adoption. Both-invalid accounting or
missing state with nonempty metadata stops unchanged for inspection. One-valid
slot recovery starts a disclosed uncertain baseline. New refusals do not advance
the FIFO sequence or overwrite admitted originals.

Disabling a collector does not clear shared queue accounting or discard its
unacknowledged files. Current ingestion authority still applies: a disabled
collector cannot newly submit historical records. Re-enable its approved scope
through the normal review process to restore that authority. Accounting reports
remain available with both collectors disabled.

[Typed plan](../plans/SENTINEL-TYPED-CAPACITY.md) and
[report](../reports/SENTINEL-TYPED-CAPACITY.md) retain the bounded qualification.
Checkpoint-aware log accounting is now covered separately by the
[log operating contract](LOG-ACCOUNTING.md) and
[source-bound report](../reports/SENTINEL-LOG-ACCOUNTING.md). A blocked read is not
a dropped event; observations do not establish exact source loss. The [enrolled family-pressure report](../reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md)
now qualifies six bounded native/mTLS/SQL kernel byte/inode ENOSPC/restart cases,
including actual VictoriaLogs for file logs. Preserve original/checkpoint/lock/key
and identity metadata; never truncate accounting or delete originals to make a
restart succeed. Byte pressure synchronizes refused-attempt lower bounds; inode
publication failure stops with integrity error, not an ordinary capacity count.
Restoring only owned lab pressure files allows exact retained replay and new ACKs.
All six final cases pass with zero skips/clean exits/cleanup. tmpfs is volatile;
media/power/host/key loss, fleet/fairness/resources, signed releases and coordinated
actual recovery remain unqualified.


To repeat this **disposable** lab, supply an existing owned non-production
PostgreSQL17 `noc_acceptance_lab`, its private password file, non-root Docker
access and an actual VictoriaLogs executable. The runner freezes sources, pins
the image ID and native binary and refuses existing evidence names:

```sh
python3 scripts/run-sentinel-storage-pressure.py --mode families \
  --name unique-family-pressure-run --disposable-tmpfs --disposable-lab \
  --admin-url 'postgres://noc_lab_admin@127.0.0.1:PORT/noc_acceptance_lab?sslmode=disable' \
  --password-file /private/disposable-lab-password \
  --vl-binary /absolute/path/victoria-logs-prod --go /absolute/path/go
```

The explicit test guard is `NOC_TEST_SENTINEL_FAMILIES_PRESSURE=disposable-lab`;
only the guarded runner supplies the frozen binary/image/run identity. Synthetic
copy inspection ACKs are never live delivery. Failure/skips/incomplete observations
or cleanup cannot qualify a case. This is not a command to pressure a host disk
or deploy to production.


## Interrupted publication and CPU crash scope

[CPU installed003](../reports/SENTINEL-CPU-UTILIZATION.md) verifies SIGKILL after a
confirmed settled publication/checkpoint. Failed002 could not open a stopped copy;
its exact temporary state was not retained. Current unknown staging remains
preserved and fails startup closed; it is not automatically deleted or recovered.
This is an unresolved restart-availability gap distinct from lossless replay of
already-published originals. [SEN-STORAGE-007](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md)
next captures controlled write/fsync/link/rename/checkpoint interruption and designs
compatible authenticated reconciliation. Do not remove staging, keys or originals
as a general recovery workaround or claim every crash boundary passed.


The subsequent [publication increment](../reports/SENTINEL-INTERRUPTED-PUBLICATION.md)
reproduces named-staging refusal at33 of51 preserved component boundaries and
replaces metric/typed record staging with unnamed inodes. O_TMPFILE plus
unprivileged proc-fd linking is required for these record queues; diagnose the
explicit underlying error on unsupported filesystems/restricted services. It has
no unsafe named-staging fallback. Published ciphertext/original/receipt contracts
are unchanged. Six component kernel cases and all eight enrolled metric/log/typed
pressure cases pass again. Checkpoint staging, log-write/bootstrap interruption
and recovery writes remain unqualified; preserve legacy unknown/ambiguous data
for inspection. Never infer full crash recovery from anonymous record writes or
settled-crash regressions alone.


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


### First-time queue setup

[Bootstrap publication recovery](../reports/SENTINEL-BOOTSTRAP-PUBLICATION.md)
uses a private `bootstrap-pending-v1.json` bundle and permanent
`bootstrap-complete-v1.json` seal. The bundle temporarily contains private key
bytes: preserve it with the queue's restrictive ownership/modes and never export
its contents in diagnostics. Ordinary startup can complete authenticated missing
initial state/key/marker files only in an otherwise unused directory with an
empty exact owned lock inode. Existing initial files must match exactly. Restore
storage headroom without removing intent, seal, keys, state, accounting or data.

A completion seal never authorizes recreating missing files. Unknown staging,
foreign/malformed bundles, changed files, nonempty accounting and retained
originals require preserved inspection. No reset/salvage command is introduced.
Old binaries reject the new entries: do not downgrade by deleting these fences.
Interruption of accounting initialization inside the locked inode remains a
separate open gate and can still require inspection.

The component syscall runner preserves killed/reaped writers and stopped queues;
the kernel runner verifies real byte/inode ENOSPC in the existing non-root bounded
networkless tmpfs. These commands create only new disposable labs/evidence:

```bash
python3 scripts/run-sentinel-bootstrap-crashes.py \
  --name sentinel-bootstrap-new-crashes --go /path/to/go --disposable-lab
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-bootstrap-new-kernel --go /path/to/go \
  --mode bootstrap-kernel --disposable-tmpfs
```

Neither result qualifies arbitrary installed syscall interruption, power loss,
all Linux filesystems or the complete release. Existing delivery receipts and
accounting remain authoritative for their own domains.


### Initial accounting slots

[Ledger bootstrap recovery](../reports/SENTINEL-LEDGER-BOOTSTRAP.md) extends new
initialization to schema2. The pending bundle carries the exact inactive two-slot
ledger, protected by the same owner/key/identity and domain fences. Startup may
append only the missing suffix of that exact initial prefix in the existing
locked inode. It never replaces the flocked inode, overwrites its prefix or
truncates accounting. Once completion is sealed, zero/truncated accounting is an
integrity failure requiring preserved inspection. Active/nonzero/revised/foreign
slots and pending intent replay against used accounting fail without mutation.

Legacy v1 file-only records cannot repair partial legacy accounting. Their
existing migration/gap disclosure contract remains separate; do not remove a seal
or truncate a ledger to force migration. Restore headroom without deleting queue
metadata/originals. A failed append/seal write preserves initialization authority
and exact bytes; a normal restart can complete it after space returns only when
all owner/private-file checks pass.

```bash
python3 scripts/run-sentinel-ledger-bootstrap-crashes.py \
  --name sentinel-ledger-new-crashes --go /path/to/go \
  --mode fixed --disposable-lab
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-ledger-new-kernel --go /path/to/go \
  --mode ledger-bootstrap-kernel --disposable-tmpfs
```

The historical baseline runner captures18 first-write deaths on pre-fix frozen
sources; it is not a functional qualification. Current component/native/store
regression scopes and exclusions remain in the report. Completed disposable test
binaries may be retained as verified gzip artifacts to save workspace space;
the binary-retention manifest pins original/decoded hashes and restoration paths.
Source archives, keys and stopped spools remain unchanged.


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
