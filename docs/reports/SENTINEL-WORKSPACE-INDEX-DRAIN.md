# Sentinel workspace denial and bounded indexing — 16 November2026

SEN-AUTH-036 and SEN-DRAIN-035 implement exact missing-workspace error
normalization and bounded multi-batch indexing. The active finish-Sentinel goal
remains IN_PROGRESS/PARTIAL/UNQUALIFIED. One engineer; operating endpoints and
concurrent recovery work remain outside this lab.

## Change and invariants

`Store.With` maps only PostgreSQL23503 for public
`ui_cursors_workspace_id_fkey` on `ui_cursors` to ErrNotFound. The existing
transaction, installation/workspace fences, cursor locking and callback order
remain. Other foreign-key/database errors propagate.404 is already declared
for the native log API; no schema, migration, privilege or identity change.

The log cycle now selects up to four existing20-item/8MiB batches under one
shared7s index budget. Fresh selection preserves oldest/recent scheduling and
retry/claim/version/current-authority checks; short/empty selection or errors
stop the bounded loop. Due rules retain one separate7s budget. Workspace
rotation/eight workspaces/two concurrent slots/15s overall cycle remain.
At most80 selected receipts/cycle is a bound, not measured capacity. No
original/receipt/ACK/claim/storage format, dependency or durability change.
Downgrade restores one-batch scheduling over unchanged persisted data.

[Plan](../plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md) defines the full23-input,
10,000-event,64KiB/s,180-tick finite scenario and direct actual API/SQL denial
checks. The actual non-race API's own log worker must perform indexing.

## Earlier turn observations and evidence availability

Before the tool environment changed, focused tests passed multi-batch bounds,
ambiguity/retry, native revocation across batches and independent rule progress
after7s index exhaustion.247 frozen platform Log/Sentinel race test events
passed with22 explicitly unexecuted installed cases. The first revocation test
incorrectly used ordinary committed log receipts; only its fixture was corrected
to enrolled native provenance. The first PostgreSQL preflight inspection queried
outside workspace context and RLS hid a real cursor; the inspection was corrected
to the dedicated fixture owner without disabling runtime RLS. Both failed
attempts were retained on that environment.

Actual restricted PostgreSQL and six direct updated API checks then passed:
missing workspace404, existing foreign workspace401, anonymous/forged-header/
foreign-source401 and operator native-route404. No denial accepted a receipt or
committed a foreign cursor. The active-ingestion filesystem observer parsed1877
calls, zero errors in parsed calls,19 unmatched lines and same-process detach;
its summed syscall spans were not request-stage durations. A separate normalized
work-query observation averaged2.344488ms and did not establish the throughput
cause. A runner completion handle reported exit0/one case for standalone003.

After the tool runtime was replaced, the current checkout contained these code
changes at revision `d0fdedaaca602ccbe36ecad67679156eb0a29705`, but the earlier
standalone001–003/checks artifacts and private runtime datasets were absent from
the current mount. The completion handle is not a substitute for missing full
case/source/data evidence. Do not claim an independently rechecked full003 pass,
resource result, protected-data retention or recovery from this mount. Historical
reports remain historical observations; their missing artifacts are a present
evidence limitation. No reset/cleanup/removal of those files was performed here.

## Current-mount verification

A fresh independent `sentinel-standalone-ingest-004` runner freezes the current
backend/plan/runner/helper sources and creates a new private PostgreSQL17 cluster.
VictoriaLogs was extracted from the cached pinned official v1.54.0 image into
private development tooling; its temporary container was never started and was
removed. Binary SHA256:
`549f0fc0c999150c3ac7633e13e2576febdd310479eb71e6788ac06e6a1fe0b1`.
No operating process/configuration/key/queue or product dependency was changed.

The current actual PostgreSQL race preflight PASSED/zero skips: missing scope
returns not-found without callback/cursor; current cursor preserved; unrelated
asset FK propagates; a real foreign workspace's asset is invisible to the current
runtime scope. Six direct requests to the actual non-race API also PASSED:
missing404, existing foreign/anonymous/forged-header/foreign-source401 and
operator native-route404, zero accepted receipts/foreign cursor commits.

