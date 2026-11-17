# Physical current-authority reconciliation

ROADMAP-PHYSICAL-007 continuation, 17 November 2026. Follow
[ADR-034](../decisions/PHYSICAL_RECOVERY_REVIEW.md) and the existing
[admission plan](ROADMAP-PHYSICAL-ADMISSION.md).

Implement a commissioning CLI that authenticates the entire physical publication
and independently current installation/checkpoint cohort, commits or retries the
existing physical quarantine, then applies each workspace's signed restrictive
access and retention evidence using the existing serializable transactions.
Inside every transaction, after locking the installation gate, compare the exact
committed physical receipt and selected checkpoint binding. A preflight alone
must not authorize an intervening changed gate. Preserve the logical entry points.

Each workspace access/evidence commit remains independently durable. A later
failure retains quarantine and earlier receipts, returns an incomplete result,
and never reports successful reconciliation or releases normal operations.
Retries return the existing receipts. Preserve all originals, current-authority
inputs and audit history. No new store, schema, API, dependency or permission.
The CLI serves isolated commissioning; application UI integration is not applicable.

Acceptance: actual PG17/schema030 physical target pairs and built CLI; complete
two-workspace access/evidence receipts and audits, stable retries, unchanged
quarantine and normal-operation refusal; actual transaction-level receipt and
checkpoint mismatch refusal with no commit; existing recovery races and vet.
Record fixture evidence separately from newer hold/ledger and complete immutable
original-row review, which remain required for full physical qualification.

Rollback removes the new CLI/physical callers, preserves nested receipts and
quarantine, and retains the original logical consumers and signed artifacts.
Production execution remains subject to explicit approval. Temporary same-host
SQL fixtures do not qualify custody, host/media/key loss, HA, capacity or RPO/RTO.

## Transaction-local gate and audit integrity — 17 November 2026

Before the complete original-row review, close an identified current-authority
fence gap: the quarantine retry validates relational receipt/gate/audit linkage,
but later access/evidence transactions formerly checked only receipt equality
and the selected checkpoint. A gate clock/checkpoint/reason or admission audit
could change after preflight while receipt bytes remained unchanged, allowing a
retry to return success without validating that linkage.

Reuse one recovery validator in quarantine retry and both reconciliation
transactions after their exclusive gate lock. Require schema1/no-release receipt
and physical binding, exact relational recovery/installation/initial workspace/
checkpoint/clock, complete unique workspace/checkpoint census, the selected
signed checkpoint and exact per-workspace admission/quarantine audit contents,
actor, resource and cardinality. Preserve purely logical gates and existing APIs.
Malformed or missing metadata must fail closed. No table, migration, permission,
dependency or release operation is introduced.

Acceptance: demonstrate the old defect with the existing disposable real pgx
test; then prove both direct physical and legacy access/evidence consumers refuse
changed gate clock/checkpoint/reason and admission/quarantine audits while the
carried receipt stays unchanged. Exact memberships/receipts survive every denial;
restored metadata retains stable retries. Execute the full frozen physical CLI
four-target lab, scoped recovery/platform races and vet. This bounded integrity
fix does not claim the pending fresh original/unknown-field/newer-control review.

## Fresh original-row review — ROADMAP-PHYSICAL-009

Implement the separate ADR-034 physical schema1 source/manifest. Authenticate
the complete publication/current checkpoint cohort and retained bytes before
connections. Read the original paused reference and promoted quarantined target
in separate read-only repeatable snapshots; recheck actual host/directory/inode/
postmaster/start clocks/endpoint/replay, original reference census/schema/full
fingerprints, retained logs and source refusal before and after comparison.

Recompute the applied access plan from the actual original baseline after only
the quarantine credential disablement. Compare exact carried plan/receipts,
restrict membership without dropping unknown columns, compare every untouched
row, and enumerate only exact quarantine/workspace/notification/job mutations.
Compare complete original history prefixes and authorized new append cardinality,
actors/linkage/fields. Compute quarantine and evidence import/compaction counts
from actual originals; do not trust self-declared receipt counts. Generate expected
retention rows from signed controls while retaining original unknown columns and
unspecified JSON fields; preserve terminal controls and original history/ledger.

The read-only `physical-review`, offline `physical-review-seal`/
`physical-review-verify` and fresh `physical-review-check` commands use explicit
private authority/connection/output files and the separate physical signature
domain. No migration, runtime grant, dependency, mutation or release command.
Rollback removes these consumers and retains all originals, signatures, receipts
and quarantine. UI/API integration is not applicable to these commissioning tools.

Acceptance separates (1) real PG17.12/schema030 TEMPLATE component comparison
with newer controls/hold/ledger, exact restriction/revocation, unknown physical
column and receipt/unrelated-append/reference denials; (2) actual encrypted
physical four-target pairs and complete original/source/signature/fresh-check/
tamper/resume CLI; (3) the remaining combined actual physical newer-authority/
hold/ledger scenarios. The first two scopes cannot close the third or DEP-012/G4.
Record exact executed commands, failed evidence, skips and immutable source/input
identities in the existing report and handoff. Independent custody, estate,
host/media/key loss, HA/capacity and production RPO/RTO remain external gates.

### Peer-review corrections

Before full combined qualification, refuse unrepresented original control JSON
under the existing gate/workspace transaction, with whole-database fingerprints
proving no import/compaction/receipt/audit mutation for policy/hold/run keys,
including explicit null. Preserve a failing pre-guard reproduction. This guard
does not implement unknown-key reconciliation; a preservation migration remains.

Bind appended audit/lifecycle timestamps to their actual relational transaction
cohort, preserving the distinction between `now()` and `clock_timestamp()`.
Prove six one-second audit/lifecycle corruptions are refused with unchanged
receipts and that exact restored clocks pass. Execute the actual pgx scenario
three times under the race detector and rerun the frozen physical CLI matrix.
The signed retention-floor fixture must use PostgreSQL microsecond precision;
do not relax production comparisons to accommodate fixture nanoseconds.

Evidence-metadata correction is implemented: fresh `physical-review-check` returns
a dedicated unsigned result carrying the signed review digest, distinct actual
observation ID/check clock/inspector identity, match flag and no release. Only a
copy is normalized for comparison with the signed capture. Signed/offline formats
remain unchanged. The frozen physical CLI tests must verify both initial and
resumed check outputs preserve those fresh identities/clocks and refuse changed
originals without publishing a successful result. Older development check output
clocks retain their original capture meaning.
