# Enrolled native metric storage pressure and replay

15 November2026. **Two bounded enrolled pressure/replay cases pass with actual
native processes, kernel ENOSPC, mTLS, PostgreSQL30 and VictoriaMetrics.**
The full Linux release remains unqualified. This continues
[SEN-STORAGE-001](SENTINEL-NATIVE-STORAGE-PRESSURE.md) under
[the enrolled pressure plan](../plans/SENTINEL-ENROLLED-STORAGE-PRESSURE.md).

Implementation: `IMPLEMENTED` for this installed acceptance harness and reliable
evidence parsing. Verification: `PASSED` for final installed004, component004,
kernel004 and two parser regressions. Qualification: `PILOT_VALIDATED` for the
declared metrics-only installed component path. Blocker: `NONE` for safe
continuation. No new product API, collector, queue format, database migration,
identity scheme, storage backend or production change was introduced.

## Actual path and boundaries

The existing approved enrollment/configuration APIs issue the endpoint identity
through the real native enrollment library. The frozen native executable runs
in a separate Docker process as the non-root test owner, without capabilities,
with a read-only root filesystem,128MiB memory limit and64-PID bound. Its queue
uses a retained private32MiB/512-inode tmpfs; identity/configuration and small
inspection copies use a test-owned bind directory. The container uses host
networking to reach only the explicitly configured CA-pinned loopback API.
This does not establish general container network isolation or an OS package.

The receiving API/domain runs behind a real TLS1.3/mTLS socket inside the Go
test process. PostgreSQL17 uses a newly created current-schema30 database and
runtime role proven non-owner, non-superuser and non-BYPASSRLS. Operators are
separate approved fixture identities. Each case starts its own actual
VictoriaMetrics1.154.0 process, with private storage and authenticated loopback
requests. There is no production database, standalone API or reverse proxy.

Only sample delivery receives a controlled503 outage. Authentication,
configuration and heartbeat use the real handler. Both final cases retain
spare event/queue-byte capacity:100 events/8MiB configured, three admitted
samples. The test briefly SIGSTOPs only its own writer at a settled checkpoint,
fills the private tmpfs, then SIGCONT resumes ordinary admission. This barrier
tests admission after established pressure; it does not test a raced write or
crash during publication. The helper validates non-root UID and exact tmpfs
mount type/size/inode bounds before filling anything.

| Final case | Kernel resource | Observed result | Recovery |
| --- | --- | --- | --- |
| Bytes | `Bavail=0`, free inodes remain | Writer keeps running; authenticated heartbeat reports capacity with three retained samples and spare event capacity | SIGKILL/exit137 and reap; same tmpfs reopens and replays exact backlog |
| Inodes | `Ffree=0`,8035 free blocks remain | Actual staging creation fails; native integrity failure stops writer with exit1 | Reaped failed process; headroom restored and same tmpfs reopens/replays exact backlog |

Restore deletes only helper-created pressure files. All live ciphertext/state
hashes remain unchanged until restart; the identity file hash stays unchanged
through both process runs. Stable event/producer/sequence, exact canonical bytes
and original nanosecond observation time match PostgreSQL receipts and protected
central originals. The first committed response is deliberately malformed;
retry preserves its receipt UUID and original received time. Live queue deletion
follows actual matching server receipts, then fresh collection commits a higher
sequence. A graceful stop exits0 and reaps each restarted native process.

Docker's archive API did not expose tmpfs files in the first attempt. The stopped
container now copies only its queue through the test-owned bind directory.
Synthetic matching acknowledgments walk that inspection copy through the
existing queue API; they never remove live originals or substitute for actual
server acceptance. No raw key/ciphertext is emitted in evidence.

After endpoint delivery, the existing projection worker processes retained
originals into the actual metric store. A scoped uncached historical query for
the collector's real `memory.total` / `sentinel_memory_total` series verifies
tenant, agent, producer, unit, kind and projected numeric value. Receipt
acceptance does not itself assert projection. VictoriaMetrics remains a float64
projection; exact string-valued originals are independently preserved.

## Executed results and failure history

