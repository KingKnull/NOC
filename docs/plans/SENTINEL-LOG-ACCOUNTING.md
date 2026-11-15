# SEN-STORAGE-005 — checkpoint-aware log pressure and gap accounting

Continue the authorized Linux agent work. Existing file/journal checkpoints do
not advance on ordinary capacity refusal, but pressure/oversized/source-gap
reports disappear across successful polls and process restarts.

1. Extend ADR-023 using existing log queue identity/key/lock and a shared bounded
   authenticated slot codec. Preserve native metric/typed encoding and encrypted
   log event/checkpoint contracts; add no store, dependency or endpoint.
2. Persist separate lower bounds for blocked admission attempts/attempted bytes,
   observed source gaps and oversized reads. Preserve the last blocked checkpoint
   range; never label unread retryable bytes as dropped or infer exact source loss.
3. Validate accounting before checkpoint/history recovery. Refuse missing key/state
   initialization in an existing spool; stop capture/delivery after uncertain local
   writes. Propagate shutdown accounting failures. Keep crash/legacy/corruption
   uncertainty sticky and fail unchanged when no authenticated slot survives.
4. Integrate bounded reports through existing collector status, native log health,
   heartbeat/contact persistence, OpenAPI and truthful operator rendering. Preserve
   current authority and reject regressing/omitted/malformed/future assertions.
5. Execute component/race/corruption/restart/rotation/journal/actual kernel pressure
   checks, actual native/mTLS/PostgreSQL/VictoriaLogs acceptance and frontend/API/
   build/static checks. Pin source identities and failed attempts; qualify only
   executed scopes and update existing records.

Implementation IMPLEMENTED; verification PASSED for the component/API/kernel,
CLI/frontend/schema and enrolled logical-pressure scopes in the
[final report](../reports/SENTINEL-LOG-ACCOUNTING.md); qualification PILOT_VALIDATED
for that bounded native/mTLS/PostgreSQL30/VictoriaLogs scenario. Blocker NONE.
Final installed005829-input source, zero-skips/exit0, two reaped SIGKILLs,
616 blocked attempts/17248 attempted bytes, one source gap and reviewed disablement
are retained with hashes. Discovered retained-generation metadata, maximum slot
encoding, oversized journal and diagnostic-shutdown issues were corrected; failed
attempts remain failed. No full Linux/platform qualification.

Next executable action: enrolled log/typed kernel pressure through actual receipt
stores, retaining checkpoints, reports and originals.
Whole-network/fleet/long-resource/journald-distribution/source-loss,
standalone API/proxy, signed distribution/update and coordinated media/key/store
recovery remain independent release gates. Earlier full backend race failures
remain failed/incomplete. No production operations or database migration.
