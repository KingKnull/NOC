# Agent fork audit and foundation verification

2 December2026. Full seven-stage goal: **IN_PROGRESS**. Overall verification:
**PARTIAL**. Product qualification: **UNQUALIFIED**. No deployment, migration,
production credential/service/network change or remote publishing was performed.

## Implemented increment

Stage1 audit/inventories and all six Stage2 design documents are written; the
exact master specification/recommendations and fourteen candidate gates remain
in the [full plan](../../../docs/plans/AETHER-AGENT-FORK.md). ADR-054 records the
engineering boundary. Linux foundation code adds `cmd/aether-agent`, private
producer identity/lease/health, exact-byte config parsing and an adapter around
one native Telegraf runtime. The original CLI, plugins/config/runtime/buffers,
license, module path and every imported file are preserved.

New command surface: `version`, `collectors list`, `validate`, `run`, `status`,
`help`. It is a developer foundation, not an enrolled fleet member or installer.
Enrollment, remote policy/config/rollback, production-qualified central transport, agent-side
approved discovery/topology/inventory and signed upgrades/packaging remain open.
Non-Linux private-state execution deliberately fails until platform support is
implemented; Windows compilation alone will not qualify service/ACL behavior.

## Source and environment evidence

- Parent repository HEAD at inspection:
  `ee5e0c2c5fa25078df38faa1cf6651da5f398f91`; dirty concurrent NOC changes are
  preserved. Agent subtree had no own Git history and was wholly untracked.
- Complete public archive comparison: all6,554 upstream files match commit
  `a88640e356fc1e35a10f63eb30f4a3a108a113b8`, with3 pre-existing local READMEs,
  no differing/missing upstream files. HTTPS archive trust is not a release/tag
  signature or local Git ancestry. [Raw comparison](evidence/upstream-comparison-20261202.json).
- All6,557 imported files remain byte-identical to the captured local baseline.
  Source map:581 Go directories,2,316 Go files,692 test files. Required modules:
  260 direct/364 indirect; inventory does not imply vulnerability/license review.
- Local source declares1.41.0 with an Unreleased changelog and Go1.27.0. The
  base `/usr/local/go/bin/go` is1.25.0; automatic toolchain selection uses the
  cached1.27.0 toolchain. Tests/builds put the base Go launcher on PATH and let
  that selection operate. NOC's prior1.40.3 qualification is not reassigned.
- [Inspected/current source identities](evidence/source-identities-20261202.json)
  bind specific code files, not just the parent Git commit. Source capture and
  public comparison are separate from execution, installation or security proof.

## Executed commands and actual outcomes

Commands below ran from `aether-agent/`, with `/usr/local/go/bin` on PATH. Long
builds/checks use at most two Go build workers (`-p2`/`GOFLAGS=-p=2`) and
`GOMAXPROCS=2` where stated in the retained logs. New compiler scratch moved to
`build/aether/tmp` because shared `/tmp` was near capacity. Owned temporary
resources were isolated; unrelated `/tmp` and all live services were preserved.

