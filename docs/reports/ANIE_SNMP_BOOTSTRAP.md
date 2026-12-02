# ANIE SNMP executable secret-bootstrap correction

Date: 2 December 2026. Task: NET-ANIE-001.
[Credential contract](../decisions/ANIE_SNMP_CREDENTIAL_GRANTS.md),
[earlier increment](ANIE_SNMP_CREDENTIALS.md),
[executed evidence](evidence/anie-snmp-bootstrap-20261202.json).

Implementation: `IMPLEMENTED` for this startup integration correction.
Verification: scoped `PASSED` with the concurrent-source and test prerequisites
below. Qualification: `UNQUALIFIED` for operating binaries/estate, vendor-device
rotation and production. Blocker: `NONE` for continued development.
The full ANIE objective remains `IN_PROGRESS` / `PARTIAL` / `UNQUALIFIED`.

## Reproduced cause and correction

The earlier credential component tests initialized `NewServer` directly. They
did not exercise the executable bootstrap that precedes it. Repository tracing
of `noc-api`, `noc-worker` and `nocctl` found all three call `LoadSecretEnv`.
That older generic loader still included `NOC_SNMP_CREDENTIALS`: it read the file
without the dedicated SNMP bounds/private-file checks, trimmed/limited it to8KiB,
and copied its values into the process environment while leaving the file
variable set. The dedicated provider then saw two sources and rejected startup.
Thus direct provider success did not establish the real bootstrap call chain.

The new regression executes the real bootstrap helper before the provider. Four
cases fail before correction: private valid file, valid envelope above the generic
8KiB limit, public file and missing file. Five failure events include their parent.
The first attempt used trailing padding that the old generic loader trimmed;
the retained follow-up places whitespace inside the JSON envelope and reproduces
the independent generic8KiB refusal. Both attempts remain in evidence.

Remove only SNMP from the generic file-to-environment list. The existing dedicated
provider remains the sole SNMP file owner; it performs bounded no-follow private
loading without creating a second environment source. Other secret configuration
behavior remains unchanged. Unused worker/administration commands no longer read
SNMP material through the generic helper. A consumer acquiring SNMP profiles must
invoke the dedicated provider and retain its exclusive-source/private-file policy.

The regression now verifies bootstrap leaves the direct SNMP environment empty,
then the provider accepts private formatted and12KiB-padded envelopes and rejects
public/missing files. The Linux FIFO case also passes through bootstrap, proving
that generic startup does not block on opening the FIFO before the dedicated
nonblocking regular-file check.

The actual restricted SQL/HTTPS/loopback test now provisions a private regular
file and runs `LoadSecretEnv` before every `NewServer`, including restart rotation.
It retains all prior audit-failure rollback/no-datagram, replay, stale-revision,
fresh approval and current SQL site/workspace denial assertions. This exercises
the executable helper/application sequence; it does not claim a spawned operating
`noc-api` process, a real IdP or a real vendor credential change.

## Executed verification and source scope

Go1.26.10 linux/amd64, UID1000, PostgreSQL17.12 owned disposable cluster.
All commands below use the actual concurrent worktree, **no overlay**.
Counts are test/subtest events, not independent test scenarios.

| Scope | Actual result |
| --- | --- |
| Initial bootstrap regression before product change | Exit1; four root cases/five fail events; no passes/skips. |
| Revised in-envelope-size baseline before product change | Exit1; five fail events including independent generic8KiB rejection. |
| `go test -race ./internal/platform -run '^TestSNMP' -count=1 -timeout 2m -json` | Exit0;70 pass/2 named skip events,0 failures. |
| Explicit opt-in `TestSNMPCredentialLiveAuditRollbackRotationAndIsolation`, race/private-file startup | Exit0;1 actual SQL/HTTPS/scripted UDP case passed,0 failures/skips. |
| `go vet ./internal/platform ./cmd/...` | Exit0. |
| `go build ./cmd/...` | Exit0; API/worker/administration entrypoints compile. |
| `go test ./... -count=1 -timeout 5m -json` | Exit0;3274 pass/135 named skip events,0 failures. |

The race defaults skip actual foreign-owner chown (requires root) and the separate
explicit SQL opt-in; the latter was executed independently, not silently counted
as a default pass. The full backend's other installed/recovery prerequisites stay
skipped. No frontend stage repeated for this backend/bootstrap-only code change.

All owned SNMP/bootstrap source inputs remained unchanged through checks. The
broader774-file start snapshot later differs in five unrelated concurrent metric/
report files, listed with before/after hashes in evidence. Therefore the direct
full suite proves its compile/run snapshot and does not certify every subsequent
concurrent edit or a completely frozen final backend. These files were preserved;
no unrelated stage was repeated to chase them. Existing source/test additions
explain the full-worktree event count; no comparative coverage expansion is claimed.

The owned cluster is stopped with no postmaster PID; zero helper test databases/
runtime roles remain. Its private data directory/logs and adverse attempts are
retained. No migration, schema change, dependency, production/operating service,
device credential, firewall or installed application process was changed.

## Foundation contracts and next work

The new [engine architecture](../architecture/NETWORK_INTELLIGENCE_ENGINE.md)
and [topology/identity model](../architecture/NETWORK_TOPOLOGY_MODEL.md) document
current owners and accepted stable asset/interface/evidence semantics. Proposed
FK/alias/canonical connection extensions remain explicitly unimplemented.
[ADR-062](../decisions/ANIE_DURABLE_DISCOVERY.md) defines real queued/cancelled/
interrupted states, owner/generation/workspace pins, finite attempts/reclaim,
transactional audit/admission, restart/cancel/progress/shutdown and recovery
requirements. It is accepted design, **not an implemented worker**; schema47
and current inline runs are still authoritative.

Next implement that durable run migration/readiness/recovery/worker/API contract
against existing run tables, preserving legacy inline/history and credential
fences. Inspect the current ledger before choosing the next migration number.
Then complete retention/schedules/large approved scopes and system/interface
acquisition, stable identity bindings and every later phase of the
[unchanged full objective](../plans/NETWORK-INTELLIGENCE-ENGINE.md).
