# ADR-034 — physical recovery reference and inspection authority

Accepted for authorized roadmap implementation,16 November2026. The real
ROADMAP-PITR-006 drill proves recovery behavior but its unsigned SQL-fixture
inventory cannot enter the signed logical-backup/review path. Physical recovery
preserves cluster/database identity; weakening logical distinct-target checks
would also admit inspections of an original live source.

Use separate domain-signed physical reference and inspection artifacts, reusing
the existing bounded fingerprint/census, Ed25519 envelope and current-schema
validation. Do not relabel physical bytes as logical dumps or mutate legacy
proof versions. A physical reference captures an actually paused, locally
inspected PostgreSQL17 target at an explicit time/name/timeline specification,
its complete data/census, source directory declaration, target host/private
directory identity and observed recovery-log boundary. A subsequent inspector
must authenticate the reference, inspect another private target, match the exact
target specification and complete fingerprints, and bind a separate signed
inspection to that reference. Neither artifact releases quarantine.

The first implemented profile is Linux/same-host/loopback/private-owner with
PostgreSQL17 text stderr logging. Pin the canonical data directory, postmaster
PID/kernel boot ID/start ticks and actual postmaster stderr descriptor.
Recheck the process generation and connected backend parent exactly. Record SQL
and PID-file startup clocks independently; initialization occurs between their
creation, so guessed timestamp proximity cannot establish process identity. Require a recovery-stop
event followed by end-of-recovery pause from the current postmaster's live startup
child; manual early replay pause and copied/unrelated logs are insufficient.
Reject promoted targets, changed settings, live source directories, same
reference directory, unsafe files, stale/fabricated signatures, unsupported
logging/routing and incomplete migration/table/census evidence. Fingerprint in
one read-only repeatable-read transaction and recheck recovery/host identity
before commit. No probe starts/stops a service, restores files or promotes a
target. Trusted host/database administrators remain outside isolation guarantees.

Physical bundle and inventory hashes bind operator-supplied retained artifacts.
Actual bytes must match these independently declared hashes during inspection;
hash/signature verification alone does not prove backup capture, trustworthy WAL
custody or the original source directory declaration. The independently reviewed
reference records what was inspected; it does not infer arbitrary missing
history or accepted production RPO/RTO. Logs may contain sensitive SQL and stay
private; public receipts retain bounded hashes/process identities and the stop
boundary, not full logs, DSNs or credentials.

Required subsequent layers remain part of the roadmap: complete product physical
backup/archive/encryption manifest publication and admission; isolated independent
reference restore; fresh all-workspace authority/content/holds reconciliation;
separate immutable original/reference checks through physical review; retained
quarantine and no operational release until supported commissioning and independent
acceptance. Reuse the existing quarantine/reconciliation transaction and audit
contracts. Define an explicit physical review format before adding admission;
never coerce new proofs into logical VerifiedBackup/Restore wrappers. Then
qualify installed CLI/recovery failures, topology/custody, archive monitoring,
RPO/RTO and HA/fencing. The proof library alone does not complete DEP-012/G4.

Alternatives rejected: accepting unchanged cluster IDs in logical verification;
renaming a physical clone to masquerade as a logical restore; trusting a generic
paused flag as proof of reaching a target; treating a signer-supplied inventory
as executed restoration; adding a second database or recovery service. These
weaken provenance or add unnecessary architecture.

No database migration or runtime permission expansion is needed for the first
proof layer. Existing logical artifacts/readers remain compatible. Rollback
removes new inspection commands/library consumers while preserving physical
artifacts and source/target data; old readers reject their distinct domains.
Production recovery/schema/release integration needs its own tested migration/
rollback plan if persistent contracts change. Development acceptance requires
real encrypted WAL targets, separate clones, signatures, complete fingerprints,
live-log identity and denial paths; installed/production acceptance stays separate.

Operator increment: six physical nocctl commands use explicit private inputs,
independent reference authority and exclusive outputs, without loading deployment
secrets. Seal/verify recheck retained bundle/inventory and captured log-prefix
bytes; live capture/check retain kernel/directory/current-log admission. See the
[operator runbook](../PHYSICAL_RECOVERY_OPERATOR.md). Archive publication and
current-authority/physical-review integration remain required.

Physical publication implementation follows the
[base/archive/admission plan](../plans/ROADMAP-PHYSICAL-ARCHIVE.md). Separate
`noc.physical-base-manifest` and `noc.physical-archive-manifest` domains bind actual
vendor-verified base files and retained WAL/encryption. The original physical
reference/inspection formats retain their narrower observations. Physical review
must require authenticated publication alongside them and match source/artifact/
replay bounds; standalone signer-supplied hashes cannot satisfy that admission.
Reuse existing storage-key/GnuPG tools with exact private filesystem inventory and
exclusive extraction. Initial one-timeline Linux-amd64/native-PG17 support is
explicit and rejects unsupported links/tablespaces/layouts. Complete product
archive/current-authority/physical review and operational commissioning remain
required; a filesystem/proof increment cannot authorize production recovery.

Publication-bound admission is a read-only continuation under the
[admission/review plan](../plans/ROADMAP-PHYSICAL-ADMISSION.md). It requires all
four authenticated base/archive/reference/inspection domains and their exact
source/base/artifact sizes/native version/timeline/backup-consistency/retained-WAL/
replay binding. Source/reference/target paths must be disjoint, with distinct
captured directory/process identities. ReplayLSN records an end and may equal
the exclusive retained-WAL end. The offline `physical-admission-check` rechecks
retained ciphertext/inventory and both captured log prefixes, then publishes an
unsigned `noc.physical-publication-check` with `fresh_review_required=true` and
`release_supported=false`. It consumes no credential/private key and performs
no decryption, live inspection or SQL mutation. Future physical review must
re-authenticate the original inputs; this check is never its own trust root.
Existing logical and standalone physical observation formats remain unchanged.
Fresh current authority/content/holds/immutable originals and physical review
require the remaining explicit format/transaction work in the plan; this bounded
publication check does not satisfy or release that gate. No migration or runtime
permission change is needed for the read-only increment.

[The physical review supporting decision](PHYSICAL_RECOVERY_REVIEW.md) now
defines a separate schema1 physical review domain and the complete original-row/
current-authority contract. Its target admission locks the installation gate
before comparison and quarantines in that same transaction, retaining a separate
durable fence before later reconciliation. Format/design acceptance is not
implementation or installed qualification; that remaining work stays open.
