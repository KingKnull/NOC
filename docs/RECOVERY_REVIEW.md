# Signed recovery inspection and current target review

14 November compatibility check: the current migration set ends at 021, while Go backup/recovery checks still require 020 and updated SQL gates require 021. The workflow below describes its original schema-020 scope and cannot qualify current-schema recovery. See the [compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) before using these procedures.

Schema 020 implements independently signed original restore inspections, complete all-workspace reconciliation reviews and fresh read-only comparison against a signed review. Review format 3 requires authenticated complete current-content archive provenance and its separately signed full restored-data inspection. These commands support F-031/F-032/F-044 and AC-19/AC-36. Neither acceptance scenario nor operational release is complete.

The installation stays quarantined throughout. The supported scope is `complete_workspace_reconciliation_with_verified_original_rows`. The content proof covers the selected captured recovery point; later unarchived commits are outside it. Format 3 also requires [verified original row preservation](ORIGINAL_ROW_PRESERVATION.md) against a separate complete read-only reference restore. Live raw-history qualification, protected external custody, physical/PITR recovery, external dependencies and independently approved release remain unfinished gates.

## Order and trust

1. Capture and independently seal the current installation manifest and every current workspace checkpoint. Preserve independent expected digests and public signing keys outside the restored installation.
2. Capture and separately seal the [complete current-content backup](CURRENT_CONTENT_PRESERVATION.md), which binds current checkpoint validation to the actual exported snapshot. Verify its actual archive. Protect it with [encrypted storage](ENCRYPTED_BACKUP_STORAGE.md); verify actual ciphertext/key-copy recovery separately.
3. Restore that complete archive into an isolated PostgreSQL 17 target. Run `preservation-restore-check` **before quarantine** and independently seal its source. Also seal the exact embedded original inspection as `restore-manifest.json`, using the extraction procedure in the content runbook. Both signed inspection origins must describe exactly the same check. Original complete schema/table fingerprints must match; quarantine changes original snapshot contents.
4. Quarantine the installation. Reconcile access and original deletion/control/hold/history/ledger evidence for **every** independently indexed workspace.
5. Capture the current read-only review. Have an independent reviewer examine the assertion, authenticate all origin artifacts/checkpoints and seal the source.
6. Run a fresh read-only target check against that signed review. Success records unchanged reviewed state and leaves the durable fence in place.

```mermaid
flowchart LR
  P[Signed current-content backup and checkpoints] --> B[Signed original backup]
  P --> R[Original restored-data inspection]
  B --> R
  R --> S[Separately signed inspection]
  R --> C0[Separately signed complete content inspection]
  S --> Q[Durable quarantine]
  C0 --> Q
  Q --> A[Access and evidence for every workspace]
  A --> C[Read-only current review]
  C --> I[Independent review signature]
  I --> F[Fresh target comparison]
  F --> H[Keep installation quarantined]
```

Signatures authenticate the separately trusted inspector/reviewer assertion. They do not establish source truth or protected custody on their own. Each origin requires its independent public key and current independently recorded digest. Target receipts cannot supply their own trust root. Offline sealing validates origins but does not rerun database inspection, archive verification or GnuPG.

## Sign the original restore inspection

`restore-check` now gives each inspection an artifact ID. Older unsigned JSON without an ID must be recaptured; do not invent an ID and treat it as a new inspection.

After actual original snapshot inspection, seal and verify its source with separate restore-inspector trust:

```bash
bin/nocctl restore-check-seal \
  --source /protected/restore-check.json \
  --key /offline/restore-inspector-private.pem \
  --output /protected/restore-manifest.json \
  --backup-manifest /protected/backup-manifest.json \
  --backup-key /trust/backup-public.pem \
  --expected-backup-sha256 '<independently-recorded-backup-digest>'

bin/nocctl restore-check-verify \
  --manifest /protected/restore-manifest.json \
  --key /trust/restore-inspector-public.pem \
  --expected-sha256 '<independently-recorded-restore-digest>' \
  --backup-manifest /protected/backup-manifest.json \
  --backup-key /trust/backup-public.pem \
  --expected-backup-sha256 '<independently-recorded-backup-digest>'
```

