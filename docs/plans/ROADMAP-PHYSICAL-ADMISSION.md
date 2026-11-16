# Publication-bound physical admission and fresh review

ROADMAP-PHYSICAL-007 continuation,16 November2026, under
[ADR-034](../decisions/PHYSICAL_RECOVERY_PROOFS.md) and
[archive plan](ROADMAP-PHYSICAL-ARCHIVE.md). Full roadmap execution is authorized;
Sentinel and production operations remain excluded. The
[fresh archive increment](../reports/ROADMAP-PHYSICAL-PROOFS.md#encrypted-physical-publication-and-extraction--runtime-resume-installed003)
implements vendor-verified publication/extraction. Standalone reference/inspection
signatures still have their original narrower observation contract.

## Acceptance and sequence

1. Require authenticated physical base/archive/reference/inspection together.
   Re-authenticate carried raw envelopes and compare the independently signed
   base with the complete embedded archive base. Bind source, database/schema,
   exact PostgreSQL version, target timeline, ciphertext/inventory hashes and
   sizes, backup-required/retained WAL intervals and both replay ends. Reject
   targets before backup consistency or beyond retained WAL. ReplayLSN denotes
   the last record end and may equal the exclusive retained interval end.
   Require disjoint source/reference/target declarations and distinct captured
   directory/process identities. Recheck actual retained bytes and both log
   prefixes before publishing an unsigned no-release check. Preserve all failed
   inputs and refuse output overwrite. No private key, credentials, decryption,
   SQL write or service operation belongs to this offline command.
2. Exercise that admission on all four independently restored installed target
   pairs and with the existing nocctl. Deny a valid signed matching pair whose
   replay point exceeds authenticated WAL. Verify authentication before absent
   retained-byte reads, preserved existing completions, and no failed output.
   Run frozen recovery/dbschema/CLI races and relevant vet/build checks. Retain
   source identities, outcomes, failed attempts and owned cleanup.
3. Define a separate physical review source/manifest before integrating admission
   with persistent quarantine. The review must carry publication inputs, exact
   reference and pre-quarantine inspection, current installation manifest and
   every independently verified checkpoint, actual quarantine/receipt/audit
   identities, target directory/process and complete data/row fingerprints.
   Its field/format design must account for physical clones retaining database
   and cluster identity; no logical VerifiedBackup/Restore conversion is allowed.
4. Inspect fresh all-workspace authority, content, holds, deletion provenance and
   originals in actual repeatable read snapshots. Verify the original reference
   again on its distinct paused host-bound clone, including complete schema/data.
   Compare every original row through only the transformations actually performed
   by existing quarantine/access/evidence transactions. Preserve unknown columns,
   immutable original data and retained audit/history prefixes. Signed current
   controls must not authorize a new deletion at recovery time. Model later
   access restrictions, imported newer holds/control versions and exact authorized
   body compactions explicitly; counts alone are insufficient.
5. Use existing installation-wide quarantine and serializable reconciliation
   transactions, current-version/lease/authorization and audit boundaries. Fresh
   review/check must re-authenticate origins and recompute the complete target
   snapshot. Quarantine is a separate durable phase retained after later failure.
   No automatic release. Decide a migration only if a demonstrated persistent
   contract requires one, with compatibility and recovery documented first.

## Risks, verification and recovery

Signed metadata and endpoint refusal are bounded observations, not durable
fencing or independent custody acceptance. Offline publication binding cannot
establish the current state of a stopped or changed database. The first profile
remains Linux/same-host/private owner/IPv4 loopback/PG17 text logs/one timeline.
Reject unsupported layouts and future schemas. Runtime must retain quarantine
even if review, storage, checkpoint or original/reference verification fails.
Temporary SQL/signature labs do not qualify commissioned Sanad identities,
independent review, separate-host/media/key loss, HA/fencing, archive retention,
capacity or accepted RPO/RTO.

Rollback of the read-only increment removes its new consumers and preserves all
source/publication/reference/inspection artifacts. Existing logical domains,
physical observation formats, SQL tables and runtime permissions stay compatible.
No production action is authorized. Review integration is unfinished until its
actual transactions, fresh snapshots, failure/retry and original-row checks pass.

Current state: items1–2 IMPLEMENTED/PASSED/bounded PILOT_VALIDATED. Frozen
installed001 passes eight events/zero skips, four target pairs, eight publication
checks and66 CLI outcomes;302 frozen regression events/three live skips,24 new
component races, vet/build and cleanup pass.536 source identities/344 artifact
hashes/18 signatures/16 log prefixes verify. Initial fixture-inode unit failure
stays FAILED. [Current report](../reports/ROADMAP-PHYSICAL-PROOFS.md#publication-bound-admission--installed001)
and [aggregate](../../artifacts/verification/physical-admission-20261116/summary.json)
retain exact scope. Item3 format/design is accepted in the
[physical review supporting decision](../decisions/PHYSICAL_RECOVERY_REVIEW.md);
its implementation and items4–5 remain IN_PROGRESS/NOT_RUN/UNQUALIFIED, blocker
NONE for safe development. Next: publication/current-checkpoint-bound quarantine
with gate lock before comparison, then fresh complete original/reference review.