Final installed004: root plus two case pass events, zero failures/skips,
Go/Docker-process/runner exit0, no timeout, source unchanged during the run and
confirmed absence of both owned containers after cleanup. Scoped platform vet
and actual native build exit0. PostgreSQL helpers remove their own databases and
roles; VM and native children are stopped/reaped. Shared lab services and
concurrent work are preserved. The snapshot manifest/archive pins797 files,
including the exact runner; external VM/image/native binary identities are
recorded separately.

Measured byte-case outage:32,865ms, five sample requests and885,680 payload
bytes. Inode-case outage:3,619ms, two requests and354,274 payload bytes. These
counts cover failed submissions until first successful replay; they are not
wire overhead, throughput benchmarks, rejected-observation counts or a loss
ledger. Both cases assert a bounded two-to-eight offline attempt budget. Query
visibility uses normal store settings and a bounded45-second wait.

The extended runner's kernel004 passes all six earlier metric/log/software ×
byte/inode cases, zero skips. Component004 passes318 race test/subtest events
across sentinel/logcollector/sentinelrecords/sentinelcontrol, with scoped vet
and native build exit0. Two skips are explicit: the tmpfs test passes separately
without race; actual dpkg-query comparison is outside this increment. These
component captures precede the final installed-only test/parser refinements;
their source archives retain their independent scope.

Parser verification passes two tests, zero skips. It reconstructs long,
interleaved Go `Output` chunks per test and bounds complete evidence lines. It
rejects malformed/truncated/duplicate records, skipped required cases and a
nonzero runner/test exit. The corrected parser also reads both complete records
from retained003's actual Go output; that does not retroactively qualify003.

| Retained failure | Cause and disposition |
| --- | --- |
| Initial component preflight | A shared scratch path no longer existed; no tests ran. Runner now owns per-snapshot scratch. |
| Installed001 | Both cases reached native pressure behavior, then Docker copy API omitted tmpfs. Overall exit1; inspection method corrected. |
| Installed002 | Replay checks succeeded, but the query check used a fixture metric name absent from real observations. Overall exit1; actual collector name used. |
| Installed003 | Go cases passed, but the runner crashed parsing split output. Runner exit1; original result remains incomplete/running and a failure supplement records the error/cleanup. It is not passing qualification. |

The final installed test SHA256 is
`e7d0aa03977d9b67344f042e94e0ecea715af91b537e6207438b152a4952e3bb`;
runner SHA256 is
`43ec62bf0e3aaba593beada5285a526168e201a75a6d520981fa0b722a3243fd`.
The previously qualified private writer remains
`0736bf4d12b606e554795f0e384ec535a601c24e4ede045020e7b809c29e2c3e`.
Subsequent shared-tree changes do not inherit these frozen results. At handoff,
`backend/internal/platform/sentinel_runtime.go` and
`backend/internal/platform/sentinel_software.go` differ from the final installed
archive; these concurrent changes are recorded separately. The installed test,
runner, private writer and parser regression retain their tested identities.

## Remaining release gates

This is a short three-sample metrics backlog. It does not qualify a four-hour
outage, large/fleet reconnect storm, live/historical fairness, sustained CPU/RSS,
installed log/typed pressure, signed packages/updates/rollback, standalone
API/proxy, EDQUOT/ext4/xfs/fsync faults, crash during publication, power/host/key
loss or coordinated multi-store restoration. tmpfs fsync does not prove media
durability. Only admitted data is proven retained; new observations blocked at
capacity are not covered by an implemented durable rejected/loss ledger.

Next executable reliability action: define and implement durable
capacity/rejection accounting with explicit disk-full failure semantics, then
qualify extended log/typed/long/fleet replay and resource/fairness gates. The
[runbook](../sentinel/STORAGE-PRESSURE.md) retains commands and safe boundaries.
Overall Linux/platform remains `IN_PROGRESS` / `UNQUALIFIED`.

## Integrity pins

The aggregate pins companion logs, manifests/archives, parser evidence and failed
attempts. Retain/distribute these gitignored local artifacts with their Markdown
pins; hashes verify a trusted copy and do not provide organizational signing or
custody. No full current-tree, frontend or production suite is claimed.

