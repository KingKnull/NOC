# PostgreSQL schema and migration inventory — schema043 baseline

**Frozen Phase1 boundary:** the assessment/catalog below records schema043 before
application changes. The later [Phase2 runtime-domain repair](DATABASE_RUNTIME_DOMAIN_REPAIR.md) advances source to044, adds
the missing13 RLS/grant integrations, rejects capability drift at readiness and
repairs the verified Zeek key fence. Baseline counts/findings remain historical;
no production migration or current-schema restore is implied.

Captured in a new private Unix-socket-only PostgreSQL17.12 cluster on2 December2026 local after applying001–043 and runtime grants. Source/evidence: [DATABASE_AUDIT](DATABASE_AUDIT.md). This is an audit snapshot, not the live production schema or a replacement migration authority. Catalog owner names are disposable audit identities. It contains definitions and ACL metadata only, not application row values or credentials.

Totals:96 tables;621 columns;760 constraints (96 PK,36 unique,432 check,190 FK,6 constraint triggers);250 indexes;71 RLS policies;58 functions. Every table has a primary key. Nullability, generated/default expressions, FK cascade/restrict actions, deferrability, JSON identity checks, runtime access and RLS are shown exactly as captured. An absent expression is `—`, not an inferred default. All constraints in this captured set report validated=true.

## Migration inventory

All43 scripts applied and replayed successfully in the declared lab. The migration ledger records versions and times, not these content hashes. Primary migration descriptions are filenames; SQL remains authoritative. Table declarations list direct CREATE TABLE statements; later ALTER/DO/function transformations require reading that script.

| Version / source file | Direct table declarations | SHA-256 |
| --- | --- | --- |
| [`001_foundation.sql`](../../backend/db/migrations/001_foundation.sql) | `schema_migrations`, `users`, `workspaces`, `memberships`, `sessions`, `connector_credentials`, `oidc_states`, `connectors`, `assets`, `services`, `alerts`, `incidents`, `maintenance`, `runbooks`, `handovers`, `notifications`, `policies`, `event_receipts`, `jobs`, `job_ready_metadata`, `audit_records`, `ui_cursors`, `ui_changes`, `incident_updates`, `mutations` | `a95fe20fabc2c4ac0819acdd5e38e098d9b479372366e709b1dc93e807a6c8a2` |
| [`002_query_indexes.sql`](../../backend/db/migrations/002_query_indexes.sql) | No direct CREATE TABLE; inspect SQL changes | `cd8b69ef17526693a1d454897f9003f2feaf04ec2b1e934847deaa762d250b12` |
| [`003_worker_health.sql`](../../backend/db/migrations/003_worker_health.sql) | `worker_heartbeats` | `79c92ffe0411e79452ab6acbdd6a51dc864451fabad85b1fb23d5899bbd93f19` |
| [`004_response_coordination.sql`](../../backend/db/migrations/004_response_coordination.sql) | `oncall_schedules`, `notification_routes`, `gateway_callbacks` | `9b6091c7df0174c9825d6afc653004cc4af983bd41ce826f172121e7f558b2b8` |
| [`005_classification_policies.sql`](../../backend/db/migrations/005_classification_policies.sql) | No direct CREATE TABLE; inspect SQL changes | `66dc47983840e35f26c1e04aace1c8c89126c9d9053aa4f31269a4336831bda1` |
| [`006_workspace_lifecycle.sql`](../../backend/db/migrations/006_workspace_lifecycle.sql) | `workspace_lifecycle` | `9b18dbba2bf320ec16a9757ed39dc0bceda37264d6d8add70d2e077af7dcd614` |
| [`007_major_incidents.sql`](../../backend/db/migrations/007_major_incidents.sql) | `incident_workstreams`, `incident_coordination_entries` | `515be8fda61a76b7af253c6731bc7cdf77fb711c3181d19aceae127958c2e3fb` |
| [`008_backlog_measurements.sql`](../../backend/db/migrations/008_backlog_measurements.sql) | No direct CREATE TABLE; inspect SQL changes | `f1db6c5e4cfdf028ec50b5bf850faad5bdb866fab3ffa5f988a1f4907668d7d5` |
| [`009_monitoring_coverage.sql`](../../backend/db/migrations/009_monitoring_coverage.sql) | `observation_receipts`, `check_observations` | `7f9848ca9cccdcc1932ddcf8fedb2caeddb9adec019b8fea4d9b3db7a1792166` |
| [`010_inventory_review.sql`](../../backend/db/migrations/010_inventory_review.sql) | `inventory_candidates`, `inventory_snapshots`, `inventory_batches` | `846b25330f02cfa70389890736a24ed8213360698edc355e9541f4552ee525a6` |
| [`011_coverage_alarms.sql`](../../backend/db/migrations/011_coverage_alarms.sql) | `coverage_alarm_state`, `coverage_due_metadata` | `474270f74fa309a7e6d8905beb9dc7a1da6a87a9a5a04051f7342a3c1dbc8443` |
| [`012_monitoring_templates.sql`](../../backend/db/migrations/012_monitoring_templates.sql) | `monitoring_templates` | `8ac39ec16ba81a7d94dc7c43c27c71a864237b652d010d1100644f5374ab21c0` |
| [`013_coverage_history.sql`](../../backend/db/migrations/013_coverage_history.sql) | No direct CREATE TABLE; inspect SQL changes | `55819ec4943b52030b61ffa3e7879d24456122ff9c5b6d2d74c21822c6ea723e` |
| [`014_service_context.sql`](../../backend/db/migrations/014_service_context.sql) | `asset_service_links`, `service_catalog_entries` | `4028c8eaa57a84e0e08367441840ad426753343ee7a44c29fd57c2300cf510fe` |
| [`015_problem_management.sql`](../../backend/db/migrations/015_problem_management.sql) | `problems`, `incident_links`, `problem_tasks`, `problem_entries` | `6a250e78858cc26fec76cfe32d3362ad517535ec0a6319e311051d0d786c7408` |
| [`016_monitoring_timeline.sql`](../../backend/db/migrations/016_monitoring_timeline.sql) | `monitoring_entry_sequences`, `monitoring_entries` | `2212471604617dfddc179be4607f88aa41594ee3bbf724f955261608da27a75c` |
| [`017_retention_controls.sql`](../../backend/db/migrations/017_retention_controls.sql) | `retention_policies`, `retention_holds`, `retention_runs`, `retention_entries`, `deletion_ledger` | `c41dcfa5855aa0c6b17d617cf528d66a30a8b9d847c41e194b807cf1b0956496` |
| [`018_evidence_checkpoints.sql`](../../backend/db/migrations/018_evidence_checkpoints.sql) | `installation_identity`, `evidence_checkpoints` | `6402636b79a08f20a9662faba94698102646c3261b6ff45bd93a6563983ea9ed` |
| [`019_recovery_quarantine.sql`](../../backend/db/migrations/019_recovery_quarantine.sql) | `installation_recovery`, `recovery_access_receipts` | `abfe89a905cc30b573fdb756eb2566b76f3029832a498e06af84d157ded7d245` |
| [`020_recovery_evidence.sql`](../../backend/db/migrations/020_recovery_evidence.sql) | `recovery_evidence_receipts` | `59f01355aa0d78618221227a5c100597f61887ee2026a999ba0c297c93100b2c` |
| [`021_telemetry_admission.sql`](../../backend/db/migrations/021_telemetry_admission.sql) | `telemetry_admission_buckets`, `telemetry_series_registry` | `1d2cb2c54ad2e3c7671d428d26afa0a2fce02decc1c57f4d6cd3ae4d11f38646` |
| [`022_shared_views.sql`](../../backend/db/migrations/022_shared_views.sql) | `shared_views`, `shared_view_versions` | `b00682091b75e14cb346f76b822835e2a3383394304f50299c5dddb14c445cdc` |
| [`023_log_intelligence.sql`](../../backend/db/migrations/023_log_intelligence.sql) | `log_records`, `log_record_history` | `17bd1187b9bbe3e060f041366151c71a819c6e6f519bcda47cafbf8e9c2e2583` |
| [`024_flow_records.sql`](../../backend/db/migrations/024_flow_records.sql) | `flow_records` | `8ee5f5ef3a7b23559f8ff3fa61ceef26334e7cba46a850256aab5b940d4598a6` |
| [`025_network_discovery.sql`](../../backend/db/migrations/025_network_discovery.sql) | `discovery_plans`, `discovery_runs` | `6ea81fdb31033e164da40dea8b9671799156c954dd956d6957e350803e3181bb` |
| [`026_log_admission_scopes.sql`](../../backend/db/migrations/026_log_admission_scopes.sql) | No direct CREATE TABLE; inspect SQL changes | `9df0623e513ad660123b1af6ad832d1cc0bd3be16f877cac3769d03afa49f3d0` |
| [`027_sentinel_control.sql`](../../backend/db/migrations/027_sentinel_control.sql) | `sentinel_enrollments`, `sentinel_agents`, `sentinel_configurations`, `sentinel_samples` | `91581dd2de5f0fc155ecdba54647a80aae900a0dce7a2d1d4849ffb413107c25` |
| [`028_sentinel_certificates.sql`](../../backend/db/migrations/028_sentinel_certificates.sql) | `sentinel_certificates` | `2265b54a1f3ff147128021af221e77da095895a5a4ccabebcaaa1dcc22503a4d` |
| [`029_sentinel_records.sql`](../../backend/db/migrations/029_sentinel_records.sql) | `sentinel_records`, `sentinel_software_snapshots`, `sentinel_software_publications` | `773277405323e5f839cd14498bfcfc22f0eccdf1ec041edec9e233fbc7df64fd` |
| [`030_sentinel_file_integrity.sql`](../../backend/db/migrations/030_sentinel_file_integrity.sql) | `sentinel_fim_snapshots`, `sentinel_fim_baselines` | `6fccac15b7a768c2c0fbbe88c9626feebebb616bc4b8fdeaf7bcc4e81fb2f39c` |
| [`031_topology_neighbor_evidence.sql`](../../backend/db/migrations/031_topology_neighbor_evidence.sql) | `topology_neighbor_batches`, `topology_neighbor_links`, `topology_graph_generations` | `7ece8b44674791ca5930e31402ebf84fd1c393ce53fe81a4532148d1ba9550a1` |
| [`032_topology_recovery_governance.sql`](../../backend/db/migrations/032_topology_recovery_governance.sql) | No direct CREATE TABLE; inspect SQL changes | `a3930d17593cab3da1cd42a0bda1ada7b86e4cd374e3e19b7f96049ccb37cd5b` |
| [`033_snmp_workflow.sql`](../../backend/db/migrations/033_snmp_workflow.sql) | `snmp_plans`, `snmp_runs` | `7754af8aac61b3071a0409f6ed3925ff580f8f30a9c2d7ae5e7d361aae7bcccf` |
| [`034_snmp_endpoint_observations.sql`](../../backend/db/migrations/034_snmp_endpoint_observations.sql) | `snmp_endpoint_observations` | `7d4092c909962bf33a3d7a736c87852d659c14926678224ae08f7b53932dfac0` |
| [`035_link_claims.sql`](../../backend/db/migrations/035_link_claims.sql) | `link_claims` | `ea60a9a28313af10ba4102c5efe8930c7cab1fbae7b4162586ccc7d63f452377` |
| [`036_interface_entities.sql`](../../backend/db/migrations/036_interface_entities.sql) | `interface_entities` | `817dedb12f8af38a6700baa6067e6a9317f917c13019b71ddd6957484650e935` |
| [`037_vlan_entities.sql`](../../backend/db/migrations/037_vlan_entities.sql) | `vlan_entities` | `8d5571f7243f24e9b8e6615c4f0261108f9a7914363afa1d8c1436d3ffd22741` |
| [`038_osquery_evidence.sql`](../../backend/db/migrations/038_osquery_evidence.sql) | `osquery_packs`, `osquery_hosts`, `osquery_runs` | `2d59f28b5f0df863248f7e480ba13b68deebf466e965b8a285215a18170d19b7` |
| [`039_zeek_sensors.sql`](../../backend/db/migrations/039_zeek_sensors.sql) | `zeek_sensors`, `zeek_runs` | `3c1228adf30dbd1b26b2e69c963800dc2d34cf9c36fed650042c4913213b35df` |
| [`040_zeek_observations.sql`](../../backend/db/migrations/040_zeek_observations.sql) | `zeek_observations` | `88a275e451485919d937e9b69c0c1d8b4f162adba4c6216a33c36a9579999b2e` |
| [`041_osquery_agent_transport.sql`](../../backend/db/migrations/041_osquery_agent_transport.sql) | `osquery_agent_keys`, `osquery_agent_receipts` | `0f6d7a0332ccad46b6b606a04629b24f743f17206ed2f55c209746c8802bed8d` |
| [`042_zeek_sensor_transport.sql`](../../backend/db/migrations/042_zeek_sensor_transport.sql) | `zeek_sensor_keys`, `zeek_sensor_receipts` | `cca926fb1ad1a402e5a83cec14056812dd75880de4a3c16bc0e2299fedb1489b` |
| [`043_log_anomaly.sql`](../../backend/db/migrations/043_log_anomaly.sql) | No direct CREATE TABLE; inspect SQL changes | `cb79a8d557ff882b61c3ecc3e57f509be75fedba11e10c92fab1327d458b20ac` |

Runtime grant source: [`backend/db/runtime_grants.sql`](../../backend/db/runtime_grants.sql), SHA-256 `65ee051ff31db94c60aaad0bb22af13ce2736d71ee60fc10c6ed9d0e642ee5df`. Database startup/migration source: `ccad54d1bbafd15f7bebc9bd1cdb42539a4bca1828131d459d21c3976790881a`.

## Tables, relationships and indexes

