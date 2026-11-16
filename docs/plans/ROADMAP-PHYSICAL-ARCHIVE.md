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

Active encrypted publication/extraction increment: `physical_archive.go` and
`physical_archive_proofs.go` implement deterministic bounded USTAR/gzip,
independent base/archive signatures, exact ciphertext/plaintext/inventory/key
binding, existing AES256/MDC round trip and exclusive complete/vendor-checked
extraction. Four new `physical-archive-*` nocctl commands use protected inputs
before deployment secret loading. Component format/signature/adversarial/late-
decryption checks pass; final frozen installed015 is running actual PG17/GnuPG/
CLI publication/extraction and four target restores. Implementation IN_PROGRESS
for qualification of this increment; verification PARTIAL; qualification
UNQUALIFIED until the actual run completes. Full physical review and publication-
bound admission remain required; no operational release or production operation.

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
