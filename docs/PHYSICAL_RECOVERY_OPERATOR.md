# Physical bases, encrypted archives and target proof commands

ROADMAP-PHYSICAL-007 / [ADR-034](decisions/PHYSICAL_RECOVERY_PROOFS.md).
The existing `nocctl` captures signed physical bases, publishes and extracts
encrypted archives, and captures signed proofs over separately restored targets.
Archive commands write new protected staging files; operators control later
server startup and isolation. No command promotes a server, reconciles current
authority or releases quarantine. Full current-authority/content/holds/physical
review remains in progress; [logical recovery admission](BACKUP_AND_RESTORE_PROOFS.md) retains
its distinct database/cluster contract.

The supported inspection profile is Linux, same host, canonical private owned
directories, explicit IPv4 loopback PostgreSQL17, checksums and text stderr logs.
Configure an explicit time/name/timeline/inclusivity target with pause action,
disabled archiving and no streaming connection. Inspect before commissioning
writes. Keep application, ingress and paging isolated; the recovered database
still contains old operational authority. The declared original endpoint must
refuse connections before and after capture; that observation does not prove
durable fencing. Complete migration001–030 and full RLS-visible read access are
required. Kernel boot/PID/start ticks and live startup-child stop/pause logs bind
actual inspection. Trusted host/database administrators are an assumption.

All inputs, including public keys and connection URLs, must be bounded regular
same-owner private files at canonical absolute paths. Keep output in a same-owner
0700 directory; an existing output is refused. These commands use
`--connection-file` and bypass deployment-wide secret environment loading.
Credentials never belong in command-line arguments or retained reports.

Prepare a protected reference request in a new private review directory. The
following is a template: replace each placeholder with observed or independently
reviewed values and the actual required target timeline, then protect it as0600.
The request is a source declaration, not a product backup-publication manifest.

```json
{
  "schema_version": 1,
  "kind": "noc.physical-reference-request",
  "origin": {
    "directory": "/protected/original-postgresql",
    "endpoint": "127.0.0.1:5432",
    "cluster_id": "ACTUAL_NUMERIC_SYSTEM_IDENTIFIER",
    "installation_id": "ACTUAL_INSTALLATION_UUID",
    "database": "ACTUAL_SOURCE_DATABASE"
  },
  "target": {
    "kind": "time",
    "value": "ACTUAL_UTC_RFC3339_TIME_AT_MICROSECOND_PRECISION",
    "inclusive": true,
    "timeline": 1
  },
  "bundle_sha256": "INDEPENDENTLY_EXPECTED_CIPHERTEXT_SHA256",
  "inventory_sha256": "INDEPENDENTLY_EXPECTED_INVENTORY_SHA256"
}
```

For a named target use `kind: name`, the exact restore-point name in `value` and
`inclusive: true`. Capture on a separately restored, paused reference:

```bash
./bin/nocctl physical-reference-capture \
  --request /protected/review/reference-request.json \
  --connection-file /protected/credentials/reference-url \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/reference-stderr.log \
  --output /protected/review/reference-source.json

./bin/nocctl physical-reference-seal \
  --source /protected/review/reference-source.json \
  --key /protected/independent-trust/reference-private.pem \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/reference-stderr.log \
  --output /protected/review/reference-manifest.json

./bin/nocctl physical-reference-verify \
  --manifest /protected/review/reference-manifest.json \
  --key /protected/independent-trust/reference-public.pem \
  --expected-sha256 INDEPENDENT_REFERENCE_MANIFEST_SHA256 \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/reference-stderr.log
```

An independent reviewer must assess the captured state, source declaration,
archive provenance and expected target before signing. Preserve the emitted
signed-manifest digest independently. Signing manually constructed metadata
proves approval of those bytes; it does not prove that capture ran.

Inspect another restored target, preserving physical cluster/database identity.
It must differ from both original and reference directory/endpoint and from the
reference kernel process generation. The reference signature is authenticated
before reading the target credential. Exact replay LSN, stop event/time, target
configuration, complete census and all table fingerprints must match.

```bash
./bin/nocctl physical-target-check \
  --reference-manifest /protected/review/reference-manifest.json \
  --reference-key /protected/independent-trust/reference-public.pem \
  --expected-reference-sha256 INDEPENDENT_REFERENCE_MANIFEST_SHA256 \
  --connection-file /protected/credentials/target-url \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/target-stderr.log \
  --output /protected/review/target-source.json

./bin/nocctl physical-target-seal \
  --source /protected/review/target-source.json \
  --key /protected/independent-trust/inspection-private.pem \
  --reference-manifest /protected/review/reference-manifest.json \
  --reference-key /protected/independent-trust/reference-public.pem \
  --expected-reference-sha256 INDEPENDENT_REFERENCE_MANIFEST_SHA256 \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/target-stderr.log \
  --output /protected/review/inspection-manifest.json

./bin/nocctl physical-target-verify \
  --manifest /protected/review/inspection-manifest.json \
  --key /protected/independent-trust/inspection-public.pem \
  --expected-sha256 INDEPENDENT_INSPECTION_MANIFEST_SHA256 \
  --reference-manifest /protected/review/reference-manifest.json \
  --reference-key /protected/independent-trust/reference-public.pem \
  --expected-reference-sha256 INDEPENDENT_REFERENCE_MANIFEST_SHA256 \
  --bundle /protected/backups/physical.tar.gz.gpg \
  --inventory /protected/backups/inventory.json \
  --recovery-log /protected/logs/target-stderr.log
```

