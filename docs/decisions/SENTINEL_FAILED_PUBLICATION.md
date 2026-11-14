# Native failed-publication recovery — ADR-021

Accepted for implementation,15 November2026. No production filesystem, service or data operation is authorized by this decision.

The metric/typed queue's former atomic writer retained its temporary file after known write/fsync/close failure before attempting publication. On full storage this can permanently poison restart despite preserving every admitted original. The current writer now cleans only when it knows it has not attempted link/rename: remove only the exact unpublished temporary inode it created, sync the directory, and return the original failure plus any cleanup error. Successful cleanup does not acknowledge publication or make the current queue healthy; it still fails closed. No target, prior checkpoint, admitted original, other process's file or unknown historical staging is deleted.

Preserve staging and originals after link/rename/publication or directory-sync ambiguity. A crash before cleanup may still leave unknown staging; startup must reject it unchanged for inspection. This is not automatic corruption salvage, poison-item deletion or host/power-loss recovery. Log publication already cleans its own uncommitted temp; reuse its queue/checkpoint semantics without extending admission guarantees.

Disk-backed formats, keys, identity/producer IDs and receipt boundaries remain unchanged. A failed typed ACK checkpoint leaves its previously admitted original pending; replaying the matching durable server receipt remains idempotent. Failed new observations were not durably admitted and may need recollection; report rejection explicitly and do not claim continuous or loss-free collection under full storage. Persisted loss accounting under host loss remains separate work.

Qualification: non-root, network-disabled, read-only container with a private bounded32MiB/512-inode tmpfs. Exercise metric/log/typed queues, real kernel byte/inode ENOSPC, known failed checkpoint publication, SIGKILL/reaped child and restart, unchanged originals/keys/checkpoints/producers and local synthetic matching-receipt semantics. The lab must refuse other mounts and retain sources/commands/results/artifact hashes. EDQUOT, ext4/xfs journal faults, power/host loss, full enrolled daemon/control-plane replay and fleet/resource qualification remain independent.

[Executed results](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) retain the old
writer failure and six passing kernel cases. The report distinguishes direct
metric checkpoint-writer exercise, real typed/log ACK failure and local fixture
receipts from enrolled production delivery.
