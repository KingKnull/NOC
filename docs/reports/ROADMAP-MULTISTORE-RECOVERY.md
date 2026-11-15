# Coordinated platform recovery acceptance

ROADMAP-MULTISTORE-005, 15 November2026. Implementation **IMPLEMENTED**,
verification **PASSED**, qualification **PILOT_VALIDATED** for the bounded
controlled drill. Full roadmap/G0–G6 and operational release remain open.

The final frozen `installed008` restores actual PostgreSQL, VictoriaMetrics,
VictoriaLogs and encrypted journal/evidence backups into new isolated targets.
It compares77 complete SQL table fingerprints,76 metric series/samples, two
populated daily log partitions, eight byte-exact originals and four preserved
incident evidence bundles. It also reconciles newer trusted access and holds,
retaining the existing installation quarantine and revoking recovered sessions
and collector credentials. No migration or product API/storage format changes
were needed. Sentinel source, processes, configuration and queues were preserved;
its native lifecycle and recovery are excluded.

## Executed profile and evidence

- [Aggregate](../../artifacts/verification/roadmap-multistore-20261115/summary.json)
  pins final and failed evidence, tool contracts and source archives.
- [Final lab](../../artifacts/verification/roadmap-multistore-20261115/installed008/lab.json)
  records command exits, zero timeouts, unchanged583 frozen source inputs,
  zero worktree deltas at completion and complete owned cleanup.
- Two private PostgreSQL17.11 clusters; schema001–030; non-owner, non-superuser,
  non-BYPASSRLS runtime roles on source and restored target. Backup/recovery
  administration uses explicitly private disposable owner identities.
- Go1.26.10 with races, Telegraf1.40.3, GnuPG, VM/vmbackup/vmrestore1.154.0 and
  VL1.54.0. Exact immutable image IDs appear in the aggregate/lab and launcher.
- Real HTTPS API with an explicit test CA and certificate verification. SQL
  fixture people and controlled HTTP probes use the **development local-auth
  profile**; this is separate from the production-mode OIDC qualification.
- One required race test passed in11.42s, zero failures/skips. Five numbered
  integrated phases and retained signing/integrity records cover the acceptance.
  Frozen platform compilation and vet passed; compilation executes no tests.
- Independent artifact inspection verifies80 final hashes/private modes,
  all583 source-archive entries,53 archived vendor-backup files and eight actual
  Ed25519 signatures/payload hashes using retained public keys. This independent
  tool check does not substitute for independent human acceptance.

[Documentation handoff](../../artifacts/verification/roadmap-multistore-20261115/handoff.json)
confirms all three owned Go/Python source files still match installed008, Python
syntax/Go formatting/selected diff checks pass and313 local link targets exist.
Two unrelated native source files changed after the run; their later revisions
receive no inherited qualification. Post-run binary identities include
GnuPG2.4.7 and PostgreSQL tools17.11, with the timing of that identity check
declared separately from frozen application source.

Run from the repository root with cached pinned images and the documented tools:

```bash
python3 scripts/run-multistore-recovery-lab.py --run \
  --evidence /protected/verification/a-new-multistore-run
```

The destination must be new. Only predeclared `noc-multistore-*` containers and
new loopback PostgreSQL clusters are selected. Source is frozen before execution;
compilation is checked before services start. The helper rejects proxy/redirect
transport, arbitrary origins, unsafe snapshot paths, special files, excessive
artifacts and changed inventory/digests. Cleanup records failures and retains
private directories if owned resources cannot be removed. These are lab tools,
not production restore commands.

## Actual capture and restoration

1. Two actual API-approved Telegraf exports deliver accepted HTTPS batches for
   two workspaces. Four configured log sources span East/West sites. Eight
   controlled JSON originals retain exact bytes/hashes and the14/15 November
   timestamps; older inputs are marked late arrivals. Untrusted workspace fields
   in the input do not select the authorized storage scope. Search masks the
   fixture credential assignment while originals remain encrypted.
