# Local collector exit and empty-dashboard diagnosis

20 November 2026, LOCAL-OPS-002. Implementation **IMPLEMENTED** for collector
exit isolation and bounded retained-log search. Verification **PASSED** for the
declared component and actual local read/browser scope. Complete collection and
recovery remain **UNQUALIFIED**, with the intake blocker below. No schema change
or production deployment occurred. Base revision: `6e23064`.

## Corrected defects

The development launcher subscribed every child, including Sentinel, to the same
failure callback. A targeted TERM of the collector invoked whole-stack shutdown,
which stopped the API, frontend and local index. `scripts/dev-processes.mjs` now
distinguishes required core children from the optional local collector.
`scripts/dev.mjs` marks Sentinel optional and also confines native startup/logging
failures to collection. The launcher reports unavailable collection and does not
automatically restart an intentionally stopped collector. Core process failure
and ordinary whole-stack cleanup retain their existing behavior.

PID3370926 from the preceding review had already exited. Later process reads
identified a different collector. During diagnosis the old launcher/frontend
disappeared and its API/index became orphaned; a new development launcher then
started and loaded the corrected source. This task did not signal or restart any
live service, replace any credential or remove any lock. Historical PID examples
must not be reused as current process identities.

Separately, log search grouped `(timestamp,event_order,event_id,_aether_event)`
over the complete selected interval before selecting a page. Real VictoriaLogs
returned HTTP400: the uniqueness aggregation needed more than307MB of memory.
The API correctly converted that backend failure to HTTP503, leaving the explorer
without results even though hundreds of thousands of events were retained.

`backend/internal/logintel/victorialogs.go` now selects a bounded page of narrow
identity keys before grouping full payloads for only those identities. Key UUID,
canonical timestamp, derived ordering key, uniqueness and exact payload-set
agreement are checked before the original event/query/scope/order validation.
The exact distinct-event count, cursor binding, original time window/as-of,
backend partial-response prohibition and response/timeout budgets remain.
This adds one backend read per search. An inconsistent two-phase result fails
closed. The window-wide *narrow-key* aggregation still has the backend's memory
and duration limits; this is no arbitrary-capacity certification.

## Actual local observations

- Authenticated snapshot: one asset, two disconnected connector records, zero
  services, alerts and incidents. Those zero counts represent the actual scoped
  records; no placeholder estate or synthetic faults were added.
- Approved Sentinel revision10 and its applied report agree. Its `system.enabled`
  is false; it is an expanded logs-only profile. No accepted native metric sample
  was recorded. Running the process therefore cannot populate CPU/memory panels.
  This task did not silently change or independently approve a metric scope.
- Initial real index check:298,774 distinct matching events in24hours;101 narrow
  identities and101 corresponding payloads independently verified in0.538s.
  [Retained index-read evidence](../../artifacts/verification/local-collector-dashboard-20261120/real-index-read.json).
- The corrected running API returned those retained results. A later actual
  Chromium157.0.8103.78 session opened the dashboard, selected **Log explorer →
  Last24hours → Search**, and rendered100 rows from298,775 matches, HTTP200 and
  zero page errors. It used existing private development authentication with no
  routed API fixtures. [Browser evidence](../../artifacts/verification/local-collector-dashboard-20261120/browser-live.json),
  [dashboard capture](../../artifacts/verification/local-collector-dashboard-20261120/dashboard-live.png)
  and [explorer capture](../../artifacts/verification/local-collector-dashboard-20261120/logs-live.png).
- A default last-hour search returned HTTP200 with zero events. That is consistent
  with the intake outage; a working stored search does not establish fresh intake.

## Remaining intake blocker and prepared recovery boundary

The native log queue retains10,000 events and reports `capacity`, `unconfirmed`
delivery and zero process acknowledgements. Control-channel contact is current;
that is separate from receipt-confirmed delivery. The central protected journal
reported311,585 originals before the bounded diagnostic retry.

Read-only inspection of eight queued samples found the expected retained approved
revision, hash and input/mode. A retry of one previously unaccepted captured event
through the existing mTLS destination was accepted and became searchable. This
was a real retained event, not a new marker. Its original native queue file was
left for the owning daemon to acknowledge normally.

The actual fair-delivery heads are different events: all eight selected heads
have central receipts with state `quarantined`, last_error
`protected_original_missing`, attempts1. Original reads return404. Existing
replay returns HTTP207, zero accepted and eight retryable
`storage_unavailable` item outcomes; the real Go client likewise reports zero
accepted. The affected sampled inputs include retained history, a host file and
the live journal. No ordinary receipt-reconciliation action exists in the
current operator API. Repeated service restarts cannot clear this state.

Bounded head receipt identities are retained in
`artifacts/verification/local-collector-dashboard-20261120/summary.json`.
This diagnosis establishes their current state, not why the original publication
was absent. It does not prove original data loss across the entire estate.

