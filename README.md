# AETHER ATLAS

**Infrastructure Intelligence Platform**

**See Everything. Understand Everything. Control Everything.**

An installable, on-premises operations platform for running a Network Operations Center. Your organization owns the servers, identities, credentials, telemetry, incident records and upgrade schedule. Core operation requires no internet connection.

The repository now contains a Go API and workers, a React operator console, PostgreSQL migrations, approved Telegraf collector enrollment/config templates and local VictoriaMetrics sample integration, reviewed fleet inventory import, periodic monitoring coverage and scheduled gap detection, on-call escalation, problem/incident coordination, an independent watchdog, diagnostics, retention/recovery controls and deployment tools. It is an engineering foundation with production qualification still pending. See [build status](docs/BUILD_STATUS.md) for verified behavior and remaining gaps.

## Start building

Use Go 1.26.10, Node.js 24 and PostgreSQL 17 on Linux:

```bash
make install
make dev
```

The development console uses `http://127.0.0.1:9258`, generated local credentials and labeled synthetic training data. For the local HTTPS/OIDC installation, Telegraf enrollment and sample ingress, paging, backups and offline signing, follow [development and commissioning](docs/DEVELOPMENT.md). Run `make check`, `make test` and `make build` on a permitted build host.

Backend/domain/race, SQL schema, adapter-spool and configuration checks have passed. Frontend strict TypeScript checking, the Vite production build and initial component/navigation/URL-state regressions passed. Browser checks and live service commissioning remain unverified in this environment. No production capacity or availability is claimed.

## Product direction

The platform runs on supported Linux servers and provides a browser-based operator console, network-monitoring integrations, service and asset context, alert triage, incident coordination, local escalation, maintenance, knowledge, audit and recovery. Windows or Linux operator workstations access it through the local HTTPS endpoint.

Design for more than 1,000 devices. The initial enterprise verification target is **10,000 devices across 20 sites, 5 isolated operational workspaces and 100 concurrent operators**. Workspaces represent management domains, departments or separately operated networks; a normal installation can use one workspace. These figures are test targets, not demonstrated capacity.

## Recommended stack

| Layer | Recommendation |
| --- | --- |
| Server platform | Ubuntu Server 24.04 LTS initially, Linux VMs or physical hosts |
| Operator console | React + TypeScript + Vite, accessible components and dense operational tables |
| Application and installation CLI | Go API, workers and implemented `nocctl` foundation |
| Durable operational state | PostgreSQL with workspace boundaries, transactional jobs and audit |
| Shared limits/cache | Redis; authoritative records remain in PostgreSQL |
| Network monitoring | Telegraf host/vSphere/SNMP/probe templates |
| Host/device samples | Local VictoriaMetrics; centrally approved collector configs and heartbeat alarms |
| Identity and secrets | Local Keycloak with AD/LDAP federation; local OpenBao or existing on-premises vault |
| Platform observability | Local Prometheus, Grafana and Alertmanager; independent watchdog |
| Notifications | Local mail/voice/SMS or paging gateway, stored on-call policies and independent fallback |
| Packaging | Signed offline OCI/image bundle, Compose for development, redundant local hosts for production |

Build the NOC workflows and integration layer. Reuse established collection, identity and storage components. Architecture decisions explain where each component owns state and what happens when it fails.

## Documentation index