| Command / scope | Outcome and exact limit |
| --- | --- |
| Read both supplied files; read charter/index/instructions, inspect Git/source/backend | Completed; audit scope is structural whole-tree plus detailed relevant runtime/config/buffer/protocol inspection, not every plugin line/security audit |
| `python3 scripts/aether/source_inventory.py --capture` | Exit0; captured6,557 original files; repeat capture refuses overwrite |
| `python3 scripts/aether/source_inventory.py` | Exit0 on repeated checks:0 changed/missing originals,0 unclassified additions |
| `git ls-remote --tags` for v1.40.3/v1.41.0 | v1.40.3 annotated tag/peeled41b45388 commit; no1.41.0 tag returned |
| `git ls-remote ... HEAD refs/heads/master` and bounded pinned HTTPS archive comparison | Exit0; public a88640e3 source content identified as above; no original files replaced |
| `GOTOOLCHAIN=local timeout90 go test ./agent ./config ./models ./metric ./selfstat ./persister -count=1` | Exit1 before compilation: base1.25.0 cannot satisfy module1.27.0 |
| Same selected baseline with automatic toolchain, timeout120 | Exit124 during dependency/bootstrap work; not a test pass |
| Selected baseline with `-tags 'custom inputs.cpu inputs.mem inputs.internal outputs.file'`, timeout90 | Exit1: agent/config fixtures request excluded plugins/parsers. Models/metric/selfstat pass; persister has no tests. No fixture/test weakened |
| Unchanged-source selected baseline with all registrations, `-p2`, timeout600 | Exit124 during broad dependency materialization; not a pass. Later selected final run below completes this scope |
| New state/supervisor/runtime initial compile | Exit0; packages compiled before test files were added; explicitly not test coverage |
| Initial new state/supervisor/runtime JSON tests | Exit1: Go's numbered `t.TempDir()` fixture directories use0777 filtered by umask, not required0700. Native pipeline/config tests already pass. Fixture setup was corrected, production checks retained |
| Initial custom CLI JSON tests | Exit1 for same private-directory fixture issue; version/list/validate/invalid-command cases pass |
| `go test -p2 -tags 'custom inputs.file outputs.file parsers.influx serializers.influx' -json ./internal/aether/... ./cmd/aether-agent -count=1` | Exit0:20 top-level tests,33 test/subtest pass events,4 test packages,0 fail/skip |
| Same four-package custom check with `-race` | Exit0:33 pass events,4 packages,0 fail/skip |
| `go vet -p2 -tags 'custom inputs.file outputs.file parsers.influx serializers.influx' ./internal/aether/... ./cmd/aether-agent` | Exit0; declared new-code/custom-command scope only |
| `make -f Makefile.aether build BUILDTAGS='custom inputs.file outputs.file parsers.influx serializers.influx' UPSTREAM_COMMIT=a88640e356fc1e35a10f63eb30f4a3a108a113b8` | Exit0; actual fixture binary, SHA74264f6c4d4bdbaa40bc84a9d7ab9649eee5d858fb2411dfca7e26f24ade97a4, retained at `build/aether/aether-agent-fixture` |
| Disposable compiled fixture process check | Exit0; two actual collection/restart runs, duplicate runtime exits1, both SIGTERM exits0, live/released lease/status and unchanged producer verified; exact evidence below |
| `go test -short -p2 ./... -count=1` | Time-budget termination after120s (child SIGTERM, -15),104 packages reported PASS and22 no-test packages before stop;0 reported failed packages, but entire suite did not finish. Short mode is the existing default unit-test posture, not full integration qualification |
| `go vet -p2 ./...` | Exit1:10 unreachable-code diagnostics in unchanged generated Influx-parser code mapped by line directives to machine.go.rl. Full default command is not passing |
| Upstream-supported `GOFLAGS=-p=2 make vet` | Exit0. Original Makefile164–166 explicitly excludes `plugins/parsers/influx`; no exclusion was added or broadened by this work |
| `go test -p2 -json ./agent ./cmd/telegraf ./config ./models ./metric ./selfstat ./persister ./internal/aether/... ./cmd/aether-agent -count=1` (default full registrations) | Exit0:266 top-level tests,647 test/subtest pass events,10 test packages,18 explicit disk-buffer capacity subtest skips,1 package with no tests. No test failed. This is selected core/original CLI/config/buffer and new-code scope, not all plugin tests |
| Final custom CLI `-race` after explicit build-identity change | Exit0:4 top-level/4 pass events,0 fail/skip; other three new-code packages were unchanged since their passing race run |
| Default all-plugin `make -f Makefile.aether build UPSTREAM_COMMIT=...`, timeout180 | Exit124 during cold `-trimpath` compilation. Fixture binary preserved; no full-build success inferred |
| Bounded default full-registration build retry | Exit0 in130.53s; no termination/resource-reserve trigger. Actual Linux binary registers247 inputs,68 outputs,35 processors,9 aggregators,8 secret stores; counts are registrations, not device-support evidence |
| Full-binary native process runner | Exit0; two real file collection/restart/duplicate/TERM/status checks pass; historical pre-metadata-correction evidence is retained |
| Build identity correction and `go version -m` inspection | Initial artifact inspection found unbound Telegraf core version and automatic parent NOC VCS stamping. Additive Makefile now binds core/source identities and uses `-buildvcs=false`; rebuilt artifacts are checked explicitly, not reassigned earlier hashes |
| `go test ./internal/aether/telegraf -run '^TestHealthSnapshotPreservesNativeTimingWindows$' -count=1` before correction | Exit1 with actual gather averaging30 instead of20 and write300 instead of200; proves health reads consumed native timing windows |
| Final four-package custom `-race` check after timing correction | Exit0:21 top-level/34 pass events,4 test packages,0 fail/skip; new regression preserves native timing windows and unknown duration before observation |
| Final default-registration selected core/CLI JSON check after timing correction | Exit0:267 top-level tests,648 test/subtest pass events,10 test packages,18 explicit capacity skips,1 no-test package,0 failures |
| Final upstream-supported `make vet` after timing correction | Exit0; original parser exclusion unchanged |
| Final default Linux build plus `scripts/aether/check_native_process.py --binary build/aether/aether-agent` | Exit0; exact final SHA df4c4febbd0d55edee582c560654c4f5442e6a0b070238c99b928c4c49a16fdc, two actual process runs, source/core version1.41.0 agree, no parent VCS revision embedded; all registered-plugin counts above retained |


