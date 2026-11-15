# PostgreSQL physical backup and WAL target acceptance

ROADMAP-PITR-006, 15 November 2026. Implementation **IMPLEMENTED**, verification
**PASSED**, qualification **PILOT_VALIDATED** for the private SQL-fixture drill.
Full DEP-012/G4, operational recovery authority and Sanad acceptance remain
**UNQUALIFIED**. This increment adds lab tooling and evidence, with no product
migration, API, dependency or recovery-proof format change.

The final frozen `installed005` captures a real checksummed PostgreSQL17.11 base
backup and completed WAL archive, encrypts and recovers their complete bytes,
then restores four exact targets after the original primary has stopped. Every
positive target matches all77 application-table/schema fingerprints and pauses
in read-only recovery. Three incomplete targets fail without promotion. A
verified named target branches to timeline2, preserves state through restart,
retains non-owner runtime RLS and exercises existing SQL quarantine fences.

## Executed profile and retained evidence

- [Aggregate](../../artifacts/verification/roadmap-pitr-20261115/summary.json)
  records final/failed runs, target boundaries, tool hashes and limitations.
- [Final lab](../../artifacts/verification/roadmap-pitr-20261115/installed005/lab.json)
  records ten successful top-level commands, zero timeouts, unchanged66 frozen
  inputs, zero worktree deltas at completion and complete owned cleanup.
- [Source state](../../artifacts/verification/roadmap-pitr-20261115/installed005/01-committed-source-and-base.json)
  records schema001–030, actual commit clocks, source identities and complete
  A/B/C fingerprints. Both source and restored runtime are non-owner,
  non-superuser and non-BYPASSRLS; each sees one own-workspace note and zero
  cross-workspace notes. Backup administration uses a private lab superuser.
- PostgreSQL server/basebackup/verifybackup17.11, Go1.26.10 and GnuPG2.4.7
  identities are retained. Source uses checksums, SCRAM, commit timestamp
  recording, C locale/SQL_ASCII encoding,1MiB WAL segments and durable archive
  copies. This fixture profile does not qualify a commissioned UTF8 estate.
  No shared database archive settings or operational API/collector configuration
  are changed.
- One required race test and seven target subtests pass in19.59s, with zero
  skips/failures. Frozen recovery compilation and vet also pass; compilation
  executes no tests. No unrelated application suite is represented as passing.
- [Read-only evidence verifier](../../artifacts/verification/roadmap-pitr-20261115/verify-evidence.py)
  independently checks82 retained artifact hashes/private modes, all66 archived
  source entries against current files, complete target fingerprints, negative
  server logs and absence of owned source/target processes. This tool inspection
  is separate from independent human review.

[Documentation handoff](../../artifacts/verification/roadmap-pitr-20261115/handoff.json)
records Python syntax, Go formatting, selected diff/local-link checks and exact
documentation/tool identities after the run. Shared changes outside the frozen
66-input scope receive no inherited physical-recovery qualification.

## Capture, encryption and recovery

`pg_basebackup --wal-method=stream --checkpoint=fast
--manifest-checksums=SHA256` captures the owned source; complete `pg_verifybackup`
passes before encryption and after recovery. The retained encrypted bundle
contains1979 base files and17 completed WAL/archive files,1996 recovered files
in total. A private inventory binds each filename, length and SHA256; the caller
retains the expected inventory and compressed-bundle digests before restoration.

Two clearly labelled workspace fixtures begin at A. One atomic B transaction
updates both incident originals and appends audit rows. One atomic C transaction
deletes those notes, appends audit rows and revokes both memberships. A separate
uncommitted audit insertion is rolled back and never appears at any target.
Commit clocks come from `pg_xact_commit_timestamp`, not caller wall-clock samples.

The original primary stops before packing/restoration. Encryption uses the
existing GnuPG implementation and generated storage-key format; the original
key file, plaintext compressed bundle, base directory and archive directory are
removed. Decryption requires a separately retained private test-key copy. The
recovered inventory and complete `pg_verifybackup` pass. Wrong key, wrong bundle
digest, wrong inventory digest and changed base `pg_control` bytes are rejected.
The recovered base is restored to its verified bytes before target cloning.

Actual ciphertext remains in the final evidence directory; test keys remain
outside it under private `.local/recovery-lab-key-custody/`. Source plaintext and
all owned target directories are removed only after process shutdown. Removing
files does not demonstrate secure erasure, loss of key material from memory,
separate-host custody or survival of physical media loss.

