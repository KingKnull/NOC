# Original rows and history through recovery

14 November compatibility check: the current migration set ends at 021, while Go backup/recovery checks still require 020 and updated SQL gates require 021. The workflow below describes its original schema-020 scope and cannot qualify current-schema recovery. See the [compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) before using these procedures.

Recovery review format 3 requires a second isolated, read-only restore of the same independently signed complete content backup. The reviewer verifies that reference's complete schema, workspace census and raw table fingerprints inside the exact transaction used for comparison. It compares the quarantined target to the original rows and the precise transformations performed by quarantine/access reconciliation. A count-only check cannot establish original content preservation.

This extends [complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) and [signed recovery review](RECOVERY_REVIEW.md). This preservation increment introduced no migration; its original implementation used schema 020. The current migration set ends at 021, with the [recovery compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) still open. Review formats 1 and 2 are rejected; the backup/preservation/storage formats remain unchanged. No operational release is implemented.

## Prepare the original reference

Capture, separately seal, protect and genuinely recover the complete current-content archive and its independent origins/checkpoints through the existing procedures. Restore the same verified archive into two isolated PostgreSQL 17 databases with matching encoding/locale and required local roles. No application, ingress, collector or paging process may attach to either original restore. The reference includes original sessions, credentials and runnable work, so its isolation is part of commissioning.

Run the complete pre-quarantine content inspection on the operational recovery target and independently seal the exact original/content inspection under the existing separate trust keys. Quarantine and reconcile every indexed workspace in that target. Keep the reference in its original snapshot state, with complete inspection authority and read-only review transactions. It must differ from both the reviewed target and the recorded original source database/cluster identity.

The application does not automatically create or restore the reference. A different database name is an identity check, not proof of host/network isolation. Use the qualified isolated restore procedure, protected credentials and original signed archive; do not construct a reference from the already quarantined database.

## Capture and freshly check the review

Supply the complete six origin signatures and independently indexed checkpoint directory from [the review runbook](RECOVERY_REVIEW.md). In addition to the target credential, configure the reference credential through a separate file:

```bash
export NOC_RECOVERY_URL_FILE=/run/credentials/nocctl/recovery-url
export NOC_REFERENCE_URL_FILE=/run/credentials/nocctl/reference-url

bin/nocctl recovery-review "${noc_review_origins[@]}" \
  --reason 'Verify complete retained original rows against the isolated signed snapshot' \
  --output /protected/review-source.json

# On the independent review host, examine and seal the assertion and origins:
bin/nocctl recovery-review-seal "${noc_review_origins[@]}" \
  --source /protected/review-source.json \
  --key /offline/review-private.pem \
  --output /protected/review-manifest.json

bin/nocctl recovery-review-check "${noc_review_origins[@]}" \
  --manifest /protected/review-manifest.json \
  --key /trust/review-public.pem \
  --expected-sha256 '<independently-recorded-review-digest>' \
  --output /protected/fresh-review-check.json
```

Keep credentials private and out of arguments. `NOC_REFERENCE_URL` also supports direct configuration; setting both direct and `_FILE` forms is refused. Existing secret-file size/empty-value handling applies. Capture/check require both connections and a 30-minute deadline. Offline sealing/manifest verification need independent artifact trust but no connection credentials; they authenticate the assertion without replaying either database inspection.

The current target and original reference are read in separate read-only repeatable-read snapshots. Both require explicit superuser/BYPASSRLS authority and actual PostgreSQL 17/schema 020 support. The complete reference fingerprint must match the signed backup before any derived row comparison. A previously asserted restore check or inspection from another transaction cannot substitute for this actual reference check. Raw row bodies are hashed in process and do not appear in the review artifact or CLI output.

The source records scope `complete_workspace_reconciliation_with_verified_original_rows`, the actual reference inspection and `original_rows` with scope `complete_original_rows_after_exact_recovery_transformations`, complete original row/table counts, retained-prefix cutoffs and `content_verified=true`. Every reference and prefix binds to the same independently authenticated backup. Fresh verification re-inspects the reference, keeps its database/cluster identity bound to the signed review, rechecks every current workspace and compares the complete current target hashes. Success keeps the installation quarantined.

## Exact comparison rules

