# Complete current-content recovery snapshots

15 November current capture/restore admission requires every migration001–030.
[Installed SQL acceptance](reports/ROADMAP-INSTALLED-LOOP.md) and
[coordinated platform recovery](reports/ROADMAP-MULTISTORE-RECOVERY.md) pass
real encrypted SQL restoration, complete pre-quarantine fingerprint comparison,
changed-content denial and newer trusted access/hold reconciliation. Their
bounded same-host scopes do not establish operational release. Historical14
November schema021 versus020 incompatibility remains in
[schema compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md).

Schema 020 adds a complete logical archive whose exact exported PostgreSQL snapshot is checked against independently signed current installation/workspace checkpoints. The archive contains all raw supported public-table data, including incident bodies and restricted notes. Checkpoint metadata and held target IDs alone cannot recover that content. Recovery review format 3 now requires this archive provenance and its independently signed full restored-data inspection.

This is recovery at the captured snapshot, not recovery of later unarchived commits. It implements another gate for F-031/F-032/F-044 and AC-19/AC-36; it does not qualify production recovery or release quarantine. See [the backup fingerprint contract](BACKUP_AND_RESTORE_PROOFS.md), [encrypted storage](ENCRYPTED_BACKUP_STORAGE.md) and [recovery review](RECOVERY_REVIEW.md).

## Capture and separately authenticate the complete source

First capture and independently seal every current [workspace checkpoint](PROTECTED_EVIDENCE.md) and the complete [installation census](BACKUP_AND_RESTORE_PROOFS.md). Include suspended and archived domains. Checkpoints must contain the current control/access/hold state and their original stored source must exist in the normal installation. A changed control or authority requires fresh capture/signing. Preserve expected digests and public keys separately from the installation and its backups.

Use private credential-file configuration, a complete trusted backup identity with explicit superuser/BYPASSRLS authority and trusted PostgreSQL17 tools. Capture requires a normal schema030 primary with all migrations001–030. A workspace-limited runtime identity cannot capture the installation.

These Bash arrays contain paths and independently recorded digests, never connection secrets:

```bash
noc_current_origins=(
  --installation-manifest /protected/installation-manifest.json
  --installation-key /trust/installation-public.pem
  --expected-installation-sha256 '<independently-recorded-installation-digest>'
  --checkpoint-directory /protected/current-workspace-checkpoints
  --checkpoint-key /trust/checkpoint-public.pem
)
export NOC_BACKUP_URL_FILE=/run/credentials/nocctl/backup-url

bin/nocctl preservation-capture "${noc_current_origins[@]}" \
  --directory /protected/backups/current-content \
  --reason 'Preserve complete current operational and held evidence' \
  --pg-bin /usr/lib/postgresql/17/bin
```

Capture authenticates the complete indexed checkpoint inputs before database connection. Inside one repeatable-read exported snapshot it checks the complete workspace census, exact current checkpoint/source/access/lifecycle bindings, physical/raw policy/hold/run/history/ledger/deletion state and protective target existence. Pending-release holds remain protective. It fingerprints every supported raw table, then passes that same snapshot to actual `pg_dump`. A later committed note update is outside this archive.

The directory must be new. Capture reserves it with mode 0700, synchronizes/verifies its 0600 `database.dump`, publishes validated `preservation-source.json`, then publishes `backup-source.json` as the final completion marker. Failure removes known partial files and the empty reserved directory. Collectors cannot rewrite the original fingerprint/census slices. Checkpoint and installation capture clocks are bounded against backup start, with the existing five-minute clock tolerance; a long dump cannot make future checkpoint assertions eligible.

Separately seal the original backup, then its current-content provenance using a separate signer:

