# PostgreSQL physical backup and WAL recovery

Execution result: [final report](../reports/ROADMAP-PITR-RECOVERY.md) and
[aggregate](../../artifacts/verification/roadmap-pitr-20261115/summary.json)
record installed005 IMPLEMENTED/PASSED/PILOT_VALIDATED for the bounded drill:
eight race pass events/zero skips or failures, frozen compile/vet, exact target
fingerprints, encrypted base/WAL recovery and complete owned cleanup. Four
predecessors stay failed. Full production authority/DEP-012/G4 stays UNQUALIFIED.

ROADMAP-PITR-006,15 November2026. Continue the authorized full roadmap after
the completed bounded multi-store drill. One agent; preserve Sentinel and all
operational/shared services. No production or destructive operation is selected.

## Acceptance

1. Freeze the recovery/evidence/dbschema packages, migration set and new lab
   tooling only. Use PostgreSQL17.11 tools, a new private checksummed source
   cluster, complete schema001–030 and clearly labeled SQL fixtures in two
   workspaces. Prove non-owner runtime RLS separately from privileged backup.
2. Execute real `pg_basebackup` with streamed required WAL and SHA256 manifest,
   run complete `pg_verifybackup`, and establish separate committed A/B/C states
   with full existing schema/table fingerprints. Record actual server commit
   timestamps, WAL segments, restore point, timeline/cluster and rollback state.
   Archive completed WAL through bounded durable exclusive private-file copies.
3. Preserve actual base backup and all completed WAL, encrypt the bundle through
   the existing GnuPG implementation, remove original plaintext bundle/key file,
   recover from a private key copy and verify the recovered bytes/inventories and
   `pg_verifybackup`. Wrong key/digest, altered base files and archive corruption
   must fail. This encrypted physical bundle is lab evidence, not an existing
   logical-backup/storage artifact or new production recovery authority.
4. Stop the owned primary before restoration. Use new isolated clones of the
   recovered backup, no streaming fallback or application startup, and explicit
   original timeline. Exercise exact B commit with time inclusivity false/true,
   named after-B restore point, and inclusive C commit. Compare complete
   fingerprints and record loss/exclusion by actual committed operations.
   Pause at targets and prove read-only recovery before manual lab promotion.
5. Missing/corrupt required WAL and a future target must remain unavailable and
   must not silently become a writable primary. Test promoted named-target
   timeline branching/restart persistence, original source unavailability, RLS
   and existing SQL quarantine/session/credential/reactivation fences. Any direct
   SQL quarantine digest is explicitly a fixture, not signed checkpoint review.
6. Retain exact inputs/tool identities, raw outputs, real encrypted base/WAL
   evidence, failures, per-stage timings, target boundaries, owned cleanup and
   current-source identities. Update existing task/backlog/status/build/runbooks.
   Do not translate tiny same-host timings into production RPO/RTO/HA acceptance.

## Boundaries

Physical clones preserve PostgreSQL cluster and database identities. Existing
logical restore proof admission requires a distinct target database or cluster;
it must not be bypassed or advertised as physical-restore approval. Determine
remaining physical artifact/current-authority/review integration from the actual
drill. Significant production recovery-authority changes require an ADR before
implementation; this lab adds no migration, product API, format or dependency.

Do not alter archive settings on an existing cluster, disable checksums or
durability, perform failover on shared systems, expose recovered credentials or
start operational API/workers. Restore directories and data must be new/private;
validate all archive names, paths, object types, lengths and hashes. Cleanup may
delete only newly owned temporary directories after all owned processes stop;
retain them if cleanup cannot be proven. Keys stay outside retained bundles.

Full DEP-012/G4 needs commissioned archive/custody/monitoring, supported topology,
current-authority reconciliation and measured recovery objectives. Native stores,
IdP/vault, hardware/power/media loss, independent custody/operator acceptance,
HA/quorum/fencing and signed offline lifecycle remain separately open gates.
