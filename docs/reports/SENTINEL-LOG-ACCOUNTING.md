# Checkpoint-aware log pressure and gap reporting — SEN-STORAGE-005

15 November2026. Implementation **IMPLEMENTED**; verification **PASSED** for the
scopes below; qualification **PILOT_VALIDATED** for the bounded enrolled logical
pressure/restart/log-store exercise. Blocker **NONE** for further safe work.
Full ENG-002/Linux/platform remains **IN_PROGRESS / UNQUALIFIED**. No production
operation, database migration, dependency, collector or endpoint was added.

## Files and existing contracts

Added sources: `backend/internal/logcollector/accounting.go` and
`accounting_test.go`, `backend/internal/spoolslot/slot.go`,
`backend/internal/platform/sentinel_log_accounting.go` and its API regression test,
`scripts/run-sentinel-log-accounting.py`, the parser/schema regression
`tests/integration/test_sentinel_log_accounting_evidence.py`, this report, the
log-accounting plan and operating contract.

Modified owning paths: log collector `files.go`, `journal.go`, `runtime.go` and
`store.go`; native `logs.go`, `daemon.go`, shared capacity slot codec and
`storage_pressure_test.go`; platform `sentinel_native.go` and the existing live
log harness; native CLI `main.go`/`main_test.go`; `frontend/src/sentinelEvidence.ts`,
`SentinelPanel.tsx` and its regression tests; `scripts/sentinel_openapi.py` and
regenerated `api/openapi.json`. Existing ADR/task/backlog/status/build and Sentinel
runbooks record the closure. Other inherited shared-tree changes are outside this
increment's claim.

Contracts reused: the existing collector status; native
`POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/heartbeat`, approved
configuration retrieval/acknowledgment and `POST .../{id}/logs` item receipts;
operator agent list/detail projections; PostgreSQL30 contact/audit records and the
protected-original/VictoriaLogs boundary. Log accounting is an additive optional
health field; no authentication, enrollment, tenant binding or database migration
is introduced.

## Delivered behavior

The existing encrypted log queue persists separate lower bounds of blocked
admission attempts/attempted bytes, observed source gaps and oversized reads.
File offsets and journal cursors do not advance on ordinary capacity refusal;
blocked unread bytes remain retryable. Repeated attempts can count again and
source-gap observations do not establish an exact number of lost events.
Successful polls and reviewed disablement retain the history.

The existing lock/key/namespace/source/agent binding authenticates two fixed
preallocated slots through the shared bounded internal codec. Startup checks
accounting before checkpoint repair/history adoption. Legacy metadata, unclean
sessions and one-valid-slot recovery disclose uncertainty; both-invalid or missing
key/state inspection fails unchanged. Accounting/publication/checkpoint write
uncertainty stops capture and delivery, preserves originals and propagates close
failure. Oversized journald streams retain cursors; missing retained file
observations identify the actual retained generation, including later pressure.
Maximum valid IDs, boundaries and uint64 counters fit the bounded slot without
HTML-escape expansion. Native slot bytes and original/receipt contracts remain.

Existing heartbeat/contact transactions and operator responses carry optional
log accounting. Current identity/producer/configuration authority, canonical
bounds, same-baseline monotonicity/sticky uncertainty and two-minute future-clock
limits apply. Original health absence preserves the prior report and its clock;
provided reports cannot erase established accounting. The console distinguishes
blocked attempts, source uncertainty, queue integrity and unavailable reporting.

The installed test also exposed a diagnostic-output shutdown race. A focused
baseline reproduces cancellation turning completed status output into failure.
The CLI now finishes a started diagnostic write within its existing one-second
bound and starts no new write after cancellation. Failed/stalled output remains
an error; telemetry, source capture and receipt cancellation are unchanged.

[Plan](../plans/SENTINEL-LOG-ACCOUNTING.md),
[ADR-023 extension](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md) and
[operating contract](../sentinel/LOG-ACCOUNTING.md) define compatibility and recovery.

## Executed verification