The broader core run's18 skipped cases all come from the existing generic
bounded-capacity suite applied to the **unbounded disk buffer**. Their recorded
reason is `tested buffer does not have a maximum capacity`.
[Exact names/reasons](evidence/core-skips-20261202.json) are retained; they do not
prove disk quotas or allow treating skipped cases as passing. This is a concrete
offline-delivery design gap, independently recorded before this fork.

Every JSON-reported test/subtest result and complete command output is retained
through [test-log index](evidence/test-log-index.json), including initial failures
and timeouts. [Module-check termination details](evidence/module-check-attempts-20261202.json)
retain execution reasons. [Fixture process evidence](evidence/native-cli-process-20261202.json)
contains measured status/output/identity and the binary hash. The additional
reproducible runner is `scripts/aether/check_native_process.py --binary PATH`.

## Final artifact and preservation corrections

The cold all-plugin build's180s deadline expired. Its exact tool handle was
polled to terminal state; an owned-process check confirmed no old compiler
children before removing only owned Go compiler scratch. The cached600s retry
with a5GiB free-space reserve **passed in130.53s**. Subsequent metadata and timing
corrections were rebuilt and checked against their own exact artifacts.

The final default Linux binary is `build/aether/aether-agent`, SHA-256
`df4c4febbd0d55edee582c560654c4f5442e6a0b070238c99b928c4c49a16fdc`.
[Final actual process evidence](evidence/native-cli-process-timing-final-20261202.json)
records its247 input/68 output/35 processor/9 aggregator/8 secret-store
registrations and two successful disposable process runs. These counts do not
qualify all plugins or imply support on other operating systems.
[Final build metadata](evidence/binary-buildinfo-timing-final-20261202.txt) confirms
source/core1.41.0, declared pinned upstream commit and absence of automatic parent
NOC VCS stamping. No whole-fork Git revision, signed release or install is claimed.

The Aether build now binds `internal.Version`/`internal.Commit` as well as its own
version fields, preserving upstream version-sensitive config/self-stat behavior.
It explicitly disables parent VCS auto-stamping while standalone ancestry is
open. Both corrections are limited to additive build/command files.

Native `timingStat.Get()` resets the underlying average. The added regression
first failed on the original adapter, then passed after an Aether-only forwarding
statistic observer was added. It forwards native Incr/Set/Get/name/tag behavior
unchanged and caches the last duration for health without reading/resetting the
native average. Unobserved duration is null. The upstream registry still owns
its original statistics; no upstream source file, metric window or collector was
reimplemented. Final normal/race/core/native-process checks include this fix.

## What these checks prove

1. New code uses the actual Telegraf runtime, registration/configuration and
   native metric pipeline, rather than simulated counters or another collector.
2. Parse validation can inspect disk-buffer configuration without creating or
   opening its WAL/output; configured collectors are not executed as validation.
3. Producer UUID publication/reopen/concurrent creators, strict schema/duplicate
   key/size checks, permissions/symlinks, process lease and read-only observation
   are exercised. Corrupt identity is preserved and fails; no silent regeneration.
4. Startup/runtime failure, early cancellation, duplicate start, health-write
   refusal, normal cancellation and unexpected runtime exit have deterministic
   component cases. Actual process restart/SIGTERM behavior is separately tested.
5. Health distinguishes process lifecycle, measured configured-plugin counters,
   retained observation and current lease/freshness. Readiness/delivery remain
   unknown; enrollment is absent. A file output cannot fabricate backend export.
6. Original core/CLI/config/buffer tests pass at the selected scope. Original
   bytes/licenses/module imports remain unchanged. All-plugin/OS compatibility
   and release qualification require their own finished evidence.

## Unresolved work, limits and next action

- The entire seven-stage production-oriented agent is unfinished. None of the
  fourteen candidate gates is promoted to fully implemented/tested by this
  increment. Current source is an additive developer foundation.
- Full all-plugin unit/integration/race/OS/device/recovery/capacity suites are
  unfinished. Raw default vet's generated-parser warnings remain; the existing
  upstream-supported target passes. `golangci-lint` is absent, so supported
  linter execution is NOT_RUN; no linter configuration was weakened.
