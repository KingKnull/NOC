# Log Intelligence executable release gates

14 November 2026. This is a required acceptance contract, with limited local test
evidence. A passing component test does not qualify an installed release. The
cross-store, power-loss, access-revocation, retention, and capacity gates below
remain open until their exact scenarios run against declared services.

Use this document with [the acceptance contract](LOG_INTELLIGENCE_ACCEPTANCE.md),
[the ingestion contract](LOG_INGESTION_CONTRACT.md),
[detection and evidence](LOG_DETECTION_EVIDENCE_CONTRACT.md), and
[the backend capability decision](LOG_BACKEND_CAPABILITY_ADR.md).

## Execution and evidence rules

Run commands from the repository root unless a block changes directory. Install
the Go version declared by `backend/go.mod`; the current CI uses Go 1.26.10.
Do not point fault-injection tests at the organization's running PostgreSQL,
log store, collector, or paging routes. Use disposable data/services, test
identities, and a recording notification endpoint.

Every gate records `pass`, `fail`, `blocked`, or `not_run`. An absent harness,
skipped test, missing service, unmeasured target, or truncated test output cannot
produce `pass`. Record the complete commands and exit codes, source commit plus
dirty-file hashes, OS/filesystem/mount options, Go/backend/database versions,
configuration hashes, executor/reviewer, timestamps, tested limits, fixture
identities, expected/observed counts, and explicit omissions. Retain redacted
transcripts and checksums under `artifacts/verification/log-intelligence/`.
This directory is an evidence convention, not a claim that artifacts already exist.

Security is an exit criterion of every phase. Each phase tests current workspace
and site authorization, least-privilege credentials, secret masking, bounded
inputs/work, audit completeness, cancellation, and failure disclosure on its new
paths. Phase 7 cannot compensate for missing earlier controls.

## Component checks that can run now

The component evidence runner checks that named scenarios actually ran, records
Go JSON test outcomes and vet exit codes, and compares source hashes before and
after execution. It refuses to overwrite evidence and always keeps installed
phase, lifecycle, capacity and production qualification false:

```sh
mkdir -p artifacts/verification/log-intelligence
python3 scripts/qualify-log-contracts.py --go go \
  --output artifacts/verification/log-intelligence/components-run-001.json
```

Use a new output filename for each execution. Exit `0` means its named component
checks passed on unchanged source; exit `1` means failed/missing checks or changed
source. Add `--require-live` after configuring `AETHER_LOG_TEST_URL` and
`AETHER_LOG_TEST_PASSWORD` for an explicitly disposable actual backend. A skipped
live test then returns exit `2` even when component checks pass. The runner never
records credentials. A passed live subset does not verify the server version,
full backend lifecycle, installed phases or production readiness; retain the
independent version/digest/topology probes separately.

These commands exercise existing source tests; the specific test names are
required so a broad regular expression cannot silently miss an intended scenario.

```sh
cd backend
go test -race ./internal/logintel -run '^TestJournal' -count=1
go test ./internal/logintel -run '^(TestRFC6587FramingBoundaries|TestSyslogUDPRejectsTruncatedPrefix|TestSyslogTLSClientIdentityAndOctetFraming|TestNormalizeFallbacksAndOriginalPreservation|TestRedactionPreservesProtectedOriginal)$' -count=1
go test ./internal/logintel -run '^(TestRuleEventOrderAndExactWindowBounds|TestRuleLateSkewAndCoverageNeverClaimClean|TestRuleSequenceRejectsTimestampTiesAndWrongOrder|TestRuleRetryDedupConflictAndScope|TestNativeAuditReadObservationDoesNotClaimFileModification)$' -count=1
go test -race ./internal/logintel -count=1
go vet ./internal/logintel
```

The repository also contains a real-backend test for ingestion, retry counts,
workspace/site isolation, pagination and analytics. Configure
`AETHER_LOG_TEST_URL` and `AETHER_LOG_TEST_PASSWORD` for a disposable instance of
the selected VictoriaLogs version, using local credential handling, then run:

```sh
cd backend
go test -v ./internal/logintel -run '^TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics$' -count=1
```

This test skips without its URL. A skip is `not_run`; its existence does not
prove retention, deletion, archival or legal-hold capabilities. Another session
is probing the selected VictoriaLogs 1.54.0 integration; incorporate only its
retained results for the exact tested source and backend version.

For application regression, run the existing repository checks after the complete
runtime change builds:

```sh
make check test build
```

`make test` can skip environment-dependent live tests. Inspect its transcript and
run the CI/disposable-live configuration in `.github/workflows/verify.yml` before
claiming a live PostgreSQL, real log-store, browser, or recovery gate passed.
Existing metric/Telegraf qualification commands do not qualify log ingestion.

## Phase exit criteria

