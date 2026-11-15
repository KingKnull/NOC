# Log operator workspace completion

15 November 2026. Task **LOG-UI-001**; [implementation plan](../plans/LOG-OPERATOR-WORKSPACE.md).
Existing React 19/TypeScript/Vite, deterministic Go log subsystem and retained
VictoriaLogs/protected originals. Dashboard and native Sentinel work already in
the shared workspace is preserved; this report covers the log workspace increment.

The explorer opens automatically over the last 24 hours. One sub-navigation row
owns refresh and the aligned auto-refresh checkbox. The compact highlighted query
bar supports Ctrl+Enter, local autocomplete and removable field pills; field
types and value distributions describe returned rows. The metric explorer uses
the existing searchable collector combobox. Empty log results offer actual source,
storage and saved-query pivots. Deterministic patterns, stacked severity volume,
time brushing, surrounding-host and observed PID/session pivots, bounded SSE and
freeze into the existing audited original-evidence acquisition are implemented.
No new fixture events were inserted into the local store by this verification.

Two operational defects emerged during completion:

- The retained protected journal was approximately 968 MiB on disk. Its startup
  census exceeded the fixed 30-second initialization deadline and the development
  launcher timed out before readiness. `JournalOptions.StartupTimeout` now remains
  bounded at ten minutes; runtime `NOC_LOGS_STARTUP_TIMEOUT_SECONDS` accepts 1–600
  seconds and keeps its 30-second general default. The local launcher uses 300
  seconds and waits an additional 30 seconds for readiness. Failed startup awaits
  owned shutdown before proceeding. Original validation, quotas, locks and keys
  remain enforced. A deadline regression verifies unchanged quota/original bytes
  and successful reopening after lock release.
- Independent count/timeline requests could observe different index visibility
  during backlog processing even with the same receipt cutoff. An actual query
  returned total 125,296 but severity buckets totaling 125,313. The volume, total,
  severity counts and severity histogram now derive from one bounded aggregate
  response, with clock/level/duplicate/count validation. Subsequent read-only
  verification returned 128,348 for both aggregate total and severity sum.
  Separate result-page and facet requests can still see older received events
  become indexed; the receipt cutoff does not freeze the whole external index.

Parsing failures are labeled **lifetime**. The source reported 893 cumulative
failures; the checked 24-hour failed-parse query returned zero. This does not erase
historical failures or prove all unparsed events have a supported parser.

| Executed verification | Result and limit |
| --- | --- |
| Frontend check/test/build | Exit 0; 210 component tests, no failures/skips; production bundle warning retained (871.88 kB / 241.63 kB gzip). |
| Log Intelligence/operator browser regressions | 19 passed, exit 0; system Chrome, screenshot/trace configuration with video disabled. These use labeled fixtures. |
| Log library with opt-in local reads | Exit 0; 77 top-level tests passed. Actual read checked scoped search, aggregate severity totals, fingerprinting and failed-parse query without ingestion. The separate write-oriented real-store lab test skipped because its disposable store variables were absent; it was not pointed at retained user data. |
| Scoped journal/aggregate/pattern/tail races | Exit 0 for `go test -race ./internal/logintel ./internal/platform -run 'Test(Journal\|VictoriaLogsSeverity\|Fingerprint\|LogPatterns\|LogTail)' -count=1`. Temporary compile failure during concurrent session-check editing is retained as an earlier failed attempt; final scope passes. |
| Scoped Go vet | Exit 0 for `./internal/logintel ./internal/platform`. |
| Local storage/launcher regressions | 15 passed, no skips, exit 0; socket-denied sandbox attempt rerun with permitted test sockets. |
| Existing API read | Final host check: 145,049 matching 24-hour events, 100 returned rows, available storage, no raw originals in the index response. The independent aggregate returned 145,066 total and 145,066 severity sum. Journal reported 222,482 originals and zero unconfirmed files. Counts describe that observation, not current capacity or complete ingestion. |
| Real authenticated browser | Exit 0: 100 rows loaded by default, 24-hour interval, one refresh button, 390px reflow and no page errors. No request interception or operational mutation. Histogram/freeze custody were not qualified by this browser check. |

Node 24.16.0, Go 1.26.10, Linux/system Chrome. Sandbox socket denials, the original
local startup timeout, occupied-port refusals and browser harness failures (long
Unix socket path and label locator) preceded final results. Existing launchers were
preserved; no storage lock removal, data deletion, key replacement, migration or
production operation was performed. The final existing host profile had loaded
the fixed backend (binary built after the aggregate/startup changes), and the
authenticated host check passed. Later sandbox-only connection failures did not
establish a stopped host service; final host listeners were present. Occupied-port
preflight checks preserved the existing profile. Future backend edits require an
ordinary development restart; frontend Vite changes update live.

Evidence: [verification manifest](../../artifacts/verification/log-operator-workspace.json),
[API observation](../../artifacts/verification/log-operator-local-readonly.json),
[real browser observation](../../artifacts/verification/log-operator-real-browser.json),
[desktop](../../artifacts/verification/log-operator-real-desktop.png),
[mobile](../../artifacts/verification/log-operator-real-mobile.png).

Implementation **IMPLEMENTED** for this workspace/startup/aggregate increment;
verification **PASSED** in the declared scopes; qualification **PILOT_VALIDATED**
only for the existing read-only local API/store/default-browser path. Installed
stream reconnection/revocation, original custody acquisition, sustained capacity,
host-loss recovery and production remain **UNQUALIFIED**. Patterns examine at
most 5,000 events and report frequency-derived rarity, not a learned anomaly
baseline; session chronology does not prove a causal process tree. Native HTTPS
per-agent token authentication with optional mTLS remains an independent unfinished
authorized transport task; native certificate authorization is still enforced.

Next action: qualify stream/current-session and original-custody behavior against
the installed stores. Keep one existing launcher running; future restarts use
Ctrl+C in its terminal followed by `make dev`. Complete the independent
optional-token transport design and authentication negatives before altering
native certificate requirements. Governed widgets, saved dashboards and domain
measurement gaps remain in the dashboard audit and existing backlog.
