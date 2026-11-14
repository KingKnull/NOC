# Native SENTINEL storage pressure

Scope: [ADR-021](../decisions/SENTINEL_FAILED_PUBLICATION.md), continuing [native recovery qualification](../reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md). Preserve all existing metric, log and typed queue contracts and concurrent work.

1. Reproduce retained temporary-file restart rejection under real kernel byte failure.
2. Clean only current-writer known-unpublished staging on prepublication failure; preserve ambiguous publications and unknown staging.
3. Run metric/log/typed queue cases on a private bounded tmpfs with genuine byte and inode ENOSPC, child SIGKILL/reap and new-process recovery.
4. Verify exact old originals/ciphertexts/checkpoints/keys/producer and local receipt/next-sequence semantics; report rejected observations separately from admitted backlog.
5. Run scoped race/vet/build and source-bound lab; retain failed attempts, exclusions and limits; update existing records/runbooks.

This is native queue/kernel/process qualification, not an installed enrolled daemon/control-plane, media durability, EDQUOT/ext4/xfs/power-loss, resource/fleet or complete Linux release claim. No host/production filesystem is filled; the runner must require an explicitly isolated Docker tmpfs and never remove unknown queue files to obtain a pass.


Closure: known failed-staging fix and six isolated kernel/process cases are
implemented and pass within [the retained source-bound report](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md).
The old-writer baseline fails as expected; scoped race/vet/native build passes
with two itemized skips. Actual enrolled pressure/replay, durable rejected/loss
accounting and media/host/fleet/resource qualification remain the next independent
gates. No migration or production action.
