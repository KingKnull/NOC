# Standalone native metrics/logs store reliability — 2 December 2026

Phase4 continuation after [native-library VM verification](DATABASE_NATIVE_VM.md)
and the [VM response-completion correction](DATABASE_TELEMETRY_RELIABILITY.md).
These are bounded actual-daemon/store laboratories with fixture identities and
an embedded API, not a production deployment or complete coordinated recovery.

| Field | Outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the standalone CPU fixture's authenticated-bootstrap prerequisite; no product code change in this continuation |
| Verification | `PASSED` for two separately executed actual native-process/race scenarios on non-owner PostgreSQL17.12/current047 with authenticated VM1.154.0 and VL1.54.0; full mandate remains `PARTIAL` |
| Qualification | `UNQUALIFIED` for fleet, sustained capacity, arbitrary crash positions/media/host loss, store-process outage, full freshness/backpressure, coordinated047 restore and production |
| Blocker | `NONE` for controlled continuation |
| Migration | None; all001–047 unchanged. No dependency, operating configuration/service/credential, retained queue/checkpoint or lifecycle change |
| Next action | Broaden actual dependency-store outage/timeout/cancellation/authority and backpressure/freshness tests; then reviewed lifecycle/IO/deployment budgets and current047 coordinated SQL/original/key/VM/VL restore/capacity |

## Standalone producer identity

The preserved `aether-sentinel` executable has SHA256
`71b67a947daf6a531e1e46fad9cf8ebe447e1612ef7adde2e9370ad7584cd64c`.
The **current actual Go dependency graph** and hashes match all59 project/module
inputs attested for that binary. No unchanged producer build was repeated. Server
and test code compile from the current sources. This is stronger than checking
only the binary name or assuming that an old binary represents new source.

The actual CPU scenario reads this machine's kernel aggregate/core counters in
new native processes. The log/renewal scenario uses two explicitly created file
events and a deliberately seeded historical metric. Keep those distinct: the
renewal metric is not a measured host observation. All destinations, API/TLS
identities, databases, stores, source files and queues are newly owned lab objects.
No operating collector/store or retained application capture state was operated.

## CPU fixture correction and negative control

Evidence: `artifacts/verification/database-native-standalone-vm-20261202/`.
The first `qualified/` run actually **fails** before its crash assertion: the
old test classifies current `bootstrap-complete-v1.json` as an unknown file.
Its failed source/logs/summary remain. The wrapper additionally reports missing
CPU evidence because the test never reaches its evidence marker. Its post-test
child database/role census is NOT_RUN; the owned test process group is gone,
PostgreSQL stops with exit0, and its entire newly owned directory is removed.

Production `sentinel.Outbox` already recognizes and authenticates this completion
seal through `spoolpublish.VerifyBootstrap`. The only changed file in this scope
is `backend/internal/platform/sentinel_cpu_live_test.go`:

- The fixture recognizes the exact known completion-marker name, retains the
  rejection of every other unknown/nonregular entry, and requires the marker.
- While only its own writer is SIGSTOPped, it verifies the seal with the actual
  production verifier, metric owner binding, private state key and expected lock
  ledger. The key is never printed or included in evidence.
- It deliberately corrupts **only the stopped inspection copy**. The actual
  outbox opener must return queue-integrity failure with the same complete file
  set and byte hashes. It restores that deliberate copy corruption and proceeds
  with the original positive inspection. The live queue bytes remain unchanged.

No permissive unknown-file rule, deletion/repair of unknown files, disabled
authentication, changed crash contract or product-queue change obtains the pass.

### Executed CPU result

`marker-qualified/`: one test and package pass under race, zero skips/failures.
Observed evidence includes:

- Three retained original samples; the first has no invented CPU interval.
- A controlled ingress503 interval and SIGKILL only after an explicitly settled
  publication/checkpoint boundary; one freeze attempt in this run.