## Exact targets and failure behavior

B committed at **2026-11-15 21:51:24.847616 UTC**; C committed at
**2026-11-15 21:51:24.886416 UTC**. Target configuration uses PostgreSQL's numeric
UTC offset and six-digit fractional seconds. Every clone uses original timeline1,
an inventory-checked file restore command, empty `primary_conninfo`, disabled
archiving and `recovery_target_action='pause'`. No source streaming fallback or
application startup supplies recovered data.

| Target | Actual outcome |
| --- | --- |
| B commit, exclusive | Complete state A; neither B nor C applied |
| B commit, inclusive | Complete state B; B retained and C excluded |
| Named after-B restore point | Complete state B; later deletion excluded |
| C commit, inclusive | Complete state C; both notes deleted and memberships revoked |
| B with required WAL segment missing | Target unreached; server exits without promotion |
| B with required WAL bytes altered | Inventory rejects altered WAL; target unreached; no promotion |
| Target24hours beyond C | Available WAL exhausted; target unreached; no promotion |

All four positive targets have unchanged physical cluster identity, zero
rolled-back rows and denied writes while paused. The missing-WAL case briefly
reports readiness before exiting; `pg_ctl` startup success alone is deliberately
insufficient. Negative acceptance requires actual server exit and PostgreSQL's
`recovery ended before configured recovery target was reached` log, with no
`archive recovery complete` event.

The named target resumes only after its complete state-B comparison and
read-only checks. It selects timeline2, checkpoints, restarts on its explicit
owned port/log, and still matches B. Non-owner RLS then passes. An explicitly
unsigned SQL fixture checkpoint hash exercises `quarantine_installation`:
one session and two connector credentials are revoked, both workspaces enter
quarantine, normal runtime admission fails and direct reactivation fails. No
signed checkpoint/current-authority reconciliation or operational release is
claimed by that fixture.

Per-target elapsed times in the aggregate measure warm same-host startup through
verification, excluding the later promotion/quarantine work. The19.59s test
includes fixture setup, backup/encryption/targets and teardown; it is not an
accepted production RPO or RTO measurement.

## Retained failures

Four prior runs remain **FAILED**, with exact source archives, logs and complete
owned cleanup:001 missing connector fixture for the credential foreign key;
002 archive-name filtering omitted PostgreSQL's legitimate `.backup` history
filename;003 PostgreSQL rejected the RFC3339
`Z` target configuration;004 restart inherited the command's output pipe,
causing Go's bounded pipe wait to fail although PostgreSQL started. The final
run uses explicit data checksums, the complete bounded archive-name grammar,
numeric UTC timestamps and an
explicit restart log/port. No failed exit is accepted as a pass. An initial
inline evidence inspection also failed only at summary publication because
`Path.open` does not accept `opener`; the corrected retained verifier passes.

## Remaining authority and qualification

Physical clones retain the original database name and cluster identity. The
existing signed logical restore verifier requires a distinct database or
cluster; it was not invoked or bypassed. This unsigned physical lab inventory
and encrypted file are not an existing logical backup/storage/review artifact.
Production physical artifact admission, original-target isolation identity,
fresh authority reconciliation and independent review require a documented
decision and integration before operational use.

The same-host SQL lab does not restore VictoriaMetrics/VictoriaLogs, native
originals/identity/keys, IdP/vault state or application services. It does not
qualify HA/quorum/fencing, host/power/media/network loss, archive monitoring,
long retention, supported topology/capacity, independently recoverable custody
or measured recovery objectives. Earlier multi-store evidence retains its own
scope. Sanad names the installation/operator/reviewer; independent review and
actual commissioned estate remain open in the pilot matrix.

Blocker **NONE** for safe continued roadmap development. Next executable action:
draft the physical artifact/isolation/current-authority/review ADR and acceptance
plan, then qualify that integration in new isolated clones before HA/fencing
and remaining release/capability gates. Production operations still require
explicit approval under root AGENTS.md.

To reproduce this lab from the repository root with the documented local tools:

```bash
python3 scripts/run-pitr-recovery-lab.py --run \
  --evidence /protected/verification/a-new-pitr-run
```

Choose a new evidence directory and an ordinary non-root account. The launcher
selects only new private `/var/tmp/noc-pitr-*` clusters and loopback ports,
freezes the recovery dependencies, and retains private directories if owned
cleanup cannot be established. These are disposable lab commands.
