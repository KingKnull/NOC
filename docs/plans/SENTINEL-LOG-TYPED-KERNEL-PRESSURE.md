# SEN-STORAGE-006 — enrolled log and typed kernel-pressure recovery

Continue the full authorized Sentinel objective after
[checkpoint-aware log accounting](../reports/SENTINEL-LOG-ACCOUNTING.md).
The preceding turn was progress: product behavior, executed kernel/API/native
evidence and task records changed. Full Linux/platform acceptance remains open.

1. Reuse the existing pressure mount/signal/fill/release guards and installed
   fixture identity/database helpers. Freeze sources/native binary/runner and pin
   the actual Docker image and VictoriaLogs binary. Add no store, collector,
   endpoint, production deployment or migration.
2. Exercise six separately bounded cases: file logs, actual image dpkg inventory
   and one explicitly authorized file-integrity source, each with actual byte
   and inode ENOSPC in a private non-root32MiB/512-inode tmpfs. Keep identity and
   the idle metric-channel state outside the pressured queue. Preserve logical
   queue capacity so it cannot masquerade as kernel pressure.
3. Deny only the tested telemetry route with503 while control communication
   continues. Freeze a settled writer before filling only its owned mount; resume
   collection. Verify byte-preflight backpressure and durable reported attempts;
   inode publication failure must stop with an explicit error and preserve
   admitted originals/checkpoints. Reap killed/stopped native writers.
4. Inspect only a stopped test copy with the existing authenticated spool
   readers. A fixture acknowledgment used to walk that copy grants no live
   delivery. Retain exact original/event/sequence/key/state identities and
   accounting lower bounds/gaps; restore only the test-created pressure files.
5. Restart the same native identity/spool, lose a durably committed reply and
   verify stable exact retry. Check actual mTLS/SQL receipts and protected
   originals; file-log results must also be visible in actual VictoriaLogs.
   Verify newly readable/new snapshots and endpoint ACK progress, report clocks
   and rejection/gap preservation. Check runtime PostgreSQL is non-owner/non-bypass.
6. Fix defects inside these data paths; execute relevant races/static/build,
   harness/schema checks and all required actual cases with zero skips/clean
   top-level exits. Retain failures, source/evidence SHA256 and owned cleanup.
   Update existing task/backlog/status/build/runbooks with scope and next work.

Acceptance is six complete enrolled collector/queue/receipt-store cases. It does
not replace real journald distributions/vacuum, whole-network/fleet/extended
resource acceptance, supported estate, signed package/update/rollback, full
regression or power/media/host/key/coordinated actual store-recovery gates.
Counters remain attempt lower bounds; no exact source-loss claim. API/domain and
fixture users remain inside the test process behind actual TLS sockets.

Implementation IMPLEMENTED for harness/runner; verification PASSED in the final
[installed003 and scoped evidence report](../reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md);
qualification PILOT_VALIDATED for six enrolled bounded kernel-pressure cases;
blocker NONE. Seven pass events/zero skips,829 unchanged frozen inputs, clean
runner/test/vet/build exits and owned container/database cleanup. Retain failed001
and intermediate002. Full Linux/platform and prior full-backend failure statuses
remain unchanged. Next executable action: native aggregate/per-core CPU utilization
using complete exact counter intervals, then actual kernel/native/receipt/store
qualification; the remaining security/systemd/estate/fleet/release/recovery gates
stay open.