### alerts

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `asset_id` | uuid | false | s | ((data ->> 'asset_id'::text))::uuid |
| `connector_id` | uuid | false | s | ((data ->> 'connector_id'::text))::uuid |
| `condition_key` | text | false | s | (data ->> 'condition_key'::text) |
| `occurrence_id` | text | false | s | (data ->> 'occurrence_id'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `alerts_asset_identity` / u | UNIQUE (workspace_id, id, asset_id) | false / false |
| `alerts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `alerts_version_check` / c | CHECK ((version > 0)) | false / false |
| `alerts_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `alerts_workspace_id_connector_id_condition_key_occurrence_i_key` / u | UNIQUE (workspace_id, connector_id, condition_key, occurrence_id) | false / false |
| `alerts_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `alerts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `alerts_asset_identity` | CREATE UNIQUE INDEX alerts_asset_identity ON public.alerts USING btree (workspace_id, id, asset_id) |
| `alerts_identity_lookup` | CREATE INDEX alerts_identity_lookup ON public.alerts USING gin (data jsonb_path_ops) |
| `alerts_pkey` | CREATE UNIQUE INDEX alerts_pkey ON public.alerts USING btree (workspace_id, id) |
| `alerts_scope_page` | CREATE INDEX alerts_scope_page ON public.alerts USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `alerts_state_page` | CREATE INDEX alerts_state_page ON public.alerts USING btree (workspace_id, ((data ->> 'state'::text)), id) |
| `alerts_workspace_id_connector_id_condition_key_occurrence_i_key` | CREATE UNIQUE INDEX alerts_workspace_id_connector_id_condition_key_occurrence_i_key ON public.alerts USING btree (workspace_id, connector_id, condition_key, occurrence_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### asset_service_links

Owner: Service context. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `asset_id` | uuid | false | s | ((data ->> 'asset_id'::text))::uuid |
| `service_id` | uuid | false | s | ((data ->> 'service_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `asset_service_links_check` / c | CHECK (COALESCE((((data ->> 'record_type'::text) = 'asset_service_link'::text) AND (asset_id IS NOT NULL) AND (service_id IS NOT NULL) AND ((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text, 'retired'::text]))), false)) | false / false |
| `asset_service_links_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `asset_service_links_version_check` / c | CHECK ((version > 0)) | false / false |
| `asset_service_links_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `asset_service_links_workspace_id_service_id_fkey` / f | FOREIGN KEY (workspace_id, service_id) REFERENCES services(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `asset_service_links_pkey` | CREATE UNIQUE INDEX asset_service_links_pkey ON public.asset_service_links USING btree (workspace_id, id) |
| `asset_service_live_pair` | CREATE UNIQUE INDEX asset_service_live_pair ON public.asset_service_links USING btree (workspace_id, asset_id, service_id) WHERE ((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text])) |
| `asset_services_page` | CREATE INDEX asset_services_page ON public.asset_service_links USING btree (workspace_id, asset_id, id) |
| `service_components_page` | CREATE INDEX service_components_page ON public.asset_service_links USING btree (workspace_id, service_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### assets

Owner: Inventory/collectors. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `source_id` | text | false | s | (data ->> 'source_id'::text) |
| `connector_id` | uuid | false | s | ((data ->> 'connector_id'::text))::uuid |
| `active_template_id` | uuid | false | s | (NULLIF(((data -> 'monitoring_profile'::text) ->> 'template_id'::text), ''::text))::uuid |
| `proposed_template_id` | uuid | false | s | (NULLIF(((data -> 'monitoring_profile_candidate'::text) ->> 'template_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `asset_active_template_workspace_fk` / f | FOREIGN KEY (workspace_id, active_template_id) REFERENCES monitoring_templates(workspace_id, id) | false / false |
| `asset_proposed_template_workspace_fk` / f | FOREIGN KEY (workspace_id, proposed_template_id) REFERENCES monitoring_templates(workspace_id, id) | false / false |
| `assets_connector_identity` / u | UNIQUE (workspace_id, id, connector_id) | false / false |
| `assets_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `assets_version_check` / c | CHECK ((version > 0)) | false / false |
| `assets_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `assets_workspace_id_connector_id_source_id_key` / u | UNIQUE (workspace_id, connector_id, source_id) | false / false |
| `assets_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `asset_inventory_snapshot_retention` | CREATE INDEX asset_inventory_snapshot_retention ON public.assets USING btree (workspace_id, ((data ->> 'inventory_snapshot_id'::text))) |
| `asset_snapshot_retention` | CREATE INDEX asset_snapshot_retention ON public.assets USING btree (workspace_id, ((data ->> 'snapshot_id'::text))) |
| `assets_connector_identity` | CREATE UNIQUE INDEX assets_connector_identity ON public.assets USING btree (workspace_id, id, connector_id) |
| `assets_identity_lookup` | CREATE INDEX assets_identity_lookup ON public.assets USING gin (data jsonb_path_ops) |
| `assets_pkey` | CREATE UNIQUE INDEX assets_pkey ON public.assets USING btree (workspace_id, id) |
| `assets_scope_page` | CREATE INDEX assets_scope_page ON public.assets USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `assets_state_page` | CREATE INDEX assets_state_page ON public.assets USING btree (workspace_id, ((data ->> 'state'::text)), id) |
| `assets_workspace_id_connector_id_source_id_key` | CREATE UNIQUE INDEX assets_workspace_id_connector_id_source_id_key ON public.assets USING btree (workspace_id, connector_id, source_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### audit_records

Owner: Audit/mutations/UI stream. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `actor` | text | true | — | — |
| `action` | text | true | — | — |
| `resource_id` | text | true | — | — |
| `data` | jsonb | true | — | '{}'::jsonb |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `audit_records_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `audit_records_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `audit_records_pkey` | CREATE UNIQUE INDEX audit_records_pkey ON public.audit_records USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### check_observations

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `asset_id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `check_key` | text | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `check_observations_check_key_check` / c | CHECK (((length(check_key) >= 1) AND (length(check_key) <= 256))) | false / false |
| `check_observations_pkey` / p | PRIMARY KEY (workspace_id, asset_id, check_key) | false / false |
| `check_observations_workspace_id_asset_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |

| Index | Definition |
| --- | --- |
| `check_observations_pkey` | CREATE UNIQUE INDEX check_observations_pkey ON public.check_observations USING btree (workspace_id, asset_id, check_key) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### connector_credentials

Owner: Inventory/collectors. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `connector_id` | uuid | true | — | — |
| `workspace_id` | uuid | true | — | — |
| `token_hash` | text | true | — | — |
| `active` | boolean | true | — | true |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `connector_credentials_pkey` / p | PRIMARY KEY (connector_id) | false / false |
| `connector_credentials_workspace_fk` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `connector_credentials_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `connector_credentials_pkey` | CREATE UNIQUE INDEX connector_credentials_pkey ON public.connector_credentials USING btree (connector_id) |

### connectors

Owner: Inventory/collectors. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `connectors_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `connectors_version_check` / c | CHECK ((version > 0)) | false / false |
| `connectors_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `connector_snapshot_retention` | CREATE INDEX connector_snapshot_retention ON public.connectors USING btree (workspace_id, ((data ->> 'inventory_snapshot_id'::text))) |
| `connectors_pkey` | CREATE UNIQUE INDEX connectors_pkey ON public.connectors USING btree (workspace_id, id) |
| `connectors_scope_page` | CREATE INDEX connectors_scope_page ON public.connectors USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `connectors_state_page` | CREATE INDEX connectors_state_page ON public.connectors USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### coverage_alarm_state

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `asset_id` | uuid | true | — | — |
| `check_key` | text | true | — | — |
| `data` | jsonb | true | — | — |
| `alert_id` | uuid | false | s | ((data ->> 'alert_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `coverage_alarm_state_check_key_check` / c | CHECK (((length(check_key) >= 1) AND (length(check_key) <= 256))) | false / false |
| `coverage_alarm_state_pkey` / p | PRIMARY KEY (workspace_id, asset_id, check_key) | false / false |
| `coverage_alarm_state_workspace_id_alert_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, alert_id, asset_id) REFERENCES alerts(workspace_id, id, asset_id) | false / false |
| `coverage_alarm_state_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `coverage_alarm_state_pkey` | CREATE UNIQUE INDEX coverage_alarm_state_pkey ON public.coverage_alarm_state USING btree (workspace_id, asset_id, check_key) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### coverage_due_metadata

Owner: Monitoring/coverage. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `asset_id` | uuid | true | — | — |
| `due_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `coverage_due_metadata_pkey` / p | PRIMARY KEY (workspace_id, asset_id) | false / false |
| `coverage_due_metadata_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `coverage_due_metadata_pkey` | CREATE UNIQUE INDEX coverage_due_metadata_pkey ON public.coverage_due_metadata USING btree (workspace_id, asset_id) |
| `coverage_due_queue` | CREATE INDEX coverage_due_queue ON public.coverage_due_metadata USING btree (due_at, workspace_id, asset_id) |

### deletion_ledger

Owner: Retention/holds. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `run_id` | uuid | true | — | — |
| `sequence` | bigint | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `deletion_ledger_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `deletion_ledger_sequence_check` / c | CHECK ((sequence > 0)) | false / false |
| `deletion_ledger_workspace_id_run_id_fkey` / f | FOREIGN KEY (workspace_id, run_id) REFERENCES retention_runs(workspace_id, id) | false / false |
| `deletion_ledger_workspace_id_run_id_key` / u | UNIQUE (workspace_id, run_id) | false / false |
| `deletion_ledger_workspace_id_sequence_key` / u | UNIQUE (workspace_id, sequence) | false / false |

| Index | Definition |
| --- | --- |
| `deletion_ledger_pkey` | CREATE UNIQUE INDEX deletion_ledger_pkey ON public.deletion_ledger USING btree (workspace_id, id) |
| `deletion_ledger_workspace_id_run_id_key` | CREATE UNIQUE INDEX deletion_ledger_workspace_id_run_id_key ON public.deletion_ledger USING btree (workspace_id, run_id) |
| `deletion_ledger_workspace_id_sequence_key` | CREATE UNIQUE INDEX deletion_ledger_workspace_id_sequence_key ON public.deletion_ledger USING btree (workspace_id, sequence) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### discovery_plans

Owner: Discovery/SNMP. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `requested_by` | uuid | true | s | ((data ->> 'requested_by'::text))::uuid |
| `approved_by` | uuid | false | s | ((data ->> 'approved_by'::text))::uuid |
| `connector_id` | uuid | false | s | ((data ->> 'connector_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `discovery_plans_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `discovery_plans_check1` / c | CHECK ((((data ->> 'state'::text) <> 'approved'::text) OR ((approved_by IS NOT NULL) AND (connector_id IS NOT NULL) AND (approved_by <> requested_by) AND (data ? 'expires_at'::text)))) | false / false |
| `discovery_plans_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text, 'revoked'::text])))) | false / false |
| `discovery_plans_data_check1` / c | CHECK (((jsonb_typeof((data -> 'config'::text)) = 'object'::text) AND (jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND ((length(btrim((data ->> 'site'::text))) >= 1) AND (length(btrim((data ->> 'site'::text))) <= 128)))) | false / false |
| `discovery_plans_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'name'::text, 'site'::text, 'reason'::text, 'config'::text, 'config_hash'::text, 'requested_by'::text, 'state'::text, 'validity_minutes'::text])) | false / false |
| `discovery_plans_data_check3` / c | CHECK (((length((data ->> 'config_hash'::text)) = 64) AND ((((data ->> 'validity_minutes'::text))::integer >= 1) AND (((data ->> 'validity_minutes'::text))::integer <= 1440)))) | false / false |
| `discovery_plans_data_check4` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `discovery_plans_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `discovery_plans_version_check` / c | CHECK ((version > 0)) | false / false |
| `discovery_plans_workspace_id_approved_by_fkey` / f | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) | false / false |
| `discovery_plans_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `discovery_plans_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `discovery_plans_workspace_id_requested_by_fkey` / f | FOREIGN KEY (workspace_id, requested_by) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `discovery_plan_scope` | CREATE INDEX discovery_plan_scope ON public.discovery_plans USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text)), id) |
| `discovery_plans_pkey` | CREATE UNIQUE INDEX discovery_plans_pkey ON public.discovery_plans USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### discovery_runs

Owner: Discovery/SNMP. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `plan_id` | uuid | true | s | ((data ->> 'plan_id'::text))::uuid |
| `requester_id` | uuid | true | s | ((data ->> 'requested_by'::text))::uuid |
| `connector_id` | uuid | true | s | ((data ->> 'connector_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `discovery_runs_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `discovery_runs_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'state'::text) = ANY (ARRAY['running'::text, 'completed'::text, 'interrupted'::text, 'authorization_changed'::text, 'failed'::text])))) | false / false |
| `discovery_runs_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'plan_id'::text, 'site'::text, 'config'::text, 'config_hash'::text, 'requested_by'::text, 'state'::text, 'lease_until'::text, 'generation'::text, 'snapshot_id'::text, 'plan_version'::text])) | false / false |
| `discovery_runs_data_check2` / c | CHECK (((length((data ->> 'config_hash'::text)) = 64) AND (jsonb_typeof((data -> 'config'::text)) = 'object'::text) AND (((data ->> 'generation'::text))::bigint = 1))) | false / false |
| `discovery_runs_data_check3` / c | CHECK ((octet_length((data)::text) <= 131072)) | false / false |
| `discovery_runs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `discovery_runs_version_check` / c | CHECK ((version > 0)) | false / false |
| `discovery_runs_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `discovery_runs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `discovery_runs_workspace_id_plan_id_fkey` / f | FOREIGN KEY (workspace_id, plan_id) REFERENCES discovery_plans(workspace_id, id) | false / false |
| `discovery_runs_workspace_id_requester_id_fkey` / f | FOREIGN KEY (workspace_id, requester_id) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `discovery_run_active` | CREATE INDEX discovery_run_active ON public.discovery_runs USING btree (workspace_id, ((data ->> 'state'::text)), ((data ->> 'lease_until'::text))) |
| `discovery_run_plan` | CREATE INDEX discovery_run_plan ON public.discovery_runs USING btree (workspace_id, plan_id, id) |
| `discovery_runs_pkey` | CREATE UNIQUE INDEX discovery_runs_pkey ON public.discovery_runs USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### event_receipts

Owner: Event scheduling. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `source_event_id` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `event` | jsonb | true | — | — |
| `status` | text | true | — | — |
| `reason` | text | true | — | ''::text |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `event_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `event_receipts_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `event_receipts_workspace_id_connector_id_source_event_id_key` / u | UNIQUE (workspace_id, connector_id, source_event_id) | false / false |
| `event_receipts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `event_receipts_pkey` | CREATE UNIQUE INDEX event_receipts_pkey ON public.event_receipts USING btree (workspace_id, id) |
| `event_receipts_workspace_id_connector_id_source_event_id_key` | CREATE UNIQUE INDEX event_receipts_workspace_id_connector_id_source_event_id_key ON public.event_receipts USING btree (workspace_id, connector_id, source_event_id) |
| `receipts_quarantine` | CREATE INDEX receipts_quarantine ON public.event_receipts USING btree (workspace_id, status, created_at, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### evidence_checkpoints

Owner: Installation/recovery/schema. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `payload_hash` | text | true | — | — |
| `source_cursor` | bigint | true | — | — |
| `captured_at` | timestamp with time zone | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `evidence_checkpoints_check` / c | CHECK (((((data -> 'payload'::text) ->> 'capture_id'::text) IS NOT NULL) AND (((data -> 'payload'::text) ->> 'capture_id'::text) = (id)::text))) | false / false |
| `evidence_checkpoints_check1` / c | CHECK ((((data ->> 'payload_sha256'::text) IS NOT NULL) AND ((data ->> 'payload_sha256'::text) = payload_hash))) | false / false |
| `evidence_checkpoints_check2` / c | CHECK ((((((data -> 'payload'::text) -> 'workspace'::text) ->> 'id'::text) IS NOT NULL) AND ((((data -> 'payload'::text) -> 'workspace'::text) ->> 'id'::text) = (workspace_id)::text))) | false / false |
| `evidence_checkpoints_data_check` / c | CHECK ((((data ->> 'kind'::text) IS NOT NULL) AND ((data ->> 'kind'::text) = 'noc.retention-source'::text))) | false / false |
| `evidence_checkpoints_payload_hash_check` / c | CHECK ((payload_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `evidence_checkpoints_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `evidence_checkpoints_source_cursor_check` / c | CHECK ((source_cursor >= 0)) | false / false |
| `evidence_checkpoints_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `evidence_checkpoint_history` | CREATE INDEX evidence_checkpoint_history ON public.evidence_checkpoints USING btree (workspace_id, captured_at DESC, id) |
| `evidence_checkpoints_pkey` | CREATE UNIQUE INDEX evidence_checkpoints_pkey ON public.evidence_checkpoints USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### flow_records

Owner: Network flows. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `record_key` | text | true | — | — |
| `definition_hash` | text | true | — | — |
| `site` | text | true | — | — |
| `end_ms` | bigint | true | — | — |
| `received_at` | timestamp with time zone | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `flow_records_data_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND (octet_length((data)::text) <= 8192))) | false / false |
| `flow_records_definition_hash_check` / c | CHECK ((length(definition_hash) = 64)) | false / false |
| `flow_records_pkey` / p | PRIMARY KEY (workspace_id, connector_id, record_key) | false / false |
| `flow_records_record_key_check` / c | CHECK ((length(record_key) = 64)) | false / false |
| `flow_records_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `flow_records_pkey` | CREATE UNIQUE INDEX flow_records_pkey ON public.flow_records USING btree (workspace_id, connector_id, record_key) |
| `flow_window` | CREATE INDEX flow_window ON public.flow_records USING btree (workspace_id, connector_id, definition_hash, end_ms, record_key) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### gateway_callbacks

Owner: Paging/on-call. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `gateway` | text | true | — | — |
| `callback_id` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `response` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `gateway_callbacks_callback_id_check` / c | CHECK (((length(callback_id) >= 1) AND (length(callback_id) <= 128))) | false / false |
| `gateway_callbacks_gateway_check` / c | CHECK ((gateway = ANY (ARRAY['primary'::text, 'fallback'::text]))) | false / false |
| `gateway_callbacks_pkey` / p | PRIMARY KEY (workspace_id, gateway, callback_id) | false / false |
| `gateway_callbacks_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `gateway_callbacks_pkey` | CREATE UNIQUE INDEX gateway_callbacks_pkey ON public.gateway_callbacks USING btree (workspace_id, gateway, callback_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### handovers

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `handovers_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `handovers_version_check` / c | CHECK ((version > 0)) | false / false |
| `handovers_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `handovers_pkey` | CREATE UNIQUE INDEX handovers_pkey ON public.handovers USING btree (workspace_id, id) |
| `handovers_scope_page` | CREATE INDEX handovers_scope_page ON public.handovers USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `handovers_state_page` | CREATE INDEX handovers_state_page ON public.handovers USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### incident_coordination_entries

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `incident_id` | uuid | true | — | — |
| `incident_version` | bigint | true | — | — |
| `actor_id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `incident_coordination_entries_actor_id_fkey` / f | FOREIGN KEY (actor_id) REFERENCES users(id) | false / false |
| `incident_coordination_entries_data_check` / c | CHECK ((((data ->> 'audience'::text) IS NOT NULL) AND ((data ->> 'audience'::text) = ANY (ARRAY['operational'::text, 'restricted'::text])))) | false / false |
| `incident_coordination_entries_incident_version_check` / c | CHECK ((incident_version > 0)) | false / false |
| `incident_coordination_entries_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `incident_coordination_entries_workspace_id_incident_id_fkey` / f | FOREIGN KEY (workspace_id, incident_id) REFERENCES incidents(workspace_id, id) | false / false |
| `incident_coordination_entries_workspace_id_incident_id_inci_key` / u | UNIQUE (workspace_id, incident_id, incident_version) | false / false |

| Index | Definition |
| --- | --- |
| `incident_coordination_entries_pkey` | CREATE UNIQUE INDEX incident_coordination_entries_pkey ON public.incident_coordination_entries USING btree (workspace_id, id) |
| `incident_coordination_entries_workspace_id_incident_id_inci_key` | CREATE UNIQUE INDEX incident_coordination_entries_workspace_id_incident_id_inci_key ON public.incident_coordination_entries USING btree (workspace_id, incident_id, incident_version) |
| `incident_coordination_history` | CREATE INDEX incident_coordination_history ON public.incident_coordination_entries USING btree (workspace_id, incident_id, incident_version DESC) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### incident_links

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `incident_id` | uuid | false | s | ((data ->> 'incident_id'::text))::uuid |
| `alert_id` | uuid | false | s |  CASE     WHEN ((data ->> 'link_kind'::text) = 'alert'::text) THEN ((data ->> 'target_id'::text))::uuid     ELSE NULL::uuid END |
| `related_incident_id` | uuid | false | s |  CASE     WHEN ((data ->> 'link_kind'::text) = 'incident'::text) THEN ((data ->> 'target_id'::text))::uuid     ELSE NULL::uuid END |
| `problem_id` | uuid | false | s |  CASE     WHEN ((data ->> 'link_kind'::text) = 'problem'::text) THEN ((data ->> 'target_id'::text))::uuid     ELSE NULL::uuid END |
| `target_key` | text | false | s |  CASE     WHEN ((data ->> 'link_kind'::text) = 'incident'::text) THEN ((('incident:'::text \|\| LEAST((data ->> 'incident_id'::text), (data ->> 'target_id'::text))) \|\| ':'::text) \|\| GREATEST((data ->> 'incident_id'::text), (data ->> 'target_id'::text)))     WHEN ((data ->> 'link_kind'::text) = ANY (ARRAY['change'::text, 'carrier'::text])) THEN (((((((data ->> 'link_kind'::text) \|\| ':'::text) \|\| (data ->> 'incident_id'::text)) \|\| ':'::text) \|\| (data ->> 'system_ref'::text)) \|\| ':'::text) \|\| (data ->> 'record_ref'::text))     ELSE (((((data ->> 'link_kind'::text) \|\| ':'::text) \|\| (data ->> 'incident_id'::text)) \|\| ':'::text) \|\| (data ->> 'target_id'::text)) END |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `incident_links_check` / c | CHECK (COALESCE((((data ->> 'link_kind'::text) = ANY (ARRAY['alert'::text, 'incident'::text, 'problem'::text, 'change'::text, 'carrier'::text])) AND ((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'retired'::text])) AND ((data ->> 'audience'::text) = ANY (ARRAY['operational'::text, 'restricted'::text])) AND (incident_id IS NOT NULL) AND (target_key IS NOT NULL) AND (((data ->> 'id'::text))::uuid = id) AND (((data ->> 'version'::text))::bigint = version)), false)) | false / false |
| `incident_links_check1` / c | CHECK (((related_incident_id IS NULL) OR (related_incident_id <> incident_id))) | false / false |
| `incident_links_data_check` / c | CHECK ( CASE     WHEN ((data ->> 'link_kind'::text) = ANY (ARRAY['change'::text, 'carrier'::text])) THEN (COALESCE((((length((data ->> 'system_ref'::text)) >= 1) AND (length((data ->> 'system_ref'::text)) <= 256)) AND ((length((data ->> 'record_ref'::text)) >= 1) AND (length((data ->> 'record_ref'::text)) <= 256))), false) AND (NOT (data ? 'target_id'::text)))     ELSE (COALESCE((length((data ->> 'target_id'::text)) > 0), false) AND (NOT (data ? 'system_ref'::text)) AND (NOT (data ? 'record_ref'::text))) END) | false / false |
| `incident_links_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `incident_links_version_check` / c | CHECK ((version > 0)) | false / false |
| `incident_links_workspace_id_alert_id_fkey` / f | FOREIGN KEY (workspace_id, alert_id) REFERENCES alerts(workspace_id, id) | false / false |
| `incident_links_workspace_id_incident_id_fkey` / f | FOREIGN KEY (workspace_id, incident_id) REFERENCES incidents(workspace_id, id) | false / false |
| `incident_links_workspace_id_problem_id_fkey` / f | FOREIGN KEY (workspace_id, problem_id) REFERENCES problems(workspace_id, id) | false / false |
| `incident_links_workspace_id_related_incident_id_fkey` / f | FOREIGN KEY (workspace_id, related_incident_id) REFERENCES incidents(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `incident_links_parent` | CREATE INDEX incident_links_parent ON public.incident_links USING btree (workspace_id, incident_id, id) |
| `incident_links_pkey` | CREATE UNIQUE INDEX incident_links_pkey ON public.incident_links USING btree (workspace_id, id) |
| `incident_links_related` | CREATE INDEX incident_links_related ON public.incident_links USING btree (workspace_id, related_incident_id, id) WHERE (related_incident_id IS NOT NULL) |
| `incident_live_link` | CREATE UNIQUE INDEX incident_live_link ON public.incident_links USING btree (workspace_id, target_key) WHERE ((data ->> 'state'::text) = 'active'::text) |
| `problem_incidents` | CREATE INDEX problem_incidents ON public.incident_links USING btree (workspace_id, problem_id, id) WHERE (problem_id IS NOT NULL) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### incident_updates

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `incident_id` | uuid | true | — | — |
| `author` | text | true | — | — |
| `audience` | text | true | — | — |
| `body` | text | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `incident_updates_audience_check` / c | CHECK ((audience = ANY (ARRAY['operational'::text, 'restricted'::text]))) | false / false |
| `incident_updates_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `incident_updates_workspace_id_incident_id_fkey` / f | FOREIGN KEY (workspace_id, incident_id) REFERENCES incidents(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `incident_updates_pkey` | CREATE UNIQUE INDEX incident_updates_pkey ON public.incident_updates USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### incident_workstreams

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `incident_id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `lead_user_id` | uuid | false | s | ((data ->> 'lead_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `incident_workstreams_check` / c | CHECK ((((data ->> 'incident_id'::text) IS NOT NULL) AND ((data ->> 'incident_id'::text) = (incident_id)::text))) | false / false |
| `incident_workstreams_data_check` / c | CHECK ((((data ->> 'kind'::text) IS NOT NULL) AND ((data ->> 'kind'::text) = ANY (ARRAY['technical'::text, 'corrective'::text, 'review'::text])))) | false / false |
| `incident_workstreams_data_check1` / c | CHECK ((((data ->> 'state'::text) IS NOT NULL) AND ((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'done'::text, 'cancelled'::text])))) | false / false |
| `incident_workstreams_lead_user_id_check` / c | CHECK ((lead_user_id IS NOT NULL)) | false / false |
| `incident_workstreams_lead_user_id_workspace_id_fkey` / f | FOREIGN KEY (lead_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `incident_workstreams_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `incident_workstreams_version_check` / c | CHECK ((version > 0)) | false / false |
| `incident_workstreams_workspace_id_incident_id_fkey` / f | FOREIGN KEY (workspace_id, incident_id) REFERENCES incidents(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `incident_workstreams_incident` | CREATE INDEX incident_workstreams_incident ON public.incident_workstreams USING btree (workspace_id, incident_id, id) |
| `incident_workstreams_pkey` | CREATE UNIQUE INDEX incident_workstreams_pkey ON public.incident_workstreams USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### incidents

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `alert_id` | uuid | false | s | ((data ->> 'alert_id'::text))::uuid |
| `commander_user_id` | uuid | false | s | (((data -> 'major'::text) ->> 'commander_id'::text))::uuid |
| `communications_user_id` | uuid | false | s | (((data -> 'major'::text) ->> 'communications_lead_id'::text))::uuid |
| `review_user_id` | uuid | false | s | (((data -> 'major'::text) ->> 'review_owner_id'::text))::uuid |
| `assessed_service_id` | uuid | false | s | (NULLIF(((data -> 'priority_assessment'::text) ->> 'service_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `incident_assessed_service_workspace` / f | FOREIGN KEY (workspace_id, assessed_service_id) REFERENCES services(workspace_id, id) | false / false |
| `incident_command_memberships` / f | FOREIGN KEY (commander_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `incident_command_roles_distinct` / c | CHECK (((commander_user_id IS NULL) OR (communications_user_id IS NULL) OR (commander_user_id <> communications_user_id))) | false / false |
| `incident_communications_memberships` / f | FOREIGN KEY (communications_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `incident_review_memberships` / f | FOREIGN KEY (review_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `incidents_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `incidents_version_check` / c | CHECK ((version > 0)) | false / false |
| `incidents_workspace_id_alert_id_fkey` / f | FOREIGN KEY (workspace_id, alert_id) REFERENCES alerts(workspace_id, id) | false / false |
| `incidents_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `incidents_pkey` | CREATE UNIQUE INDEX incidents_pkey ON public.incidents USING btree (workspace_id, id) |
| `incidents_scope_page` | CREATE INDEX incidents_scope_page ON public.incidents USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `incidents_state_page` | CREATE INDEX incidents_state_page ON public.incidents USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### installation_identity

Owner: Installation/recovery/schema. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `singleton` | boolean | true | — | true |
| `id` | uuid | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `installation_identity_id_key` / u | UNIQUE (id) | false / false |
| `installation_identity_pkey` / p | PRIMARY KEY (singleton) | false / false |
| `installation_identity_singleton_check` / c | CHECK (singleton) | false / false |

| Index | Definition |
| --- | --- |
| `installation_identity_id_key` | CREATE UNIQUE INDEX installation_identity_id_key ON public.installation_identity USING btree (id) |
| `installation_identity_pkey` | CREATE UNIQUE INDEX installation_identity_pkey ON public.installation_identity USING btree (singleton) |

### installation_recovery

Owner: Installation/recovery/schema. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `singleton` | boolean | true | — | true |
| `state` | text | true | — | 'normal'::text |
| `recovery_id` | uuid | false | — | — |
| `installation_id` | uuid | false | — | — |
| `checkpoint_hash` | text | false | — | — |
| `workspace_id` | uuid | false | — | — |
| `reason` | text | false | — | — |
| `started_at` | timestamp with time zone | false | — | — |
| `receipt` | jsonb | false | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `installation_recovery_check` / c | CHECK ((((state = 'normal'::text) AND (recovery_id IS NULL) AND (checkpoint_hash IS NULL) AND (receipt IS NULL)) OR ((state = 'quarantined'::text) AND (recovery_id IS NOT NULL) AND (installation_id IS NOT NULL) AND (workspace_id IS NOT NULL) AND (checkpoint_hash IS NOT NULL) AND (checkpoint_hash ~ '^[a-f0-9]{64}$'::text) AND ((length(TRIM(BOTH FROM reason)) >= 1) AND (length(TRIM(BOTH FROM reason)) <= 4000)) AND (started_at IS NOT NULL) AND (receipt IS NOT NULL)))) | false / false |
| `installation_recovery_installation_id_fkey` / f | FOREIGN KEY (installation_id) REFERENCES installation_identity(id) | false / false |
| `installation_recovery_pkey` / p | PRIMARY KEY (singleton) | false / false |
| `installation_recovery_recovery_id_key` / u | UNIQUE (recovery_id) | false / false |
| `installation_recovery_singleton_check` / c | CHECK (singleton) | false / false |
| `installation_recovery_state_check` / c | CHECK ((state = ANY (ARRAY['normal'::text, 'quarantined'::text]))) | false / false |
| `installation_recovery_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `installation_recovery_pkey` | CREATE UNIQUE INDEX installation_recovery_pkey ON public.installation_recovery USING btree (singleton) |
| `installation_recovery_recovery_id_key` | CREATE UNIQUE INDEX installation_recovery_recovery_id_key ON public.installation_recovery USING btree (recovery_id) |

### interface_entities

Owner: Topology/network entities. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `interface_entities_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `interface_entities_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'interface_entity'::text))) | false / false |
| `interface_entities_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'retracted'::text]))) | false / false |
| `interface_entities_data_check10` / c | CHECK ((((data ->> 'source'::text) = 'manual'::text) OR ((length(btrim((data ->> 'source_ref'::text))) >= 1) AND (length(btrim((data ->> 'source_ref'::text))) <= 128)))) | false / false |
| `interface_entities_data_check11` / c | CHECK (((length((data ->> 'source_ref'::text)) <= 128) AND (length((data ->> 'reason'::text)) <= 4000))) | false / false |
| `interface_entities_data_check12` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `interface_entities_data_check13` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `interface_entities_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'name'::text, 'device'::text, 'if_index'::text, 'if_name'::text, 'source'::text, 'source_ref'::text, 'observed_at'::text, 'state'::text, 'reason'::text])) | false / false |
| `interface_entities_data_check3` / c | CHECK (((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 128))) | false / false |
| `interface_entities_data_check4` / c | CHECK (((length(btrim((data ->> 'device'::text))) >= 1) AND (length(btrim((data ->> 'device'::text))) <= 128))) | false / false |
| `interface_entities_data_check5` / c | CHECK ((length((data ->> 'if_name'::text)) <= 255)) | false / false |
| `interface_entities_data_check6` / c | CHECK ((jsonb_typeof((data -> 'if_index'::text)) = ANY (ARRAY['null'::text, 'number'::text]))) | false / false |
| `interface_entities_data_check7` / c | CHECK ((((data -> 'if_index'::text) IS NULL) OR ((data -> 'if_index'::text) = 'null'::jsonb) OR ((((data ->> 'if_index'::text))::integer >= 1) AND (((data ->> 'if_index'::text))::integer <= 2147483647)))) | false / false |
| `interface_entities_data_check8` / c | CHECK (((NOT (((data -> 'if_index'::text) IS NULL) OR ((data -> 'if_index'::text) = 'null'::jsonb))) OR (length((data ->> 'if_name'::text)) > 0))) | false / false |
| `interface_entities_data_check9` / c | CHECK (((data ->> 'source'::text) = ANY (ARRAY['manual'::text, 'snmp_run'::text, 'lldp_observer'::text]))) | false / false |
| `interface_entities_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `interface_entities_version_check` / c | CHECK ((version > 0)) | false / false |
| `interface_entities_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `interface_entities_pkey` | CREATE UNIQUE INDEX interface_entities_pkey ON public.interface_entities USING btree (workspace_id, id) |
| `interface_entity_scope` | CREATE INDEX interface_entity_scope ON public.interface_entities USING btree (workspace_id, state, id) |

### inventory_batches

Owner: Inventory/collectors. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `snapshot_id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `batch_index` | integer | true | — | — |
| `payload_hash` | text | true | — | — |
| `items` | jsonb | true | — | — |
| `compacted_at` | timestamp with time zone | false | — | — |
| `cleanup_run_id` | uuid | false | — | — |
| `original_item_count` | integer | false | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `inventory_batches_batch_index_check` / c | CHECK (((batch_index >= 0) AND (batch_index <= 249))) | false / false |
| `inventory_batches_items_check` / c | CHECK (((jsonb_typeof(items) = 'array'::text) AND (jsonb_array_length(items) <= 100))) | false / false |
| `inventory_batches_pkey` / p | PRIMARY KEY (workspace_id, snapshot_id, batch_index) | false / false |
| `inventory_batches_workspace_id_snapshot_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, snapshot_id, connector_id) REFERENCES inventory_snapshots(workspace_id, id, connector_id) | false / false |
| `inventory_cleanup_run_fk` / f | FOREIGN KEY (workspace_id, cleanup_run_id) REFERENCES retention_runs(workspace_id, id) | false / false |
| `inventory_compaction_shape` / c | CHECK ((((compacted_at IS NULL) AND (cleanup_run_id IS NULL) AND (original_item_count IS NULL)) OR ((compacted_at IS NOT NULL) AND (cleanup_run_id IS NOT NULL) AND ((original_item_count >= 0) AND (original_item_count <= 100)) AND (items = '[]'::jsonb)))) | false / false |

| Index | Definition |
| --- | --- |
| `inventory_batches_pkey` | CREATE UNIQUE INDEX inventory_batches_pkey ON public.inventory_batches USING btree (workspace_id, snapshot_id, batch_index) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### inventory_candidates

Owner: Inventory/collectors. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `connector_id` | uuid | true | s | ((data ->> 'connector_id'::text))::uuid |
| `source_id` | text | true | s | (data ->> 'source_id'::text) |
| `asset_id` | uuid | false | s | ((data ->> 'asset_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `inventory_candidates_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `inventory_candidates_version_check` / c | CHECK ((version > 0)) | false / false |
| `inventory_candidates_workspace_id_asset_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |
| `inventory_candidates_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `inventory_candidates_workspace_id_connector_id_source_id_key` / u | UNIQUE (workspace_id, connector_id, source_id) | false / false |
| `inventory_candidates_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `inventory_candidate_snapshot_retention` | CREATE INDEX inventory_candidate_snapshot_retention ON public.inventory_candidates USING btree (workspace_id, ((data ->> 'snapshot_id'::text))) |
| `inventory_candidates_pkey` | CREATE UNIQUE INDEX inventory_candidates_pkey ON public.inventory_candidates USING btree (workspace_id, id) |
| `inventory_candidates_scope_page` | CREATE INDEX inventory_candidates_scope_page ON public.inventory_candidates USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `inventory_candidates_source_lookup` | CREATE INDEX inventory_candidates_source_lookup ON public.inventory_candidates USING gin (data jsonb_path_ops) |
| `inventory_candidates_state_page` | CREATE INDEX inventory_candidates_state_page ON public.inventory_candidates USING btree (workspace_id, ((data ->> 'state'::text)), id) |
| `inventory_candidates_workspace_id_connector_id_source_id_key` | CREATE UNIQUE INDEX inventory_candidates_workspace_id_connector_id_source_id_key ON public.inventory_candidates USING btree (workspace_id, connector_id, source_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### inventory_snapshots

Owner: Inventory/collectors. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `scope_hash` | text | true | — | — |
| `observed_at` | text | true | — | — |
| `expected_count` | integer | true | — | — |
| `state` | text | true | — | 'collecting'::text |
| `created_at` | timestamp with time zone | true | — | now() |
| `completed_at` | timestamp with time zone | false | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `inventory_snapshots_expected_count_check` / c | CHECK (((expected_count >= 0) AND (expected_count <= 25000))) | false / false |
| `inventory_snapshots_observed_at_check` / c | CHECK (((length(observed_at) >= 1) AND (length(observed_at) <= 40))) | false / false |
| `inventory_snapshots_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `inventory_snapshots_state_check` / c | CHECK ((state = ANY (ARRAY['collecting'::text, 'completed'::text, 'stale'::text, 'abandoned'::text]))) | false / false |
| `inventory_snapshots_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `inventory_snapshots_workspace_id_id_connector_id_key` / u | UNIQUE (workspace_id, id, connector_id) | false / false |

| Index | Definition |
| --- | --- |
| `inventory_compaction_candidates` | CREATE INDEX inventory_compaction_candidates ON public.inventory_snapshots USING btree (workspace_id, completed_at, id) WHERE (state <> 'collecting'::text) |
| `inventory_snapshots_history` | CREATE INDEX inventory_snapshots_history ON public.inventory_snapshots USING btree (workspace_id, connector_id, created_at DESC, id) |
| `inventory_snapshots_pending` | CREATE INDEX inventory_snapshots_pending ON public.inventory_snapshots USING btree (workspace_id, connector_id, state) |
| `inventory_snapshots_pkey` | CREATE UNIQUE INDEX inventory_snapshots_pkey ON public.inventory_snapshots USING btree (workspace_id, id) |
| `inventory_snapshots_workspace_id_id_connector_id_key` | CREATE UNIQUE INDEX inventory_snapshots_workspace_id_id_connector_id_key ON public.inventory_snapshots USING btree (workspace_id, id, connector_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### job_ready_metadata

Owner: Event scheduling. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `job_id` | uuid | true | — | — |
| `due_at` | timestamp with time zone | true | — | — |
| `accepted_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `job_ready_metadata_pkey` / p | PRIMARY KEY (workspace_id, job_id) | false / false |
| `job_ready_metadata_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `ready_job_workspace_fk` / f | FOREIGN KEY (workspace_id, job_id) REFERENCES jobs(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `job_admission_age` | CREATE INDEX job_admission_age ON public.job_ready_metadata USING btree (accepted_at, workspace_id) |
| `job_ready_metadata_pkey` | CREATE UNIQUE INDEX job_ready_metadata_pkey ON public.job_ready_metadata USING btree (workspace_id, job_id) |
| `jobs_due` | CREATE INDEX jobs_due ON public.job_ready_metadata USING btree (due_at, workspace_id) |

### jobs

Owner: Event scheduling. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `receipt_id` | uuid | true | — | — |
| `state` | text | true | — | 'pending'::text |
| `owner` | text | true | — | ''::text |
| `generation` | bigint | true | — | 0 |
| `lease_until` | timestamp with time zone | false | — | — |
| `due_at` | timestamp with time zone | true | — | now() |
| `attempts` | integer | true | — | 0 |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `jobs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `jobs_workspace_id_receipt_id_fkey` / f | FOREIGN KEY (workspace_id, receipt_id) REFERENCES event_receipts(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `jobs_pkey` | CREATE UNIQUE INDEX jobs_pkey ON public.jobs USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### link_claims

Owner: Topology/network entities. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `kind` | text | true | s | (data ->> 'kind'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `link_claims_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `link_claims_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'link_claim'::text))) | false / false |
| `link_claims_data_check1` / c | CHECK ((((data ->> 'kind'::text) = ANY (ARRAY['cable'::text, 'circuit'::text])) AND ((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'retracted'::text])))) | false / false |
| `link_claims_data_check10` / c | CHECK ((((data -> 'endpoint_a'::text) ?& ARRAY['device'::text, 'if_index'::text, 'if_name'::text]) AND ((data -> 'endpoint_b'::text) ?& ARRAY['device'::text, 'if_index'::text, 'if_name'::text]))) | false / false |
| `link_claims_data_check11` / c | CHECK ((((length(btrim(((data -> 'endpoint_a'::text) ->> 'device'::text))) >= 1) AND (length(btrim(((data -> 'endpoint_a'::text) ->> 'device'::text))) <= 128)) AND ((length(btrim(((data -> 'endpoint_b'::text) ->> 'device'::text))) >= 1) AND (length(btrim(((data -> 'endpoint_b'::text) ->> 'device'::text))) <= 128)))) | false / false |
| `link_claims_data_check12` / c | CHECK (((length(((data -> 'endpoint_a'::text) ->> 'if_name'::text)) <= 255) AND (length(((data -> 'endpoint_b'::text) ->> 'if_name'::text)) <= 255))) | false / false |
| `link_claims_data_check13` / c | CHECK (((jsonb_typeof(((data -> 'endpoint_a'::text) -> 'if_index'::text)) = ANY (ARRAY['null'::text, 'number'::text])) AND (jsonb_typeof(((data -> 'endpoint_b'::text) -> 'if_index'::text)) = ANY (ARRAY['null'::text, 'number'::text])))) | false / false |
| `link_claims_data_check14` / c | CHECK (((((data -> 'endpoint_a'::text) -> 'if_index'::text) IS NULL) OR (((data -> 'endpoint_a'::text) -> 'if_index'::text) = 'null'::jsonb) OR (((((data -> 'endpoint_a'::text) ->> 'if_index'::text))::integer >= 1) AND ((((data -> 'endpoint_a'::text) ->> 'if_index'::text))::integer <= 2147483647)))) | false / false |
| `link_claims_data_check15` / c | CHECK (((((data -> 'endpoint_b'::text) -> 'if_index'::text) IS NULL) OR (((data -> 'endpoint_b'::text) -> 'if_index'::text) = 'null'::jsonb) OR (((((data -> 'endpoint_b'::text) ->> 'if_index'::text))::integer >= 1) AND ((((data -> 'endpoint_b'::text) ->> 'if_index'::text))::integer <= 2147483647)))) | false / false |
| `link_claims_data_check16` / c | CHECK (((((data -> 'endpoint_a'::text) -> 'if_index'::text) <> 'null'::jsonb) OR (length(((data -> 'endpoint_a'::text) ->> 'if_name'::text)) > 0))) | false / false |
| `link_claims_data_check17` / c | CHECK (((((data -> 'endpoint_b'::text) -> 'if_index'::text) <> 'null'::jsonb) OR (length(((data -> 'endpoint_b'::text) ->> 'if_name'::text)) > 0))) | false / false |
| `link_claims_data_check18` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `link_claims_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'kind'::text, 'name'::text, 'provider'::text, 'endpoint_a'::text, 'endpoint_b'::text, 'source'::text, 'source_ref'::text, 'observed_at'::text, 'state'::text])) | false / false |
| `link_claims_data_check3` / c | CHECK ((((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 128)) AND (length((data ->> 'provider'::text)) <= 128))) | false / false |
| `link_claims_data_check4` / c | CHECK ((((data ->> 'kind'::text) = 'cable'::text) OR (length((data ->> 'provider'::text)) <= 128))) | false / false |
| `link_claims_data_check5` / c | CHECK ((((data ->> 'kind'::text) = 'circuit'::text) OR ((data ->> 'provider'::text) = ''::text))) | false / false |
| `link_claims_data_check6` / c | CHECK (((data ->> 'source'::text) = ANY (ARRAY['manual'::text, 'snmp_run'::text, 'lldp_observer'::text]))) | false / false |
| `link_claims_data_check7` / c | CHECK ((((data ->> 'source'::text) = 'manual'::text) OR ((length(btrim((data ->> 'source_ref'::text))) >= 1) AND (length(btrim((data ->> 'source_ref'::text))) <= 128)))) | false / false |
| `link_claims_data_check8` / c | CHECK (((length((data ->> 'source_ref'::text)) <= 128) AND (length((data ->> 'reason'::text)) <= 4000))) | false / false |
| `link_claims_data_check9` / c | CHECK (((jsonb_typeof((data -> 'endpoint_a'::text)) = 'object'::text) AND (jsonb_typeof((data -> 'endpoint_b'::text)) = 'object'::text))) | false / false |
| `link_claims_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `link_claims_version_check` / c | CHECK ((version > 0)) | false / false |
| `link_claims_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `link_claim_scope` | CREATE INDEX link_claim_scope ON public.link_claims USING btree (workspace_id, state, kind, id) |
| `link_claims_pkey` | CREATE UNIQUE INDEX link_claims_pkey ON public.link_claims USING btree (workspace_id, id) |

### log_record_history

Owner: Log control/receipts. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `record_id` | uuid | true | — | — |
| `version` | bigint | true | — | — |
| `data` | jsonb | true | — | — |
| `recorded_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `log_record_history_data_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND (octet_length((data)::text) <= 65536))) | false / false |
| `log_record_history_pkey` / p | PRIMARY KEY (workspace_id, record_id, version) | false / false |
| `log_record_history_workspace_id_record_id_fkey` / f | FOREIGN KEY (workspace_id, record_id) REFERENCES log_records(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `log_record_history_pkey` | CREATE UNIQUE INDEX log_record_history_pkey ON public.log_record_history USING btree (workspace_id, record_id, version) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### log_records

Owner: Log control/receipts. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `kind` | text | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `log_records_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `log_records_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'site'::text, 'version'::text, 'created_at'::text, 'updated_at'::text])) | false / false |
| `log_records_data_check1` / c | CHECK (((jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND (octet_length((data ->> 'site'::text)) <= 256))) | false / false |
| `log_records_data_check2` / c | CHECK ((octet_length((data)::text) <= 65536)) | false / false |
| `log_records_kind_check` / c | CHECK ((kind = ANY (ARRAY['source'::text, 'rule'::text, 'saved_search'::text, 'receipt'::text, 'detection'::text, 'evidence'::text, 'search_history'::text, 'retention'::text, 'export'::text, 'baseline'::text, 'anomaly'::text, 'detector_config'::text, 'investigation'::text, 'template'::text]))) | false / false |
| `log_records_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `log_records_version_check` / c | CHECK ((version > 0)) | false / false |
| `log_records_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `log_records_pkey` | CREATE UNIQUE INDEX log_records_pkey ON public.log_records USING btree (workspace_id, id) |
| `log_records_scope` | CREATE INDEX log_records_scope ON public.log_records USING btree (workspace_id, kind, ((data ->> 'site'::text)), id) |
| `log_records_work` | CREATE INDEX log_records_work ON public.log_records USING btree (workspace_id, kind, ((data ->> 'state'::text)), ((data ->> 'due_at'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### maintenance

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `asset_id` | uuid | false | s | ((data ->> 'asset_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `maintenance_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `maintenance_version_check` / c | CHECK ((version > 0)) | false / false |
| `maintenance_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `maintenance_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `maintenance_pkey` | CREATE UNIQUE INDEX maintenance_pkey ON public.maintenance USING btree (workspace_id, id) |
| `maintenance_scope_page` | CREATE INDEX maintenance_scope_page ON public.maintenance USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `maintenance_state_page` | CREATE INDEX maintenance_state_page ON public.maintenance USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### memberships

Owner: Identity/workspaces. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `user_id` | uuid | true | — | — |
| `workspace_id` | uuid | true | — | — |
| `role` | text | true | — | — |
| `sites` | jsonb | true | — | '[]'::jsonb |
| `active` | boolean | true | — | true |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `memberships_pkey` / p | PRIMARY KEY (user_id, workspace_id) | false / false |
| `memberships_role_check` / c | CHECK ((role = ANY (ARRAY['viewer'::text, 'operator'::text, 'engineer'::text, 'lead'::text, 'admin'::text, 'auditor'::text]))) | false / false |
| `memberships_user_id_fkey` / f | FOREIGN KEY (user_id) REFERENCES users(id) | false / false |
| `memberships_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `memberships_pkey` | CREATE UNIQUE INDEX memberships_pkey ON public.memberships USING btree (user_id, workspace_id) |

### monitoring_entries

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `asset_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `sequence` | bigint | true | — | — |
| `recorded_at` | timestamp with time zone | true | — | — |
| `data` | jsonb | true | — | — |
| `connector_id` | uuid | false | s | ((data ->> 'connector_id'::text))::uuid |
| `alert_id` | uuid | false | s | (NULLIF((data ->> 'alert_id'::text), ''::text))::uuid |
| `receipt_id` | uuid | false | s | (NULLIF((data ->> 'receipt_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `monitoring_entries_check` / c | CHECK (COALESCE((((data ->> 'entry_kind'::text) = ANY (ARRAY['profile_proposed'::text, 'profile_activated'::text, 'detector_transition'::text, 'detector_baseline'::text, 'detector_retired'::text])) AND (((data ->> 'id'::text))::uuid = id) AND (((data ->> 'asset_id'::text))::uuid = asset_id) AND (((data ->> 'sequence'::text))::bigint = sequence) AND (connector_id IS NOT NULL)), false)) | false / false |
| `monitoring_entries_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `monitoring_entries_sequence_check` / c | CHECK ((sequence > 0)) | false / false |
| `monitoring_entries_workspace_id_alert_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, alert_id, asset_id) REFERENCES alerts(workspace_id, id, asset_id) | false / false |
| `monitoring_entries_workspace_id_asset_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |
| `monitoring_entries_workspace_id_asset_id_sequence_key` / u | UNIQUE (workspace_id, asset_id, sequence) | false / false |
| `monitoring_entries_workspace_id_receipt_id_asset_id_connec_fkey` / f | FOREIGN KEY (workspace_id, receipt_id, asset_id, connector_id) REFERENCES observation_receipts(workspace_id, id, asset_id, connector_id) DEFERRABLE INITIALLY DEFERRED | true / true |

| Index | Definition |
| --- | --- |
| `monitoring_entries_pkey` | CREATE UNIQUE INDEX monitoring_entries_pkey ON public.monitoring_entries USING btree (workspace_id, id) |
| `monitoring_entries_workspace_id_asset_id_sequence_key` | CREATE UNIQUE INDEX monitoring_entries_workspace_id_asset_id_sequence_key ON public.monitoring_entries USING btree (workspace_id, asset_id, sequence) |
| `monitoring_timeline_check` | CREATE INDEX monitoring_timeline_check ON public.monitoring_entries USING btree (workspace_id, asset_id, ((data ->> 'check_key'::text)), sequence DESC) |
| `monitoring_timeline_kind` | CREATE INDEX monitoring_timeline_kind ON public.monitoring_entries USING btree (workspace_id, asset_id, ((data ->> 'entry_kind'::text)), sequence DESC) |
| `monitoring_timeline_page` | CREATE INDEX monitoring_timeline_page ON public.monitoring_entries USING btree (workspace_id, asset_id, sequence DESC) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### monitoring_entry_sequences

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `asset_id` | uuid | true | — | — |
| `last_sequence` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `monitoring_entry_sequences_last_sequence_check` / c | CHECK ((last_sequence > 0)) | false / false |
| `monitoring_entry_sequences_pkey` / p | PRIMARY KEY (workspace_id, asset_id) | false / false |
| `monitoring_entry_sequences_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `monitoring_entry_sequences_pkey` | CREATE UNIQUE INDEX monitoring_entry_sequences_pkey ON public.monitoring_entry_sequences USING btree (workspace_id, asset_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### monitoring_templates

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `family_id` | uuid | false | s | ((data ->> 'template_family_id'::text))::uuid |
| `template_revision` | bigint | false | s | ((data ->> 'template_revision'::text))::bigint |
| `base_id` | uuid | false | s | (NULLIF((data ->> 'base_template_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `monitoring_templates_check` / c | CHECK (COALESCE((((data ->> 'record_type'::text) = 'monitoring_template'::text) AND (family_id IS NOT NULL) AND (template_revision > 0) AND (length((data ->> 'definition_hash'::text)) = 64) AND (jsonb_typeof(((data -> 'definition'::text) -> 'slots'::text)) = 'array'::text) AND ((jsonb_array_length(((data -> 'definition'::text) -> 'slots'::text)) >= 1) AND (jsonb_array_length(((data -> 'definition'::text) -> 'slots'::text)) <= 32))), false)) | false / false |
| `monitoring_templates_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `monitoring_templates_version_check` / c | CHECK ((version > 0)) | false / false |
| `monitoring_templates_workspace_id_base_id_fkey` / f | FOREIGN KEY (workspace_id, base_id) REFERENCES monitoring_templates(workspace_id, id) | false / false |
| `monitoring_templates_workspace_id_family_id_fkey` / f | FOREIGN KEY (workspace_id, family_id) REFERENCES monitoring_templates(workspace_id, id) | false / false |
| `monitoring_templates_workspace_id_family_id_template_revisi_key` / u | UNIQUE (workspace_id, family_id, template_revision) | false / false |
| `monitoring_templates_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `monitoring_template_scope` | CREATE INDEX monitoring_template_scope ON public.monitoring_templates USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text))) |
| `monitoring_templates_pkey` | CREATE UNIQUE INDEX monitoring_templates_pkey ON public.monitoring_templates USING btree (workspace_id, id) |
| `monitoring_templates_workspace_id_family_id_template_revisi_key` | CREATE UNIQUE INDEX monitoring_templates_workspace_id_family_id_template_revisi_key ON public.monitoring_templates USING btree (workspace_id, family_id, template_revision) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### mutations

Owner: Audit/mutations/UI stream. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `actor` | uuid | true | — | — |
| `operation` | text | true | — | — |
| `mutation_key` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `response` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `mutations_actor_fkey` / f | FOREIGN KEY (actor) REFERENCES users(id) | false / false |
| `mutations_pkey` / p | PRIMARY KEY (workspace_id, actor, operation, mutation_key) | false / false |
| `mutations_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `mutations_pkey` | CREATE UNIQUE INDEX mutations_pkey ON public.mutations USING btree (workspace_id, actor, operation, mutation_key) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### notification_routes

Owner: Paging/on-call. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `notification_routes_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `notification_routes_version_check` / c | CHECK ((version > 0)) | false / false |
| `notification_routes_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `notification_routes_pkey` | CREATE UNIQUE INDEX notification_routes_pkey ON public.notification_routes USING btree (workspace_id, id) |
| `route_scope` | CREATE INDEX route_scope ON public.notification_routes USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text))) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### notifications

Owner: Paging/on-call. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `root_id` | uuid | false | s | ((data ->> 'root_id'::text))::uuid |
| `stage` | smallint | false | s | ((data ->> 'stage'::text))::smallint |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `notification_root_stage_unique` / u | UNIQUE (workspace_id, root_id, stage) | false / false |
| `notification_root_stage_valid` / c | CHECK (((root_id IS NOT NULL) AND (stage IS NOT NULL) AND ((stage >= 0) AND (stage <= 2)) AND (((stage = 0) AND (root_id = id)) OR ((stage > 0) AND (root_id <> id))))) | false / false |
| `notification_root_workspace_fk` / f | FOREIGN KEY (workspace_id, root_id) REFERENCES notifications(workspace_id, id) | false / false |
| `notifications_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `notifications_version_check` / c | CHECK ((version > 0)) | false / false |
| `notifications_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `notification_response_ack_idx` | CREATE INDEX notification_response_ack_idx ON public.notifications USING btree (workspace_id, ((data ->> 'alert_id'::text)), ((data ->> 'site'::text)), id) WHERE (COALESCE((data ->> 'ack_state'::text), ''::text) <> 'acknowledged'::text) |
| `notification_root` | CREATE INDEX notification_root ON public.notifications USING btree (workspace_id, ((data ->> 'root_id'::text)), ((data ->> 'stage'::text))) |
| `notification_root_stage_unique` | CREATE UNIQUE INDEX notification_root_stage_unique ON public.notifications USING btree (workspace_id, root_id, stage) |
| `notifications_pkey` | CREATE UNIQUE INDEX notifications_pkey ON public.notifications USING btree (workspace_id, id) |
| `notifications_scope_page` | CREATE INDEX notifications_scope_page ON public.notifications USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `notifications_state_page` | CREATE INDEX notifications_state_page ON public.notifications USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### observation_receipts

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `source_observation_id` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `data` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |
| `asset_id` | uuid | false | s | (NULLIF((data ->> 'asset_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `observation_history_asset_connector_fk` / f | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |
| `observation_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `observation_receipts_source_observation_id_check` / c | CHECK (((length(source_observation_id) >= 1) AND (length(source_observation_id) <= 256))) | false / false |
| `observation_receipts_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `observation_receipts_workspace_id_connector_id_source_obser_key` / u | UNIQUE (workspace_id, connector_id, source_observation_id) | false / false |
| `observation_receipts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `observation_timeline_identity` / u | UNIQUE (workspace_id, id, asset_id, connector_id) | false / false |

| Index | Definition |
| --- | --- |
| `observation_history_check_page` | CREATE INDEX observation_history_check_page ON public.observation_receipts USING btree (workspace_id, asset_id, (((data -> 'observation'::text) ->> 'check_key'::text)), created_at DESC, id DESC) WHERE (asset_id IS NOT NULL) |
| `observation_history_page` | CREATE INDEX observation_history_page ON public.observation_receipts USING btree (workspace_id, asset_id, created_at DESC, id DESC) WHERE (asset_id IS NOT NULL) |
| `observation_receipts_pkey` | CREATE UNIQUE INDEX observation_receipts_pkey ON public.observation_receipts USING btree (workspace_id, id) |
| `observation_receipts_workspace_id_connector_id_source_obser_key` | CREATE UNIQUE INDEX observation_receipts_workspace_id_connector_id_source_obser_key ON public.observation_receipts USING btree (workspace_id, connector_id, source_observation_id) |
| `observation_timeline_identity` | CREATE UNIQUE INDEX observation_timeline_identity ON public.observation_receipts USING btree (workspace_id, id, asset_id, connector_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### oidc_states

Owner: Identity/workspaces. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `state_hash` | text | true | — | — |
| `verifier` | text | true | — | — |
| `nonce` | text | true | — | — |
| `expires_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `oidc_states_pkey` / p | PRIMARY KEY (state_hash) | false / false |

| Index | Definition |
| --- | --- |
| `oidc_states_pkey` | CREATE UNIQUE INDEX oidc_states_pkey ON public.oidc_states USING btree (state_hash) |

### oncall_schedules

Owner: Paging/on-call. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `primary_user_id` | uuid | false | s | ((data ->> 'primary_id'::text))::uuid |
| `secondary_user_id` | uuid | false | s | ((data ->> 'secondary_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `oncall_schedules_check` / c | CHECK (((primary_user_id IS NOT NULL) AND (secondary_user_id IS NOT NULL) AND (primary_user_id <> secondary_user_id))) | false / false |
| `oncall_schedules_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `oncall_schedules_primary_user_id_workspace_id_fkey` / f | FOREIGN KEY (primary_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `oncall_schedules_secondary_user_id_workspace_id_fkey` / f | FOREIGN KEY (secondary_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `oncall_schedules_version_check` / c | CHECK ((version > 0)) | false / false |
| `oncall_schedules_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `oncall_schedules_pkey` | CREATE UNIQUE INDEX oncall_schedules_pkey ON public.oncall_schedules USING btree (workspace_id, id) |
| `oncall_scope` | CREATE INDEX oncall_scope ON public.oncall_schedules USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text))) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### osquery_agent_keys

Owner: Osquery evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `host_key` | text | true | s | (data ->> 'host_key'::text) |
| `key_id` | text | true | s | (data ->> 'key_id'::text) |
| `fingerprint` | text | true | s | (data ->> 'fingerprint'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `osquery_agent_keys_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `osquery_agent_keys_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'osquery_agent_key'::text))) | false / false |
| `osquery_agent_keys_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['enrolled'::text, 'retired'::text]))) | false / false |
| `osquery_agent_keys_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'host_key'::text, 'key_id'::text, 'public_key'::text, 'fingerprint'::text, 'algorithm'::text, 'state'::text, 'reason'::text])) | false / false |
| `osquery_agent_keys_data_check3` / c | CHECK (((data ->> 'algorithm'::text) = 'ed25519'::text)) | false / false |
| `osquery_agent_keys_data_check4` / c | CHECK ((((length((data ->> 'host_key'::text)) >= 1) AND (length((data ->> 'host_key'::text)) <= 255)) AND ((data ->> 'host_key'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `osquery_agent_keys_data_check5` / c | CHECK ((((length((data ->> 'key_id'::text)) >= 1) AND (length((data ->> 'key_id'::text)) <= 255)) AND ((data ->> 'key_id'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `osquery_agent_keys_data_check6` / c | CHECK (((data ->> 'fingerprint'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `osquery_agent_keys_data_check7` / c | CHECK (((length(btrim((data ->> 'public_key'::text))) >= 44) AND (length(btrim((data ->> 'public_key'::text))) <= 88))) | false / false |
| `osquery_agent_keys_data_check8` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `osquery_agent_keys_data_check9` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `osquery_agent_keys_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `osquery_agent_keys_version_check` / c | CHECK ((version > 0)) | false / false |
| `osquery_agent_keys_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `osquery_agent_key_fingerprint` | CREATE UNIQUE INDEX osquery_agent_key_fingerprint ON public.osquery_agent_keys USING btree (workspace_id, fingerprint) |
| `osquery_agent_key_host` | CREATE INDEX osquery_agent_key_host ON public.osquery_agent_keys USING btree (workspace_id, host_key, state) |
| `osquery_agent_key_identity` | CREATE UNIQUE INDEX osquery_agent_key_identity ON public.osquery_agent_keys USING btree (workspace_id, host_key, key_id) |
| `osquery_agent_keys_pkey` | CREATE UNIQUE INDEX osquery_agent_keys_pkey ON public.osquery_agent_keys USING btree (workspace_id, id) |

### osquery_agent_receipts

Owner: Osquery evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `host_key` | text | true | s | (data ->> 'host_key'::text) |
| `key_id` | text | true | s | (data ->> 'key_id'::text) |
| `sequence` | bigint | true | s | ((data ->> 'sequence'::text))::bigint |
| `nonce` | text | true | s | (data ->> 'nonce'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `osquery_agent_receipts_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `osquery_agent_receipts_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'osquery_agent_receipt'::text))) | false / false |
| `osquery_agent_receipts_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'host_key'::text, 'key_id'::text, 'sequence'::text, 'nonce'::text, 'envelope_sha256'::text, 'pack_id'::text, 'pack_revision'::text, 'pack_hash'::text, 'issued_at'::text, 'accepted_at'::text, 'run_id'::text])) | false / false |
| `osquery_agent_receipts_data_check2` / c | CHECK (((((data ->> 'sequence'::text))::bigint >= 1) AND (((data ->> 'sequence'::text))::bigint <= 1000000000))) | false / false |
| `osquery_agent_receipts_data_check3` / c | CHECK (((data ->> 'nonce'::text) ~ '^[0-9a-f]{32}$'::text)) | false / false |
| `osquery_agent_receipts_data_check4` / c | CHECK (((data ->> 'envelope_sha256'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `osquery_agent_receipts_data_check5` / c | CHECK (((data ->> 'pack_hash'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `osquery_agent_receipts_data_check6` / c | CHECK (((((data ->> 'pack_revision'::text))::integer >= 1) AND (((data ->> 'pack_revision'::text))::integer <= 1000))) | false / false |
| `osquery_agent_receipts_data_check7` / c | CHECK (((data ->> 'pack_id'::text) ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'::text)) | false / false |
| `osquery_agent_receipts_data_check8` / c | CHECK (((length(btrim((data ->> 'run_id'::text))) >= 1) AND (length(btrim((data ->> 'run_id'::text))) <= 64))) | false / false |
| `osquery_agent_receipts_data_check9` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `osquery_agent_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `osquery_agent_receipts_version_check` / c | CHECK ((version > 0)) | false / false |
| `osquery_agent_receipts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `osquery_agent_receipt_host` | CREATE INDEX osquery_agent_receipt_host ON public.osquery_agent_receipts USING btree (workspace_id, host_key, sequence DESC) |
| `osquery_agent_receipt_nonce` | CREATE UNIQUE INDEX osquery_agent_receipt_nonce ON public.osquery_agent_receipts USING btree (workspace_id, nonce) |
| `osquery_agent_receipt_sequence` | CREATE UNIQUE INDEX osquery_agent_receipt_sequence ON public.osquery_agent_receipts USING btree (workspace_id, host_key, key_id, sequence) |
| `osquery_agent_receipts_pkey` | CREATE UNIQUE INDEX osquery_agent_receipts_pkey ON public.osquery_agent_receipts USING btree (workspace_id, id) |

### osquery_hosts

Owner: Osquery evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `host_key` | text | true | s | (data ->> 'host_key'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `osquery_hosts_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `osquery_hosts_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'osquery_host'::text))) | false / false |
| `osquery_hosts_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['enrolled'::text, 'revoked'::text]))) | false / false |
| `osquery_hosts_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'host_key'::text, 'hostname'::text, 'platform'::text, 'state'::text, 'reason'::text])) | false / false |
| `osquery_hosts_data_check3` / c | CHECK ((((length((data ->> 'host_key'::text)) >= 1) AND (length((data ->> 'host_key'::text)) <= 255)) AND ((data ->> 'host_key'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `osquery_hosts_data_check4` / c | CHECK (((length(btrim((data ->> 'hostname'::text))) >= 1) AND (length(btrim((data ->> 'hostname'::text))) <= 255))) | false / false |
| `osquery_hosts_data_check5` / c | CHECK (((data ->> 'platform'::text) = ANY (ARRAY['linux'::text, 'darwin'::text, 'windows'::text]))) | false / false |
| `osquery_hosts_data_check6` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `osquery_hosts_data_check7` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `osquery_hosts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `osquery_hosts_version_check` / c | CHECK ((version > 0)) | false / false |
| `osquery_hosts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `osquery_host_key` | CREATE UNIQUE INDEX osquery_host_key ON public.osquery_hosts USING btree (workspace_id, host_key) |
| `osquery_host_scope` | CREATE INDEX osquery_host_scope ON public.osquery_hosts USING btree (workspace_id, state, id) |
| `osquery_hosts_pkey` | CREATE UNIQUE INDEX osquery_hosts_pkey ON public.osquery_hosts USING btree (workspace_id, id) |

### osquery_packs

Owner: Osquery evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `pack_name` | text | true | s | (data ->> 'name'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `osquery_packs_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `osquery_packs_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'osquery_pack'::text))) | false / false |
| `osquery_packs_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'superseded'::text]))) | false / false |
| `osquery_packs_data_check10` / c | CHECK ((((data ->> 'supersedes'::text) = ''::text) OR ((data ->> 'supersedes'::text) ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'::text))) | false / false |
| `osquery_packs_data_check11` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `osquery_packs_data_check12` / c | CHECK ((octet_length((data)::text) <= 65536)) | false / false |
| `osquery_packs_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'name'::text, 'description'::text, 'platform'::text, 'queries'::text, 'definition_hash'::text, 'revision'::text, 'supersedes'::text, 'state'::text, 'reason'::text])) | false / false |
| `osquery_packs_data_check3` / c | CHECK (((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 128))) | false / false |
| `osquery_packs_data_check4` / c | CHECK ((length((data ->> 'description'::text)) <= 2000)) | false / false |
| `osquery_packs_data_check5` / c | CHECK (((data ->> 'platform'::text) = ANY (ARRAY['linux'::text, 'darwin'::text, 'windows'::text]))) | false / false |
| `osquery_packs_data_check6` / c | CHECK ((jsonb_typeof((data -> 'queries'::text)) = 'array'::text)) | false / false |
| `osquery_packs_data_check7` / c | CHECK (((jsonb_array_length((data -> 'queries'::text)) >= 1) AND (jsonb_array_length((data -> 'queries'::text)) <= 32))) | false / false |
| `osquery_packs_data_check8` / c | CHECK (((data ->> 'definition_hash'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `osquery_packs_data_check9` / c | CHECK (((((data ->> 'revision'::text))::integer >= 1) AND (((data ->> 'revision'::text))::integer <= 1000))) | false / false |
| `osquery_packs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `osquery_packs_version_check` / c | CHECK ((version > 0)) | false / false |
| `osquery_packs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `osquery_pack_scope` | CREATE INDEX osquery_pack_scope ON public.osquery_packs USING btree (workspace_id, state, pack_name, id) |
| `osquery_packs_pkey` | CREATE UNIQUE INDEX osquery_packs_pkey ON public.osquery_packs USING btree (workspace_id, id) |

### osquery_runs

Owner: Osquery evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `host_key` | text | true | s | (data ->> 'host_key'::text) |
| `pack_id` | text | true | s | (data ->> 'pack_id'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `osquery_runs_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `osquery_runs_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'osquery_run'::text))) | false / false |
| `osquery_runs_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['complete'::text, 'partial'::text]))) | false / false |
| `osquery_runs_data_check10` / c | CHECK (((jsonb_array_length((data -> 'queries'::text)) >= 1) AND (jsonb_array_length((data -> 'queries'::text)) <= 32))) | false / false |
| `osquery_runs_data_check11` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `osquery_runs_data_check12` / c | CHECK ((octet_length((data)::text) <= 131072)) | false / false |
| `osquery_runs_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'pack_id'::text, 'pack_revision'::text, 'pack_hash'::text, 'host_key'::text, 'hostname'::text, 'platform'::text, 'started_at'::text, 'finished_at'::text, 'queries'::text, 'state'::text, 'received_at'::text, 'reason'::text])) | false / false |
| `osquery_runs_data_check3` / c | CHECK (((data ->> 'pack_id'::text) ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'::text)) | false / false |
| `osquery_runs_data_check4` / c | CHECK ((((length((data ->> 'host_key'::text)) >= 1) AND (length((data ->> 'host_key'::text)) <= 255)) AND ((data ->> 'host_key'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `osquery_runs_data_check5` / c | CHECK (((length(btrim((data ->> 'hostname'::text))) >= 1) AND (length(btrim((data ->> 'hostname'::text))) <= 255))) | false / false |
| `osquery_runs_data_check6` / c | CHECK (((data ->> 'platform'::text) = ANY (ARRAY['linux'::text, 'darwin'::text, 'windows'::text]))) | false / false |
| `osquery_runs_data_check7` / c | CHECK (((((data ->> 'pack_revision'::text))::integer >= 1) AND (((data ->> 'pack_revision'::text))::integer <= 1000))) | false / false |
| `osquery_runs_data_check8` / c | CHECK (((data ->> 'pack_hash'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `osquery_runs_data_check9` / c | CHECK ((jsonb_typeof((data -> 'queries'::text)) = 'array'::text)) | false / false |
| `osquery_runs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `osquery_runs_version_check` / c | CHECK ((version > 0)) | false / false |
| `osquery_runs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `osquery_run_recent` | CREATE INDEX osquery_run_recent ON public.osquery_runs USING btree (workspace_id, host_key, ((data ->> 'finished_at'::text)) DESC, id) |
| `osquery_run_scope` | CREATE INDEX osquery_run_scope ON public.osquery_runs USING btree (workspace_id, host_key, pack_id, id) |
| `osquery_runs_pkey` | CREATE UNIQUE INDEX osquery_runs_pkey ON public.osquery_runs USING btree (workspace_id, id) |

### policies

Owner: Monitoring/coverage. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `connector_id` | uuid | false | s | (((data -> 'definition'::text) ->> 'connector_id'::text))::uuid |
| `base_policy_id` | uuid | false | s | (NULLIF((data ->> 'base_policy_id'::text), ''::text))::uuid |
| `family_id` | uuid | false | s | ((data ->> 'policy_family_id'::text))::uuid |
| `revision` | bigint | false | s | ((data ->> 'policy_revision'::text))::bigint |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `classification_definition_valid` / c | CHECK (((NOT (data ? 'definition_hash'::text)) OR COALESCE(((connector_id IS NOT NULL) AND (family_id IS NOT NULL) AND (revision > 0) AND (length((data ->> 'definition_hash'::text)) = 64) AND ((length(((data -> 'definition'::text) ->> 'condition_key'::text)) >= 1) AND (length(((data -> 'definition'::text) ->> 'condition_key'::text)) <= 1024)) AND (((data -> 'definition'::text) ->> 'severity'::text) = ANY (ARRAY['info'::text, 'warning'::text, 'major'::text, 'critical'::text]))), false))) | false / false |
| `policies_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `policies_version_check` / c | CHECK ((version > 0)) | false / false |
| `policies_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `policy_base_workspace_fk` / f | FOREIGN KEY (workspace_id, base_policy_id) REFERENCES policies(workspace_id, id) | false / false |
| `policy_connector_workspace_fk` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `policy_family_revision_unique` / u | UNIQUE (workspace_id, family_id, revision) | false / false |
| `policy_family_workspace_fk` / f | FOREIGN KEY (workspace_id, family_id) REFERENCES policies(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `classification_scope` | CREATE INDEX classification_scope ON public.policies USING btree (workspace_id, ((data ->> 'state'::text)), (((data -> 'definition'::text) ->> 'connector_id'::text)), (((data -> 'definition'::text) ->> 'condition_key'::text))) |
| `policies_pkey` | CREATE UNIQUE INDEX policies_pkey ON public.policies USING btree (workspace_id, id) |
| `policies_scope_page` | CREATE INDEX policies_scope_page ON public.policies USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `policies_state_page` | CREATE INDEX policies_state_page ON public.policies USING btree (workspace_id, ((data ->> 'state'::text)), id) |
| `policy_family_revision_unique` | CREATE UNIQUE INDEX policy_family_revision_unique ON public.policies USING btree (workspace_id, family_id, revision) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### problem_entries

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `problem_id` | uuid | true | — | — |
| `problem_version` | bigint | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `problem_entries_data_check` / c | CHECK (COALESCE(((data ->> 'audience'::text) = ANY (ARRAY['operational'::text, 'restricted'::text])), false)) | false / false |
| `problem_entries_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `problem_entries_problem_version_check` / c | CHECK ((problem_version > 0)) | false / false |
| `problem_entries_workspace_id_problem_id_fkey` / f | FOREIGN KEY (workspace_id, problem_id) REFERENCES problems(workspace_id, id) | false / false |
| `problem_entries_workspace_id_problem_id_problem_version_key` / u | UNIQUE (workspace_id, problem_id, problem_version) | false / false |

| Index | Definition |
| --- | --- |
| `problem_entries_pkey` | CREATE UNIQUE INDEX problem_entries_pkey ON public.problem_entries USING btree (workspace_id, id) |
| `problem_entries_workspace_id_problem_id_problem_version_key` | CREATE UNIQUE INDEX problem_entries_workspace_id_problem_id_problem_version_key ON public.problem_entries USING btree (workspace_id, problem_id, problem_version) |
| `problem_history` | CREATE INDEX problem_history ON public.problem_entries USING btree (workspace_id, problem_id, problem_version DESC) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### problem_tasks

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `problem_id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `owner_id` | uuid | false | s | ((data ->> 'owner_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `problem_tasks_check` / c | CHECK (COALESCE((((data ->> 'kind'::text) = ANY (ARRAY['corrective'::text, 'preventive'::text])) AND ((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'done'::text, 'cancelled'::text])) AND ((data ->> 'audience'::text) = ANY (ARRAY['operational'::text, 'restricted'::text])) AND (owner_id IS NOT NULL) AND (((data ->> 'id'::text))::uuid = id) AND (((data ->> 'problem_id'::text))::uuid = problem_id) AND (((data ->> 'version'::text))::bigint = version)), false)) | false / false |
| `problem_tasks_owner_id_workspace_id_fkey` / f | FOREIGN KEY (owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `problem_tasks_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `problem_tasks_version_check` / c | CHECK ((version > 0)) | false / false |
| `problem_tasks_workspace_id_problem_id_fkey` / f | FOREIGN KEY (workspace_id, problem_id) REFERENCES problems(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `problem_tasks_parent` | CREATE INDEX problem_tasks_parent ON public.problem_tasks USING btree (workspace_id, problem_id, id) |
| `problem_tasks_pkey` | CREATE UNIQUE INDEX problem_tasks_pkey ON public.problem_tasks USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### problems

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `owner_id` | uuid | false | s | ((data ->> 'owner_id'::text))::uuid |
| `service_id` | uuid | false | s | (NULLIF((data ->> 'service_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `problems_check` / c | CHECK (COALESCE((((data ->> 'state'::text) = ANY (ARRAY['open'::text, 'investigating'::text, 'mitigating'::text, 'verification'::text, 'closed'::text])) AND (owner_id IS NOT NULL) AND (((data ->> 'id'::text))::uuid = id) AND (((data ->> 'version'::text))::bigint = version)), false)) | false / false |
| `problems_owner_id_workspace_id_fkey` / f | FOREIGN KEY (owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `problems_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `problems_version_check` / c | CHECK ((version > 0)) | false / false |
| `problems_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `problems_workspace_id_service_id_fkey` / f | FOREIGN KEY (workspace_id, service_id) REFERENCES services(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `problem_known_errors` | CREATE INDEX problem_known_errors ON public.problems USING btree (workspace_id, ((data ->> 'known_error'::text)), id) |
| `problem_scope_status` | CREATE INDEX problem_scope_status ON public.problems USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text))) |
| `problems_pkey` | CREATE UNIQUE INDEX problems_pkey ON public.problems USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### recovery_access_receipts

Owner: Installation/recovery/schema. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `recovery_id` | uuid | true | — | — |
| `checkpoint_hash` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `checkpoint` | bytea | true | — | — |
| `source` | jsonb | true | — | — |
| `plan` | jsonb | true | — | — |
| `receipt` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `recovery_access_receipts_check` / c | CHECK (((checkpoint_hash ~ '^[a-f0-9]{64}$'::text) AND (payload_hash ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `recovery_access_receipts_check1` / c | CHECK ((((octet_length(checkpoint) >= 1) AND (octet_length(checkpoint) <= 16777216)) AND (encode(sha256(checkpoint), 'hex'::text) = checkpoint_hash))) | false / false |
| `recovery_access_receipts_check2` / c | CHECK ((((((source -> 'payload'::text) -> 'workspace'::text) ->> 'id'::text) IS NOT NULL) AND ((((source -> 'payload'::text) -> 'workspace'::text) ->> 'id'::text) = (workspace_id)::text))) | false / false |
| `recovery_access_receipts_check3` / c | CHECK ((((source ->> 'envelope_sha256'::text) IS NOT NULL) AND ((source ->> 'envelope_sha256'::text) = checkpoint_hash))) | false / false |
| `recovery_access_receipts_check4` / c | CHECK ((((source ->> 'payload_sha256'::text) IS NOT NULL) AND ((source ->> 'payload_sha256'::text) = payload_hash))) | false / false |
| `recovery_access_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `recovery_access_receipts_receipt_check` / c | CHECK ((((receipt ->> 'state'::text) IS NOT NULL) AND ((receipt ->> 'state'::text) = 'access_reconciled'::text) AND ((receipt ->> 'release_supported'::text) IS NOT NULL) AND ((receipt ->> 'release_supported'::text) = 'false'::text))) | false / false |
| `recovery_access_receipts_recovery_id_fkey` / f | FOREIGN KEY (recovery_id) REFERENCES installation_recovery(recovery_id) | false / false |
| `recovery_access_receipts_recovery_id_workspace_id_key` / u | UNIQUE (recovery_id, workspace_id) | false / false |
| `recovery_access_receipts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `recovery_access_receipts_pkey` | CREATE UNIQUE INDEX recovery_access_receipts_pkey ON public.recovery_access_receipts USING btree (workspace_id, id) |
| `recovery_access_receipts_recovery_id_workspace_id_key` | CREATE UNIQUE INDEX recovery_access_receipts_recovery_id_workspace_id_key ON public.recovery_access_receipts USING btree (recovery_id, workspace_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### recovery_evidence_receipts

Owner: Installation/recovery/schema. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `access_id` | uuid | true | — | — |
| `recovery_id` | uuid | true | — | — |
| `checkpoint_hash` | text | true | — | — |
| `receipt` | jsonb | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `recovery_evidence_receipts_checkpoint_hash_check` / c | CHECK ((checkpoint_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `recovery_evidence_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `recovery_evidence_receipts_receipt_check` / c | CHECK ((((receipt ->> 'state'::text) IS NOT NULL) AND ((receipt ->> 'state'::text) = 'evidence_reconciled'::text))) | false / false |
| `recovery_evidence_receipts_receipt_check1` / c | CHECK ((((receipt ->> 'release_supported'::text) IS NOT NULL) AND ((receipt ->> 'release_supported'::text) = 'false'::text))) | false / false |
| `recovery_evidence_receipts_recovery_id_fkey` / f | FOREIGN KEY (recovery_id) REFERENCES installation_recovery(recovery_id) | false / false |
| `recovery_evidence_receipts_recovery_id_workspace_id_key` / u | UNIQUE (recovery_id, workspace_id) | false / false |
| `recovery_evidence_receipts_workspace_id_access_id_fkey` / f | FOREIGN KEY (workspace_id, access_id) REFERENCES recovery_access_receipts(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `recovery_evidence_receipts_pkey` | CREATE UNIQUE INDEX recovery_evidence_receipts_pkey ON public.recovery_evidence_receipts USING btree (workspace_id, id) |
| `recovery_evidence_receipts_recovery_id_workspace_id_key` | CREATE UNIQUE INDEX recovery_evidence_receipts_recovery_id_workspace_id_key ON public.recovery_evidence_receipts USING btree (recovery_id, workspace_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### retention_entries

Owner: Retention/holds. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `sequence` | bigint | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `retention_entries_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `retention_entries_sequence_check` / c | CHECK ((sequence > 0)) | false / false |
| `retention_entries_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `retention_entries_workspace_id_sequence_key` / u | UNIQUE (workspace_id, sequence) | false / false |

| Index | Definition |
| --- | --- |
| `retention_entries_pkey` | CREATE UNIQUE INDEX retention_entries_pkey ON public.retention_entries USING btree (workspace_id, id) |
| `retention_entries_workspace_id_sequence_key` | CREATE UNIQUE INDEX retention_entries_workspace_id_sequence_key ON public.retention_entries USING btree (workspace_id, sequence) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### retention_holds

Owner: Retention/holds. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `target_kind` | text | true | s | (data ->> 'target_kind'::text) |
| `target_id` | uuid | true | s | ((data ->> 'target_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `retention_holds_data_check` / c | CHECK ((((data ->> 'state'::text) IS NOT NULL) AND ((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'release_requested'::text, 'released'::text])))) | false / false |
| `retention_holds_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `retention_holds_target_kind_check` / c | CHECK ((target_kind = ANY (ARRAY['workspace'::text, 'asset'::text, 'incident'::text, 'problem'::text, 'inventory_snapshot'::text]))) | false / false |
| `retention_holds_version_check` / c | CHECK ((version > 0)) | false / false |
| `retention_holds_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `retention_holds_pkey` | CREATE UNIQUE INDEX retention_holds_pkey ON public.retention_holds USING btree (workspace_id, id) |
| `retention_holds_protection` | CREATE INDEX retention_holds_protection ON public.retention_holds USING btree (workspace_id, target_kind, target_id) WHERE ((data ->> 'state'::text) <> 'released'::text) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### retention_policies

Owner: Retention/holds. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `retention_policies_data_check` / c | CHECK ((((data ->> 'state'::text) IS NOT NULL) AND ((data ->> 'state'::text) = ANY (ARRAY['draft'::text, 'approved'::text, 'superseded'::text, 'withdrawn'::text])))) | false / false |
| `retention_policies_data_check1` / c | CHECK (((data ? 'definition'::text) AND (jsonb_typeof((data -> 'definition'::text)) = 'object'::text))) | false / false |
| `retention_policies_data_check2` / c | CHECK ((((data ->> 'definition_hash'::text) IS NOT NULL) AND ((data ->> 'definition_hash'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `retention_policies_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `retention_policies_version_check` / c | CHECK ((version > 0)) | false / false |
| `retention_policies_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `retention_one_approved` | CREATE UNIQUE INDEX retention_one_approved ON public.retention_policies USING btree (workspace_id) WHERE ((data ->> 'state'::text) = 'approved'::text) |
| `retention_policies_pkey` | CREATE UNIQUE INDEX retention_policies_pkey ON public.retention_policies USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### retention_runs

Owner: Retention/holds. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `policy_id` | uuid | true | s | ((data ->> 'policy_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `retention_runs_data_check` / c | CHECK ((((data ->> 'state'::text) IS NOT NULL) AND ((data ->> 'state'::text) = ANY (ARRAY['draft'::text, 'approved'::text, 'executed'::text, 'cancelled'::text])))) | false / false |
| `retention_runs_data_check1` / c | CHECK (((data ? 'manifest'::text) AND (jsonb_typeof((data -> 'manifest'::text)) = 'object'::text))) | false / false |
| `retention_runs_data_check2` / c | CHECK ((((data ->> 'manifest_hash'::text) IS NOT NULL) AND ((data ->> 'manifest_hash'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `retention_runs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `retention_runs_version_check` / c | CHECK ((version > 0)) | false / false |
| `retention_runs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `retention_runs_workspace_id_policy_id_fkey` / f | FOREIGN KEY (workspace_id, policy_id) REFERENCES retention_policies(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `retention_runs_pkey` | CREATE UNIQUE INDEX retention_runs_pkey ON public.retention_runs USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### runbooks

Owner: Operations/response. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `runbooks_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `runbooks_version_check` / c | CHECK ((version > 0)) | false / false |
| `runbooks_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `runbooks_pkey` | CREATE UNIQUE INDEX runbooks_pkey ON public.runbooks USING btree (workspace_id, id) |
| `runbooks_scope_page` | CREATE INDEX runbooks_scope_page ON public.runbooks USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `runbooks_state_page` | CREATE INDEX runbooks_state_page ON public.runbooks USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### schema_migrations

Owner: Installation/recovery/schema. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `version` | integer | true | — | — |
| `applied_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `schema_migrations_pkey` / p | PRIMARY KEY (version) | false / false |

| Index | Definition |
| --- | --- |
| `schema_migrations_pkey` | CREATE UNIQUE INDEX schema_migrations_pkey ON public.schema_migrations USING btree (version) |

### sentinel_agents

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |
| `source_id` | uuid | true | s | ((data ->> 'source_id'::text))::uuid |
| `enrollment_id` | uuid | true | s | ((data ->> 'enrollment_id'::text))::uuid |
| `certificate_generation` | integer | false | s | ((data ->> 'certificate_generation'::text))::integer |
| `certificate_sha256` | text | false | s | (data ->> 'certificate_sha256'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `native_certificate_selection` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |
| `sentinel_agents_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_agents_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'site'::text, 'asset_id'::text, 'source_id'::text, 'hostname'::text, 'state'::text, 'source_state'::text, 'certificate_sha256'::text, 'certificate_expires_at'::text, 'certificate_not_before'::text, 'desired_config_revision'::text, 'desired_config_sha256'::text, 'applied_config_revision'::text, 'applied_config_sha256'::text, '_certificate_pem'::text, '_csr_sha256'::text, 'created_at'::text])) | false / false |
| `sentinel_agents_data_check1` / c | CHECK ((((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'revoked'::text])) AND ((data ->> 'source_state'::text) = ANY (ARRAY['active'::text, 'revoked'::text])))) | false / false |
| `sentinel_agents_data_check2` / c | CHECK ((((data ->> 'certificate_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> '_csr_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((length((data ->> 'site'::text)) >= 1) AND (length((data ->> 'site'::text)) <= 128)) AND ((length((data ->> 'hostname'::text)) >= 1) AND (length((data ->> 'hostname'::text)) <= 253)))) | false / false |
| `sentinel_agents_data_check3` / c | CHECK ((((data ->> 'desired_config_revision'::text) ~ '^[1-9][0-9]{0,19}$'::text) AND ((data ->> 'desired_config_sha256'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_agents_data_check4` / c | CHECK (((NOT (data ? 'producer_id'::text)) OR ((data ->> 'producer_id'::text) ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'::text))) | false / false |
| `sentinel_agents_data_check5` / c | CHECK ((octet_length((data)::text) <= 65536)) | false / false |
| `sentinel_agents_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_agents_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_agents_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_agents_workspace_id_enrollment_id_fkey` / f | FOREIGN KEY (workspace_id, enrollment_id) REFERENCES sentinel_enrollments(workspace_id, id) | false / false |
| `sentinel_agents_workspace_id_enrollment_id_key` / u | UNIQUE (workspace_id, enrollment_id) | false / false |
| `sentinel_agents_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_agents_workspace_id_source_id_fkey` / f | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) | false / false |
| `sentinel_agents_workspace_id_source_id_key` / u | UNIQUE (workspace_id, source_id) | false / false |
| `sentinel_current_certificate` / f | FOREIGN KEY (workspace_id, id, certificate_generation, certificate_sha256) REFERENCES sentinel_certificates(workspace_id, agent_id, generation, certificate_sha256) DEFERRABLE INITIALLY DEFERRED | true / true |
| `sentinel_generation_required` / c | CHECK (((data ? 'certificate_generation'::text) AND ((certificate_generation >= 1) AND (certificate_generation <= 64)) AND ((data ->> 'certificate_generation'::text) = (certificate_generation)::text))) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_active_asset` | CREATE UNIQUE INDEX sentinel_active_asset ON public.sentinel_agents USING btree (workspace_id, asset_id) WHERE ((data ->> 'state'::text) = 'active'::text) |
| `sentinel_agents_pkey` | CREATE UNIQUE INDEX sentinel_agents_pkey ON public.sentinel_agents USING btree (workspace_id, id) |
| `sentinel_agents_workspace_id_enrollment_id_key` | CREATE UNIQUE INDEX sentinel_agents_workspace_id_enrollment_id_key ON public.sentinel_agents USING btree (workspace_id, enrollment_id) |
| `sentinel_agents_workspace_id_source_id_key` | CREATE UNIQUE INDEX sentinel_agents_workspace_id_source_id_key ON public.sentinel_agents USING btree (workspace_id, source_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_certificates

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |
| `source_id` | uuid | true | s | ((data ->> 'source_id'::text))::uuid |
| `generation` | integer | true | s | ((data ->> 'generation'::text))::integer |
| `certificate_sha256` | text | true | s | (data ->> 'certificate_sha256'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `native_certificate_selection` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |
| `sentinel_certificates_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_certificates_check1` / c | CHECK ((((generation >= 1) AND (generation <= 64)) AND ((data ->> 'generation'::text) = (generation)::text) AND ((data ->> 'state'::text) = ANY (ARRAY['pending'::text, 'active'::text, 'retired'::text])))) | false / false |
| `sentinel_certificates_check2` / c | CHECK (((certificate_sha256 ~ '^[a-f0-9]{64}$'::text) AND ((data ->> '_csr_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND (((generation = 1) AND ((data ->> 'previous_sha256'::text) = ''::text)) OR ((generation > 1) AND ((data ->> 'previous_sha256'::text) ~ '^[a-f0-9]{64}$'::text))))) | false / false |
| `sentinel_certificates_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'agent_id'::text, 'generation'::text, 'site'::text, 'asset_id'::text, 'source_id'::text, 'state'::text, 'certificate_sha256'::text, 'previous_sha256'::text, 'certificate_not_before'::text, 'certificate_expires_at'::text, '_certificate_pem'::text, '_csr_sha256'::text, 'created_at'::text])) | false / false |
| `sentinel_certificates_data_check1` / c | CHECK (((jsonb_typeof((data -> 'state'::text)) = 'string'::text) AND (jsonb_typeof((data -> '_csr_sha256'::text)) = 'string'::text) AND (jsonb_typeof((data -> '_certificate_pem'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'previous_sha256'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'certificate_not_before'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'certificate_expires_at'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'created_at'::text)) = 'string'::text))) | false / false |
| `sentinel_certificates_data_check2` / c | CHECK (((((data ->> 'state'::text) = 'pending'::text) AND (NOT (data ? 'activated_at'::text)) AND (NOT (data ? 'retired_at'::text))) OR (((data ->> 'state'::text) = 'active'::text) AND (data ? 'activated_at'::text) AND (NOT (data ? 'retired_at'::text))) OR (((data ->> 'state'::text) = 'retired'::text) AND (data ?& ARRAY['activated_at'::text, 'retired_at'::text])))) | false / false |
| `sentinel_certificates_data_check3` / c | CHECK ((((length((data ->> '_certificate_pem'::text)) >= 1) AND (length((data ->> '_certificate_pem'::text)) <= 32768)) AND ((length((data ->> 'site'::text)) >= 1) AND (length((data ->> 'site'::text)) <= 128)) AND (octet_length((data)::text) <= 65536))) | false / false |
| `sentinel_certificates_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_certificates_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_certificates_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_certificates_workspace_id_agent_id_generation_cert_key` / u | UNIQUE (workspace_id, agent_id, generation, certificate_sha256) | false / false |
| `sentinel_certificates_workspace_id_agent_id_generation_key` / u | UNIQUE (workspace_id, agent_id, generation) | false / false |
| `sentinel_certificates_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_certificates_workspace_id_certificate_sha256_key` / u | UNIQUE (workspace_id, certificate_sha256) | false / false |
| `sentinel_certificates_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_certificates_workspace_id_source_id_fkey` / f | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_certificates_pkey` | CREATE UNIQUE INDEX sentinel_certificates_pkey ON public.sentinel_certificates USING btree (workspace_id, id) |
| `sentinel_certificates_workspace_id_agent_id_generation_cert_key` | CREATE UNIQUE INDEX sentinel_certificates_workspace_id_agent_id_generation_cert_key ON public.sentinel_certificates USING btree (workspace_id, agent_id, generation, certificate_sha256) |
| `sentinel_certificates_workspace_id_agent_id_generation_key` | CREATE UNIQUE INDEX sentinel_certificates_workspace_id_agent_id_generation_key ON public.sentinel_certificates USING btree (workspace_id, agent_id, generation) |
| `sentinel_certificates_workspace_id_certificate_sha256_key` | CREATE UNIQUE INDEX sentinel_certificates_workspace_id_certificate_sha256_key ON public.sentinel_certificates USING btree (workspace_id, certificate_sha256) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_configurations

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `proposed_by` | uuid | true | s | ((data ->> 'proposed_by'::text))::uuid |
| `approved_by` | uuid | false | s | ((data ->> 'approved_by'::text))::uuid |
| `revision` | text | false | s | (data ->> 'revision'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_configurations_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_configurations_check1` / c | CHECK ((((data ->> 'state'::text) <> 'approved'::text) OR ((approved_by IS NOT NULL) AND (approved_by <> proposed_by) AND (data ? 'approved_at'::text)))) | false / false |
| `sentinel_configurations_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'site'::text, 'agent_id'::text, 'revision'::text, 'sha256'::text, 'configuration_yaml'::text, 'state'::text, 'proposed_by'::text, 'created_at'::text])) | false / false |
| `sentinel_configurations_data_check1` / c | CHECK ((((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text])) AND ((data ->> 'revision'::text) ~ '^[1-9][0-9]{0,19}$'::text) AND ((data ->> 'sha256'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_configurations_data_check2` / c | CHECK ((octet_length((data)::text) <= 131072)) | false / false |
| `sentinel_configurations_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_configurations_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_configurations_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_configurations_workspace_id_approved_by_fkey` / f | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) | false / false |
| `sentinel_configurations_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_configurations_workspace_id_proposed_by_fkey` / f | FOREIGN KEY (workspace_id, proposed_by) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_configuration_revision` | CREATE UNIQUE INDEX sentinel_configuration_revision ON public.sentinel_configurations USING btree (workspace_id, agent_id, revision) |
| `sentinel_configurations_pkey` | CREATE UNIQUE INDEX sentinel_configurations_pkey ON public.sentinel_configurations USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_enrollments

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |
| `proposed_by` | uuid | true | s | ((data ->> 'proposed_by'::text))::uuid |
| `approved_by` | uuid | false | s | ((data ->> 'approved_by'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_enrollments_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_enrollments_check1` / c | CHECK ((((data ->> 'state'::text) = 'proposed'::text) OR ((approved_by IS NOT NULL) AND (approved_by <> proposed_by) AND (data ?& ARRAY['_token_sha256'::text, 'approved_at'::text, 'expires_at'::text]) AND ((data ->> '_token_sha256'::text) ~ '^[a-f0-9]{64}$'::text)))) | false / false |
| `sentinel_enrollments_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'site'::text, 'asset_id'::text, 'hostname'::text, 'proposed_by'::text, 'configuration_yaml'::text, 'config_revision'::text, 'config_sha256'::text, 'state'::text, 'created_at'::text])) | false / false |
| `sentinel_enrollments_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text, 'enrolled'::text]))) | false / false |
| `sentinel_enrollments_data_check2` / c | CHECK ((((length((data ->> 'site'::text)) >= 1) AND (length((data ->> 'site'::text)) <= 128)) AND ((length((data ->> 'hostname'::text)) >= 1) AND (length((data ->> 'hostname'::text)) <= 253)) AND ((data ->> 'config_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'config_revision'::text) ~ '^[1-9][0-9]{0,19}$'::text))) | false / false |
| `sentinel_enrollments_data_check3` / c | CHECK ((((data ->> 'state'::text) <> 'enrolled'::text) OR (data ?& ARRAY['agent_id'::text, '_request_sha256'::text, '_issuance'::text]))) | false / false |
| `sentinel_enrollments_data_check4` / c | CHECK ((octet_length((data)::text) <= 262144)) | false / false |
| `sentinel_enrollments_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_enrollments_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_enrollments_workspace_id_approved_by_fkey` / f | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) | false / false |
| `sentinel_enrollments_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_enrollments_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_enrollments_workspace_id_proposed_by_fkey` / f | FOREIGN KEY (workspace_id, proposed_by) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_enrollment_token` | CREATE UNIQUE INDEX sentinel_enrollment_token ON public.sentinel_enrollments USING btree (workspace_id, ((data ->> '_token_sha256'::text))) WHERE (data ? '_token_sha256'::text) |
| `sentinel_enrollments_pkey` | CREATE UNIQUE INDEX sentinel_enrollments_pkey ON public.sentinel_enrollments USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_fim_baselines

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `snapshot_id` | uuid | true | s | ((data ->> 'snapshot_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_fim_baselines_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'agent_id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_fim_baselines_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'agent_id'::text, 'asset_id'::text, 'site'::text, 'source_id'::text, 'snapshot_id'::text, 'observed_at'::text, 'policy_sha256'::text, 'reviewed_by'::text, 'reviewed_at'::text])) | false / false |
| `sentinel_fim_baselines_data_check1` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `sentinel_fim_baselines_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_fim_baselines_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_fim_baselines_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_fim_baselines_workspace_id_id_fkey` / f | FOREIGN KEY (workspace_id, id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_fim_baselines_workspace_id_snapshot_id_fkey` / f | FOREIGN KEY (workspace_id, snapshot_id) REFERENCES sentinel_fim_snapshots(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_fim_baselines_pkey` | CREATE UNIQUE INDEX sentinel_fim_baselines_pkey ON public.sentinel_fim_baselines USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_fim_snapshots

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `fim_baseline_commit` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |
| `sentinel_fim_snapshots_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_fim_snapshots_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'agent_id'::text, 'asset_id'::text, 'site'::text, 'source_id'::text, 'sha256'::text, 'observed_at'::text, 'received_at'::text, 'hash_algorithm'::text, 'source_generation'::text, 'policy_sha256'::text, 'collection_state'::text, 'file_count'::text, 'state'::text, 'config_revision'::text, 'config_sha256'::text, 'configuration_proposed_by'::text, 'configuration_approved_by'::text])) | false / false |
| `sentinel_fim_snapshots_data_check1` / c | CHECK ((((data ->> 'hash_algorithm'::text) = 'sha256'::text) AND ((data ->> 'collection_state'::text) = ANY (ARRAY['complete'::text, 'partial'::text, 'unavailable'::text])) AND (jsonb_typeof((data -> 'file_count'::text)) = 'number'::text) AND ((((data ->> 'file_count'::text))::integer >= 1) AND (((data ->> 'file_count'::text))::integer <= 256)))) | false / false |
| `sentinel_fim_snapshots_data_check2` / c | CHECK ((((data ->> 'state'::text) = ANY (ARRAY['pending'::text, 'baselined'::text])) AND (jsonb_typeof((data -> 'state'::text)) = 'string'::text) AND ((data ->> 'sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'policy_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND (jsonb_typeof((data -> 'sha256'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'policy_sha256'::text)) = 'string'::text))) | false / false |
| `sentinel_fim_snapshots_data_check3` / c | CHECK ((((data ->> 'collection_state'::text) <> 'complete'::text) OR ((data ->> 'source_generation'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_fim_snapshots_data_check4` / c | CHECK ((((data ->> 'state'::text) <> 'baselined'::text) OR (((data ->> 'collection_state'::text) = 'complete'::text) AND (data ?& ARRAY['reviewed_by'::text, 'reviewed_at'::text, 'review_reason'::text, 'basis_snapshot_id'::text])))) | false / false |
| `sentinel_fim_snapshots_data_check5` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `sentinel_fim_snapshots_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_fim_snapshots_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_fim_snapshots_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_fim_snapshots_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_fim_snapshots_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_fim_snapshots_workspace_id_id_fkey` / f | FOREIGN KEY (workspace_id, id) REFERENCES sentinel_records(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_fim_latest` | CREATE INDEX sentinel_fim_latest ON public.sentinel_fim_snapshots USING btree (workspace_id, agent_id, ((data ->> 'received_at'::text)) DESC, id) |
| `sentinel_fim_snapshots_pkey` | CREATE UNIQUE INDEX sentinel_fim_snapshots_pkey ON public.sentinel_fim_snapshots USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_records

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |
| `source_id` | uuid | true | s | ((data ->> 'source_id'::text))::uuid |
| `producer_id` | uuid | true | s | ((data ->> 'producer_id'::text))::uuid |
| `sequence` | text | true | s | (data ->> 'sequence'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_records_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_records_check1` / c | CHECK (((sequence ~ '^[1-9][0-9]{0,19}$'::text) AND ((sequence)::numeric <= '18446744073709551615'::numeric) AND ((data ->> 'config_revision'::text) ~ '^[1-9][0-9]{0,19}$'::text))) | false / false |
| `sentinel_records_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'receipt_id'::text, 'site'::text, 'agent_id'::text, 'asset_id'::text, 'source_id'::text, 'producer_id'::text, 'sequence'::text, 'format'::text, 'category'::text, 'stream'::text, 'certificate_sha256'::text, 'config_revision'::text, 'config_sha256'::text, 'sha256'::text, 'journal_key'::text, 'observed_at'::text, 'received_at'::text, 'state'::text])) | false / false |
| `sentinel_records_data_check2` / c | CHECK ((((data ->> 'certificate_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'config_sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'journal_key'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_records_data_check3` / c | CHECK ((((length((data ->> 'site'::text)) >= 1) AND (length((data ->> 'site'::text)) <= 128)) AND (octet_length((data)::text) <= 32768))) | false / false |
| `sentinel_records_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_records_protocol` / c | CHECK ((((data ->> 'format'::text) = 'aether/sentinel-record/v1'::text) AND ((data ->> 'category'::text) = ANY (ARRAY['software_inventory'::text, 'file_integrity'::text])) AND ((data ->> 'stream'::text) = 'events'::text) AND ((data ->> 'state'::text) = 'accepted'::text))) | false / false |
| `sentinel_records_version_check` / c | CHECK ((version = 1)) | false / false |
| `sentinel_records_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_records_workspace_id_agent_id_producer_id_sequence_key` / u | UNIQUE (workspace_id, agent_id, producer_id, sequence) | false / false |
| `sentinel_records_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_records_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_records_workspace_id_source_id_fkey` / f | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) | false / false |
| `typed_receipt_commit` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |

| Index | Definition |
| --- | --- |
| `sentinel_records_pkey` | CREATE UNIQUE INDEX sentinel_records_pkey ON public.sentinel_records USING btree (workspace_id, id) |
| `sentinel_records_workspace_id_agent_id_producer_id_sequence_key` | CREATE UNIQUE INDEX sentinel_records_workspace_id_agent_id_producer_id_sequence_key ON public.sentinel_records USING btree (workspace_id, agent_id, producer_id, sequence) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_samples

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |
| `source_id` | uuid | true | s | ((data ->> 'source_id'::text))::uuid |
| `producer_id` | uuid | true | s | ((data ->> 'producer_id'::text))::uuid |
| `sequence` | text | true | s | (data ->> 'sequence'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_samples_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_samples_check1` / c | CHECK (((sequence ~ '^[1-9][0-9]{0,19}$'::text) AND ((data ->> 'sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'journal_key'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_samples_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'receipt_id'::text, 'site'::text, 'asset_id'::text, 'source_id'::text, 'agent_id'::text, 'producer_id'::text, 'sequence'::text, 'certificate_sha256'::text, 'config_revision'::text, 'config_sha256'::text, 'collector'::text, 'sha256'::text, 'journal_key'::text, 'received_at'::text, 'observed_at'::text, 'measurements'::text, 'state'::text, 'projection_offset'::text, 'projection_attempts'::text, 'generation'::text])) | false / false |
| `sentinel_samples_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['accepted'::text, 'indexed'::text, 'retry_pending'::text, 'quarantined'::text]))) | false / false |
| `sentinel_samples_data_check2` / c | CHECK ((((((data ->> 'measurements'::text))::integer >= 0) AND (((data ->> 'measurements'::text))::integer <= 4096)) AND ((((data ->> 'projection_offset'::text))::integer >= 0) AND (((data ->> 'projection_offset'::text))::integer <= ((data ->> 'measurements'::text))::integer)) AND (((data ->> 'projection_attempts'::text))::bigint >= 0) AND (((data ->> 'generation'::text))::bigint >= 0))) | false / false |
| `sentinel_samples_data_check3` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `sentinel_samples_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_samples_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_samples_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_samples_workspace_id_agent_id_producer_id_sequence_key` / u | UNIQUE (workspace_id, agent_id, producer_id, sequence) | false / false |
| `sentinel_samples_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_samples_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_samples_workspace_id_source_id_fkey` / f | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_pending_projection` | CREATE INDEX sentinel_pending_projection ON public.sentinel_samples USING btree (workspace_id, ((data ->> 'received_at'::text)), id) WHERE ((data ->> 'state'::text) = ANY (ARRAY['accepted'::text, 'retry_pending'::text])) |
| `sentinel_samples_pkey` | CREATE UNIQUE INDEX sentinel_samples_pkey ON public.sentinel_samples USING btree (workspace_id, id) |
| `sentinel_samples_workspace_id_agent_id_producer_id_sequence_key` | CREATE UNIQUE INDEX sentinel_samples_workspace_id_agent_id_producer_id_sequence_key ON public.sentinel_samples USING btree (workspace_id, agent_id, producer_id, sequence) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_software_publications

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `snapshot_id` | uuid | true | s | ((data ->> 'snapshot_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_software_publications_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'agent_id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_software_publications_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'agent_id'::text, 'asset_id'::text, 'site'::text, 'snapshot_id'::text, 'observed_at'::text, 'scope_sha256'::text, 'reviewed_by'::text, 'reviewed_at'::text])) | false / false |
| `sentinel_software_publications_data_check1` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `sentinel_software_publications_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_software_publications_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_software_publications_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_software_publications_workspace_id_id_fkey` / f | FOREIGN KEY (workspace_id, id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_software_publications_workspace_id_snapshot_id_fkey` / f | FOREIGN KEY (workspace_id, snapshot_id) REFERENCES sentinel_software_snapshots(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `sentinel_software_publications_pkey` | CREATE UNIQUE INDEX sentinel_software_publications_pkey ON public.sentinel_software_publications USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sentinel_software_snapshots

Owner: Native Sentinel control/projection. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `agent_id` | uuid | true | s | ((data ->> 'agent_id'::text))::uuid |
| `asset_id` | uuid | true | s | ((data ->> 'asset_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sentinel_software_snapshots_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `sentinel_software_snapshots_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'agent_id'::text, 'asset_id'::text, 'site'::text, 'source_id'::text, 'sha256'::text, 'observed_at'::text, 'received_at'::text, 'manager'::text, 'source_generation'::text, 'scope_sha256'::text, 'collection_state'::text, 'package_count'::text, 'state'::text, 'config_revision'::text, 'config_sha256'::text, 'configuration_proposed_by'::text, 'configuration_approved_by'::text])) | false / false |
| `sentinel_software_snapshots_data_check1` / c | CHECK ((((data ->> 'manager'::text) = 'dpkg'::text) AND ((data ->> 'collection_state'::text) = ANY (ARRAY['complete'::text, 'partial'::text, 'unavailable'::text])) AND ((((data ->> 'package_count'::text))::integer >= 0) AND (((data ->> 'package_count'::text))::integer <= 16384)))) | false / false |
| `sentinel_software_snapshots_data_check2` / c | CHECK ((((data ->> 'state'::text) = ANY (ARRAY['pending'::text, 'published'::text, 'stale'::text, 'quarantined'::text])) AND ((data ->> 'sha256'::text) ~ '^[a-f0-9]{64}$'::text) AND ((data ->> 'scope_sha256'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_software_snapshots_data_check3` / c | CHECK ((((data ->> 'collection_state'::text) <> 'complete'::text) OR ((data ->> 'source_generation'::text) ~ '^[a-f0-9]{64}$'::text))) | false / false |
| `sentinel_software_snapshots_data_check4` / c | CHECK ((((data ->> 'state'::text) <> 'published'::text) OR (((data ->> 'collection_state'::text) = 'complete'::text) AND (data ?& ARRAY['reviewed_by'::text, 'reviewed_at'::text, 'review_reason'::text, 'basis_snapshot_id'::text])))) | false / false |
| `sentinel_software_snapshots_data_check5` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `sentinel_software_snapshots_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `sentinel_software_snapshots_version_check` / c | CHECK ((version > 0)) | false / false |
| `sentinel_software_snapshots_workspace_id_agent_id_fkey` / f | FOREIGN KEY (workspace_id, agent_id) REFERENCES sentinel_agents(workspace_id, id) | false / false |
| `sentinel_software_snapshots_workspace_id_asset_id_fkey` / f | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) | false / false |
| `sentinel_software_snapshots_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `sentinel_software_snapshots_workspace_id_id_fkey` / f | FOREIGN KEY (workspace_id, id) REFERENCES sentinel_records(workspace_id, id) | false / false |
| `typed_publication_commit` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |

| Index | Definition |
| --- | --- |
| `sentinel_software_latest` | CREATE INDEX sentinel_software_latest ON public.sentinel_software_snapshots USING btree (workspace_id, agent_id, ((data ->> 'received_at'::text)) DESC, id) |
| `sentinel_software_snapshots_pkey` | CREATE UNIQUE INDEX sentinel_software_snapshots_pkey ON public.sentinel_software_snapshots USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### service_catalog_entries

Owner: Service context. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `service_id` | uuid | true | — | — |
| `service_version` | bigint | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `service_catalog_entries_data_check` / c | CHECK ((((data ->> 'kind'::text) IS NOT NULL) AND ((data ->> 'kind'::text) = ANY (ARRAY['proposed'::text, 'approved'::text, 'retired'::text])))) | false / false |
| `service_catalog_entries_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `service_catalog_entries_service_version_check` / c | CHECK ((service_version > 0)) | false / false |
| `service_catalog_entries_workspace_id_service_id_fkey` / f | FOREIGN KEY (workspace_id, service_id) REFERENCES services(workspace_id, id) | false / false |
| `service_catalog_entries_workspace_id_service_id_service_ver_key` / u | UNIQUE (workspace_id, service_id, service_version) | false / false |

| Index | Definition |
| --- | --- |
| `service_catalog_entries_pkey` | CREATE UNIQUE INDEX service_catalog_entries_pkey ON public.service_catalog_entries USING btree (workspace_id, id) |
| `service_catalog_entries_workspace_id_service_id_service_ver_key` | CREATE UNIQUE INDEX service_catalog_entries_workspace_id_service_id_service_ver_key ON public.service_catalog_entries USING btree (workspace_id, service_id, service_version) |
| `service_catalog_history` | CREATE INDEX service_catalog_history ON public.service_catalog_entries USING btree (workspace_id, service_id, service_version DESC) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### services

Owner: Service context. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `catalog_business_owner_id` | uuid | false | s | (NULLIF((((data -> 'service_catalog'::text) -> 'definition'::text) ->> 'business_owner_id'::text), ''::text))::uuid |
| `catalog_technical_owner_id` | uuid | false | s | (NULLIF((((data -> 'service_catalog'::text) -> 'definition'::text) ->> 'technical_owner_id'::text), ''::text))::uuid |
| `candidate_business_owner_id` | uuid | false | s | (NULLIF((((data -> 'catalog_candidate'::text) -> 'definition'::text) ->> 'business_owner_id'::text), ''::text))::uuid |
| `candidate_technical_owner_id` | uuid | false | s | (NULLIF((((data -> 'catalog_candidate'::text) -> 'definition'::text) ->> 'technical_owner_id'::text), ''::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `service_candidate_business_membership` / f | FOREIGN KEY (candidate_business_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `service_candidate_technical_membership` / f | FOREIGN KEY (candidate_technical_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `service_catalog_business_membership` / f | FOREIGN KEY (catalog_business_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `service_catalog_technical_membership` / f | FOREIGN KEY (catalog_technical_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) | false / false |
| `services_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `services_version_check` / c | CHECK ((version > 0)) | false / false |
| `services_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `services_pkey` | CREATE UNIQUE INDEX services_pkey ON public.services USING btree (workspace_id, id) |
| `services_scope_page` | CREATE INDEX services_scope_page ON public.services USING btree (workspace_id, ((data ->> 'site'::text)), id) |
| `services_state_page` | CREATE INDEX services_state_page ON public.services USING btree (workspace_id, ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### sessions

Owner: Identity/workspaces. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `token_hash` | text | true | — | — |
| `user_id` | uuid | true | — | — |
| `csrf` | text | true | — | — |
| `expires_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `sessions_pkey` / p | PRIMARY KEY (token_hash) | false / false |
| `sessions_user_id_fkey` / f | FOREIGN KEY (user_id) REFERENCES users(id) | false / false |

| Index | Definition |
| --- | --- |
| `sessions_expiry` | CREATE INDEX sessions_expiry ON public.sessions USING btree (expires_at) |
| `sessions_pkey` | CREATE UNIQUE INDEX sessions_pkey ON public.sessions USING btree (token_hash) |

### shared_view_versions

Owner: Shared views. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `view_id` | uuid | true | — | — |
| `version` | bigint | true | — | — |
| `data` | jsonb | true | — | — |
| `recorded_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `shared_view_versions_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND (((data ->> 'version'::text))::bigint = version) AND ((data ->> 'id'::text) = (view_id)::text))) | false / false |
| `shared_view_versions_check1` / c | CHECK ((((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND (jsonb_typeof((data -> 'definition'::text)) = 'object'::text))) | false / false |
| `shared_view_versions_data_check` / c | CHECK ((data ?& ARRAY['id'::text, 'version'::text, 'workspace_id'::text, 'owner_id'::text, 'name'::text, 'site'::text, 'state'::text, 'schema_version'::text, 'definition'::text])) | false / false |
| `shared_view_versions_data_check1` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `shared_view_versions_pkey` / p | PRIMARY KEY (workspace_id, view_id, version) | false / false |
| `shared_view_versions_version_check` / c | CHECK (((version >= 1) AND (version <= 200))) | false / false |
| `shared_view_versions_workspace_id_view_id_fkey` / f | FOREIGN KEY (workspace_id, view_id) REFERENCES shared_views(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `shared_view_versions_pkey` | CREATE UNIQUE INDEX shared_view_versions_pkey ON public.shared_view_versions USING btree (workspace_id, view_id, version) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### shared_views

Owner: Shared views. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `owner_id` | uuid | true | s | ((data ->> 'owner_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `shared_views_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `shared_views_check1` / c | CHECK ((((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (jsonb_typeof((data -> 'name'::text)) = 'string'::text) AND ((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 80)))) | false / false |
| `shared_views_data_check` / c | CHECK ((((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'retired'::text])) AND ((data ->> 'schema_version'::text) = '1'::text))) | false / false |
| `shared_views_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'version'::text, 'workspace_id'::text, 'owner_id'::text, 'name'::text, 'site'::text, 'state'::text, 'schema_version'::text, 'definition'::text])) | false / false |
| `shared_views_data_check2` / c | CHECK (((jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND (octet_length((data ->> 'site'::text)) <= 256) AND (jsonb_typeof((data -> 'definition'::text)) = 'object'::text))) | false / false |
| `shared_views_data_check3` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `shared_views_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `shared_views_version_check` / c | CHECK (((version >= 1) AND (version <= 200))) | false / false |
| `shared_views_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `shared_views_workspace_id_owner_id_fkey` / f | FOREIGN KEY (workspace_id, owner_id) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `shared_views_name` | CREATE UNIQUE INDEX shared_views_name ON public.shared_views USING btree (workspace_id, ((data ->> 'site'::text)), lower((data ->> 'name'::text))) |
| `shared_views_pkey` | CREATE UNIQUE INDEX shared_views_pkey ON public.shared_views USING btree (workspace_id, id) |
| `shared_views_scope` | CREATE INDEX shared_views_scope ON public.shared_views USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text)), id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### snmp_endpoint_observations

Owner: Discovery/SNMP. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `run_id` | uuid | true | s | ((data ->> 'run_id'::text))::uuid |
| `plan_id` | uuid | true | s | ((data ->> 'plan_id'::text))::uuid |
| `connector_id` | uuid | true | s | ((data ->> 'connector_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `snmp_endpoint_observations_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `snmp_endpoint_observations_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'snmp_endpoint_observation'::text) AND ((data ->> 'table_source'::text) = ANY (ARRAY['arp'::text, 'fdb'::text])))) | false / false |
| `snmp_endpoint_observations_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'run_id'::text, 'plan_id'::text, 'connector_id'::text, 'site'::text, 'observed_at'::text, 'table_source'::text, 'source_row_id'::text, 'if_index'::text, 'phys_address'::text, 'config_hash'::text, 'profile_hash'::text])) | false / false |
| `snmp_endpoint_observations_data_check2` / c | CHECK ((((length((data ->> 'source_row_id'::text)) >= 1) AND (length((data ->> 'source_row_id'::text)) <= 128)) AND (length((data ->> 'phys_address'::text)) = 17) AND (length((data ->> 'config_hash'::text)) = 64) AND (length((data ->> 'profile_hash'::text)) = 64))) | false / false |
| `snmp_endpoint_observations_data_check3` / c | CHECK (((((data ->> 'if_index'::text))::integer >= 1) AND (((data ->> 'if_index'::text))::integer <= 2147483647))) | false / false |
| `snmp_endpoint_observations_data_check4` / c | CHECK (((((data ->> 'table_source'::text) = 'arp'::text) AND (jsonb_typeof((data -> 'network_address'::text)) = 'string'::text) AND ((length((data ->> 'network_address'::text)) >= 1) AND (length((data ->> 'network_address'::text)) <= 45))) OR (((data ->> 'table_source'::text) = 'fdb'::text) AND (jsonb_typeof((data -> 'network_address'::text)) = 'null'::text)))) | false / false |
| `snmp_endpoint_observations_data_check5` / c | CHECK (((jsonb_typeof((data -> 'if_name'::text)) = 'null'::text) OR ((jsonb_typeof((data -> 'if_name'::text)) = 'string'::text) AND ((length((data ->> 'if_name'::text)) >= 1) AND (length((data ->> 'if_name'::text)) <= 255))))) | false / false |
| `snmp_endpoint_observations_data_check6` / c | CHECK ((octet_length((data)::text) <= 4096)) | false / false |
| `snmp_endpoint_observations_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `snmp_endpoint_observations_version_check` / c | CHECK ((version = 1)) | false / false |
| `snmp_endpoint_observations_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `snmp_endpoint_observations_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `snmp_endpoint_observations_workspace_id_plan_id_fkey` / f | FOREIGN KEY (workspace_id, plan_id) REFERENCES snmp_plans(workspace_id, id) | false / false |
| `snmp_endpoint_observations_workspace_id_run_id_fkey` / f | FOREIGN KEY (workspace_id, run_id) REFERENCES snmp_runs(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `snmp_endpoint_fresh` | CREATE INDEX snmp_endpoint_fresh ON public.snmp_endpoint_observations USING btree (workspace_id, run_id, ((data ->> 'observed_at'::text))) |
| `snmp_endpoint_observations_pkey` | CREATE UNIQUE INDEX snmp_endpoint_observations_pkey ON public.snmp_endpoint_observations USING btree (workspace_id, id) |
| `snmp_endpoint_run` | CREATE INDEX snmp_endpoint_run ON public.snmp_endpoint_observations USING btree (workspace_id, run_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### snmp_plans

Owner: Discovery/SNMP. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `requested_by` | uuid | true | s | ((data ->> 'requested_by'::text))::uuid |
| `approved_by` | uuid | false | s | ((data ->> 'approved_by'::text))::uuid |
| `connector_id` | uuid | false | s | ((data ->> 'connector_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `snmp_plans_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `snmp_plans_check1` / c | CHECK ((((data ->> 'state'::text) <> 'approved'::text) OR ((approved_by IS NOT NULL) AND ((data ->> 'approved_by'::text) <> (data ->> 'requested_by'::text)) AND (data ? 'expires_at'::text)))) | false / false |
| `snmp_plans_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'snmp_plan'::text) AND ((data ->> 'state'::text) = ANY (ARRAY['proposed'::text, 'approved'::text, 'revoked'::text])))) | false / false |
| `snmp_plans_data_check1` / c | CHECK (((jsonb_typeof((data -> 'config'::text)) = 'object'::text) AND (jsonb_typeof((data -> 'site'::text)) = 'string'::text) AND ((length(btrim((data ->> 'site'::text))) >= 1) AND (length(btrim((data ->> 'site'::text))) <= 128)))) | false / false |
| `snmp_plans_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'name'::text, 'site'::text, 'reason'::text, 'config'::text, 'config_hash'::text, 'requested_by'::text, 'state'::text, 'validity_minutes'::text, 'target_count'::text, 'credential_kind'::text, 'profile_hash'::text, 'connector_id'::text])) | false / false |
| `snmp_plans_data_check3` / c | CHECK (((length((data ->> 'config_hash'::text)) = 64) AND (length((data ->> 'profile_hash'::text)) = 64) AND ((((data ->> 'validity_minutes'::text))::integer >= 1) AND (((data ->> 'validity_minutes'::text))::integer <= 1440)) AND ((((data ->> 'target_count'::text))::integer >= 1) AND (((data ->> 'target_count'::text))::integer <= 4)))) | false / false |
| `snmp_plans_data_check4` / c | CHECK ((((data ->> 'credential_kind'::text) = ANY (ARRAY['v2c'::text, 'v3-authPriv'::text])) AND ((length(btrim(((data -> 'config'::text) ->> 'credential_ref'::text))) >= 1) AND (length(btrim(((data -> 'config'::text) ->> 'credential_ref'::text))) <= 32)))) | false / false |
| `snmp_plans_data_check5` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `snmp_plans_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `snmp_plans_version_check` / c | CHECK ((version > 0)) | false / false |
| `snmp_plans_workspace_id_approved_by_fkey` / f | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) | false / false |
| `snmp_plans_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `snmp_plans_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `snmp_plans_workspace_id_requested_by_fkey` / f | FOREIGN KEY (workspace_id, requested_by) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `snmp_plan_scope` | CREATE INDEX snmp_plan_scope ON public.snmp_plans USING btree (workspace_id, ((data ->> 'site'::text)), ((data ->> 'state'::text)), id) |
| `snmp_plans_pkey` | CREATE UNIQUE INDEX snmp_plans_pkey ON public.snmp_plans USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### snmp_runs

Owner: Discovery/SNMP. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `plan_id` | uuid | true | s | ((data ->> 'plan_id'::text))::uuid |
| `requester_id` | uuid | true | s | ((data ->> 'requested_by'::text))::uuid |
| `connector_id` | uuid | true | s | ((data ->> 'connector_id'::text))::uuid |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `snmp_runs_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `snmp_runs_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'snmp_run'::text) AND ((data ->> 'state'::text) = ANY (ARRAY['running'::text, 'completed'::text, 'completed_truncated'::text, 'authorization_changed'::text, 'failed'::text])))) | false / false |
| `snmp_runs_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'plan_id'::text, 'site'::text, 'config_hash'::text, 'connector_id'::text, 'profile_hash'::text, 'requested_by'::text, 'requested_at'::text, 'state'::text, 'lease_until'::text, 'plan_version'::text, 'actor'::text])) | false / false |
| `snmp_runs_data_check2` / c | CHECK (((length((data ->> 'config_hash'::text)) = 64) AND (length((data ->> 'profile_hash'::text)) = 64) AND (((data ->> 'plan_version'::text))::bigint >= 1))) | false / false |
| `snmp_runs_data_check3` / c | CHECK ((octet_length((data)::text) <= 131072)) | false / false |
| `snmp_runs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `snmp_runs_version_check` / c | CHECK ((version > 0)) | false / false |
| `snmp_runs_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `snmp_runs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `snmp_runs_workspace_id_plan_id_fkey` / f | FOREIGN KEY (workspace_id, plan_id) REFERENCES snmp_plans(workspace_id, id) | false / false |
| `snmp_runs_workspace_id_requester_id_fkey` / f | FOREIGN KEY (workspace_id, requester_id) REFERENCES memberships(workspace_id, user_id) | false / false |

| Index | Definition |
| --- | --- |
| `snmp_run_active` | CREATE INDEX snmp_run_active ON public.snmp_runs USING btree (workspace_id, ((data ->> 'state'::text)), ((data ->> 'lease_until'::text))) |
| `snmp_run_plan` | CREATE INDEX snmp_run_plan ON public.snmp_runs USING btree (workspace_id, plan_id, id) |
| `snmp_runs_pkey` | CREATE UNIQUE INDEX snmp_runs_pkey ON public.snmp_runs USING btree (workspace_id, id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### telemetry_admission_buckets

Owner: Telemetry admission. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `scope_key` | text | true | — | — |
| `policy_hash` | text | true | — | — |
| `sample_tokens` | bigint | true | — | — |
| `byte_tokens` | bigint | true | — | — |
| `updated_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `telemetry_admission_buckets_byte_tokens_check` / c | CHECK ((byte_tokens >= 0)) | false / false |
| `telemetry_admission_buckets_pkey` / p | PRIMARY KEY (workspace_id, scope_key) | false / false |
| `telemetry_admission_buckets_policy_hash_check` / c | CHECK ((policy_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `telemetry_admission_buckets_sample_tokens_check` / c | CHECK ((sample_tokens >= 0)) | false / false |
| `telemetry_admission_buckets_scope_key_check` / c | CHECK (((scope_key = ANY (ARRAY['workspace'::text, 'logs:workspace'::text])) OR (scope_key ~ '^(collector:\|logs:source:)[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'::text))) | false / false |
| `telemetry_admission_buckets_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `telemetry_admission_buckets_pkey` | CREATE UNIQUE INDEX telemetry_admission_buckets_pkey ON public.telemetry_admission_buckets USING btree (workspace_id, scope_key) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### telemetry_series_registry

Owner: Telemetry admission. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `series_hash` | text | true | — | — |
| `last_attempt_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `telemetry_series_registry_pkey` / p | PRIMARY KEY (workspace_id, connector_id, series_hash) | false / false |
| `telemetry_series_registry_series_hash_check` / c | CHECK ((series_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `telemetry_series_registry_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `telemetry_series_expiry` | CREATE INDEX telemetry_series_expiry ON public.telemetry_series_registry USING btree (workspace_id, last_attempt_at) |
| `telemetry_series_registry_pkey` | CREATE UNIQUE INDEX telemetry_series_registry_pkey ON public.telemetry_series_registry USING btree (workspace_id, connector_id, series_hash) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### topology_graph_generations

Owner: Topology/network entities. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `revision` | bigint | true | — | — |
| `as_of` | timestamp with time zone | true | — | — |
| `data` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `topology_graph_generations_as_of_check` / c | CHECK (isfinite(as_of)) | false / false |
| `topology_graph_generations_data_check` / c | CHECK (COALESCE(((jsonb_typeof(data) = 'object'::text) AND (jsonb_typeof((data -> 'link_ids'::text)) = 'array'::text) AND (jsonb_array_length((data -> 'link_ids'::text)) <= 1000)), false)) | false / false |
| `topology_graph_generations_data_check1` / c | CHECK ((((data - ARRAY['link_ids'::text]) = '{}'::jsonb) AND (octet_length((data)::text) <= 65536))) | false / false |
| `topology_graph_generations_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `topology_graph_generations_revision_check` / c | CHECK ((revision > 0)) | false / false |
| `topology_graph_generations_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `topology_graph_generations_workspace_id_revision_fkey` / f | FOREIGN KEY (workspace_id, revision) REFERENCES ui_changes(workspace_id, cursor) | false / false |
| `topology_graph_generations_workspace_id_revision_key` / u | UNIQUE (workspace_id, revision) | false / false |

| Index | Definition |
| --- | --- |
| `topology_generations_revision_history` | CREATE INDEX topology_generations_revision_history ON public.topology_graph_generations USING btree (workspace_id, revision DESC, id) |
| `topology_graph_generations_pkey` | CREATE UNIQUE INDEX topology_graph_generations_pkey ON public.topology_graph_generations USING btree (workspace_id, id) |
| `topology_graph_generations_workspace_id_revision_key` | CREATE UNIQUE INDEX topology_graph_generations_workspace_id_revision_key ON public.topology_graph_generations USING btree (workspace_id, revision) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### topology_neighbor_batches

Owner: Topology/network entities. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `observer_asset_id` | uuid | true | — | — |
| `site` | text | true | — | — |
| `profile_id` | uuid | true | — | — |
| `profile_version` | bigint | true | — | — |
| `profile_hash` | text | true | — | — |
| `payload_hash` | text | true | — | — |
| `observed_at` | timestamp with time zone | true | — | — |
| `received_at` | timestamp with time zone | true | — | — |
| `complete` | boolean | true | — | — |
| `item_count` | integer | true | — | — |
| `original` | jsonb | true | — | — |
| `raw_payload` | text | true | — | — |
| `receipt` | jsonb | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `topology_batch_projection_commit` / t | TRIGGER DEFERRABLE INITIALLY DEFERRED | true / true |
| `topology_neighbor_batches_check` / c | CHECK ((payload_hash = encode(sha256(convert_to(raw_payload, 'UTF8'::name)), 'hex'::text))) | false / false |
| `topology_neighbor_batches_check1` / c | CHECK ((original = (raw_payload)::jsonb)) | false / false |
| `topology_neighbor_batches_check2` / c | CHECK (COALESCE(((jsonb_typeof(original) = 'object'::text) AND ((original ->> 'schema_version'::text) = '1'::text) AND ((original ->> 'batch_id'::text) = (id)::text) AND ((original ->> 'profile_hash'::text) = profile_hash) AND (((original ->> 'observed_at'::text))::timestamp with time zone = observed_at) AND (jsonb_typeof((original -> 'complete'::text)) = 'boolean'::text) AND (((original ->> 'complete'::text))::boolean = complete) AND (jsonb_typeof((original -> 'observations'::text)) = 'array'::text) AND (jsonb_array_length((original -> 'observations'::text)) = item_count)), false)) | false / false |
| `topology_neighbor_batches_check3` / c | CHECK (COALESCE(((jsonb_typeof(receipt) = 'object'::text) AND ((receipt ->> 'batch_id'::text) = (id)::text) AND (((receipt ->> 'received_at'::text))::timestamp with time zone = received_at) AND (((receipt ->> 'accepted_count'::text))::integer = item_count) AND ((receipt ->> 'profile_hash'::text) = profile_hash) AND ((receipt ->> 'payload_hash'::text) = payload_hash)), false)) | false / false |
| `topology_neighbor_batches_check4` / c | CHECK ((isfinite(observed_at) AND isfinite(received_at) AND (observed_at <= (received_at + '00:00:30'::interval)))) | false / false |
| `topology_neighbor_batches_item_count_check` / c | CHECK (((item_count >= 0) AND (item_count <= 100))) | false / false |
| `topology_neighbor_batches_original_check` / c | CHECK (((original - ARRAY['schema_version'::text, 'batch_id'::text, 'profile_hash'::text, 'observed_at'::text, 'complete'::text, 'observations'::text]) = '{}'::jsonb)) | false / false |
| `topology_neighbor_batches_payload_hash_check` / c | CHECK ((payload_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `topology_neighbor_batches_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `topology_neighbor_batches_profile_hash_check` / c | CHECK ((profile_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `topology_neighbor_batches_profile_version_check` / c | CHECK ((profile_version > 0)) | false / false |
| `topology_neighbor_batches_raw_payload_check` / c | CHECK (((octet_length(raw_payload) >= 1) AND (octet_length(raw_payload) <= 262144))) | false / false |
| `topology_neighbor_batches_receipt_check` / c | CHECK (((receipt - ARRAY['batch_id'::text, 'received_at'::text, 'accepted_count'::text, 'profile_hash'::text, 'payload_hash'::text]) = '{}'::jsonb)) | false / false |
| `topology_neighbor_batches_site_check` / c | CHECK (((length(btrim(site)) >= 1) AND (length(btrim(site)) <= 128))) | false / false |
| `topology_neighbor_batches_workspace_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) | false / false |
| `topology_neighbor_batches_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `topology_neighbor_batches_workspace_id_id_connector_id_obse_key` / u | UNIQUE (workspace_id, id, connector_id, observer_asset_id) | false / false |
| `topology_neighbor_batches_workspace_id_observer_asset_id_c_fkey` / f | FOREIGN KEY (workspace_id, observer_asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |

| Index | Definition |
| --- | --- |
| `topology_batches_observer_history` | CREATE INDEX topology_batches_observer_history ON public.topology_neighbor_batches USING btree (workspace_id, observer_asset_id, received_at DESC, id) |
| `topology_batches_source_history` | CREATE INDEX topology_batches_source_history ON public.topology_neighbor_batches USING btree (workspace_id, connector_id, received_at DESC, id) |
| `topology_neighbor_batches_pkey` | CREATE UNIQUE INDEX topology_neighbor_batches_pkey ON public.topology_neighbor_batches USING btree (workspace_id, id) |
| `topology_neighbor_batches_workspace_id_id_connector_id_obse_key` | CREATE UNIQUE INDEX topology_neighbor_batches_workspace_id_id_connector_id_obse_key ON public.topology_neighbor_batches USING btree (workspace_id, id, connector_id, observer_asset_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### topology_neighbor_links

Owner: Topology/network entities. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `connector_id` | uuid | true | — | — |
| `observer_asset_id` | uuid | true | — | — |
| `remote_asset_id` | uuid | false | — | — |
| `site` | text | true | — | — |
| `batch_id` | uuid | true | — | — |
| `item_ordinal` | integer | true | — | — |
| `profile_id` | uuid | true | — | — |
| `profile_hash` | text | true | — | — |
| `observed_at` | timestamp with time zone | true | — | — |
| `received_at` | timestamp with time zone | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | 1 |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `topology_neighbor_links_data_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND (octet_length((data)::text) <= 16384))) | false / false |
| `topology_neighbor_links_item_ordinal_check` / c | CHECK (((item_ordinal >= 0) AND (item_ordinal <= 99))) | false / false |
| `topology_neighbor_links_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `topology_neighbor_links_profile_hash_check` / c | CHECK ((profile_hash ~ '^[a-f0-9]{64}$'::text)) | false / false |
| `topology_neighbor_links_version_check` / c | CHECK ((version = 1)) | false / false |
| `topology_neighbor_links_workspace_id_batch_id_connector_id_fkey` / f | FOREIGN KEY (workspace_id, batch_id, connector_id, observer_asset_id) REFERENCES topology_neighbor_batches(workspace_id, id, connector_id, observer_asset_id) | false / false |
| `topology_neighbor_links_workspace_id_batch_id_item_ordinal_key` / u | UNIQUE (workspace_id, batch_id, item_ordinal) | false / false |
| `topology_neighbor_links_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `topology_neighbor_links_workspace_id_observer_asset_id_con_fkey` / f | FOREIGN KEY (workspace_id, observer_asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) | false / false |
| `topology_neighbor_links_workspace_id_remote_asset_id_fkey` / f | FOREIGN KEY (workspace_id, remote_asset_id) REFERENCES assets(workspace_id, id) | false / false |

| Index | Definition |
| --- | --- |
| `topology_links_latest_source_row` | CREATE INDEX topology_links_latest_source_row ON public.topology_neighbor_links USING btree (workspace_id, profile_id, ((data ->> 'source_row_id'::text)), observed_at DESC, received_at DESC, id DESC) |
| `topology_links_observer_history` | CREATE INDEX topology_links_observer_history ON public.topology_neighbor_links USING btree (workspace_id, observer_asset_id, received_at DESC, id) |
| `topology_links_remote` | CREATE INDEX topology_links_remote ON public.topology_neighbor_links USING btree (workspace_id, remote_asset_id, id) WHERE (remote_asset_id IS NOT NULL) |
| `topology_links_source_history` | CREATE INDEX topology_links_source_history ON public.topology_neighbor_links USING btree (workspace_id, connector_id, received_at DESC, id) |
| `topology_neighbor_links_pkey` | CREATE UNIQUE INDEX topology_neighbor_links_pkey ON public.topology_neighbor_links USING btree (workspace_id, id) |
| `topology_neighbor_links_workspace_id_batch_id_item_ordinal_key` | CREATE UNIQUE INDEX topology_neighbor_links_workspace_id_batch_id_item_ordinal_key ON public.topology_neighbor_links USING btree (workspace_id, batch_id, item_ordinal) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### ui_changes

Owner: Audit/mutations/UI stream. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `cursor` | bigint | true | — | — |
| `kind` | text | true | — | — |
| `resource_id` | text | true | — | — |
| `site` | text | true | — | ''::text |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `ui_changes_pkey` / p | PRIMARY KEY (workspace_id, cursor) | false / false |
| `ui_changes_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `ui_changes_pkey` | CREATE UNIQUE INDEX ui_changes_pkey ON public.ui_changes USING btree (workspace_id, cursor) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### ui_cursors

Owner: Audit/mutations/UI stream. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `cursor` | bigint | true | — | 0 |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `ui_cursors_pkey` / p | PRIMARY KEY (workspace_id) | false / false |
| `ui_cursors_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `ui_cursors_pkey` | CREATE UNIQUE INDEX ui_cursors_pkey ON public.ui_cursors USING btree (workspace_id) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### users

Owner: Identity/workspaces. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `id` | uuid | true | — | — |
| `username` | text | true | — | — |
| `name` | text | true | — | — |
| `password_hash` | text | true | — | ''::text |
| `issuer` | text | true | — | — |
| `subject` | text | true | — | — |
| `active` | boolean | true | — | true |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `users_issuer_subject_key` / u | UNIQUE (issuer, subject) | false / false |
| `users_pkey` / p | PRIMARY KEY (id) | false / false |
| `users_username_key` / u | UNIQUE (username) | false / false |

| Index | Definition |
| --- | --- |
| `users_issuer_subject_key` | CREATE UNIQUE INDEX users_issuer_subject_key ON public.users USING btree (issuer, subject) |
| `users_pkey` | CREATE UNIQUE INDEX users_pkey ON public.users USING btree (id) |
| `users_username_key` | CREATE UNIQUE INDEX users_username_key ON public.users USING btree (username) |

### vlan_entities

Owner: Topology/network entities. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `vlan_id` | bigint | true | s | ((data ->> 'vlan_id'::text))::bigint |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `vlan_entities_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `vlan_entities_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'vlan_entity'::text))) | false / false |
| `vlan_entities_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['active'::text, 'retracted'::text]))) | false / false |
| `vlan_entities_data_check10` / c | CHECK (((data ->> 'source'::text) = ANY (ARRAY['manual'::text, 'snmp_run'::text, 'lldp_observer'::text]))) | false / false |
| `vlan_entities_data_check11` / c | CHECK ((((data ->> 'source'::text) = 'manual'::text) OR ((length(btrim((data ->> 'source_ref'::text))) >= 1) AND (length(btrim((data ->> 'source_ref'::text))) <= 128)))) | false / false |
| `vlan_entities_data_check12` / c | CHECK (((length((data ->> 'source_ref'::text)) <= 128) AND (length((data ->> 'reason'::text)) <= 4000))) | false / false |
| `vlan_entities_data_check13` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `vlan_entities_data_check14` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `vlan_entities_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'vlan_id'::text, 'name'::text, 'device'::text, 'if_index'::text, 'if_name'::text, 'source'::text, 'source_ref'::text, 'observed_at'::text, 'state'::text, 'reason'::text])) | false / false |
| `vlan_entities_data_check3` / c | CHECK (((((data ->> 'vlan_id'::text))::integer >= 1) AND (((data ->> 'vlan_id'::text))::integer <= 4094))) | false / false |
| `vlan_entities_data_check4` / c | CHECK (((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 128))) | false / false |
| `vlan_entities_data_check5` / c | CHECK (((length(btrim((data ->> 'device'::text))) >= 1) AND (length(btrim((data ->> 'device'::text))) <= 128))) | false / false |
| `vlan_entities_data_check6` / c | CHECK ((length((data ->> 'if_name'::text)) <= 255)) | false / false |
| `vlan_entities_data_check7` / c | CHECK ((jsonb_typeof((data -> 'if_index'::text)) = ANY (ARRAY['null'::text, 'number'::text]))) | false / false |
| `vlan_entities_data_check8` / c | CHECK ((((data -> 'if_index'::text) IS NULL) OR ((data -> 'if_index'::text) = 'null'::jsonb) OR ((((data ->> 'if_index'::text))::integer >= 1) AND (((data ->> 'if_index'::text))::integer <= 2147483647)))) | false / false |
| `vlan_entities_data_check9` / c | CHECK (((NOT (((data -> 'if_index'::text) IS NULL) OR ((data -> 'if_index'::text) = 'null'::jsonb))) OR (length((data ->> 'if_name'::text)) > 0))) | false / false |
| `vlan_entities_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `vlan_entities_version_check` / c | CHECK ((version > 0)) | false / false |
| `vlan_entities_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `vlan_entities_pkey` | CREATE UNIQUE INDEX vlan_entities_pkey ON public.vlan_entities USING btree (workspace_id, id) |
| `vlan_entity_scope` | CREATE INDEX vlan_entity_scope ON public.vlan_entities USING btree (workspace_id, state, vlan_id, id) |

### worker_heartbeats

Owner: Event scheduling. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `worker_id` | text | true | — | — |
| `kind` | text | true | — | — |
| `last_success_at` | timestamp with time zone | true | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `worker_heartbeats_kind_check` / c | CHECK ((kind = ANY (ARRAY['event'::text, 'paging'::text, 'coverage'::text]))) | false / false |
| `worker_heartbeats_pkey` / p | PRIMARY KEY (worker_id) | false / false |

| Index | Definition |
| --- | --- |
| `worker_heartbeats_pkey` | CREATE UNIQUE INDEX worker_heartbeats_pkey ON public.worker_heartbeats USING btree (worker_id) |
| `worker_liveness` | CREATE INDEX worker_liveness ON public.worker_heartbeats USING btree (kind, last_success_at) |

### workspace_lifecycle

Owner: Identity/workspaces. Workspace column: true. RLS: true. FORCE: true.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `version` | bigint | true | — | — |
| `actor` | text | true | — | — |
| `previous_state` | text | true | — | — |
| `next_state` | text | true | — | — |
| `reason` | text | true | — | — |
| `created_at` | timestamp with time zone | true | — | now() |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `workspace_lifecycle_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `workspace_lifecycle_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |
| `workspace_lifecycle_workspace_id_version_key` / u | UNIQUE (workspace_id, version) | false / false |

| Index | Definition |
| --- | --- |
| `workspace_lifecycle_pkey` | CREATE UNIQUE INDEX workspace_lifecycle_pkey ON public.workspace_lifecycle USING btree (workspace_id, id) |
| `workspace_lifecycle_workspace_id_version_key` | CREATE UNIQUE INDEX workspace_lifecycle_workspace_id_version_key ON public.workspace_lifecycle USING btree (workspace_id, version) |

| Policy / command / roles | USING | WITH CHECK |
| --- | --- | --- |
| workspace_boundary / ALL / public | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) | (workspace_id = (NULLIF(current_setting('app.workspace_id'::text, true), ''::text))::uuid) |

### workspaces

Owner: Identity/workspaces. Workspace column: false. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `id` | uuid | true | — | — |
| `name` | text | true | — | — |
| `state` | text | true | — | 'active'::text |
| `version` | bigint | true | — | 1 |
| `created_at` | timestamp with time zone | true | — | now() |
| `updated_at` | timestamp with time zone | true | — | now() |
| `state_reason` | text | true | — | ''::text |
| `archived_at` | timestamp with time zone | false | — | — |
| `retention_until` | timestamp with time zone | false | — | — |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `workspaces_pkey` / p | PRIMARY KEY (id) | false / false |
| `workspaces_state_check` / c | CHECK ((state = ANY (ARRAY['active'::text, 'suspended'::text, 'archived'::text]))) | false / false |
| `workspaces_version_check` / c | CHECK ((version > 0)) | false / false |

| Index | Definition |
| --- | --- |
| `workspaces_pkey` | CREATE UNIQUE INDEX workspaces_pkey ON public.workspaces USING btree (id) |

### zeek_observations

Owner: Zeek evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `sensor_key` | text | true | s | (data ->> 'sensor_key'::text) |
| `run_key` | text | true | s | (data ->> 'run_key'::text) |
| `epoch` | bigint | true | s | ((data ->> 'epoch'::text))::bigint |
| `state` | text | true | s | (data ->> 'state'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `zeek_observations_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `zeek_observations_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'zeek_observation'::text))) | false / false |
| `zeek_observations_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['live'::text, 'final'::text]))) | false / false |
| `zeek_observations_data_check10` / c | CHECK (((jsonb_typeof((data -> 'sessions'::text)) = 'array'::text) AND (jsonb_array_length((data -> 'sessions'::text)) <= 2000))) | false / false |
| `zeek_observations_data_check11` / c | CHECK ((jsonb_typeof((data -> 'truncated'::text)) = 'boolean'::text)) | false / false |
| `zeek_observations_data_check12` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 2000))) | false / false |
| `zeek_observations_data_check13` / c | CHECK ((octet_length((data)::text) <= 262144)) | false / false |
| `zeek_observations_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'sensor_key'::text, 'run_key'::text, 'epoch'::text, 'state'::text, 'observed_at'::text, 'window_from'::text, 'window_to'::text, 'sessions'::text, 'truncated'::text, 'received_at'::text, 'reason'::text])) | false / false |
| `zeek_observations_data_check3` / c | CHECK (((data ->> 'sensor_key'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_observations_data_check4` / c | CHECK (((data ->> 'run_key'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_observations_data_check5` / c | CHECK (((((data ->> 'epoch'::text))::bigint >= 1) AND (((data ->> 'epoch'::text))::bigint <= 256))) | false / false |
| `zeek_observations_data_check6` / c | CHECK (((length(btrim((data ->> 'observed_at'::text))) >= 20) AND (length(btrim((data ->> 'observed_at'::text))) <= 40))) | false / false |
| `zeek_observations_data_check7` / c | CHECK (((length(btrim((data ->> 'window_from'::text))) >= 20) AND (length(btrim((data ->> 'window_from'::text))) <= 40))) | false / false |
| `zeek_observations_data_check8` / c | CHECK (((length(btrim((data ->> 'window_to'::text))) >= 20) AND (length(btrim((data ->> 'window_to'::text))) <= 40))) | false / false |
| `zeek_observations_data_check9` / c | CHECK (((data ->> 'window_from'::text) < (data ->> 'window_to'::text))) | false / false |
| `zeek_observations_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `zeek_observations_version_check` / c | CHECK ((version > 0)) | false / false |
| `zeek_observations_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `zeek_observation_epoch` | CREATE UNIQUE INDEX zeek_observation_epoch ON public.zeek_observations USING btree (workspace_id, sensor_key, run_key, epoch) |
| `zeek_observation_scope` | CREATE INDEX zeek_observation_scope ON public.zeek_observations USING btree (workspace_id, sensor_key, run_key, epoch DESC) |
| `zeek_observations_pkey` | CREATE UNIQUE INDEX zeek_observations_pkey ON public.zeek_observations USING btree (workspace_id, id) |

### zeek_runs

Owner: Zeek evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `sensor_key` | text | true | s | (data ->> 'sensor_key'::text) |
| `run_key` | text | true | s | (data ->> 'run_key'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `zeek_runs_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `zeek_runs_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'zeek_run'::text))) | false / false |
| `zeek_runs_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['complete'::text, 'partial'::text, 'unknown_loss'::text]))) | false / false |
| `zeek_runs_data_check10` / c | CHECK (((data ->> 'window_from'::text) < (data ->> 'window_to'::text))) | false / false |
| `zeek_runs_data_check11` / c | CHECK ((jsonb_typeof((data -> 'paths'::text)) = 'array'::text)) | false / false |
| `zeek_runs_data_check12` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `zeek_runs_data_check13` / c | CHECK ((octet_length((data)::text) <= 65536)) | false / false |
| `zeek_runs_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'sensor_key'::text, 'run_key'::text, 'deployment'::text, 'engine_version'::text, 'script_hash'::text, 'window_from'::text, 'window_to'::text, 'observed_at'::text, 'packets'::text, 'paths'::text, 'state'::text, 'received_at'::text, 'reason'::text])) | false / false |
| `zeek_runs_data_check3` / c | CHECK (((data ->> 'sensor_key'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_runs_data_check4` / c | CHECK (((data ->> 'run_key'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_runs_data_check5` / c | CHECK (((data ->> 'deployment'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_runs_data_check6` / c | CHECK (((data ->> 'engine_version'::text) ~ '^[A-Za-z0-9_.:+~-]{1,64}$'::text)) | false / false |
| `zeek_runs_data_check7` / c | CHECK (((data ->> 'script_hash'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `zeek_runs_data_check8` / c | CHECK ((jsonb_typeof((data -> 'packets'::text)) = 'object'::text)) | false / false |
| `zeek_runs_data_check9` / c | CHECK ((((data -> 'packets'::text) ->> 'state'::text) = ANY (ARRAY['measured'::text, 'unknown'::text]))) | false / false |
| `zeek_runs_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `zeek_runs_version_check` / c | CHECK ((version > 0)) | false / false |
| `zeek_runs_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `zeek_run_scope` | CREATE INDEX zeek_run_scope ON public.zeek_runs USING btree (workspace_id, sensor_key, ((data ->> 'window_to'::text)) DESC, id) |
| `zeek_runs_pkey` | CREATE UNIQUE INDEX zeek_runs_pkey ON public.zeek_runs USING btree (workspace_id, id) |

### zeek_sensor_keys

Owner: Zeek evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `sensor_key` | text | true | s | (data ->> 'sensor_key'::text) |
| `key_id` | text | true | s | (data ->> 'key_id'::text) |
| `fingerprint` | text | true | s | (data ->> 'fingerprint'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `zeek_sensor_keys_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `zeek_sensor_keys_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'zeek_sensor_key'::text))) | false / false |
| `zeek_sensor_keys_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['enrolled'::text, 'retired'::text]))) | false / false |
| `zeek_sensor_keys_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'sensor_key'::text, 'key_id'::text, 'public_key'::text, 'fingerprint'::text, 'algorithm'::text, 'state'::text, 'reason'::text])) | false / false |
| `zeek_sensor_keys_data_check3` / c | CHECK (((data ->> 'algorithm'::text) = 'ed25519'::text)) | false / false |
| `zeek_sensor_keys_data_check4` / c | CHECK ((((length((data ->> 'sensor_key'::text)) >= 1) AND (length((data ->> 'sensor_key'::text)) <= 255)) AND ((data ->> 'sensor_key'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `zeek_sensor_keys_data_check5` / c | CHECK ((((length((data ->> 'key_id'::text)) >= 1) AND (length((data ->> 'key_id'::text)) <= 255)) AND ((data ->> 'key_id'::text) !~ '[[:space:]\x00]'::text))) | false / false |
| `zeek_sensor_keys_data_check6` / c | CHECK (((data ->> 'fingerprint'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `zeek_sensor_keys_data_check7` / c | CHECK (((length(btrim((data ->> 'public_key'::text))) >= 44) AND (length(btrim((data ->> 'public_key'::text))) <= 88))) | false / false |
| `zeek_sensor_keys_data_check8` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `zeek_sensor_keys_data_check9` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `zeek_sensor_keys_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `zeek_sensor_keys_version_check` / c | CHECK ((version > 0)) | false / false |
| `zeek_sensor_keys_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `zeek_sensor_keys_pkey` | CREATE UNIQUE INDEX zeek_sensor_keys_pkey ON public.zeek_sensor_keys USING btree (workspace_id, id) |
| `zeek_sensor_keys_sensor_fingerprint_idx` | CREATE UNIQUE INDEX zeek_sensor_keys_sensor_fingerprint_idx ON public.zeek_sensor_keys USING btree (workspace_id, sensor_key, fingerprint) |
| `zeek_sensor_keys_sensor_key_id_idx` | CREATE UNIQUE INDEX zeek_sensor_keys_sensor_key_id_idx ON public.zeek_sensor_keys USING btree (workspace_id, sensor_key, key_id) |
| `zeek_sensor_keys_workspace_idx` | CREATE INDEX zeek_sensor_keys_workspace_idx ON public.zeek_sensor_keys USING btree (workspace_id, state) |

### zeek_sensor_receipts

Owner: Zeek evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `sensor_key` | text | true | s | (data ->> 'sensor_key'::text) |
| `key_id` | text | true | s | (data ->> 'key_id'::text) |
| `sequence` | bigint | true | s | ((data ->> 'sequence'::text))::bigint |
| `nonce` | text | true | s | (data ->> 'nonce'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `zeek_sensor_receipts_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `zeek_sensor_receipts_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'zeek_sensor_receipt'::text))) | false / false |
| `zeek_sensor_receipts_data_check1` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'sensor_key'::text, 'key_id'::text, 'sequence'::text, 'nonce'::text, 'envelope_sha256'::text, 'accepted_at'::text])) | false / false |
| `zeek_sensor_receipts_data_check2` / c | CHECK ((((data ->> 'sequence'::text))::bigint > 0)) | false / false |
| `zeek_sensor_receipts_data_check3` / c | CHECK (((data ->> 'nonce'::text) ~ '^[0-9a-f]{32}$'::text)) | false / false |
| `zeek_sensor_receipts_data_check4` / c | CHECK (((data ->> 'envelope_sha256'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `zeek_sensor_receipts_data_check5` / c | CHECK ((octet_length((data)::text) <= 16384)) | false / false |
| `zeek_sensor_receipts_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `zeek_sensor_receipts_version_check` / c | CHECK ((version > 0)) | false / false |
| `zeek_sensor_receipts_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `zeek_sensor_receipts_nonce_idx` | CREATE UNIQUE INDEX zeek_sensor_receipts_nonce_idx ON public.zeek_sensor_receipts USING btree (workspace_id, nonce) |
| `zeek_sensor_receipts_pkey` | CREATE UNIQUE INDEX zeek_sensor_receipts_pkey ON public.zeek_sensor_receipts USING btree (workspace_id, id) |
| `zeek_sensor_receipts_sensor_idx` | CREATE INDEX zeek_sensor_receipts_sensor_idx ON public.zeek_sensor_receipts USING btree (workspace_id, sensor_key) |
| `zeek_sensor_receipts_sequence_idx` | CREATE UNIQUE INDEX zeek_sensor_receipts_sequence_idx ON public.zeek_sensor_receipts USING btree (workspace_id, sensor_key, key_id, sequence) |

### zeek_sensors

Owner: Zeek evidence/transport. Workspace column: true. RLS: false. FORCE: false.

| Column | Type | NOT NULL | Generated marker | Default / generation expression |
| --- | --- | --- | --- | --- |
| `workspace_id` | uuid | true | — | — |
| `id` | uuid | true | — | — |
| `data` | jsonb | true | — | — |
| `version` | bigint | true | — | — |
| `state` | text | true | s | (data ->> 'state'::text) |
| `sensor_key` | text | true | s | (data ->> 'sensor_key'::text) |

| Constraint / kind | Definition | Deferrable / initially deferred |
| --- | --- | --- |
| `zeek_sensors_check` / c | CHECK (((jsonb_typeof(data) = 'object'::text) AND ((data ->> 'id'::text) = (id)::text) AND ((data ->> 'workspace_id'::text) = (workspace_id)::text) AND (((data ->> 'version'::text))::bigint = version))) | false / false |
| `zeek_sensors_data_check` / c | CHECK ((((data ->> 'schema_version'::text) = '1'::text) AND ((data ->> 'record_type'::text) = 'zeek_sensor'::text))) | false / false |
| `zeek_sensors_data_check1` / c | CHECK (((data ->> 'state'::text) = ANY (ARRAY['enrolled'::text, 'retired'::text]))) | false / false |
| `zeek_sensors_data_check10` / c | CHECK (((data ->> 'script_hash'::text) ~ '^[0-9a-f]{64}$'::text)) | false / false |
| `zeek_sensors_data_check11` / c | CHECK (((jsonb_typeof((data -> 'paths'::text)) = 'array'::text) AND ((jsonb_array_length((data -> 'paths'::text)) >= 1) AND (jsonb_array_length((data -> 'paths'::text)) <= 16)))) | false / false |
| `zeek_sensors_data_check12` / c | CHECK (((length(btrim((data ->> 'reason'::text))) >= 1) AND (length(btrim((data ->> 'reason'::text))) <= 4000))) | false / false |
| `zeek_sensors_data_check13` / c | CHECK ((octet_length((data)::text) <= 32768)) | false / false |
| `zeek_sensors_data_check2` / c | CHECK ((data ?& ARRAY['id'::text, 'workspace_id'::text, 'version'::text, 'schema_version'::text, 'record_type'::text, 'sensor_key'::text, 'name'::text, 'site'::text, 'deployment'::text, 'engine_version'::text, 'mode'::text, 'scripts'::text, 'script_hash'::text, 'paths'::text, 'state'::text, 'reason'::text])) | false / false |
| `zeek_sensors_data_check3` / c | CHECK (((data ->> 'sensor_key'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_sensors_data_check4` / c | CHECK (((length(btrim((data ->> 'name'::text))) >= 1) AND (length(btrim((data ->> 'name'::text))) <= 120))) | false / false |
| `zeek_sensors_data_check5` / c | CHECK (((length(btrim((data ->> 'site'::text))) >= 1) AND (length(btrim((data ->> 'site'::text))) <= 120))) | false / false |
| `zeek_sensors_data_check6` / c | CHECK (((data ->> 'deployment'::text) ~ '^[A-Za-z0-9_.:-]{1,120}$'::text)) | false / false |
| `zeek_sensors_data_check7` / c | CHECK (((data ->> 'engine_version'::text) ~ '^[A-Za-z0-9_.:+~-]{1,64}$'::text)) | false / false |
| `zeek_sensors_data_check8` / c | CHECK (((data ->> 'mode'::text) = ANY (ARRAY['offline'::text, 'passive'::text]))) | false / false |
| `zeek_sensors_data_check9` / c | CHECK (((jsonb_typeof((data -> 'scripts'::text)) = 'array'::text) AND ((jsonb_array_length((data -> 'scripts'::text)) >= 1) AND (jsonb_array_length((data -> 'scripts'::text)) <= 32)))) | false / false |
| `zeek_sensors_pkey` / p | PRIMARY KEY (workspace_id, id) | false / false |
| `zeek_sensors_version_check` / c | CHECK ((version > 0)) | false / false |
| `zeek_sensors_workspace_id_fkey` / f | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) | false / false |

| Index | Definition |
| --- | --- |
| `zeek_sensor_key` | CREATE UNIQUE INDEX zeek_sensor_key ON public.zeek_sensors USING btree (workspace_id, sensor_key) |
| `zeek_sensor_scope` | CREATE INDEX zeek_sensor_scope ON public.zeek_sensors USING btree (workspace_id, state, id) |
| `zeek_sensors_pkey` | CREATE UNIQUE INDEX zeek_sensors_pkey ON public.zeek_sensors USING btree (workspace_id, id) |

## Function security and volatility

The source migrations define function bodies and triggers. SECURITY DEFINER, volatility, search_path settings and ACLs below are catalog facts. Presence does not prove the function is safe under every caller; authorized-executor and current-authority paths still require tests.

| Function signature | SECURITY DEFINER | Volatility | Config | ACL |
| --- | --- | --- | --- | --- |
| `apply_recovery_evidence(uuid,uuid,text,text)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `apply_recovery_topology(uuid,uuid,timestamp with time zone)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `authorize_retention_control(uuid,uuid,boolean)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `check_sentinel_certificate_selection()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `execute_inventory_retention(uuid,uuid,uuid,bigint,text)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `fence_discovery_writes()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_flow_records()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_interface_entity_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_link_claim_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_log_records()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_osquery_agent_key_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_osquery_agent_receipt_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_osquery_host_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_osquery_pack_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_osquery_run_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_recovery_writes()` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_sentinel_certificates()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_sentinel_fim()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_sentinel_records()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_sentinel_writes()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_shared_view_writes()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_snmp_endpoint_writes()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_snmp_writes()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_topology_evidence()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `fence_vlan_entity_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_zeek_observation_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_zeek_run_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `fence_zeek_sensor_writes()` | false | v |  | {db_audit_owner=X/db_audit_owner} |
| `guard_workspace_coordination_archive()` | false | v | search_path=pg_catalog, public | — |
| `guard_workspace_problem_archive()` | false | v | search_path=pg_catalog, public | — |
| `lock_evidence_capture(uuid,uuid)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `lock_response_member(uuid,uuid)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `lock_shared_view_member(uuid,uuid,boolean)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `protect_asset_service_link()` | false | v |  | — |
| `protect_connector_topology_profiles()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `protect_incident_link()` | false | v |  | — |
| `protect_inventory_completion()` | false | v |  | — |
| `protect_monitoring_sequence()` | false | v |  | — |
| `protect_monitoring_template()` | false | v |  | — |
| `protect_policy_definition()` | false | v |  | — |
| `protect_retention_identity()` | false | v |  | — |
| `protect_service_catalog_snapshot()` | false | v |  | — |
| `quarantine_installation(uuid,uuid,text,text)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `recovery_retention_write_allowed(uuid,text,uuid,jsonb)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `recovery_topology_profiles_compatible(jsonb,jsonb)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `recovery_topology_write_allowed(uuid,uuid,jsonb,jsonb)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `require_normal_installation()` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `require_sentinel_record_commit()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `require_topology_batch_commit()` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `sentinel_capture_authorized(uuid,uuid,text,timestamp with time zone)` | false | s | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `topology_recovery_identity_hash(text,text)` | false | i | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `topology_recovery_json_string(text)` | false | i | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `topology_recovery_sorted_profiles(jsonb)` | false | i | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `transition_workspace(uuid,uuid,text,bigint,text,integer)` | true | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner,db_audit_runtime=X/db_audit_owner} |
| `validate_recovery_topology_profile(uuid,uuid,jsonb,jsonb)` | false | v | search_path=pg_catalog, public | {db_audit_owner=X/db_audit_owner} |
| `validate_retention_hold_target()` | false | v |  | — |
| `zeek_sensor_keys_retirement_terminal()` | false | v |  | — |
| `zeek_sensor_receipts_append_only()` | false | v |  | — |

## Foreign-key index candidates

The catalog prefix-index query found80 candidates. This heuristic does not prove missing-index defects or justify80 additions: partial/expression indexes, low volume, parent mutation patterns, write amplification and measured plans must be reviewed. Exact candidates are retained below.

| Child table / constraint | Foreign-key definition |
| --- | --- |
| `alerts` / `alerts_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `assets` / `asset_active_template_workspace_fk` | FOREIGN KEY (workspace_id, active_template_id) REFERENCES monitoring_templates(workspace_id, id) |
| `assets` / `asset_proposed_template_workspace_fk` | FOREIGN KEY (workspace_id, proposed_template_id) REFERENCES monitoring_templates(workspace_id, id) |
| `check_observations` / `check_observations_workspace_id_asset_id_connector_id_fkey` | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `connector_credentials` / `connector_credentials_workspace_fk` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `connector_credentials` / `connector_credentials_workspace_id_fkey` | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) |
| `coverage_alarm_state` / `coverage_alarm_state_workspace_id_alert_id_asset_id_fkey` | FOREIGN KEY (workspace_id, alert_id, asset_id) REFERENCES alerts(workspace_id, id, asset_id) |
| `discovery_plans` / `discovery_plans_workspace_id_approved_by_fkey` | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) |
| `discovery_plans` / `discovery_plans_workspace_id_connector_id_fkey` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `discovery_plans` / `discovery_plans_workspace_id_requested_by_fkey` | FOREIGN KEY (workspace_id, requested_by) REFERENCES memberships(workspace_id, user_id) |
| `discovery_runs` / `discovery_runs_workspace_id_connector_id_fkey` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `discovery_runs` / `discovery_runs_workspace_id_requester_id_fkey` | FOREIGN KEY (workspace_id, requester_id) REFERENCES memberships(workspace_id, user_id) |
| `incident_coordination_entries` / `incident_coordination_entries_actor_id_fkey` | FOREIGN KEY (actor_id) REFERENCES users(id) |
| `incident_links` / `incident_links_workspace_id_alert_id_fkey` | FOREIGN KEY (workspace_id, alert_id) REFERENCES alerts(workspace_id, id) |
| `incident_links` / `incident_links_workspace_id_problem_id_fkey` | FOREIGN KEY (workspace_id, problem_id) REFERENCES problems(workspace_id, id) |
| `incident_links` / `incident_links_workspace_id_related_incident_id_fkey` | FOREIGN KEY (workspace_id, related_incident_id) REFERENCES incidents(workspace_id, id) |
| `incident_updates` / `incident_updates_workspace_id_incident_id_fkey` | FOREIGN KEY (workspace_id, incident_id) REFERENCES incidents(workspace_id, id) |
| `incident_workstreams` / `incident_workstreams_lead_user_id_workspace_id_fkey` | FOREIGN KEY (lead_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `incidents` / `incident_assessed_service_workspace` | FOREIGN KEY (workspace_id, assessed_service_id) REFERENCES services(workspace_id, id) |
| `incidents` / `incident_command_memberships` | FOREIGN KEY (commander_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `incidents` / `incident_communications_memberships` | FOREIGN KEY (communications_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `incidents` / `incident_review_memberships` | FOREIGN KEY (review_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `incidents` / `incidents_workspace_id_alert_id_fkey` | FOREIGN KEY (workspace_id, alert_id) REFERENCES alerts(workspace_id, id) |
| `installation_recovery` / `installation_recovery_installation_id_fkey` | FOREIGN KEY (installation_id) REFERENCES installation_identity(id) |
| `installation_recovery` / `installation_recovery_workspace_id_fkey` | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) |
| `inventory_batches` / `inventory_batches_workspace_id_snapshot_id_connector_id_fkey` | FOREIGN KEY (workspace_id, snapshot_id, connector_id) REFERENCES inventory_snapshots(workspace_id, id, connector_id) |
| `inventory_batches` / `inventory_cleanup_run_fk` | FOREIGN KEY (workspace_id, cleanup_run_id) REFERENCES retention_runs(workspace_id, id) |
| `inventory_candidates` / `inventory_candidates_workspace_id_asset_id_connector_id_fkey` | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `jobs` / `jobs_workspace_id_receipt_id_fkey` | FOREIGN KEY (workspace_id, receipt_id) REFERENCES event_receipts(workspace_id, id) |
| `maintenance` / `maintenance_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `memberships` / `memberships_workspace_id_fkey` | FOREIGN KEY (workspace_id) REFERENCES workspaces(id) |
| `monitoring_entries` / `monitoring_entries_workspace_id_alert_id_asset_id_fkey` | FOREIGN KEY (workspace_id, alert_id, asset_id) REFERENCES alerts(workspace_id, id, asset_id) |
| `monitoring_entries` / `monitoring_entries_workspace_id_asset_id_connector_id_fkey` | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `monitoring_entries` / `monitoring_entries_workspace_id_receipt_id_asset_id_connec_fkey` | FOREIGN KEY (workspace_id, receipt_id, asset_id, connector_id) REFERENCES observation_receipts(workspace_id, id, asset_id, connector_id) DEFERRABLE INITIALLY DEFERRED |
| `monitoring_templates` / `monitoring_templates_workspace_id_base_id_fkey` | FOREIGN KEY (workspace_id, base_id) REFERENCES monitoring_templates(workspace_id, id) |
| `mutations` / `mutations_actor_fkey` | FOREIGN KEY (actor) REFERENCES users(id) |
| `observation_receipts` / `observation_history_asset_connector_fk` | FOREIGN KEY (workspace_id, asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `oncall_schedules` / `oncall_schedules_primary_user_id_workspace_id_fkey` | FOREIGN KEY (primary_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `oncall_schedules` / `oncall_schedules_secondary_user_id_workspace_id_fkey` | FOREIGN KEY (secondary_user_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `policies` / `policy_base_workspace_fk` | FOREIGN KEY (workspace_id, base_policy_id) REFERENCES policies(workspace_id, id) |
| `policies` / `policy_connector_workspace_fk` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `problem_tasks` / `problem_tasks_owner_id_workspace_id_fkey` | FOREIGN KEY (owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `problems` / `problems_owner_id_workspace_id_fkey` | FOREIGN KEY (owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `problems` / `problems_workspace_id_service_id_fkey` | FOREIGN KEY (workspace_id, service_id) REFERENCES services(workspace_id, id) |
| `recovery_evidence_receipts` / `recovery_evidence_receipts_workspace_id_access_id_fkey` | FOREIGN KEY (workspace_id, access_id) REFERENCES recovery_access_receipts(workspace_id, id) |
| `retention_runs` / `retention_runs_workspace_id_policy_id_fkey` | FOREIGN KEY (workspace_id, policy_id) REFERENCES retention_policies(workspace_id, id) |
| `sentinel_agents` / `sentinel_agents_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_agents` / `sentinel_current_certificate` | FOREIGN KEY (workspace_id, id, certificate_generation, certificate_sha256) REFERENCES sentinel_certificates(workspace_id, agent_id, generation, certificate_sha256) DEFERRABLE INITIALLY DEFERRED |
| `sentinel_certificates` / `sentinel_certificates_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_certificates` / `sentinel_certificates_workspace_id_source_id_fkey` | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) |
| `sentinel_configurations` / `sentinel_configurations_workspace_id_approved_by_fkey` | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) |
| `sentinel_configurations` / `sentinel_configurations_workspace_id_proposed_by_fkey` | FOREIGN KEY (workspace_id, proposed_by) REFERENCES memberships(workspace_id, user_id) |
| `sentinel_enrollments` / `sentinel_enrollments_workspace_id_approved_by_fkey` | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) |
| `sentinel_enrollments` / `sentinel_enrollments_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_enrollments` / `sentinel_enrollments_workspace_id_proposed_by_fkey` | FOREIGN KEY (workspace_id, proposed_by) REFERENCES memberships(workspace_id, user_id) |
| `sentinel_fim_baselines` / `sentinel_fim_baselines_workspace_id_snapshot_id_fkey` | FOREIGN KEY (workspace_id, snapshot_id) REFERENCES sentinel_fim_snapshots(workspace_id, id) |
| `sentinel_fim_snapshots` / `sentinel_fim_snapshots_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_records` / `sentinel_records_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_records` / `sentinel_records_workspace_id_source_id_fkey` | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) |
| `sentinel_samples` / `sentinel_samples_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `sentinel_samples` / `sentinel_samples_workspace_id_source_id_fkey` | FOREIGN KEY (workspace_id, source_id) REFERENCES connectors(workspace_id, id) |
| `sentinel_software_publications` / `sentinel_software_publications_workspace_id_snapshot_id_fkey` | FOREIGN KEY (workspace_id, snapshot_id) REFERENCES sentinel_software_snapshots(workspace_id, id) |
| `sentinel_software_snapshots` / `sentinel_software_snapshots_workspace_id_asset_id_fkey` | FOREIGN KEY (workspace_id, asset_id) REFERENCES assets(workspace_id, id) |
| `services` / `service_candidate_business_membership` | FOREIGN KEY (candidate_business_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `services` / `service_candidate_technical_membership` | FOREIGN KEY (candidate_technical_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `services` / `service_catalog_business_membership` | FOREIGN KEY (catalog_business_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `services` / `service_catalog_technical_membership` | FOREIGN KEY (catalog_technical_owner_id, workspace_id) REFERENCES memberships(user_id, workspace_id) |
| `sessions` / `sessions_user_id_fkey` | FOREIGN KEY (user_id) REFERENCES users(id) |
| `shared_views` / `shared_views_workspace_id_owner_id_fkey` | FOREIGN KEY (workspace_id, owner_id) REFERENCES memberships(workspace_id, user_id) |
| `snmp_endpoint_observations` / `snmp_endpoint_observations_workspace_id_connector_id_fkey` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `snmp_endpoint_observations` / `snmp_endpoint_observations_workspace_id_plan_id_fkey` | FOREIGN KEY (workspace_id, plan_id) REFERENCES snmp_plans(workspace_id, id) |
| `snmp_plans` / `snmp_plans_workspace_id_approved_by_fkey` | FOREIGN KEY (workspace_id, approved_by) REFERENCES memberships(workspace_id, user_id) |
| `snmp_plans` / `snmp_plans_workspace_id_connector_id_fkey` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `snmp_plans` / `snmp_plans_workspace_id_requested_by_fkey` | FOREIGN KEY (workspace_id, requested_by) REFERENCES memberships(workspace_id, user_id) |
| `snmp_runs` / `snmp_runs_workspace_id_connector_id_fkey` | FOREIGN KEY (workspace_id, connector_id) REFERENCES connectors(workspace_id, id) |
| `snmp_runs` / `snmp_runs_workspace_id_requester_id_fkey` | FOREIGN KEY (workspace_id, requester_id) REFERENCES memberships(workspace_id, user_id) |
| `topology_neighbor_batches` / `topology_neighbor_batches_workspace_id_observer_asset_id_c_fkey` | FOREIGN KEY (workspace_id, observer_asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `topology_neighbor_links` / `topology_neighbor_links_workspace_id_batch_id_connector_id_fkey` | FOREIGN KEY (workspace_id, batch_id, connector_id, observer_asset_id) REFERENCES topology_neighbor_batches(workspace_id, id, connector_id, observer_asset_id) |
| `topology_neighbor_links` / `topology_neighbor_links_workspace_id_observer_asset_id_con_fkey` | FOREIGN KEY (workspace_id, observer_asset_id, connector_id) REFERENCES assets(workspace_id, id, connector_id) |
| `topology_neighbor_links` / `topology_neighbor_links_workspace_id_remote_asset_id_fkey` | FOREIGN KEY (workspace_id, remote_asset_id) REFERENCES assets(workspace_id, id) |
