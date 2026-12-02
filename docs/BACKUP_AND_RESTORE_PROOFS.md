# Signed logical backups and complete installation manifests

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

16 November [physical base capture/admission](reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013)
adds a distinct vendor-verified physical-base domain, complete filesystem census,
lock-before-current-schema admission and three protected operator commands.
Installed013 qualifies actual product base capture and four target restores.
Encrypted physical publication/extraction/current-authority review remains open;
the logical workflow below retains its separate contracts and qualification.

16 November [ADR-034 physical proof increment](reports/ROADMAP-PHYSICAL-PROOFS.md)
adds distinct signed physical reference/inspection domains with complete
fingerprints and actual local process/log/directory identity, including exact
kernel boot/PID/start ticks and independently recorded startup clocks. Four separate
restored targets and a manual early-pause denial pass. These proofs retain
source cluster/database IDs; they are not admitted through this logical
workflow. Full physical archive/current-authority/content/holds/review
integration remains IN_PROGRESS; no proof releases quarantine.

Six [physical proof CLI commands](PHYSICAL_RECOVERY_OPERATOR.md) now pass24
actual positive commands/17 denials, three frozen component races and retained
byte rechecks. Full archive and current-authority/review integration remains open.

15 November [physical PostgreSQL/WAL acceptance](reports/ROADMAP-PITR-RECOVERY.md)
executes actual checksummed17.11 basebackup/encrypted WAL recovery into isolated
clones after source shutdown: four exact targets/full fingerprints, three
unreached-target refusals and timeline2 restart/RLS/SQL quarantine pass. The
unsigned physical lab bundle is separate from this signed logical workflow.
Physical database/cluster identities remain unchanged; the distinct-target
verifier below is not invoked or bypassed. Production physical artifact,
current-authority/review integration and accepted RPO/RTO remain open.

15 November compatibility check: current runtime, backup, restore and recovery
admission require the complete ordered migration set **001–030** through
`internal/dbschema`. [Current CLI/database qualification](reports/ROADMAP-RECOVERY-CLI.md)
and [installed recovery acceptance](reports/ROADMAP-INSTALLED-LOOP.md) execute
genuine encrypted PostgreSQL17 restore and current-schema checks. Their bounded
SQL evidence does not qualify external stores or operational release. Coordinated
SQL/metrics/log-store/journal/key recovery is tracked separately in
[ROADMAP-MULTISTORE-005](plans/ROADMAP-MULTISTORE-RECOVERY.md).

Historical 14 November compatibility check: migrations then ended at021 while
Go checks still required020. That mismatch was a blocker at the time; retain its
original evidence in [schema compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md).

The schema 020 implementation adds snapshot-consistent logical backup capture, independently signed manifests, archive verification, read-only restored-data inspection and a complete current installation checkpoint census. These provide review artifacts for recovery. They do not authorize operational release. The existing [quarantine](RECOVERY_QUARANTINE.md) and [evidence reconciliation](RECOVERY_EVIDENCE.md) fences remain in force.

[Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) adds current checkpoint validation inside the actual exported backup snapshot and separate full restored-data inspection. [Recovery review format3](RECOVERY_REVIEW.md) requires that content provenance, exact independently signed original inspection and all-workspace reconciliation. Original full inspection must happen before quarantine. The linked controlled labs establish their declared restoration scope; independent custody, complete production recovery and release remain unfinished.

## Capture a logical snapshot

Use trusted PostgreSQL 17 tools and a complete local backup identity. Set `NOC_BACKUP_URL_FILE` to a protected local credential file. Capture requires a normal schema030 primary with every migration001–030, table access and superuser or explicit `BYPASSRLS`, plus access to installation admission and cluster metadata. A runtime identity with workspace RLS is insufficient.

```bash
./bin/nocctl backup-capture --directory /protected/backups/new-capture \
  --pg-bin /usr/lib/postgresql/17/bin
```

The destination must be new. Capture reserves a private 0700 directory and creates a 0600 custom-format `database.dump`. One repeatable-read transaction holds normal-installation admission, exports a PostgreSQL snapshot and fingerprints every supported public application table. `pg_dump` imports that same snapshot. Concurrent later commits therefore do not become part of the backup. `backup-source.json` is published last, after archive synchronization/verification and snapshot commit, as the completion marker. Failed captures remove their known partial files and the empty reserved directory; existing destinations are never overwritten.

