# Database paging bounds — DB-AUD-002

Later [log-worker/schema047 correction](DATABASE_LOG_WORK_PLANS.md) now implements
and qualifies the next measured scheduling slice. This report retains the exact
schema046 paging evidence, counts and source identities; “current”/next-action
statements below refer to that recorded boundary. It is not a new047 pager SQL
qualification or a whole-platform capacity/recovery claim.

Date: 2 December 2026. Source revision: `ee5e0c2c5fa25078df38faa1cf6651da5f398f91`
plus the exact per-run dirty source identities in the retained evidence. This
continues the six-phase database mandate after the frozen schema043 audit and
schema044 runtime-domain repair. PostgreSQL, VictoriaMetrics, VictoriaLogs,
Telegraf and the Svelte console retain their responsibilities.

Implementation: **IMPLEMENTED** for the bounded paging paths and migrations.
Verification: **PASSED for the declared paging SQL/race/measurement scope** —
181 current-source test/subtest events, zero failures/skips, plus owner-SQL
collision/replay checks and full backend vet. Broader full-backend regression
completion remains **PARTIAL** because its latest command was interrupted.
Qualification: **UNQUALIFIED** for enterprise capacity, production, online
migration and current-schema coordinated recovery. No operating database,
service, configuration, credential, queue or checkpoint was changed.

## Verified cause and change

`DispatchOne` reaches `ReevaluateRouting`, escalation and the final selector.
Previously each loaded all retained workspace notifications; routing also
loaded full policy/maintenance sets and route/schedule selection used `All`.
Replacing the final selector alone would leave the full-history cost.

`backend/internal/platform/paging_records.go` now uses 64-row keyset pages,
closed before callbacks issue SQL on the same transaction. Routing selects
relevant notices and maintenance/policy cohorts; at most four relevant policies
are retained to preserve exact-site/global ambiguity. Escalation targets roots
and bounded children. Dispatch orders in SQL before paging due candidates,
including progress past held notices. Route/schedule and legacy acknowledgement
reads are paged too. The existing exact-site 1000-record conflict rule remains.
Memory-store fallbacks preserve their prior behavior.

The implementation preserves workspace/member/site/route authorization,
maintenance and security exceptions, acknowledgement/created/ID priority,
leases, retry/ambiguous delivery identity, callbacks, audit and UI cursor
ordering. The recovery-gate transaction intentionally remains held through
external dispatch; it does not retain the separate workspace cursor lock.
Removing that fence is outside this optimization.

Bounded result memory is not bounded total sweep duration: relevant active
alerts/policies/notices still require work, and a workspace routing sweep remains
atomic under `Store.With`. DB-AUD-003 transaction wait/hold and active-state
capacity remain open.

## Measured controlled comparison

Evidence root: `artifacts/verification/database-paging-20261202/`. Both cases use
new private Unix-socket-only PostgreSQL 17.12 clusters and admitted runtime roles.
The workload is one recovered alert and terminal acknowledged notification
history with 1024-byte repetitive fixture padding. There are 21 observations per
size, giving coarse local percentiles. These are synthetic component results,
not an operational fleet or enterprise-capacity claim.

| Retained notices | Before p50 ms | After p50 ms | Before mean allocated bytes | After bytes |
| ---: | ---: | ---: | ---: | ---: |
| 100 | 4.456895 | 0.700697 | 2,087,061 | 40,480 |
| 1,000 | 44.543991 | 0.750390 | 20,555,679 | 40,608 |
| 10,000 | 428.189406 | 0.788461 | 205,465,397 | 40,513 |

At 10,000, p95 changes from 441.795338 to 1.024552 ms and p99 from 442.806062 to
1.043417 ms. The old three notification SELECTs returned 30,000 rows total;
the new four SELECTs return one scalar row total for this idle fixture. This is
a reduced-data result, not fewer round trips. Exact CPU, allocation, latency
and returned-row samples remain in `baseline/measurements.json` and
`qualified/measurements.json`. PostgreSQL CPU, physical disk I/O, WAL/write
amplification and sustained concurrency are not qualified by those samples.

Actual runtime/RLS `EXPLAIN (ANALYZE, BUFFERS)` evidence retained unsuccessful
and successful index attempts:

- The original JSON expression lookup still used a sequential scan. Keep
  `plans-before`, `plans-no-index` and `plans-indexed` as failed optimization
  evidence rather than claiming that index solved it.
