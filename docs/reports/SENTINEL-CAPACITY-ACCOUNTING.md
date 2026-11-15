# Native metric admission-refusal accounting

15 November 2026. **Durable metric refusal lower bounds and explicit recovery
gaps now pass bounded installed pressure/replay acceptance.** The complete
Linux release remains unqualified. [ADR-023](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md)
and [plan](../plans/SENTINEL-CAPACITY-ACCOUNTING.md) define this increment.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for final installed004,
component004, platform004, kernel004 and auxiliary002 scopes. Qualification:
`PILOT_VALIDATED` only for the declared metrics/private-tmpfs/mTLS/PostgreSQL30/
VictoriaMetrics path. Blocker: `NONE`. No database migration, production change,
new ingestion endpoint, broker, collector or storage service.

The separately retained [accounting recovery follow-up](SENTINEL-CAPACITY-RECOVERY.md)
pins one-slot corruption/restart acceptance with preserved positive refusal counts,
resumed authenticated SQL contact and new sample receipts. Its final archives and
prototype history have independent identities; this report retains its own scope.

## Behavior and integration

The existing private metric outbox preallocates two authenticated 2 KiB slots in
`instance.lock` before enabling admission. A domain-separated HMAC binds its
existing spool key, agent and producer. Private ownership, no-follow access,
single-link validation and the existing exclusive writer lock apply. Metadata
reserve increases from 8 KiB to 16 KiB; encrypted sample/state formats remain intact.

A valid sample refused by event/byte/free-space admission increments sample and
measurement lower bounds only after the existing slot write and fsync complete.
Invalid/cancelled samples do not count. A repeated valid publication attempt can
count again. Receipt deletion, event/sequence, key, certificate capture history
and exact admitted originals retain their contracts. Counters count admission
refusals, not distinct source losses or observations during collector downtime.

The persisted session marker detects unclean restarts and retains uncertainty.
Graceful close clears only that marker; its write/fsync failure propagates to the
native command. Failed accounting stops the writer and preserves the last valid
metadata/originals; best-effort uncertainty plus the prior active marker retain
the available recovery evidence. In-memory counters never advance for an
unconfirmed accounting write. An old empty lock has an uncertain legacy baseline.

One invalid slot can recover only alongside an authenticated valid slot. Recovery
starts a new explicitly uncertain baseline with surviving lower bounds so a
previously reported higher count does not permanently prevent heartbeats.
The baseline can import earlier refusals; its clock does not delimit source
observations. Neither-valid/malformed metadata stops unchanged for inspection.
Accounting validation now precedes orphan-checkpoint/history recovery. Retained
nonempty accounting without its state/key cannot create replacement state.

The existing mTLS heartbeat carries optional `queue.capacity_accounting` with
canonical uint64 decimal strings, UTC baseline/last-refusal clocks and gap fields.
Backend validation rejects malformed/future/regressing/concealed reports and
requires uncertainty for a changed baseline. It rejects this metrics-only field
on log/typed queue health. Current authority and the existing PostgreSQL contact,
version and audit transaction persist the report. The operator console validates
the same bounds, preserves values beyond 2^53 and displays minimum counts,
accounting gaps or unavailable reporting beside accepted receipts.

Contracts used: `POST /api/v1/sentinel/{ws}/agents/{id}/heartbeat`, existing
authorized Sentinel list/detail routes and additive OpenAPI queue/accounting
schemas. Old agents with no prior report remain compatible. Upgrade strict
receivers first; an old binary is not an accounting-preserving rollback.
Preserve `instance.lock`, originals, state and keys together.

## Executed verification

Files created: `backend/internal/sentinel/capacity_accounting.go` and its tests,
`backend/internal/platform/sentinel_capacity_test.go`, ADR-023, this report and
the capacity-accounting plan. Files modified: native outbox/lifecycle/protocol,
existing kernel/enrolled pressure tests, native heartbeat handler, Sentinel
console/evidence validators/tests, OpenAPI generator/helper/contract, existing
pressure runner and task/status/audit/runbook records. Auxiliary snapshots/runners
are retained qualification tooling, not a separate production subsystem.

