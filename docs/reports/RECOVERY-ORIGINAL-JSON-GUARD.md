# Recovery original JSON preservation guard

17 November 2026. Owner: backend engineering agent, integrated by the principal
engineer. Scope: fail-before-mutation admission for original versioned retention
JSON in the existing Go recovery evidence transaction, actual-pgx negatives and
the peer review findings needed for the physical original-row contract.

## Requirement and implementation

[ADR-034](../decisions/PHYSICAL_RECOVERY_REVIEW.md) requires preservation of
unspecified original JSON fields. The existing signed checkpoint projects a fixed
field set; `apply_recovery_evidence` replaces a newer policy/hold/run JSON body
with that projected record. An additional original key can therefore disappear
before a later physical original-row review refuses the transformed target.
The physical expected-row generator preserves unknown original keys, while the
reused exact signed-control comparator accepts only the signed JSON. The existing
SQL/trigger contract consequently cannot reconcile such extra-key originals.

[recovery_evidence.go](../../backend/internal/platform/recovery_evidence.go)
now reads original policy/hold/run keys under the existing serializable,
gate-locked transaction and rejects any top-level key outside the signed contract
before import, history/ledger publication, inventory compaction or the evidence
receipt. Null-valued keys are retained keys and receive the same refusal. Existing
immutable/terminal controls and triggers remain enforced. Failure leaves original
data and earlier access/quarantine phases intact. The error names the affected
table; it does not print keys, values, credentials or original payloads.

This is a data-loss prevention guard. It does not implement unknown-key recovery
or protect direct invocation of the unchanged SQL importer by a trusted database
owner. Supporting those originals requires a separately accepted SQL/trigger
preservation and physical comparison contract. No migration, schema, dependency,
permission, API or production operation changes are introduced. Rollback removes
only this guard and its regressions, retaining originals and quarantine; doing so
reopens the known refusal gap and is not a qualified recovery recommendation.

## Verification record

Implementation: IMPLEMENTED. Verification: PASSED for the declared corrected
actual-pgx guard/phase-clock and independent reproduction scope. Qualification:
PILOT_VALIDATED only for the bounded same-host PostgreSQL17.12/schema030 SQL
transaction component; full physical recovery/platform remains UNQUALIFIED.
Blocker: NONE for this bounded correction; unknown-key reconciliation is unsupported.

[recovery_live_test.go](../../backend/internal/platform/recovery_live_test.go)
adds six policy/hold/run unknown-key negatives with ordinary JSON values and null.
Each compares the complete database fingerprint before and after the refused Go
operation; receipts, controls, inventory, audit and the recovery fence must remain
identical. It also adds one-second clock-corruption negatives for the access,
evidence, quarantine and physical-admission audits plus both lifecycle phases,
with exact restoration and successful unchanged review. These exercise the
principal engineer's separate relational phase-clock correction.

The first local compile check exited 0 but SKIPPED the actual SQL test because
`NOC_TEST_ADMIN_URL` was absent; it verifies compilation only. The database agent's
first frozen actual PostgreSQL17.12/schema030 race run completed owned cleanup but
FAILED: 99 Go pass events, six failure events and zero skips. All six JSON cases
passed in each of three repetitions, but full original-row review failed before
the clock cases because the manually signed fixture floor carried nanoseconds
while PostgreSQL `timestamptz` stores microseconds. The fixture now uses
`UTC().Truncate(time.Microsecond)` before signing; the strict product comparator
is unchanged. The failed capture remains evidence and is not reported passed.

The corrected second frozen run's actual PostgreSQL17.12/schema030 race command
PASSED 135 Go pass events, zero failures/skips in three repetitions, including
all six JSON and six phase-clock negatives per repetition. Scoped vet passed.
Its overall runner later FAILED while preparing a read-only temporary baseline
copy; owned cleanup completed. That assembly failure does not invalidate the
completed primary command or count as successful baseline reproduction. The
database agent corrected permissions on its temporary copy only and repeated
the complete runner with unchanged product/test identities. Both attempts remain
in [the evidence directory](../../artifacts/verification/physical-original-rows-20261117).

The final third frozen runner completed with exit 0 and owned cleanup. Actual
PostgreSQL17.12/schema030 races PASSED 135 Go pass events over 45 unique parent/
subtest names in three repetitions, zero failures/skips. Every one of the six
JSON cases and six clock cases passed three times (18 passes in each group).
Scoped vet passed. The separate pre-guard frozen source reproduced the policy-key
loss: `err=<nil> key_survives=false`, one failing leaf plus two parent failure
events, zero skips. Its expected nonzero test result demonstrates the original
erasure; the runner records it separately from corrected successful behavior.

The [final aggregate](../../artifacts/verification/physical-original-rows-20261117/clock-json-transactions-summary.json)
retains the failed first two attempts, exact final commands/results and limits.
The independent verifier rechecked 534 corrected and 534 baseline source
identities, 12 artifact hashes and required case outcomes with exit 0. Final
guard/test/phase-clock identities match their frozen inputs; a later unowned
physical qualification test delta is itemized separately. Execute the verifier
from the repository root:

```bash
python3 artifacts/verification/physical-original-rows-20261117/verify-clock-json-transactions.py
```

The corrected frozen command uses the declared Go 1.26.10 toolchain and the
runner's isolated PostgreSQL administration environment:

```bash
go test -race ./internal/platform -run '^TestRecoveryLivePGXQuarantineAccessRollbackAndRetry$' -count=3 -json -timeout=3m
go vet ./internal/platform
```

These command successes apply to their frozen component sources. They do not
qualify complete physical recovery or independent production custody. No original
source or completed SSE evidence was overwritten. Next action: integrate the
bounded result into existing recovery/task records, then implement the separate
fresh-check observation contract and the remaining declared qualification scope.

## Remaining review findings

At the peer-review snapshot, the successful physical fresh check normalized its new observation ID
and capture clock to the signed historical source for exact comparison, then
publishes that historical `captured_at` without a separate current `checked_at`
or reviewed-manifest digest. [physical_original_review.go](../../backend/internal/platform/physical_original_review.go)
does execute the new inspection; its output does not separately identify that
inspection time. A dedicated physical check contract should retain the manifest
digest and actual check time while comparison ignores only observation identity.
The parent subsequently implemented a separate unsigned check observation with
the review digest and actual ID/clock/inspector, normalizing only a comparison
copy. That later source and its physical installed010 qualification are outside
the frozen JSON/clock transaction evidence above. The existing physical report
records their actual results; earlier installed evidence is preserved.

Actual physical restoration with newer hold/ledger/terminal-control and unknown
retention JSON scenarios, independent checkpoint/key custody, installed estate,
media/host loss, HA/fencing, capacity and production RPO/RTO qualification remain
open. The fixture verifies SQL/component behavior, not those qualifications.
