# Native queue storage-pressure and restart evidence

15 November2026. **The known prepublication staging bug is fixed. Six actual
kernel/process queue cases pass; the full Linux release remains unqualified.**
This continues [the native recovery pilot](SENTINEL-LOST-ISSUANCE-RECOVERY.md)
under [ADR-021](../decisions/SENTINEL_FAILED_PUBLICATION.md) and the
[storage-pressure plan](../plans/SENTINEL-NATIVE-STORAGE-PRESSURE.md).

The former native atomic writer returned from write/fsync/close failure before
link/rename without removing its exclusively created temporary file. Startup
rejects unexpected staging even when all admitted data is intact and storage
headroom has returned. The controlled baseline replaces only `private_io.go` in
copied sources with its Git HEAD version. Under actual byte ENOSPC it fails the
metric and software cases because the unpublished staging remains. Four other
baseline cases pass; overall exit1 is retained as a successful reproduction of
the defect, never relabeled a passing suite.

The fix removes only the exact current-writer unpublished staging before any
publication attempt, syncs its directory and joins the original/close/cleanup
errors. The caller still fails closed. Admitted ciphertext, state/checkpoints,
keys and producer identities are unchanged. Link/rename failures, published
originals and unknown historical staging remain preserved. No queue format,
database migration, new API/store, identity change or production operation was
introduced. The existing log publisher is reused without modification.

## Executed kernel/process scope

Linux7.1.13+deb13-amd64, Docker29.9.3, Go1.26.10. A static test executable runs
as UID65534 in a network-disabled container with read-only root filesystem,
no capabilities, no-new-privileges,64-PID and256MiB memory limits. All test
writes use a private32MiB/512-inode tmpfs. The test validates its mount identity,
size/type/inode bounds and non-root UID before writing. No host filesystem is
filled. The image ID is retained in the final kernel result.

| Case | Actual failure | Recovery verified |
| --- | --- | --- |
| Metric / bytes | New admission rejects at headroom preflight; actual protected checkpoint writer returns kernel ENOSPC | Own staging removed; admitted sample/state/key/producer retained |
| Metric / inodes | Record staging creation returns kernel ENOSPC despite available blocks | Admission fails closed; original/checkpoint retained |
| Logs / bytes | New admission rejects; actual ACK checkpoint publication returns kernel ENOSPC | Original, key and source checkpoint retained |
| Logs / inodes | Event staging creation returns kernel ENOSPC | Original and checkpoint retained |
| Software / bytes | New admission rejects; actual matching ACK checkpoint publication returns kernel ENOSPC | Failed ACK does not remove original or advance persisted acknowledgment |
| Software / inodes | Typed record staging creation returns kernel ENOSPC | Original/marker/key/producer/checkpoint retained |

For every case the parent genuinely fills blocks (`Bavail=0`, free inodes remain)
or creates zero-byte files until inodes are exhausted (`Ffree=0`, blocks remain).
One previously admitted original survives; one new fixture observation is
rejected. Before/failure/restart hashes of every non-lock queue file and exact
decoded pending bytes are compared. The parent kills the failed writer with
SIGKILL, verifies/reaps its signal exit, removes only its own pressure files,
and starts a distinct process. Restart opens with unchanged identities and
backlog, then local synthetic matching receipt semantics drain the old item and
new admission continues at sequence2 (log offset2). Typed receipt replay is also
idempotent. Hash messages and resource measurements are retained in the trace.

Metric checkpoint failure directly invokes the actual protected queue writer;
it is not an enrolled daemon callback or a raced post-preflight enqueue. Log
input and matching receipts are explicit fixtures. This lab verifies retention
and local queue semantics, not actual host source collection, central receipt
durability, enrollment or VictoriaMetrics/VictoriaLogs visibility.

Final kernel003: **six passing cases, zero skips, test/Docker/runner exit0,
no timeout and confirmed container absence after cleanup**. Each source snapshot
is immutable during its run; each final archive/manifest contains793 files,
including the runner. Kernel001/002 also passed and remain retained.

## Scoped checks, failure history and exclusions

Final native003 runs `go test -race ./internal/sentinel ./internal/logcollector
./internal/sentinelrecords ./internal/sentinelcontrol -count=1 -timeout=3m -json`
on frozen sources. It passes312 test/subtest events: sentinel243,
logcollector17, sentinelrecords47 and sentinelcontrol5. Scoped `go vet` on the
same four libraries and `go build ./cmd/aether-sentinel` both exit0. Every
top-level child is waited/reaped; runner exit0 and no timeout are required.
The publication-conflict regression verifies the pre-existing original and
fully written attempted staging both remain after exclusive publication fails.
Existing queue corruption/unknown-file/receipt tests remain passing.

| Skipped component test | Reason and disposition |
| --- | --- |
| `TestNativeQueueStoragePressure` | Requires isolated tmpfs. It passes separately in kernel003; its ordinary race-suite skip is not a race-enabled kernel qualification. |
| `TestSoftwareInventoryActualHostComparison` | Requires `ATLAS_SOFTWARE_HOST_COMPARE=1` for actual dpkg-query comparison. Not exercised by this storage increment. Prior software inventory evidence has its own scope. |

Native001 passed231 events/two skips with vet/build before concurrent FIM source
arrived. Native002 then failed `TestFileIntegrityConfigScopeHashAndCompatibility`
at `file_integrity_config_test.go:61`: `ManagedYAML` included the endpoint-local
FIM path allowlist. Its owner corrected export to exclude `FileIntegrityPaths`;
native003 passes the regression and broader component checks. Native002 retains
311 passes/one failure/two skips, exit1; no vet/build was claimed for that failed
run. This increment made no FIM implementation edits.