Full actual API/native/PostgreSQL17/VictoriaLogs standalone004 PASSED in1018.10s,
runner/Go exit0, one required test/zero skips. All15640 byte-exact originals,
receipts/current native authority/index identities and680 per input across23
inputs passed. The10000-event backlog,180 actual continuous ticks/180.033686s,
64KiB/s transport, eight outage requests, one lost committed reply, SIGKILL/reopen,
real poison refusal and other-input progress, foreign workspace/site denials and
non-owner/no-bypass runtime all remain in the complete case. All three builds,
restricted SQL preflight, scoped vet and database/role cleanup exited0 without
timeout. [Runner](../../artifacts/verification/sentinel-standalone-ingest-004.json)
retains commands/source/binary identities and full evidence; production_ready
is false. Identity discovery, SQL sessions and the TLS relay remain fixtures.

Actual command from repository root:

```bash
NOC_TEST_VICTORIALOGS_BINARY="$PWD/.local/atlas-build/sentinel-index-resume-tools/victoria-logs-prod" \
python3 scripts/run-sentinel-fair-drain.py --name sentinel-standalone-ingest-004 \
  --go /home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go \
  --disposable-lab --standalone-api
```

Independent retained-evidence verification PASSED:547 frozen files/547 archive
members, all nine command logs, binaries and16160 retained private data files
hash-verified;15640 encrypted original files retained. The5,496,197-byte SQL dump
is0600, SHA256
`3ba7e3b20b2d0da41e50b0a00e4ed64b5fda233177c6952a37228674c00d620a`.
Originals/keys/identity/SQL/VL and source remain in the private owned lab. API/
native/VL/owned command children and container are absent, PostgreSQL stopped,
disposable database/role absent and administrator password removed. This checks
same-host retention/identity and shutdown, not independent key/host-loss recovery.
[Verifier result](../../artifacts/verification/sentinel-standalone-ingest-004-verified.json)
pins the verifier/private data manifest. Its first attempt used the wrong dump
metadata field and failed with KeyError before data hashing; the failed verifier
source is retained as `-verify-attempt001.py`, then corrected to the existing
`dump_sha256` contract. No product/test failure or missing dump was inferred.

Frozen004 remains unchanged. Working-tree drift is limited to the later Sentinel
observer/plan edits and concurrent recovery CLI main/physical_recovery edits;
those later files do not inherit the frozen case's qualification. The summary
and manifest retain exact names. Concurrent work is preserved.

The frozen focused race command
`go test -race ./internal/platform -run '^(TestLogCycle|TestLogWorker|TestLogReceiptScheduler|TestLogRule)' -count=1 -timeout=3m -json`
exited0:24 test pass events, zero skips/failures. Its
`sentinel-standalone-ingest-004-component-race.json` and log retain results and
hashes. This independently rechecks the worker/claim/rule regressions on the
current mount; it does not reproduce the earlier247-event scope.

## Indexing measurements and observer correction

The current active-ingestion filesystem observer PASSED its bounded scope:
15.001481 seconds from20:51:27Z, queue9971 at attachment,2776 parsed calls,
zero errors among parsed calls, six unmatched syscall lines, unchanged API
PID/start after detach. Summed file-fsync spans1.270008s and directory-fsync
spans1.725932s overlap and are not receiver stage wall times. Raw trace stays
private; [aggregate](../../artifacts/verification/sentinel-standalone-ingest-004-syscalls.json)
pins the tracer/helper/private trace. Its interval affects timing.

At20:56:06.527745694Z the exact-original/current-authority census observed
7568 indexed,8052 accepted and20 indexing receipts. Four sequential batches
have not removed the visibility bottleneck. A separate read-only30-second
observer recorded27 backend insert requests and135 visibility queries, while
the normalized receipt work-selection query increased33 calls/647.899887ms
(19.633330ms/call in that interval). Backend server request durations totalled
0.008003494s for inserts and0.049560939s for queries. These counters include
visibility retries; they are not complete worker-stage durations. Two sampled
SQL wait snapshots do not establish a wait distribution.

