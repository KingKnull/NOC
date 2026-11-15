# ADR-033 supporting decision — per-input log observations

Accepted within authorized Sentinel reliability work. The existing two-state
input summary cannot distinguish queue admission pressure from read/cursor/gap
failures and is not proof of a successful initial poll. Add an optional
input_status object (format1, at most32 keyed observations) to LogHealth while
preserving the legacy input_states. Each observation is pending, available or
attention. Pending has no observation clock/issues; completed polls carry a UTC
clock. Attention has a canonical bounded nonempty list of explicit known issue
codes; successful polls have no issues. Multiple known issues may coexist.
No filesystem paths, log bytes or arbitrary error messages enter these records.

The collector classifies typed local causes: admission_backpressure,
spool_integrity_failure, oversized_record, copytruncate_or_rewrite,
file_checkpoint_or_source_unavailable, file_rotation_scan_limit,
journal_cursor_or_access_unavailable or collection_unconfirmed. Ambiguous file
and journal codes do not assert specific permission failure or exact event loss.
Durable lower-bound accounting and receipt/checkpoint semantics remain independent.

Negotiation uses log_input_status=1 on authenticated heartbeat. Old clients omit
it and receive unchanged strict response fields. New clients begin with legacy
body and retain input_status only after a validated response advertises format1.
No negotiation is persisted to identity/queues. A failed network heartbeat resets it,
so a downgrade/endpoint failover may cost one unconfirmed heartbeat before legacy
recontact; collector state/telemetry originals are never discarded. Unknown or
repeated negotiation parameters and unnegotiated detailed bodies are refused.

Negotiated heartbeat bodies have a32KiB bound; legacy bodies retain16KiB. Format,
canonical issue sets, clocks, exact input-state key/summary relation and current
approved scope are validated before transactional persistence. Stale detailed
observations cannot replace a newer detailed report or erase a completed poll
at an unchanged report clock. A newer runtime report may return to pending,
explicitly losing current poll evidence after restart. Legacy reports explicitly
lose detail and remain ambiguous; their receipt is not upgraded into known
per-input observation evidence. No database/native-state migration, new service,
remote command or change to enrollment/publisher trust.

Alternatives: expanding legacy enum values alone breaks strict older peers and
still lacks observation clocks; interpreting accounting's last historical issue
as a current error conflates distinct facts; guessing source status from queue
counts is not evidence. An optional negotiated report preserves explicit rollout
and truthful uncertainty. Receiver-first rollout is preferred; full release and
production/estate qualification remain independent.