Final tested private writer SHA256:
`0736bf4d12b606e554795f0e384ec535a601c24e4ede045020e7b809c29e2c3e`.
Final test SHA256:
`1954e0b86771abc1143eec8b037132e8a2b8a10ef6d7064eb6b38e8a6e6c0ffd`.
Final runner SHA256:
`545cb6c847217afea82acb2f6e68020ac9ddb502c9f95b867e64c3aa59ad12e7`.
Subsequent shared-tree changes do not inherit this evidence. The final result
records report source drift relative to each frozen capture; current whole-tree
and platform/FIM qualification remain independent.

## Limits and next action

Implementation: `IMPLEMENTED` for the failed-staging fix/runner. Verification:
`PASSED` for the declared frozen component/kernel cases. Qualification:
`PILOT_VALIDATED` for this bounded queue/process behavior; the full platform and
Linux release remain `IN_PROGRESS` / `UNQUALIFIED`. Blocker: `NONE` for further
safe lab work. [Operational boundaries and commands](../sentinel/STORAGE-PRESSURE.md)
preserve unknown evidence and reject unsupported automatic salvage.

These tests kill writers after the failure barrier, not during publication or
before cleanup. A crash before cleanup can still leave unknown staging and
startup must reject it unchanged. tmpfs fsync does not demonstrate durable
media. EDQUOT, ext4/xfs journal faults, injected fsync/close failures, power/host
loss, key loss and coordinated actual endpoint/original/store recovery remain
untested here. No indefinite loss-free collection or durable rejected/loss
ledger is claimed. Full daemon/control-plane pressure/replay, prolonged/fleet
backlogs, live/historical fairness, resources and signed packages/update/rollback
remain release gates. No unrelated frontend, complete backend or production
acceptance suite was run by this increment.

Next executable native reliability action: test the enrolled daemon and actual
ingestion stores under bounded queue pressure and long offline replay, measuring
live/historical fairness and explicit durable rejection/loss reporting.

## Retained integrity pins

The aggregate pins all companion logs, source manifests/archives and failed
attempts. Kernel/native003 include the exact runner in their archives; the
original runner for001 captures is retained separately. Artifacts remain
gitignored local evidence: preserve/distribute the archives and companions with
these Markdown pins. SHA256 verifies a trusted copy; it is not an organizational
signature, retention service or custody claim.

| Artifact | SHA-256 |
| --- | --- |
| [sentinel-pressure-final-001.json](../../artifacts/verification/sentinel-pressure-final-001.json) | `5dea4fed27380cb02b7ec6a1890c8fc351dfaa3107f1885783137ef940c9b027` |
| [sentinel-pressure-baseline-001.json](../../artifacts/verification/sentinel-pressure-baseline-001.json) | `e67b3cc43ed68e357fe16674adcdab0fd2e2963544ea294352a69f4541bef77e` |
| [sentinel-pressure-baseline-001-kernel.log](../../artifacts/verification/sentinel-pressure-baseline-001-kernel.log) | `1bed9aed9b182b2c84a91282f5f4c7463df6720d4bc2fcccf18b6cb22a865523` |
| [sentinel-pressure-kernel-003.json](../../artifacts/verification/sentinel-pressure-kernel-003.json) | `9b74ad65ce8c97ef1b5b9c8b193430c0cbbf28ba3b4485f10a6fc4970e8f779c` |
| [sentinel-pressure-kernel-003-source.json](../../artifacts/verification/sentinel-pressure-kernel-003-source.json) | `85a749d41f927d0630fff71bfbc3ee55b34536b5727155ad7f35214a70c4ad0a` |
| [sentinel-pressure-kernel-003-source.tar.gz](../../artifacts/verification/sentinel-pressure-kernel-003-source.tar.gz) | `bcc64386b6e67b7444b407d37f746d1021fad90717f5a9e3d5baf8e78570860f` |
| [sentinel-pressure-kernel-003-kernel.log](../../artifacts/verification/sentinel-pressure-kernel-003-kernel.log) | `a48022f6264851fdfdb12a410cdc64c8df484b7d99a93b509d11ab4c0a113a33` |
| [sentinel-pressure-native-003.json](../../artifacts/verification/sentinel-pressure-native-003.json) | `b9ca8fd93f0c453bde502d0e1828ea36e9e5fe9a613f5cf2318cd52cdd77807b` |
| [sentinel-pressure-native-003-source.json](../../artifacts/verification/sentinel-pressure-native-003-source.json) | `85a749d41f927d0630fff71bfbc3ee55b34536b5727155ad7f35214a70c4ad0a` |
| [sentinel-pressure-native-003-source.tar.gz](../../artifacts/verification/sentinel-pressure-native-003-source.tar.gz) | `4522ae653f217d14355abcd5c16461d0b50428eaa2f05a36fb448587312c72a7` |
| [sentinel-pressure-native-003-race.log](../../artifacts/verification/sentinel-pressure-native-003-race.log) | `36bbcde883e44fe38ba65bc266eae257d4e46ac3336c457562dae3f71d1a6326` |
| [sentinel-pressure-native-002.json](../../artifacts/verification/sentinel-pressure-native-002.json) | `3d38360cb9fd6c81fb9f926de95da65b521dc302c28bd27e8578c6f81a7b752e` |
| [sentinel-pressure-native-002-race.log](../../artifacts/verification/sentinel-pressure-native-002-race.log) | `e83137d529287cd4d986a24a60188c8adb78475cdddc9d77f9d988a21fa5945b` |
| [sentinel-pressure-runner-001.py](../../artifacts/verification/sentinel-pressure-runner-001.py) | `560bf12b2380bbbfdd3b69a5ee2bc25785050142fa4d939e97af9c383682ea25` |