The source records persistent installation identity, capture identity/actor/clocks, database/schema version, cluster identity, PostgreSQL version, an observed WAL marker, archive byte hash/size, the complete workspace census and complete table/schema fingerprints. The WAL marker is an observation, not a PITR recovery point.

## Sign and verify through independent custody

The independent reviewer checks the source and transfers the bundle through protected local custody to a trusted signing environment. The signing key and expected manifest digest must be maintained separately from the application and its restored database. Ordinary private files alone do not establish immutable custody.

```bash
./bin/nocctl backup-seal --directory /protected/backups/new-capture \
  --key /protected/signing/recovery-private.pem \
  --output /protected/backups/new-capture/backup-manifest.json \
  --pg-bin /usr/lib/postgresql/17/bin

./bin/nocctl backup-verify --directory /protected/backups/new-capture \
  --key /independent-trust/recovery-public.pem \
  --expected-sha256 EXPECTED_MANIFEST_SHA256 \
  --pg-bin /usr/lib/postgresql/17/bin
```

Sealing checks the actual archive hash, byte count and custom-format table of contents before publishing the signed manifest. Verification requires the independently expected SHA256 of the exact signed envelope and the trusted Ed25519 public key, then verifies the actual archive. The commands use a hash-bound descriptor for `pg_restore --list`. Listing executes no restore. Duplicate JSON keys, unknown fields, wrong artifact domains, altered hashes/signatures, invalid clocks, incomplete/duplicate/unordered censuses and bounded-size violations are rejected. Signed source clocks are bound to signing clocks. Private artifact publication is exclusive and synchronized.

A signer must independently assess the captured source. A valid signature on a manually constructed source establishes signer approval of those bytes; it does not establish that a database capture actually occurred. `backup-verify` authenticates archive bytes and provenance; it does not inspect a restored target.

## Inspect an independently restored target

Prepare an empty PostgreSQL 17 target with matching encoding/locale and required policy roles. Restore on an isolated host/network with application, ingress and paging services disabled. Rehearse `pg_restore --single-transaction --exit-on-error --no-owner --no-privileges` using private local credentials. The CLI implements inspection, not an automatic restore command.

Keep the target isolated before inspection: the original snapshot includes sessions, source tokens, jobs and active workspace state. A different database name or cluster identifier alone does not prove host/network isolation.

Set `NOC_RECOVERY_URL_FILE` to a protected credential for the isolated target and run:

```bash
./bin/nocctl restore-check --directory /protected/backups/new-capture \
  --key /independent-trust/recovery-public.pem \
  --expected-sha256 EXPECTED_MANIFEST_SHA256 \
  --output /protected/review/new-restore-check.json \
  --pg-bin /usr/lib/postgresql/17/bin
```

The target inspection uses a PostgreSQL read-only repeatable-read transaction. It requires a complete identity, matching persistent installation/schema, a distinct target database or cluster, exact workspace census and exact schema/table fingerprints. Output explicitly reports `data_verified=true`, `restore_executed=false` and `release_supported=false`. It publishes no sessions, tokens or row bodies.

Run this check **before quarantine or any commissioning writes**. Quarantine intentionally changes sessions, credentials, jobs and workspaces, invalidating original snapshot equality. Then apply [durable quarantine](RECOVERY_QUARANTINE.md), [restrictive access reconciliation](RECOVERY_QUARANTINE.md) and [original inventory/control/hold/ledger reconciliation](RECOVERY_EVIDENCE.md) using current independently trusted workspace checkpoints. A successful original snapshot check does not make an old backup's access or deletion state current.

## Capture the complete current installation checkpoint census

Capture and independently seal a current [retention checkpoint](PROTECTED_EVIDENCE.md) for every workspace, including suspended and archived workspaces. Put each signed checkpoint in `CHECKPOINT_DIRECTORY/WORKSPACE_UUID.json`. Supply a separately protected index with current expected checkpoint digests:

```json
{
  "schema_version": 1,
  "workspaces": [
    {
      "workspace_id": "10000000-0000-4000-8000-000000000001",
      "checkpoint_sha256": "CURRENT_EXPECTED_SIGNED_CHECKPOINT_SHA256"
    }
  ]
}
```