```bash
bin/nocctl backup-seal --directory /protected/backups/current-content \
  --key /offline/backup-private.pem \
  --output /protected/backups/current-content/backup-manifest.json \
  --pg-bin /usr/lib/postgresql/17/bin

noc_content_backup=(
  --backup-manifest /protected/backups/current-content/backup-manifest.json
  --backup-key /trust/backup-public.pem
  --expected-backup-sha256 '<independently-recorded-backup-digest>'
)

bin/nocctl preservation-seal "${noc_current_origins[@]}" "${noc_content_backup[@]}" \
  --directory /protected/backups/current-content \
  --key /offline/preservation-private.pem \
  --output /protected/preservation-manifest.json \
  --pg-bin /usr/lib/postgresql/17/bin

bin/nocctl preservation-verify "${noc_current_origins[@]}" "${noc_content_backup[@]}" \
  --directory /protected/backups/current-content \
  --manifest /protected/preservation-manifest.json \
  --key /trust/preservation-public.pem \
  --expected-sha256 '<independently-recorded-preservation-digest>' \
  --pg-bin /usr/lib/postgresql/17/bin
```

Preservation format 1 uses scope `complete_current_installation_snapshot_bound_to_workspace_checkpoints`, signed manifest kind `noc.current-content-backup-manifest`, complete original backup metadata, an independently expected backup-manifest digest and every current installation/checkpoint witness. Sealing/verification also execute descriptor-bound actual archive hash/size/TOC checks. They do not rerun source inspection. A signature authenticates an independently trusted assertion; a manually signed fixture is not proof of an actual capture.

## Protect, recover and inspect before quarantine

Protect this exact archive through the [encrypted-storage procedure](ENCRYPTED_BACKUP_STORAGE.md), maintain separate recoverable keys and protected manifest custody, then verify genuine decryption with an independently recovered key. Copy its signed origins/checkpoints through separately trusted custody. Ordinary private files and signatures do not by themselves establish immutable storage, key recoverability or authorized custody.

On a separate isolated PostgreSQL 17 target, perform actual complete `pg_restore` before any application, ingress, paging or commissioning activity. Use private PostgreSQL service/credential configuration and the documented single-transaction/error-stop/no-owner/no-privileges restore profile. Database/cluster identity separation alone cannot establish host/network isolation. There is no automatic restore command.

The full-content inspection must happen **before quarantine**. It compares the actual restored installation, full workspace census, schema and every original raw table fingerprint against this selected signed archive, including restricted bodies and audiences. Quarantine intentionally changes those tables and prevents an original full-snapshot comparison afterward.

```bash
noc_preservation_origin=(
  --preservation-manifest /protected/preservation-manifest.json
  --preservation-key /trust/preservation-public.pem
  --expected-preservation-sha256 '<independently-recorded-preservation-digest>'
)
export NOC_RECOVERY_URL_FILE=/run/credentials/nocctl/recovery-url

bin/nocctl preservation-restore-check \
  "${noc_current_origins[@]}" "${noc_content_backup[@]}" "${noc_preservation_origin[@]}" \
  --directory /protected/backups/current-content \
  --output /protected/preservation-restore-source.json \
  --pg-bin /usr/lib/postgresql/17/bin

# After the independent inspector has reviewed the actual check and origins:
bin/nocctl preservation-restore-seal \
  "${noc_current_origins[@]}" "${noc_content_backup[@]}" "${noc_preservation_origin[@]}" \
  --source /protected/preservation-restore-source.json \
  --key /offline/preservation-inspector-private.pem \
  --output /protected/preservation-restore-manifest.json

bin/nocctl preservation-restore-verify \
  "${noc_current_origins[@]}" "${noc_content_backup[@]}" "${noc_preservation_origin[@]}" \
  --manifest /protected/preservation-restore-manifest.json \
  --key /trust/preservation-inspector-public.pem \
  --expected-sha256 '<independently-recorded-preservation-restore-digest>'
```

The signed inspection kind is `noc.current-content-restore-manifest`. It binds preservation and installation digests to the original actual `RestoreCheck`, with `current_snapshot_verified=true` and `release_supported=false`. The check command authenticates the actual archive and reads the complete target. Sealing/verification authenticate assertions/origins without re-executing the database inspection, restore or encryption. Every command has a 30-minute deadline, bounded inputs and private exclusive output.

