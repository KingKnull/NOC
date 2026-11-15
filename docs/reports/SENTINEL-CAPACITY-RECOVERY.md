# Native metric accounting inspection and recovery

15 November 2026. **Accounting corruption now preserves retained spool evidence,
and one-slot recovery can resume authenticated contact while preserving the
surviving refusal lower bounds.** This is the bounded
`SEN-STORAGE-003-RECOVERY` follow-up to the
[original capacity increment](SENTINEL-CAPACITY-ACCOUNTING.md), under
[ADR-023](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md).

Implementation `IMPLEMENTED`; verification `PASSED` for the final archived
native, kernel, platform and installed scopes below; qualification
`PILOT_VALIDATED` for this private-tmpfs/native/mTLS/PostgreSQL30 recovery path;
blocker `NONE`. No database migration, API-format change, new dependency or
production operation. Full ENG-002/Linux/platform remains `IN_PROGRESS` /
`UNQUALIFIED`.

## Corrected behavior

The native outbox authenticates capacity metadata before orphan-checkpoint
recovery or certificate-history adoption can rewrite retained spool state.
Nonempty accounting without `state.json` and its key is refused before creating
replacement state. Tests compare every retained file before and after failed
inspection, including an orphan sample checkpoint and missing state. Both-invalid
slots stop for inspection without repairing or deleting evidence.

An authenticated surviving slot cannot prove that the latest centrally reported
counts survived. Recovery keeps its sample/measurement lower bounds, last-refusal
time and restart history, starts a new UTC reporting baseline, and retains sticky
uncertainty. The receiver admits this disclosed baseline while retaining its
same-baseline counter/gap regression fences. Adjacent authenticated slots can
straddle the recovery transition and remain readable through another crash or
clean restart. Restoring two older valid slots does not bypass central regression
validation.

Counters measure admission-refusal lower bounds. They do not measure total loss,
distinct source observations or downtime. The new baseline identifies accounting
recovery and can import earlier refusals; its clock is not a source-event window.
Encrypted samples, producer/sequence, keys, captured certificate provenance,
receipt deletion and current-authority contact transactions retain their contracts.

Changed source: `backend/internal/sentinel/outbox.go`, `capacity_accounting.go`
and `capacity_accounting_test.go`; `backend/internal/platform/sentinel_capacity_test.go`
and `sentinel_pressure_live_test.go`. The existing ADR, plan, runbook and
task/status/build records document this follow-up. Frontend and API schemas were
not changed by the recovery correction.

## Executed acceptance

Final installed run uses an actual separate native daemon in a non-root private
32 MiB/512-inode tmpfs, capability-free/read-only root with 128 MiB and 64-PID
bounds. It connects over CA-pinned TLS1.3/mTLS to the production handler embedded
in a Go test, disposable PostgreSQL17/schema30 using a non-owner/non-superuser/
non-BYPASSRLS runtime, and actual VictoriaMetrics1.154.0. Identity/configuration
use a test-owned bind directory. Go1.26.10 and the runner's exact commands,
binary/image identities and outputs are retained in each result.

| Final run | Actual result and scope |
| --- | --- |
| `installed-final-001` | Two byte/inode ENOSPC cases, three test/subtest pass events, zero skips/failures; byte case additionally corrupts one stopped accounting slot, starts another daemon, verifies recovered SQL contact and new sample receipts |
| `native-final-001` | 332 passing race test/subtest events across Sentinel/logcollector/records/control; two itemized excluded skips; scoped vet/native build pass |
| `platform-final-001` | Three passing actual-client/mTLS/domain-fixture race tests; zero skips; scoped vet/API/native builds pass |
| `kernel-final-001` | Six actual metric/log/software byte/inode ENOSPC cases pass; zero skips; component processes use local synthetic receipts |

The installed byte case preserves three queued originals through SIGKILL/exit137,
reaped writer and restart. Its central report contains 28 sample and 29,596
measurement refusal lower bounds. After latest-slot corruption, the new baseline
preserves those counts and the exact last-refusal time, with uncertainty and two
unclean restarts. Authenticated SQL contact resumes and sample receipts increase.
Both cases independently verify matching retained originals/receipts, lost-reply
retry, historical actual VM visibility and fresh collection.

The inode case exits1 after an ambiguous admission write, preserves three
originals and recovers with zero ordinary refusals plus uncertainty. It does not
exercise slot corruption or claim an exact loss count. Byte/inode outages lasted
31,200/4,007 ms, respectively; these observations do not establish long-outage
drain or fleet/resource capacity. Every final command exits0 with no timeout;
frozen sources are unchanged, child processes reaped and owned containers absent
after cleanup.

Native exclusions: `TestNativeQueueStoragePressure` passes independently in the
kernel run; `TestSoftwareInventoryActualHostComparison` is outside this recovery
scope. Platform fixtures verify recovered heartbeats and clean restart alongside
malformed/future/regressing/concealed-report and authority negatives. They are
separate from installed PostgreSQL evidence. Two existing pressure-evidence
parser tests also pass in the retained `sentinel-capacity-recovery-parser-001.log`.

