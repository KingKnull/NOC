# Encrypted backup storage and independent key recovery

[Publication-bound physical admission](reports/ROADMAP-PHYSICAL-PROOFS.md#publication-bound-admission--installed001)
now requires signed base/archive/reference/inspection plus retained-byte/replay
binding. Actual four-target/CLI acceptance passes; fresh physical authority/
content/holds/original review and same-transaction quarantine remain required.
Existing logical domains and no-release semantics remain separate.

16 November [encrypted physical publication/extraction](reports/ROADMAP-PHYSICAL-PROOFS.md#encrypted-physical-publication-and-extraction--runtime-resume-installed003)
passes fresh PG17.12 installed003: eight required events/zero skips, four signed
target pairs,54 CLI outcomes,277 frozen Go events/three declared live skips,
532 source identities/300 artifact hashes/18 signatures/16 log prefixes and
owned cleanup. Bounded archive IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical/
DEP-012/G4 remains IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE. [Current evidence](../artifacts/verification/physical-archive-runtime-resume-20261116/summary.json)
supersedes pending-run navigation below. Earlier ignored evidence was absent after
runtime replacement; historical claims are not currently revalidated. Fresh001/002
version failures stay FAILED. Next: mandatory publication-bound reference/inspection
and fresh current-authority/content/holds/original physical review through quarantine.
Private plaintext staging remains sensitive; production/Sanad acceptance stays open.

15 November [physical PostgreSQL/WAL lab](reports/ROADMAP-PITR-RECOVERY.md)
uses the existing GnuPG/storage-key implementation to protect and recover actual
base/WAL bytes through a separate private test-key copy; wrong key/digests/base
and WAL tamper fail. Its ciphertext and unsigned inventory are lab evidence,
not this signed logical storage-manifest format. Same-host file copies do not
establish independent vault/custody or commissioned production PITR.

15 November current admission requires every migration001–030. Genuine encrypted
SQL restoration/recovered key copies pass in [current database acceptance](reports/ROADMAP-RECOVERY-CLI.md)
and [coordinated platform recovery](reports/ROADMAP-MULTISTORE-RECOVERY.md),
including wrong/missing keys and altered ciphertext denial. Their same-host
private custody does not establish production/offline immutable key custody.
Historical14 November schema021 versus020 incompatibility and evidence remain
in [schema compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md).

Schema 020 now implements an encrypted storage layer for [signed logical backups](BACKUP_AND_RESTORE_PROOFS.md). It uses trusted local GnuPG tools to create standard OpenPGP symmetric AES256 files, verifies a decrypt-to-hash round trip, and binds the ciphertext, recovery key identity and original signed snapshot in a separately signed storage manifest. Database restoration and operational release remain separate recovery gates.

The implementation uses GnuPG rather than a custom encryption algorithm/container. Storage manifests retain the existing Ed25519 recovery-proof signature format with a distinct `noc.encrypted-backup-manifest` domain. No database migration or runtime API permission is added.

The [current recovery review](RECOVERY_REVIEW.md) binds this signed storage manifest to the independently verified original backup and restore inspection. Review verifies metadata identity; actual ciphertext integrity/decryption, independently recovered key copies and protected custody still require this storage workflow and host qualification.

## Prepare tools and independent keys

Use Linux, trusted GnuPG 2.4 (`gpg`, `gpgconf`, `gpg-agent`) and PostgreSQL 17 tools. GnuPG needs permission to create a local Unix agent socket. The Dockerfile installs GnuPG and PostgreSQL client 17 and gives UID/GID 10001 an explicit service identity; image build/operation still require qualification on the deployment host.

Generate a storage key in separately protected custody:

```bash
./bin/nocctl backup-keygen --output /independent-custody/new-storage-key
./bin/nocctl backup-key-info --storage-key /independent-custody/new-storage-key
```

Key generation uses 256 cryptographically random bits encoded as 64 lowercase hex characters plus a newline. The file is private 0600, synchronized and never overwritten. Key loading rejects symlinks, nonregular/oversized files, group/other permissions and invalid encoding. `backup-key-info` prints a domain-separated key identifier, not the secret. Signing keys and storage keys use different file formats and purposes.

Keep independently recoverable copies in the organization's offline vault or approved key-recovery process, outside ordinary backup/application administration. Record the key identifier and its owner/recovery procedure. Test loading a recovered copy with the original unavailable. Import only a full-entropy key from the approved generator or equivalent source; the loader validates encoding/permissions, not how an externally supplied key was generated.

Storage key ownership is essential: losing the key makes the ciphertext unrecoverable. Retained or held backups require their recovery keys throughout the approved custody period. Private key files are a local access control, not proof of separate-host or immutable custody.

## Protect an independently verified logical backup

Capture and independently seal the original logical snapshot using [the backup procedure](BACKUP_AND_RESTORE_PROOFS.md). Provide its trusted public signing key and independently expected **original** manifest digest:

```bash
./bin/nocctl backup-protect --directory /protected/backups/original-snapshot \
  --backup-key /independent-trust/backup-public.pem \
  --expected-backup-sha256 EXPECTED_ORIGINAL_BACKUP_MANIFEST_SHA256 \
  --storage-key /independent-custody/new-storage-key \
  --output-directory /protected/encrypted/new-bundle \
  --reason 'Approved encrypted backup custody' \
  --gpg-bin /usr/bin --pg-bin /usr/lib/postgresql/17/bin
```

The original manifest must pass signature/digest validation and the actual plaintext archive must match its original hash/size/custom-format TOC. Protection exclusively reserves a new private 0700 output directory, encrypts to a 0600 `database.dump.gpg`, then decrypts that file to a bounded hash stream and compares the complete recovered bytes to the original signed archive. The encrypted bundle publishes no plaintext archive. Only after the round trip succeeds are the exact original `backup-manifest.json` and new `storage-source.json` published as completion metadata.

`storage-source.json` binds storage/backup/installation identities, schema, original signed manifest digest, original archive hash/size, ciphertext hash/size, encryption profile, storage-key identifier, protection clock/UID and reason. It is an unsigned capture artifact until independently reviewed and sealed. The original plaintext backup remains subject to its approved storage/retention policy; protection does not remove source evidence or expire backups.

## Independently seal and verify the encrypted bundle

The reviewer uses independent original-backup trust and a recovered storage-key copy. Sealing repeats actual ciphertext verification and decryption/hash comparison before signing:

```bash
./bin/nocctl backup-storage-seal --directory /protected/encrypted/new-bundle \
  --backup-key /independent-trust/backup-public.pem \
  --expected-backup-sha256 EXPECTED_ORIGINAL_BACKUP_MANIFEST_SHA256 \
  --storage-key /independent-recovery/storage-key-copy \
  --key /independent-signing/storage-private.pem \
  --output /protected/encrypted/new-bundle/storage-manifest.json \
  --gpg-bin /usr/bin

./bin/nocctl backup-storage-verify --directory /protected/encrypted/new-bundle \
  --key /independent-trust/storage-public.pem \
  --expected-sha256 EXPECTED_STORAGE_MANIFEST_SHA256 \
  --backup-key /independent-trust/backup-public.pem \
  --storage-key /independent-recovery/storage-key-copy \
  --gpg-bin /usr/bin
```

The expected storage-manifest digest must come from independent custody. Its trusted signature carries the exact expected original-backup digest; the separate trusted original-backup public key must still authenticate the carried backup manifest. An optional `--expected-backup-sha256` on verification/decryption adds a further independent comparison and fails if it differs. An unsigned source, bundled untrusted public key or self-computed digest does not replace these trust inputs.

Checks reject signature/domain/clock changes, duplicate/unknown fields, different installation/backup/archive bindings, wrong storage keys, changed ciphertext and size/budget violations before treating recovery as successful. The commands verify the entire decrypted archive as well as the ciphertext. Verification writes no recovered plaintext file and does not inspect a target database.

## Recover a private plaintext bundle

Prepare an isolated recovery host with protected scratch storage, ordinary application/ingress/paging services disabled and an independently recovered key. Then run:

```bash
./bin/nocctl backup-decrypt --directory /protected/encrypted/new-bundle \
  --key /independent-trust/storage-public.pem \
  --expected-sha256 EXPECTED_STORAGE_MANIFEST_SHA256 \
  --backup-key /independent-trust/backup-public.pem \
  --storage-key /independent-recovery/storage-key-copy \
  --output-directory /protected/recovery/new-plaintext-bundle \
  --gpg-bin /usr/bin --pg-bin /usr/lib/postgresql/17/bin
```

Recovered plaintext stays in a private staging file until GnuPG's integrity/completion checks, original signed archive hash/size/header, ciphertext binding and PostgreSQL archive TOC all pass. Late tool or integrity failure removes the staging file and known partial output files; it publishes no `database.dump` or completion metadata. Existing output directories are never overwritten. Successful recovery carries the exact original signed manifest bytes and original source metadata into the new private bundle.

Restore the recovered archive into a separate empty target and run the existing `restore-check` before quarantine/commissioning changes. Then use the current [installation/workspace manifest](BACKUP_AND_RESTORE_PROOFS.md), [quarantine/access reconciliation](RECOVERY_QUARANTINE.md) and [original deletion/control/hold/ledger reconciliation](RECOVERY_EVIDENCE.md). Encryption or successful decryption does not make the restored snapshot's access/deletion state current and does not release quarantine.

Standard GnuPG tools can decrypt the OpenPGP file if the CLI is unavailable. Any manual recovery must use private staging, require successful integrity/completion, authenticate both signed manifests and compare the entire original archive hash/size/TOC before accepting the output. Avoid passing storage secrets in shell arguments, environment values or logs.

## Tool isolation, integrity and limits

Every GnuPG operation creates a fresh private temporary home, supplies the storage key through a private file descriptor, disables ordinary configuration, symmetric-key cache and automatic key retrieval, and streams data through stdin/stdout. It never uses the operator's ordinary keyring. Cleanup stops only the agent associated with that newly reserved home and removes its temporary files. Local logs are suppressed; a bounded machine-status stream must attest to AES256, integrity protection and complete success. Decryption requires `DECRYPTION_INFO` for AES256/MDC, `GOODMDC` and `DECRYPTION_OKAY`; error, unprotected, wrong-cipher and unexpected asymmetric/signature statuses fail. Cryptographic packet processing stays in GnuPG.

The encryption profile uses AES256, standard OpenPGP MDC integrity, no compression, iterated salted SHA256 string-to-key derivation and the maximum standard GnuPG encoded iteration count. Ed25519 signatures independently bind SHA256 ciphertext and plaintext fingerprints. This is the implemented supported profile; algorithm/key rotation must create a new encrypted bundle and independently signed expected digest.

Plaintext is bounded by the signed logical archive size (at most 1 TiB); ciphertext allows bounded packet overhead (at most `MaxArchiveBytes + MaxArchiveBytes/256 + 1 MiB`). Artifacts retain the 16 MiB limit. Status capture is capped at 512 KiB and continues draining to avoid pipe deadlocks; operation contexts and subprocess/descriptor waits are bounded. Large backup processing consumes I/O for encryption, round-trip verification and later recovery. These bounds are not measured capacity or recovery objectives.

Filesystem deletion does not establish secure erasure on SSDs, snapshots or underlying storage. Use approved encrypted scratch/storage and retained-key policy. Immutable protected storage, off-site custody/access separation, media/key destruction, identity/vault/configuration recovery, PITR, complete held-content recovery and independent operational release remain deployment/release work.

## Verification and production gates

Go tests cover private key generation/import/copy/reload, overwrite/permission/symlink denial, signature/clock/domain/provenance, complete key/manifest/installation/archive binding, ciphertext and plaintext changes, bounded streams, descriptor/tool-home isolation and cleanup after late failures. The storage pipeline tests use a clearly labeled reversible **transport stub**, not an encryption implementation. They establish application handling and publication behavior, not GnuPG cryptographic success.

The offline CLI smoke uses OpenSSL Ed25519 to sign labeled synthetic manifests and checks interoperability with the Go verifier, independent digests, tamper/key rejection, changed ciphertext, output refusal/cleanup, key-copy loading and stdout redaction. It invokes no genuine GnuPG encryption and no database restore.

```bash
python3 scripts/smoke-storage-artifacts.py
cd backend
NOC_TEST_GPG=1 go test -race ./internal/recovery -run TestStorageLiveGnuPG
NOC_TEST_GPG=1 go test -race ./internal/recovery \
  -run TestBackupLivePGXExportedSnapshotRestoreAndTamper
```

The second Go command also requires `NOC_TEST_ADMIN_URL` for a dedicated authorized test PostgreSQL server. Its encrypted-key-recovery subtest creates real encrypted storage, removes the original key file, reloads an independent copy, recovers the real custom-format snapshot, and supplies it to the existing disposable database restore/full-fingerprint comparison. `TestStorageLiveGnuPGIndependentKeyRecoveryAndIntegrity` separately tests the genuine GnuPG stream/recovered key and damaged-packet denial.

Both genuine GnuPG and live database qualification remain unverified here. The authoring environment's disposable agent probe fails Unix socket binding with `Operation not permitted`; no successful cryptographic round trip is claimed. These tests are explicitly skipped unless their required test settings are supplied. See [verification evidence](../artifacts/verification/summary.json), [build status](BUILD_STATUS.md) and [AC-19/AC-36](TESTING_AND_ACCEPTANCE.md).