- The native alert lookup changes the recorded absent-reference plan from
  approximately 1.987 ms/2040 shared hits to 0.013 ms/2 hits and an index-only scan.
- Active dispatch priority changes from sorting 10,000 rows at 594.716 ms to
  64 returned rows at 19.458 ms/68 hits using the priority index.
- Terminal roots change from 10.918 ms/2002 hits to 0.046 ms/2 hits; the terminal
  mutable-alert cohort changes from 3.417 ms/2002 hits to 0.012 ms/2 hits.

See `plans-native`, `plans-terminal-fixed` and `plans-final` for full plans.
These are individual controlled plan observations, not latency percentiles.

## Schema045 and046, authority and migration risks

`045_paging_read_bounds.sql` adds an immutable exact Go clock-order key and the
priority index. PostgreSQL timestamptz microseconds would change nanosecond
ordering, so the numeric key preserves RFC3339Nano instants, invalid/missing
zero-time fallback and accepted legacy forms. 045 is frozen byte-for-byte at
`draft045-before-native-projection/045_paging_read_bounds.sql`; changes to the
clock contract require an explicit function/index rebuild contract.

`046_notification_alert_projection.sql` adds nullable native
`notifications.alert_id` solely as an index projection of canonical UUID strings
in existing JSON. A BEFORE INSERT/UPDATE trigger and validated consistency CHECK
keep it synchronized. Invalid legacy references stay unchanged in JSON and
project NULL. The migration backfills only mismatches, visits existing workspaces
with transaction-local scope, restores prior scope and never disables RLS.
The ineffective045 expression index is replaced with the native
`(workspace_id,alert_id,id)` index. Two measured partial indexes cover routing
pending states and unacknowledged escalation roots. Normal replay preserves the
already-native lookup index.

046 now refuses an unrelated same-name column or projection objects. Replacing
the old expression index requires its exact parsed045 expression and expected
nonunique, unconstrained, unpredicated, valid btree/key ordering shape; merely
containing the text `alert_id` is insufficient. Whitespace normalization removes no whitespace and retains
literal case; changed JSON keys fail comparison. Full replay recognizes the046 ledger/column/trigger/check
contract; an owned disabled trigger remains repairable. Negative preservation
and replay qualification are pending as described below.

Current source declares schema046. Recovery SQL admission advances the exact
complete migration set, and additive read-only checkpoint planning includes
043/044/045. This is not backup compatibility: full backups remain schema-bound,
no historical artifact is relabelled and coordinated046 recovery is NOT_RUN.
The catalog observed before the guard-only hardening contains96 tables,
622 columns,761 constraints,254 indexes,84 policies and60 functions.

This is **not metadata-only**: valid-reference rows receive physical updates;
CHECK validation and index builds scan data. The existing migration runner uses
one transaction/advisory lock and ordinary index creation, so table locks,
blocking, WAL, free disk, bloat and replica lag require measured planning.
No online/concurrent-index protocol or production duration has been qualified.
Before approved live execution, retain a verified matching backup plus required
originals/keys, estimate changed rows/index/WAL/free-space requirements on a
representative copy, set an approved maintenance/lock budget and prepare recovery.
Failure before commit rolls back the transaction; after commit retain additive
schema and use only a demonstrated compatible application or restore into a new
isolated target from the verified pre-change backup. Do not drop the projection,
rewrite original JSON, reset the database or relabel older recovery evidence.

## Executed verification and limitations