## History, source identity and limits

The retained `sentinel-capacity-recovery-baseline-001.log` reproduces the old
startup failures: orphan checkpoint rewritten and replacement state created
during rejected inspection. Focused correction logs pass; the final archived
native run supplies their source-bound verification. Standalone preliminary
logs have narrower, unarchived source scope.

Installed prototype001/002 passed their earlier reset-counter recovery behavior.
That reset was superseded by preserving authenticated surviving counts/time.
They remain historical evidence and do not qualify the final semantics. The
original SEN-STORAGE-003 report retains its independent frozen acceptance.
Prior full-backend failures remain failed/incomplete.

Final runs share an 807-entry SHA-256 input manifest, including 379 pre-existing
local build-cache entries. All four retained archives match every manifest entry;
Git base is `d6105ec041c32acf285cc4589c6047c56b4c31ab`, with uncommitted input bound
by hashes rather than that revision alone. At collection, every captured current
input and all five changed source files match. Later concurrent changes inherit
no qualification. The aggregate pins 49 final/prototype/log companions and owned
source identities; the handoff check records final documentation and drift.

After collection, independently active replay work changed `daemon.go`, the
outbox's pending-sample selection and added `metric_delivery.go`. The retained
source-alignment handoff001 fails on the changed outbox file. Inspection against
the installed archive shows the startup/accounting recovery code unchanged, but
the new daemon/delivery tree requires its own verification; it does not inherit
this installed pilot. The later documentation/archive check has a separate scope
and preserves that source-alignment failure.

These labs do not qualify media/power/host/key loss, COW/EDQUOT, coordinated
actual-store restoration, installed log/typed accounting, standalone API/proxy,
supported estate, full regressions, signed packages/update/rollback or extended
offline/fleet fairness/resources. No production-readiness claim follows.

Next executable reliability action: bounded extended offline replay with actual
stores, concurrent fresh observations and measured queue/drain/fairness/resource
bounds, followed by checkpoint-aware log/typed accounting. Preserve the existing
[storage-pressure contract](../sentinel/STORAGE-PRESSURE.md).

## Integrity pins

Gitignored artifacts and archives must accompany the handoff. Hashes establish
integrity against trusted pins; they are not organizational signing or production
approval. [Documentation/archive check](../../artifacts/verification/sentinel-capacity-recovery-doc-check-002.json)
records scoped local links, nine Markdown pins,49 companion hashes and3,228
archived input identities, plus formatting and concurrent drift. The
[source-alignment failure](../../artifacts/verification/sentinel-capacity-recovery-doc-check-001.json)
is retained separately; current replay sources are not qualified by either check.

| Artifact | SHA-256 |
| --- | --- |
| [Aggregate](../../artifacts/verification/sentinel-capacity-recovery-final-001.json) | `d70b015e6697eee33a46452710d33954e2a0d8d23501cb23987148fbe6c51d0e` |
| [Installed result](../../artifacts/verification/sentinel-capacity-recovery-installed-final-001.json) | `18e0d1d10b910159ea22ad6e293e60134af5bf741a3695d26e321b139689165b` |
| [Installed archive](../../artifacts/verification/sentinel-capacity-recovery-installed-final-001-source.tar.gz) | `2ecc8848015a603f35a9ef3801373efce1c64d19c55918f04757d1d26a8ff336` |
| [Native result](../../artifacts/verification/sentinel-capacity-recovery-native-final-001.json) | `cbdeedc4371ca79595b9fb778626b73838bff8f3b667f8575a63783240c8ca01` |
| [Native archive](../../artifacts/verification/sentinel-capacity-recovery-native-final-001-source.tar.gz) | `e007b5f0de73d14f43f79c43410f44dda288ffbf463f5a73bf01c4cc343c82fc` |
| [Platform result](../../artifacts/verification/sentinel-capacity-recovery-platform-final-001.json) | `e509a830b971a4b9ad7ee8840e8870774a9431a5c94d7603aac0e0adea5e2119` |
| [Platform archive](../../artifacts/verification/sentinel-capacity-recovery-platform-final-001-source.tar.gz) | `895a7407aae320d53f5fd7fd2d7e28aede8e05defd416d08bb3d433b67028a62` |
| [Kernel result](../../artifacts/verification/sentinel-capacity-recovery-kernel-final-001.json) | `6eb198241d1cb8eed4f22940dabdbc593e0c8b77355786f0f330eeae63e2918a` |
| [Kernel archive](../../artifacts/verification/sentinel-capacity-recovery-kernel-final-001-source.tar.gz) | `5bd9f80a66550cfe775f97ea62d56c8b3f9185f0e9eb06b637701123969a3d40` |
