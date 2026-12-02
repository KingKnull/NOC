# Authenticated native-library metric projection — 2 December 2026

**Subsequent standalone evidence:** [actual CPU and log/certificate store scenarios](DATABASE_NATIVE_STORES.md)
extend the bounded client-library scope below. The following source/run boundary
remains historical; broader reliability/recovery/capacity qualification stays open.

Continue Phase4 after the [VM/VL response increment](DATABASE_TELEMETRY_RELIABILITY.md).
This closes the optional **native-library-client** actual-VM test branch left
unexecuted there. It does not qualify standalone-daemon host measurements,
production, sustained capacity or complete multi-store recovery.

| Field | Outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the verified opt-in test fixture authentication/status correction and historical schema-label repair; application code unchanged in this increment |
| Verification | `PASSED` for one actual race scenario with PostgreSQL17.12/current047, native TLS1.3 client protocol, encrypted original/SQL receipts and authenticated VM1.154.0; full six-phase mandate remains `PARTIAL` |
| Qualification | `UNQUALIFIED` for standalone-daemon-to-VM host data, exhaustive failures/backpressure/freshness, enterprise capacity, coordinated047 recovery and production |
| Blocker | `NONE` for continued controlled qualification |
| Migration | None; no application/dependency/configuration, operating service, credential, queue/checkpoint or lifecycle change |
| Next action | Qualify standalone producer projection and current authority/retry behavior against owned authenticated VM, then widen actual outage/restart/backpressure/freshness and current047 recovery/capacity scopes |

## Reproduced fixture defect

`backend/internal/platform/sentinel_live_test.go` configured the optional VM
adapter with Basic authentication, but constructed its separate verification
`/api/v1/query` request without that authentication. This was a test prerequisite
gap, not an application query implementation defect. Earlier full-backend runs
skipped the complete opt-in case; earlier native runs did not set its optional VM
URL. Their pass results never established this branch.

The new private lab keeps Basic authentication enabled. Preflight demonstrates
unauthenticated query401 and authenticated query200 against the exact owned
store. The unchanged case fails at the expected final query visibility assertion;
its previous SQL/protocol assertions reach that branch. Baseline source, command,
failure, cleanup and logs remain in
`artifacts/verification/database-native-vm-20261202/baseline/`.

The fixture now sets the same Basic authentication on its separate query and
rejects non200 status explicitly. The final log now says current schema rather
than historical schema027; the shared database helper actually requires the
complete current047 migration ledger and PostgreSQL17/non-owner/non-superuser
RLS runtime. No product code or security control was changed.

## Actual qualified scope

Another newly owned authenticated lab runs only
`TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`
under `go test -race`, count1. One test and its package pass, zero skips/failures;
the actual VM write/query marker is present and no optional NOT_RUN marker occurs.
Command/test/source evidence:
`artifacts/verification/database-native-vm-20261202/qualified/`.

The test uses the real native **Go library** over TLS1.3 with fixture identities
and a deterministic metric sample. It is not a daemon subprocess collecting the
host. Executed assertions cover enrollment and separate approval, configuration
acknowledgement, encrypted original retention after an injected SQL receipt
failure, withheld cursor/receipt and retained endpoint queue, library queue
reopen/retry, exact original recovery, immutable SQL/certificate fences, secret
redaction and later certificate revocation without destruction of the original.
The fixture's library close/reopen is not an OS-process crash or host-loss test.

With actual VM enabled, the projection worker returns one processed sample;
SQL receipt state is `indexed` and projection offset1. An authenticated uncached
instant query at the original fractional observation clock exposes the expected
numeric projection. The encrypted exact integer9007199254740993 remains
authoritative; numeric storage is the existing float64 projection, not an exact
integer archive. No exactly-once, raw duplicate-count or transactional multi-store
claim follows from this test.

The VM binary and PostgreSQL versions are the same observed versions as the
previous increment: VM1.154.0, binary SHA256
`777d7596b66d0f1527f9bc2f5cb04b6f092026f42bdfa1bf02a3053e22283162`, and
PostgreSQL17.12. These are the checked cached lab binaries, not a claim about
the latest releases or an operating deployment. The existing fixture's explicit
test-only VM credential is used solely for its new isolated loopback store; no
operating credential is read, published or changed.

Both failed baseline and successful qualified run independently report child
database/role census0/0, owned VM and PostgreSQL shutdown exit0, temporary
directory removal and unchanged inputs during each run. Preserve the failed
baseline. No earlier successful stage was rerun.

## Source and regression boundary

All **751** backend input identities agree with the prior full backend snapshot
except `sentinel_live_test.go`. That single previously skipped opt-in fixture
contains only the authentication/status/log-label changes just exercised against
real stores. All production files and the other750 inputs are unchanged.
The prior3151-pass/128-skip full suite remains historical at its exact snapshot;
it was not rerun or relabelled as a current exhaustive suite. The changed test
compiles and passes under race instrumentation. `gofmt`, scoped diff and local
link checks plus archive/member/source comparisons are recorded in
`artifacts/verification/database-native-vm-20261202/combined-qualification.json`.

The [plan](../plans/DATABASE-NATIVE-VM-QUALIFICATION.md), existing task registry,
build log and status index retain the full mandate as active/PARTIAL/UNQUALIFIED.
Standalone producer qualification, outage/restart/authority/ambiguity behavior,
storage backpressure and freshness, category-specific lifecycle and synchronous
IO/deployment budgets, coordinated047 SQL/original/key/VM/VL restore and capacity
remain open. Splunk input migration remains a separate unfinished local task.