| Evidence directory | Actual scope and result |
| --- | --- |
| `functional/` |77 passing test/subtest events, zero fail/skip; broad paging/routing/policy/on-call/reconciliation/pool race checks. This precedes native046 and later test additions; its source hashes define its boundary. |
| `final/` |178 passing events, zero fail/skip, exit0, 25.741 s. Actual PG/race suite covers clock, due/lease/priority/workspace, held-prefix/concurrent claim, projection/tamper/readiness, legacy acknowledgement, pool/error/cancel and043/044/045→046 upgrade/full replay. This precedes the final ownership guards. |
| `qualified/` | Successful controlled comparison above, three21-sample sizes; source unchanged during the run, exit0. |
| `regressions/` | Recovered JSON log contains3113 passing test events,106 skips and no failures. All tested package events pass; no wrapper exit record or source manifest survived. `recovered-log-summary.json` records unknown Go/vet exit status rather than inventing one. |
| `hardening/` | Initial final-guard qualification FAILED at compilation in concurrent collector code: undefined `ErrInvalid` and missing `io`. No platform SQL tests executed; owned cluster removed. The first error was subsequently corrected externally; this increment added only the missing `io` import in `collector_replay.go`. |
| `hardening-current/` | Second attempt FAILED at compilation in concurrent `aether_collectors_test.go`: undefined fixture field `f.now`. No platform SQL tests executed; owned cluster removed. |
| `hardening-qualified/` | PASSED:181 test/subtest events, zero failures/skips, exit0,23.015 s; current-source race/PG suite includes all three new collision subtests and owned disabled-trigger replay. Source unchanged and owned cluster stopped/removed. |
| `vet-qualified/` | Full backend `go vet ./...` PASSED/exit0, with source agreement to the captured regression snapshot. |
| `regressions-qualified/` | PARTIAL: outer command exited143 with2686 pass/60 skip events and no failures observed; no owned runner/go/platform test remained at process inspection. No Go command exit or final wrapper summary survived. The sender/cause is unknown. Source hashes still agree; the corrected compressed-collector fixture test passes in this log. This is not a full-suite pass. |
| `migration-hardening-sql/` | PASSED/exit0: private PostgreSQL17 owner-only SQL fixtures reject/preserve a custom UUID column and two same-shape custom expression indexes (including whitespace-bearing JSON key). Ledger and all original columns across96 tables remain unchanged on refusal. Normal045→046 and full replay pass; owned disabled trigger repairs and validated CHECK rejects tampering. Source unchanged; owned cluster removed. This is not restricted-runtime Go qualification. |

The178-event scope includes3072 SQL/Go clock comparisons in three time zones
with SQL/DMY DateStyle, dispatch beyond150 held notices with four workers and one
claim, unknown JSON/history preservation, direct projection tampering and
readiness drift. Upgrades compare all **pre-existing columns** across all96
tables; the new derived column is excluded from that old-column comparison and
checked separately. Do not claim entire row objects are unchanged when a column
was added.

The new collision cases retain an operator-owned UUID column/value and custom
same-shape indexes, require refusal with rollback and preserve the ledger and all
original columns. They also require an owned disabled trigger to repair on full
replay. These cases pass the retained owner-SQL runner and the subsequent current-source
181-event Go/race run. Initial compile failures remain preserved separately.

Each completed SQL runner recorded source identities, commands, exit status and
owned cluster cleanup. Initial parser/fixture/query failures remain retained.
The baseline JSON postprocessor was repaired using retained output without
rerunning tests; its original failure remains `summary-initial-parser-error.json`.
Do not interpret plan text containing the SQL literal `failed` as failed tests;
use command exit status and Go fail/skip events.

## Changed files and next action

- `paging_records.go`, `paging.go`, `routing.go`, `escalation.go`, `oncall.go`:
  bounded SQL reads, targeted cohorts and preserved selection/claim semantics.
- Migrations045/046, `database.go`, `dbschema/schema.go`, runtime grants:
  measured indexes/projection, private clock EXECUTE, readiness and exact
  schema/recovery/additive planning contracts. No historical001–044 bytes changed.
- Paging bound/capacity/query-trace and runtime-upgrade tests, historical044/045
  grant fixtures: repeatable controlled measurements, SQL behavior and preservation.
- `collector_replay.go`: add the missing standard-library `io` import required
  by its existing bounded body read. The concurrent collector test now uses
  `time.Now()` rather than a nonexistent fixture field, matching the existing
  realtime helper. Only the timestamp expression/import were changed; its
  actual compressed-collector case subsequently passes. No whole-file
  formatting or collector behavior changed.
- [ADR-055](../ARCHITECTURE_DECISIONS.md#adr-055--bounded-paging-reads-and-exact-notification-clock-keys), paging plan, this report and linked status/operations/capacity/recovery
  records: measured outcomes, migration risks and explicit qualification limits.

Current046 collision/replay qualification and full backend vet are complete for
their declared scopes. The [log-worker follow-up](DATABASE_LOG_WORK_PLANS.md)
now retains32 actual-source runtime/RLS plans and confirms the remaining scan/
sort cost. Next: design and qualify the smallest timestamp/index correction,
preserving due/staged eligibility, oldest/recent fairness and receipt authority;
complete broader backend regressions without treating the interrupted run as a pass. DB-AUD-003/004 pool/deadline/observability, native payload
ownership/lifecycle, VM/VL failures/backpressure, current-schema coordinated
restore and broader capacity/production gates remain unfinished. Full six-phase
goal remains active; no capacity or production completion is claimed.
