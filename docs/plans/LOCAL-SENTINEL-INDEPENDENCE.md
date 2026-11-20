# Local Sentinel independence and log visibility

20 November 2026. Scope: fix the reported development-stack shutdown when
Sentinel is stopped and restore the existing local Log Intelligence workflow.
This is not a full Sentinel roadmap implementation or production operation.

The local launcher currently watches every child as required, so TERM/exit of
Sentinel invokes stack shutdown. The inspected host now has only a standalone
Sentinel and stopped API/store children; a standalone agent cannot make logs
searchable without Atlas. Preserve the existing identity, queued originals,
checkpoints, host-history import scope and protected stores.

Acceptance:

- Stopping/failing the optional local Sentinel does not stop Atlas's API, log
  store, frontend or database. Required-service failure still stops owned siblings.
- Explicit `NOC_LOCAL_SENTINEL_AUTOSTART=0` runs Atlas's Sentinel receiver while
  leaving the native process to its external owner; it skips native binary
  replacement, local lock acquisition/preflight and automatic native startup.
- Default local autostart remains one owned native child. Its diagnostic/startup
  failure is isolated and reported accurately; launcher shutdown still reaps owned
  children, and stale exited PIDs must not be signalled as future unrelated jobs.
- Restore the existing non-production local services, retain the user's external
  Sentinel, then check authenticated source/receipt/index/search results in the
  authorized workspace. Identify any additional real visibility failures before
  declaring success. No fixture or injected success substitutes for real search.

Verification: scoped Node lifecycle/local-profile checks with real disposable
children/listeners, syntax checks, and actual authenticated local API/search
observations. Exercise required versus optional TERM, exit and startup failure;
keep credentials out of diagnostics/evidence. Use supported Node24/Go1.26.

No database migration, authorization/security relaxation, source-scope rewrite,
credential rotation, lock deletion or destructive recovery is planned. A detached
local launcher may be started after the code is verified; it must not overwrite
running native executable/state or stop another owner's process. Record outcomes,
failed prerequisites and qualification limits in existing task/status/build logs.