2. Stop collectors, await all actual SQL receipts becoming indexed, stop/join
   the log worker, capture workspace checkpoints, then stop API ingress. Capture
   signed installation/current-content SQL proofs and real `pg_dump`, protect
   the dump with GnuPG, export the locked encrypted journal/evidence, and obtain
   VM snapshot/vmbackup plus **every** VL daily partition snapshot. The common
   quiesced boundary took1.374004s in this warm, tiny lab. It is a test barrier,
   not a production pause/orchestration feature or measured RPO/RTO.
3. Copy log/SQL keys into a separate private custody directory, delete their
   original files and the source plaintext dump, then recover through the copies.
   The source journal remains available for comparison; key-memory erasure or
   host/key loss is not exercised.
   Execute genuine decryption/`pg_restore`, `vmrestore`, stopped-target VL
   partition restoration and `RestoreJournalBackup`. No fixture re-indexing
   supplies the restored log results. Full original SQL inspection precedes
   runtime grants and quarantine. The inspection's `restore_executed=false`
   describes that read-only checker; the separate actual `pg_restore` succeeded.
4. Compare full SQL fingerprints, all metric labels/values/timestamps, exact
   original events, complete masked projections and preserved evidence bundles.
   Wrong/missing keys, wrong manifest digests, altered SQL/journal ciphertext,
   changed vendor backup bytes and altered restored SQL receipt content fail.
   Workspace/site negatives fail. A third log target restored with only one
   partition has exactly four present and four unavailable records.
5. After the original backup, reduce a source membership to viewer/East, revoke
   another membership and add a new hold in each workspace. Sign fresh current
   checkpoints; stale source preservation fails. Applying access without durable
   quarantine fails. Quarantine and current reconciliation restrict/revoke one
   membership each per workspace, import the newer holds, retain two protective
   holds per workspace and produce identical retry receipts. Four recovered
   sessions and six collector credentials are revoked; none remain active.
   Restored API calls return503 under quarantine, and SQL reactivation fails.

## Retained failures and fixes

Seven earlier installed runs remain **FAILED**:001 new-harness compilation
mistakes;002 SQL-array versus JSON membership fixture;003 wrong expected hold
HTTP status;004 package-relative helper path;005 Go numeric representation in
receipt comparison (follow-up also corrected quarantine ordering);006 vendor backup
shutdown panic;007 independently changing dependency compilation. The first
standalone compilation also hit the full system `/tmp`; subsequent runs use
owned caches and `/var/tmp`. Two preliminary partition API probes established
the required POST method; they are preflight evidence, not recovery passes.

In006, pinned vmbackup copied13146 bytes then exited2 with
`BUG: there is no server at ":8420"` during exporter shutdown. It was not
accepted as success. Tagged vendor source shows an asynchronous metrics-server
start and stop without a startup barrier. The lab tools set the existing
`-httpListenAddr=` option for backup/restore; the vendor HTTP implementation
skips empty listeners on both start and stop. This leaves the actual vendor
backup/restore path intact and avoids the race without treating a panic as a
pass. Exact logs, command records and tagged source remain in the aggregate.

## Limits and next action

The scope uses same-host separate processes/clusters and temporary private key
custody. It does not prove independent-host/offline immutable custody, hardware/
media/power loss, general index rebuild, continuous writes, native endpoint
originals/identity/outbox recovery, IdP/vault recovery, long retention/capacity,
HA/fencing/PITR, signed disconnected installation or general recovery objectives.
The manual store inventory is qualification evidence, not a new signed production
multi-store recovery/release authority. Existing review/original-reference/release
requirements remain intact. Same-person Sanad installation/operator/reviewer
designation is recorded without inferring independent acceptance.

Next executable roadmap action: qualify PostgreSQL17 physical base-backup/WAL
replay and explicit recovery-target boundaries in a new private lab, retaining
SQL-only scope; then qualify HA/fencing and disconnected signed lifecycle against
their actual requirements. Existing deterministic capability work and the complete
roadmap remain active.
