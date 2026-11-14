# Native metric capacity accounting — ADR-023

Accepted for implementation, 15 November 2026. Scope is metric sample admission
in the existing native outbox and authenticated heartbeat/operator reporting.
No production operation, new database, queue service or ingestion endpoint.

Capacity refusal currently leaves only a process-local flag. Record validated
sample/measurement refusal counts before returning ordinary capacity refusal.
Counts are lower bounds of admission refusals, not distinct source events or
total data loss. Retries of the same sample may count again; unread logs, typed
events, collector failures and observations during downtime are outside scope.

Use the already exclusively locked private `instance.lock` as bounded metadata:
two preallocated fixed slots, authenticated with a domain-separated MAC using
the existing spool key and agent/producer binding. Alternate in-place writes
and fsync before committing the in-memory snapshot. This avoids new inode and
data-block allocation on ordinary non-COW storage; filesystem/quotas/fsync can
still fail. Preserve the last valid slot, fail closed on write uncertainty and
never delete admitted originals. An invalid slot may recover only alongside
an authenticated valid slot, with persistent uncertainty; neither-valid means
stop unchanged for inspection. Preallocate/sync before enabling admission.

A persisted open-session marker detects unclean restart. Preserve a sticky
uncertainty flag and unclean-restart count; a graceful successful close clears
only the active marker. Existing zero-length locks acquire a new accounting
baseline with uncertainty when an existing spool is detected. Missing/recreated
accounting is never historical zero-loss proof. Original sample bytes, sequence,
key, certificate history and receipt boundaries remain unchanged. Metadata
reserve includes the fixed slots. Lock metadata contains no credentials.

Add optional metric-capacity accounting to the existing queue heartbeat and
operator response: canonical uint64 decimal strings, UTC baseline/rejection
times, explicit lower-bound names and uncertainty. Validate bounds and current
authority; persist through the existing PostgreSQL contact transaction. Same
baseline reports cannot decrease counters or clear uncertainty. A changed
baseline must disclose uncertainty; missing accounting is displayed unavailable.
Report counters as endpoint assertions, separately from accepted receipts.

Atomic replacement per refusal would need a new inode/free blocks exactly when
pressure exists. A separate database/reserve partition would add operational
dependencies without solving whole-host loss. Exact loss claims cannot be
supported across collector downtime, power loss and unavailable accounting.

Compatibility: existing encrypted queue/state formats remain readable. Older
agents do not implement this accounting and must not be used as an accounting
preserving rollback. Older strict API receivers reject the optional field;
upgrade the receiver first. Preserve metadata/originals and keys for recovery.
Media/power/host/key loss and COW/EDQUOT need separate installed evidence.

Acceptance: persistent refusal counts/sequence/original preservation, clean and
SIGKILL restarts, old-spool baseline, partial slot recovery, MAC/foreign-slot
rejection, failed accounting fsync/write and counter overflow; actual tmpfs
full-block/full-inode behavior; authenticated heartbeat persistence, malformed
and regressing reports, and truthful operator display. Retain frozen sources,
failed attempts, actual commands/skips and limitations.
