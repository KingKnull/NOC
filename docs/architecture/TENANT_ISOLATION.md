# Tenant isolation — current database assessment

Current047 [log-worker qualification](../reports/DATABASE_LOG_WORK_PLANS.md) preserves
bound workspace scope, forced RLS and current receipt/claim authorization. No
helper is marked LEAKPROOF and no RLS/security fence is bypassed.146 distinct
SQL/race pass events include mixed-clock selection, invisible invalid foreign
clocks, immutable-key admission and the actual nonowner batch rollback/unlocked-
backend case. This is scoped component evidence, not exhaustive API/store/
production isolation. Existing frozen043/044/046 boundaries below stay historical.

Current source continuation: [paging/schema046](../reports/DATABASE_PAGING_BOUNDS.md)
preserves workspace predicates, transaction-local scope and forced RLS. The new
projection backfill visits existing workspaces and restores prior scope; no RLS
bypass is added. Earlier178-event SQL/race evidence covers scoped selection,
claims, projection checks and pooled cancellation/reuse; final collision checks
also pass owner-only SQL. This is not exhaustive API/store/production isolation.
The043 assessment below remains the frozen baseline.

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 repair](../reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Date:2 December2026. Scope: [Phase1 baseline](../reports/DATABASE_AUDIT.md),
schema043 and actual isolated PostgreSQL17.12 checks. Full API/worker/store
isolation remains **PARTIAL / UNQUALIFIED**, not proved by the core test alone.

## Implemented threat boundary

Application authentication, RBAC, current membership, site and audience checks
remain mandatory. PG RLS provides a row boundary for ordinary authorized SQL
paths that operate under a restricted role and transaction-local workspace
context. It does not replace authorization and cannot constrain a compromised
host/DB administrator, superuser/BYPASSRLS identity or arbitrary trusted SQL
that is allowed to choose another workspace's GUC.

`database.go:RuntimeRoleReady` recursively inspects session/effective and
reachable SET/ADMIN roles. It refuses administrative, database/schema/object
ownership, schema CREATE, server program/file and unrestricted-write powers.
It is read-only admission, not permission repair. Production uses a separately
commissioned runtime DSN; dev Open migrates with administration credentials
then constructs its runtime pool with a generated role password.

`store.go:Store.With` validates the workspace UUID, begins a pgx transaction,
checks recovery state, executes `set_config('app.workspace_id',$1,true)`,
locks the workspace UI cursor, checks workspace access, then calls the domain
callback and commits. Deferred rollback covers failures. The `true` argument
makes context transaction-local; commit/rollback removes that setting before
physical connection reuse. Direct non-With paths must be reviewed separately.
Dynamic table identifiers in common Tx/discovery helpers are allowlisted;
values use parameters. Tenant scope is not an assumption attached to a pool.

## Complete catalog classification

| Classification | Actual tables | Consequence |
| --- | --- | --- |
|71 workspace-owned RLS tables | Exact names, policies and FORCE flags in [schema snapshot](../reports/DATABASE_SCHEMA_INVENTORY.md) | Policies compare workspace to nullable transaction setting and use matching WITH CHECK; core runtime tests cover only a subset |
|13 newer workspace domain tables without RLS **and without runtime SELECT** | `interface_entities`, `link_claims`, `vlan_entities`, `osquery_packs`, `osquery_hosts`, `osquery_runs`, `osquery_agent_keys`, `osquery_agent_receipts`, `zeek_sensors`, `zeek_runs`, `zeek_observations`, `zeek_sensor_keys`, `zeek_sensor_receipts` | VERIFIED integration defect DB-AUD-001. Repair grants and RLS together; do not use schema-owner credentials as a workaround |
|Five special workspace-column tables without ordinary RLS | `connector_credentials`, `coverage_due_metadata`, `installation_recovery`, `job_ready_metadata`, `memberships` | Identity, global scheduler metadata or installation-wide recovery boundaries differ. Review narrowly scoped callers/privileges before proposing policies; do not apply blanket RLS |
|Seven tables without workspace column | `installation_identity`, `oidc_states`, `schema_migrations`, `sessions`, `users`, `worker_heartbeats`, `workspaces` | Global identity/installation or scheduler records; require their own authorization and least-privilege contracts |

Missing runtime grants currently prevent ordinary runtime use of the13 domains;
this is not proof of an HTTP cross-workspace read. Conversely, SQL helpers'
explicit WHERE predicates are not a reason to add grants while leaving absent
row security. Migration035–042 declarations and actual restricted-role catalog
privileges must be treated as one integration contract.

## Actual checks and coverage limits

The completed private-cluster run applied001–043 and matching grants. Direct
SQL used overlapping asset IDs in two workspaces and verified transaction-local
scope, rollback and no-context read denial. Existing actual pgx test
`TestPooledWorkspaceIsolationLive` passed its9 test/subtest events, including
same-workspace serialization, independent scopes, concurrent reads/writes,
physical pool reuse, callback/SQL/conflict/cancellation rollback and
invalid/foreign/no-context/relationship denials. No test was skipped.

These results do not certify every newer module, worker, export, administrative
path, connection startup option or recovery transformation. VM and VL have
separate service-access and query/result-scope boundaries. Existing metric
query validation checks returned workspace/collector/asset labels and shape;
log queries scope by workspace/source and verify identity/payload cohorts.
Their complete current failure/concurrency/load/isolation matrix was NOT_RUN.

## Repair acceptance

For the13 domains, reproduce permission failure with an admitted restricted
role; test additive migration upgrade/replay; verify ENABLE and FORCE RLS,
USING/WITH CHECK, minimum per-table operation grants and denied DELETE.
Prove missing, invalid and foreign workspace behavior for SELECT/INSERT/UPDATE,
plus immutable receipt behavior and terminal key-state fences. Exercise actual
Go SQL handlers/helpers and pooled commit/error/cancel reuse. Preserve current
membership/site authorization, audit/changes and recovery schema-set guards.
Check all recovery/installation consumers before incrementing the schema
contract; a migration file alone is not a safe upgrade.