| Tables | Required result against the original reference |
| --- | --- |
| Ordinary operational data, inventory batches, retention policies/holds/runs/history/ledger and every other unaffected table | Exact original full raw row fingerprints, including identities, physical columns, versions, nested JSON and unknown fields |
| Sessions and OIDC state | Completely removed by quarantine |
| Connector credentials | Every original row retained byte-for-byte in normalized raw evidence, with only `active=false` |
| Memberships | Original rows/identity/role retained; inactive identities lose membership authority; active site sets receive the exact sorted set applied by reconciliation |
| Jobs | Completed jobs remain exact; every other original job has only state/owner/lease reset and exactly one generation increment; original receipt, attempts, due times, admission and other fields remain exact |
| Notifications | Only live intent states receive the exact cancellation, owner/lease reset, one physical/data version and generation increment, recovery marker and original quarantine timestamp; completed and previously cancelled rows remain exact |
| Workspaces | Active originals become suspended with one version increment, quarantine reason and physical gate time; suspended/archived originals remain exact in this current checkpoint-bound archive workflow |
| Installation recovery gate | Exact original row with the checked quarantine identity, initial checkpoint/workspace, reason, physical time and receipt replacement |
| Audit, workspace lifecycle, access receipts and evidence receipts | Every original raw row remains in the exact retained prefix; later recovery entries may append and must also satisfy the separate current receipt/lifecycle/audit checks |

Derived transformations retain every unspecified physical column and JSON field. They execute against the independently verified reference, then use the same table domain, C ordering, raw PostgreSQL JSON text and length framing as the complete backup hash. Current rows must match the full expected result, so deleting an original and inserting another row with the same total count cannot pass.

Physical PostgreSQL timestamps normalize to UTC. Notification JSON retains the exact `started_at` text emitted in the quarantine session's receipt, including a non-UTC offset; substituting a re-formatted clock would lose original serialized evidence. Membership site sorting is an explicitly authorized transformation, not omission of site authority.

For each append table, the original reference supplies its actual maximum `created_at`. The current raw rows at or before that cutoff must hash to the complete original table proof with the same row count and identities. Equal/tied original clocks are included. Editing an old row, moving its clock beyond the cutoff or replacing it with another ID changes that proof. An originally empty prefix has no cutoff. Every supported append table must be indexed, including empty ones.

This checks every original row, while separate review checks validate current reconciliation entries. It does not declare arbitrary later entries authorized merely because the original prefix survives. A backward clock step or a later append at an old cutoff can conservatively fail the review; resolve clock/recovery provenance and repeat the qualified procedure. Do not omit original history or weaken the cutoff comparison to obtain a passing result.

## Verification and unfinished recovery work

Three added Go/race cases cover complete original prefix/row census and independent backup binding, fabricated backup denial before transactions, required reference configuration, original reference/target alias denial and legacy/false preservation assertions. Two PostgreSQL standalone tests execute the exact derived SQL against real quarantine transformations, check non-UTC serialized clocks, preserve completed work and detect credential/job/notification changes with unchanged counts. They also prove valid later audit append, old-body rewrite and clock-movement denial. Standalone mode does not establish pgx/RLS concurrency or protected archive provenance.

CLI/OpenSSL review smoke uses correctly labeled metadata fixtures under separate origin/checkpoint/review keys. It checks format 3, required original-row assertions and origin/signature/publication denials; it runs no database restore or encryption. The preservation CLI archive/TOC smoke remains a synthetic descriptor fixture.

The disposable actual current-content live test now restores its actual captured archive into both the target and reference, then exercises all-workspace quarantine/access/evidence/review/fresh checking, old audit-body tamper and reference-body tamper. The storage origin in that subtest is explicitly synthetic; no encryption/custody success is implied. The installation live metadata-fixture review test uses an actual disposable TEMPLATE clone as its reference, which does not qualify signed archive provenance. Both remain explicitly skipped without `NOC_TEST_ADMIN_URL`.

Actual permitted-host complete recovery, genuine encryption and independent key recovery, protected custody, concurrent failure/restore exercises, PITR/external identity/configuration/secrets recovery, independently approved release and measured RPO/RTO remain open. Content after the selected archive's snapshot is still outside its recovery point. Follow [build status](BUILD_STATUS.md) and [acceptance gates](TESTING_AND_ACCEPTANCE.md).
