# Data ownership matrix — existing stores and Go domains

Current [native retained-capacity visibility](../reports/DATABASE_NATIVE_CAPACITY.md)
adds only fixed-size process-local historical metadata observations. The
existing encrypted journal remains original/quota authority; metrics copies
never govern admission, retention or deletion and are not another store.
Other handles can change disk without updating this sample; validity/time/age
and unknown usage are explicit. No persisted entity or journal layout changes.

2 December2026 [measured native ownership continuation](../reports/DATABASE_PAYLOAD_LIFECYCLE.md):
canonical native metric/software/FIM originals are in the existing encrypted
`sentinelcontrol.Journal`; SQL stores receipt/projection/snapshot/review metadata.
API package/file details re-read originals. Normalized flow evidence is the
separate bounded5000-per-connector SQL pilot. Three actual native/mTLS/PG47
cohorts verify this distinction; no new store or blanket payload offload is
justified. Retained SQL/journal caps are not TTL/reclamation, and sustained
growth/native reviewed lifecycle/current coordinated restore remain open.
The frozen043 allocation below retains its historical scope.

Current047 [log-work correction](../reports/DATABASE_LOG_WORK_PLANS.md) stores only
index keys derived from existing authoritative JSON; no new clock column/entity,
queue, raw-payload copy or lifecycle authority. Unknown/session-dependent formats
retain original SQL interpretation. Four indexes add storage/write cost and do
not define receipt/history retention or prove custody/recovery.046's notification
projection remains the separate earlier derived-column contract.