[The retained handoff check](../../artifacts/verification/sentinel-pressure-enrolled-doc-check-002.json)
records local links, direct/aggregate hashes, archived file identities, owned
source/formatting checks and concurrent drift separately from executed tests.
The [initial handoff check](../../artifacts/verification/sentinel-pressure-enrolled-doc-check-001.json)
failed because it inspected unrelated pre-existing trailing whitespace in
`task.md:276`. The final check limits documentation whitespace inspection to the
affected sections and checks the affected diff; unrelated work was preserved.

| Artifact | SHA-256 |
| --- | --- |
| [Final aggregate / 47 companion pins](../../artifacts/verification/sentinel-pressure-enrolled-final-001.json) | `59f0eafede79438c75a5839eda091e58288d42ea7cb5af845f1a36ead026d2ba` |
| [Final installed result](../../artifacts/verification/sentinel-pressure-installed-004.json) | `00f74e62c98221642e117df8a14655cb7ca031ca2d91c5a996755431b3480830` |
| [Final installed source manifest](../../artifacts/verification/sentinel-pressure-installed-004-source.json) | `52cd2ab5ce48cebe800ecb00b13b2f4d174f311054ae7a1307a47257c3550288` |
| [Final installed source archive](../../artifacts/verification/sentinel-pressure-installed-004-source.tar.gz) | `082ddb7e40f43ee6a24498b97436f64a84e7507522b3868bc99ab552da46d213` |
| [Final installed Go trace](../../artifacts/verification/sentinel-pressure-installed-004-installed.log) | `eee70d1dc17f910f5e4bd23f15367bcdecccac59f0923b8ab37840f753683b97` |
| [Scoped race/vet/build result](../../artifacts/verification/sentinel-pressure-components-004.json) | `8977c315ab082eb6d5b697358d4d75a8d6dddef301fb389d376f47bfe1990f4d` |
| [Scoped component source archive](../../artifacts/verification/sentinel-pressure-components-004-source.tar.gz) | `94b640c76ec9d72a1cef863e4d0c8b1f54d8bce8dd4f0464da68a319e7f3305f` |
| [Six kernel-case result](../../artifacts/verification/sentinel-pressure-kernel-004.json) | `6b90dfd51044a6e94ec95107703d6ce6e336205979fc5c1c2bc060cc9fa86f0e` |
| [Kernel source archive](../../artifacts/verification/sentinel-pressure-kernel-004-source.tar.gz) | `4066e5c03608b05fcbaff12462835b4c40e4c3ab51f76e211491b41df4714748` |
| [Parser verification](../../artifacts/verification/sentinel-pressure-evidence-tests-001.json) | `25e3505034996c763bca260f6c50123f9c0747b9265f743665b4eb48011a5a7e` |
| [Parser verification log](../../artifacts/verification/sentinel-pressure-evidence-tests-001.log) | `254e90bbc1043b840d6b8b9f35cffbe2f438b1e1348f8821f74f0d41a1019f8d` |
| [Failed installed001](../../artifacts/verification/sentinel-pressure-installed-001.json) | `837f7efe103bc2750c93f35c75a2b1aadeef254978a6cee94039ffeb0a792d08` |
| [Failed installed002](../../artifacts/verification/sentinel-pressure-installed-002.json) | `f37fd4e9176d5c4030dc822e009ea81b020ca2ae067f11e17782d9570482ae6e` |
| [Incomplete installed003](../../artifacts/verification/sentinel-pressure-installed-003.json) | `9ea0b270e3e914415b24aa15bc6df22861a86a87d293f2c1c4e915cbbe4b2244` |
| [Installed003 runner-failure supplement](../../artifacts/verification/sentinel-pressure-installed-003-runner-failure.json) | `0c902047fd941a62af8cb345234667daf8b522f5f74e601a13b5508ab4c79b54` |
| [Initial preflight failure](../../artifacts/verification/sentinel-pressure-preflight-001.json) | `49c8259f1f5cf514777927e0192032394e85dbee0ba8feb9ff1534ee902dd519` |