| Read | Document | Purpose |
| --- | --- | --- |
| Now | [Execution roadmap](docs/EXECUTION_ROADMAP.md) | Delivery gates, dependencies, product focus and real qualification |
| Now | [Pilot support matrix](docs/PILOT_SUPPORT_MATRIX.md) | Exact device/version/protocol/failure/recovery records; currently unqualified candidates |
| Review | [Enterprise NOC source audit](docs/ENTERPRISE_NOC_SOURCE_AUDIT.md) | Five major gap families, source evidence, audit corrections and concrete release exits |
| Build | [Approved numeric conditions](docs/METRIC_CONDITIONS.md) | Exact-series thresholds, sampled windows, uncertainty and retirement/validation |
| Build | [Numeric evidence coverage](docs/NUMERIC_EVIDENCE_COVERAGE.md) | Separate selected-value gap alarms, shared worker deadlines and trusted-evidence recovery |
| Build | [Queue ordering and personal views](docs/QUEUE_VIEWS.md) | Whole-query ordering, scoped paging, atomic restore and browser-local query definitions |
| Now | [Build status](docs/BUILD_STATUS.md) | Delivered code, validation and required release work |
| Tasks | [Finished and remaining work](task.md) | Current implementation checklist, open features, qualification gates and build order |
| Review | [Maturity checklist assessment](docs/MATURITY_REVIEW.md) | Existing implementation versus real qualification and pilot-specific priorities |
| Build | [Paging evidence in investigations](docs/PAGING_EVIDENCE.md) | Current/retired deliveries, retained claim/result/callback pages and explicit uncertainty |
| Build | [Response cockpit and ownership](docs/RESPONSE_COCKPIT.md) | Controlled owner transfer, paging/incident context, draft review, investigation sizing and remaining qualification |
| Build | [Response deadlines and recovery readiness](docs/RESPONSE_READINESS.md) | Next commitments, historical/restricted validation, closure requirements and static/browser qualification limits |
| Build | [Operational command center](docs/COMMAND_CENTER.md) | Priority queues, eight navigation modes, linked investigations, verification and remaining cockpit work |
| Identity | [AETHER ATLAS brand](docs/BRAND_IDENTITY.md) | Product name, descriptor, tagline and console identity |
| Build | [Development and commissioning](docs/DEVELOPMENT.md) | Local commands, OIDC, Telegraf, paging, backups and signing |
| Verify | [Controlled monitoring-loop lab](docs/MONITORING_LOOP_ACCEPTANCE.md) | Prepared installed-component scenario; live execution, supported estate and production acceptance remain open |
| Build | [Telegraf enrollment and collection](docs/TELEGRAF_COLLECTION.md) | Approved templates, local sample store, config export and silent-agent alarms |
| Build | [Collector disk buffering](docs/COLLECTOR_BUFFERING.md) | Reviewed native WAL choice, private revision directories and installed crash/restart verification |
| Build | [Managed collector host fencing](docs/COLLECTOR_HOST_FENCING.md) | Optional inherited lease, durable restart fence and scoped locked native capture; release/qualification remain open |
| Build | [Signed collector authorization](docs/COLLECTOR_AUTHORIZATION.md) | Separate signing, current one-use API claims and retained local intent; execution/release qualification remains open |
| Build | [Scheduled coverage alarms](docs/COVERAGE_ALARMS.md) | Approved gap timing, atomic recovery, paging and worker measurements |
| Build | [Qualified monitoring templates](docs/MONITORING_TEMPLATES.md) | Immutable shared/site revisions, independent approval and explicit device mappings |
| Build | [Monitoring change timeline](docs/MONITORING_TIMELINE.md) | Retained profile approvals, detector cycles, recovery receipts and retirement context |
| Build | [Retained check evidence](docs/MONITORING_HISTORY.md) | Scoped chronological receipts, original profile provenance and safe paginated investigation |
| Build | [Owned service context](docs/SERVICE_CONTEXT.md) | Business-owner catalogues, reviewed component links and impact/urgency incident priority |
| Build | [Fleet inventory review](docs/INVENTORY_RECONCILIATION.md) | Complete snapshots, explicit reviewed batch imports, drift and repair |
| Build | [Response coordination](docs/RESPONSE_COORDINATION.md) | Approved duty coverage, fixed deadlines, gateway callbacks and fallback |
| Build | [Independent watchdog](docs/WATCHDOG.md) | Separate-host outage probes and durable emergency paging |
| Build | [Classification policy control](docs/POLICY_CONTROL.md) | Immutable rules, bounded preview, approval and scheduled activation |
| Build | [Signed recovery evidence](docs/PROTECTED_EVIDENCE.md) | Complete retained source, separate offline signing, independent trust and read-only recovery plans |
| Build | [Signed backups and restore proofs](docs/BACKUP_AND_RESTORE_PROOFS.md) | Snapshot capture, independent manifests, complete installation census and read-only restored-data verification |
| Build | [Encrypted backup storage](docs/ENCRYPTED_BACKUP_STORAGE.md) | Standard local encryption, independently recoverable keys, signed ciphertext binding and private recovery publication |
| Build | [Original row preservation](docs/ORIGINAL_ROW_PRESERVATION.md) | Verified separate reference restore, exact recovery transformations and retained raw history prefixes |
| Build | [Complete content preservation](docs/CURRENT_CONTENT_PRESERVATION.md) | Current checkpoint-bound raw snapshot, separate full restore inspection and required recovery-review provenance |
| Build | [Signed recovery review](docs/RECOVERY_REVIEW.md) | Six authenticated origins, exact original/content inspection, all-workspace review and fresh read-only target comparison |
| Build | [Evidence retention](docs/RETENTION_AND_HOLDS.md) | Data-owner policies, durable holds, exact cleanup manifests and chained deletion evidence |
| Build | [Workspace lifecycle](docs/WORKSPACE_LIFECYCLE.md) | Controlled activation/pause/archive, retained evidence and incomplete removal policy |
| Build | [Reports and exports](docs/REPORTS_AND_EXPORTS.md) | Scoped incident/observation formulas, metadata-only CSV and synchronous budgets |
| Build | [Problem investigations](docs/PROBLEM_MANAGEMENT.md) | Independent cause/workaround review, corrective work, incident relationships and evidence-backed closure |
| Build | [Major incident commitments](docs/MAJOR_INCIDENTS.md) | Command roles, communications cadence, workstreams, formal reviews and frozen handover |
| Build | [Local platform metrics](docs/PLATFORM_METRICS.md) | Authenticated Prometheus metrics, original backlog age and preliminary monitoring profile |
| 1 | [Production blueprint](docs/PRODUCTION_BLUEPRINT.md) | Product quality bar, architecture priorities and evidence gates |
| 2 | [Product requirements](docs/PRODUCT_REQUIREMENTS.md) | 45 tracked requirements, operating model, scope and release boundaries |
| 3 | [Technology stack](docs/TECH_STACK.md) | Concrete on-premises technology choices and tradeoffs |
| 4 | [Architecture](docs/ARCHITECTURE.md) | Local topology, workspace isolation and authoritative data |
| 5 | [Architecture decisions](docs/ARCHITECTURE_DECISIONS.md) | Explicit decisions, consequences and reconsideration triggers |
| 6 | [Operator experience](docs/OPERATOR_EXPERIENCE.md) | Command center, triage, investigation and accessible interaction |
| 6a | [Console UI acceptance](docs/UI_ACCEPTANCE.md) | Browser, keyboard, accessibility and visual evidence required before release |
| 7 | [Detection and reliability](docs/DETECTION_AND_RELIABILITY.md) | Event correctness, fault behavior, SLIs and alert-noise controls |
| 8 | [Connector engineering](docs/CONNECTOR_ENGINEERING.md) | Local/site collection, protocol qualification, repair and offline operation |
| 9 | [Data model and API](docs/DATA_MODEL_AND_API.md) | Entities, constraints, event envelope and API surface |
| 10 | [Threat model](docs/THREAT_MODEL.md) | Trust boundaries, abuse cases and security verification |
| 11 | [Installation and upgrades](docs/INSTALLATION_AND_UPGRADES.md) | Offline bundles, first installation, upgrades and rollback |
| 12 | [Deployment and security](docs/DEPLOYMENT_AND_SECURITY.md) | Hardware, segmentation, local HA, capacity and disaster recovery |
| 13 | [Implementation roadmap](docs/IMPLEMENTATION_ROADMAP.md) | Dependency-ordered tasks and production milestones |
| 14 | [Testing and acceptance](docs/TESTING_AND_ACCEPTANCE.md) | 44 planned acceptance scenarios and release evidence |
| 15 | [Operations templates](docs/OPERATIONS_TEMPLATES.md) | Scope, services, alerts, runbooks, handover and operating ownership |
| Reference | [Feature gap analysis](docs/FEATURE_GAP_ANALYSIS.md) | What the original specification needs for implementation |
| Implementation | [Atomic on-call replacements](docs/ONCALL_REPLACEMENTS.md) | Reviewed cutover, explicit coverage-loss acceptance, safe withdrawal and stable attempted-page identity |
| Implementation | [Reviewed final-fallback resends](docs/PAGING_RECONCILIATION.md) | Independent duplicate-risk acceptance, new delivery references, preserved deadlines and historical callback boundaries |
| Implementation | [Recurring on-call calendars](docs/ONCALL_CALENDARS.md) | Weekly rotations, timezone/DST decisions, reviewed exceptions and exact duty occurrence fencing |
| Reference | [Current implementation gap register](docs/IMPLEMENTATION_GAP_REGISTER.md) | Audited collection/device/operator gaps, planned extensions and unverified host qualification |
| Reference | [Enterprise Feature Gap Register v1.0](docs/ENTERPRISE_FEATURE_GAP_REGISTER.md) | Consolidated source-reviewed inventory, stable feature IDs, acceptance, prerequisites and complete JSON/CSV planning records |
| Reference | [Original enterprise specification](enterprise_noc_complete_specification.md) | Operational baseline; collection recommendations updated to Telegraf |