| Capture / command | Actual outcome and limit |
| --- | --- |
| native004: four native/control/typed/log libraries, `go test -race`, scoped vet/native build |372 passing test/subtest events; two environment-dependent skips explicitly excluded. Refusal/checkpoint/bytes, clean/unclean restart, slot corruption, failed write/fsync/close, missing key/state, overflow, maximum valid report and file/journal gap/oversize/cursor regressions pass. |
| kernel002: existing owned non-root Docker32MiB/512-inode tmpfs runner | Six actual byte/inode ENOSPC cases pass with SIGKILL/reaped writers, exact originals/keys/checkpoints and local fixture ACKs. Log cases retain refused-attempt lower bounds and uncertainty through restart. Clean exits/no timeout, owned container absent after cleanup. This is a component kernel lab. |
| platform002: `go test -race ./internal/platform -run '^TestSentinel'` |106 passing events;14 named installed/environment skips excluded below. Real TLS fixture/API persistence, malformed/regressing/omitted/future/input/producer/configuration negatives and unchanged denied state pass. Scoped vet/builds pass. |
| installed005: new required log-accounting native/store test | One pass, zero skips, runner/Go/build/vet exit0, no timeout;829 frozen inputs unchanged through execution and current-source check. Actual separate native daemon, mTLS API test process, non-owner PostgreSQL30, encrypted originals and actual VictoriaLogs. |
| static002 on installed005 frozen source | Nine CLI race tests/zero skips, full `go vet -p=2 ./...` and API/native/standalone log collector builds pass. Covers diagnostic cancellation, failed/stalled output and existing CLI regressions. |
| auxiliary001 unchanged scoped inputs |197 frontend tests/zero skips, typing/build, eight Python Sentinel schema/parser checks and23 API checks pass. Regeneration preserves the exact API file. Rendering is fixture evidence; no browser/installed operator-session claim. Existing large-bundle warning remains. |
| cleanup001 | Only the newly created disposable PostgreSQL cluster is stopped; exit0 and postmaster pidfile absent. Private cluster state is retained. Native children were reaped by the test; kernel container absence is separately recorded. |

Installed observations: **616 blocked attempts /17248 attempted bytes**, one
observed copytruncate gap and two unclean restarts. Initial refusal retained
checkpoint56–84; the observed rewrite gap retained the former generation's
checkpoint56. After rewrite, the latest blocked range is0–28 in its new generation.
Two offline originals survive two SIGKILLs and one deliberately lost receipt
reply. Replay plus the newly readable generation yields **three exact protected
originals /three SQL receipts /three visible actual index events**. Workspace/site
index isolation and exclusion of raw contents/provenance from the search index
pass. Independently reviewed configuration2 disables logs while accounting
remains reported. The final native SIGTERM exits0.

This is log-route503 with control communication still available and a two-record
logical queue; it does not prove whole-network outage or enrolled kernel ENOSPC.
The API/domain runs inside the test process and identities model separate reviewers.
Actual package deployment, production identity and standalone TLS/proxy are unqualified.

### Exclusions and retained failures

Native exclusions: `TestSoftwareInventoryActualHostComparison` needs opt-in real
dpkg comparison; `TestNativeQueueStoragePressure` needs its isolated tmpfs runner
and is independently executed in kernel002. Platform exclusions are installed
labs requiring their explicit PostgreSQL/native/store/pressure environments:

- `TestSentinelLogPostgresDurableReceipts`.
- `TestSentinelExpiryPostgresAutomaticPendingRecovery`.
- `TestSentinelExpiryPostgresLostIssuanceRetainsBacklog`.
- `TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences`.
- `TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`.
- `TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay`.
- `TestSentinelLogAccountingPostgresVictoriaLogsCrashReplay`.
- `TestSentinelRenewalPostgresVictoriaStoresCrashReplay`.
- `TestSentinelMinimumBandwidthInstalled`.
- `TestSentinelStoragePressureInstalled`.
- `TestSentinelExpiryPostgresApprovedLostIssuanceRecovery`.
- `TestSentinelExtendedReplayInstalled`.
- `TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences`.
- `TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal`.

