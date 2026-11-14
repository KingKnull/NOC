# Atlas Sentinel: WAL candidate recovery evidence

14 November 2026. **The isolated candidate recovers the original durable batch after actual byte and inode exhaustion. It still drops new metric instances during byte pressure. It is unsigned, not installed, and not a production-qualified Sentinel release.**

This follows [the installed Telegraf failure](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md). Preserve that failure: the installed unpatched Telegraf 1.40.3 still failed byte-exhaustion recovery. Passing a different candidate does not retroactively change its result. The requested native AETHER SENTINEL has a separate [implementation gap audit](AETHER_SENTINEL_AUDIT.md).

## Implemented correction

[The isolated replacement](../third_party/telegraf-wal/wal.go) patches the existing `github.com/tidwall/wal` v1.2.1 dependency rather than creating a second ingestion/storage platform. [Provenance and original checksums](../third_party/telegraf-wal/UPSTREAM.json), the upstream license and unchanged upstream regression tests are retained.

Failed or short appends restore the previously valid file length, offset and cached entries. Rollback is synchronized; an unverified rollback fails closed. A fully written record with an uncertain sync remains retained and unacknowledged rather than being erased. Rotation retains the old valid tail when allocating a new file fails, creates the new segment exclusively, and cannot truncate a pre-existing segment. Close still attempts descriptor cleanup after a sync failure.

This is not atomic multi-segment batch append: completed earlier segments can remain when a later segment fails. Nor does it prove power-loss durability, ext4/XFS journal recovery, `EDQUOT` handling or recovery of every record in arbitrary corrupted history.

[The builder](../scripts/build-telegraf-wal-candidate.py) verifies the pinned upstream Telegraf module contents, freezes/archives candidate source, links the replacement into the real collector and records its plugin inventory. It does not install a service or deploy a binary. `backend/go.mod` was unchanged by the WAL work.

## Actual verification results

| Check | Outcome | Limits |
| --- | --- | --- |
| Original upstream plus adversarial WAL tests | 51 passed test events, zero skips, race enabled, exit 0 | Component filesystem fault injection; not a fleet or power-loss qualification |
| WAL static analysis | `go vet ./...`, exit 0 | Source analysis only |
| Candidate build attempt 003 | Exit 0, source unchanged, cleanup complete | Static unsigned collector; no service installation or release signature |
| Telegraf disk-buffer model | 33 passed test events; 18 itemized capacity skips | Seven required top-level tests pass. The model has no maximum capacity, so it cannot qualify a bounded native queue |
| Real byte exhaustion, candidate attempt 003 | Kernel `ENOSPC`, original two-metric batch replayed unchanged; 160 dropped metric instances reported during pressure | Original recovery passes; collection is not loss-free |
| Real inode exhaustion, candidate attempt 003 | Kernel `ENOSPC`, original two-metric batch replayed unchanged; zero reported drops | Declared fixture only |
| Combined filesystem runner | Exit 0: `original_recovery_passed_with_reported_drops`; cleanup complete | Loss-free recovery, whole-queue emptiness, other-history preservation and production readiness remain false/unverified |
| Python evidence/build/source regressions | 24 tests, zero skips, exit 0 in the later Sentinel audit recheck | Harness behavior, not runtime delivery |

The real tests use the existing private 10-MiB tmpfs/256-inode disposable filesystem harness, with control files outside the pressured volume. The original batch is captured before exhaustion, source input is emptied before restart, and recovery requires matching values, tags, source timestamps and multiplicity. Both pre-recovery candidate archives contain two valid frames totaling 1,003 bytes. Final diagnostics preserve post-drain zero-byte files rather than omitting them. A stable fixture sink does not establish queue emptiness.

Ten byte-case warnings each report 16 dropped instances. These are reported metric instances, not 160 independently identified unique events, and do not imply destruction of the recovered original batch. Persisting and centrally reporting such observation gaps remains required for the native release.

**Retained counterexample:** candidate filesystem attempt 001 failed the unchanged 16-second managed stop deadline. The candidate build was also running, but resource contention is not a proven cause. No corruption was reported in that attempt. Isolated attempts 002/003 passed. Stop behavior under resource pressure remains a qualification gap; do not discard the failed record or relax its deadline to claim success.

## Itemized disk-buffer model skips

Every skipped case below reported **“tested buffer does not have a maximum capacity.”** These are explicit gaps in the upstream disk-buffer model, not passed capacity tests. All are subtests of `TestDiskBufferSuite`:

