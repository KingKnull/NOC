# Actual dependency-process outage evidence — 2 December 2026

Continue Phase4 after the [standalone CPU/log/certificate cohorts](DATABASE_NATIVE_STORES.md).
The separately bound VM and VL increments change only opt-in test-fixture code in
`backend/internal/platform/sentinel_live_test.go` and
`backend/internal/platform/sentinel_logs_live_test.go`. No product code, migration,
operating service/configuration/credential, retained queue/checkpoint, clock,
retry policy or lifecycle behavior is changed.

| Field | Outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for separately opted-in actual VM and VL process-outage fixtures; complete Phase4/six-phase mandate remains `IN_PROGRESS` |
| Verification | `PASSED` for one actual native-library/VM and one actual standalone file-log/VL stop-and-restart race case, each separately source-bound on PostgreSQL17.12/current047 and authenticated VM1.154.0/VL1.54.0; wider mandate `PARTIAL` |
| Qualification | `UNQUALIFIED` for standalone host measurements in the VM case, exhaustive timeout/cancellation/authority/backpressure/freshness, pre-existing store-data recovery, arbitrary crash/media/host loss, coordinated047 restore, capacity or production |
| Blocker | `NONE` for continued controlled verification |
| Migration | None; all001–047 and all product inputs unchanged in this continuation |
| Next action | Review remaining timeout/cancellation/current-authority/backpressure/freshness risks and qualify current047 coordinated recovery with reviewed lifecycle/IO/deployment/capacity; preserve the exact executed scope of each cohort |

## Separate mode and actual process coordination

The existing native-library case delegates its unchanged normal flow to a
common fixture. A new test,
`TestSentinelInstalledNativeClientPostgresVMProcessOutageRecovery`, additionally
requires the explicit disposable restart opt-in and an owned private barrier
directory. The default case does not use this coordination. The previous passed
case/stages are not rerun under their old names or relabelled.

The runner creates its own PostgreSQL cluster/database and actual VM process,
verifies Basic authentication and VM identity, and supplies a private0700
directory for four fixed-name0600 coordination files. Those files are test
signals, not a product execution or recovery mechanism. No payload controls a
command, path or destination.

After the native original and SQL receipt are accepted, the test signals readiness
before projection. The parent stops **only its owned VM process**, requires
shutdown exit0, and checks that the loopback listener no longer accepts a TCP
connection. This run records connect result111. The same VM origin, owned data
directory, binary and authentication are then restarted with a new PID only after
the failed projection state is observed.

## Executed observations

Evidence: `artifacts/verification/database-vm-process-20261202/qualified/`.
One test and package pass under race with zero skips/failures. Actual VM identity
is1.154.0, binary SHA256
`777d7596b66d0f1527f9bc2f5cb04b6f092026f42bdfa1bf02a3053e22283162`.
The SQL helper requires PostgreSQL17/current047 and a non-owner/non-superuser
runtime subject to RLS. Native clients use actual TLS1.3 with fixture identities
and a deterministic sample, not a standalone host sampler.

Observed worker/SQL/original behavior while the actual VM listener is absent:

- One work attempt is handled; that count does not mean an indexed sample.
- The retained sample is `retry_pending`, with
  `metric_store_unavailable_or_ambiguous`, projection offset0 and no retained
  projection owner. Agent metadata also retains the pending projection state;
  this is a SQL assertion, not separate console/UI qualification.
- The exact encrypted original remains readable and byte-equivalent to its
  accepted canonical request. Source acceptance is not downstream VM acceptance.
- An immediate additional worker pass claims zero rows, honoring the persisted
  retry deadline. The fixture waits until that actual stored deadline; it does
  not clear/reset it, change application time, shorten the30s policy or edit
  retained state to force progress.

After a new actual VM PID is ready, unauthenticated metrics requests remain401.
The existing worker then processes the due sample, commits `indexed` with
offset1, and an authenticated actual query returns the expected float64 value.
Subsequent certificate revocation still denies future native contact and preserves
the exact original. Its integer9007199254740993 remains authoritative over the
numeric projection.

