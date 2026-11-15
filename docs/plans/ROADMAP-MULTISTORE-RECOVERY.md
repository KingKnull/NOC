# Coordinated platform recovery qualification

ROADMAP-MULTISTORE-005, 15 November 2026. Continue the user-authorized full
roadmap after ROADMAP-IDENTITY-004. Work as one agent; do not change, restart or
qualify the separately owned Sentinel endpoint/identity/outbox/service.

## Scope and acceptance

1. Recheck current schema, logical backup/preservation/quarantine/current-access
   and hold contracts, encrypted log journal/evidence backup, VictoriaMetrics
   snapshot/vmbackup/vmrestore and VictoriaLogs per-day partition backup methods.
   Correct stale recovery instructions from their actual source/evidence, retaining
   historical failures and SQL-only qualification.
2. Freeze source and use only new private PostgreSQL source/target clusters and
   exact cached store/tool image IDs. Create actual HTTPS/API ingestion, non-owner
   runtime roles, multiple workspace/site records, exact metrics, byte-exact logs
   and preserved incident evidence. Label every controlled test input.
3. Stop the owned API/admission/index workers and drain pending work before the
   shared checkpoint. Capture independently signed workspace/installation and
   current-content SQL proofs, genuine encrypted pg_dump, journal ciphertext/
   evidence manifest and vendor-supported snapshots/backups for all populated
   metric and per-day log partitions. The test barrier is not a new production
   pause/orchestration feature. Record exact identities, clocks and digests.
4. Restore into isolated new targets through actual pg_restore, vmrestore,
   VictoriaLogs partition restoration and journal RestoreJournalBackup. Provision
   log and backup keys separately from private custody copies, removing the
   original key files to establish that the restored path uses the copies.
   Compare full SQL fingerprints, metric rows, receipt/projection/original hashes,
   preserved evidence and partition/file censuses against the checkpoint.
5. Exercise missing/wrong keys, altered artifacts, inconsistent restore points,
   stale/current authorization and cross-workspace/site negatives. Verify the
   original SQL snapshot before quarantine; then apply current trusted access and
   hold reconciliation. Incomplete recovery must retain the existing release
   fence. No operational restore/release is performed or inferred.
6. Retain source/archive/tool/image/private-output/command/failure/cleanup
   evidence; update existing task/backlog/status/build/runbooks. Distinguish
   actual restored stores from re-indexing supplied fixtures. Record measured
   lab durations and exact data scope without general RPO/RTO/HA/PITR claims.

## Boundaries and risks

The drill qualifies existing manual recovery contracts and fixes demonstrated
defects. It does not create an automatic multi-store production restore API or
replace the current signing/quarantine/release formats. Any required significant
artifact/storage/API/recovery-authority change needs an ADR before implementation.
No migration, overlapping store, broker, identity system or AI product feature is
planned. Restore targets are new and disposable; never overwrite active data.

Vendor snapshot paths and external outputs are untrusted: validate component,
absolute root, path/census, hashes and resource bounds before copying. Use new
destinations, preserve incomplete artifacts, and keep secrets out of argv/public
evidence. VictoriaMetrics snapshot symlinks require its supported vmbackup tool;
VictoriaLogs restores all captured per-day partitions while its target is stopped.

Same-host temporary custody is not an independent organization/host recovery;
source truth, production devices/IdP, endpoint-native originals/identity, power/
host/key loss, long retention/capacity, signed offline installation/HA/PITR and
Sanad's independent acceptance retain their separate gates. Full roadmap remains
active until its actual requirements are verified.

## Executed closure

Final frozen installed008 passes the declared controlled scope, including all
five integrated phases, one required race test/zero skips, frozen compilation/vet,
583 source inputs,80 final hashes/eight signatures/53 vendor-backup files and
owned cleanup. [Report](../reports/ROADMAP-MULTISTORE-RECOVERY.md) and
[aggregate](../../artifacts/verification/roadmap-multistore-20261115/summary.json)
retain the exact actual data, environments and seven failed predecessors.
Local development SQL identities, ephemeral CA and same-host temporary key
copies are explicit fixture/custody limits. This plan's bounded technical work
is complete; physical PostgreSQL/WAL/HA/PITR/offline release and the remaining
roadmap stay separate open work. No production/native action occurred.