## First build milestone

Install a development bundle on an isolated Linux VM. Authenticate through local identity, enroll an approved local monitoring connector, receive a device-down event, show an actionable alert, acknowledge it, create an incident and record the audit trail. Repeat with a separate workspace and prove isolation, recovery, restart and stream reconnection.

Before the pilot, qualify paging, maintenance, handover and backups on real local infrastructure; complete inventory coverage and exercise the implemented acknowledgement deadlines and independent fallback/watchdog. Before production, prove offline installation/update, failover, restoration and the enterprise load envelope.

## Status and ownership

Build specifications are proposed v0.2 and the implementation is version 0.1.0, dated 3 November 2026. AETHER ATLAS is an on-premises Infrastructure Intelligence Platform providing NOC operating workflows for a large device estate, with deployment-owned workspaces and local infrastructure.

Hardware, device/vendor mix, site connectivity, retention obligations and operating coverage must be established before service commitments. Performance and recovery numbers are engineering targets until measured. See the blueprint and roadmap for named-owner assignments and approval evidence.

Recovery schemas 019/020: [durable quarantine/access reconciliation](docs/RECOVERY_QUARANTINE.md), [original deletion/control/hold/ledger reconciliation](docs/RECOVERY_EVIDENCE.md) and [signed logical backups/current installation manifests](docs/BACKUP_AND_RESTORE_PROOFS.md). Independent operational release and live restore/PITR qualification remain incomplete.

Collector P0: [source-bound local quarantine-all](docs/COLLECTOR_QUARANTINE.md) now combines current signed claims with an atomic native-spool exchange, exact retained originals and interruption inspection. Selected replay and local release have additional source/installed evidence; full rollback, quotas and production qualification remain open; see [evidence](artifacts/verification/collector-quarantine-020.json).

[Selected native rebuilding](docs/COLLECTOR_SELECTED_REPLAY.md), [local release](docs/COLLECTOR_LOCAL_RELEASE.md) and [original-preserving backout](docs/COLLECTOR_BACKOUT.md) now have source and installed Telegraf evidence under test authority. Backout restores originals while preserving the actual reviewed current spool and restart fence. Postbackout reconciliation/restart, live API/store delivery, custody/holds, quotas and production qualification remain open. [Current evidence](artifacts/verification/collector-backout-retry-020.json). Expired consumed attempts now require separate local evidence, independent review and a fresh signed source; original claim history and restart blocking remain preserved.
