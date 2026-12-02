# Recovery schema compatibility and integrity

2 December 2026 current-source contract: schema **047** under
[ADR057](ARCHITECTURE_DECISIONS.md#adr-057--exact-log-work-clock-indexes-and-bounded-legacy-merge).
[Actual SQL/upgrade evidence](reports/DATABASE_LOG_WORK_PLANS.md) covers populated
043–046→047/full replay and complete recovery admission. Read-only additive
checkpoint planning retains046. Full archives remain schema-bound; historical
030/032 pilots are not relabelled.047 adds indexes/private frozen clock helpers,
not a coordinated restore; older chains retain046's physical backfill. Production
migration/locks/WAL/disk/backup approval and coordinated047 RPO/RTO/HA/custody/
release qualification remain open. Never edit an indexed immutable body behind
stored keys or reset old data to obtain migration admission.

2 December 2026 earlier paging contract: schema **046** under
[ADR-055](ARCHITECTURE_DECISIONS.md#adr-055--bounded-paging-reads-and-exact-notification-clock-keys).
[Paging evidence](reports/DATABASE_PAGING_BOUNDS.md) records retained043/044/045→046
upgrades/full replay and complete recovery SQL ledger guards. Read-only additive
checkpoint planning includes043/044/045; this does not upgrade old full backups.
046 physically backfills a derived lookup column, validates consistency and
builds indexes: plan backup/WAL/disk/lock requirements before authorized execution.
No production migration or coordinated046 restore was run; current-schema
RPO/RTO/HA/custody/release remain UNQUALIFIED. Historical pilots below retain
only their actual frozen schema scope.

2 December2026 earlier runtime-domain contract: schema **044** under
[ADR-053](ARCHITECTURE_DECISIONS.md#adr-053--complete-existing-domain-runtime-grants-and-rls).
The [runtime-domain report](reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) records
actual retained043→044 upgrade/full replay across all96 tables, complete
quarantine/evidence ledger guards and additive checkpoint planning support.
This is not a backup/restore test. Full backups retain exact schema identity;
no historical artifact is relabelled. Existing schema030 physical/multi-store
pilots below retain their actual scope. Current044 coordinated restore,
production RPO/RTO/HA/custody and normal release remain UNQUALIFIED.

17 November current source declares schema **032** under
[ADR-037](decisions/TOPOLOGY_PROFILE_RECOVERY.md). New checkpoint payload schema2
requires a complete signed connector/profile census; retained payload schema1
bytes/signatures remain compatible for historical and topology-free scope.
Schema1 cannot reconcile a profile-bearing target. Full backups still require
their matching database release; a checkpoint bridge cannot upgrade or relabel an
old archive. Additive032 extends the existing owner-only evidence transaction
and exact ledger admission while preserving031, originals and quarantine.
See [current SQL verification](reports/TOPOLOGY-RECOVERY-DATABASE.md).
The earlier schema030/031 qualification records below retain their frozen scope.

15 November [physical PostgreSQL/WAL drill](reports/ROADMAP-PITR-RECOVERY.md)
passes actual checksummed17.11/schema001–030 basebackup/encrypted archive and
four exact time/name target fingerprints over77 tables. Timeline2 restart,
non-owner RLS and existing SQL quarantine/session/credential fences pass; three
unavailable targets fail without promotion. This SQL-fixture lab does not
change schema/proof admission or bypass the logical distinct-target check.
Production physical artifact/current-authority/review integration, commissioned
archive/custody and full DEP-012/G4 remain UNQUALIFIED.

The earlier FIM source declared schema **030**. The [FIM integration report](reports/SENTINEL-FILE-INTEGRITY.md)
records actual029→030 upgrade/replay and schema030 encrypted PostgreSQL archive/restore
of FIM receipts, reviewed snapshots and baseline pointers alongside existing software
and certificate history. Recovery001 passes19 race events/zero skips and restored
immutable fences. Complete ledger/checkpoint/SQL recovery guards advance together.
Unusable SQL original/key references do not qualify actual endpoint/original/VM/VL
restore. The prior029 proof retains its original schema and scope.

Schema029 historical evidence: The [software inventory report](reports/SENTINEL-SOFTWARE-INVENTORY.md)
records actual 028→029 upgrade/replay and schema029 encrypted PostgreSQL archive/restore
of typed receipts, reviewed snapshots and publication pointers. Complete ordered
migration admission and current SQL recovery guards advance together. Native SQL fixture
references are explicitly unusable; this does not qualify actual endpoint/original-key
or VictoriaMetrics/VictoriaLogs restoration. All older schema proofs retain their
original scope.

Current-source reconciliation: 14 November 2026. The earlier schema-020/021 blocker below is historical. At the start of the recovery implementation check, embedded migrations and `dbschema.Current` declared schema024. Discovery advanced it to025; migration026 adds previously rejected log admission scopes; native enrollment027 and certificate history028 advance the current source to028. Each step retains its declared additive checkpoint compatibility and advances SQL quarantine/evidence-import complete-ledger guards together. Read the common declaration and applied migration set before using a recovery artifact. The executed schema025 evidence below retains its original boundary; [the schema028 certificate-history report](reports/RECOVERY-CERTIFICATE-HISTORY-028.md) provides independent current-schema database archive/restore evidence.

Schema028 verification passed actual encrypted PostgreSQL archive/restore with active/retired/pending native certificate history and exact old-fingerprint sample receipt metadata, complete migration-ledger readiness and PGX recovery fences. Its final installed race run passed22 test/subtest events with0 skips; full schema/recovery races passed129 events with0 skips; three actual standalone SQL upgrade/fingerprint/guard checks and scoped vet passed. This proves the report's declared database boundary and preserves earlier evidence. Endpoint identity/outbox/original keys and actual metric/log store restoration remain unverified here; native and full multi-store recovery remain UNQUALIFIED.

The [log receipt verification](reports/SENTINEL-LOG-RECEIPTS.md) runs actual non-owner PostgreSQL27 receipt/restart/RLS behavior and separately tests a true025→026 quota upgrade, unchanged metric balances and idempotent026 recovery-guard bridging. Source006 schema/recovery race tests pass with live backup and GnuPG cases explicitly skipped. It does not establish schema027 multi-store backup/restore or production recovery acceptance.

## Current admission contract

Later15 November [installed platform qualification](reports/ROADMAP-INSTALLED-LOOP.md)
executes the full selected backup/quarantine/installation/current-content tests
with real PostgreSQL17/schema030 and race detection:4 required tests/13 pass
events plus47 actual non-native SQL cases, zero skips/failures. The prior shared
compile obstruction is historical; original failed evidence remains failed.
Real-API console/paging/ownership and collector/store/COMMIT component scenarios
also pass their declared scopes. Coordinated actual collector originals/keys/
VictoriaMetrics/VictoriaLogs restore, PITR/HA/custody and production identity or
independent release acceptance remain unqualified.

15 November [current CLI/database qualification](reports/ROADMAP-RECOVERY-CLI.md)
independently verifies the source-bound schema030 CLI fixtures and genuine
encrypted PostgreSQL archive/restore. The explicit `recovery-database --race`
pilot scope passes129 Go test/subtest events and47 non-native SQL isolation/
recovery cases, zero skips/failures;65 exercised source identities match current
source. The full platform attempt remains failed on a concurrent compile error.
This database-only scope does not qualify platform reconciliation, native
identity/originals, coordinated VM/VL/key restore, installed OIDC or release gates.

- [The declared schema](../backend/internal/dbschema/schema.go) is authoritative for new backup/installation/recovery proofs. Artifact format versions are independent. Read-only checkpoint compatibility is explicitly enumerated and does not authorize restoring a complete backup from a different database schema.
- [Runtime readiness and migration preflight](../backend/internal/platform/database.go) require the complete embedded migration set to match the declared version. Runtime readiness reads the complete ordered applied-version ledger. Matching only maximum/count is insufficient: replacing migration 1 with version 0 preserves both aggregates while concealing the required migration.
- [Trusted recovery identity admission](../backend/internal/recovery/database.go) checks that same complete applied ledger inside the caller's snapshot. Backup capture, installation census, restored snapshot inspection and recovery review reuse this boundary. Unknown, missing, duplicate and nonpositive versions fail closed.
- [Original archive](../backend/internal/recovery/backup.go), [ciphertext](../backend/internal/recovery/storage.go) and [storage-key](../backend/internal/recovery/storage_key.go) readers use no-follow, nonblocking opens before regular-file/size validation. A FIFO without a writer previously blocked before those validations; it now fails immediately. This does not expand accepted file types or weaken private-key permissions.
- New migrations must update the declared current schema, retained-checkpoint compatibility and current SQL recovery gates together. Historical proofs must retain their actual schema and signing provenance; do not relabel them or bypass current checks.

## Executed verification and remaining qualification

| Check | Evidence and scope |
| --- | --- |
| Regression before file-reader fix | `go test ./internal/recovery -run '^TestRecoveryInputsRejectFIFOWithoutWriter$' -count=1` failed: archive, ciphertext and key each blocked until the two-second subprocess deadline |
| Schema and recovery regression after fix | `go test ./internal/dbschema ./internal/recovery -count=1` passed; complete-set, invalid-set and protected FIFO tests included |
| Race regression | `go test -race ./internal/dbschema ./internal/recovery -count=1` passed; installed backup test remained skipped because `NOC_TEST_ADMIN_URL` was not yet supplied |
| Focused platform recovery regression | `go test ./internal/platform -run 'TestRuntimeRequiresCompleteDeclaredEmbeddedSchema\|TestRecovery\|TestInstallation\|TestPreservation\|TestCurrent' -count=1` passed; live PGX cases remained skipped without the dedicated test server |
| Focused platform race regression | `go test -race ./internal/platform -run 'TestRuntimeRequiresCompleteDeclaredEmbeddedSchema\|TestRuntimeSchemaReadinessRejectsLedgerGapAtSameCountMaximum\|TestRecovery\|TestInstallation\|TestPreservation\|TestCurrent' -count=1` passed; dedicated PostgreSQL cases remained skipped |
| Actual PostgreSQL readiness/backup/restore | [Retained schema-025 run](../artifacts/verification/recovery-integrity-installed-025-001.json) passed with 23 test/subtest events, no failures/skips and unchanged scoped source hashes; [JSON event log](../artifacts/verification/recovery-integrity-installed-025-001.jsonl) records the complete selected run |

Initial local commands above ran from `backend/` with `/usr/local/go/bin/go` and `GOCACHE=/tmp/noc-recovery-integrity-go-cache`. The final installed race run used workspace `.local/atlas-build/` cache/scratch, a dedicated disposable PostgreSQL 17 server and `NOC_TEST_GPG=1`. Test databases were independently created, validated and removed by their existing helpers; private credentials were loaded only into subprocess environments.

The real exported-snapshot archive and restored target included admission buckets, series registry, original log source/history metadata and an immutable flow row with exact `9007199254740993` octets. Genuine GPG encryption/decryption and recovery from an independently held key copy passed. Full archive/table fingerprint comparison, misleading migration-ledger rejection, admission/series/log-source tamper rejection, runtime readiness, direct SQL quarantine/evidence guards and PGX quarantine/access rollback/retry all passed. The SQL bridge was replayed idempotently before invalid-ledger checks. This proves those controlled local component paths; it does not certify non-owner runtime concurrency, complete multi-store restoration or supported production-host operation.

This increment is a fail-closed source change and focused regression result, not complete platform disaster-recovery qualification. PostgreSQL backup/restore cannot preserve external metric samples, encrypted original log journals, VictoriaLogs partitions, evidence artifacts or independently held keys by itself. Coordinated multi-store restoration, access/hold reconciliation, independent operational release, PITR, HA, supported-estate drills and measured RPO/RTO remain separate gates.

## Historical schema-020/021 blocker

The following source-only finding is retained as the original snapshot. It is superseded for today's source by the common `dbschema` contract and the current migration set; its historical test limits remain unchanged.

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
