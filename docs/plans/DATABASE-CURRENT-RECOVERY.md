# Current047 coordinated recovery qualification — 2 December 2026

Continue Phase5 after [actual VM/VL dependency-process recovery](../reports/DATABASE_DEPENDENCY_OUTAGES.md).
Use the existing canonical [backup/recovery contracts](../BACKUP_AND_RESTORE_PROOFS.md),
[schema compatibility](../RECOVERY_SCHEMA_COMPATIBILITY.md) and existing
`scripts/run-multistore-recovery-lab.py`; do not create a competing backup system.

The inspected existing scenario covers all current SQL inventory/fingerprints,
actual Telegraf/VM data, eight application-log originals across two workspaces,
two sites and two days, held evidence, encrypted log-journal backup and separately
held keys, vendor VM backup/restore and per-day VL snapshots, fresh target
inspection/current-authority/quarantine. It does **not** configure native Sentinel
originals and cannot qualify their independent directory/key restoration.

1. Preserve the current source and read existing runner/helper/test prerequisites.
   Require ordinary non-root execution, local Unix Docker endpoint, adequate
   private scratch space, exact cached pinned images, PG17.12/Go1.26.10/
   Telegraf1.40.3/GnuPG. Check pinned tool help/version rather than using features
   documented only for newer versions. Clear ambient PG/NOC/Aether settings.
2. Run the unchanged existing source-bound scenario once in newly owned private
   source/target clusters and containers. Do not operate installed services,
   queues, checkpoints, databases, keyrings or production credentials. GPG uses
   its own private home; only owned resources may be removed.
3. Verify quiescence before the shared boundary, actual data in each store,
   signed inventories/SQL content, encryption and independent key custody,
   wrong-key/digest/altered-artifact refusals and actual new-target restore.
4. Require exact originals/projections, workspace/site denials, held evidence,
   incomplete-store detection, current-role/site/revocation/hold reconciliation,
   session/credential invalidation, quarantine and no operational release. Record
   current table/schema coverage and actual outcomes; never relabel030 evidence.
5. Retain any failure before correcting a verified implementation/fixture/tooling
   defect. Do not reset production data, edit migrations001–047, weaken integrity
   checks or substitute backup-job success for restoration. Previously completed
   successful stages are not repeated without a changed scope/source reason.
6. Verify frozen source/member artifacts, real cleanup and source boundaries.
   Update existing records. Keep native-original/key coupling, sustained/high-
   volume recovery, live-writer/PITR, RPO/RTO/HA/custody acceptance, reviewed
   lifecycle/IO/deployment budgets and production qualification separate.

The drill deliberately restores only self-owned new targets. The isolated API
used for content checks before quarantine is not production startup/release;
operators must quarantine before exposing any recovered runtime. The complete
six-phase mandate remains active/PARTIAL/UNQUALIFIED until the actual declared
scopes and remaining risks have been assessed.

Initial baseline stops before creating clusters/containers at frozen compilation:
the shared freezer omits embedded `attack_mappings.json` and, on inspection, four
embedded SQL test fixtures outside `backend/db`. The private source archive and
failed command remain. A new assertion in the existing independent/archive test
also reproduces the omission (9 passes/1 failure). Correct only the shared
backend inventory to include Go/SQL/JSON anywhere under `backend`; retain the
source-drift/symlink/immutable-copy/archive safeguards. Reuse successful pinned
tool preflight rather than rerunning it, then attempt only the uncompleted
coordinated stage on a fresh evidence path. Product code/migrations unchanged.
