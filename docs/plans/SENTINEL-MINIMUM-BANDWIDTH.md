# SEN-TRANSPORT-002 — minimum-bandwidth native/store replay

15 November 2026. Continue the Linux release objective after
[the paced transport correction](SENTINEL-PACED-TRANSPORT.md), alongside
[the existing replay work](SENTINEL-METRIC-REPLAY.md). Scope: installed verification
of existing product behavior, with actual full Linux system collection. The fault
rejects historical ingestion; it is not a total control-plane/network outage.

The inspected full collector emits about178KB/1063 measurements on this host,
with all configured sources available. At1024B/s one payload can take about three
minutes. Use the full profile and an explicitly declared five-minute collection
interval; do not shrink observations or manufacture source coverage to fit a
short test. This is a bounded minimum-bandwidth workload, not hours/fleet or a
guarantee that a particular interval fits every host.

Acceptance:

1. Actual separate non-root native daemon, current enrolled identity and schema30
   non-owner PostgreSQL, real CA-pinned TLS1.3/mTLS and actual VictoriaMetrics.
2. Seed one actual full kernel observation into the normal encrypted spool, then
   let an actual daemon admit a new full observation while historical delivery is
   rejected and the new upload is still unconfirmed. Kill/reap that
   writer at a settled publication boundary and preserve all original identities,
   producer/key/sequence, timestamps and hashes through actual process restart.
3. Run1024B/s with a one-second cumulative network budget. A test-owned receiver
   may reject the known historical UUID after reading a bounded64-byte prefix;
   label this early503 fault precisely. Admit every successful payload through
   the actual authenticated API, transaction and protected-original journal.
4. Verify a new current-run sample reaches durable receipt while history is
   retained. Release the historical fault, verify every retained original's
   exact receipt/hash/protected bytes and local deletion, then query real VM.
5. Approve a real next configuration revision during an upload and verify its
   authenticated application/hash receipt; restart may reuse its retained valid
   configuration. Verify periodic heartbeat progress, new observation admission
   during an upload, byte pacing, bounded queue/storage, actual native CPU/RSS/
   thread observations, graceful termination and preservation of any remaining
   unacknowledged current-run files. Do not turn retained current files into a
   claim of complete drain or total source-loss accounting.
6. Freeze all inputs, record top-level exit/timeout and reaped child/owned store
   cleanup evidence. Keep failures/skips and independent current-tree changes.

No product API, queue/schema, storage service or database migration is needed.
The API/domain is embedded in the test process. Standalone API/proxy, installed
packaging, operating-system matrix, long/fleet load and actual media/store/key
recovery remain independently unqualified release gates.

Implementation: `IMPLEMENTED` — installed verification harness. Verification:
`PASSED` — final installed002 required test/zero skips, builds/vet and source-bound
[report](../reports/SENTINEL-MINIMUM-BANDWIDTH.md). Qualification:
`PILOT_VALIDATED` for the bounded full configured system-source workload; full
Linux/fleet/platform remains `UNQUALIFIED`. Blocker: `NONE`. Next: checkpoint-aware
log/typed admission/gap accounting and remaining core collector/release gates.

Initial installed001 remains FAILED on an incorrect repeated-configuration-GET
expectation. Final002 verifies an actual separately approved revision2 during
upload. Historical drain is560.257 seconds; two current files remain authenticated
and unacknowledged at shutdown. No complete-queue, full-outage/fleet or production
claim follows. The plan wording now makes the historical-ingestion fault explicit.