The parent records both VM PIDs, initial VM shutdown exit0, restarted VM shutdown
exit0, all four barrier phases, PostgreSQL shutdown exit0, child database/role
census0/0, no remaining owned test process group, directory removal and unchanged
source identities throughout. The VM credential is the existing explicitly
synthetic fixture credential; no operating credential is read or changed.

## Limits and source binding

This demonstrates recovery from an actual cleanly stopped VM dependency and
honored retry state. No VM sample was projected before the stop in this case:
it does **not** prove recovery of pre-existing VM data, snapshot/backup integrity,
power-loss or whole-host durability. Original custody/SQL acceptance and metric
projection remain separate durability boundaries. The previous accepted-but-
unconfirmed VM-response case has its own distinct evidence.

The VM-run751 source identities differ from the preceding successful standalone
snapshot only in the previously opt-in `sentinel_live_test.go` fixture. Every
product input and the other750 identities agree. The earlier3151-pass/128-skip
full suite remains historical at its recorded source boundary; it is not repeated
or represented as a newly executed full suite. The new separately selected race
case compiles/exercises its common flow plus the new failure branch.
Source/member/archive, scoped formatting/diff/link and cleanup read-back are in
`artifacts/verification/database-vm-process-20261202/combined-qualification.json`.

The [dependency plan](../plans/DATABASE-DEPENDENCY-OUTAGES.md), task registry,
status index and build log retain the full mandate as active/PARTIAL/UNQUALIFIED.
Wider failure/freshness/backpressure, lifecycle/IO/deployment
budgets, coordinated047 SQL/original/key/VM/VL restore and enterprise capacity
remain open. Splunk input restoration remains separate and unfinished.

## Subsequent actual VictoriaLogs process-outage cohort

`artifacts/verification/database-vl-process-20261202/qualified/` runs only the new
`TestSentinelEnrolledLogsPostgresVictoriaLogsProcessOutageRecovery` mode. One test
and package pass under race, zero skips/failures. It reuses the preserved actual
daemon after verifying its hash/59 producer inputs; no producer build or earlier
successful scenario is repeated. The two file events are explicit lab fixtures.

Only the fixture's already-owned VL child gains idempotent start/stop control.
Its normal origin, data directory, private credential file and binary remain
fixed. After two originals have been durably accepted and before indexing, the
fixture stops that process, requires clean completion, checks its listener is
closed and observes actual backend health unavailable. The real worker then
persists both receipts as `accepted` with `storage_write_unconfirmed`, no indexed
timestamp, no remaining claim owner/expiry and attempt1. Source acceptance is
retained; this is not false downstream acceptance or a PostgreSQL raw-log fallback.

The encrypted originals remain byte-equivalent. Indexed progress stays0 and the
failure counter increases by2. An immediate pass using the current receipt
versions does not make another backend attempt before the stored due time.
The new VL PID becomes ready on the same owned origin/data, and unauthenticated
metrics still return401. The fixture waits for the actual first retry deadline
(the existing first5s step), then runs the existing exact scoped index/query
assertions. Both events are visible; workspace/site denials and index exclusion
of protected raw/provenance fields still pass.

Both observed VL processes stop with exit0, and the wrapper records child
database/role census0/0, PostgreSQL shutdown exit0, no remaining owned process
group, directory removal and unchanged inputs during the run. Those outcomes
are explicit for this new cohort, unlike earlier helpers that did not publish
inner store exit status. Two native-daemon crash/replay positions and lost log
receipt behavior are also exercised by the shared flow; they are not arbitrary
crash-position or host-loss qualification.

The VL snapshot has751 identities and differs from the VM-run snapshot only in
`sentinel_logs_live_test.go`. All product inputs and other750 identities match;
both manifests/archives retain their own exact scope. The prior full suite is
still historical, not rerun/relabelled. The current VL case compiles/exercises its
changed helper and new failure branch. No indexed VL data existed before this
stop, so pre-existing-data recovery and coordinated backup/restore remain unproven.
Current archive/member/producer/source, scoped formatting/diff/link and cleanup
read-back: `artifacts/verification/database-vl-process-20261202/combined-qualification.json`.
