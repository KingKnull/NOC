# Sentinel log input health and durable drain

15 November2026; user goal remains finish Sentinel. One agent. SEN-HEALTH-033
observation/finite-lab implementation IMPLEMENTED; verification PASSED for the
declared scopes in the [report](../reports/SENTINEL-LOG-HEALTH-DRAIN.md); qualification
PILOT_VALIDATED only for that finite combination; blocker NONE. Continuous/full
Sentinel qualification remains IN_PROGRESS/PARTIAL/UNQUALIFIED. Preserve the running revision5 mTLS endpoint and unrelated work.
The previous signed-release increment is complete only in its declared lab scope.

Cause: collector Status.InputErrors includes queue admission failures; native
daemon maps every error to input_unavailable and defaults configured inputs to
available before observing a completed poll. Read-only live evidence demonstrates
ongoing ACK/capture but a near10000 queue and a readable labelled input. That
does not prove source access failure or justify weakening durability.

1. Introduce per-input pending/available/attention observations, timestamped on
   completed polls, with bounded known issue codes. Preserve simultaneous known
   source-gap and admission errors, immutable originals/checkpoints/accounting,
   existing fatal integrity behavior and raw local error compatibility.
2. Negotiate input-status-v1 through the existing authenticated heartbeat. First
   contact/new connection/failure uses legacy body; the server advertises the
   optional format only to clients that request it. Strict old clients receive
   their old response. A downgraded server rejection resets negotiation; preserve
   collection/queues and report the unconfirmed heartbeat before reconnect.
3. Validate exact bounded state/issue/clock/key relations, approved input scope,
   payload bounds and stale detailed observations in transactional persistence.
   No new database/store. Keep legacy input states explicit and ambiguous in UI.
4. Display current per-input pending/available/attention, separate admission versus
   source/cursor/oversized/integrity/unknown issues and per-input observation time.
   Preserve source-gap lower bounds as historical, independent evidence. Exercise
   backend/current-scope denials, legacy/new/downgrade codecs and real rendered UI.
5. Qualify separate native process/mTLS/non-owner current PostgreSQL and actual
   VictoriaLogs originals/receipts under controlled admission pressure, source
   absence/recovery, offline replay and restart/drain. Measure ACK/capture throughput,
   backlog, CPU/RSS and source fairness. Do not invent capacity thresholds, relax
   fsync or silently reduce the full selected workload to fit a short test.
6. Freeze source/results, retain failures and exclusions, record actual cleanup,
   migrations/compatibility/limits and update task/backlog/status/build/runbooks.
   Commissioned estate/long/fleet/full-Sentinel recovery gates stay active.

Acceptance: early polls are pending; capacity alone reports admission pressure
and does not record a new access gap; source failures/recovery are independently
visible; unknown error text/paths/contents never escape bounded health codes;
simultaneous known issues survive; originals/checkpoints/receipts/accounting remain;
old/new strict codecs and reconnect work; actual scoped SQL/native/store checks
execute without skips. Resource/drain evidence is tied to exact source/workload,
not generalized to production. No local operating source/process/key changes.


Declared installed scope: the complete384-record workload in three finite files,
queue128/poll100ms, plus temporary source-name absence, retained ambiguous receipt,
one SIGKILL/restart, exact original/provenance/receipt/index census and seven
receiver denials under a non-owner SQL role. The runner preserves every selected
lab record. Finite completion counts establish only terminal per-input progress;
continuous-source throughput and sustained/fleet fairness remain separate work.
The running revision5 endpoint and its full near10000-event queue are untouched;
this lab is not substituted for its continuous-workload qualification. New receiver
and console source alone do not update that operating process.