The next implementation is an explicitly authorized, audited recovery operation:
verify the queued raw digest and capture provenance against each existing receipt;
verify current agent/source/configuration/certificate and operator authority;
publish the exact protected original without overwriting a conflicting identity;
version-fence reconciliation and retain the previous quarantine and review audit;
then verify index visibility, native acknowledgement and renewed live progress.
Mismatches, revoked authority, held/deleted content, concurrent claims or unknown
outcomes must stay quarantined. A reviewed backup/restore boundary is required
before any destructive execution. No direct SQL reset, automatic unquarantine,
queue deletion or replacement identity/key was used here.

This is recorded under existing SEC-014 in
[the detailed backlog](../../MISSING_FEATURE_TASKS.md). Host-metric commissioning
is a separate explicit configuration choice. Neither follow-up was represented
as completed by these two fixes.

## Executed verification and limits

| Check | Actual result |
| --- | --- |
| Node24.16 `--test --test-isolation=none scripts/dev-processes.test.mjs scripts/local-sentinel.test.mjs` |13 passed, zero skips; disposable child TERM/KILL leaves sibling HTTP console serving; required-core failure and private log/lock preservation pass |
| Node syntax check of `scripts/dev.mjs` |Exit0 |
| Go1.26.10 `go test ./internal/logintel -count=1 -json` |Package passed; opt-in external-store tests skipped; new bounded-payload and changed-page-key cases passed |
| Go1.26.10 `go vet ./internal/logintel` |Exit0 |
| Actual local VictoriaLogs bounded query |298,774 distinct events;101 identity/payload pairs;0.538s |
| Actual authenticated API and Chromium UI |HTTP200 dashboard/search;100 displayed rows;298,775 matching events;zero page errors |
| Actual native delivery diagnosis |One retained single event accepted; bounded fair-head retries remain refused as documented; queue retained |

Sandboxed loopback/Chrome attempts failed because sockets were denied; permitted
host retries supplied the passing evidence. Initial browser harness attempts had
heading/tab/select-label mismatches and a valid empty last-hour response; the
final successful run uses the actual controls and an explicit24-hour window.
No selector failures were reported as application failures. No live collector
was killed for testing; process-isolation evidence uses disposable children.
Full app suites, production, sustained throughput and complete recovery were not
qualified. Frontend/document changes from other active work were preserved and
are outside this task's attribution. Source identities and command outcomes are
retained alongside the evidence. See the [plan](../plans/LOCAL-COLLECTOR-DASHBOARD-REPAIR.md)
and [task record](../../task.md#local-ops-002--collector-exit-isolation-and-retained-log-search--20-november-2026).

## Fixed memory cap removal — 20 November follow-up

The user explicitly requested removal of the memory budget/limit. LOCAL-OPS-003
removes the fixed 768 MiB local byte allowance and changes the optional Compose
profile's byte allowance and 1 GiB container cap defaults to zero. Docker Compose
renders the latter as no memory limit; explicit administrator overrides continue
to render correctly. No existing Compose deployment was recreated.

In the installed VictoriaLogs v1.54.0, `memory.allowedBytes=0` means automatic
host/container-aware sizing, not unlimited queries. The binary's own help says
the default `memory.allowedPercent` is 60. Its pinned upstream `pipe_uniq.go`
derives uniqueness state from 40% of `memory.Allowed()`; it exposes no independent
CLI switch to disable that aggregation guard. This task preserves the installed
upstream binary. The source is verifiable at:

```text
https://raw.githubusercontent.com/VictoriaMetrics/VictoriaLogs/v1.54.0/lib/logstorage/pipe_uniq.go
```

All 21 focused local-log/launcher/Sentinel tests pass, zero skips. Standalone
Compose rendering confirms default `-memory.allowedBytes=0`, absent effective
container memory limit, file-based authentication, and explicit 2 GiB allowance /
3 GiB container override preservation. No application data or keys were reset.
The authorized development stack was gracefully restarted to apply the setting;
the index startup reports an automatic cache allowance of 8,606,932,992 bytes
instead of 805,306,368 bytes. These allowances are not current resident usage.
API readiness and frontend HTTP200 passed after the restart. An actual Chromium
session subsequently rendered100 rows from298,775 matching events with zero page
errors. The index's observed resident memory at readiness was33,632,256 bytes.
Readiness/search evidence is retained in
`artifacts/verification/local-log-memory-20261120/`.

Implementation: **IMPLEMENTED** and verification **PASSED** for fixed-cap removal
and the declared local configuration/browser scope. Full capacity, recovery and
production qualification remain
**UNQUALIFIED**. Query duration/concurrency/response and storage retention/admission
controls are separate and unchanged. In particular, memory sizing does not clear
the previously documented quarantined receipts or commission system metrics.
