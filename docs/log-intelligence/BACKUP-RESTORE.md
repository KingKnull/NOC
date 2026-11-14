# Encrypted log backup and restore

Back up PostgreSQL receipts/configuration/audit, VictoriaLogs projections and the encrypted journal/evidence files as coordinated but distinct storage domains. The implemented journal backup copies encrypted original events, preserved acquisitions and protected quota state; it never exports a decryption or signing key. A journal-only restore does not establish complete application recovery or grant operational release.

## Journal backup contract

`Journal.ExportBackup(ctx,newDestinationDirectory)` validates/reconciles the source and holds the same interprocess journal lock as ingestion, deletion and evidence acquisition while copying the frozen file set. Each ciphertext file is privately and durably published. The canonical `manifest.json` is published last and lists every relative file path, exact byte length and SHA-256, sorted in deterministic order. The inventory has a domain-separated digest. The returned `JournalBackupManifest.ManifestSHA256` is excluded from the manifest itself and must be recorded independently in protected custody.

The destination and its parent must be approved private absolute directories; the final destination must be new. A destination within the active journal is rejected. Existing backup directories/files are never overwritten. Cancellation, full disk, missing/corrupt input or publication failure leaves an explicitly incomplete destination; absent/invalid final manifests cannot pass verification. Keep incomplete artifacts for inspection rather than labeling them successful backups.

`VerifyJournalBackup(ctx,directory,independentlyExpectedManifestSHA256)` requires the externally retained digest, canonical supported manifest, exact count/byte totals and inventory root. It checks every listed ciphertext file, rejects missing/changed/truncated files, duplicate/reordered paths, symlinks, traversal, special files and unlisted files/directories. It works offline without the decryption key, but ciphertext consistency does not independently verify plaintext originals; reopening the restored journal with the provisioned key performs authenticated original/evidence validation.

`RestoreJournalBackup(ctx,source,newDestination,expectedManifestSHA256,reserveBytes)` verifies the entire backup before creating a destination, copies and rechecks each ciphertext under bounded/cancellable I/O, retains a target disk reserve and synchronizes publication. It never replaces an active/existing journal. A failed restore remains incomplete and cannot authorize application startup. The journal key is provisioned separately using the existing recovery storage-key procedures.

The file inventory is bounded at 1,110,000 entries and the canonical backup manifest at 256 MiB. Evidence/event files retain their own read limits. Large backup/verification operations should run through the administration CLI on a qualified host with a declared memory/disk/time budget, rather than an unbounded operator HTTP request. Lock contention is cancellable for ingestion; accepted events must already meet the durable receipt/original contract before they are counted. Backup duration and ingestion interruption must be measured for the commissioned estate.

## Administrator procedure

1. Confirm the current source supports the backup/schema format and record workspace/site/source scope, storage-key reference and last known independent custody digest. Do not place the key in the artifact or operator export.
2. Pause log admission/evaluation/paging through approved platform controls. Drain/reconcile staged receipts and indexing attempts, and record a frozen receipt/index census. A successful journal lock alone does not freeze PostgreSQL or VictoriaLogs.
3. Capture the PostgreSQL backup and VictoriaLogs backup according to their commissioned tools, recording checkpoint/epoch and component versions. Export the matching journal/evidence snapshot into a new private backup directory.
4. Record the returned journal manifest digest and the PostgreSQL/backend digests through independent protected custody. Optionally sign the approved cross-component manifest offline using separately provisioned existing signing infrastructure.
5. Run independent journal verification and retain its result. Resume ordinary operation only after the admission/indexing reconciliation succeeds and the operator has recorded the backup boundary and actual lag/RPO.
6. For restore, verify trusted digests/signatures first and restore all components into isolated new targets. Keep the installation quarantined; restore-time identity revocation and current retention/hold evidence must be reconciled before operational release.
7. Restore the encrypted journal into a new private directory, provision the independently recovered key, and reopen it to validate AES-GCM envelopes, originals, evidence, quotas and interrupted publications. Wrong keys or corrupt state fail startup.
8. Compare restored PostgreSQL receipt IDs/projection hashes, journal identities/original hashes and VictoriaLogs visible projections against the frozen census. Missing originals, backend orphans, expired credentials and inconsistent restore points are blockers, not duplicate-success shortcuts.
9. Independently verify selected restored evidence against its original manifest/census and signing references. Exercise actual search and source replay in the isolated scope without creating real incidents/pages from historical backfill.
10. Obtain the existing platform's required recovery review/release after all component and current-authority proofs pass. Never point the active runtime at a partially restored directory or silently overwrite production configuration.

## Executed storage verification

`journal_backup_test.go` exercises actual encrypted export, independent manifest/file verification, no-overwrite restore and reopening originals plus preserved evidence with the correct key. Adversarial cases cover changed, missing, extra and symlinked files, invalid external digests, cancellation and invalid recursive destinations. The restored snapshot includes original binary bytes and exact structured integers.

Run:

```bash
cd backend
/usr/local/go/bin/go test -race ./internal/logintel -run 'Journal|Evidence' -count=1
```

These tests prove the bounded local filesystem artifact workflow. Live PostgreSQL/VictoriaLogs coordinated restoration, power-loss/storage-controller behavior, host-loss durability, separate-host key/custody recovery, PITR, backend native backup compatibility, large-estate duration and independently reviewed operational release remain separate qualification requirements. No production RPO/RTO or immutable-storage claim follows from the test suite alone.