The format binds the backup ID/digest, installation, schema, complete table count, isolated database/cluster, inspection identity/time and `data_verified=true`. It requires `restore_executed=false` because inspection follows an independently performed restore. `release_supported` must be false. Verification rejects changed wrappers, fabricated provenance, wrong domains/digests/keys, ambiguous JSON, inconsistent clocks, same source/target identity and incomplete assertions.

## Capture, seal and freshly check the current review

Target inspection requires a trusted owner with explicit superuser/BYPASSRLS authority to see the complete installation. Runtime identities cannot qualify a review through a partial workspace view. Capture/check use read-only repeatable-read transactions without database writes. `NOC_RECOVERY_URL_FILE` uses private file configuration; keep connection secrets out of arguments.

For review commands, `--storage-key` is the **public storage-manifest signing key**, not the secret backup decryption key. These commands authenticate signed storage identity; they do not test ciphertext or an independently recovered decryption key.

This Bash array reuses all independent origin inputs. Replace each digest placeholder using independent custody:

```bash
noc_review_origins=(
  --backup-manifest /protected/backup-manifest.json
  --backup-key /trust/backup-public.pem
  --expected-backup-sha256 '<independently-recorded-backup-digest>'
  --installation-manifest /protected/installation-manifest.json
  --installation-key /trust/installation-public.pem
  --expected-installation-sha256 '<independently-recorded-installation-digest>'
  --restore-manifest /protected/restore-manifest.json
  --restore-key /trust/restore-inspector-public.pem
  --expected-restore-sha256 '<independently-recorded-restore-digest>'
  --storage-manifest /protected/storage-manifest.json
  --storage-key /trust/storage-manifest-public.pem
  --expected-storage-sha256 '<independently-recorded-storage-digest>'
  --preservation-manifest /protected/preservation-manifest.json
  --preservation-key /trust/preservation-public.pem
  --expected-preservation-sha256 '<independently-recorded-preservation-digest>'
  --preservation-restore-manifest /protected/preservation-restore-manifest.json
  --preservation-restore-key /trust/preservation-inspector-public.pem
  --expected-preservation-restore-sha256 '<independently-recorded-preservation-restore-digest>'
  --directory /protected/current-workspace-checkpoints
  --checkpoint-key /trust/checkpoint-public.pem
)
export NOC_RECOVERY_URL_FILE=/run/credentials/nocctl/recovery-url
export NOC_REFERENCE_URL_FILE=/run/credentials/nocctl/reference-url

bin/nocctl recovery-review "${noc_review_origins[@]}" \
  --reason 'Review every reconciled workspace in the isolated target' \
  --output /protected/review-source.json

# On the independent review/signing host, after examining the assertion:
bin/nocctl recovery-review-seal "${noc_review_origins[@]}" \
  --source /protected/review-source.json \
  --key /offline/review-private.pem \
  --output /protected/review-manifest.json

bin/nocctl recovery-review-verify \
  --manifest /protected/review-manifest.json \
  --key /trust/review-public.pem \
  --expected-sha256 '<independently-recorded-review-digest>'

bin/nocctl recovery-review-check "${noc_review_origins[@]}" \
  --manifest /protected/review-manifest.json \
  --key /trust/review-public.pem \
  --expected-sha256 '<independently-recorded-review-digest>' \
  --output /protected/fresh-review-check.json
```

`recovery-review-verify` checks signature/format/domain/digest/key/clocks and the bounded assertion. It performs no origin or fresh database inspection. `recovery-review-seal` additionally authenticates all six origins and indexed checkpoints, including exact original/content inspection equality. `recovery-review-check` additionally recaptures current target state and compares complete fingerprints, workspace witnesses, bindings and durable gate. Capture/check have a 30-minute CLI deadline. Results use private exclusive files; existing files are refused.

Formats 1 and 2 and their earlier scopes are rejected, even with valid signatures. Recapture through the complete content procedure. Adding fields or re-signing an old assertion does not establish an actual complete snapshot/restore. Format 3 was an artifact change with no migration in that increment. The current migration set ends at 021, and [Go/SQL recovery compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md) remains broken.

## Checked state and limits

