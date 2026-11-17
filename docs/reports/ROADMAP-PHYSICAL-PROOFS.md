# Physical reference and target inspection proofs

ROADMAP-PHYSICAL-007,16 November2026. Full integration **IN_PROGRESS**;
proof-library/local-inspector/operator-CLI component **IMPLEMENTED**, scoped verification
**PASSED**, controlled SQL-fixture qualification **PILOT_VALIDATED**. Product
base/WAL/encrypted archive publication and extraction are now implemented and
qualified for the fresh PG17.12 same-host lab below. Publication-bound fresh
authority/content/holds/review integration remains required. Full DEP-012/G4/
production remains **UNQUALIFIED**.

[ADR-034](../decisions/PHYSICAL_RECOVERY_PROOFS.md) and
[plan](../plans/ROADMAP-PHYSICAL-PROOFS.md) preserve this complete end state.
The new proof domains authenticate actual physical target snapshots without
weakening existing signed logical-backup/restore admission. No product migration,
runtime permission, new service/store/dependency or operational release is added.

## Publication-bound admission — installed001

[Admission plan](../plans/ROADMAP-PHYSICAL-ADMISSION.md),
[current aggregate](../../artifacts/verification/physical-admission-20261116/summary.json)
and [independent verifier](../../artifacts/verification/physical-admission-20261116/verify-evidence.py)
qualify the next bounded increment. `physical_admission.go` requires all four
base/archive/reference/inspection domains, re-authenticates their raw envelopes,
and binds exact signed base/source/schema/native-version/timeline/ciphertext/
inventory sizes/WAL ranges/replay ends. It rejects overlapping declared source/
reference/target paths and reused captured source inode/process identities.
ReplayLSN denotes a record end and may equal the exclusive retained-WAL end.
`CheckPhysicalPublication` also rechecks both retained artifact/log observations.
`BindPhysicalPublication` checks signatures/bindings only and explicitly leaves
`retained_artifact_bytes_verified=false`.