- Actual restart, three additional receipts, unchanged identity and producer,
  omitted process-local CPU baseline after restart and exact original/receipt
  hashes. The initial settled crash and restarted graceful exit are observed.
- Two attempts for the sample whose committed reply is lost; no changed retry
  body/provenance or new receipt identity.
- **33 aggregate/core CPU series** queryable in actual authenticated VM, matching
  percentages calculated from their retained raw counter basis within the
  fixture tolerance. This is one measured-host cohort, not capacity or a claim
  about every processor, operating system or deployment.
- Actual mTLS, non-owner/non-superuser SQL, authenticated bootstrap and corrupt
  copy refusal without mutation.

The successful test's child database/role census is0/0. Its entire owned process
group is gone, PostgreSQL stops with exit0 and the owned directory is removed.
The inner VM helper does not expose its shutdown exit status; process-group
absence is the recorded cleanup evidence, not an invented VM exit-code claim.

## Actual file-log, certificate and both-store continuation

Evidence: `artifacts/verification/database-native-stores-20261202/renewal-qualified/`.
The unchanged `TestSentinelRenewalPostgresVictoriaStoresCrashReplay` executes once
on the same751-input source snapshot as the corrected CPU case. One test and
package pass under race, zero skips/failures. This is not a repeated CPU, earlier
adapter, native-library or full-backend stage.

The real daemon retains two controlled file events through ingress503 and two
observed SIGKILL/restarts. One committed log receipt reply is deliberately lost.
Exact encrypted originals and receipt identity survive retry; both events become
queryable through actual VL. Workspace/site denials and exclusion of raw base64/
protected provenance from the index pass. SQL runtime is non-owner/non-superuser
and current047. These are the executed crash positions, not arbitrary power loss.

Actual native `renew` commands encounter two deliberately lost renew/activate
replies and fail cleanly, retaining pending activation. The subsequent daemon
reconciles generation2. The retired transport is denied; old/new certificate
fingerprints differ; producer identity, two log ciphertexts, one pending metric
ciphertext and log key are preserved. Current SQL certificate history and
non-owner immutability fences pass. No operating certificate was renewed.

The historical metric retains its exact canonical original and capture identity
across the certificate change, projects through the actual worker to authenticated
VM and becomes queryable with preserved scope/units and the expected float64
value. In this run, visibility takes **53 attempts/10581ms**, within the existing
45s test budget using the declared historical timestamp and store defaults.
This is a point observation; an import, receipt, raw export and query visibility
are different evidence. It is not a latency SLO, RPO/RTO or freshness guarantee.

The successful renewal case also reports child database/role census0/0, no
remaining owned process group, PostgreSQL shutdown exit0, temporary directory
removal and unchanged source hashes. Inner VM/VL exit codes are not separately
published by the fixture; no such claim is inferred.

## Source binding and remaining work

Both successful current manifests contain the same **751** backend inputs.
Compared with the prior full backend regression, only the previously skipped
`sentinel_live_test.go` authentication/log-label correction and
`sentinel_cpu_live_test.go` bootstrap-fixture correction differ. The other749
inputs and every production input match. The earlier3151-pass/128-skip full suite
remains at its original boundary; it was not repeated or relabelled. Each newly
changed opt-in fixture has separately executed actual race evidence. Archive/
member/source, formatting/diff/link and producer-reuse checks are retained in
`artifacts/verification/database-native-stores-20261202/combined-qualification.json`.

The [plan](../plans/DATABASE-NATIVE-VM-QUALIFICATION.md) and existing task/status/
build records preserve the complete six-phase mandate. Standalone CPU and the
executed log/certificate retry cohorts now have actual-store evidence; exhaustive
dependency failures and freshness/backpressure, category-specific lifecycle and
synchronous IO/deployment budgets, enterprise load and coordinated current047
SQL/original/key/VM/VL restore remain open. Splunk's missing-input migration is a
separate unfinished local-operations task and was not restored by these labs.