The example digest is a placeholder; a real digest is 64 lowercase hexadecimal characters. Every index entry must be independently verified against the same trusted checkpoint public key. The normal source installation must still be available for current-state capture.

```bash
./bin/nocctl installation-capture --directory /protected/checkpoints \
  --index /independent-trust/current-workspace-index.json \
  --key /independent-trust/checkpoint-public.pem \
  --reason 'Current complete recovery baseline' \
  --output /protected/review/new-installation-source.json

./bin/nocctl installation-seal \
  --source /protected/review/new-installation-source.json \
  --key /protected/signing/recovery-private.pem \
  --output /protected/review/new-installation-manifest.json

./bin/nocctl installation-verify \
  --manifest /protected/review/new-installation-manifest.json \
  --key /independent-trust/recovery-public.pem \
  --expected-sha256 EXPECTED_INSTALLATION_MANIFEST_SHA256
```

Capture authenticates every checkpoint before connecting. One complete repeatable-read database census must exactly match the index: missing and extra domains fail. The capture executes SELECTs and shared admission locks without changing database records; PostgreSQL requires a writable transaction for those locks. Original stored capture bytes/metadata must match each signed checkpoint. Current workspace state/version/name/archive floor, memberships/credential flags, retention policies/holds/runs, history and original deletion ledger must match. Physical control IDs/versions/sequences are checked separately from JSON. Unrelated event traffic may advance the operational cursor; a checkpoint from a future cursor fails. Changed authority or controls require recapturing and resealing that workspace checkpoint.

The installation source binds each workspace to its exact signed checkpoint digest, payload digest, capture identity/time, trusted key identity and source cursor. Its separate signature attests to the capture artifact. Verification alone does not establish that this census is still current or that any target completed reconciliation. No manifest, index, signing command or check releases quarantine.

## Supported fingerprints and bounds

Fingerprints cover all rows of ordinary public application tables, sorted by PostgreSQL JSON text under C collation, with table-domain separation and length framing. Duplicate rows preserve multiplicity. UTC/ISO clocks, exact floating-point output and hex bytes are normalized. Schema evidence binds encoding/locale, table/column definitions and collations, constraints, indexes/options, RLS/policy role names, trigger definitions/enabled state, view definitions/options, function definitions and supported enum/domain definitions.

Owners/ACLs are intentionally excluded for `--no-owner --no-privileges` restoration. Runtime role grants require independent commissioning after review. External dependency binaries, identity/vault state and installation secrets outside application tables are not covered.

Capture rejects unsupported objects rather than sampling: additional application schemas, partitioned/foreign/materialized/sequence/manual-composite objects, large objects, nonstandard extensions, event triggers, inheritance, custom collations/operators/casts/languages/search objects, foreign infrastructure and logical publications/subscriptions. This is a supported application-schema fingerprint, not a general PostgreSQL forensic inventory.

Current hard limits: 1,000 workspaces, 256 ordinary tables, 10 million rows and 256 GiB of aggregate canonical row text; 16 MiB per row/schema/artifact; 1 TiB archive; 64 MiB of aggregate installation checkpoint files. A limit breach fails the complete capture, never returns partial success. These are safety bounds, not measured capacity. Full-table sorting/fingerprinting consumes database I/O and temporary storage; schedule and measure backup impact on the intended host.

The capture archive is private **plaintext**, including sensitive database records. The [encrypted storage layer](ENCRYPTED_BACKUP_STORAGE.md) implements standard-tool encryption, separately signed ciphertext/key binding and private recovery; its genuine GnuPG round trip and SQL restore pass in the15 November controlled lab linked above. Protected custody and independently recoverable keys remain deployment requirements. Separate-host restore, PITR, protected immutable custody, held-content recovery across missing snapshots, external identity/secrets backup, actual RPO/RTO and independent portfolio review/release remain incomplete.

## Verification

The recovery proof/row hash/archive tests exercise signature trust/domain/clock binding, provenance mutation, count/order/budget failures, descriptor handling, archive hash/size/header denial, cancellation and exclusive publication. PostgreSQL standalone tests execute the actual schema/unsupported/normalization SQL and verify sensitivity to policy roles, trigger state, collation, index, RLS, view and type changes. Standalone mode does not prove pgx/RLS runtime behavior.