| Skipped test | Skipped test |
| --- | --- |
| `TestBufferAddCallsMetricRejectWhenNoBatch` | `TestBufferAddCallsMetricRejectWhenNotInBatch` |
| `TestBufferAddDropsOverwrittenMetrics` | `TestBufferAddOverwriteAndReject` |
| `TestBufferAddOverwriteAndRejectOffset` | `TestBufferBatchLatestWrap` |
| `TestBufferBatchRejectDropsOverwrittenBatch` | `TestBufferLenOverfill` |
| `TestBufferMetricsBatchAcceptRemoved` | `TestBufferMetricsOverwriteBatchReject` |
| `TestBufferRejectAdjustFirst` | `TestBufferRejectCallsMetricRejectWithOverwritten` |
| `TestBufferRejectNewMetricsWrapped` | `TestBufferRejectNoRoom` |
| `TestBufferRejectPartialRoom` | `TestBufferRejectRoomOverwriteOld` |
| `TestBufferRejectWrapped` | `TestBufferWrapWithBatch` |

The seven required top-level passes are `TestDiskBufferEmptyClose`, `TestDiskBufferEmptyReuse`, `TestDiskBufferRetainsTrackingInformation`, `TestDiskBufferSuite`, `TestDiskBufferTrackingDroppedFromOldWal`, `TestDiskBufferTrackingOnOutputOutage` and `TestDiskBufferTruncate`. The build record carries full event/skip evidence.

## Source and artifact integrity

Upstream Telegraf is v1.40.3, commit `41b45388831dbb43018ebf7e475d97b355398c03`, module sum `h1:xEcooSn4LXPUrMsL1EF52Aln16xUQ4I+RzzdyjNOeXE=`. The candidate reports `Telegraf 1.40.3 (git: noc-wal-candidate@f02ab72b501d)`. The original upstream WAL source SHA-256 is `a6543f31432be383a47493edd31f13b56284905c588b9f5a94af86c4159d355c`.

Retain these local gitignored files and their companions together. The filesystem record includes SHA-256 pins for all case records, logs, native archives and original/accepted batch traces. Pins bind bytes to a trusted copy of this report; they do not provide signatures, organization-owned custody, artifact availability or qualification of the concurrently changing tree.

| Artifact | SHA-256 |
| --- | --- |
| [WAL regression event trace](../artifacts/verification/wal-append-candidate-regression-001.jsonl) | `e4abd2b7d1004f6e85de518e9fcc9dc279b105658a42d4a298e3332b577cfe61` |
| [Candidate build record](../artifacts/verification/telegraf-wal-candidate-attempt-003.json) | `c825ac3a436319f325f0e29bc73add5cee49ba74715d641cfb7fedef870847d9` |
| [Candidate build source archive](../artifacts/verification/telegraf-wal-candidate-attempt-003.json.source.tar.gz) | `294b3dcfda428e7ddf321785f745d012cf823aad92d08a5641c96a85d9afd613` |
| [Unsigned candidate binary](../artifacts/verification/telegraf-wal-candidate-attempt-003.json.telegraf) | `5e7175db1d56331d984862dd7278311195a1eb572653c4567846e5bc758a8ea3` |
| [Final filesystem record](../artifacts/verification/collector-kernel-filesystem-candidate-attempt-003.json) | `e1d3ecde6688cd5f1b78910cae17defb5af85a9897b199919992f4610f0306ca` |
| [Final filesystem source archive](../artifacts/verification/collector-kernel-filesystem-candidate-attempt-003.json.source.tar.gz) | `41f04d039ac5760b90f7b15819fb1febac82c8b49ce3bc979f6f0e55784e9a29` |
| [Retained failed stop-deadline attempt](../artifacts/verification/collector-kernel-filesystem-candidate-attempt-001.json) | `1730fb3b315a9d456a617d9db1060362c42c0e76773360b714b3caaea423b74f` |

## Remaining release work

Qualify sustained bounded queue behavior, memory/RSS and fleet drain fairness; power loss, quotas, control-filesystem failure and ext4/XFS; poisoned/malformed history; safe key/identity/configuration transitions while offline; and actual complete ATLAS delivery. Preserve the managed stop deadline and prove sufficient storage/stop margins under resource pressure. Implement durable centrally visible loss/gap reporting.

The candidate can be evaluated through existing lab runners' `NOC_TEST_TELEGRAF` selection. Reuse their source/binary pins and actual control-plane assertions. Production adoption requires reviewed release provenance/signatures, packaging, installed service testing and qualified rollback; this report authorizes no deployment.

`production_ready`, `full_g1_accepted`, `bounded_native_queue_qualified` and `loss_free_recovery_qualified` remain false.
