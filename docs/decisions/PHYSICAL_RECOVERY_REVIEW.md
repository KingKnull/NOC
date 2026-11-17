# ADR-034 supporting decision — physical review and quarantine admission

Accepted format/transaction design for authorized development,16 November2026.
Implementation and installed qualification of this complete review remain open.
See [publication/admission plan](../plans/ROADMAP-PHYSICAL-ADMISSION.md),
[original decision](PHYSICAL_RECOVERY_PROOFS.md) and existing
[logical review implementation](../../backend/internal/platform/recovery_review.go).
This is a PostgreSQL recovery review, not certification of other platform stores
or permission for production operations.

## Separate proof contract

Use schema1 `noc.physical-recovery-review-source` and signed
`noc.physical-recovery-review-manifest` with scope
`complete_postgresql_physical_reconciliation_with_verified_original_rows`.
Do not extend logical ReviewSource schema3, its VerifiedBackup/Restore inputs or
logical identity checks. Physical cluster/database identity remains unchanged;
distinct host-bound directories/endpoints/process generations establish the
supported clone separation. Every source, signed manifest and check retains
`release_supported=false`. A self-declared source is never a trust root.

| Required source field group | Actual meaning and mandatory verification |
| --- | --- |
| Source/version/scope/ID and capture actor/clock/reason | Strict bounded format and explicit no-release scope |
| Publication origins | Exact authenticated physical base/archive/reference/pre-quarantine inspection manifest identities/hashes; full source/base/WAL/artifact/replay binding recomputed from all four envelopes |
| Current installation origin | Exact independently expected signed installation manifest and complete sorted workspace/checkpoint census; no missing or additional domain |
| Every current checkpoint | Raw signature verification against independent protected latest digest/key; exact installation/workspace/name/state/version/capture/cursor binding, complete bounds and total byte budget |
| Durable quarantine | Actual recovery ID, start clock, initial checkpoint binding, canonical receipt hash, complete workspace count and no-release metadata |
| Current physical target | Same authenticated inspection directory/inode/endpoint/host and origin database/system ID; actual connected backend/postmaster kernel identity, private PID-file and independent start clocks rechecked through the capture; supported promoted local server only |
| Reference inspection | Fresh actual paused reference in its separately bound directory/process, target settings/log/replay/census and full fingerprints equal the authenticated reference; never substitute an old unsigned row assertion |
| Complete current workspace cohort | Signed current state/checkpoint plus actual target state/version/cursor, original quarantine/evidence lifecycle and exact access/evidence receipt identities/hashes/audit linkage |
| Installation fence | No sessions, OIDC state, active credentials/workspaces, unfenced leases/jobs or live paging intents |
| Complete data and original rows | Current full schema/table fingerprints, original table/row count and exact retained prefixes; compare actual original contents through only the enumerated permitted transformations below |

Seal and verify must re-authenticate every carried origin and checkpoint and
recompute their source bindings; they cannot accept an earlier unsigned
`noc.physical-publication-check` as authority. Fresh check repeats live authority,
content, gate and original/reference inspection; changed snapshots fail. Latest
checkpoint custody is an external requirement: timestamps or signatures alone
cannot establish that a supplied checkpoint is the most recent one.

## Original-row and current-authority contract

Inspect reference and target in separate actual read-only repeatable-read
transactions, each with complete migration/schema/RLS visibility admission.
First prove that the full reference fingerprint/census still equals the signed
reference. Then compare every source row and unknown field against the target.
Keep table names/domains, C ordering and length framing from existing recovery
fingerprints. Hashes of counts or subsets are insufficient.

Permitted transformations are exactly those currently performed by
`quarantine_installation`, `ReconcileRecoveryAccess` and `apply_recovery_evidence`:

- Remove sessions/OIDC states; disable credentials without replacing other fields.
- Fence each unfinished job with the exact state/owner/lease/generation change;
  preserve done jobs. Cancel only the enumerated live paging states with the
  original generation/version increment and actual quarantine clock; retain
  all other notification content.
- Suspend originally active workspaces with the exact version/clock/reason;
  optionally carry the signed archived state, greatest retention floor and
  existing-or-signed archive clock through the exact evidence lifecycle. Validate
  state/version/clock/reason separately and preserve all other original fields.
- Restrict membership from the original baseline according to the actual carried
  signed plan; never broaden original roles/sites or reactivate an inactive user.
  Preserve original user/workspace identities and every unspecified column. The
  active/role/site projection alone does not prove the rest of a row survived.
- Import only equal/newer signed retention controls. Original immutable definition,
  hold target/reason/case/placer and run manifest/policy/requester fields must
  survive; terminal controls cannot change. Require exact original history/ledger
  prefixes and exact final signed controls, physical version/sequence/parent ID
  and generated-column identities, including all additional rows.
- Compact only exact signed executed-run/ledger-authorized original batches,
  preserving snapshot/connector/payload/provenance and all unspecified fields.
  Surviving rows retain exact empty-body/count/run/execution markers; original
  unselected bodies remain byte-equivalent. Protected hold targets must exist.
