# Sentinel signed offline Debian lifecycle — 15 November 2026

SEN-RELEASE-001 implements the existing ADR-029 package lifecycle. Signed
development packages now install, update, explicitly roll back and uninstall in
private disposable dpkg roots. Complete pending operations survive tested failure
boundaries and resume explicitly. Package ownership excludes configuration,
identity/keys, approved cache, originals and queues. The existing live native
agent, its mTLS credentials, approved revision5 and queues were preserved.

Implementation **IMPLEMENTED** for the Linux/Debian lifecycle component;
Verification **PASSED** for the scopes below; Qualification **PILOT_VALIDATED**
only for Debian13/amd64 disposable-root dpkg/native inspection and opaque mutable
byte preservation. Full Sentinel/Linux/platform remain **IN_PROGRESS / PARTIAL /
UNQUALIFIED**. Blocker **NONE** for safe development. No PostgreSQL/native-state
migration, remote updater, new storage or production operation was performed.

## Behavior and recovery

[Decision](../decisions/SENTINEL_SIGNED_RELEASES.md) and
[runbook](../sentinel/RELEASES.md) define publisher/state compatibility and command
prerequisites. The tool reuses existing `nocctl bundle-seal/bundle-verify`, checks
an independently pinned Ed25519 publisher, and inspects exact canonical manifest,
release and Debian control/payload metadata. Only root-owned executable/service
payload members with declared modes are allowed. No scripts, triggers, links,
package relationships or mutable paths are accepted. The binary's actual `version`
output must agree with signed metadata; `inspect-installation` lists validated
state locks without opening credentials/state or contacting the platform.

Pinned bounded ELF commands use a sanitized environment, task scratch and
process-group cancellation/reaping. Directory creation traverses descriptors;
pending/receipt files use complete unnamed publication. Private immutable signed
caches use exclusive directory publication. Existing state locks are held without
writing their contents. Destination paths, installed control files/file lists,
retained publisher/cache identities, current signed bytes and actual dpkg status
are checked. Unexpected state fails preserved. Production-root service/cgroup
checks exist but were not exercised with root or a commissioned system account.

Updates require an increasing installed version and cannot go below the retained
maximum; uninstall retains that maximum. Explicit rollback requires an exactly
retained compatible older release. Pending operations bind the old receipt,
target/publisher/maximum/version and canonical operation UUID. Resume accepts
only absent or exact signed old/new files and compatible database outcomes,
including interrupted receipt/history completion. Unknown data are preserved,
and unrelated package ownership/control scripts are refused.

## Executed verification

Final source006 archives **509 non-cache files**. Native/package payload inputs
were unchanged through the final tooling/test-only hardening. Package builds used
source004; verifier/control-directory validation and the final foreign-signature
test use source006. The source archives retain each intermediate identity, including
the first archive with379 copied cache files. Frozen compilation is independent
of subsequent shared-worktree OIDC/recovery changes; it does not qualify them.

| Executed scope | Actual outcome |
| --- | --- |
| Two development signed versions0.1.0/0.1.1, trusted frozen nocctl/native binaries | Build and standalone verification exit0 for both |
| Final frozen Python/native/dpkg suite | **15 tests pass, zero skips**, exit0,34.730s |
| Install/update/rollback/uninstall/reinstall | Actual non-root dpkg private roots; retained configuration/state modes, inodes and byte hashes match |
| Failure and recovery | Seven owned wrapper SIGKILLs at complete pending, dpkg-return, receipt/history boundaries; initial install/uninstall and partial old/new replacement resume |
| Actual package-manager refusal | Held private dpkg frontend lock produces exit2, pending remains, explicit resume succeeds |
| Negative controls | Tamper/foreign signature/publisher change/extra files/relationships/scripts/incompatible state/malformed metadata/downgrade/unsafe paths/active locks/missing used locks/database drift/cache identity/UUID/unknown bytes denied |
| Current scoped Go races | **570 passing test events**, three packages pass; nine explicit installed/kernel exclusions |
| Scoped Go vet | Exit0 for sentinel library/CLI/bundle |
| Native CLI regressions | Actual configuration-free development version; absent credentials/state and overlapping/unenrolled configuration checks pass without creating state |

