# Database operations — implemented controls and audit gaps

## Telemetry write completion and ambiguous outcomes

The current [response reliability correction](../reports/DATABASE_TELEMETRY_RELIABILITY.md)
rejects VictoriaMetrics response-read errors or bodies above4096 bytes before
operational acceptance. Complete2xx compatibility and the10s client deadline
remain; shorter caller contexts win. A503 can follow an import that the store
already accepted. Preserve and explicitly retry the unchanged batch through the
owning collector/native retry path; the adapter adds no application retry.
Attempted-write admission cost is retained. Do not infer missing store samples,
query visibility, durable recovery or exactly-once behavior from the response.

Real disposable PG47/VM1.154.0 evidence confirms accepted-before-truncated-reply
samples, withheld operational evidence, retained cost and successful unchanged
retry. Real VL1.54.0 adapter ingestion/search/isolation checks also pass. These
scopes do not prove native-producer delivery, full source freshness/backpressure,
coordinated recovery, sustained capacity or production readiness. No installed
service, retained queue/checkpoint, credential or lifecycle policy was operated.

[Actual dependency-process outage evidence](../reports/DATABASE_DEPENDENCY_OUTAGES.md)
separately confirms retained original/SQL pending state with VM and VL really
stopped. Work-attempt completion is not an indexed count: VM retains
`retry_pending`/offset0 and VL retains `accepted`/`storage_write_unconfirmed`,
with released claims and no false indexed progress. Existing stored retry
deadlines are honored before restart permits actual queries. These are clean
owned-process restarts of unprojected samples/events; they do not certify
pre-existing store data, backup recovery, media/host loss or production capacity.

## Native original capacity observations