- Preserve complete original audit/lifecycle/recovery-receipt prefixes. New rows
  must have exact quarantine/access/evidence linkage and expected cardinality,
  original plans, clocks and receipt counts. Historical prefix checks do not
  authorize unrelated new audit rows or replacement of unknown columns.
- All other tables/rows remain identical to the signed reference. New current
  telemetry or application content requires a separately designed preservation
  path; current authority checkpoints cannot invent that content at a PITR target.

The existing logical original-row helper assumes its signed current-content
reference already contains current authority. A physical reference can predate
later checkpoints, so its fixed quarantine-only transformations cannot simply
be reused as proof of this complete physical reconciliation. Reuse bounded
fingerprint primitives and exact metadata/receipt/audit checks, with an explicit
physical transformation verifier. Test newer restrictions/holds/imports and
ledger compaction against actual SQL plus immutable-content/unknown-field denials.

## Admission and durable transaction boundaries

The physical commissioning path must authenticate publication and every current
checkpoint before credentials or mutation. It must then bind the actual target
to the signed pre-quarantine inspection, compare complete current data/census,
and quarantine through the existing SQL function in the same transaction.

Lock the installation gate **before** taking the admission comparison snapshot.
Normal runtime mutation shares that gate; a writer that finishes while admission
waits must be visible to the comparison. Use READ COMMITTED lock-before-inspection
or another demonstrated equivalent, and retain the gate lock through the exact
quarantine/audit commit. A stale snapshot followed by an independent connection's
quarantine call does not meet admission. Source refusal is observed before/after,
not described as durable fencing. Trusted host/database administrators remain
outside the isolation guarantee.

Quarantine is a distinct durable phase. Existing serializable current-access and
retained-evidence transactions keep their checkpoint, workspace/version/lease,
audit and retry contracts. A later failed workspace or original-row review leaves
the full installation quarantined. The final review is read-only and cannot
release normal operation, even with all signatures and snapshots matching.

No new review table, migration, service, identity or permission is presently
required: original receipts/audit are authoritative, and the signed physical
review is retained privately outside operational state. If implementation proves
a persistent publication fence is necessary, document its migration/backward
compatibility/recovery in ADR-034 before implementing it. No approval is inferred
for deployment or destructive execution. Rollback removes new physical consumers,
retains quarantine and every source/reference/current artifact, and preserves
existing strict logical contracts.

Required acceptance: installed publication-bound physical admission; exact newer
signed role/site/revocation/hold/control/ledger reconciliation across all
workspaces; fresh independent original/reference row checks; changed source,
checkpoint/census, target/process, receipt/audit, original/unknown fields, lease
and holds denied; unchanged retry/cleanup/quarantine persistence; actual gate-wait
admission race. Same-host fixtures do not qualify independent human custody,
commissioned estate, host/media/key loss, HA/fencing, capacity or production RPO/RTO.


### Durable admission binding in the existing receipt —16 November2026

The physical quarantine implementation retains schema1
`noc.physical-quarantine-binding` as `physical_admission` inside the existing
installation gate receipt, and emits one `recovery.physical_admitted` audit per
workspace. Both commit with the ordinary quarantine function under the same
exclusive gate. This supplies the persistent publication/current cohort fence
without a new table or migration; it grants no runtime permission. Existing
logical consumers retain their strict signed domains and quarantine remains.

Binding fields are the recomputed four-origin publication check, independently
signed current installation digest and sorted workspace/checkpoint raw digests.
Credentials/keys/raw checkpoint bodies do not enter this binding. Later access/
evidence receipts retain their complete raw signed checkpoint contracts. The
physical retry verifies the nested binding plus relational gate/outer receipt/
per-workspace audit linkage and live host generation; it returns the original
receipt without asserting fresh transformed-content correctness. Full physical
review must still carry/authenticate every origin/checkpoint and prove every
permitted transformation. A receipt binding alone cannot close that review gate.

Production rollout/operations are not approved. Rollback removes these new
consumers, preserves nested receipt/audit data and quarantine, and retains all
reference/publication/current authorities. No normal-operation release path is
introduced. Verification/qualification follows the existing physical report.

### Current authority phases —17 November 2026

The [reconciliation implementation](../../backend/internal/platform/physical_recovery.go)
and [plan](../plans/ROADMAP-PHYSICAL-RECONCILIATION.md) reuse the existing
serializable access/evidence transactions. After their exclusive gate lock,
each physical call compares the exact committed receipt and selected checkpoint
cohort before any write or retry. Existing logical callers also honor that cohort
when the actual gate carries physical admission; purely logical gates retain
their original proof and transaction contracts. This closes the alternate
non-initial-workspace checkpoint path without introducing logical-domain
conversion, tables, permissions or new services.