Protected `nocctl physical-admission-check` uses a strict private request with
four independent manifest/key/digest authorities, retained bundle/inventory and
both logs. It authenticates before retained bytes and publishes an exclusive
unsigned `noc.physical-publication-check`. It consumes no credential/private key,
decrypts no files, connects to no service and writes no SQL. Every result retains
`fresh_review_required=true` and `release_supported=false`; a check cannot be
used as its own admission trust root. [Operator contract](../PHYSICAL_RECOVERY_OPERATOR.md#publication-bound-physical-admission-check).

Final frozen installed001 passes eight race test/subtest events/zero skips in
342.84s on actual checksummed PG17.12/schema030/Go1.26.10/GnuPG2.4.7. All four
independently restored signed target pairs/all77 tables satisfy both library and
CLI publication binding (eight retained checks). Each library case verifies and
refuses an independently signed matching pair whose replay end exceeds retained
WAL. Those denial envelopes are temporary test values; retained outcomes and
frozen test source establish that assertion, not separately retained negative
signature artifacts.66 CLI outcomes pass (35 positives/31 denials), including
all prior capture/archive/inspection cases and new admission/existing-output/
authority-before-absent-byte denials. Owned processes/clusters are stopped/cleaned;
all command exits0/no timeout/source drift.

Frozen recovery/dbschema/full-CLI regressions pass302 events and the same three
named live skips listed in the archive section. Scoped vet and frozen CLI build
pass.24 new admission race events/zero skips pass; initial unit001 remains
**FAILED** because its positive fixture reused the captured source inode. The
fixture now assigns a distinct reference inode; the product denial stays intact.
Final unit002 passes without weakening that gate. Independent verifier exit0
checks all536 source identities against current source,344 artifact hashes,
18 signatures,16 log prefixes, eight exact publication bindings,66 CLI outcomes
and owned cleanup. Source inputs include read-only frozen CLI dependencies;
operational Sentinel source/state/processes are outside this work.

Bounded publication binding/CLI **IMPLEMENTED / PASSED / PILOT_VALIDATED**;
full ROADMAP-PHYSICAL-007/DEP-012/G4 remains **IN_PROGRESS / PARTIAL / UNQUALIFIED**,
blocker **NONE** for safe development. Offline signatures/retained bytes do not
establish fresh database state, durable source fencing, independent custody or
release. The [physical review supporting decision](../decisions/PHYSICAL_RECOVERY_REVIEW.md)
now defines a separate schema1 review domain, exact original-row/current-authority
transformations and lock-before-comparison/same-transaction quarantine admission.
That format/design is accepted; its complete implementation and installed
qualification remain required.

Next executable action: implement that publication/current-checkpoint-bound
quarantine transaction with an actual gate-wait admission race, then fresh
all-workspace authority/content/holds/immutable-original/reference review and
signed snapshot checking. Keep logical domains strict and no automatic release.
Custody, lifecycle/monitoring, host/media/key loss, HA/fencing, capacity and
commissioned Sanad/independent acceptance remain open. No migration, new store,
dependency, runtime permission or production operation was introduced.

The archive section below is the preceding fresh increment; subsequent proof/
base/WAL sections retain their historical scopes and absent-artifact disclosures.

## Encrypted physical publication and extraction — runtime resume installed003

[Fresh aggregate](../../artifacts/verification/physical-archive-runtime-resume-20261116/summary.json)
and [independent verifier](../../artifacts/verification/physical-archive-runtime-resume-20261116/verify-evidence.py)
are authoritative on the current runtime. Earlier ignored `physical-proofs-20261116`
evidence directories and pending jobs were absent after runtime replacement.
Reports below remain historical claims, not currently revalidated evidence.
No pending installed015/016 run is claimed to be running. Tracked implementation
survived at revision `d0fdeda`; runner/live test now accept explicit `--pg-version
17.12`, retaining default17.11. Product admission still requires exact captured
server/vendor-tool version agreement. Official PG17.11/17.12 `xlog_internal.h`
files are byte-identical.

`physical_archive.go` and `physical_archive_proofs.go` implement authenticated
base-bound exact WAL publication, bounded deterministic USTAR/gzip, existing
GnuPG AES256/MDC encryption and decrypt-to-hash round trip. The independent
archive signature binds base, storage key, ciphertext, plaintext, inventory and
WAL ranges. Exclusive extraction rechecks every member, complete filesystem
census, `pg_verifybackup` and actual `pg_waldump` records before its unsigned
archive-bound completion receipt. Late completion-publication errors explicitly
retain ambiguous outcomes and residue; destinations are never overwritten.
Seal/verify leave private plaintext staging. Receipts retain
`release_supported=false`.

Four protected `physical-archive-publish`, `physical-archive-seal`,
`physical-archive-verify` and `physical-archive-extract` nocctl commands run before
deployment secret loading. Fresh installed003 uses actual checksummed
PostgreSQL17.12/schema030, Go1.26.10 races and GnuPG2.4.7. All frozen runner commands,
compile/vet and owned cleanup pass. Eight installed test/subtest events pass with
zero skips in313.07s; four independently restored signed target pairs compare
all77 tables.54 CLI outcomes pass (31 positives/23 denials), including wrong key,
changed ciphertext and destination preservation. Recovery uses retained key/
archive copies after owned source/base/WAL/key removal. The archive has2039 census
entries,68,032,609 data bytes,69,086,208 tar bytes and6,524,376 ciphertext bytes.

Frozen scoped regressions pass277 events with three declared live skips:
`TestBackupLivePGXExportedSnapshotRestoreAndTamper`,
`TestPhysicalWALLiveEncryptedBaseTimeNameTargetsCorruptionAndQuarantine`, and
`TestStorageLiveGnuPGIndependentKeyRecoveryAndIntegrity`. The physical live scope
is separately executed above; skipped logical workflows retain their limits.
Independent verifier exit0 rechecks532 captured source identities,300 artifact
hashes,18 signatures and16 log prefixes against current source and retained bytes.

Fresh installed001 remains **FAILED** at the17.11 tool preflight; installed002
remains **FAILED** because the live test still hardcoded17.11. Both completed
owned cleanup. Explicit expected-version settings fixed the runner/test mismatch;
no version fence was removed. Historical failures below retain their scope.

Bounded archive implementation **IMPLEMENTED**, verification **PASSED**,
qualification **PILOT_VALIDATED**; full ROADMAP-PHYSICAL-007/DEP-012/G4 remains
**IN_PROGRESS / PARTIAL / UNQUALIFIED**, blocker **NONE** for safe development.
Same-host temporary custody/signers and SQL fixtures do not qualify commissioned
Sanad estate, independent review, host/media/key loss, HA/fencing, archive
retention/lifecycle, capacity or production RPO/RTO. Arbitrary syscall death and
power-loss durability remain unqualified. No migration, dependency, store,
production operation or operational Sentinel change is introduced.

Next executable action: require authenticated publication alongside signed
reference/inspection, bind source/base/WAL/replay bounds, then define physical
review and integrate fresh all-workspace authority/content/holds/original checks
through existing quarantine transactions. Strict logical domains and no automatic
release remain required.

Reproduce in a new private disposable environment with installed PG17.12 tools:

```bash
python3 scripts/run-pitr-recovery-lab.py --run --proofs --cli --base --archive \
  --pg-version 17.12 --evidence /protected/verification/a-new-run
```

## Implemented behavior

[Physical proof types](../../backend/internal/recovery/physical_proofs.go) define
separate `noc.physical-reference-manifest` and `noc.physical-inspection-manifest`
signature domains. References bind the declared source origin, precise
time/name/inclusivity/timeline, complete current-schema data/census, physical
directory/server/process/log identities, actual bundle/inventory byte hashes
and capture clocks. Inspections authenticate the signed reference before
connecting and require another directory/inode/endpoint on the same host.
They preserve the source cluster/database identities and compare every declared
table and workspace. Fabricated/mutated verified wrappers, wrong keys/digests,
unknown/duplicate fields, wrong domains and invalid bounds/clocks fail.

[The inspector](../../backend/internal/recovery/physical_inspection.go) reads
already restored local PostgreSQL17 targets in one read-only repeatable-read
transaction. It requires complete migration001–030 admission, privileged full
RLS visibility for inspection, actual recovery pause, checksums, exact target
configuration, disabled archiving, empty streaming source and explicit IPv4
loopback routing without ambient service/options/fallback. It observes connection
refusal at the declared source endpoint before and after inspection.

It pins a canonical private owned data directory and the connected backend's
postmaster parent, exact kernel boot ID/PID/process start ticks, PID file and
actual postmaster stderr descriptor. Both kernel identity and backend parent are
rechecked. SQL startup and whole-second PID-file timestamps are independently
recorded and must precede capture; their values remain stable during inspection.
No guessed proximity links these clocks: PostgreSQL creates the PID file before
substantial initialization and records `PgStartTime` later. Directory/PID/port/
parent/descriptor checks remain exact. Separate inspections also require a
different boot/PID/start-ticks identity and exact replay LSN/stop event/time.
The bounded private log prefix must contain a current startup
child's recovery-stop event followed by `pausing at the end of recovery`.
Commit **and abort** boundaries are recorded; PostgreSQL may stop an inclusive
time target before a later abort. A manual `recovery has paused` event alone
does not establish that the configured target was reached. Unsupported logging,
copied log inodes, wrong settings, live source or promoted targets fail.

The inspector fingerprints complete data/census and rechecks replay position,
pause, target configuration, directory/PID/log and source refusal before commit.
It writes no database state, restores no files, changes no configuration and
performs no service start/stop or promotion. All receipts retain
`release_supported=false`. Source paths/custody are independently reviewed
declarations; instantaneous endpoint refusal is not durable fencing. Byte
hashes prove the inspected files, not trusted original capture or WAL custody.

## Operator command layer

[Six existing nocctl commands](../../backend/cmd/nocctl/physical_recovery.go)
provide physical-reference capture/seal/verify and physical-target check/seal/
verify. The [operator runbook](../PHYSICAL_RECOVERY_OPERATOR.md) specifies their
protected request, explicit credential-file, artifact and independent trust
inputs. Physical dispatch runs before deployment-wide secret loading. Reads
require canonical bounded regular same-owner private files, reject aliases/
FIFOs/public permissions and parse keys from the exact checked descriptor bytes.
New outputs require private owned directories and exclusive synchronized
publication. Reference authentication precedes target credential reading.

Sealing and verification recheck actual ciphertext/inventory hash and size plus
the captured log prefix; later append is allowed, while altered/truncated capture
bytes fail. Retained-byte verification does not repeat live inspection. All
outputs retain no-release semantics. These commands implement proof tooling;
product physical archive publication and fresh authority/content/holds/physical
review remain required.

## Executed verification

- [Aggregate](../../artifacts/verification/physical-proofs-20261116/summary.json)
  pins final/failed evidence and explicit limits.
- [Final installed009](../../artifacts/verification/physical-proofs-20261116/installed009/lab.json)
  uses frozen515 source inputs, actual checksummed PostgreSQL17.11/schema030,
  Go1.26.10 races and GnuPG2.4.7. All runner commands/compile/vet pass with zero
  timeout, unchanged frozen/current source and complete owned cleanup.
- One required installed test/seven subtests/eight pass events pass in24.14s,
  zero skips/failures. It recovers actual encrypted base/WAL bytes through the
  separately retained private test-key copy, with the original primary stopped.
  Four extra clones separately verify B-exclusive, B-inclusive, named-after-B
  and C-inclusive signed references/inspections over all77 tables. Eight library
  Ed25519 signatures bind their separate targets; the CLI adds eight more
  signatures with distinct reference/inspection keys. Temporary lab signers do
  not establish independent human or organizational custody acceptance.
- Every positive proof rejects its own reference directory, a copied log file,
  wrong actual timeline settings, a controlled reachable source endpoint and an
  independently signed but altered expected table hash. Source/clone identities
  are observed on actual running PostgreSQL processes, not synthetic endpoints.
- An extra manual clone disables only lab prefetch and gates the later C WAL.
  After both B notes are actually visible, SQL requests replay pause and removes
  the gate. Complete state B is present, while the configured C target remains
  unreached. Its actual `recovery has paused` log lacks a target-stop/end pause;
  reference capture rejects it specifically for that missing log evidence.
  [Result](../../artifacts/verification/physical-proofs-20261116/installed009/proof-manual-early-pause-denied.json).
- Actual frozen race-built `nocctl` executes all six commands for each of four
  target pairs:24 successful commands and17 denials (41 total), including manual
  early pause, own reference, altered inventory, existing output and invalid
  reference authority before absent credential reading. Every command bypasses
  deliberately unavailable unrelated deployment secret configuration. Three
  frozen CLI race tests/CLI vet/build pass; component tests additionally check
  private files/FIFOs/aliases/keys, truncated logs and different signers.
- Existing missing/corrupt required WAL and unreachable-target refusals,
  original-source shutdown, read-only positives, timeline2 named promotion/
  restart, non-owner runtime RLS and SQL quarantine/session/credential fences
  still pass. The direct SQL quarantine digest remains explicitly a fixture;
  it is not fresh signed current-authority/review integration.
- [Frozen regression](../../artifacts/verification/physical-proofs-20261116/frozen-regression-009.json)
  runs `go test -race ./internal/dbschema ./internal/recovery -count=1 -json`
  against the exact final archive:194 test/subtest pass events, zero failures,
  three explicit skips (live logical PGX backup, the separately executed physical
  lab and live logical GnuPG storage). Those skips retain their actual scopes;
  this command does not qualify an unexecuted logical storage workflow.
- [Independent read-only verifier](../../artifacts/verification/physical-proofs-20261116/verify-evidence.py)
  checks264 artifact hashes/private modes, all515 source-archive entries/current
  identities, 16 signatures/payload hashes and16 captured log-prefix
  hashes against the retained full logs. It independently compares all target
  fingerprints and manual/unreachable-target outcomes and confirms no owned
  process/root remains. Test keys stay private outside retained bundles.

## Retained failures and limits

Six installed predecessors (001–005 and007) stay **FAILED**, each with source archive/raw outputs
and complete owned cleanup:001 noncanonical PostgreSQL inet text endpoint;
002 prefetch blocked manual startup before consistency/readiness;003 manual
pause was requested before B replay completed;004 compound postmaster identity/
start-clock assertion;005 the time-boundary parser omitted legitimate abort
events;007 the remaining one-second start-clock assumption failed during slow
startup. Passing006 is retained in [its original summary](../../artifacts/verification/physical-proofs-20261116/summary006.json)
with its original verifier; it predates replay/boundary/kernel identity hardening.
Final code uses `host(inet_server_addr())`, explicitly typed text timestamp
parameters, a prefetch-disabled bounded C-WAL gate after observed B, separate
recorded independent start clocks, exact kernel process generations and commit/
abort event handling. The official PostgreSQL17.11
[source contracts](../../artifacts/verification/physical-proofs-20261116/vendor-contracts/pg17-postmaster.c)
substantiate the timestamp correction; their hashes are retained in the aggregate.
Unit checks cover ambiguous process names, integer precision, invalid/zombie/
changed/exited process identities, slow-start timestamps and separate signed
process/replay/boundary bindings. Earlier default `/tmp`
compilation hit actual ENOSPC; scoped subsequent commands use `/var/tmp` and the
workspace cache. A test formatting command initially used the wrong cwd and was
corrected. Initial CLI fixtures failed because Go temporary directories were
not private; tests now explicitly provision0700 directories, preserving the
security requirement. Passing008/193 regression events retain the kernel-identity
proof layer before CLI byte-check extension in
[its separate summary](../../artifacts/verification/physical-proofs-20261116/summary008.json). No failed exit or readiness flag is relabelled as a pass.

The accepted profile is Linux/same-host/IPv4-loopback/private-owner/PG17 text
stderr logging, C/SQL_ASCII SQL fixtures. Remote hosts, systemd/journal logging,
separate-host custody, host/power/media/key loss, supported production topology,
archive monitoring/retention, measured capacity/RPO/RTO, HA/fencing and actual
Sanad commissioning/independent review are unqualified. Trusted host/DB admins
are outside the isolation guarantee. Warm24.14s timings are lab measurements.

Blocker **NONE** for continuing the authorized full roadmap. Next executable
action: implement product physical backup/archive/encryption publication and fresh all-workspace authority/content/
holds/reference review through existing quarantine transactions. No physical
proof may be coerced into logical VerifiedBackup/Restore or treated as release.

Reproduce only in a new private disposable environment:

```bash
python3 scripts/run-pitr-recovery-lab.py --run --proofs --cli \
  --evidence /protected/verification/a-new-physical-proof-run
```

The launcher selects only new owned `/var/tmp/noc-pitr-*` loopback clusters,
including comparison/manual clones. Optional CLI qualification freezes and
compiles existing operator dependencies; it invokes only physical proof commands.
No API or Sentinel binary/service is started. The bounded WAL gate is restricted
to that owned manual clone and is a lab instrument. No operational Sentinel
source change or state/configuration/queue/process operation was performed.

## Physical base capture and migration admission — installed013

Base component **IMPLEMENTED / PASSED / PILOT_VALIDATED** for the disposable
SQL-fixture profile; full ROADMAP-PHYSICAL-007 **IN_PROGRESS / PARTIAL /
UNQUALIFIED**, blocker **NONE**. [Base/archive plan](../plans/ROADMAP-PHYSICAL-ARCHIVE.md)
and [source-bound evidence](../../artifacts/verification/physical-proofs-20261116/summary013.json)
retain the complete required end state and installed009's historical scope.

[Capture/admission](../../backend/internal/recovery/physical_base.go) inspect
an explicitly routed checksummed local normal PostgreSQL17 primary, pin directory/
postmaster/kernel identity, admit all current migrations and execute matching
trusted pg_basebackup with bounded tar/fetched-WAL output and spread checkpoint.
Private exclusive extraction rejects traversal, duplicate normalized members,
aliases, links, special files and truncated data. Official backup_manifest system
identifier/WAL range, complete filesystem inventory and pg_verifybackup must agree
before synchronized completion-source publication. Failures preserve private
residue and refuse reuse. Full-instance roles/other databases are included.

Distinct `noc.physical-base-manifest` signatures bind the observed source, tools,
official manifest, exact files and empty directories. Authentication precedes
retained-file verification; fabricated/changed wrappers fail. Capture makes no
SQL snapshot/content or release claim. Three
[operator commands](../PHYSICAL_RECOVERY_OPERATOR.md#physical-base-capture-and-admission)
provide capture/seal/verify before deployment secret loading, using private
connection/key inputs and exclusive outputs. Seal rechecks actual files; verify
reauthenticates and reruns complete/vendor admission.

Migration correction: the earlier repeatable-read transaction read admission
before waiting for SHARE lock, allowing a stale schema snapshot after another
migration committed. Capture now acquires the interlock in READ COMMITTED before
admission reads and holds it through capture/final admission. The live test updates
version030 to unsupported031 while capture waits; after commit capture observes
it and refuses before directory/tar/source writes. The disposable ledger fixture
restores030 before the real backup. No product migration executes.

Final installed013 passes one required race test/seven subtests/eight pass events,
zero skips/failures, in257.64s. Product base has2023 entries/52,942,711 data bytes,
including empty files/directories. Four actual separate time/name reference/
target clones, manual early pause, missing/corrupt/unreachable WAL, timeline2
restart, non-owner RLS and SQL quarantine pass. Nine CLI commands produce47
outcomes (27 positive/20 denials); four CLI races, frozen compilation/vet,
282 artifact hashes/522 source inputs/17 signatures/16 log prefixes and complete
owned cleanup verify. Temporary signers are lab keys; warm spread-checkpoint
timing does not certify performance/RPO/RTO.

Frozen recovery/dbschema/full-CLI Go regressions pass225 events/three named live
skips with unchanged frozen source. The initial expanded run fails two unrelated
telemetry-workload CLI tests because the deployment JSON fixture was absent from
the recovery source archive; the subsequent successful command retains its exact
supplemental bytes/hash. Its driver still exits1 on final whole-tree comparison:
concurrent Sentinel test bytes changed. This wrapper rejection stays retained;
all owned recovery/CLI inputs match and independent verification is scoped to
those inputs. No full-current-tree pass is inferred. Initial verifier helper-name
shadowing also remains recorded.

Installed010 remains FAILED for rejecting valid vendor trailing-slash directory
headers after219.72s. Corrected normalization keeps duplicate/link/traversal
checks; passing011/012 remain pre-migration-fix history. No failed run is relabelled.
All owned labs stop/remove disposable clusters/processes; encrypted evidence and
private test-key copies remain. No migration/store/dependency/runtime permission/
production or operational Sentinel source/state/process change.

Next: product retained-WAL integrity, encrypted archive publication/sealing/
exclusive verified extraction, then publication-bound physical reference/
inspection/current-authority/content/holds review. Lab encryption/extraction is
still test-helper behavior. Full archive, commissioned custody/topology,
independent review, host/media/key-loss recovery, HA/fencing and production remain
unqualified.

```bash
python3 scripts/run-pitr-recovery-lab.py --run --proofs --cli --base \
  --evidence /protected/verification/a-new-physical-base-run
```

## Retained-WAL selection and record integrity — installed014

[The retained-WAL library](../../backend/internal/recovery/physical_wal.go)
authenticates the base before files, requires a separate private directory
outside the original cluster, and accepts exactly the complete segment interval
from the official backup start to an explicit end LSN covering the backup end.
It rejects missing/extra/nested/special/aliased members and enforces exact file
size, filename progression, complete hashes, metadata/segment/byte/work bounds.
PG17 Linux-amd64 long headers must match WAL magic, flags, system identifier,
timeline, page position, segment size and8192-byte blocks. Matching trusted
pg_waldump checks record integrity over the declared range through a pinned
directory descriptor; the complete census must remain unchanged afterwards.

The returned `noc.physical-wal-source` is an **unsigned observation** bound to an
authenticated base, not an archive signature or selected time/name target proof.
Record validation applies to the declared interval; full segment bytes are hash-
bound, while bytes outside that interval are not claimed as validated records.
Archive publication must bind this observation and exact selected ciphertext/
plaintext/inventory. Physical inspection must still prove the target and match
its replay LSN to the authenticated publication. No operational release exists.

[Final installed014](../../artifacts/verification/physical-proofs-20261116/installed014/lab.json)
and [independent source/artifact verifier](../../artifacts/verification/physical-proofs-20261116/summary014.json)
pass actual12 complete1MiB segments (12,582,912 bytes), range timeline1
`0/1500028` through exclusive `0/2100000`, with the original primary stopped.
Actual foreign system-header, checkpoint-record CRC corruption, missing required
segment and unknown `.partial` member are refused; restored selected bytes recheck.
This is a private SQL-fixture selection, not production archive/custody acceptance.

The same frozen run retains2023 base entries, concurrent migration refusal,
four separately restored targets, manual early-pause and corrupt/missing/
unreachable target denials, timeline2 restart/RLS/quarantine and47 CLI outcomes.
Eight required installed race events/zero skips in263.45s, four CLI races,
compilation/vet and owned cleanup pass. Twenty new WAL component race events/
zero skips and245 full frozen recovery/dbschema/CLI regression passes/three named
live skips pass. The corrected scoped regression driver exits0; all525 captured
source inputs match,283 artifact hashes/17 signatures/16 log prefixes verify.
The earlier013 fixture/wrapper failures remain historical rather than promoted.
Official PG17.11 header/layout contracts are hash-retained in the aggregate.

Retained-WAL component **IMPLEMENTED / PASSED / PILOT_VALIDATED** only for this
range/profile; full ROADMAP-PHYSICAL-007 **IN_PROGRESS / PARTIAL / UNQUALIFIED**,
blocker **NONE**. No new WAL CLI or encrypted archive output was added; existing
base commands intentionally check only official backup-required WAL. Next:
encrypted physical archive publication/sealing/exclusive verified extraction,
then publication-bound reference/inspection/current-authority/content/holds
review. No migration/store/dependency/runtime permission/production or
operational Sentinel source/state/process change. Earlier evidence retains its
original source scope; lab encryption/extraction remains test-helper behavior.


## Quarantine and current-authority phases — installed007

17 November 2026. Bounded phase implementation **IMPLEMENTED**, verification
**PASSED**, SQL-fixture qualification **PILOT_VALIDATED**; full physical/DEP-012/
G4/production remain **IN_PROGRESS / PARTIAL / UNQUALIFIED**.
[Verified evidence](../../artifacts/verification/physical-quarantine-20261116/summary.json),
[independent verifier](../../artifacts/verification/physical-quarantine-20261116/verify-evidence.py),
[actual check records](../../artifacts/verification/physical-quarantine-20261116/checks.json),
[plan](../plans/ROADMAP-PHYSICAL-RECONCILIATION.md) and
[operator contract](../PHYSICAL_RECOVERY_OPERATOR.md) retain the precise scope.

The quarantine library authenticates all publication/current checkpoint origins,
requires the exact promoted signed inspection process/directory/endpoint, and
locks the installation gate before complete READ COMMITTED schema/data/census
comparison. Actual normal writers finishing during that wait are visible. The
quarantine/current binding and per-workspace audits commit together. Retries
preserve the committed observation clock and verify receipt/gate/audit linkage;
changed publication, current authority, receipt metadata or audit are denied.

`physical-reconcile` consumes the same complete private request and reuses the
existing serializable access/evidence transactions. Every transaction compares
the exact physical gate receipt and selected checkpoint after its exclusive
lock, before writes or retries. Existing recovery consumers also enforce a
physical gate's checkpoint cohort; purely logical contracts remain. A failed
second workspace leaves quarantine and the first workspace's committed phases
intact, writes incomplete progress and exits nonzero. Stable retries resume and
return original receipts; ambiguous COMMIT outputs are never reported committed.
No command promotes a server or releases quarantine. No migration, runtime grant,
service, store, dependency or production change was introduced.

Frozen Go1.26.10/PG17.12/schema030 installed007 passes eight required race events/
zero skips in591.70s: four exact time/name target pairs, all77 original tables,
actual gate waits and post-wait committed user-field denials, exact original
fingerprint restoration, durable quarantine, eight workspace access/evidence
cohorts, partial second-workspace failures, stable retries, changed receipt/audit
denials, and normal-operation refusal. Four targets each execute seven new CLI
outcomes (quarantine commit/retry/output/trust checks and reconciliation failure/
completion/retry). The separate actual SQL transaction preflight passes three
events/zero skips, including exact receipt and legacy checkpoint-cohort refusal
and retained control/deletion replay.

Current scoped platform/physical CLI races pass13 events with one declared live
skip; recovery/dbschema/CLI regressions pass319 events with three named live
skips. Full backend tests pass2568 events/70 explicitly logged service-dependent
skips, full vet passes. The final collector cancellation fixture passes20 races/
zero skips and scoped vet; its later test-only ESRCH correction is independently
verified and is the sole delta from the544-file installed007 capture.
The independent verifier rechecks the complete source archive,441 artifact hashes,
30 signatures,16 log prefixes, retained receipts/results and owned cleanup.
No current whole-tree production qualification is inferred from these runs.

Failed installed001/002 remain retained. Installed003 exceeded the former7m total
fixture budget; interrupted004 cleaned up without completing. Installed005's
second workspace legitimately lacked a cursor row; the test now inserts/removes
its temporary row. Installed006 passed three targets then encountered the
after-C fixture's intentionally absent notes; final007 uses retained users.name
for every actual gate-wait original-content check. Both source bugs were in the
fixture, not reasons to weaken admission. The fixture context is12m, outer Go
13m/process800s; product limits remain. Default-/tmp compilation failed ENOSPC;
disk-backed scratch passes. Initial full backend failed cancellation before
original admission; the corrected test waits for real durable admission. Its
first20-run repeat passed19 but saw a process disappear with ESRCH; final20 pass.
All failed logs and cleanup records are retained.

Full fresh original/reference/unknown-field verification of every permitted
newer access/retention/hold/deletion transformation remains the next executable
implementation. Physical fixtures have no retained policies/holds/runs; the
separate SQL primitive replay is not physical newer-control qualification.
Independent latest-key/checkpoint custody, commissioned estate/source fencing,
host/media/key loss, HA, archive lifecycle, capacity and production RPO/RTO remain
open. The catalogue consistency check independently fails on absent historical
`telemetry-capacity-021.json`; no evidence or completion claim is fabricated.

## Transaction-local gate and audit integrity — 17 November 2026

The existing physical access/evidence phase guard formerly compared receipt JSON
and the selected checkpoint without rechecking independent relational gate
columns and admission/quarantine audit records. The disposable real pgx
regression reproduced acceptance of changed gate clocks, reasons and audits while
the carried receipt remained equal to the persisted JSON. Frozen `before001`
fails25 test events (22 leaf failures plus their parent groups), passes two and
skips zero; owned cleanup succeeds. This is retained defect evidence, not a
passing qualification run.

[Shared validator](../../backend/internal/recovery/physical_gate.go) now runs
inside quarantine retry and both gate-locked reconciliation transactions. It
checks schema1/no-release metadata, relational recovery/installation/initial
workspace/checkpoint/clock, complete unique workspace/checkpoint census, selected
signed checkpoint and exact per-workspace admission/quarantine audit content,
actor, resource and cardinality. Retained physical admission audits prevent a
removed binding from selecting the legacy logical path. Purely logical gates
retain their contracts. Failed checks occur before workspace writes or retry
success; restored gate/audit metadata retains the original receipts. No migration,
runtime grant, service, store, dependency or production operation is introduced.

Implementation `IMPLEMENTED`; verification `PASSED` and qualification
`PILOT_VALIDATED` for the bounded frozen same-host PG17.12/schema030 scope.
Installed001 passes eight required race events/zero skips in599.12s: four physical
target pairs/all77 tables, gate-wait/content refusal, complete two-workspace
access/evidence, partial failure/resume, stable retry, tamper denials and owned
cleanup. Actual transaction regressions pass27 events/zero skips; scoped recovery/
dbschema/platform/CLI races pass545 events/15 explicit external skips; scoped vet
exit0. Independent verification checks545 source identities/441 artifact hashes/
30 signatures/16 log prefixes, exact retained receipts and cleanup; no current
source delta from the frozen capture. Full physical/DEP-012/G4 remains
`IN_PROGRESS`/`PARTIAL`/`UNQUALIFIED` regardless of this component outcome.

[Plan](../plans/ROADMAP-PHYSICAL-RECONCILIATION.md#transaction-local-gate-and-audit-integrity--17-november-2026),
[operator contract](../PHYSICAL_RECOVERY_OPERATOR.md#complete-workspace-access-and-evidence-phases)
and retained frozen inputs/logs under
`artifacts/verification/physical-gate-integrity-20261117` record the exact scope.
The [verified aggregate](../../artifacts/verification/physical-gate-integrity-20261117/summary.json)
and [independent verifier](../../artifacts/verification/physical-gate-integrity-20261117/verify-evidence.py)
retain the checks. Fixture signers are technical local actors; trusted host/
database administrators remain outside the guarantee. Next: complete the accepted
fresh physical original/reference/unknown-field/newer-authority/hold/ledger
review. No automatic release or production readiness claim.


## Fresh original/reference review and peer corrections — 17 November 2026

ROADMAP-PHYSICAL-009 implements separate physical capture, offline signing/
verification and live checking. It authenticates complete publication/current
checkpoint cohorts, reads original and target in admitted repeatable read-only
snapshots, recomputes the access plan from the actual original baseline, compares
full unknown columns and untouched rows, and checks authorized retention/batch
transformations, original history prefixes, appended cohort shape/cardinality
and independently computed quarantine/import/compaction counts. It preserves
logical proof domains and cannot release quarantine.

Frozen installed008 passes8 required race events/zero skips, four exact target
pairs/all77 tables and32 actual SQL transaction events/zero skips in980.04s.
Actual CLI capture/seal/offline verify/fresh check, original tamper refusal,
partial workspace failure/resume and stable receipts pass; cleanup completes.
Independent verification checks553 frozen source identities,497 artifact hashes,
34 signatures and16 log prefixes. This is bounded existing-authority physical
fixture evidence. Later source deltas are explicitly reported; no current-tree
or combined newer physical-control qualification is inherited. Private fixture
key custody is intentionally retained separately with private permissions; the
verifier checks modes without reading keys. It does not falsely infer removal
from an unrelated /var/tmp path or establish independent production custody.

Peer review reproduced unknown policy JSON erasure by the projected SQL importer.
The Go evidence phase now refuses unknown original policy/hold/run keys before
any import/compaction under its serializable gate/workspace locks, including null
keys. Full unknown-key preservation/reconciliation still needs a migrated contract;
direct trusted SQL is outside this guard. The original-row comparator binds
appended audit/lifecycle clocks to their relational phase cohorts. SQL DEFAULT
now() differs from later JSON/gate clock_timestamp(); exact equality is required
within relational cohorts, with separate bounded ordering still enforced.
[Guard report](RECOVERY-ORIGINAL-JSON-GUARD.md) and
[actual aggregate](../../artifacts/verification/physical-original-rows-20261117/clock-json-transactions-summary.json)
retain135 actual PG17.12/schema030 race passes/zero skips/three repetitions,
whole-database no-mutation fingerprints, six clock and six JSON negative cases,
vet/cleanup/independent source verification and decisive old-code SQL erasure.

Fresh checks now publish a separate unsigned schema1 check result with the signed
review digest, actual distinct observation ID/check clock/inspector and no release.
Only a comparison copy is normalized to the old capture ID/clock; signed/offline
formats remain unchanged. Final frozen installed010 is running the real physical
CLI matrix with assertions for initial/resumed fresh-check output, original
mutation refusal/no success publication and all prior reconciliation boundaries.
Final installed010 PASSED8 race events/zero skips, four target pairs/all77 tables,
45 actual SQL events/zero skips in987.07s. Owned cleanup and independent555 frozen
source/497 artifact/34 signature/16 prefix verification pass with no owned source
deltas. Eight initial/resumed fresh check observations preserve distinct actual
IDs/check clocks/inspector and the signed digest.
[Final aggregate](../../artifacts/verification/physical-original-rows-20261117/summary-final.json)
uses `verify-evidence.py --installed installed010`; earlier installed008 summary
remains retained. The independent verifier initially failed on an output-variable
shadow in aggregation; only its distinct check-result local name was corrected,
without relaxing signature/content checks. No production/schema/grant/dependency
operation. Bounded scope is IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical
requirement/DEP-012/G4 remains IN_PROGRESS/PARTIAL/UNQUALIFIED.

Failed earlier attempts remain retained: projection/SQL alias/timestamp/signing
clock errors were fixed in their declared scope; installed006/007 exceeded the
former12m fixture budget. The review lab uses20m/Go21m/process1280s without changing
product limits. installed009 and clock-json001 failed on a nanosecond fixture
retention floor that PostgreSQL stored in microseconds; only the signed fixture
precision was corrected. clock-json002 passed its135 primary race cases but
failed preparing its private read-only baseline copy;003 fixes only the temporary
copy mode and completes corrected plus decisive baseline evidence.

Current full backend passes2614 test events/69 named external skips, full vet and
combined build pass. Python integration002 passes442 tests/136 declared skips;
integration001 failed /tmp ENOSPC. backend-final001 failed temporary-path checks;
canonical absolute scratch paths pass three focused cases and full backend002
without weakening checks. First combined build failed missing npm PATH; documented
Node24/npm11 PATH makes build002 pass. Final make verify passed (current local check/test/build scope). Exact logs
remain under physical-original-rows-20261117.

Full actual physical newer controls/terminal holds/ledger/unknown JSON, independent
latest checkpoint/key custody, commissioned estate/source fencing, media/host loss,
HA, capacity and production RPO/RTO remain unqualified. The missing historical
telemetry-capacity-021.json still blocks catalogue consistency and is not fabricated.