Race command:

```bash
GOTOOLCHAIN=local GOMAXPROCS=2 GOCACHE="$PWD/.local/atlas-build/go-cache" \
TMPDIR=/var/tmp/noc-sentinel-finish-20261115 GOTMPDIR=/var/tmp/noc-sentinel-finish-20261115 \
/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go \
  -C backend test -race ./internal/sentinel ./cmd/aether-sentinel ./internal/bundle -count=1 -json
```

The same tool/environment ran `-C backend vet` for those three packages. The
installed suite used `TMPDIR=/var/tmp/noc-sentinel-finish-20261115`,
`SENTINEL_SIGNED_LAB=/var/tmp/noc-sentinel-release-final-20261115` and unittest
discovery under the retained frozen `source/tests/integration`. Builds used
explicit `GOMODCACHE=/home/maverick/go/pkg/mod`, the above GOCACHE and Go1.26.10.
Host Debian13/amd64, Python3.13, dpkg1.22.22. No database/service runner was invoked.

The nine excluded race tests are BootstrapKernelRecovery, CheckpointKernelRecovery,
ApprovedConfigurationKernelPressure, InitialEnrollmentKernelPressure,
LedgerBootstrapKernelRecovery, RenewalPublicationKernelPressure,
ServiceInstalledSystemManagerReadOnly, SoftwareInventoryActualHostComparison and
NativeQueueStoragePressure (each with `Test` prefix). Their explicit prerequisite
messages remain in `native-race.jsonl`; they are not passes or new qualification.

Initial permission/cache refusals, an actual dpkg compressor ENOSPC failure from
its default `/tmp`, and intermediate tool/source/root-directory-mode hardening
are retained. The tool now assigns scratch to child tools; no unrelated cache or
queue was deleted. Failed/partial artifacts are preserved under private lab names.
Earlier full-backend/full-API failures and the separate system-unit missing-binary
diagnostic were not rerun or relabelled here. No frontend or installed API change
is included in this slice.

## Live observation and next work

The read-only final observation retained PID3633204 and executable SHA256
`38d69ef2cbd87bd06b8440e4e967ddc4b0c72a3bfaa0f1108b60c3bcbd05dfcb`.
In59.999779s,740 acknowledgements and736 captures changed queued events by−4.
RSS55,376kB/37 threads were observed; this is a single process measurement, not
capacity qualification. Delivery advances while the queue stays near10000.

Both prior unavailable input labels remain, but they do not establish inaccessible
sources: `daemon.go` maps every collector input error, including `ErrCapacity`,
to `input_unavailable`. The reported ClickHouse file is readable by this user and
its size was625,616,880 bytes. Historical journal access/cursor gap accounting
remains separate from current admission-refusal evidence. Do not erase gaps or
label queue pressure as a proven journal access failure.

Next executable action: distinguish bounded source/read/integrity errors from
admission backpressure through native health, backend/OpenAPI and console contracts,
then measure capture/ACK/drain work and fairness in a disposable real-store lab.
Preserve original durability and the running local scope; no speculative ACK/fsync
relaxation is justified by this observation. Remaining broad collector families,
estate/fleet/long resource runs, commissioned account/system manager/publisher,
SBOM/provenance, arbitrary dpkg/filesystem/power interruption, Windows/macOS and
coordinated actual originals/keys/SQL/VM/VL recovery remain release gates.

Evidence: [aggregate](../../artifacts/verification/sentinel-release-20261115/summary.json),
[final log](../../artifacts/verification/sentinel-release-20261115/lab-final006.log),
[source identities](../../artifacts/verification/sentinel-release-20261115/source-final006-identities.json)
and [live observation](../../artifacts/verification/sentinel-release-20261115/local-final-observation.json).
Signed development bundles/public key are retained; private publishers remain
in private owned labs. Opaque test data existed only in owned disposable case
roots, which were removed
after process completion; no lab native/dpkg/nocctl children remain. Disposable
dpkg evidence does not establish real enrollment/authorization or production
commissioning; those require their independent installed records.