Workspace phases remain separate durable commits. The new commissioning command
returns known committed progress on a later failure, exits nonzero and preserves
quarantine. A complete phase result requires fresh original/current-authority
review and cannot release operation. No untested newer physical holds/ledger or
unknown-field transformation is claimed by this integration; those acceptance
requirements above remain. Production approval and rollback conditions are
unchanged.

### Shared transaction-local gate and audit validator — 17 November 2026

The current-authority fence includes relational recovery/installation/initial
workspace/checkpoint/clock and complete per-workspace admission/quarantine audit
linkage, beyond equality of receipt JSON. A shared recovery validator is called
by quarantine retry and both serializable reconciliation transactions under their
exclusive gate locks. It checks schema1/no-release metadata, complete unique
workspace/checkpoint census, selected signed checkpoint and exact audit contents,
actors, resource IDs and cardinality. Physical admission audits also prevent a
removed nested binding from selecting the legacy logical path. Purely logical
gates retain their original contracts. No new role, table, migration or API.

This closes a reproduced same-owner SQL corruption/refusal gap; it does not
protect against trusted host/database administrators rewriting all evidence.
Full fresh original/reference/newer-control/unknown-field review remains open.
The [reconciliation plan](../plans/ROADMAP-PHYSICAL-RECONCILIATION.md) records
acceptance; the existing [report](../reports/ROADMAP-PHYSICAL-PROOFS.md) records
actual evidence. Existing rollback and production-approval requirements apply.

### Original-row comparison and separate proof commands — 17 November 2026

The new read-only physical review uses complete original/current table hashes,
original-baseline plan recomputation, exact row deltas and signed retention rows
instead of converting a physical reference into a logical backup domain.
Unknown original columns and unspecified control JSON fields survive expected
row generation. Imported control/history/ledger identities and generated fields,
original prefixes, exact append shape/linkage/cardinality and independent
quarantine/import/compaction counts are checked. A supplied checkpoint cannot
authorize erasing original unknown fields. Missing signed authority or failed
original comparison leaves quarantine in place.

The separate `noc.physical-recovery-review-source`/manifest carries authenticated
origin/current cohort references, gate receipt hash, complete current data and
workspace proofs, original/prefix census, fence and inspector clocks. The private
authority request retains all independently signed raw origin/checkpoint files;
offline seal/verify authenticate them again. Fresh checking reexecutes the
actual paused original reference and promoted target identity/content comparison,
then requires the signed current snapshot to remain exact. Offline signatures
authenticate an assertion without replaying that database inspection.

No table, migration, permission, service, dependency or operational-release path.
The [plan](../plans/ROADMAP-PHYSICAL-RECONCILIATION.md#fresh-original-row-review--roadmap-physical-009)
separates component newer-control/unknown-column tests, actual physical original
review, and still-required combined newer physical hold/ledger acceptance. Existing
production approval, rollback and independent qualification boundaries apply.

### Unrepresented control JSON and transaction clocks — 17 November 2026

Peer review found that the schema030 importer replaces a newer control's JSON
with its signed projection. Unknown original keys can therefore be erased before
the subsequent full-row review refuses the result. Until an explicitly migrated
preservation contract exists, the gate-locked serializable Go evidence phase
refuses original policy/hold/run JSON keys outside the signed schema before any
import or compaction. Null-valued keys also require representation. This is a
data-loss prevention guard, not support for reconciling such controls. The trusted
SQL importer remains outside that Go guard; it has no runtime grant. Full unknown
JSON preservation/reconciliation remains open and needs a migration, compatibility
and recovery strategy. Existing unknown physical-column comparison is retained.

Original-row review also requires exact transaction-clock linkage of appended
audit/lifecycle records. Access and evidence audits match their relational
receipt clocks; evidence lifecycle matches its receipt; all quarantine/admission
audits and quarantine lifecycle share the quarantine transaction clock. SQL
`DEFAULT now()` differs from the gate/receipt JSON's later `clock_timestamp()`;
those different clocks cannot be compared for equality. Bounded ordering checks
remain. Single-row clock corruption must be refused before sealing. This does
not protect against a trusted administrator coherently rewriting all evidence.

No schema/version, grant, API, service, dependency or release operation changes
in this guard/comparison unit. Rollback would reopen the identified gaps; retain
originals and quarantine. The task/report records actual verification and failed
fixtures separately from these accepted implementation rules.

### Distinct fresh-check observations

The unsigned `noc.physical-recovery-review-check` result now retains the signed
review digest, recovery/installation identity, actual new observation ID, check
clock and inspector. Comparison normalizes only a copy's observation ID/capture
clock; the completed check reports the actual live capture. It cannot release
operations. Signed sources/manifests and offline verification remain unchanged.
Consumers of the earlier development fresh-check source output must adopt the
explicit check fields; historical outputs continue to mean their original
capture. Failed live comparison publishes no result. Actual physical CLI check/
tamper/refusal/resume must prove the new metadata before qualification. No
database, grant or API migration is required.
