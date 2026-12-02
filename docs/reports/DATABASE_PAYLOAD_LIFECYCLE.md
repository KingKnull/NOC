# Native payload ownership and lifecycle — 2 December2026

Latest [native capacity observation](DATABASE_NATIVE_CAPACITY.md) reuses existing
complete scans/confirmed append and exports fixed-memory historical metadata
with actual validity/time/age. Admission and retained data remain authoritative
in the journal; no scrape scan or cache-based lifecycle action. Current15
functional race cases, scan/copy case,3 native-SQL-protected HTTPS cases and full
backend vet/tests/build pass (3140 passes/127 skips,749 inputs). This supersedes
quota-visibility next actions below; reviewed lifecycle/IO budgets, VM/VL and
current coordinated recovery/capacity remain open. Prior observations retain
their historical source/qualification boundaries.

Current follow-up: [populated flow storage and safe failures](DATABASE_FLOW_STORAGE.md)
qualifies the finite5000-record application boundary, duplicate/rollback behavior,
footprint points and bounded native IPFIX pilot. It also fixes reproduced SQL
message disclosure and400/503 misclassification. Fresh745-input full backend
vet/tests/build pass (3133 passes/127 explicit skips). This supersedes the
flow-measurement next action below; native/flow reclamation, quota visibility,
VM/VL and coordinated047 recovery/capacity remain open. The native observations
and their failures below retain their original source/evidence boundary.

DB-AUD-006/007 continuation of the full database mandate, after
[pool/admission qualification](DATABASE_POOL_OBSERVABILITY.md).
Implementation: **IN_PROGRESS** for the full ownership/lifecycle work; measured
native ownership baseline and a stale live-test fixture correction are
**IMPLEMENTED**. Verification: **PARTIAL** overall; the three stated actual
native/PostgreSQL cohorts pass across retained scopes, with the initial FIM
fixture failure preserved. Qualification: **UNQUALIFIED** for retention execution,
sustained storage growth, capacity, current multi-store recovery and production.
Blocker: **NONE** for continued controlled work. No product storage, schema,
migration, operating service, credential, permission or retention change.

## Actual source boundaries

| Category | Original/operational authority | Consumers and current lifecycle |
| --- | --- | --- |
| Native metric request | `platform/sentinel_native.go:sentinelSamples` publishes canonical bytes through `sentinelcontrol.Journal.Put`; `sentinel_samples` retains identity/hash/journal key, measurement count and projection state/offset/lease | `sentinel_projection.go:sentinelProject` reads/decrypts/verifies the original, makes bounded VM writes outside SQL transactions, then fences projection progress. SQL receipt is not a second measurement-array store |
| Typed software/FIM request | `sentinel_records.go:sentinelRecords` uses `Journal.PutRecord`; `sentinel_records` keeps accepted provenance/receipt and separate software/FIM snapshot tables keep counts, scope and review state | `softwareOriginal`/`fimOriginal` re-read exact originals. Package/file detail in API responses is reconstructed from the journal; current reviewed publication/baseline points to retained SQL snapshots |
| Protected native originals | `sentinelcontrol/journal.go` and typed-record namespace share the configured private encrypted journal directory and byte/record budget | Exact retries reuse an existing matching original, including an orphan left after SQL failure. There is no ordinary delete/TTL/reclamation API in this owner |
| Normalized flow evidence | `flows.go:insertFlow`, schema024 `flow_records`; bounded JSON record, not a VM metric label set | Authenticated ingress, reviewed definition/key/source scope, exact duplicate identity and bounded query cohorts;5000-per-connector retained pilot cap, not an unlimited/high-volume flow warehouse |
| Native producer queues | Existing native `Outbox`/`RecordOutbox` and protected checkpoint/accounting files | Local delivery/ACK/replay ownership is separate from central accepted receipt/original retention. Producer drain does not delete the central original |

These are existing stores/owners, not new services. PostgreSQL remains the
operational authority, VM the metric projection/query backend and VL the log
search backend. Native sample/package/file originals already reside outside SQL.
The source baseline's concern about retained native payload growth therefore
requires this distinction; no evidence justifies moving an assumed duplicate
full native payload store or introducing another database.

The observed API-created receipt/snapshot shapes contain no sample/package/file
arrays or canonical/raw-base64 body. This is observed current admission behavior,
not a new database constraint prohibiting every possible extra JSON property.

## Finite capacity is not retention

- Sample SQL admission is capped at100000 retained sample receipts per workspace;
  sample receipt JSON is bounded to32768 bytes. Indexed/quarantined receipts
  retain provenance and cannot be deleted by the runtime trigger/grants.
- Typed SQL admission is capped at100000 receipts per workspace and4096 per
  agent, with receipt/snapshot/history and current publication/baseline contracts.
  These ceilings do not replenish after successful processing.
- The native journal accepts configured1–100000 records and8MiB–1TiB total
  bytes, checks an8MiB filesystem reserve, and bounds each canonical sample/typed
  body to4MiB. The limits apply to its directory, including retained originals
  and conservative temporary/orphan accounting; they are not per-workspace TTLs.
- Flow SQL records are bounded to8192 JSON-text bytes and5000 retained records
  per connector. Ingress explicitly returns422 `flow_capacity` when the retained
  pilot budget is full; this is not an accepted/healthy high-volume collector.
