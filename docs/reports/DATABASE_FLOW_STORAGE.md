# Flow storage, capacity and safe failures — 2 December2026

Later [native capacity visibility](DATABASE_NATIVE_CAPACITY.md) completes the
historical observation/exporter slice without a native scrape scan, admission
cache or retention change. Its current749-input backend vet/tests/build pass
(3140 passes/127 explicit skips); the flow measurements/error/pilot evidence
below retain their original745-input boundary. Native/flow reviewed lifecycle,
live filesystem/content health, VM/VL and coordinated recovery/capacity remain open.

DB-AUD-006/007 continuation of [native payload/lifecycle](DATABASE_PAYLOAD_LIFECYCLE.md)
and the complete database mandate. Implementation: **IMPLEMENTED** for the
measured flow slice and verified safe-error correction; full lifecycle remains
**IN_PROGRESS**. Verification: **PASSED** for the declared SQL/handler/race/native
pilot and backend scopes below. Qualification: **PILOT_VALIDATED** only for the
bounded loopback native IPFIX/HTTPS/restricted-PostgreSQL scenario. Full retained
lifecycle, capacity, VM/VL, recovery and production remain **UNQUALIFIED**.
Blocker: **NONE** for continued controlled development.

## Verified defect and correction

`backend/internal/platform/flows.go:ingestFlows` previously treated every
unexpected transaction error as malformed flow input and returned `err.Error()`
in an HTTP400 `invalid_flow` response. The actual restricted-SQL baseline proves:

- An isolated trigger raises a private marker with SQLSTATE23514. The response
  was400 and exposed both the marker and SQLSTATE, although rollback correctly
  preserved committed flow/source/audit/cursor state.
- A separate controlled cursor-admission timeout at the bound inner handler
  was400 instead of the shared503 `database_busy` response.

The correction introduces a private `flowInputError` for the eight fixed
normalization/unsigned-integer validation reasons. Their text and400 behavior
are unchanged. Only those recognized input errors are exposed as `invalid_flow`;
unexpected SQL/connection/domain failures now use the existing safe `failure`
handler. Actual SQL fault returns generic500 `internal_error`, with neither
marker nor SQLSTATE in the response. Internal admission expiry retains503
`database_busy`, without `Retry-After` or automatic retry. The existing422
retained-cap and404/412/current-authority/recovery mappings remain in place.
Private server diagnostics retain their existing logging behavior.

Changed production file: `flows.go`; risk addressed: client disclosure of
database internals and incorrect retry/error classification. New actual SQL
regressions: `flows_capacity_live_test.go`. `scripts/flow_openapi.py` is the source
for the two flow endpoint contracts; its generated responses now explicitly
include503. Generator-produced scoped updates to `api/openapi.json` preserve
every other path/component, including concurrent dashboard work. Existing500
was already documented. No request/success body, route, storage or schema change.

No migration is required. All001–046 bytes still match HEAD and047 matches its
frozen hash. Source rollback needs no data migration. No live service, database,
credentials, permissions, queues, checkpoint or retention operation was changed.

## Populated restricted-SQL observations

Private PostgreSQL17/current001–047, SCRAM on literal loopback, dedicated
test-owned database and non-owner runtime. The fixture creates real users,
memberships, bearer credential and independently approved flow profile, then
executes HTTP handlers against actual SQL. Inputs are explicitly synthetic,
already decoded IPFIX JSON; they are not estate traffic or native exporter proof.
Each batch has at most100 records and preserves9007199254740993-byte counters
as canonical decimal strings. A fixed fixture domain clock controls event age;
wall-clock request spans are measured separately under the race detector.

| Retained records | JSON-text bytes | Stored JSON-column bytes | Table/TOAST bytes | Index bytes | Total relation bytes |
| ---: | ---: | ---: | ---: | ---: | ---: |
|100|100592|102564|172032|90112|262144|
|1000|1006893|1025964|1400832|491520|1892352|
|4999|5037885|5128938|6864896|2457600|9322496|

These are current qualified-run physical/JSON footprint points; baseline figures
are retained separately. Random identities and page/index occupancy vary. Fifty
successful bounded batches have median0.304442s, nearest-rank p95 of0.530763s and
maximum0.553403s in this single warm race-build scenario. There is no claim of
latency improvement, non-race throughput, CPU/RAM/WAL/IO envelope or enterprise
capacity. Ingestion still reads the bounded retained cohort and serializes the
workspace; those costs and the absence of reclamation remain limitations.

