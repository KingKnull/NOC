# Database architecture and reliability audit — Phase 1 baseline

**Current Phase4 continuation:** [VM response ambiguity and actual VM/VL evidence](DATABASE_TELEMETRY_RELIABILITY.md)
records a reproduced false204 caused by ignoring the successful response body's
read error, the bounded correction, current047 actual SQL/VM and VL scopes, and
full backend regressions. This does not change the frozen baseline below or
complete dependency/freshness/backpressure, lifecycle/recovery/capacity qualification.

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 runtime-domain repair](DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Date: **2 December 2026**, Africa/Tripoli. Source revision:
`ee5e0c2c5fa25078df38faa1cf6651da5f398f91`, with the pre-existing dirty
worktree retained. This is a source and isolated-PostgreSQL baseline, not a
production certification. Implementation: **IN_PROGRESS** for the full audit;
Phase 1 baseline **IMPLEMENTED**. Verification: **PASSED** only for the
executed scopes below; broader verification **PARTIAL**. Qualification:
**UNQUALIFIED**. No application, migration, dependency, deployed configuration
or production data was changed before this baseline was saved.

## Engineering assessment

Preserve the current division of responsibility. PostgreSQL owns operational
state and authorization; VictoriaMetrics owns metric querying/storage;
VictoriaLogs owns log search projections; the encrypted original journal and
signed recovery/evidence artifacts have separate durability boundaries. There
is no evidence here justifying another database, broker, cache or architecture
replacement. Svelte 5 remains the active console. Deterministic anomaly
statistics do not authorize ML/AI product features.

The core transaction-local tenant context and tested pool behavior are sound
within their tested scope. The strongest current integration defect is that
13 schema035–042 domain tables have neither runtime SELECT grants nor RLS.
Restricted-role installations cannot use those paths merely because their
in-memory tests or schema exist. Enabling grants without the missing row
boundary would create a new isolation risk. Current evidence does not prove
an exploitable cross-workspace HTTP leak through these inaccessible tables.

The principal scale risks are workspace-wide transaction serialization,
unbounded notification loading in the pager, retained PostgreSQL evidence/
projection payloads, and unmeasured growth. Capacity, current-schema coordinated
recovery and full HTTP/worker/backend isolation remain unqualified. Do not turn
these risks into fabricated throughput limits, missing-index counts or
production-readiness claims.

## Required Phase 1 outputs

| Required output | Current artifact and evidence |
| --- | --- |
| Architecture diagram | [Storage architecture](../architecture/DATABASE_ARCHITECTURE.md), actual admission/projection/recovery paths |
| Storage responsibility matrix | [Ownership matrix](../architecture/DATA_OWNERSHIP_MATRIX.md), all 96 catalog tables assigned to existing Go domains |
| Schema inventory | [Schema snapshot](DATABASE_SCHEMA_INVENTORY.md): all columns/defaults/nullability/generated expressions, constraints, indexes, policies and functions |
| Migration inventory | Schema snapshot appendix: all 43 ordered scripts and SHA-256 identities; apply and retained-kind replay evidence |
| Pool assessment | [Operations](../operations/DATABASE_OPERATIONS.md): actual pgx settings, cancellation and observability limits |
| Tenant isolation | [Isolation assessment](../architecture/TENANT_ISOLATION.md): tested core boundary and explicit 13-table integration gap |
| Query performance | [Performance baseline](DATABASE_PERFORMANCE_BASELINE.md): real SQL paths, measurements still NOT_RUN |
| Security findings | Prioritized findings below, existing runtime-role admission and guarded recovery controls |
| Backup/recovery assessment | [Existing proof/runbook](../BACKUP_AND_RESTORE_PROOFS.md), [schema compatibility](../RECOVERY_SCHEMA_COMPATIBILITY.md), historical schema030 drills distinguished from schema043 |
| Prioritized defects | Finding register below; no production repair or migration execution implied |

## Executed evidence

Evidence root: `artifacts/verification/database-audit-20261202/`.
`summary.json`, `source-hashes.json` and retained command logs identify scope.
The completed runner created its own PostgreSQL **17.12** cluster, listening
only on a private Unix socket. It never read a production DSN. It stopped and
removed that owned cluster; all **467** captured source identities still match
at baseline publication. The runner is retained as `phase1-runner.py` beside
the evidence; do not rerun it solely to obtain already retained results.

| Check | Actual result | Limit |
| --- | --- | --- |
| Apply migrations001–043 plus runtime grants | PASSED, exit0 | Fresh disposable cluster, not a production upgrade |
| Replay all migrations with a retained `baseline` log kind | PASSED, exit0 | Confirms023 does not revert043's kind extension; not every historical upgrade cohort |
| Catalog inspection | 96 tables,621 columns,760 constraints,250 indexes,71 RLS policies,58 functions | Actual disposable catalog, not live estate drift inspection |
| Direct SQL workspace checks | PASSED | Two overlapping asset IDs, transaction-local GUC, rollback and no-context read |
| Existing `go test ./internal/platform -run '^TestPooledWorkspace' -count=1 -json -timeout=5m` | PASSED:9 test/subtest pass events plus package pass; zero fail/skip | Actual pgx connections: serialization/reuse/rollback/cancel/invalid-scope/relationship denials; not all APIs or worker families |
| Source preservation/cleanup | PASSED | Captured source hashes unchanged; only owned disposable cluster removed |
| Application-wide/race/browser suites during Phase1 | NOT_RUN | No source changes; earlier suite results retain only their historical scope |
| Capacity, p50/p95/p99, VM/VL load, current-schema coordinated restore | NOT_RUN | Do not substitute unit-test duration or older pilots |

The Go command took12.915 seconds including build/startup; package execution
was0.999 seconds. These are test durations, **not capacity or endpoint latency
benchmarks**. Constraint composition is96 primary keys,36 unique constraints,
432 checks,190 foreign keys and6 constraint triggers. The catalog query found
80 FK child-index candidates; these are not80 demonstrated missing-index bugs.

## Prioritized findings

| ID / priority | Source and actual behavior | Risk / correction | State and verification |
| --- | --- | --- | --- |
| DB-AUD-001 / P1 | `backend/db/runtime_grants.sql` ends with SNMP; migrations035–042 and `platform/discovery.go:discoveryTable/discoveryGet/discoveryPut` add13 domain tables without grants or RLS | Normal restricted runtime cannot read/write these modules. Add an ordered additive RLS migration, least-privilege grants and restricted-role live regressions together; retain append-only receipts and terminal-state fences | VERIFIED catalog defect; not fixed in this baseline |
| DB-AUD-002 / P1 | `platform/paging.go:Store.DispatchOne` calls SQL `Tx.All("notifications")` and sorts every retained notice inside `Store.With`; `store.go:Tx.All` has no LIMIT | Memory/lock duration grows with all retained notifications; replace with bounded SQL due/lease selection preserving oldest-deadline order, routing, stable delivery identity and retries. Reproduce at increasing retained sizes first | VERIFIED unbounded path; capacity impact unmeasured |
| DB-AUD-003 / P2 | `store.go:Store.With` takes `ui_cursors ... FOR UPDATE` for every callback, including reads | Same-workspace reads/writes/workers serialize. Measure wait/hold time; preserve commit/UI-watermark ordering. Separate safe read contracts only with proof, not by deleting the lock | VERIFIED behavior and existing serialization test; optimization NOT_RUN |
| DB-AUD-004 / P2 | `database.go:Open` uses12 connections in dev; non-dev uses DSN-configurable pgx defaults. No general acquisition/query/lock/transaction deadline policy or `Pool.Stat` export found | Saturation and long waits can be hidden. Set documented per-operation budgets and deployment connection envelope; keep stream-specific behavior and caller cancellation | SOURCE-VERIFIED gap; production settings not inspected |
| DB-AUD-005 / P2 | `logs_worker.go:Tx.logWork` casts JSON due timestamps; migration023 `log_records_work` indexes due text | Potential sort/filter plan mismatch. Run controlled EXPLAIN/ANALYZE before changing query/index; avoid unsupported immutable-expression assumptions | CANDIDATE, not a measured slow query |
| DB-AUD-006 / P1 assessment / P2 implementation sequencing | `sentinel_projection.go`, `sentinel_native.go`, `sentinel_samples`, `sentinel_records`, `flow_records` retain bounded originals/receipts or flow detail in PG | Durable operational admission is distinct from a second telemetry store, but indefinite retained sample payloads may violate the intended high-volume boundary. Inventory actual payload volumes, replay/evidence contracts and lifecycle before removal/offload | PARTIAL review; no destructive cleanup or architecture change justified |
| DB-AUD-007 / P2 | `retention.go`, migration017 and existing log-retention code enforce different cohorts; operational/audit/receipt history is mostly retained | Policy values do not make every category expire. Document and measure growth; preserve legal holds, originals and immutable history. Extend only reviewed category-specific lifecycle | SOURCE-VERIFIED scope, current-schema retention integration NOT_RUN |
| DB-AUD-008 / P2 | `health.go`, `telemetry_store.go`, `logs_api.go` have separate checks, but readiness does not prove VM/VL intake/search/freshness | Distinguish application/DB/schema/storage/ingestion/query/freshness health; expose gaps through existing monitoring instead of equating ping or process state with delivery | SOURCE-VERIFIED; installed Splunk diagnosis independently demonstrates a no-input collection gap |
| DB-AUD-009 / P2 | `database.go:Migrate` replays scripts under one transaction/advisory lock; ledger has version/time, not content digest | Version presence alone cannot detect edited migration bytes; keep historical hashes and add drift policy. Concurrent index creation needs a deliberately separate migration protocol | Apply/replay PASSED; fault/lock/old-version upgrade matrix incomplete |
| DB-AUD-010 / P1 qualification gate | `ROADMAP-MULTISTORE-RECOVERY.md`, `ROADMAP-PITR-RECOVERY.md` prove bounded schema030 pilots, while current schema is043 | Do not certify all96 current tables, RPO/RTO, HA or key custody using77-table evidence. Rehearse current-schema coordinated restore in disposable environments | Historical evidence exists; schema043 qualification NOT_RUN |
| DB-AUD-011 / P2 hardening | `deployment/configure.mjs` writes internal-Compose PG DSNs with `sslmode=disable`; telemetry private HTTP is explicit | Review deployment transport threat model, host/network access and approved TLS provisioning. This is not evidence of internet exposure and does not authorize live security/firewall changes | SOURCE-VERIFIED; actual production transport unknown |
| DB-AUD-012 / P2 | Catalog has80 FK prefix-index candidates and JSONB-heavy domains | Some parent deletes/checks or filtered queries may scan; duplicate or wide indexes can also amplify writes. Triage by actual operations, sizes and plans rather than adding80 indexes | CANDIDATES retained; plans/workload/usage NOT_RUN |
| DB-AUD-013 / P2 | `SchemaReady` verifies exact versions and response-authority function but not the complete newer-domain grant/RLS surface | Service readiness may pass while newer modules fail on authorization. Add bounded required-domain capability checks with the repaired integration, without schema-owner runtime powers | SOURCE-VERIFIED gap; later regression needed |

No P0 corruption, SQL injection or exploitable cross-workspace HTTP leak is
proven by this baseline. That is an evidence statement, not exhaustive absence
of such defects. All queries and direct pool paths still require continuing
review; no source grep can prove tenant isolation across every consumer.

## Discovery and implementation-state census

| Area | Actual implementation / evidence | Remaining boundary |
| --- | --- | --- |
| Connection lifecycle/driver | `database.go:Open`, pgx/v5.11.0, failures close pool; existing lifecycle/shutdown paths use Pool.Close | Multi-instance shutdown/saturation behavior not loaded |
| Schema/migrations | Embedded001–043; atomic replay/advisory lock; complete-set validator | Upgrade cohorts, fault injection, drift hashes |
| Repository/service layer | Go `Store`/`Tx`, allowlisted identifiers, SQL and memory branches | Memory tests cannot certify SQL integration |
| Transaction boundaries | `Store.With`, domain audit/change in same SQL callback, version and lease fences | Every multi-step domain path not exhaustively requalified |
| Authorization/isolation | Runtime admission rejects reachable administrative/owner/schema-create/server-file/program/global-write powers; forced RLS on71 tables |13 domain grant/RLS repairs; five special workspace tables need separate threat model |
| Expensive endpoints/workers | SQL paging is bounded; discovery lists cap5001; summary SQL aggregates; pager All path confirmed | Query plans, skew/concurrency measurements |
| VM/Telegraf | Existing admission/import/query paths, stable scope labels, size/time bounds | Current actual VM version selected by deployment, cardinality/capacity/failures |
| VL/log ingestion | Encrypted originals, SQL work state, bounded VL index/search, post-write verification | Current multi-process outage/retry/retention/load matrix |
| Cross-store consistency | External VM/VL I/O separated from reservation/receipt SQL with rechecks | Ambiguous external outcomes remain retry/duplication risks, not distributed commits |
| Background scheduling | Jobs/leases and due metadata; bounded log cycles/workspace rotation | Fairness, queue age, saturation/dead letters across all worker families |
| Retention/storage growth | Inventory compaction and log-specific retention exist; evidence/holds protected | Broad operational/receipt lifecycle and capacity remain open |
| Backups/recovery | Real older logical/coordinated/PITR pilots and signed recovery fences exist | Current96-table store/key restore and measured production RPO/RTO |
| Audit/evidence | Separate immutable grants, custody/history/checkpoints and versioned mutation records | Per-domain audit coverage and growth not universally qualified |
| Health/observability | DB/schema/worker checks, telemetry/log status, HTTP metrics | Unified pool/query/storage-growth and end-to-end freshness evidence |
| Errors/retry/cancel | Context-aware pgx, deferred rollback, bounded external HTTP; stateful retries in several workers | Complete SQLSTATE/retry/deadline/API mapping review remains open |

## Required next phases and acceptance

1. **Phase2:** reproduce DB-AUD-001 under the admitted runtime role, save failing
   evidence, then additive RLS+grants with direct SQL and actual pgx regressions.
   Include foreign/missing/invalid context, pooled reuse, update/delete/receipt
   immutability and historical replay/upgrade/current-schema/recovery guards.
   Address DB-AUD-002 with bounded selection preserving paging semantics.
2. **Phase3:** controlled query plans and size/concurrency/pool measurements;
   optimize only observed bottlenecks and publish before/after evidence.
3. **Phase4:** VM/VL dependency outages, retry/ambiguity/duplication/backpressure,
   workspace result validation and distinct query/intake/freshness signals.
4. **Phase5:** verified per-category lifecycle and current-schema coordinated
   recovery with key/original/hold/custody preservation and bounded growth.
5. **Phase6:** appropriate unit/integration/race/migration/restore/load/security
   checks. Publish measured results or explicit NOT_RUN. Production acceptance,
   architecture changes and disruptive live operations require their own
   authorization and evidence.

The full attached mandate remains active. A saved Phase1 baseline does not mean
the implementation, exhaustive audit or production qualification is complete.

## Modification record

| Files | Reason / risk addressed | Migration | Executed checks / result | Limits |
| --- | --- | --- | --- | --- |
| This report, schema snapshot, architecture/ownership/isolation documents | Establish source-backed baseline before repairs; expose integration gaps without redesign | None |467 unchanged source identities; full catalog census and retained logs verified | Not an exhaustive runtime/API audit |
| Operations/capacity/performance documents | Make real pool/query/growth/measurement limits explicit | None | Links, inventory coverage and diff checks; benchmark results NOT_RUN | No capacity improvement claimed |
| Existing backup/retention runbooks | Distinguish current schema043 from historical030 evidence; lifecycle remains category-specific | None | Source-backed cross-links and evidence scope | No new restore/cleanup executed |
| `task.md`, project-status/build records | Preserve task status, actual results, remaining work and next phase | None | Targeted read-back and link/diff checks | Full goal remains IN_PROGRESS/UNQUALIFIED |
