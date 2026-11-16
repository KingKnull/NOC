# Physical base capture, encrypted WAL publication and admission

Continuation of ROADMAP-PHYSICAL-007 / [ADR-034](../decisions/PHYSICAL_RECOVERY_PROOFS.md).
The proof CLI is implemented; [its installed009 evidence](../reports/ROADMAP-PHYSICAL-PROOFS.md)
does not establish product archive capture. Full roadmap execution remains
authorized; operational Sentinel work and production operations remain excluded.

[Installed013](../reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013)
and [source-bound summary](../../artifacts/verification/physical-proofs-20261116/summary013.json)
qualify actual product capture/2023 entries/vendor verification, concurrent
migration-lock refusal, nine CLI commands/47 outcomes, four recovery targets,
225 frozen Go regression passes/three skips and cleanup. Whole-tree wrapper
rejection for unrelated Sentinel test drift and the earlier missing deployment
fixture remain retained. Items1–2 and base CLI are implemented for the declared
profile; items3–6 remain required.

[Installed014 retained-WAL increment](../reports/ROADMAP-PHYSICAL-PROOFS.md#retained-wal-selection-and-record-integrity--installed014)
implements the item3 admission prerequisite: exact12 complete segments/actual
record validation and foreign-header/CRC/missing/unknown-member refusals with
the source stopped.245 frozen regressions/three skips, four recovery targets,
47 CLI outcomes and owned cleanup pass. WAL observations remain unsigned and
do not prove a time/name target. Encryption/publication/extraction and physical
review under items3–6 remain required; no new WAL CLI is delivered in this increment.

Current encrypted publication/extraction increment: **IMPLEMENTED / PASSED /
PILOT_VALIDATED** for fresh PG17.12/schema030/Go1.26.10/GnuPG2.4.7 same-host SQL
fixtures. [Current report](../reports/ROADMAP-PHYSICAL-PROOFS.md#encrypted-physical-publication-and-extraction--runtime-resume-installed003)
and [aggregate](../../artifacts/verification/physical-archive-runtime-resume-20261116/summary.json)
record eight installed pass events/zero skips, four target pairs,54 CLI outcomes,
277 frozen regression events/three live skips,532 source identities,300 artifact
hashes,18 signatures,16 log prefixes and cleanup. Four new protected archive
commands deliver deterministic encryption/signing/vendor-checked extraction;
private plaintext staging and no-release semantics remain explicit. Fresh001/002
version failures remain FAILED. Earlier ignored evidence and pending jobs were
absent after runtime replacement; installed013/014 claims above are historical,
not currently revalidated artifacts. No installed015/016 job is running.

Items1–4 and the command portion of item5 are implemented for this bounded
profile. Mandatory publication-bound inspection/admission under item5 and fresh
physical review under item6 remain required. Full physical/platform scope remains
IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE for continued safe development.

[Publication-bound admission](../reports/ROADMAP-PHYSICAL-PROOFS.md#publication-bound-admission--installed001)
now implements the offline publication/reference/inspection binding portion of
item5. Frozen installed001 passes all four target pairs/eight binding checks,
66 CLI outcomes,302 regression events/three live skips and cleanup. Full fresh
physical review/quarantine under item6 remains required; the
[explicit physical review format/transaction decision](../decisions/PHYSICAL_RECOVERY_REVIEW.md)
is accepted for development. Next: same-transaction publication/current-checkpoint
quarantine admission and fresh original/current-authority review.

## Required implementation and acceptance

1. Capture a real checksummed PostgreSQL17 base backup from an explicitly bound
   local normal primary with current migration admission. Pin source directory,
   connected backend/postmaster/kernel identity and configuration. Use existing
   trusted pg_basebackup/pg_verifybackup tools, no command-line credentials,
   exclusive private destination and synchronized completion metadata. The base
   manifest's system identifier/WAL ranges must match the inspected source. Do
   not claim that pre/post SQL fingerprints describe a physical backup snapshot.
2. Independently sign a distinct physical-base source. Retain a bounded complete
   filesystem census including empty directories, per-file hashes/bytes, official
   manifest hash and observed source metadata. Recheck all actual files during
   sealing/admission; unsupported aliases, special files/tablespaces, changed
   inputs, schema/source changes and incomplete captures fail. Preserve unknown
   failure residue and refuse overwrite; a completion source is published last.
3. Publish an encrypted physical base plus retained WAL using the existing
   storage-key/GnuPG workflow and separate physical archive signature domain.
   Authenticate the base before consuming files. Validate complete segment sizes,
   PostgreSQL17 headers/system ID/timeline/positions, gap-free selected history,
   official backup-required WAL and actual WAL record integrity. Bound all files,
   directories, compressed/decompressed bytes, keys, metadata and work. Signature
   trust, storage-key custody, source capture and WAL completeness are independent.
4. Provide exclusive verified extraction into a new private staging directory,
   with no service execution or promotion. Authenticate independently held archive
   hashes/keys before decrypting, then check plaintext hash, exact archive census,
   every member, vendor backup/WAL integrity and the complete input binding. Reject
   traversal/special/link/duplicate/unlisted/missing/oversized/truncated members.
   Failed extraction publishes no success/completion marker and preserves original
   inputs. Test wrong keys, missing/corrupt WAL and interruptions with owned labs.
5. Add actual existing nocctl capture/seal/publish/verify/extract commands and use
   product outputs in independently restored physical reference/target inspections.
   Require authenticated physical publication alongside both signed inspections
   for physical admission. Bind exact source, base/WAL ranges and inspected replay
   point; old standalone declarations retain their narrower contract.
6. Implement fresh all-workspace current-authority/content/holds/original/reference
   physical review through the existing quarantine/reconciliation transactions.
   Define the physical review format before persistent admission changes; preserve
   strict logical admission and every original/current version/lease/audit fence.
   No automatic operational release. Then qualify archive monitoring, disconnected
   lifecycle, recovery/HA/fencing/capacity, commissioned custody and independent
   acceptance. Product scope remains IN_PROGRESS until these required layers pass.

## Initial support and risks

First archive profile: Linux amd64, PostgreSQL17 native little-endian WAL/8192-byte
blocks, one timeline, ordinary private cluster files, no external tablespaces or
filesystem links. Reject unsupported profiles explicitly; never infer successful
recovery from a signer or readiness flag. The complete physical instance includes
roles and other databases, so source/restore custody and isolation are required.
Private plaintext staging remains sensitive and is not a host-loss/key-custody
guarantee. Do not remove source data or change production archive configuration.

Use a spread checkpoint, existing temporary streaming slot behavior, cancellation
and bounded child output. Backup load and long admission transactions need later
measured capacity/commissioning. Changes use existing Go/pgx/GnuPG/PostgreSQL
dependencies, not an overlapping backup service or store. No migration is needed
for filesystem publication; any later persistent review change needs its own
tested compatibility and rollback. Reversible rollback removes new consumers and
retains all original/source/archive/evidence artifacts; old readers reject the
distinct physical domains. No destructive or production operation is authorized.
