# Recovery schema compatibility blocker

Source check: 14 November 2026. Implementation 0.1.0. The current migration set ends at schema 021, but backup and recovery tooling still enforces schema 020. The complete recovery workflow is incompatible with the current migration set. This is an implementation gap as well as an open live qualification gate.

| Boundary | Current source | Consequence |
| --- | --- | --- |
| SQL quarantine and evidence import | [Migration 021](../backend/db/migrations/021_telemetry_admission.sql) rewrites `quarantine_installation` and `apply_recovery_evidence` to require migration maximum/count 21 | Schema-020 SQL acceptance is historical after applying the current definitions |
| Logical backup capture | [Backup capture](../backend/internal/recovery/backup.go) requires schema maximum/count 20 | Capture rejects a migrated schema-021 primary |
| Current installation census | [Installation capture](../backend/internal/platform/installation_capture.go) requires schema maximum/count 20 | Current census rejects schema 021 |
| Signed backup, storage, restore and review proofs | [Backup/installation validators](../backend/internal/recovery/proofs.go), [storage validator](../backend/internal/recovery/storage_proofs.go) and [restore/review validators](../backend/internal/recovery/review_proofs.go) require `DatabaseSchema == 20` | Schema-021 artifacts cannot pass these validators |
| Access, evidence and content reconciliation | [Access import](../backend/internal/platform/recovery.go), [evidence import](../backend/internal/platform/recovery_evidence.go), [content preservation](../backend/internal/platform/preservation_capture.go) and [reconciliation validator](../backend/internal/evidence/reconciled.go) require schema 20 | Go and the updated SQL gates disagree |
| Final recovery review | [Review capture](../backend/internal/platform/recovery_review.go) requires schema maximum/count 20 and emits schema-020 review sources | Current-schema review cannot complete |

The schema-020 runbooks and verification artifacts describe their original implementation scope. They are not instructions for a supported schema-021 recovery. Do not relabel or re-sign old artifacts to claim current compatibility, bypass the schema checks, or downgrade a live database to make them pass.

Closure requires a declared supported schema/artifact compatibility contract, matching Go and SQL validation, and complete backup/census coverage of the admission buckets and series registry. Preserve exact original rows, quarantine, current authority, legal holds and independent signing custody. Then capture, encrypt, restore, reconcile and review a genuine schema-021 backup on an isolated installation, including incompatible-version rejection and current-content preservation. Independent operational release, PITR and measured RPO/RTO remain separate gates.

This check read source only. It did not run a database, backup, restore or test suite. Catalogue rows SEC-014, DEP-010, DEP-011, DEP-013, DEP-014 and DEP-021 remain partial; see the [current project gap audit](PROJECT_GAP_AUDIT.md).