`TestBackupLivePGXExportedSnapshotRestoreAndTamper` implements a real exported-snapshot capture with a concurrent later source commit, custom archive restore into an empty disposable target, signed full-fingerprint comparison and altered-target denial. `TestInstallationLivePGXCensusStoredCaptureAndCurrentAccess` implements complete census/stored capture checks and missing-domain/current-access rejection. Both are explicitly skipped without `NOC_TEST_ADMIN_URL`; the linked15 November reports retain their actual executed controlled-lab results separately from the original authoring environment. See [verification records](../artifacts/verification/summary.json) and [acceptance gates](TESTING_AND_ACCEPTANCE.md).

```bash
python3 scripts/smoke-recovery-artifacts.py
cd backend
go test -race ./internal/recovery ./internal/platform \
  -run 'Test(BackupLive|InstallationLive|RecoveryLive)'
```

The CLI smoke uses a labeled synthetic installation source for offline signing/denial paths. It executes no database capture or restore. Disposable live tests require a dedicated authorized test server and trusted local PostgreSQL 17 tools, create their own databases, validate resolved targets before writes and clean them up afterward.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is mandatory in recovery review format3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Earlier format1/2 review artifacts require genuine recapture through this procedure.

Historical authoring evidence for that increment covered standalone SQL and
bounded metadata/CLI checks; schema021 versus020 was then unresolved. The current
schema030 and actual encrypted SQL/pgx qualification are the separate15 November
records linked at the top. They do not certify PITR, external dependency/key
custody, measured recovery objectives or operational release.

## Database audit qualification boundary — 2 December 2026

The [current audit](reports/DATABASE_AUDIT.md) inventories schema043 with96
actual tables in an isolated PostgreSQL17.12 cluster. Its migration/replay/pool
checks are not a backup or restore test. The real bounded
[multi-store schema030 pilot](reports/ROADMAP-MULTISTORE-RECOVERY.md) restored77
SQL tables plus VM/VL/original/evidence cohorts; the
[physical/PITR pilot](reports/ROADMAP-PITR-RECOVERY.md) retains its own exact
versions and scope. These are implemented tested recovery paths, not a missing
feature, but neither qualifies the current96-table schema, live key custody,
HA or measured production RPO/RTO.

Current-schema restore, complete table/original/hold reconciliation, exact
supported deployed VM/VL backup mechanism, independent key/custody loss scenarios
and achieved RPO/RTO are **NOT_RUN** in this audit. Reuse this runbook and existing
quarantine/current-authority proofs in fresh disposable environments. Keep
normal operations fenced until required proofs pass. No production restore,
new backup schedule, destructive operation or recovery release was performed.

### Later Phase2 schema044 source

The [runtime-domain increment](reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md)
subsequently advances current source to044. Its populated043→044 upgrade and
full migration replay preserve all96 tables' retained rows and current recovery
ledger guards. These are SQL migration checks, **not backup or restore proof**.
The current-schema coordinated restore qualification gap remains open at044;
older signed artifacts and schema030 pilots are not relabelled.

### Later paging schema046 source — 2 December 2026

The [paging increment](reports/DATABASE_PAGING_BOUNDS.md) advances current source
to046. Populated043/044/045 upgrades/full replay preserve every original column
across96 tables; the new derived notification alert column is verified separately.
These are migration/SQL checks, **not backup/restore proof**. Full backups remain
schema-bound; read-only additive checkpoint planning is not an archive upgrade.
Coordinated046 recovery, production RPO/RTO/HA and custody qualification stay open.
Before live046 backfill/index execution, require a verified matching pre-change
backup, originals/keys, capacity/WAL/lock planning and approved recovery procedure.
No live backup schedule, restore, migration or recovery release was performed.

### Later log-work schema047 source — 2 December 2026

[DB-AUD-005](reports/DATABASE_LOG_WORK_PLANS.md) advances current source to047.
Populated043–046 upgrades/full replay preserve all original columns across96
tables; new047 changes add no table/column/payload rewrite. These are SQL/worker
checks, not backup/restore proof. Exact source/recovery admission and046 read-only
planning do not upgrade old full archives. Coordinated047 restore, RPO/RTO/HA and
custody remain unqualified.047 ordinary index scans/builds/WAL/locks still need
matching verified backup/originals/keys, reserve, measured maintenance budgets
and approved execution. No live backup schedule, migration, restore, recovery
release or operating service was changed by this increment.
