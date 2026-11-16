# Physical reference and target proof commands

ROADMAP-PHYSICAL-007 / [ADR-034](decisions/PHYSICAL_RECOVERY_PROOFS.md).
The existing `nocctl` captures, signs and verifies physical inspection proofs.
These commands inspect an already restored target or retained artifacts. They
perform no restore, promotion, quarantine reconciliation or operational release.
Full physical archive publication/current-authority/content/holds/review remains
in progress; [logical recovery admission](BACKUP_AND_RESTORE_PROOFS.md) retains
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
