# Local platform metrics and backlog measurements

Implementation 0.1.0 · schema 008 · B-17/F-032/F-042 foundation. Metrics describe measurements available in the current implementation. [BUILD_STATUS.md](BUILD_STATUS.md) tracks the wider SLI, alert-delivery, recovery and capacity gates.

## Identity and local collection

`GET /metrics` requires a separate installation-owned bearer identity through `NOC_METRICS_TOKEN` or `NOC_METRICS_TOKEN_FILE`. A token shorter than 24 characters disables the endpoint. Operator sessions and connector credentials cannot substitute for this identity. The installation generator creates a distinct `metrics_token`; existing generated directories remain unchanged and need explicit credential provisioning.

The endpoint returns Prometheus text exposition 0.0.4 with `Cache-Control: no-store`. Registered route patterns and fixed status/outcome classes bound label cardinality. Workspace IDs/names, resource IDs, user identity, body/query text, source evidence and secrets do not become labels. The metrics identity is installation-level: it can see aggregate accepted backlog across local workspaces. Grant it to the approved local monitoring collector and protect its credential accordingly.

An optional [Compose monitoring override](../deployment/monitoring.override.yaml) adds the token to the API and a local Prometheus collector. It uses the installation's internal Docker network and internal HTTP API endpoint; operator/public access remains local HTTPS. The supplied Prometheus UI binds only to host loopback. Production management access, network segmentation and trust must be commissioned under the site's host profile.

Set `NOC_PROMETHEUS_IMAGE` in the private Compose environment to a reviewed available offline OCI digest before applying the override:

```bash
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml -f deployment/monitoring.override.yaml up -d api prometheus
```

Keep the override in subsequent installation commands. If paging is already commissioned, include its override too. The repository does not fetch a Prometheus image or generate an offline qualified release automatically.

## Implemented series

| Series | Interpretation |
| --- | --- |
| `noc_process_start_time_seconds` | Process metrics initialization time; counters reset when that process restarts |
| `noc_http_requests_total` | Requests by registered route and status class; 4xx remain distinct from 5xx |
| `noc_http_request_duration_seconds` | Cumulative histogram buckets 0.005–5 seconds, +Inf, sum/count, with the same labels |
| `noc_ingress_items_total` | Fixed accepted/duplicate/quarantined/invalid/conflict/retry-paused/retry-dependency dispositions |
| `noc_database_up` | Current database reachability |
| `noc_backlog_measurement_up` | Whether queue and worker measurements succeeded |
| `noc_event_workers_alive` / `noc_paging_workers_alive` | Worker scan heartbeats within 30 seconds; not proof of completed jobs or gateway delivery |
| `noc_coverage_workers_alive` | Coverage scan heartbeats within 30 seconds |
| `noc_coverage_assets_due` / `noc_coverage_assets_paused` | Active due asset schedules and retained inactive-workspace schedules |
| `noc_coverage_oldest_due_age_seconds` | Oldest active coverage deadline age; excludes paused schedules |
| `noc_event_queue_pending` | Accepted pending/leased jobs, including inactive workspaces |
| `noc_event_queue_paused` | Accepted jobs in inactive workspaces |
| `noc_event_queue_oldest_due_age_seconds` | Age of mutable scheduling/lease deadlines |
| `noc_event_queue_oldest_accepted_age_seconds` | Age since original admission/replay, independent of leases |
| `noc_event_queue_overdue_publication` | Accepted work still pending more than five seconds, including paused work and unresolved actionable classification |

HTTP probes, static assets, metrics requests and SSE are excluded from request duration/count series. Request counters are process-local and describe handled HTTP attempts. A 202 ingress envelope can contain retry items, so HTTP success must not be interpreted as durable event acceptance. The separate disposition counter preserves that distinction. Malformed/authentication-denied envelopes are represented by HTTP status, not eligible item acceptance.

Scrape every active API replica independently; do not point one job through a randomly balancing gateway if it obscures process resets. Sum appropriate per-instance rates only after reviewing the denominator. Prometheus retains history; the application does not persist these process counters. A process crash can lose increments between scrapes.

## PostgreSQL pool and workspace admission

2 December2026 source continuation, schema047, DB-AUD-003/004:
[implementation and actual SQL/race evidence](reports/DATABASE_POOL_OBSERVABILITY.md).
The original schema008 backlog foundation below remains its historical scope.

