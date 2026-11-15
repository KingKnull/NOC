# SEN-STORAGE-004 — durable typed snapshot refusal accounting

Continue the authorized Linux reliability work after the bounded
[minimum-bandwidth pilot](../reports/SENTINEL-MINIMUM-BANDWIDTH.md).
Scope: software inventory and explicit-file integrity admission refusals in the
existing shared typed outbox. Log checkpoints remain a separate next action.

1. Extend [ADR-023](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md) to reuse the
   fixed authenticated slots with a separate typed scope/key binding. Preserve
   existing metric serialized state, admitted originals and typed FIFO receipts.
2. Count valid refused snapshots separately by category before ordinary capacity
   returns. Do not count packages/files as lost source events. Detect unclean
   sessions, legacy metadata and partial-slot recovery with sticky uncertainty.
   Authenticate accounting before orphan checkpoint repair, acknowledged unlink
   or certificate-history adoption; preserve both-invalid state for inspection.
3. Report the shared records queue once through existing runtime/heartbeat and
   operator contracts, including when collectors are disabled. Validate scope,
   size, time, monotonicity and current authority in the contact transaction.
   Missing old-agent accounting is unavailable; receiver upgrade comes first.
4. Verify mixed categories, cancellation/invalid inputs, concurrent refusal,
   clean/unclean restarts, corruption/recovery, write/fsync failure and overflow;
   verify real mTLS/API persistence and operator rendering. Run relevant races,
   vet/builds and contract checks. Keep installed and component claims separate.
5. Retain source/result identities and update task/build/status/runbook/report.

Implementation IN_PROGRESS; verification NOT_RUN; qualification UNQUALIFIED;
blocker NONE. No new store, dependency, endpoint or database migration. Actual
typed kernel-full/enrolled qualification, log source-retention accounting,
fleet/resources, standalone API/proxy, signed releases and coordinated recovery
remain open. Existing full-backend race failures are not superseded.

## Closure — 15 November 2026

All five scoped steps complete. Implementation `IMPLEMENTED`; verification
`PASSED` for final native002/kernel001/platform004/installed004 and auxiliary;
qualification `PILOT_VALIDATED` for the bounded logical-capacity native/mTLS/
non-owner PostgreSQL30 loop; blocker `NONE`. [Report](../reports/SENTINEL-TYPED-CAPACITY.md)
pins73 companions and explains failed fixtures,13 platform/two native exclusions,
archive differences and the final shutdown-error correction. Native358/API89
passing race events, six real kernel cases, one installed required test/zero
skips,196 frontend/29 Python checks and vet/builds pass. No migration/production
operation. Next: checkpoint-aware log backpressure/gap accounting and the remaining
typed enrolled kernel-pressure/fleet/resources/release/recovery gates. Full
ENG-002/Linux/platform remains `IN_PROGRESS / UNQUALIFIED`.
