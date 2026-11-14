# Schema028 certificate-history recovery verification

14 November 2026. This ENG-002 increment extends the existing logical-backup regression to retain native identity, configuration, certificate history and old-fingerprint sample receipts. It preserves concurrent renewal implementation and all historical evidence. No new migration, production deployment or production data operation was performed by this increment.

The previous schema025 restore pilot did not cover the certificate history introduced by schema028. The archive implementation already fingerprints every supported public table; this work adds explicit installed acceptance for that boundary in [the live backup test](../../backend/internal/recovery/backup_live_test.go) and [the native fixture/checks](../../backend/internal/recovery/backup_native_live_test.go).

## Executed scope

The test creates independently named disposable source/target databases on PostgreSQL17, applies the complete embedded schema028 migrations, exports a shared snapshot, fingerprints the complete supported schema/data, writes an actual `pg_dump` archive, signs/verifies its proof, encrypts it with actual GnuPG/AES256, removes the initial key file, decrypts with an independently retained key copy and restores with actual `pg_restore`. A deliberately concurrent source write stays outside the captured snapshot.

The native SQL fixtures are explicitly identified as test data. Their certificate strings are unusable; hash/journal references do not claim acquired original content. They include an active generation2 agent, retired generation1 certificate, pending generation3 certificate, configuration/enrollment metadata and a generation1 receipt with exact sequence `9007199254740993`. Issuance/activation data transitions use the real transactional SQL fences without disabling triggers or isolation.

After restore, every native fixture row, including generated columns, matches its source exactly. SQL historical-capture admission accepts the old capture before retirement, rejects a later old-key capture, accepts the current activated generation and rejects pending-generation capture. Attempts to change retained certificate issuance, delete history or rewrite the receipt digest fail with `42501` and leave the signed snapshot valid. A valid atomic activation of the restored pending generation succeeds at the SQL boundary, and the resulting changed authority correctly fails comparison with the original signed archive. This SQL fixture activation does not prove authenticated endpoint activation or restored key possession.

Existing archive checks independently reject missing migration1 concealed by equal count/maximum, altered admission credits, series identity, log-source metadata and workspace metadata. Actual runtime readiness and PGX quarantine/access rollback/retry also pass against schema028.

## Evidence and reproduction

Base Git revision was `f832b43` with preserved uncommitted work. Installed snapshot002 and regression snapshot001 each retain SHA256 identities for all754 backend files. Their frozen source stayed unchanged throughout each run, and all recorded file identities still matched the working tree when each result was captured. A passing snapshot does not qualify subsequent edits.

| Check | Actual result | Retained evidence |
| --- | --- | --- |
| Focused installed race run, snapshot002 | Exit0;22 passing test/subtest events;0 failures;0 skips | [Summary](../../artifacts/verification/recovery-history-installed-028-002.json), [events](../../artifacts/verification/recovery-history-installed-028-002.jsonl) |
| Complete schema/recovery race regressions, separate current-source snapshot | Exit0;129 passing test/subtest events;0 failures;0 skips; genuine PG/GnuPG cases enabled | [Summary](../../artifacts/verification/recovery-history-regression-028-001.json), [events](../../artifacts/verification/recovery-history-regression-028-001.jsonl) |
| Actual PostgreSQL17 standalone027→028 upgrade/replay, semantic schema fingerprint and SQL recovery/admission guards | Exit0;3 tests passed;0 skips; scoped files unchanged | [Summary](../../artifacts/verification/recovery-schema-028-001.json), [log](../../artifacts/verification/recovery-schema-028-001.log) |
| Scoped Go vet, frozen installed snapshot002 | Exit0 | [Log](../../artifacts/verification/recovery-history-vet-028-002.log) |

Snapshot001 also passed22 events without skips; snapshot002 supersedes its matching scope after separating workspace-change and native-activation assertions and making issuance clocks explicit. Both artifacts remain retained. The initial shell invocation exited1 before compilation because its relative scratch path resolved inside `backend/`; subsequent runs used the absolute workspace scratch/cache paths. That preflight failure is not a test result.