At4999 records, two concurrent API requests produce exactly one204 and one422,
leaving5000 records. Exact duplicate delivery at full capacity still returns204
with unchanged retained evidence and source/audit/cursor state. A new record
returns422 without a partial commit. A valid first record followed by changed
immutable content returns412 and rolls back; a valid first record followed by
malformed input returns400 and rolls back. Runtime UPDATE/DELETE return42501;
an unscoped runtime SELECT sees zero rows.

Advancing the fixture domain clock25 hours makes the ordinary query's current
window empty while `retained_records` stays5000. A fresh incoming record still
gets422. These actual ingestion/query paths do not reclaim capacity with age;
the source has no flow expiry job. This is finite retained pilot evidence, not
an indefinitely sustainable collector. The concurrent test proves application
`Store.With` serialization, not every possible direct-SQL count race.

## Native loopback pilot

The existing installed `/usr/bin/telegraf` reports **Telegraf1.40.3,
git HEAD@41b45388**. The previously skipped native pilot was executed separately
once, using a new test-owned SQL cluster, ephemeral UDP ports, private generated
TLS receiver/configuration and only owned child processes. No package install or
operating Telegraf service change. Numeric telemetry storage is explicitly a
test double; this is not actual VictoriaMetrics qualification.

Original synthetic IPFIX packets establish three retained records and exact
total9007199254741011. The actual decoder/receiver checks missing-template
rejection, IPv6, identical original receipt on duplicate, one observed retry
during a503 outage, restart requiring template resend and persisted site-access
revocation. UDP loss, exporter authentication, actual header sequence/export
clock/domain binding, broader template-cache lifecycle, native handling of422
capacity and sustained retention/backpressure remain unqualified.

## Verification, provenance and retained failures

Evidence root: `artifacts/verification/database-flow-20261202/`.
Revision `2b4dc3f73a9e5adedcd82b8e4a935a1058b4ac80` plus recorded worktree.
Qualified/native/full-regression snapshots contain the same745 backend Go/SQL/
JSON/module inputs and agree with current source. A gzip source archive is
member-hash verified. Original pre-correction `flows.go` and the first baseline
test file are retained byte-for-byte against their captured hashes; production
and test diffs are separately reviewable.

| Scope | Actual outcome |
| --- | --- |
| `baseline/` | Populated capacity/growth and two rollback subcases pass; SQL disclosure/status regression fails as expected, command exit1. Source unchanged during run; failure retained |
| `admission-baseline/` | Newly added bound-inner-handler admission regression fails with400, command exit1; no already completed passing baseline case repeated |
| `qualified/` | Current `go test -race` exits0:10 passing test/subtest events, one explicit installed-pilot skip. Actual SQL capacity/error cases, four existing flow cases and network-investigation mapping/window case pass |
| `native-ipfix/` | Previously skipped installed native pilot executed once:1 race test pass, zero skips, command exit0;3 exact records, restart/outage/site checks above |
| `regressions/` | Current `go vet ./...`, `go test ./... -count=1 -json -timeout=5m`, `go build ./...` all exit0.3133 test/subtest passes,127 explicit opt-in skips;32 package passes and7 packages without tests |
| API contract | Authoritative flow generator adds only the two503 response definitions; other paths/components remain unchanged; exact source/output hashes retained |

The original qualified wrapper exits1 because its strict no-skip rule also
matches the installed native pilot. Its summary is preserved. The independent
`verification-audit.json` states the actual10-pass/1-skip Go result; the native
pilot then passes in its own prerequisite-correct scope. The original skip is
not relabelled, and the completed passing qualified stage is not repeated.
The separate full-suite127 skips likewise remain explicit; they are not
deducted because another environment exercised one of their scopes.

All four owned SQL clusters are stopped/removed; owned child database/role
census is zero. Private ephemeral owner credentials are unpublished. Broad
worktree/frontend changes remain outside this correction.

## Next work and full-mandate limits

The flow storage/cap/atomicity/error baseline is complete for this slice. There
is still no reviewed native/flow reclamation protocol. Preserve original hashes,
receipts, current software/FIM bases, incident/evidence references, immutable
history and replay identities. Establish current hold/dependency/recovery and
tombstone behavior before deleting or expiring anything. Bounded native quota
visibility must not add an unbounded filesystem/SQL scan to `/metrics`.

Continue native/flow capacity visibility and reviewed lifecycle, per-operation
database budgets and deployment envelope, actual VM/VL failure/backpressure/
query/freshness and coordinated047 SQL/original/key/VM/VL restore/capacity.
The complete six-phase mandate remains **IN_PROGRESS/PARTIAL/UNQUALIFIED**;
this pilot does not qualify enterprise capacity or production rollout.