- Exact backup/current installation workspace census and independently authenticated checkpoint bytes/payload/capture/clock/version/key bindings; aggregate input bounded to 64 MiB.
- Independently authenticated complete current-content backup and restored-data inspection, bound to the same backup, installation, checkpoints and exact separately signed original inspection. Missing, fabricated or changed origins fail before target connection or offline publication.
- Original target database/cluster/schema and installation identity, including the physical quarantine row/receipt. The original signed inspection must precede quarantine.
- No sessions, OIDC state, active source credentials, active workspaces, unfenced runnable jobs or live paging intents across the complete installation.
- Physical membership flags and restrictive signed identity/role/site authority. Disabled identities and uncaptured retained memberships must lose membership authority; historical relations may remain.
- Exact raw retention policy/hold/run/history/ledger records, physical IDs/versions/sequences and ledger run references. Missing/additional/changed evidence is rejected; projections cannot hide extra raw fields.
- Original inventory deletion cohort, surviving snapshot/connector/count/hash/clock/run markers and empty bodies. Absent historical batches remain absent; extra compacted batches cannot hide behind a signed run ID.
- Held target existence, supported quarantine/archive/floor versions and exact lifecycle markers after the original backup version. Greater original floors are preserved.
- Carried checkpoint bytes/source/plan, receipt linkage/counts/clocks/physical creation times and original per-workspace quarantine/access/evidence audit linkage.
- Complete supported current schema/table fingerprints. An actual separate reference is fully checked against the signed backup in the same read-only transaction used for original-row comparison. Unaffected tables, inventory and raw controls/history must match exact original hashes; changed credential/membership/job/notification/workspace/gate rows must match exact recovery transformations. Original audit/lifecycle/receipt prefixes retain every raw row. Fresh comparison also binds reference identity and rejects table/workspace/receipt/gate drift after signing.

Held target existence alone does **not** prove full held contents. Format 3 requires the complete archive and signed full pre-quarantine inspection for that captured point; unaffected operational tables must retain their original full hashes. Format 3 requires actual original row/prefix comparison with the exact transformations in the [original-row procedure](ORIGINAL_ROW_PRESERVATION.md); counts alone cannot satisfy it. Later unarchived content, protected custody and real restore qualification remain separate. There is no recovery release command.

## Verification and remaining gates

Go cases cover signature trust, clocks/domains, ambiguous fields, private provenance, complete origins/census/baselines, restrictive physical access, missing held targets, changed controls/deletion proofs, unchanged table hashes and bounded receipt counts. Three PostgreSQL standalone cases execute the exact fence/control/deletion queries against importer fixtures and detect privileged physical corruption. These SQL fixtures are not signed provenance and cannot qualify pgx/RLS concurrency.

`scripts/smoke-review-artifacts.py` uses independently implemented OpenSSL Ed25519 signatures with separate origin/checkpoint/review keys and two workspace metadata fixtures. It tests CLI interoperability/trust/publication/denial without a database, encryption or restore. The disposable installation live test includes a signed **metadata fixture** review/read-only/fresh-drift subtest, explicitly skipped without `NOC_TEST_ADMIN_URL`. A future pass would qualify review plumbing rather than a real archive restore. The separate actual `pg_dump`/`pg_restore` live test remains independently gated.

Two added platform Go cases check mandatory authenticated content origins before connection/publication, changed/fabricated provenance, exact signed inspection identity and legacy review rejection. CLI/OpenSSL smoke now uses six independently signed origin fixtures plus checkpoint/review trust. These remain metadata fixtures, not actual restored-data evidence. The separate current-content live test implements actual held-note snapshot/restore/tamper checks and is explicitly skipped without the test server; see [its verification limits](CURRENT_CONTENT_PRESERVATION.md).

Production requires complete live recovery from protected archives and independently recovered keys, capture-point held-content qualification, live original content/history preservation qualification, PITR/external identity/configuration/secrets, failure/concurrency exercises, independent release and measured RPO/RTO. Follow [build status](BUILD_STATUS.md) and [acceptance gates](TESTING_AND_ACCEPTANCE.md).

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) now requires a separate actual complete reference restore for capture/fresh checking, including raw transformed rows and original append prefixes. Three added Go cases and two standalone SQL cases cover its bounded proof/census and physical SQL rules. The actual current-content live test includes a three-database raw restore/quarantine/review/old-audit/reference-tamper subtest, explicitly skipped; its storage signature remains a metadata fixture.
