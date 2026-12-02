# Existing database architecture — Phase 1 snapshot

Current source continuation: [log-worker/schema047](../reports/DATABASE_LOG_WORK_PLANS.md)
adds private strict clock classification and four measured expression/partial
indexes with bounded canonical/legacy selection. No new database/store/table/
column or duplicated payload authority; existing JSON and storage roles remain.
Actual047 catalog:96 tables/622 columns/258 indexes/62 functions. Exact recovery
admission and046 read-only checkpoint planning advance; full backups stay schema-
bound and coordinated047 restore remains unqualified. Older assessment blocks
below retain their explicit frozen boundaries.

Current source continuation: [DB-AUD-002/schema046](../reports/DATABASE_PAGING_BOUNDS.md)
adds bounded paging reads, exact priority keys and a synchronized native lookup
projection of existing notification JSON. Storage responsibilities and source
ownership are unchanged.045/046 recovery admission and additive planning advance;
full backups stay schema-bound and coordinated046 restore is unqualified. The
043 architecture assessment below is preserved as the original baseline.

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 repair](../reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Date:2 December2026. Baseline source/evidence and limits are in the
[database audit](../reports/DATABASE_AUDIT.md). This records implemented paths;
it does not commission a deployment or certify capacity.

```mermaid
flowchart LR
  UI["Svelte 5 operator console"] --> API["Go API: auth / workspace-site authority"]
  API --> PG["PostgreSQL: operational state, audit, jobs, receipts"]
  T["Telegraf / approved metric collector"] --> AD["Go metric admission"]
  AD --> PG
  AD --> VM["VictoriaMetrics: metric samples and queries"]
  API --> VM
  UF["Approved forwarders / log collectors"] --> LI["Go log intake / scoped source"]
  LI --> J["Encrypted original journal / keys"]
  LI --> PG
  PG --> W["Fenced asynchronous workers"]
  J --> W
  W --> VL["VictoriaLogs: masked log search projection"]
  W --> PG
  API --> VL
  PG --> R["Coordinated backup / recovery review"]
  VM --> R
  VL --> R
  J --> R
  R --> E["Signed artifacts, custody and quarantine receipts"]
```

Arrows represent calls/data flow, not distributed atomicity. Ordinary metric
collector admission and native retained-sample projection are distinct existing
paths. Native Sentinel controls coexist in source but the local old-forwarder
removal does not authorize reinstating a collector or changing host capture.

| Store / owner | Actual responsibility | Boundary / current concern |
| --- | --- | --- |
| PostgreSQL / Go Store and domain Tx methods | Users/workspaces/configuration/inventory/relationships/alerts/incidents/jobs/audit/receipt/evidence metadata | Operational authority; not the intended unbounded metrics or log-search engine |
| VictoriaMetrics / approved telemetry adapter | Metric import and bounded range queries | Workspace labels are enforced by Go validation and restricted service access; PG RLS does not apply here |
| VictoriaLogs / logintel adapter | Masked indexed log projection and bounded search | Scope filters and returned identity/payload checks are separate from original custody |
| Encrypted filesystem journal / log runtime | Durable original log bytes and metadata with quotas | Separate volume/key/backup boundary; a VL acknowledgement does not prove original recoverability |
| Signed recovery/evidence artifacts / existing recovery tools | Checkpoints, original-row/reference proofs and reviewed recovery receipts | Separate integrity, key custody and current-authority admission; no automatic normal release |
| Telegraf and existing native/forwarder queues | Collection and bounded admission/retry before acceptance | Input access, queue continuity and producer ACK contract are independent of database readiness |

`database.go:Open` constructs the pgx pool; `Store.With` begins a transaction,
requires a normal installation, sets transaction-local workspace context,
serializes the workspace cursor, runs current-authority/domain work and commits.
Memory Store branches are development/component-test substitutes, not evidence
that an admitted SQL runtime can use a module.

The common relational shape is `(workspace_id,id,data jsonb,version)` with
selected generated identity/state/reference columns and relational checks.
Core identities, jobs, audit, telemetry admission and receipts use specialized
columns. All96 current tables and exact constraints are in the
[schema snapshot](../reports/DATABASE_SCHEMA_INVENTORY.md).

`collectors.go` reserves metric admission transactionally, makes the VM request
outside SQL, then rechecks binding before committing operational coverage.
`sentinel_projection.go` similarly separates sample claims, external metric
projection and fenced receipt updates. `logs_worker.go` processes retained
originals into VL with lease/version/current-source checks; the VL adapter
verifies scoped IDs and payload hashes after backend2xx. Neither path promises
a distributed transaction or exactly-once delivery. A timeout after a backend
write can remain ambiguous and retries can duplicate external data.

The current persisted Sentinel sample/record payloads and bounded flow detail
need volume/lifecycle review (DB-AUD-006); their existence alone does not prove
that PG is an unbounded duplicate telemetry store, and removing originals would
break reviewed recovery/receipt contracts. Keep the existing authority until a
measured, approved design resolves any actual high-volume conflict.

The log adapter's cursor cutoff is not an immutable backend snapshot: delayed
indexing or retention can change visibility. Raw UF TLS has no durable per-event
producer/indexer ACK. Database availability therefore does not establish
collection, delivery, search freshness, losslessness or stable historical pages.

Current packaging defaults: PostgreSQL17.11 image; the isolated audit used17.12.
`deployment/compose.logs.yaml` pins VL1.54.0 with its image digest and defaults
to31-day hot retention. `telemetry.override.yaml` requires an operator-approved
VM image and configures30-day retention,1ms dedup and HTTP basic authentication
on the internal service. Do not invent a deployed VM version from that required
variable. Actual production image selection, TLS and capacity were not inspected.

The diagram preserves the [main architecture](../ARCHITECTURE.md),
[data/API model](../DATA_MODEL_AND_API.md), [log architecture](../log-intelligence/ARCHITECTURE.md)
and [decision register](../ARCHITECTURE_DECISIONS.md). No architecture replacement
or additional dependency is introduced by this audit.