Final installed004 runs an actual native executable in a retained private
32MiB/512-inode tmpfs, non-root, without capabilities, read-only root, 128 MiB memory
and 64-PID bounds. It uses CA-pinned TLS1.3/mTLS to a real loopback socket with the
production handler embedded in the Go test, disposable PostgreSQL17/schema30
under a non-owner/non-superuser/non-BYPASSRLS runtime, and actual VictoriaMetrics.
Identity/configuration remain in a test-owned bind directory. This is not a
standalone API/proxy or native operating-system package.

| Installed case | Persisted report after restart | Verified recovery |
| --- | --- | --- |
| Byte exhaustion | 29 sample/30,653 measurement refusal lower bounds; one unclean restart; uncertainty true | Original backlog/identity retained, SIGKILL/exit137/reap, actual matching receipts and historical VM query |
| Inode exhaustion | 0 ordinary refusal counts; one unclean restart; uncertainty true | Actual admission write failure/exit1/reap, retained backlog, restart/receipts/query; no invented exact loss count |

Root plus two installed case pass events, zero skips/failures, runner/test exit0,
no timeout, frozen source unchanged and both owned containers absent after
cleanup. Scoped platform vet and native build pass. Exact original/producer/
sequence/timestamp receipts, lost committed response retry and fresh collection
continue to pass. Inspection-copy traversal uses synthetic ACKs only on the
disposable copy; live deletion follows actual server receipts.

Final004 also corrupts exactly one accounting slot only after stopping its own
byte-case daemon. Another actual process reopens the same queue, preserves the
authenticated29/30,653 refusal lower bounds under a new uncertain baseline,
resumes mTLS/PostgreSQL contact and submits fresh samples. The restored active
marker conservatively reports another unclean/uncertain session; it does not
prove a second process crash. Queue/state/identity originals remain unchanged
by that controlled accounting fault.

The byte-case outage lasted 32,072 ms with five submissions/885,795 payload bytes;
the inode-case lasted 3,537 ms with two submissions/354,308 payload bytes. These
small workload observations are not fleet throughput, exact source loss or
four-hour offline qualification. Central receipt and VM visibility are separate
assertions; float64 projections remain distinct from exact retained originals.

Component003 passes 332 library race test/subtest events, scoped vet and native
build. Two excluded skips are explicit: `TestNativeQueueStoragePressure` passes
independently in kernel004; `TestSoftwareInventoryActualHostComparison` requires
its separately qualified actual dpkg comparison. Kernel003 passes all six
metric/log/software byte/inode cases, including persisted metric refusal/gap
checks through real ENOSPC/SIGKILL/reaped restart, zero skips and owned cleanup.

Platform003 passes three scoped actual-client/TLS/domain-fixture race tests,
vet and native/API builds, zero skips. Capacity tests verify persisted reports,
invalid/regressing/future/concealed reports, sticky gaps and disclosed recovered
baselines. Domain fixtures are not PostgreSQL qualification; installed004 supplies
its independent actual SQL path. Library tests cover clean/unclean restart,
corrupt-slot fallback, missing state/orphan inspection preservation, MAC binding,
overflow, concurrent refusals, cancellation and failed write/fsync/close.

Auxiliary002 passes eight actual TSX/React component tests, frontend typing/build,
23 Python API contract tests, two evidence-parser tests and unchanged frozen
API regeneration, all exit0/zero skips. Node24.16.0 and existing installed
dependencies are identified by version/lock/source records; no browser or full
current-tree qualification is claimed. Frontend build retains its bundle-size
advisory; no capacity or network-performance acceptance follows from a build.

## Failures, corrections and source boundaries

The isolated startup baseline uses archived component002 outbox code with the
new corruption tests: orphan-checkpoint and missing-state tests fail, including
root failure, Go exit1. This reproduces mutation during failed inspection.
Final003 validates accounting first and refuses retained metadata without state;
the corrected tests pass without deleting or bypassing corrupted evidence.

Initial Node invocation exited127 because the inherited PATH lacked documented
Node24. It was corrected using the existing installation. Auxiliary001's
component/type/build/API/parser commands pass, but its runner exits1 because
regeneration adds concurrent operator closure schemas absent from its input API.
That failed result/archive remains retained. Current helpers/API were aligned;
auxiliary002 freezes them and regeneration preserves its exact bytes. Its
explicit TAP output also fixes count extraction from Node's alternate renderer.
No operator feature inherits this increment's installed qualification.