Current047 [implemented visibility](../reports/DATABASE_NATIVE_CAPACITY.md)
exports fixed-size copied native-journal observations through the existing
authenticated exporter. [Exact series semantics](../PLATFORM_METRICS.md#native-original-capacity-observations)
distinguish configured limits, last complete observation/confirmed append,
actual time/age and unknown values. Native metrics add no filesystem scan,
SQL call, kernel journal-lock acquisition or periodic scanner. A stale sample
or valid flag does not establish live shared-directory state, storage/content
health, ingestion freshness or permission to admit/delete.

Quota remains authoritative in the existing per-admission scan/lock/reserve
checks. Other processes do not refresh this handle's memory; reopen scans
actual storage. Pending/unknown/orphan paths remain preserved. Invalid
observations omit usage, retaining configured limits and last good time.
No lifecycle action, migration, durable layout or operating service change.
Full native reviewed retention, synchronous IO budgets, VM/VL and coordinated
current recovery/capacity remain open.

## Current pool and admission policy — schema047

2 December2026 [measured implementation](../reports/DATABASE_POOL_OBSERVABILITY.md),
ADR058: runtime startup uses parsed `pgxpool.NewWithConfig` in both modes,
installing fixed-cardinality lifecycle tracing. Development maximum12 and
non-development DSN pool settings stay unchanged. This supersedes only the
pool/admission statements in the frozen043 assessment below.

`NOC_DATABASE_ACQUIRE_TIMEOUT` and `NOC_DATABASE_ADMISSION_TIMEOUT` each default
to5s, range100ms–5m; invalid values fail startup without echoing values. The
first bounds `Store.With` pool acquisition; the second separately bounds BEGIN,
installation/scope setup, cursor admission and workspace authorization. Shorter
caller contexts win. Clock/lease time is sampled immediately before the admitted
callback, after waits. Callback/COMMIT retain the original caller context;
these settings are not blanket query/transaction/request timeouts. Uncommitted
failures/panics get independent bounded3s rollback then release/discard. Preserve
original errors/panics and ambiguous commit results; no automatic retries.
Internal admission expiry maps to safe503 `database_busy` without `Retry-After`.
A multi-stage request may already have earlier committed effects.

Pool/client/workspace phase, outcome and cleanup metrics are on the existing
authenticated exporter. Workers can separately opt into a literal-loopback-only
listener using `NOC_WORKER_METRICS_ADDR` and the existing installation metrics
identity. See [exact metrics and limits](../PLATFORM_METRICS.md#postgresql-pool-and-workspace-admission).
No operating listener/configuration was changed here. The5s defaults are not
estate sizing; direct-pool/startup/callback/statement/transaction budget and
deployment connection-envelope work remain open. Do not remove cursor locks or
increase pool limits on the strength of controlled120ms fixture holds.

## Current migration boundary

Current source continuation: [log-work/schema047](../reports/DATABASE_LOG_WORK_PLANS.md)
supersedes046.047 adds private frozen immutable clock classifiers and four
expression/partial indexes; unknown formats keep original session SQL casts.
No heap payload/column rewrite by047 itself. Index scans/build/WAL/locks still
need matching verified backup, reserve and approved maintenance planning. Older
upgrade chains include046's physical projection backfill. Replay/readiness refuse
changed indexed function contracts; do not replace helpers behind stored keys.
All SQL/race and backend outcomes/source exceptions are in the report. Coordinated
047 restore and production duration remain unqualified. Frozen assessments below
retain their historical scope, not current migration instructions.

Current source continuation: [paging bounds/schema046](../reports/DATABASE_PAGING_BOUNDS.md)
supersedes044 as the declared source target.045 adds exact nanosecond priority;
046 adds the JSON-derived notification alert lookup, synchronization/check and
measured indexes.046 physically backfills mismatches and scans for validation/
index creation in the existing single migration transaction. Plan verified backup,
WAL/disk/lock/replica budgets and approved maintenance before live execution; no
online-index protocol or coordinated046 restore is qualified. The frozen043
assessment below is retained as history, not current migration instructions.

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 repair](../reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Date:2 December2026. Source baseline and findings:
[database audit](../reports/DATABASE_AUDIT.md). Commands here are inspection or
controlled-lab guidance, not permission to change a live deployment.

## Startup, migrations and roles

`platform/database.go:Open` uses pgx/v5.11.0. Development startup invokes Migrate,
rotates the generated runtime password and sets MaxConns12. Non-development
startup does not migrate: it uses `pgxpool.New(ctx,dsn)`, pings, checks runtime
role authority, exact schema compatibility and recovery admission. DSN pool
options are supported; do not claim the pool is unconfigurable.

`Migrate` executes embedded lexically ordered001–043 scripts in one transaction
under advisory transaction lock8172821, applies runtime grants and commits.
Rollback is deferred on failure. The ledger records version and applied time;
`dbschema` requires the exact complete1…43 set, not merely count or max.
Script bytes are not ledger-hashed. Never edit historical scripts, reset a DB
on failure or run a concurrent-index statement inside this transaction. Future
online index creation requires an explicit nontransactional migration protocol.

Use an administration identity only for authorized commissioning/migration.
Routine runtime admission rejects reachable ownership/administrative/global
write/host-file/program powers. Do not grant those to bypass a broken module.
The verified13-table grant/RLS gap remains unresolved in this baseline.

## Pool envelope and time budgets

Cached exact pgx5.11.0 source `pgxpool/pool.go` defines the fallback values below;
actual non-development DSN overrides and deployment instance counts were not
inspected. These are configured defaults, not measured optimal values.

| Setting | Actual default/path | Assessment |
| --- | --- | --- |
| MaxConns | dev12; otherwise DSN or max(4,CPU count) | Budget across every API/worker instance plus administration/backup/monitoring reserve |
| MinConns / MinIdleConns |0 /0 unless configured | No deliberate warm-pool deployment policy established |
| MaxConnLifetime |1h unless configured | Select with server/proxy limits and reconnection behavior |
| MaxConnIdleTime |30m unless configured | Does not bound active queries or transaction locks |
| HealthCheckPeriod |1m unless configured | Pool maintenance is not source/storage freshness |
| Acquisition/query/lock/transaction deadlines | Caller context; no general application default policy found | Request cancellation exists; unbounded contexts can still wait too long |
| DB health check | `boundedHealthContext`:3s | Scoped health check, not all query deadlines |
| VM/VL HTTP calls |10s clients; bounded payload/results | Different from SQL transaction/acquisition timeouts |

Connection capacity equation: `sum(instance MaxConns) + administration +
backup/replication + monitoring + reserve <= server usable connections`.
Do not choose a numeric enterprise pool size before workload/instance/CPU/IO
and lock measurements. Raising connections can increase contention; every
Store.With callback currently locks the same workspace cursor.

Set per-operation context budgets after defining latency/retry semantics.
Use scoped lock/statement settings where justified, never a global timeout
that breaks recovery or streams. The HTTP server has5s ReadHeaderTimeout and
60s IdleTimeout; there is no blanket WriteTimeout, and SSE requires an explicit
streaming policy. Preserve separate external-I/O and SQL transaction stages.

## Transactions, failures and cleanup

`Store.With` uses context-aware Begin/Exec/Query/Commit and deferred Rollback.
Domain optimistic versions, worker generations/leases and current-authority
checks remain required. `Tx.Put` itself does not automatically establish every
domain audit/history contract; inspect callers and their `Audit`/`Change`
operations. Failed writes must roll back operational state, audit and cursor
allocation together. Context cancellation and ambiguous external write results
are separate failure classes; never blindly retry a non-idempotent side effect.

VM admission/import and log worker projection make external requests outside
reservation SQL transactions, then recheck current binding/lease/version before
committing receipts. Do not replace these with distributed transactions.
Review every remaining direct Pool path and multi-step domain write; the core
pool test is not exhaustive transaction certification.

## Read-only operator observations

For an authorized administration connection in a non-sensitive terminal, query
`pg_stat_activity`, `pg_stat_database`, `pg_locks`, `pg_stat_user_tables`,
`pg_stat_user_indexes`, `pg_database_size(current_database())` and
`pg_total_relation_size` to assess waiters, errors, growth and vacuum. Restrict
query-text access and redact DSNs/credentials. Do not publish captured sensitive
SQL or raise privileges on the application role to obtain diagnostics.

Current product metrics cover HTTP, database ping, worker/backlog/coverage and
log-journal counters. Full `Pool.Stat`, SQL latency/transaction wait/hold,
deadlock and per-store growth instrumentation is not integrated. See
[platform metrics](../PLATFORM_METRICS.md) and [capacity plan](DATABASE_CAPACITY_PLANNING.md).
DB readiness is distinct from VM/VL availability, ingestion, query health and
freshness. A running forwarder with no enabled real inputs can have zero logs
while every database check passes.

Use the existing [backup/restore procedures](../BACKUP_AND_RESTORE_PROOFS.md),
[encrypted backup storage](../ENCRYPTED_BACKUP_STORAGE.md),
[recovery compatibility](../RECOVERY_SCHEMA_COMPATIBILITY.md),
[retention/holds](../RETENTION_AND_HOLDS.md) and
[log lifecycle](../log-intelligence/RETENTION.md). These remain authoritative;
this audit does not create competing backup/retention runbooks.

## Safe repeatable verification

Retained Phase1 runner and logs are under
`artifacts/verification/database-audit-20261202/`. It creates its own Unix-socket
cluster, applies migrations/grants, inspects catalogs, runs actual pooled pgx
checks and removes only its owned cluster. Review its prerequisites before
reuse: PostgreSQL17 binaries and the manifest-required Go toolchain. Existing
source hash agreement allows using current retained results without rerunning.

Never substitute an installed/production DSN, execute restores against live
data, remove a queue/checkpoint, grant broad privileges or change firewall/TLS
settings to obtain a passing check. Record actual command outcomes, skips,
owned cleanup and explicit evidence scope.
