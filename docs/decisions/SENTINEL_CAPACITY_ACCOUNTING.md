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

Recovery refinement: validate accounting before checkpoint recovery or certificate
history adoption can write existing spool state. If one slot is invalid, the last
valid slot cannot prove that the newest refusal counts survived. Start an explicit
new UTC accounting baseline with the surviving refusal lower bounds, rejection
time, unclean-restart history and sticky uncertainty. This baseline identifies
recovered accounting, not the beginning of the imported source observations.
This disclosed baseline change lets the receiver admit recovery while keeping its
same-baseline monotonicity fence. Authenticated adjacent slots may straddle this
deliberate uncertain baseline transition; both-invalid metadata still stops unchanged.
Restoring two older valid slots remains subject to the receiver's regression fence.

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
Recovering an invalid latest slot starts a new uncertain baseline with the
surviving lower bounds; this may precede previously reported counts. Keep the
existing contact/audit history and accept that disclosed epoch so corruption
recovery does not permanently wedge heartbeats. The baseline may import earlier
refusals; its timestamp is not a filter on source-event time.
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

## Typed snapshot extension — SEN-STORAGE-004

Accepted for implementation, 15 November 2026. Reuse the same fixed-slot
algorithm in the existing typed outbox's exclusively locked `instance.lock`,
with its independent queue key and a distinct domain binding. The existing
metric slot encoding remains unchanged. Typed state contains separate software
inventory and file-integrity snapshot refusal counters; neither counts distinct
package/file changes or lost source events. Valid complete, partial and
unavailable coverage snapshots can all be refused. Invalid/cancelled requests
are excluded. No sequence or source checkpoint advances on ordinary refusal.

Preallocate before collection; synchronize each refusal before returning ordinary
capacity. Failed accounting writes stop the typed queue with uncertainty and
preserve originals. Authenticate accounting before any existing checkpoint
repair, acknowledged-original deletion or capture-history adoption. Missing
state with nonempty accounting stops unchanged. Legacy zero-length metadata,
unclean sessions and one-valid-slot recovery disclose gaps; both-invalid stops
for inspection. Recovery follows the existing explicit uncertain-baseline rule.

Add optional `records_queue` to the existing heartbeat/runtime report and
`reported_records_queue` to the agent projection. Its optional
`typed_capacity_accounting` belongs only to that shared queue, and is reported
once independently of currently enabled software/FIM collectors. Nested collector
queue reports retain their existing shapes. The receiver enforces same-baseline
monotonicity, sticky gaps, future-clock bounds and current agent/producer authority
in the existing contact/audit transaction. Once supplied, accounting cannot be
silently omitted. Absence from an older endpoint means unavailable. Update the
receiver first; older strict receivers reject these new optional fields. Rolling
back to an older writer does not preserve accounting and is not qualified.

This extension does not solve log checkpoint/source rotation loss, source
downtime, host/media/key loss or typed delivery fairness. It adds no endpoint,
database migration, queue service or credentials.

## Log checkpoint extension — SEN-STORAGE-005

Accepted for implementation, 15 November 2026. Use the existing log queue's
private `.collector.lock`, key and namespace/source binding for two preallocated
authenticated slots. Factor the byte codec and synchronized write primitive into
one internal helper reused by native metric/typed and log accounting; preserve
the existing native slot bytes and lifecycle rules. No new service/dependency.

Log counters describe blocked admission attempts and attempted bytes, observed
source-gap checks and oversized source reads. They are lower bounds of observations,
not distinct occurrences or exact source loss. The last blocked input/generation/
kind/start/end range identifies a retryable checkpoint interval; no paths, contents
or journal cursors appear in health. Observed copytruncate/rewrite and unavailable
retained generations/cursors disclose sticky uncertainty before replacing a
checkpoint. Permission/retention errors alone do not prove vacuum or lost events.

Authenticate accounting before repair/history adoption; missing key or state in an
existing spool stops without creating replacements. Legacy zero-length metadata
and unclean sessions disclose gaps; one surviving slot starts a disclosed uncertain
baseline and both-invalid stops unchanged. Failed accounting/publication/checkpoint
writes poison the writer, stop capture/delivery and preserve admitted evidence.
Accounting-close failures propagate through both standalone and native runtimes.

Add optional `accounting` to existing log health/status, preserving old-agent
absence as unavailable. Enforce canonical decimal counts, bounded input/generation/
checkpoint metadata, time bounds, same-baseline monotonicity and sticky uncertainty
within current authenticated contact/audit authority. Disabling logs retains the
last disclosed report and does not erase historical counters. Receiver upgrade
comes first; older writers do not preserve this accounting on rollback.

Supported source retention and distributed-store recovery still require their
own evidence. A readable source, successful poll, local fsync or heartbeat cannot
prove loss-free collection across rotation, vacuum, power, host or key loss.

Acceptance: persistent refusal counts/sequence/original preservation, clean and
SIGKILL restarts, old-spool baseline, partial slot recovery, MAC/foreign-slot
rejection, failed accounting fsync/write and counter overflow; actual tmpfs
full-block/full-inode behavior; authenticated heartbeat persistence, malformed
and regressing reports, and truthful operator display. Retain frozen sources,
failed attempts, actual commands/skips and limitations.