Earlier component/platform/kernel/installed001/002/003 captures remain independently
retained. Final003 supersedes them only within its declared final source scope.
Each backend snapshot pins 807 files; auxiliary002 pins 197 files. Later concurrent
source changes inherit no qualification. The handoff check records drift and
owned file identities separately from archived execution.

The initial handoff check failed after concurrent accounting/recovery source
changes. Its [failed record](../../artifacts/verification/sentinel-capacity-doc-check-001.json)
remains retained. Final004 qualifies preserved surviving lower bounds and the
strengthened actual-process slot-recovery case. Earlier003's successful snapshot
reset recovery-baseline counters; it is not final qualification of preservation.
The final aggregate pins155 companions, including the earlier aggregate and
failed handoff. Independently generated recovery/other-module artifacts are
preserved and do not inherit this increment's execution claims.

## Remaining gates and next action

These are metric refusal lower bounds with honest gaps. Checkpointed log/typed
backpressure, unread rotation/retention loss and collector downtime require their
own accounting contracts; do not interpret a blocked log read as a dropped event.
Tmpfs and injected IO faults do not prove ext4/xfs/COW/EDQUOT, fsync/media/power
durability, arbitrary host/key loss or coordinated store restoration. Full-suite
regression, supported Linux packaging, signed update/rollback, standalone
API/proxy, long/fleet replay fairness and CPU/RSS remain independent gates.

Next: a bounded extended offline replay exercise with actual stores, concurrent
fresh observations and measured queue/drain/resource bounds; extend log/typed
accounting through their checkpoint contracts. Full Linux/platform remains
`IN_PROGRESS` / `UNQUALIFIED`. [Runbook](../sentinel/STORAGE-PRESSURE.md).

## Integrity pins

The aggregate pins all companion results, logs, source manifests/archives,
auxiliary runners and failed history. Gitignored artifacts must accompany the
handoff; hashes establish integrity against trusted pins, not organizational
signing, evidence custody or production approval.

[Handoff verification](../../artifacts/verification/sentinel-capacity-doc-check-002.json)
records scoped links/anchors, direct and companion hashes, archived input
identities, owned source/formatting and concurrent drift. It does not extend
application qualification beyond the declared frozen runs.

