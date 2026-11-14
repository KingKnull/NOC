# Enrolled native metric storage-pressure acceptance

Continue [SEN-STORAGE-001](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) with
a complete bounded metrics vertical slice. Preserve concurrent FIM, log and
schema work. No new product protocol/store/migration is planned.

1. Freeze the backend, actual native executable and test runner. Use only the
   explicitly disposable PostgreSQL17 `noc_acceptance_lab` endpoint, a newly
   created restricted runtime database/role, a dedicated VictoriaMetrics process
   and test-owned Docker containers. Never fill a host filesystem.
2. Enroll against the existing approved configuration/identity APIs. Run the
   actual native process in a private32MiB/512-inode tmpfs as the current
   non-root user; pinned TLS/mTLS uses a real loopback socket to the embedded
   production API/domain handler.
3. Deny sample delivery with controlled503 while heartbeats/config remain
   authenticated. Reach kernel byte exhaustion while event capacity remains
   available, then separately exhaust inodes with available blocks. Briefly
   SIGSTOP only the test-owned writer at a settled checkpoint while filling the
   tmpfs, then SIGCONT before testing admission. Logical limits retain separate
   component qualification.
4. Verify byte pressure preserves admitted backlog and centrally reports
   capacity; inode write failure stops the actual native process with exit1 and
   preserves originals. Reap a deliberately SIGKILLed byte-pressure writer.
5. Restore only test-created pressure files and restart in the same retained
   tmpfs with unchanged identity/checkpoint/key/producer/canonical originals.
   Resume delivery, lose a committed first reply, then verify exact stable retry,
   PostgreSQL durable receipts, central protected originals and endpoint ACK.
6. Project retained samples through actual VictoriaMetrics and verify a scoped
   historical query. Observe bounded request counts and continuing fresh
   collection. Record what is measured rather than asserting long/fleet fairness.
7. Fix defects inside this slice, run scoped races/vet/build, retain failed
   attempts and SHA256-bound sources/results, update task/build/status/runbook.

This is two bounded metrics-only installed-component cases, not standalone API
or proxy, complete network isolation, logs/typed-pressure acceptance, a four-hour
outage, fleet/resource/media/power/host-loss qualification or a durable loss
ledger. Docker uses host networking only for the dedicated authenticated
loopback fixture; this is not a production agent deployment. Identity state uses
a test-owned bind directory while the queue uses retained private tmpfs.

## Closure — 15 November 2026

Implementation: `IMPLEMENTED`; verification: `PASSED` for final installed004,
component004, kernel004 and parser tests; qualification: `PILOT_VALIDATED` only
for this bounded metrics path; blocker: `NONE`. All seven planned steps are
complete within that scope. [The report](../reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md)
retains source identities,16 direct hashes, aggregate47 companions, failed
attempts and cleanup. Final installed004 has three pass events/zero skips,
runner/test exit0 and no timeout. No product API/schema/migration change.

Only admitted samples are proven retained; durable blocked-observation/loss
accounting remains absent. Next: define its durability and failure semantics,
implement it in the existing queue/health paths, then qualify longer and
log/typed/fleet replay fairness/resources. Signed release and coordinated
actual recovery gates remain open. Full Linux/platform stays unqualified.
