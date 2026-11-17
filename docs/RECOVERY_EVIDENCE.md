# Recovery evidence reconciliation

Current schema032 extension (17 November): checkpoint payload schema2 includes
the complete signed connector/profile governance census. The existing
`recovery-evidence` command imports only valid newer governance histories onto
existing bound sources/observers, in the same quarantined retention transaction.
Missing dependencies, newer/conflicting targets or changed original definitions
fail closed. Schema2 receipts add `topology_connectors_updated`,
`topology_profiles_imported` and `topology_history_entries_imported`; legacy
schema1 bytes/receipts remain unchanged for topology-free recovery. Exact original
connector fields and raw topology histories survive; no credential or operation
is enabled. [Contract/rollback](decisions/TOPOLOGY_PROFILE_RECOVERY.md) and
[schema compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md) supersede the historical
schema020 prerequisites below. Physical commissioning uses the
[current operator procedure](PHYSICAL_RECOVERY_OPERATOR.md).

Historical14 November compatibility finding: schema021 SQL and schema020 Go
disagreed. That finding is preserved in the compatibility record; it is not a
current source claim or instructions to migrate a present installation to020.

Implementation 0.1.0 · schema 020 · partial F-044. The isolated recovery path now restores signed retention policies, holds, cleanup runs, history and deletion ledger, and reapplies exact historical inventory body compactions. The installation remains quarantined. **Independent operational release and complete backup/PITR verification are still required and are not implemented by this command.** See [quarantine and access](RECOVERY_QUARANTINE.md).

## Prerequisites and command

Use an isolated restored installation with application/worker processes stopped and source/paging paths disconnected. Preserve its installation identity and migrate it to schema 020. Checkpoints from schemas 018, 019 and 020 use the same retained proof format; only the explicit additive bridge to schema 020 is supported. A future/earlier schema or unrelated installation fails validation.

Provision the trusted owner connection through `NOC_RECOVERY_URL_FILE` (or the direct variable). Verify current independently held signing trust and checkpoint digest. Run `recovery-quarantine` for the installation, then `recovery-access` for the workspace with this same current checkpoint. Other workspaces need their own current checkpoints.

```bash
bin/nocctl recovery-evidence --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256 --reason "Reviewed retained evidence and historical deletion replay"
```

The CLI re-verifies the artifact before connecting. Values fabricated from a payload/digest or modified after verification do not inherit signature provenance. A serializable transaction locks the installation quarantine, requires the matching current access receipt and exact stored source/bytes, and builds a fresh target plan. The database then independently rechecks storage identities, original sequences, controls and locked snapshot/batch cohorts. Runtime identities cannot invoke the importer or modify either receipt table.

## Applied behavior

| Evidence | Recovery behavior |
| --- | --- |
| Persistent installation/workspace binding | Require the verified source and existing quarantine/access receipt to describe this domain |
| Workspace baseline | Compare lifecycle version/state before quarantine with the checkpoint; later or conflicting same-version metadata blocks application |
| Retention policies | Import the exact signed current definitions/versions; superseded policies are processed before the current approval |
| Legal holds | Import exact current hold state/placement/review evidence; hold-target foreign keys remain enforced |
| Cleanup runs | Import exact immutable manifests, original review/execution clocks and versions |
| Retention history | Require restored records to be an exact contiguous prefix; append the missing original records with original IDs/sequences |
| Deletion ledger | Require an exact contiguous prefix and append the missing original chained entries; preserve original manifest/hash/actor/execution evidence |
| Restored inventory batch named by an executed ledger entry | Require exact snapshot ID, connector, terminal state/completion clock, batch index, original count, stored request hash and matching run; replace its body with an empty array and retain replay proof |
| Batch already compacted | Require matching original run, execution clock and original count; record already-applied status |
| Batch absent from this backup | Record absence; fabricate no snapshot, body or device |
| Archive/floor | Restore the checkpoint's archived status and preserve the greater existing/checkpoint retention floor |

The importer carries the source's exact control versions, even when a backup contains an older version. A narrow trigger exception permits that jump only for database-owner recovery, during quarantine, for an exact record in the bound carried source. Normal definition/placement/manifest/version/terminal rules remain enforced. Source controls that conflict with a restored terminal record block reconciliation.

History and ledger verification checks both JSON evidence and the physical table ID/sequence/version columns. Changing those columns cannot disguise a gap behind otherwise matching JSON. Same-version control differences, unknown/newer controls, changed immutable definitions/manifests, conflicting terminal records, missing hold targets or changed compaction markers fail the transaction.

Historical deletion replay uses the authenticated **original** cleanup authority and clocks. It does not create a new retention review or extend an expired cleanup preview. A hold placed after an already completed deletion protects the remaining source evidence; recovery does not manufacture a body that was previously deleted. The checkpoint contains complete bounded retained proofs, not deleted raw bodies.

The stored inventory request hash is preserved and compared with the signed manifest. It hashes the original typed request, including its original time representation. This phase does not independently reconstruct that request from restored raw bodies; older snapshots retained normalized time metadata. Backup/artifact integrity and source truth still require separate verification. Bodies are handled only for the exact authorized composite keys and are not exported by the command.

## Atomic receipt and retained quarantine

Control/history/ledger import, inventory compaction, archive/floor reconciliation, access-source binding, immutable evidence receipt and audit commit together. Any late error rolls back all changes, including bodies already compacted earlier in that transaction. The previously committed installation quarantine and access receipt remain in place.

The JSON receipt reports imported controls/history/ledger entries, bodies/items compacted, absent/already-applied batches, retained floor and original checkpoint/access identity. It declares `state=evidence_reconciled` and `release_supported=false`. It is printed to stdout and retained in PostgreSQL.

Retrying the same workspace/checkpoint returns its original receipt without applying a new cleanup or rewriting history. A receipt documents a past transaction; it is not approval to release subsequently changed data. Future operational release must independently recheck the current cohort, all workspace evidence, access restrictions, credential/session state, backup origin and hold/floor protections. The generic `recovery-plan` remains `dry_run_only` and never authorizes a saved plan file.

This command implements inventory staging-body recovery enforcement. It does not remove monitoring receipts/journals, operational records, protected audit, whole workspaces or external backup copies. It does not prove that a held target's complete protected content is present merely because its record ID exists. It does not prove successful PITR, custody freshness, local HA, vendor/source coverage or enterprise capacity.

## Verification

Four PostgreSQL standalone cases exercise trusted-owner import, exact ledger retention, control version jumps, active hold/archive-floor restoration, replay/already/absent outcomes, immutable retries, runtime denial, changed payload proof, physical history-identity gaps and rollback after the first body deletion when a later marker differs. These tests supply a trusted-owner SQL fixture; they do not test the CLI signature-verification path or live row filtering.

Go tests independently cover signed-byte provenance, strict proof validation, schema bridging, history prefix conflicts and refusal of fabricated evidence before database connection. The disposable live pgx test combines real signed executed-domain cleanup, quarantine, access and evidence application, preserved membership relations, original deletion, carried-byte verification, retry and continued activation denial. That test is explicitly skipped without `NOC_TEST_ADMIN_URL`; it remains unverified in this environment.

See [the verification record](../artifacts/verification/summary.json) and [build status](BUILD_STATUS.md). F-044 remains incomplete until protected custody, full required evidence retention/removal, verified backup restoration and independent release are implemented and qualified.