Seal and verify recheck exact ciphertext/inventory hashes and byte counts plus
the captured log-prefix hash. Later log append is allowed; altered or truncated
captured bytes fail. Retained-byte verification performs no live target check.
Rerun `physical-target-check` with a new output for a fresh live inspection.
Both proof domains retain `release_supported=false`; they cannot enter logical
restore/review wrappers or authorize production recovery. Sanad's designation
does not establish commissioned estate, independent custody/review or RPO/RTO.

## Physical base capture and admission

Capture requires a checksummed normal local PostgreSQL17 primary, complete current
migrations, privileged full-instance backup access and trusted matching tools.
Bounded tar/fetched-WAL capture uses a spread checkpoint and can hold the migration
interlock for minutes. Source load and operational execution need installation-
specific planning. Application writes continue; the base is not one SQL snapshot.
External tablespaces, links and unsupported filesystem members are refused.

Use a private canonical owned parent directory, protected local primary URL file
and a new destination outside the source data directory. Capture publishes
`base.source.json` beside `base` only after complete verification/synchronization.
Failed private residue remains for inspection; preserve source/evidence and refuse
overwrite. Signing requires independent source/custody assessment.

```bash
./bin/nocctl physical-base-capture \
  --directory /protected/capture/base \
  --pg-bin /usr/lib/postgresql/17/bin \
  --connection-file /protected/credentials/primary-connection \
  --reason 'Approved isolated base capture'

./bin/nocctl physical-base-seal \
  --directory /protected/capture/base \
  --pg-bin /usr/lib/postgresql/17/bin \
  --key /protected/independent-trust/base-private.pem \
  --output /protected/review/base-manifest.json

./bin/nocctl physical-base-verify \
  --directory /protected/capture/base \
  --pg-bin /usr/lib/postgresql/17/bin \
  --key /protected/independent-trust/base-public.pem \
  --manifest /protected/review/base-manifest.json \
  --expected-sha256 INDEPENDENT_BASE_MANIFEST_SHA256
```

Seal/verify recheck the complete census, official manifest, source/system/WAL
binding and exact trusted pg_verifybackup binary. The physical-base signature
cannot enter logical domains. These commands do not restore/start/promote a
server or release authority. Extra selected-point WAL, encrypted archive/
extraction, current-authority review and full-instance credential isolation remain
required. Protect plaintext base/source custody separately;
[installed013](reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013)
qualifies its disposable fixture profile only.

## Encrypted physical archive publication and extraction

Use the independently signed base, its separate public key/digest and an existing
protected symmetric storage key. Stage exactly the complete WAL segments from
the official backup start through the reviewed exclusive end LSN. Publication
checks files, PostgreSQL headers/records and the complete inventory, then packs
bounded USTAR/gzip, encrypts with AES256/MDC and verifies a decrypt-to-hash round
trip. Independent signing, storage-key custody and selected-target proof remain
separate responsibilities.

All destinations must be new canonical same-owner private directories outside
the original cluster and input bundle. Full-instance backups include roles,
credentials and other databases. Protect every plaintext verification stage;
keep application, ingestion and paging isolated until authority is reconciled.

