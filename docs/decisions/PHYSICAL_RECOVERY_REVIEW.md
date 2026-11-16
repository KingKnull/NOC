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