The backend verifier polls at0/0.1/0.3/0.6/1.0s before accepting every exact
masked event hash. The pinned VictoriaLogs v1.54.0
[rows-buffer source](https://github.com/VictoriaMetrics/VictoriaLogs/blob/v1.54.0/lib/logstorage/datadb.go#L765)
schedules a one-second flush timer for small buffered inserts. This mechanism
and observed five-query/write pattern support serial visibility waiting as a
bottleneck; they do not prove it explains all pipeline latency. Retained
`sentinel-standalone-ingest-004-index-observer.py/.json` and
`sentinel-index-visibility-reference/sources.json` pin the observer and vendor
sources. No forced flush, visibility shortcut or durability change was made.

The frozen profiler's SQL filter omitted leading WITH queries. The working-tree
test helper now includes those statements, case-insensitive and after leading
spaces. Its actual SELECT ran against the owned004 PostgreSQL and returned the
receipt-selection query among62 normalized queries; the separate working-tree
platform compile check exited0 with no tests executed. The query-check/compile
JSON files pin this observer-only correction. Frozen004 is unchanged and cannot
qualify the later helper edit. Concurrent recovery work/host load and the
environment transition prevent attributing baseline differences solely to code.

Capture/drain380.917412s and subsequent index wait446.144390s are distinct
measurements. All-indexed was observed at21:03:32.679486006Z. Normal successful
eight-item receiver requests have1842 samples, median0.129183183s/p95 0.204452018s.
Excluding50 requests overlapping the filesystem trace leaves1792 samples,
median0.128833098s/p95 0.203267242s. These are receiver durations, not collector
end-to-end or isolated uninstrumented worker timings. Sampled native peaks were
41584/57272KiB over145/380 samples for the two PID/start pairs; average35.38%/
16.90% of one core in their sampled intervals. API21 samples peak26908KiB and
average13.00% of one core. Peaks between samples are unknown. The
`sentinel-standalone-ingest-004-measurements.json` retains exact intervals and
source result identity. Earlier429.732s baseline is historical and its artifacts
are absent here; neither an indexing-speed improvement nor causal receiver-speed
improvement is established by this cross-environment comparison.

SEN-AUTH-036 IMPLEMENTED/PASSED/bounded PILOT_VALIDATED for actual disposable
SQL/API denial scope. SEN-DRAIN-035 bounded scheduling IMPLEMENTED; complete
finite pipeline,24 current scoped races and active filesystem observer PASSED;
overall drain/capacity verification PARTIAL and full Sentinel UNQUALIFIED.
SEN-INDEX-037 is IN_PROGRESS/PARTIAL/UNQUALIFIED: the backend comparison below
passed, product batching change and changed-worker/SQL/full pipeline verification
remain NOT_STARTED/NOT_RUN. Blocker NONE for safe development. Next: review80-item
SQL transaction occupancy/rule fairness under the
[measured follow-up plan](../plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md#measured-follow-up-sen-index-037),
then implement a justified bounded change with total80 limit/8MiB/shared7s
index/independent7s rule/claims/current authority intact and run scoped races/
SQL/full unchanged23-input acceptance. No80-item worker change is implemented
by this experiment. Remaining
estate/families/admission/sustained/fleet/release/coordinated recovery stay open;
full Sentinel/Linux/platform remain IN_PROGRESS/PARTIAL/UNQUALIFIED.

## Isolated backend batching comparison — SEN-INDEX-037

After004 stopped, `sentinel-index-visibility-001-run.py` froze its backend plus
one synthetic diagnostic fixture and launched a separate private loopback
VictoriaLogs v1.54.0 instance. The actual `VictoriaLogs.Write` verifier performed
three alternating20/80-item writes:20-item median1.005376156s and80-item
median1.009787972s. Mean verified backend rates19.82/79.25 events/s describe only
this small fixture, not SQL/native/fleet capacity. The same visibility wait can
be amortized over more records; transaction occupancy and due-rule fairness
remain untested by this backend-only comparison.

One required Go test/zero skips PASSED. All380 masked event identities, foreign
workspace/site denial, stable retry and an actual committed insert whose reply
the fixture deliberately discarded passed. The real backend insert completed
before the fixture returned an error; the client preserved ambiguity and retried
stable IDs. This is not a random network/power failure or exactly-once promise.
Service stopped/password removed/frozen source unchanged; private storage and
fixture/driver/source manifest retained.
[Experiment record](../../artifacts/verification/sentinel-index-visibility-001.json)
pins actual command/log/binary/source identities. No platform batching, claim,
authorization, original custody or durability behavior changed in this experiment.