- [Existing retention control](../RETENTION_AND_HOLDS.md) implements independently
  reviewed inventory-body compaction and ledger/hold protections. Its monitoring/
  operational policy fields do not expire native receipts/originals or flow rows.
  [Log retention](../log-intelligence/RETENTION.md) is another separate owner and
  does not authorize native journal deletion.

Thus sustained admission can eventually exhaust safe retained capacity. Preserve
existing data and expose that limitation; neither increasing a cap, deleting old
rows/files nor stripping a receipt body establishes a correct lifecycle. Native
reviewed originals, software/FIM bases, incident references, sequence/idempotency
proofs, certificates/configuration provenance and recovery keys are consumers.
Any expiry requires a category-specific current hold/dependency/replay/recovery
contract and coordinated tombstone/original/SQL handling first. No destructive
cleanup or architectural offload is executed by this assessment.

## Executed point footprint observations

Evidence: `artifacts/verification/database-payload-20261202/`.
Private loopback/SCRAM PostgreSQL17, exact schema001–047, non-owner application
role and real mTLS operator/native APIs. Build of the existing
`backend/cmd/aether-sentinel` command succeeds; the same hashed native binary is
reused for the follow-up. Software reads the actual host dpkg database read-only;
subsequent changed/partial cases are labelled synthetic fixtures. FIM reads and
mutates only explicitly disposable private files. No installed daemon is touched.

The original metric/software/FIM acceptance assertions remain intact. Observation
overlays add final owner-read-only SQL `pg_column_size`/JSON length/relation-size
queries and file-count/size inspection of each test's private journal. They log
aggregate counts only, not credentials, package/file contents, paths or keys.
Current production code is not overlaid. Exact overlay/original hashes are kept.

| Cohort | One exact verified original bytes | Total journal files / encrypted bytes at observation | Populated SQL receipt/snapshot rows / JSON-text bytes |
| --- | ---: | ---: | --- |
| Metric |776|1 /804|samples1 /1124|
| Software |226692 (2040 actual packages)|12 /2264641|samples7 /7921; typed receipts5 /5565; software snapshots5 /5946; current publication1 /654|
| FIM |1651|14 /1756638|samples6 /6702; typed receipts8 /8759; software snapshots2 /2208; FIM snapshots6 /7002; current FIM baseline1 /692|

Each journal total includes all originals retained by that test's scenario,
including metric/typed and deliberate SQL-failure/replay cohorts. It is not the
size of the single example original or a per-event growth ratio. Stored-JSON and
physical table/TOAST/index bytes are separately retained in `measurements.json`
or `recovered-measurements.json`; small-table page/index overhead makes these
point fixtures unsuitable for compression, growth/day, capacity or throughput
claims. All seven observed SQL tables had zero original-payload-key rows in the
native cohorts. Flow rows were zero: no flow workload is qualified by these tests.

The actual optional VM write/query branch is **NOT_RUN**, because no explicitly
disposable VM URL was supplied. Native exact-original/SQL/projection metadata
evidence must not be presented as actual VM ingestion or complete recovery.
VL, high-volume flows, retention execution, sustained load and backup/restore are
also outside these point observations.

## Retained failure and fixture correction

The first combined native command exits1: metric and software pass, while the
FIM test's hand-built family-health heartbeat omits permanent metric and typed
queue accounting already advertised by its real daemon. Current receiver fences
correctly reject that downgrade. The original failed test output is retained;
it is not an application acceptance pass.

`backend/internal/platform/sentinel_fim_live_test.go` now reads the actual retained
daemon queue reports, requires both permanent accounting objects, explicitly
asserts that omission is rejected, then preserves those reports for the valid
family-health heartbeat. The forged-policy negative and all remaining current
review/incident/receipt/schema/revocation/original assertions remain. No receiver
check, counter monotonicity or product behavior is weakened.

Only the corrected FIM case is rerun: actual native/mTLS/non-owner PostgreSQL/race
passes, zero skips, test command exit0, exact final original and metadata
observation pass. The already passing metric/software stages and native build
are not repeated. The first measurement parser also failed because Go JSON
output split a long log line; grouping its existing Output events recovered both
passing observations without rerunning them. That parser failure and an earlier
preflight command-name assertion (`aether-sentinel`, not `noc-sentinel`) remain
recorded. Both owned clusters are stopped/removed; follow-up owned database/role
census is zero. The actual current FIM source is compiled and vetted separately.

At the native observation boundary, the preceding pool/full-backend qualification
had only this test-fixture difference, which that full command explicitly skipped.
Non-test inputs agreed at that boundary. The prior3133 pass/124 skip outcome is
preserved; the subsequent flow correction/current full suite is recorded in the
follow-up above rather than relabelling the earlier command.

## Next executable work

Measure populated normalized-flow growth and exact capacity/duplicate/batch
failure behavior on current restricted SQL; inspect native receipt/journal
capacity observations without putting an unbounded scan into the scrape path.
Then specify and test category-specific reviewed lifecycle/dependency/replay
rules, preserving originals and evidence rather than inventing automatic TTL.
Continue VM/VL failure/backpressure/query/freshness and coordinated047
SQL/original/key/VM/VL restore/capacity gates. Full DB-AUD-006/007 and the complete
six-phase mandate remain active; these observations do not certify production.
