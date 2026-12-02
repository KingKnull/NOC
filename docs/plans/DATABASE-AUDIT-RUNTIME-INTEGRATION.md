# DB-AUDIT-001 — restricted-runtime domain integration repair

Date:2 December2026. Authorized scope: attached database audit Phase2, verified
DB-AUD-001/013, after saving the [Phase1 baseline](../reports/DATABASE_AUDIT.md).
Decision: [ADR-053](../ARCHITECTURE_DECISIONS.md#adr-053--complete-existing-domain-runtime-grants-and-rls).

## Cause and intended change

Schema035–042 added13 workspace domains without ordinary runtime grants or
RLS. Their Go handlers call existing discovery-style SQL helpers. Repair those
existing integration contracts together, with no new storage or broad runtime
powers. Preserve current table contents, generated columns, triggers, terminal
states, append-only evidence, application authorization and all historical SQL.

Add migration044 to ENABLE/FORCE the existing transaction-local workspace
policy on those13 tables. Grant SELECT/INSERT to13, UPDATE only to the eight
mutable-control tables; explicitly refuse UPDATE on five immutable run/
observation/receipt tables and DELETE on all13. Startup must verify required
runtime-domain access and forced RLS, not only migration version/function
presence. Extend exact schema/recovery guards and declared additive checkpoint
planning support through044; schema043 remains read-only-planning supported.

## Acceptance and verification

1. Save actual pre-fix restricted-role failures using a fresh private PostgreSQL
   cluster and generated disposable databases/roles. Never use production DSNs.
2. For all13 tables, insert valid labelled rows through actual Go SQL helpers in
   two workspaces with overlapping object IDs. Prove raw RLS scope, transaction
   context reset, foreign INSERT/UPDATE rejection, no-context/invalid-context
   denial, least-privilege operations, terminal-state update and immutable
   evidence protection. Existing pool reuse/error/cancel checks remain required.
3. Startup readiness must reject a missing grant, missing/disabled/FORCE policy
   or unsafe domain write grant; restore the owned fixture before the next case.
4. Apply044 to a retained043 fixture and replay complete migration history;
   retained rows/kinds/history must remain intact. Verify ledger and current
   recovery migration-set guards, additive checkpoint compatibility and old
   current-schema admission refusal. Do not rewrite earlier migrations.
5. Run relevant Go unit/live/race/static checks and migration/schema integration
   checks; report actual scopes/skips. The component tests do not certify all
   authenticated HTTP workflows, production tenant isolation or restore/HA.

## Deployment, failure and recovery

This is safe migration development, not production execution. The migration
uses transactional metadata/policy changes and the existing migration runner
lock; ALTER TABLE requires an operational lock window. Obtain the existing
required authorization before live deployment. Back up and validate current
schema/data/key/custody according to the existing runbooks before migration.

If migration fails, its transaction rolls back; preserve evidence and diagnose,
never reset data. For deployed rollback, keep044 row protections and repaired
least privileges; do not disable RLS to run an older binary. Current-version
admission intentionally refuses schema mismatches. Use a reviewed compatible
binary or the existing verified backup/restore/quarantine procedure. No down
migration or deletion is supplied. This additive schema does not qualify a
current multi-store restore merely because old schema030 pilots passed.

Implementation/verification/qualification evidence and exact next action belong
in the existing DB-AUDIT-001 task/report and build-status records.

## Executed increment — 2 December2026

The [repair report](../reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) retains
pre-fix42501/readiness failures, the additional reproduced Zeek enrolled-key
substitution defect and the repaired evidence. Migration044 therefore also
repairs that one BEFORE UPDATE key fence using JSON source fields; the other
provenance/terminal/append-only triggers are preserved. No stored key is rotated
or rewritten. Actual final race scope passes185 events/zero skips including
all13 SQL domains,117 readiness-drift cases and retained96-table043→044
upgrade/full replay. Full backend vet/tests pass with3112 test/subtest passes
and97 declared skips. Scope remains component/source integration, not production
or exhaustive SQL-backed HTTP qualification. Next audit defect: DB-AUD-002.