- Public commit content is identified, but standalone fork Git ancestry/remote,
  signed release/tag verification and actual distribution publication remain.
- The generic upstream HTTP output follows its existing redirect/any2xx/drop
  policy. The separate Aether metric output enforces the narrower current
  ingress acknowledgement contract, but has no actual NOC/VictoriaMetrics or
  durable-WAL outage/restart qualification. [Stage4 component status](TELEMETRY_CONTRACT.md#stage4-metric-output-component)
  documents the boundary; no alternate wire protocol or new database is
  justified.
- Native WAL is reusable but experimental/unbounded; full disk can lose/corrupt
  data. Existing storage/repair/host fencing must be adapted and proven with this
  exact runtime, rather than automatically bypassed or deleting queued originals.
- No actual NOC/VictoriaMetrics path, central agent health, enrollment/cert
  rotation/revocation/config rollout/rollback, approved SNMP/LLDP discovery,
  inventory reconciliation, signed update, Debian/systemd or Windows installation
  was commissioned. Existing central services are reuse candidates with actual
  authorization/internal-package constraints, not missing services to duplicate.
- Config parsing can read TLS/secret/plugin configuration and is not a sandbox.
  Upstream plugins own their logging/startup/deadline behavior; universal
  secret-redaction and a universal shutdown bound are not proven. Local native
  command has no automatic runtime restart or remote administration listener.

The Aether WAL now also has a subprocess crash/restart test. It starts the real
Telegraf runtime in a child test process, forces a disk-backed metric to remain
queued through repeated HTTP503 responses, kills that process, and starts a new
process on the same WAL. The restarted runtime delivers the original timestamp,
receives empty204, and confirms its queue is empty before graceful shutdown. This
is a local TLS fixture and a process-level WAL result; it does not exercise the
NOC server or managed host/disk guard.

The attempted backend contract suite is currently blocked before test execution.
`/usr/local/go/bin/go test ./internal/platform -run
'TestAetherExportIsExplicitScopedAndPreservesApprovedInputs|TestCompressedTelegrafUsesCurrentAdmissionAndCredentialFences|TestCollectorBufferRevisionIsolationAndLegacyMode'
-count=1` fails to compile the parent backend package because committed
`backend/internal/platform/service_slos.go` references undefined `ctx` at lines
567, 570, 590, 593, 609, 612, 618 and 622. No agent or backend source was changed
for this attempt. The source review still confirms the expected authenticated
connector ingress, server-owned scope injection and empty204 success contract;
that review is not an executed end-to-end test.

Next executable action remains within the authorized goal: once the parent
backend build blocker is repaired by its owner, rerun the targeted backend
contract tests and exercise the Aether output against a disposable backend
instance. Then qualify ambiguous replay and the existing host/disk guard before
moving to network intelligence. Whole-module/OS compatibility and installed
gates remain separate work. Preserve the full scope and current source/evidence;
production activation remains separately authorized.


## Final documentation and source checks

The final `source_inventory.py` check passes for all6,557 imported files with0
changes/missing files and0 unclassified additions. Go formatting and both Python
helper syntax checks pass. Added/affected local document links and headings,
scoped Git whitespace checks and final artifact identity are checked in
`evidence/final-qa-20261202.json`. [Every changed file](CHANGED_FILES.md) lists
new source/design/evidence, the precise parent-record contributions and local
ignored build artifacts. No generated catalogue or unrelated application file
was edited by this increment.

## Stage4 component follow-through — 2 December 2026

Source review found that the current tree already contains an Aether-only metric
output in `internal/aether/transport`: it uses the current Telegraf JSON ingress,
requires authenticated verified TLS, disables redirects and proxy forwarding,
bounds serialized requests/responses and HTTP time, accepts only empty204, and
returns delivery errors for Telegraf's existing queue/WAL retry. Component tests
exercise exact JSON timestamps/204, redirect refusal, refused and wrong-success
responses, bounded bodies, retry/backoff/recovery, invalid metrics, untrusted CA
and request timeout. This supersedes the earlier description that this adapter
was still to be implemented; it does not establish backend/WAL/production
qualification.

One lifecycle gap was fixed: `supervisor.Run` now reads a prior schema1 health
record after acquiring the runtime lease, validates that it belongs to the same
persistent producer UUID, and carries the last confirmed export timestamp into
the new process health record. Missing first-run health remains valid. Malformed
or foreign health evidence is preserved and startup fails closed. A regression
runs two actual supervisor lifecycles against the same private store and proves
the acknowledged timestamp survives a restart with no new acknowledgement.

Verification after this change:

| Command / scope | Result |
| --- | --- |
| `go test -p 2 -count=1 ./internal/aether/supervisor ./internal/aether/telegraf` using Go1.27.0, local writable `GOCACHE`/`TMPDIR` | PASS; both packages |
| `go test -p 1 -count=1 ./models -run 'TestDiskBufferNonEmptyCloseKeepsMetrics|TestDiskBufferTrackingOnOutputOutage'` | PASS; existing Telegraf WAL close/reopen and output-outage tracking cases; does not prove Aether runtime-level restart/replay |
| `go test -p 1 -timeout=60s -count=1 ./internal/aether/transport` outside the sandbox for local TLS binding | PASS; package completed in1.598s |
| `go test -race -p 1 -count=1 ./internal/aether/supervisor` | PASS |
| `go test -p 1 -timeout=45s -count=1 -run '^TestAetherWALReplaysQueuedMetricAfterRuntimeRestart$' ./internal/aether/telegraf` outside the sandbox for local TLS binding | PASS; actual runtime closes/reopens Telegraf disk WAL after HTTP503, then replays the same nanosecond timestamp and receives empty204 |
| `go test -p 1 -timeout=45s -count=1 -run '^TestAetherWALSurvivesAgentProcessCrash$' ./internal/aether/telegraf` | PASS; child runtime process is killed with a queued WAL metric, then a new process replays the same timestamp, receives empty204, confirms an empty queue, and shuts down cleanly |
| `/usr/local/go/bin/go test -p 1 -timeout=90s -count=1 ./internal/aether/telegraf` | PASS; complete Aether Telegraf runtime package after process-restart test changes |
| `/usr/local/go/bin/go test -race -p 1 -timeout=120s -count=1 ./internal/aether/telegraf` | PASS; complete runtime package, including child process kill/restart and controlled shutdown |
| `/usr/local/go/bin/go test -p 1 -timeout=90s -count=5 -run '^TestAetherWALSurvivesAgentProcessCrash$' ./internal/aether/telegraf` | PASS; five repeated crash/restart runs, no flakes |
| `/usr/local/go/bin/go vet ./internal/aether/telegraf ./internal/aether/transport ./internal/aether/supervisor` | PASS; all three scoped packages |
| Initial race run of `TestAetherWALSurvivesAgentProcessCrash` | FAILED in test harness shutdown: Go's test child reported SIGTERM despite Telegraf completing its stop log. Replaced signal-driven helper shutdown with a private stop marker; full package race rerun passes. |
| `go test -race -p 1 -timeout=90s -count=1 ./internal/aether/telegraf` outside the sandbox | PASS; runtime package including the WAL outage/restart test |
| `go vet -p 2 ./internal/aether/supervisor ./internal/aether/transport ./internal/aether/telegraf` | PASS |
| `go test -p 2 -tags 'custom inputs.file outputs.file parsers.influx serializers.influx' -count=1 ./cmd/aether-agent` | PASS; command package |
| Restricted-plugin `go build` plus `aether-agent-stage4 collectors list` | PASS; registry reports outputs `aether` and `file`, input `file`; this does not verify the full plugin registry |
| Combined CLI/supervisor/transport/runtime test attempt | FAILED as a whole: loopback binding was blocked in sandbox and all-plugin CLI compilation exhausted `/tmp`; the isolated loopback-enabled transport rerun passed. CLI package was not re-run. |
| Initial loopback-enabled transport attempt | FAILED after60s because the timeout fixture waited only for `Request.Context`, which the server did not observe while the handler performed no I/O. The fixture now exits after a bounded1.5s; the final transport suite passes. |
| Targeted parent backend ingress/configuration tests | FAILED before test execution; package compilation stops on eight undefined `ctx` references in the existing `backend/internal/platform/service_slos.go` (lines 567, 570, 590, 593, 609, 612, 618, 622). No parent source was modified. |

The Aether output's per-process attempts, failure counts, status and backoff
remain in memory. Only the last confirmed export time is retained in lifecycle
health. The new WAL test uses an isolated local TLS contract fixture and two
runtime lifecycles in one test process; it proves Telegraf WAL close/reopen and
replay, not an OS process restart or actual NOC implementation. No
operator-exported production configuration, real NOC/VictoriaMetrics path, mTLS
enrollment, full-disk or ambiguous server-commit/client-timeout replay was
exercised. The next Stage4 acceptance is a disposable actual-backend contract
run and process-level WAL outage/restart under the existing host/disk guard;
Stage5 discovery remains after that gate.