## Carry the same actual inspection into recovery review

The independently signed original restore manifest must contain the **exact same** `inspection` object from the full-content check: identity, target, clocks, actor and all fields. Do not assign a new ID or replace it with another target's inspection. Extract that generated object into a new private file, without altering its fields:

```bash
python3 - <<'PY'
import json, os
with open('/protected/preservation-restore-source.json') as source:
    inspection = json.load(source)['inspection']
descriptor = os.open('/protected/restore-check.json', os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
with os.fdopen(descriptor, 'w') as output:
    json.dump(inspection, output, indent=2)
    output.write('\n')
    output.flush()
    os.fsync(output.fileno())
PY

bin/nocctl restore-check-seal "${noc_content_backup[@]}" \
  --source /protected/restore-check.json \
  --key /offline/restore-inspector-private.pem \
  --output /protected/restore-manifest.json
```

Then quarantine and reconcile access/deletion/control/hold/history/ledger evidence for every indexed workspace. Follow [the recovery-review procedure](RECOVERY_REVIEW.md), adding independent preservation and preservation-inspection manifest/key/digest inputs. Format 3 rejects absent, fabricated, changed or unrelated content origins before database connection or offline review publication. The current target's unaffected raw operational tables must still match the original complete archive; a fresh signed-review check rejects later target drift. Review and successful verification leave quarantine in place.

Legacy review formats 1 and 2 are rejected. Recapture format 3 through the full procedure; changing JSON fields or re-signing an old source cannot substitute for actual capture/restore evidence. This preservation increment introduced no migration. The current migration set ends at 021; Go recovery tooling remains bound to 020, as described in the [compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md).

## Limits and verification

If a protected record is absent or altered relative to the suitable complete archive, inspection fails. Restore that complete archive into a new isolated target and repeat inspection. There is no supported partial merge into a live or quarantined target. If only an older archive exists, metadata cannot manufacture missing newer content. Capture-point age, archive lag and source loss must be measured and handled as explicit recovery-point/RPO failures.

Go/race checks exercise independent signature/domain/digest/private provenance, complete census/archive/checkpoint binding, clocks, publication, collector aliasing, full inspection assertions and mandatory review origins. Standalone PostgreSQL SQL demonstrates that unchanged held incident/note IDs cannot hide changed raw bodies or restricted audiences. CLI/OpenSSL tests use signed metadata fixtures; the preservation smoke additionally uses a labeled synthetic archive and descriptor TOC stub. These checks do not prove real backup/restore, encryption, held recovery or custody.

`TestPreservationLivePGXCurrentHoldsSharedSnapshotRawRestoreAndTamper` implements a disposable actual PostgreSQL two-workspace capture/restore test with a concurrent later note commit, stale-authority rejection, full raw restored-note/audience verification and subsequent body-tamper rejection. It uses trusted-owner seeded hold fixtures, not the full operator hold workflow. It is explicitly skipped without `NOC_TEST_ADMIN_URL`; it runs no encryption. The separate genuine-encryption and complete live recovery exercises remain independently gated.

Full production recovery still requires actual permitted-host exercises, protected external custody, genuine encryption/key recovery, live qualification of the implemented [original row/history preservation](ORIGINAL_ROW_PRESERVATION.md) across quarantine/reconciliation, PITR and external identity/configuration/secrets recovery, independently approved operational release and measured RPO/RTO. No release command is implemented. See [build status](BUILD_STATUS.md) and [acceptance gates](TESTING_AND_ACCEPTANCE.md).

Format 3 also requires a second isolated read-only reference restored from this same complete archive. Configure `NOC_REFERENCE_URL_FILE` and follow [exact original-row comparison](ORIGINAL_ROW_PRESERVATION.md). The reference retains its original contents while the operational recovery target is quarantined/reconciled. No new backup or preservation format is required.