| Series/family | Interpretation |
| --- | --- |
| `noc_database_pool_configured` |1 for a PostgreSQL pool;0 for memory mode, which omits the PostgreSQL families below |
| `noc_database_tracing_configured` | Whether this Store configured lifecycle hooks; manually supplied custom pools can lack tracing |
| `noc_database_pool_connections`, `_max_connections`, `_acquired_connections`, `_idle_connections`, `_constructing_connections` | Driver pool total/configured maximum/checked-out/idle/constructing; checked-out is not server active queries |
| `noc_database_pool_acquires_total`, `_acquire_seconds_total`, `_empty_acquires_total`, `_empty_acquire_seconds_total`, `_canceled_acquires_total` | Driver successful acquisition/wait/cancellation counters; successful-wait durations exclude canceled attempts |
| `noc_database_pool_new_connections_total`, `_lifetime_destroyed_total`, `_idle_destroyed_total` | Driver connection lifecycle counters; idle/lifetime destruction do not count every broken connection |
| `noc_database_pool_acquire_inflight`, `noc_database_operations_inflight` | Traced unsettled lifecycles; acquisition includes construction/preparation and is not a pure queued-waiter count |
| `noc_database_operation_duration_seconds` | Client histogram by fixed `operation`: acquire/query/batch/copy/connect/prepare; query includes row consumption, batch counts once; nested operation spans overlap |
| `noc_database_operations_total` | Completed traced operations by fixed operation/error class; no raw SQLSTATE, SQL, args or error messages as labels |
| `noc_database_workspace_inflight` | PostgreSQL `Store.With` attempts including admission and cleanup |
| `noc_database_workspace_phase_seconds` | Histogram by pool_acquire/begin/setup/workspace_admission/authorization/callback/commit/rollback/cursor_hold/total; overlapping spans must not be added together |
| `noc_database_workspace_operations_total` | acquire_failed/begin_failed/admission_failed/callback_failed/commit_failed/commit_rolled_back/committed/panic; failed COMMIT is not confirmed rollback |
| `noc_database_workspace_results_total` | Return/panic classification, independent of commit outcome and cleanup confirmation |
| `noc_database_cleanup_total` | Actual uncommitted rollback attempts by confirmed/not_confirmed; failed cleanup never becomes confirmation |
| `noc_database_acquire_budget_seconds`, `noc_database_admission_budget_seconds` | Effective finite `Store.With` setup budgets; shorter caller deadlines win; callbacks/COMMIT keep original caller context |

Histogram buckets are0.001/0.005/0.01/0.025/0.05/0.1/0.25/0.5/1/2.5/5/10/30
seconds plus infinity, sum and count. Error labels are the closed set success,
admission_timeout, canceled, deadline, deadlock, serialization, constraint,
permission, authentication, connection, lock_unavailable, query_canceled,
recovery_quarantined, conflict, not_found, workspace_paused, other and panic.
They are process-local observations, not durable failure counts or retry advice.
No workspace/host/object identity, SQL/binds, tokens or error text is retained.

Optional worker exporter: set `NOC_WORKER_METRICS_ADDR` to a literal loopback
IP/port (for example `127.0.0.1:9089`) and provision the existing installation
`NOC_METRICS_TOKEN`/`NOC_METRICS_TOKEN_FILE` of24–128 bytes. Unset address means
no listener. Wildcards, non-loopback IPs, hostnames and invalid/missing identity
fail configuration. Only `GET /metrics` is registered, with the same bearer
authentication and no-store contract; no business API is exposed. Header/read
timeouts are5s, write10s, idle60s, maximum headers32KiB. The worker command uses
its own Store and shuts down the listener with its lifecycle. Each API/worker
process needs an independently reachable approved local scrape target; no
deployment or Prometheus target is automatically activated by these settings.

The collection path still performs its bounded connectivity/backlog checks;
scrapes can themselves contribute to driver operation counters. Pool, query,
workspace, backlog, schema/readiness and ingestion/freshness evidence have
different meanings. These additions do not provide table/index growth or
server wait-event sampling and do not complete capacity/SLI qualification.

## Native original capacity observations

2 December2026, schema047, DB-AUD-006/007:
[implementation and exact evidence](reports/DATABASE_NATIVE_CAPACITY.md).
These series are this process handle's historical metadata observations, not
live filesystem/crypto/ingestion health or a separate quota authority. They add
no filesystem scan, SQL query, journal flock or periodic worker to the native
observation-rendering path. Other existing exporter probes are unchanged.