| Phase | Required exit behavior | Reproducible source checks | Installed-system evidence still required |
| --- | --- | --- | --- |
| 1: schema, source authority, durable admission | Invalid authority and oversized records fail before acceptance; accepted receipt identifies immutable producer identity and encrypted durable source bytes; identical messages under distinct IDs remain distinct; conflicts fail; current credentials and site bindings are checked | Journal, parsing, redaction tests above | HTTP receipt response loss; crash between each PostgreSQL/journal transition; fresh-workspace directory power loss; real source credential revocation; ingress quota fairness |
| 2: transport and Linux collection | RFC 6587 frame boundaries and RFC 5425 TLS identity are preserved; truncated UDP/TCP payloads cannot reach admission; restart cannot silently skip or duplicate a file/journal position; multiline and disk buffers are bounded | Framing, TLS and UDP tests above; complete package tests | Installed Linux inode rotation, rename, copytruncate, journald cursor expiration and reboot; collector/API kill at offset commit boundary; stalled connections and concurrency limits; active-connection certificate revocation |
| 3: search | All event/aggregate/field/autocomplete/export reads have equivalent current scope; stable cursors disclose snapshot limits; totals and partial/truncated responses cannot appear exact/complete | Complete package tests and backend-specific test fixtures | Actual selected VictoriaLogs version; live arrivals with earlier event/receipt times; tied timestamps across pages; immutable snapshot or explicitly limited pagination; concurrent membership revocation on every derived read |
| 4: detection and governance | Deterministic event-time windows, insufficient telemetry, immutable rule versions, retained suppression decisions, fenced evaluation checkpoints and takeover; backfill creates no operational page | Named rule tests above and whole package | Worker crash after match/before checkpoint; expired worker resumes after takeover; new/late data reaches a finalized window; source coverage loss; approval and scheduled activation under revoked authority |
| 5: response and notifications | Grouping keys and correlation windows yield bounded incident/page counts; maintenance retains evidence; closed-incident behavior is explicit; historical/reprocess jobs cannot create operational pages | Application suite once integrated | Recording-gateway storm test; idempotent retry across detection/incident/page transactions; maintenance expiry; closed/reopened incidents; workspace fairness with incident/paging capacity reserved |
| 6: retention, exports and evidence | Original access is separately authorized and audited; canonical signed manifests bind ordered complete exports; legal holds fence deletion; offline verification rejects modification, omission, reordering, truncation and untrusted keys | Existing evidence/recovery component tests may support general platform behavior | Log-specific standalone offline verifier fixtures; custody audit; overlapping hold versus deletion; archive/restore equality and key rotation; selected backend retention/deletion/hold proof |
| 7: installed operations and capacity | Declared support profile meets measured targets; coordinated recovery reconciles all receipts/events/checkpoints/holds; signed upgrade/rollback preserves state; no secrets leak in diagnostics | `make check test build` and configured CI live checks | Sustained/burst workload and percentiles, disk-full and power-loss tests, measured buffering/drain, per-workspace interference, actual full-stack backup/restore, signed artifact and operating-owner review |

## Required fault scenarios and exact assertions

