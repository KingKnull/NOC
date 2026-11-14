# Detection correctness and reliability

Status: proposed v0.2 · 3 November 2026

## Domain invariants

1. Acceptance means a committed receipt and recoverable processing intent. Failure before commit returns retryable/error status; failure after commit can be retried idempotently.
2. Source event identity is stable across delivery attempts. Changed immutable content under the same ID is a conflict, not a new observation.
3. A condition and a failure occurrence are separate. Only the matching occurrence can recover; a late old recovery cannot affect the current outage.
4. Applying evidence, history, audit, UI invalidation and notification intent is atomic. Missing asset mapping creates review/quarantine and coverage risk.
5. Source ordering is proved by source version or reconciliation. Arrival time and clock time alone do not establish causal order.
6. Current lease generation/expiry fences every worker commit. An expired claim cannot complete or renew itself after another worker takes over.
7. Maintenance/policy suppression retains evidence, exact scope and absolute bounds. Decision/delivery checks are authoritative even if the expiry scheduler stops.
8. Notification delivery is distinct from human acknowledgement; retries do not restart the deadline. Recovery never automatically closes an incident without validation.
9. UI cursor order reflects committed changes. Catch-up, resync and revocation cannot disclose another workspace or restricted audience.
10. Missing telemetry is unknown/stale, never fabricated availability. Replay, retention and restoration preserve current source and deletion/revocation policy.

Exercise these invariants with model/property tests and real-database crash points. Tests should verify observable outcomes across event permutations and competing workers rather than reproduce implementation branches.

## Failure behavior

These are qualification requirements. Redis and vault behavior applies only to a release that implements those integrations; neither is a dependency of the current application. Current telemetry reservations are durable PostgreSQL state. See the [current gap audit](PROJECT_GAP_AUDIT.md) for source limits.

| Fault | Required visible behavior | Required recovery |
| --- | --- | --- |
| API dies before receipt commit | Sender sees failure; no false accepted response | Retry stable event identity |
| API dies after commit before response | Sender may retry; one durable receipt remains | Deduplicate and continue processing |
| Worker pauses beyond lease | New worker may claim; old worker cannot commit | Conditional generation/expiry checks; preserve intent IDs |
| Network send succeeds but response is lost | Delivery outcome is ambiguous | Provider/gateway idempotency or status reconciliation; no exactly-once claim |
| PostgreSQL unavailable | No new durable acceptance; operational mutations fail safely | Supported failover/fencing, verified replay and readiness |
| Redis unavailable, if a future release includes it | Qualify conservative ingress throttling/rejection and visible degradation | Preserve PostgreSQL authority; restore shared limits before normal intake |
| Site WAN/proxy unavailable | Site coverage/freshness becomes unknown; gap risk visible | Qualified local buffering/checkpoint and current-state reconciliation |
| Local directory/IdP unavailable | New ordinary login fails visibly; existing sessions follow verified policy | Local emergency recovery procedure; no unverified claims |
| Local vault unavailable | New secret-dependent work fails/retries safely | Restore vault/key access; bounded jobs and monitored lag |
| Gateway/mail unavailable | Queued intent, failed/ambiguous delivery, overdue ack visible | Bounded retry and independent approved fallback |
| Maintenance timer stops | Expired window no longer matches routing/delivery | Read-time expiry plus sweeper reconciliation |
| Disk/queue budget exhausted | Controlled rejection, storage alert and admitted/rejected counts | Restore space/backlog; replay or reconcile gaps |
| Clock skew beyond policy | Mark untrusted timing; avoid guessed ordering or invalid auth bypass | Local NTP repair and source-state reconciliation |
| UI disconnects | Connection/freshness banner and last update | Scoped committed catch-up or full snapshot |

Infrastructure loss is measured against agreed RPO; ordinary worker/API restart and storm tests require no loss of accepted events.

## Fairness and storm handling

Use a bounded per-workspace concurrency budget and rotating weighted scheduling. Reserve capacity for overdue paging, recoveries and fresh workspaces. Measure both accepted backlog and rejected submissions. Enforce byte/event/storage limits before acceptance when no safe persistence capacity exists.

The enterprise envelope is 50 events/second steady and 500/second for 15 minutes. A concentrated workspace storm must not break the steady publication target for healthy workspaces. Replay is rate-limited separately so repairing one source does not create a second outage.

## Platform SLIs

| SLI | Definition and required measurement |
| --- | --- |
| Operator API availability | Eligible requests served successfully / eligible requests; ordinary user errors excluded, platform-caused failures included |
| Ingest availability | Valid authenticated in-budget submissions durably accepted / eligible submissions; capacity/dependency `429`/`503` inside allocation count as failures |
| Publication timeliness | Eligible actionable receipts published within 5 s / eligible actionable receipts; pending overdue work counts as failure |
| Human engagement | Required pages acknowledged within original deadline / required pages; gateway receipt is not human engagement |
| Coverage freshness | In-scope checks current within approved interval / required in-scope checks, by site/service/profile |
| Archive/recovery health | WAL/evidence-copy lag and most recent verified restore age versus policy |

Report duplicates, invalid/quarantined inputs, source gaps and no-data periods separately. Excluding quarantine from actionable publication does not hide its coverage risk. A histogram of completed jobs alone misses indefinitely pending work, so deadline counters and oldest age are required.

Proposed API SLO is 99.9% monthly. Burn rate equals observed error fraction divided by the allowed fraction. Initial page rules can use both 14.4× burn over 1 h/5 min and 6× over 6 h/30 min, tuned after representative load. Pair minimum traffic/error counts with synthetic checks for low-volume periods. Keep independent local probes that measure the full event-to-notification path.

Release policy: pause ordinary risky changes during a fast burn or exhausted error budget; permit reviewed reliability fixes/emergency restoration with recorded authority. Planned-maintenance exclusions must match the declared SLO contract, not be added afterward to improve reports.

## Policy lifecycle and noise controls

Draft → bounded preview → distinct approval → scheduled activation → monitored operation → review/retirement. Preserve immutable version, reviewer, diff, sample interval, coverage limitations, routing decisions and affected occurrence IDs.

Preview/replay runs in a no-side-effect context: no pages, incidents, scripts or upstream edits. Show expected duplicate reduction, routed/suppressed counts, stale/unknown signals and ownership gaps. Historical replay cannot prove detection of faults absent from its dataset; validate representative real failures too.

Use exact-key deduplication, evaluation durations, recovery hysteresis and approved flapping policies before advanced correlation. Rate-limit notification storms without deleting evidence or concealing a major incident. Dependency suppression/recommendations in v1 expose parent/child reasoning and a way to inspect suppressed symptoms.