```bash
./bin/nocctl physical-archive-publish \
  --directory /protected/backups/archive-001 \
  --base-directory /protected/capture/base \
  --wal-directory /protected/capture/selected-wal \
  --end-lsn REVIEWED_EXCLUSIVE_END_LSN \
  --base-manifest /protected/review/base-manifest.json \
  --base-key /protected/independent-trust/base-public.pem \
  --expected-base-sha256 INDEPENDENT_BASE_MANIFEST_SHA256 \
  --storage-key /protected/credentials/storage-key \
  --pg-bin /usr/lib/postgresql/17/bin \
  --reason 'Approved isolated archive publication'

./bin/nocctl physical-archive-seal \
  --directory /protected/backups/archive-001 \
  --base-manifest /protected/review/base-manifest.json \
  --base-key /protected/independent-trust/base-public.pem \
  --expected-base-sha256 INDEPENDENT_BASE_MANIFEST_SHA256 \
  --storage-key /protected/credentials/storage-key \
  --pg-bin /usr/lib/postgresql/17/bin \
  --staging-directory /protected/review/archive-seal-001 \
  --key /protected/independent-trust/archive-private.pem \
  --output /protected/review/archive-manifest.json

./bin/nocctl physical-archive-verify \
  --directory /protected/backups/archive-001 \
  --base-manifest /protected/review/base-manifest.json \
  --base-key /protected/independent-trust/base-public.pem \
  --expected-base-sha256 INDEPENDENT_BASE_MANIFEST_SHA256 \
  --storage-key /protected/credentials/recovered-storage-key \
  --pg-bin /usr/lib/postgresql/17/bin \
  --staging-directory /protected/review/archive-verify-001 \
  --key /protected/independent-trust/archive-public.pem \
  --manifest /protected/review/archive-manifest.json \
  --expected-sha256 INDEPENDENT_ARCHIVE_MANIFEST_SHA256

./bin/nocctl physical-archive-extract \
  --directory /protected/backups/archive-001 \
  --base-manifest /protected/review/base-manifest.json \
  --base-key /protected/independent-trust/base-public.pem \
  --expected-base-sha256 INDEPENDENT_BASE_MANIFEST_SHA256 \
  --storage-key /protected/credentials/recovered-storage-key \
  --pg-bin /usr/lib/postgresql/17/bin \
  --staging-directory /protected/review/archive-extract-001 \
  --key /protected/independent-trust/archive-public.pem \
  --manifest /protected/review/archive-manifest.json \
  --expected-sha256 INDEPENDENT_ARCHIVE_MANIFEST_SHA256
```

Publication writes ciphertext, the base manifest, canonical inventory and a
completion source last. Independently seal after actual decrypt/extract/vendor
checks. Seal and verify leave checked plaintext in their explicit private stages.
Extract writes `base-backup/`, `wal-complete/`, the base manifest and an unsigned
receipt bound to the authenticated archive/base, ciphertext and inventory.
Verify/extract authenticate both manifests before reading storage-key bytes.

Traversal, duplicate/unknown/missing/special members, multiple gzip streams,
extra/truncated/oversized data and changed content fail. Failed attempts preserve
private residue and refuse overwrite. A visible completion link after failed
directory synchronization is reported as an ambiguous publication outcome;
preserve its destination and recheck the full chain before deciding disposition.
No server executes or promotes, and every receipt retains `release_supported=false`.
Requested targets, current-authority/content/holds review, commissioned custody,
archive lifecycle, HA and production/host-loss recovery remain required.


## Publication-bound physical admission check

`nocctl physical-admission-check --request /protected/admission-request.json \
  --output /protected/new-publication-check.json` runs before deployment secret
loading. Both inputs/outputs require private canonical same-owner paths; the
output is exclusive. This command authenticates the physical base, archive,
reference and inspection, binds exact source/base/WAL/replay/artifact evidence,
and rechecks retained ciphertext/inventory and both log prefixes. It uses no
credential/private signing/storage key and performs no decryption or SQL write.

The protected request has this shape; digests and public keys must come from
independent trusted custody, and paths must identify actual retained artifacts:

```json
{
  "schema_version": 1,
  "kind": "noc.physical-admission-request",
  "base": {
    "manifest": "/protected/base-manifest.json",
    "public_key": "/protected/base-public.pem",
    "expected_sha256": "<independently protected base manifest digest>"
  },
  "archive": {
    "manifest": "/protected/archive-manifest.json",
    "public_key": "/protected/archive-public.pem",
    "expected_sha256": "<independently protected archive manifest digest>"
  },
  "reference": {
    "manifest": "/protected/reference-manifest.json",
    "public_key": "/protected/reference-public.pem",
    "expected_sha256": "<independently protected reference manifest digest>"
  },
  "inspection": {
    "manifest": "/protected/inspection-manifest.json",
    "public_key": "/protected/inspection-public.pem",
    "expected_sha256": "<independently protected inspection manifest digest>"
  },
  "bundle": "/protected/physical.tar.gz.gpg",
  "inventory": "/protected/archive-inventory.json",
  "reference_log": "/protected/reference-runtime.log",
  "inspection_log": "/protected/inspection-runtime.log"
}
```

The unsigned `noc.physical-publication-check` records all four manifest bindings,
backup-required and retained WAL intervals, selected target/replay point, storage
key identity and retained hashes. It retains `fresh_review_required=true` and
`release_supported=false`. It checks retained observations; it does not repeat
live process inspection, prove current SQL authority/content or authorize
quarantine release. Source/reference/inspection declarations must be disjoint;
valid signed observations outside authenticated publication bounds fail.
Subsequent physical review must re-authenticate all carried source artifacts and
perform the [fresh physical review](decisions/PHYSICAL_RECOVERY_REVIEW.md).
That review/transaction integration remains unfinished.