| Scenario | Injected boundary and required observation | Current executable support | Qualification state |
| --- | --- | --- | --- |
| Writer process exit after journal publication | Separate writer process exits immediately after `Put`; reopen decrypts an identical record, original bytes/hash remain unchanged, ciphertext and file permissions protect originals | `TestJournalSurvivesWriterProcessExit` launches the test binary as a subprocess | Local process-exit check available; kernel crash and power loss remain blocked |
| Retry identity versus legitimate equal messages | Retry retains original receipt time; two producer identities with equal bytes count twice; changed bytes/source/site conflict | `TestJournalRetryAndSeparateIdenticalOccurrences` | Component check available; authenticated HTTP lifecycle and identity-expiry/tombstone policy still require live proof |
| Journal quota/full filesystem reserve | New writes fail with capacity error and leave no published event; existing identity retries remain readable; usage is unchanged on rejection | `TestJournalCapacityAndDiskReserveRejectBeforePublication` tests event, byte, and free-space-reserve rejection | Component check available; real ENOSPC, short write, inode exhaustion and failed `fsync` injection remain blocked |
| Corruption/truncation | Changed or truncated ciphertext cannot be returned or silently replaced by a retry; recovered material is explicitly quarantined and accounted for | `TestJournalRejectsTamperingAndTruncation`; `TestJournalScopeAndCiphertextBinding` | Integrity rejection available; operational quarantine/reconciliation qualification open |
| Concurrent publication and canceled writer | Two journal handles publish one identity; contended lock honors request deadline with no acceptance | `TestJournalConcurrentHandlesPublishOneIdentity`; `TestJournalLockContentionHonorsCancellation` | Component check available; multi-host shared filesystem ownership unsupported until separately qualified |
| Ambiguous HTTP or log-store write | Drop response after actual backend commit; lookup/retry returns one immutable identity; raw/journal and PostgreSQL receipt reconcile without double-count or new page | No dedicated full-stack log harness recorded in this change | BLOCKED until actual PostgreSQL/VictoriaLogs/API scenario exists |
| Cross-store crash matrix | Crash after staged receipt, after journal publication, after accepted receipt, after backend insert, after visibility verification, and before final receipt commit; reconcile every committed receipt/raw record/index identity | Journal tests cover only its local publication | BLOCKED for coordinated state transitions |
| Fresh workspace and abandoned temporary files | Crash after new workspace directory creation and at file/link/directory sync boundaries; every durable acceptance survives reboot; abandoned `.publish-*` files count against real disk occupancy and have safe retained cleanup | No power-loss or interrupted-publication harness in this change | BLOCKED; inspect source concerns below |
| Stale evaluation worker | Pause worker A after lease acquisition; let B take over; resume A after expiration; A cannot commit checkpoint/detection/incident/notification; B completes once | No installed log-worker takeover test recorded | BLOCKED until a durable fence test is implemented |
| Authority revocation | Revoke membership/site/source token/certificate during paginated reads, aggregate queries, export, active TLS connection and queued job; subsequent release of data/action fails current checks within contract bounds | Journal scope rejection; rule scope tests | BLOCKED for transport/session/job propagation |
| Retention versus legal hold | Race hold activation with candidate deletion; one serialized decision wins; active hold preserves all selected originals and custody records; releases remain audited; backend deletion is independently proven | Journal `Delete` requires authorization by its caller and itself proves no hold semantics | BLOCKED until concurrent log-specific hold/delete test and actual backend lifecycle proof exist |
| Coordinated PostgreSQL/log-store/spool restore | Restore all three from different points; verify recovery watermark, identity hashes, receipts, orphaned raw/index events, holds, signing-key references, checkpoints and notification records; replay never pages for historical data | General platform recovery suites are separate | BLOCKED until log-specific recovery manifest and installed scenario exist |
| Backend capability proof | Use exact deployed backend version/image hash and deny direct tenant bypass; demonstrate declared retention granularity, deletion, archive, hold and recovery behavior with positive/negative fixtures | HTTP fixture tests plus `TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics` cover a limited ingestion/query subset when its real service is configured | Complete lifecycle/isolation capability matrix remains BLOCKED; attach exact live subset evidence separately |

## Source concerns exposed by the journal review

In the initial reviewed implementation, `syncPublish` creates the workspace subdirectory,
syncs the temporary file, links it to its final name, and syncs the workspace
directory. It does not explicitly sync the parent spool directory after creating
that workspace directory. A subprocess exit does not test persistence of that
new directory across power loss. Do not close the fresh-workspace durable
acceptance gate on these component tests alone.

The initial local journal accounting scans `.log` and `.evidence` records. An abrupt
process kill can leave `.publish-*` files before deferred cleanup executes; these
files consume disk but are omitted from those application byte/event totals.
Free-space checks provide a separate guard, but bounded retained occupancy and
safe interrupted-publication cleanup require their own contract and tests.
The runtime owner is addressing parent-directory synchronization, interrupted
publication cleanup, and durable encrypted quota accounting. These are initial
source-review findings, not executed power-loss results or claims that the final
runtime retains those defects. Recheck the final candidate and preserve its
failure-injection evidence before closing the related gates.

## Current test evidence

On 14 November 2026, the isolated `TestJournal` suite passed using Go 1.26.10 on
the workspace host. It covers subprocess exit/reopen, original encryption and
private permissions, retry/conflict/count behavior, workspace/site and ciphertext
identity binding, corruption/truncation rejection, event/byte/free-space reserve
admission, concurrent handles and lock cancellation. The helper subprocess test
returns immediately during ordinary execution and performs publication only when
launched by its parent scenario. The targeted journal race run passed in 2.784s;
the complete logintel package race run passed in 3.409s, and package `go vet`
passed on the reviewed working tree. The real-backend test was skipped in these
unconfigured local runs. These timings are test-runtime observations, not
resource or latency acceptance measurements.

Whole-package and race outcomes must be taken from the final retained transcript,
because other sessions are changing parsing, backend and platform code in the
shared tree. This document does not claim that any installed phase, full backend
capability matrix, capacity target, RPO or RTO has passed.

The follow-up runner retained [component evidence](../artifacts/verification/log-intelligence/components-20261114-01.json)
with the real-backend test explicitly skipped, then [actual-service subset evidence](../artifacts/verification/log-intelligence/components-live-20261114-02.json)
with 42 top-level tests passed, none failed/skipped, race enabled and package vet
passed under Go 1.26.10. Both artifacts record unchanged listed source during
their respective executions. The actual-service case used the disposable
VictoriaLogs 1.54.0 service documented in [its architecture findings](log-intelligence/ARCHITECTURE.md).
It proves the stated insert/retry/scoped-page/count/analytics/health subset;
server version/topology findings are separate from the runner's own assertions.
The artifacts keep all installed phases, lifecycle/capacity and production
qualification false. Later source changes require their own appropriate checks.