Current source continuation: [schema046 paging](../reports/DATABASE_PAGING_BOUNDS.md)
keeps notification JSON as authority. Nullable native `notifications.alert_id`
is an index projection enforced by a synchronization trigger and validated CHECK;
it is not a second operational entity or new store. Terminal notices remain
retained; bounded read memory does not establish their retention/growth policy.
The043 matrix below remains the frozen baseline.

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 repair](../reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Date:2 December2026. [Audit scope](../reports/DATABASE_AUDIT.md). PostgreSQL is the authoritative store for all96 tables below. An owner here is an existing Go domain in the single backend, not a new service. Source presence and a route do not prove restricted-runtime integration. VM metric samples, VL masked search projections, encrypted originals, native queues and signed evidence each retain their separate ownership/durability boundaries in the [architecture](DATABASE_ARCHITECTURE.md).

## Creation, update, API and lifecycle responsibility

| Existing Go domain | Primary creation/update consumers under `backend/internal/platform/` | Exposure / authorization path | Actual lifecycle and remaining limits |
| --- | --- | --- | --- |
| Identity/workspaces | `auth.go`, `workspaces.go`, `admin.go` | Identity/workspace APIs; internal session/OIDC storage | Identity/session transitions and current membership; expired rows are not proof of generic TTL cleanup |
| Inventory/collectors | `inventory.go`, `inventory_bulk.go`, `collectors.go`, `actions.go` | Inventory/collector APIs and authenticated collector admission | Reviewed inventory payload compaction; credentials and entity history use explicit lifecycle, not blanket deletion |
| Monitoring/coverage | `coverage.go`, `coverage_alarms.go`, `monitoring_templates.go`, `monitoring_timeline.go` | Monitoring/configuration APIs and coverage workers | Current observation/alarm state plus retained receipts/timeline; no broad age deletion demonstrated |
| Service context | `service_context.go`, `actions.go` | Service/context APIs and approved mutations | Versioned catalog/entity changes; historical catalog entries retained |
| Operations/response | `actions.go`, `major_incidents.go`, `problems.go`, `incident_links.go` | Operational APIs, event-derived alerts and current-authority response actions | State transitions/append-only history where granted; no generic incident/audit purge |
| Paging/on-call | `paging.go`, `routing.go`, `oncall.go`, `callbacks.go` | Notification/on-call APIs, dispatcher and authenticated gateway callbacks | Stable delivery/callback retry identity; terminal notifications retained, causing unbounded selector risk |
| Event scheduling | `events.go`, `health.go`, `quarantine.go` | Authenticated event intake; leased workers; internal cross-workspace readiness metadata | Atomic receipt/job admission and lease/generation fences; no generic event-receipt cleanup verified |
| Audit/mutations/UI stream | `store.go`, `idempotency.go`, `server.go` | Scoped audit/operational stream; internal mutation idempotency/cursor state | Audit is immutable to runtime; UI cursor allocation ordered with commits; retention needs separate review |
| Retention/holds | `retention.go` | Dedicated retention/hold review APIs and authorized inventory compaction function | Reviewed policy/hold/run state; append-only history/ledger; held/pending-release evidence protected |
| Installation/recovery/schema | `recovery.go`, `recovery_evidence.go`, `evidence_checkpoints.go`, `database.go` | Protected recovery/installation tools and checkpoint APIs; internal schema ledger | Current-authority quarantine/recovery receipts and signed proofs retained; no routine runtime identity mutation |
| Shared views | `shared_views.go` | Authorized shared-view APIs | Current owner/site/audience checks; version history retained |
| Log control/receipts | `logs_records.go`, `logs_api.go`, `logs_worker.go`, `logs_evidence.go` | Log source/control/search/evidence APIs and fenced workers | Kinds have different config/work/receipt/history contracts; raw originals and search payload stores are separate |
| Network flows | `flows.go` | Authenticated bounded flow admission/query integration | Flow detail cap5000; definition/key binding and lifecycle/capacity review required before high volume |
| Discovery/SNMP | `discovery.go`, `snmp_workflow.go` | Approved bounded discovery/SNMP APIs and run execution | Explicit plan/run budgets and preserved observations; no unrestricted acquisition or blanket purge |
| Topology/network entities | `topology_ingest.go`, `topology_storage.go`, `topology_graph.go`, `linkmap.go`, `interfaceentities.go`, `vlanentities.go` | Neighbor evidence/graph/entity APIs; linkmap mutations | Immutable source cohorts/versioned entity state; latter three lack runtime grants/RLS in baseline |
| Osquery evidence/transport | `osquery.go`, `osquery_agent.go` | Operator configuration/evidence APIs and signed agent envelope admission | Retired public keys and accepted sequence/nonce provenance retained; all five lack runtime grants/RLS |
| Zeek evidence/transport | `zeek.go`, `zeek_transport.go` | Sensor/run/evidence APIs and signed sensor envelope admission | Retired public keys/sequence provenance and observation cohorts retained; all five lack runtime grants/RLS |
| Native Sentinel control/projection | `sentinel_store.go`, `sentinel_native.go`, `sentinel_projection.go`, `sentinel_records.go`, `sentinel_software.go`, `sentinel_fim.go` | Enrolled authenticated native transport/operator APIs and fenced projection workers | Versioned control, original/sample/receipt/snapshot custody; persistent payload growth/lifecycle still needs measurement |
| Telemetry admission | `telemetry_capacity.go`, `collectors.go` | Internal metric admission tied to approved collector/workspace; no unrestricted metric data CRUD | Token-bucket/series-churn accounting; VM remains queried metric authority |

`Store.With` supplies transaction scope, not automatic universal domain auditing. User/domain mutations must use their existing audit/change/version paths; immutable operational receipts and ledger/history tables have different write privileges. Review each domain before extending lifecycle or mutation access. Most categories above retain history; a configured retention policy is not an implemented TTL for every table.

## Complete table allocation and runtime surface

All table names are from the applied schema043 catalog. `S/I/U/D` are actual effective runtime SELECT/INSERT/UPDATE/DELETE privileges in the isolated baseline; `—` means no table-level privilege for that operation. Column-specific grants can be narrower than a table operation flag (for example inventory snapshots). RLS `FORCE` is separately recorded. Internal identity/scheduler exceptions are reviewed in [tenant isolation](TENANT_ISOLATION.md).

| PostgreSQL table | Existing domain owner | Workspace column | RLS / FORCE | Effective runtime S/I/U/D |
| --- | --- | --- | --- | --- |
| `alerts` | Operations/response | yes | true / true | S/I/U/— |
| `asset_service_links` | Service context | yes | true / true | S/I/U/— |
| `assets` | Inventory/collectors | yes | true / true | S/I/U/— |
| `audit_records` | Audit/mutations/UI stream | yes | true / true | S/I/—/— |
| `check_observations` | Monitoring/coverage | yes | true / true | S/I/U/— |
| `connector_credentials` | Inventory/collectors | yes | false / false | S/I/U/D |
| `connectors` | Inventory/collectors | yes | true / true | S/I/U/— |
| `coverage_alarm_state` | Monitoring/coverage | yes | true / true | S/I/U/D |
| `coverage_due_metadata` | Monitoring/coverage | yes | false / false | S/I/U/D |
| `deletion_ledger` | Retention/holds | yes | true / true | S/—/—/— |
| `discovery_plans` | Discovery/SNMP | yes | true / true | S/I/U/— |
| `discovery_runs` | Discovery/SNMP | yes | true / true | S/I/U/— |
| `event_receipts` | Event scheduling | yes | true / true | S/I/U/— |
| `evidence_checkpoints` | Installation/recovery/schema | yes | true / true | S/I/—/— |
| `flow_records` | Network flows | yes | true / true | S/I/—/— |
| `gateway_callbacks` | Paging/on-call | yes | true / true | S/I/—/— |
| `handovers` | Operations/response | yes | true / true | S/I/U/— |
| `incident_coordination_entries` | Operations/response | yes | true / true | S/I/—/— |
| `incident_links` | Operations/response | yes | true / true | S/I/U/— |
| `incident_updates` | Operations/response | yes | true / true | S/I/—/— |
| `incident_workstreams` | Operations/response | yes | true / true | S/I/U/— |
| `incidents` | Operations/response | yes | true / true | S/I/U/— |
| `installation_identity` | Installation/recovery/schema | no | false / false | S/—/—/— |
| `installation_recovery` | Installation/recovery/schema | yes | false / false | S/—/—/— |
| `interface_entities` | Topology/network entities | yes | false / false | —/—/—/— |
| `inventory_batches` | Inventory/collectors | yes | true / true | S/I/—/— |
| `inventory_candidates` | Inventory/collectors | yes | true / true | S/I/U/— |
| `inventory_snapshots` | Inventory/collectors | yes | true / true | S/—/—/— |
| `job_ready_metadata` | Event scheduling | yes | false / false | S/I/—/D |
| `jobs` | Event scheduling | yes | true / true | S/I/U/— |
| `link_claims` | Topology/network entities | yes | false / false | —/—/—/— |
| `log_record_history` | Log control/receipts | yes | true / true | S/I/—/— |
| `log_records` | Log control/receipts | yes | true / true | S/I/U/— |
| `maintenance` | Monitoring/coverage | yes | true / true | S/I/U/— |
| `memberships` | Identity/workspaces | yes | false / false | S/—/—/— |
| `monitoring_entries` | Monitoring/coverage | yes | true / true | S/I/—/— |
| `monitoring_entry_sequences` | Monitoring/coverage | yes | true / true | S/I/—/— |
| `monitoring_templates` | Monitoring/coverage | yes | true / true | S/I/U/— |
| `mutations` | Audit/mutations/UI stream | yes | true / true | S/I/—/— |
| `notification_routes` | Paging/on-call | yes | true / true | S/I/U/— |
| `notifications` | Paging/on-call | yes | true / true | S/I/U/— |
| `observation_receipts` | Monitoring/coverage | yes | true / true | S/I/—/— |
| `oidc_states` | Identity/workspaces | no | false / false | S/I/U/D |
| `oncall_schedules` | Paging/on-call | yes | true / true | S/I/U/— |
| `osquery_agent_keys` | Osquery evidence/transport | yes | false / false | —/—/—/— |
| `osquery_agent_receipts` | Osquery evidence/transport | yes | false / false | —/—/—/— |
| `osquery_hosts` | Osquery evidence/transport | yes | false / false | —/—/—/— |
| `osquery_packs` | Osquery evidence/transport | yes | false / false | —/—/—/— |
| `osquery_runs` | Osquery evidence/transport | yes | false / false | —/—/—/— |
| `policies` | Monitoring/coverage | yes | true / true | S/I/U/— |
| `problem_entries` | Operations/response | yes | true / true | S/I/—/— |
| `problem_tasks` | Operations/response | yes | true / true | S/I/U/— |
| `problems` | Operations/response | yes | true / true | S/I/U/— |
| `recovery_access_receipts` | Installation/recovery/schema | yes | true / true | S/—/—/— |
| `recovery_evidence_receipts` | Installation/recovery/schema | yes | true / true | S/—/—/— |
| `retention_entries` | Retention/holds | yes | true / true | S/I/—/— |
| `retention_holds` | Retention/holds | yes | true / true | S/I/U/— |
| `retention_policies` | Retention/holds | yes | true / true | S/I/U/— |
| `retention_runs` | Retention/holds | yes | true / true | S/I/U/— |
| `runbooks` | Operations/response | yes | true / true | S/I/U/— |
| `schema_migrations` | Installation/recovery/schema | no | false / false | S/—/—/— |
| `sentinel_agents` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_certificates` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_configurations` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_enrollments` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_fim_baselines` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_fim_snapshots` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_records` | Native Sentinel control/projection | yes | true / true | S/I/—/— |
| `sentinel_samples` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_software_publications` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `sentinel_software_snapshots` | Native Sentinel control/projection | yes | true / true | S/I/U/— |
| `service_catalog_entries` | Service context | yes | true / true | S/I/—/— |
| `services` | Service context | yes | true / true | S/I/U/— |
| `sessions` | Identity/workspaces | no | false / false | S/I/U/D |
| `shared_view_versions` | Shared views | yes | true / true | S/I/—/— |
| `shared_views` | Shared views | yes | true / true | S/I/U/— |
| `snmp_endpoint_observations` | Discovery/SNMP | yes | true / true | S/I/U/— |
| `snmp_plans` | Discovery/SNMP | yes | true / true | S/I/U/— |
| `snmp_runs` | Discovery/SNMP | yes | true / true | S/I/U/— |
| `telemetry_admission_buckets` | Telemetry admission | yes | true / true | S/I/U/— |
| `telemetry_series_registry` | Telemetry admission | yes | true / true | S/I/U/D |
| `topology_graph_generations` | Topology/network entities | yes | true / true | S/I/—/— |
| `topology_neighbor_batches` | Topology/network entities | yes | true / true | S/I/—/— |
| `topology_neighbor_links` | Topology/network entities | yes | true / true | S/I/—/— |
| `ui_changes` | Audit/mutations/UI stream | yes | true / true | S/I/—/— |
| `ui_cursors` | Audit/mutations/UI stream | yes | true / true | S/I/U/— |
| `users` | Identity/workspaces | no | false / false | S/—/—/— |
| `vlan_entities` | Topology/network entities | yes | false / false | —/—/—/— |
| `worker_heartbeats` | Event scheduling | no | false / false | S/I/U/— |
| `workspace_lifecycle` | Identity/workspaces | yes | true / true | S/—/—/— |
| `workspaces` | Identity/workspaces | no | false / false | S/—/—/— |
| `zeek_observations` | Zeek evidence/transport | yes | false / false | —/—/—/— |
| `zeek_runs` | Zeek evidence/transport | yes | false / false | —/—/—/— |
| `zeek_sensor_keys` | Zeek evidence/transport | yes | false / false | —/—/—/— |
| `zeek_sensor_receipts` | Zeek evidence/transport | yes | false / false | —/—/—/— |
| `zeek_sensors` | Zeek evidence/transport | yes | false / false | —/—/—/— |

## Cross-store ownership rules

- Metric collection/admission is owned by `collectors.go`/`telemetry_*`; VM import/query owns the time-series view. PG reservations/coverage/series accounting are not a second metrics query engine. Retained native sample originals need the DB-AUD-006 lifecycle review before any removal.
- Log intake owns encrypted originals and bounded SQL work/receipt metadata; `logintel/victorialogs.go` owns masked projection/search. Accepted, indexed, preserved and recovered are distinct states. `log_records` contains heterogeneous kinds, not a blanket raw-log archive.
- Identity, incident/alert association, inventory review, audit and evidence metadata stay in PG. Existing Go transactions and authorized SQL functions own conflicting writes; external VM/VL writes do not participate in SQL atomicity.
- Retention/evidence/recovery control owners must approve destruction of their own cohorts and preserve legal holds/custody. No automatic high-volume payload deletion is introduced by this baseline.

Exact columns/constraints/indexes/policies/function ACLs and migration identities are in the [schema snapshot](../reports/DATABASE_SCHEMA_INVENTORY.md). No fixture data or production records are included.