| Series | Interpretation |
| --- | --- |
| `noc_sentinel_journal_configured` | Whether this process owns a configured native original journal;0 omits the remaining native families |
| `noc_sentinel_journal_capacity_bytes` | Configured encrypted-file byte ceiling, not filesystem free space |
| `noc_sentinel_journal_capacity_files` | Configured admission path-count ceiling, including conservative pending/orphan paths; not unique accepted receipts |
| `noc_sentinel_journal_observation_valid` | Whether this handle's last complete metadata observation/confirmed append is valid; not current availability, freshness or content authentication |
| `noc_sentinel_journal_observation_timestamp_seconds` | Actual complete observation/confirmed append time; omitted if no good observation exists |
| `noc_sentinel_journal_observation_age_seconds` | Age of that observation; reads and exact retries do not refresh it |
| `noc_sentinel_journal_observed_bytes` | Observed encrypted file lengths, including conservative pending paths; not current disk blocks or admission permission |
| `noc_sentinel_journal_observed_files` | Observed encrypted/pending paths; another handle/process can change the directory without refreshing this sample |
| `noc_sentinel_journal_observed_pending_files` | Conservative pending paths at the recorded observation, never removed by metrics |

The configured limits remain visible when an observation is invalid. Invalid
samples omit usage values rather than emitting zero; their last good timestamp/
age remains visible. Valid but old samples retain their actual age. There is
no periodic refresh, so an idle handle may have an old sample without proving
an outage. Evaluate freshness/ownership and separate storage/ingestion evidence;
do not turn valid1 into a healthy/current state. No automatic threshold or UI
status is supplied by these observations.

The journal still obtains its existing kernel lock, scans actual files and
checks the same record/byte/reserve limits before new admission. Copied metrics
never permit admission or deletion. Exact original retries keep their old
observation time. Reopen establishes a new complete observation. Worker-only
exporters do not own a native journal and report configured0. Existing
`NOC_METRICS_TOKEN` authentication/no-store and fixed-cardinality privacy rules
apply; no labels contain paths, original content, IDs, workspaces or tokens.

## Durable backlog age

Schema 008 adds immutable `accepted_at` to ready-job metadata and a composite FK to the owning job. New accepted events use the receipt's original local creation time; an approved quarantine replay starts a new admission time. Lease claims update only `due_at`. Runtime grants permit updating that scheduler deadline and do not permit resetting `accepted_at`.

The upgrade backfills existing pending metadata from original receipt creation under each workspace scope. For older replays whose admission time was not retained, this is a conservative original-receipt age, not a reconstructed exact replay time. Missing/orphaned source data fails migration rather than inventing an admission time. This backfill is transactional, not an online expand/backfill/contract rollout; commission matching application/schema versions in a controlled maintenance procedure.

Original admission age includes suspension time. A lease or workspace pause cannot make admitted backlog appear fresh. Completing/quarantining a job removes its ready metadata, so current backlog gauges include outstanding work and are not historical completion counters. Unknown classification, quarantined inputs and source gaps need separate coverage/reconciliation measurements before deriving publication SLIs.

If database reachability or measurement fails, the scrape emits the appropriate up=0 sample and omits unknown queue/worker gauges. The console likewise displays **Unknown** when measurements are unavailable. Missing telemetry must not be replaced by a zero backlog. The platform-health API keeps `oldest_job_age_seconds` as a compatibility alias for scheduler-due age and adds the explicit two age fields.

## Rules and qualification

[Prometheus rules](../deployment/prometheus-rules.yml) provide preliminary missing-target, failed-scrape, unavailable-measurement, missing-event/coverage-worker, aging-accepted-backlog and delayed-coverage-evaluation alarms. YAML parses successfully. Review one-minute age/hold thresholds against local requirements and run `promtool check config` / `promtool check rules` on the approved monitoring host. PromQL evaluation, target connectivity, persistence/restarts and actual rule firing remain unverified here.

These files expose firing state in Prometheus. They do not deploy or route Alertmanager, acknowledge an operator, or prove delivery through a local gateway. Commission Alertmanager, receivers, paging/fallback and separate-host probes explicitly. A same-host collector cannot independently prove power/storage failure detection; retain the [independent watchdog](WATCHDOG.md).

The wider platform SLI contract in [DETECTION_AND_RELIABILITY.md](DETECTION_AND_RELIABILITY.md) still requires eligible-request denominators, durable acceptance/publication deadline outcomes, human engagement timing, expected-check coverage, verified restore age, burn-rate windows and error-budget release decisions. The current gauges/histograms alone do not prove these SLIs, 99.9% availability, HA, RPO/RTO or enterprise capacity.

Four Go domain/HTTP/race cases cover separate authentication, bounded labels, concurrent histogram recording, panic classification, original admission age across leases/pause and the distinction between retry and acceptance. PostgreSQL standalone checks verify original age, restricted update grants and job/workspace FK integrity. Live SQL driver/concurrency, Prometheus/PromQL/browser and failure-domain qualification remain pending.