Documentation review checked the report links, six artifact pins, the incoming report links and the affected diff successfully. The retained [documentation check](../../artifacts/verification/recovery-history-doc-check-028-001.json) records concurrent changes in the platform network replay/installed files, `sentinel_renewal_live_test.go` and `logs_ingest.go`. Recovery source, schema declaration and migration028 still matched the passing snapshots at review. Their unchanged coverage remains valid; the snapshots do not certify those later edits or the complete current tree.

Commands executed from each named frozen `backend/` snapshot with Go1.26.10 on PATH:

```bash
go test -race ./internal/dbschema ./internal/recovery ./internal/platform \
  -run '^TestBackupLive|^TestStorageLiveGnuPG|^TestCurrentMigration|^TestDeclaredCheckpoint|^TestCurrentSchema|^TestRuntimeRequiresComplete|^TestRuntimeSchemaReadiness|^TestRecoveryLivePGX' \
  -count=1 -json
go test -race ./internal/dbschema ./internal/recovery -run '^Test' -count=1 -json
go vet ./internal/dbschema ./internal/recovery
```

These installed tests require a dedicated disposable PostgreSQL17 server with database-creation/complete-backup authority, `NOC_TEST_ADMIN_URL`, private credentials supplied only through the subprocess environment, `NOC_PG_BIN=/usr/lib/postgresql/17/bin`, `NOC_TEST_GPG=1`, GnuPG and private workspace scratch/cache. The actual server used loopback55489 and the existing `noc_acceptance_lab` admin database; helpers created, checked and removed their own separate databases. The shared lab cluster was preserved. Backup inspection intentionally requires trusted complete/BYPASSRLS authority; these results do not establish non-owner runtime RLS acceptance.

The standalone checks ran from the root with `PYTHONPATH=tests/integration`:

```bash
python3 -m unittest -v \
  test_postgres_schema.PostgreSQLSchema.test_sentinel_certificate_upgrade_from027_preserves_existing_identity_and_receipt \
  test_postgres_schema.PostgreSQLSchema.test_recovery_complete_schema_fingerprint_binds_semantics \
  test_postgres_schema.PostgreSQLSchema.test_telemetry_admission_constraints_grants_atomic_rollback_and_recovery_schema
```

SHA256 artifact pins:

| Artifact | SHA256 |
| --- | --- |
| Installed002 summary | `3db74ec1148e0176398361608dbe177a9593869d95c5fe239dfcc6d47b00ecad` |
| Installed002 events | `3be5413741a28f1e81c70534622c39f9ae777abe46320d4a8cec0607938e0542` |
| Regression001 summary | `44d76f1326e584cf0b3cf2d21c17d18ad2a6ce5563141e13699723ed8423cab3` |
| Regression001 events | `22eda2e80c3678ad7f29b810fa45c051a18759452cd227254a5a17b5120971c6` |
| Schema001 summary | `510ad0f0f560cfed8ba6b9e52296fe0f5b9e44a5e10bc5fea6adf791702a3d39` |
| Schema001 log | `0228d11534c3d298942f11959e65ac3027ae8ebcb36dbc23944d830524119594` |

## Qualification and next work

Implementation and declared verification are complete for this regression increment. Native release and complete disaster recovery remain UNQUALIFIED. The archive preserves database authority and receipt references; it does not restore endpoint identity/pending private keys, endpoint outbox keys/checkpoints, protected metric/log originals, VictoriaMetrics or VictoriaLogs contents, external evidence artifacts or independent signing custody. The test database fixtures are not a customer estate or an authenticated renewal pilot.

Next: complete the separately owned native certificate-renewal mTLS/process/store acceptance, then verify coordinated restoration of authority/history, matching identity/outbox/original keys and actual metric/log stores before making recovery or RPO/RTO claims. Signed packages/updates/rollback, CA/compromise/expired-unissued recovery, history reclamation, fleet/storage/host-loss tests, HA/PITR and independent operational release remain open under the full-platform plan.