The required log-accounting installed path above is independently executed with
zero skips; the other excluded paths receive no new qualification. Earlier full
backend race failures remain **FAILED/incomplete**.

Retained native001 fails compilation on an unused import. Native003 fails a new
rotation fixture whose one-record capacity stops before checking the missing
retained source; corrected native004 tests the observed gap and subsequent
capacity without depending on random generation order. Installed001 rejects an
incorrect reused lab administrator credential; installed002 fails VictoriaLogs
readiness because the selected executable was a local-test stub. Installed003
uses actual stores but times out the disablement assertion before two normal
heartbeat intervals. Installed004 reaches disablement but fails graceful shutdown;
the CLI baseline independently reproduces the canceled diagnostic-write race.
Corrected installed005, CLI/static002 and auxiliary checks pass. Failed captures
are retained and are not converted into passes.

## Evidence and handoff

| Artifact | SHA256 |
| --- | --- |
| [sentinel-log-accounting-installed-005.json](../../artifacts/verification/sentinel-log-accounting-installed-005.json) | `0c0438caef9204a9a2e47aace5ab04da1a85ee86c1e9bb62b6492956b11c2465` |
| [sentinel-log-accounting-native-004.json](../../artifacts/verification/sentinel-log-accounting-native-004.json) | `5598597ac191f8910e84771c0882f0d80f4c991e0534f2bc94ca0c4667435c2a` |
| [sentinel-log-accounting-kernel-002.json](../../artifacts/verification/sentinel-log-accounting-kernel-002.json) | `f6c9ee6f863baae67de70371d002f848852da1c8f7ac6dfd5bab9ba5ab3e1ed3` |
| [sentinel-log-accounting-platform-002.json](../../artifacts/verification/sentinel-log-accounting-platform-002.json) | `aa7269c0497f8bba81c74a8ad37f427d1d4b5fea31ff198abb37bf0f789022b8` |
| [sentinel-log-accounting-auxiliary-001.json](../../artifacts/verification/sentinel-log-accounting-auxiliary-001.json) | `346651631a560eff788541f08eb4e4dfc1c654cee479747a9b5cc2425afe1e0c` |
| [sentinel-log-accounting-static-002.json](../../artifacts/verification/sentinel-log-accounting-static-002.json) | `3a591472d71c69b1264c3c9caa6656fde25d6ffbf7b92e002f34e0694c994cdb` |
| [sentinel-log-accounting-cleanup-001.json](../../artifacts/verification/sentinel-log-accounting-cleanup-001.json) | `2dcf4c30711d08aff5897ffa49e2670ded5a98b3f9759b7697a9d08a5353807b` |
| [sentinel-log-accounting-final-001.json](../../artifacts/verification/sentinel-log-accounting-final-001.json) | `92edd9190b3260e4fa7df96ff5593d50a1777f4be0ece90d1c32bf2adfb6f0f1` |

The aggregate pins final/failed logs, manifests and source archives. Primary
records pin their individual files and binaries; installed005's829-input archive
binds the final backend. Source archives preserve older captures; platform002
predates the independent CLI correction, covered by installed005/static002.
Gitignored artifacts are local retained evidence, not a remotely published
archive; transfer the pinned files with the report when handing them off.

## Remaining work

Next executable reliability work: enrolled **log/typed** kernel pressure through
actual receipt stores, retaining checkpoint-aware reports and originals. Real
journald distribution/retention, extended/fleet replay/resource and whole-network
outages, native CPU/core utilization coverage, supported estate, signed
packages/update/rollback, full regression and media/power/host/key/coordinated
actual store recovery remain open. Fsync, contact, source hashes and bounded
pilots do not establish exact source loss or full production readiness.

[Handoff inspection](../../artifacts/verification/sentinel-log-accounting-doc-check-001.json) SHA256 `84e52a28a022a884ca4e90fb83755ea7fec93eb552debf3a31a7b3ad429ab555` verifies15 local links, the eight table pins,77 companion hashes and10 archives/8274 file identities. Final backend/runner matches the shared tree; the only captured-source difference is the documented plan closure. This inspection is evidence validation, not additional runtime qualification.