| Artifact | SHA-256 |
| --- | --- |
| [sentinel-capacity-final-002.json](../../artifacts/verification/sentinel-capacity-final-002.json) | `184addfe889858c086002ca19e3dce4762c12f58548425907684c4afe0285d72` |
| [sentinel-capacity-installed-004.json](../../artifacts/verification/sentinel-capacity-installed-004.json) | `f588de71afdabaa87914d0e24d502e5183225043b36deeb453fb90b2fb1edee3` |
| [sentinel-capacity-installed-004-source.json](../../artifacts/verification/sentinel-capacity-installed-004-source.json) | `cc37161a81bfce36128db107504f14433efa4b361b197d61d23a7b1626c41d17` |
| [sentinel-capacity-installed-004-source.tar.gz](../../artifacts/verification/sentinel-capacity-installed-004-source.tar.gz) | `83f4ea9ba59a3733365b45fb7a16a33d51d61f10307248f58b50a5d43de85f4f` |
| [sentinel-capacity-installed-004-installed.log](../../artifacts/verification/sentinel-capacity-installed-004-installed.log) | `95391a0afc5e299ee06369fab1630b12c8b610e6079fe8d6de225c6a878daea7` |
| [sentinel-capacity-components-004.json](../../artifacts/verification/sentinel-capacity-components-004.json) | `bd6640f003233e7d3bf195607a80edf228c195b480fbf25dee9ab3e800579a2e` |
| [sentinel-capacity-components-004-source.tar.gz](../../artifacts/verification/sentinel-capacity-components-004-source.tar.gz) | `44b1532d21c01a09e76a778bcc8c695602c3738da60c5bc9cd2b3e188e88987c` |
| [sentinel-capacity-components-004-race.log](../../artifacts/verification/sentinel-capacity-components-004-race.log) | `c4e8699ddfdfd883ecd6eeda3008eacbe8e3cdafb35211717494a8e17910eb8f` |
| [sentinel-capacity-platform-004.json](../../artifacts/verification/sentinel-capacity-platform-004.json) | `6f7f2e2fcac6f4f94e3fc358e9b44251537f64a22fcbe879db2acfd8e8469d98` |
| [sentinel-capacity-platform-004-source.tar.gz](../../artifacts/verification/sentinel-capacity-platform-004-source.tar.gz) | `eb2c4ae4b58f8bd60faa77a4282cf688d3d84d29821b300af6aed1f3610ccd05` |
| [sentinel-capacity-platform-004-race.log](../../artifacts/verification/sentinel-capacity-platform-004-race.log) | `6108e49c798b2c95049db3989be1d937a94320a29243d1ff01155e7299e27996` |
| [sentinel-capacity-kernel-004.json](../../artifacts/verification/sentinel-capacity-kernel-004.json) | `13bd31ecc7498d4ce4386472decd56c9f8642d4eb9cee1f0355109dc9d2cdd02` |
| [sentinel-capacity-kernel-004-source.tar.gz](../../artifacts/verification/sentinel-capacity-kernel-004-source.tar.gz) | `50b9d8a3f6bd8b345ea9fbaa02a25ae32acba6c20f5626c3e82a269df5754193` |
| [sentinel-capacity-kernel-004-kernel.log](../../artifacts/verification/sentinel-capacity-kernel-004-kernel.log) | `865bcf4d866f35e14c038ab3dd1e74cc86b0775dbc0e1c481e8f60a981e51a3a` |
| [sentinel-capacity-auxiliary-002.json](../../artifacts/verification/sentinel-capacity-auxiliary-002.json) | `f3462ab9e08678973307bc5bd26320a0f788d321e8a60e4dd3cda28eef3ff2a4` |
| [sentinel-capacity-auxiliary-002-source.tar.gz](../../artifacts/verification/sentinel-capacity-auxiliary-002-source.tar.gz) | `c248dc6bdcee99975d4ff29b1cf3bbecef101242ff73512a236ca87121afa3e9` |
| [sentinel-capacity-auxiliary-002-command-2.log](../../artifacts/verification/sentinel-capacity-auxiliary-002-command-2.log) | `abd2bcd0930884aaa22a5453ef37eee4ae011953fa5a2c4b3481461d11700c15` |
| [sentinel-capacity-auxiliary-002-command-4.log](../../artifacts/verification/sentinel-capacity-auxiliary-002-command-4.log) | `f6cd1c462d40797928e1fd2bfc0cf627a6040f4e6f4a234a6ec28a1f91f7a412` |
| [sentinel-capacity-auxiliary-runner-002.py](../../artifacts/verification/sentinel-capacity-auxiliary-runner-002.py) | `cf2a2cc13ca9b82dc6c86bcbf21214c509a0492fec68687b2f93436447a390b6` |
| [sentinel-capacity-startup-baseline-001.json](../../artifacts/verification/sentinel-capacity-startup-baseline-001.json) | `2224eefc20f9327680eae42cd5a35f96f3bad44cec4ec23e6464061a089a105d` |
| [sentinel-capacity-startup-baseline-001-source.tar.gz](../../artifacts/verification/sentinel-capacity-startup-baseline-001-source.tar.gz) | `ef511ddc53bef7faaf78cd331397194b01a4ae34e77a8f16b97c7adeaad468c5` |
| [sentinel-capacity-startup-baseline-001.log](../../artifacts/verification/sentinel-capacity-startup-baseline-001.log) | `a3eeecfb152abe617801a093a81eea725c26193c9f19d9c7358aca56d68d6374` |
| [sentinel-capacity-auxiliary-001.json](../../artifacts/verification/sentinel-capacity-auxiliary-001.json) | `1239269fab21cfce641096d829c77279e5fda55eb79e4c9867960b138886ae0c` |
| [sentinel-capacity-auxiliary-001-source.tar.gz](../../artifacts/verification/sentinel-capacity-auxiliary-001-source.tar.gz) | `bdfffcc2e916e98a228cbc5e3acdf639a01c8af3056788315aa7f0abf2db72cb` |
