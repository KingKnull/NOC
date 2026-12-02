# Database runtime domain integration — verified Phase 2 increment

Date: **2 December 2026**, Africa/Tripoli. Parent task: DB-AUDIT-001.
[Phase1 baseline](DATABASE_AUDIT.md) was saved before these application changes.
[Decision ADR-053](../ARCHITECTURE_DECISIONS.md#adr-053--complete-existing-domain-runtime-grants-and-rls).
[Repair/recovery plan](../plans/DATABASE-AUDIT-RUNTIME-INTEGRATION.md).

Implementation: **IMPLEMENTED** for DB-AUD-001, DB-AUD-013 and the newly
reproduced DB-AUD-014 below. Verification: **PASSED** for the declared component,
upgrade/replay, targeted race and backend regression scopes. Qualification:
**UNQUALIFIED** for exhaustive HTTP/worker integration, production deployment,
capacity and current-schema coordinated restore. Full six-phase audit and
remaining Phase2 defects are **IN_PROGRESS**. Blocker: **NONE** for the next
controlled pager-query investigation. No production migration, service restart,
credential change, queue/checkpoint operation or host collection change was
executed by this audit.

## Defects and repairs

### DB-AUD-001 — existing domains inaccessible under the runtime role

The schema043 catalog and pre-fix actual pgx run show all13 domains fail valid
runtime insertion with SQLSTATE42501 despite normal runtime admission:

- Mutable controls: `link_claims`, `interface_entities`, `vlan_entities`,
  `osquery_packs`, `osquery_hosts`, `osquery_agent_keys`, `zeek_sensors`,
  `zeek_sensor_keys`.
- Immutable evidence: `osquery_runs`, `osquery_agent_receipts`, `zeek_runs`,
  `zeek_observations`, `zeek_sensor_receipts`.

Additive `044_domain_runtime_isolation.sql` enables and forces the established
transaction-local workspace USING/WITH CHECK policy on all13. Runtime grants
now allow SELECT/INSERT on13, UPDATE on the eight mutable-control tables,
no UPDATE on the five evidence tables and no DELETE on any13. No schema-owner,
administrative, host-file/program, unrestricted-write or RLS-bypass power is
added. All historical001–043 migration bytes remain unchanged.

### DB-AUD-013 — readiness accepted missing domain isolation/access

`database.go:SchemaReady` now verifies the same17-table discovery-family
allowlist used by SQL helpers: table access, ENABLE/FORCE RLS, the single
expected workspace policy including USING/WITH CHECK and unsafe write grants.
Existing discovery/SNMP tables are included; the13 missing domains are not a
separate contradictory allowlist. `discoveryMutable` distinguishes immutable
run/observation/receipt evidence from mutable controls.

Readiness rejects missing SELECT/INSERT/required UPDATE, extra DELETE, even a
column-level UPDATE on immutable evidence, disabled/unforced row security,
missing/replaced/broadened or additional permissive policies. This is a
read-only fail-closed capability check, not automatic grant/policy repair.
The canonical policy comparison is verified against PostgreSQL17.12 and the
existing policy contract; alternate server-major/deparser output requires its
own compatibility verification, not disabling the check.

The earlier migration-ledger test performed readiness with an administration
pool. It now retains that pool only for fixture ledger mutation/replay and uses
a separately admitted non-owner runtime pool for actual application readiness.
Its complete-set, misleading-count/max and SQL recovery-admission assertions
remain in place and pass.

### DB-AUD-014 — enrolled Zeek public-key substitution accepted

A new direct SQL regression showed `zeek_sensor_keys` accepted a changed public
key while enrolled. Source: migration042's
`zeek_sensor_keys_retirement_terminal`, which used NEW's STORED generated state
inside BEFORE UPDATE and did not enforce enrolled public-key identity.
The first repaired-grant run exposed this independent fence defect; the failing
evidence is retained, not hidden by a memory test or broader privilege.

Migration044 replaces that function using JSON source fields, preserving the
sensor/key/public-key/fingerprint/algorithm identity on every update and
rejecting any update after retirement. The existing osquery key fence and all
other provenance/terminal/append-only triggers remain unchanged. Existing key
rows are not rotated, rewritten or asserted authentic by this migration.

## Upgrade and recovery contract

The declared current schema is now **044**. The migration advances the exact
SQL quarantine/evidence complete-set guards; `dbschema` retains043 in the
explicit additive read-only checkpoint planning path through044. This does not
authorize restoring or relabelling a full043 backup as044. Existing normal
installation, current membership/site/actor, audit/history, optimistic version,
lease and recovery quarantine boundaries remain required.

The live upgrade test creates a distinct owned database from the actual frozen
001–043 scripts and a byte-for-byte schema043 runtime-grants fixture (SHA-256
`65ee051ff31db94c60aaad0bb22af13ce2736d71ee60fc10c6ed9d0e642ee5df`). It confirms
all13 domains lack access/RLS before upgrade, seeds two workspaces with
26 labelled domain rows and overlapping IDs, retains an anomaly-baseline record
and its history, and captures rows across **all96 tables**. Actual Go `Migrate`
upgrades and fully replays the history. All retained table rows and old ledger
rows are identical afterward; only the new version44 ledger row is excluded
from the retained043 comparison. Current SQL recovery guards advance and the
upgraded restricted runtime passes capability admission and per-workspace reads.
No table is added or dropped.

This proves bounded metadata/row-preserving upgrade/replay, not a physical or
coordinated store restore. Live execution still requires a backup validated by
the established procedures and an authorized lock/deployment window. ALTER TABLE
requires locks; this lab does not measure estate migration duration. On failure,
the existing migration transaction rolls back. Never reset data or disable RLS
for an older binary. Use a compatible reviewed release or the existing verified
restore/quarantine procedure. No destructive down migration is provided.

## Actual verification and retained failures

Evidence root: `artifacts/verification/database-domain-runtime-20261202/`.
Every SQL run uses a newly created private Unix-socket-only PostgreSQL17.12
cluster, generated owned databases/roles and owned cleanup. No production DSN
was read. Source identities are retained per run and unchanged during that run.

| Evidence | Actual outcome / interpretation |
| --- | --- |
| `pre-fix/` | Expected failure reproduced:13 runtime INSERT42501 failures plus readiness accepting missing FORCE. Kept as defect evidence |
| `post-fix/` | Initial domain isolation checks passed; existing ledger test failed because it still ran runtime capability admission as administration. Fixture corrected to use a real restricted runtime, without weakening ledger checks |
| `post-fix-key-fence/` | Expanded readiness tests passed, but Zeek public-key substitution returned nil instead of42501. Kept as DB-AUD-014 evidence |
| `post-fix-race/` |166 test/subtest pass events, zero fail/skip after the key-fence repair; later upgrade test not yet present in this historical run |
| `final/` | **185 test/subtest pass events, zero fail/skip**, race enabled; includes all13 SQL domain isolation cases,117 grant/policy drift cases, retained043→044 upgrade/full replay, current-schema/SQL recovery-ledger guards, existing pool concurrency/reset/rollback/cancel and existing interface/VLAN/link/osquery/Zeek regressions |
| `regressions/vet.log` | Full backend `go vet ./...`: exit0 |
| `regressions/tests.log` | Full backend `go test ./... -count=1 -json -timeout=5m`: exit0; **3112 test/subtest passes,0 failures,97 declared skips** with names in summary; no external test DSNs configured for this broader run |
| Cleanup/source preservation | Every owned lab cluster stopped and removed; final captured source hashes still agree; only five pre-existing captured source files intentionally changed and all001–043 migration hashes preserved |

The final command is retained in `final/summary.json`; it runs `go test -race`
for `./internal/platform ./internal/dbschema` with the exact named runtime,
pool, schema, interface/VLAN/link/osquery/Zeek pattern. The lab and broader-suite
runners are retained beside the evidence. Tests use the manifest-compatible
Go1.26.10 toolchain. Durations are execution times, not capacity measurements.

The new SQL tests use labelled synthetic database rows and explicit synthetic
Store membership context. They prove helper/row-boundary/pool behavior, not a
signed agent's capture or a complete authenticated HTTP workflow. Existing
signed HTTPS osquery/Zeek regressions passed separately with their memory Store;
do not combine those scopes into an installed PostgreSQL/HTTP/producer proof.
The broader suite's97 skipped tests are not claimed as passing; the separately
executed target SQL/race scope has no skips.

## Modification record

| File | Reason / risk addressed | Migration / verification | Remaining limit |
| --- | --- | --- | --- |
| `backend/db/migrations/044_domain_runtime_isolation.sql` | Workspace RLS and verified Zeek key immutability | Additive044; actual fresh/upgrade/replay and race regressions pass | Locks/current-schema restore and live rollout unqualified |
| `backend/db/runtime_grants.sql` | Missing domain access and evidence least privilege | Applied with044 in owned labs; operations/foreign-scope denials pass | Apply only with matching policies/schema |
| `backend/internal/platform/database.go`, `discovery.go` | Shared allowlist and truthful capability readiness |117 actual drift cases plus isolation/pool regressions pass | Canonical policy check targets current PG17 contract; complete application authorization review remains open |
| `backend/internal/dbschema/schema.go` | Complete044 declaration and additive043 planning support | Full schema-set/checkpoint compatibility tests and actual SQL ledger-gap guards pass | No full cross-schema backup restore authorized |
| `backend/internal/platform/database_test.go` | Runtime readiness tested as non-owner while admin only mutates fixture | Existing ledger/replay/recovery tests pass under actual PG | Synthetic isolated identity, not production commissioning |
| New `discovery_runtime*_live_test.go` and historical grant fixture | Reproduce defects, all13 RLS/operation behavior, readiness drift and96-table retained upgrade/replay | Final185 race events/zero skips; fixture hash checked | Not exhaustive SQL-backed HTTP/worker qualification |
| ADR053, repair plan, baseline navigation, ownership/isolation/operations/recovery runbooks and task/status/build records | Keep architecture, evidence and remaining scope explicit | Link/diff/read-back verification | Full audit remains active; source implementation is not production deployment |

## Remaining work / next action

DB-AUD-002 remains a verified unbounded SQL pager selector. Next: measure its
retained-row behavior and implement bounded due/lease selection while preserving
oldest-deadline priority, routing/current authority, stable delivery identity and
retry ambiguity. Then continue measured PG optimization, VM/VL failure and
backpressure checks, category-specific lifecycle/growth and current-schema
coordinated recovery. Capacity, RPO/RTO, HA, key custody, fleet/production and
exhaustive API/worker isolation remain NOT_RUN or UNQUALIFIED as recorded in the
Phase1 baseline. This increment does not finish the six-phase mandate.
