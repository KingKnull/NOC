# AETHER ATLAS

**Infrastructure Intelligence Platform**

*See Everything. Understand Everything. Control Everything.*

AETHER ATLAS is a self-hosted infrastructure operations and resilience platform for Network Operations Center (NOC) teams. It brings telemetry, assets, alerts, incidents, operational coordination and recovery evidence into one browser-based console.

Organizations own their infrastructure, identities, credentials, telemetry and upgrade schedule. The platform is designed for local operation in enterprise IT, data centers, telecommunications, financial institutions, government and managed service environments.

**Status:** Active development · implementation version **0.1.0**. The repository contains working foundations and scoped verification evidence; complete pilot and production qualification remain open. See [project status](docs/PROJECT-STATUS.md), [build evidence](docs/BUILD_STATUS.md) and the [pilot support matrix](docs/PILOT_SUPPORT_MATRIX.md).

[Capabilities](#capabilities) · [Architecture](#architecture) · [Quick start](#quick-start) · [Deployment](#deployment-and-commissioning) · [Verification](#verification) · [Documentation](#documentation)

## Purpose

Infrastructure operations require more than a dashboard. Operators need to establish what happened, identify affected assets and services, assign responsibility, coordinate a controlled response and retain evidence that recovery was checked.

AETHER ATLAS follows that lifecycle:

**COLLECT → DETECT → CORRELATE → PRIORITIZE → RESPOND → RECOVER → PROVE → LEARN**

Detection uses explicit rules, thresholds, statistical calculations and state machines. Learning means reviewed incidents, improved rules and operating procedures. The product is strictly **AI-free**: no models, machine learning, LLMs, AI agents or external AI APIs, including optional or local features. See [ADR-011](docs/ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance).

## Capabilities

The following areas have implementation foundations in this repository. Coverage, integration and verification vary by subsystem; this table is not a release acceptance checklist.

| Area | Current scope |
| --- | --- |
| **Infrastructure and inventory** | Asset records, reviewed fleet imports, monitoring profiles, coverage history and independently approved bounded address discovery. |
| **Metrics and monitoring** | Telegraf enrollment and configuration templates, VictoriaMetrics integration, metric exploration, reviewed numeric conditions, counter rates and missing-evidence alarms. |
| **Log Intelligence** | Structured collection and parsing, durable originals, AETHER query search, saved searches, deterministic detections, incident linkage and separately preserved evidence. |
| **Network flow investigation** | Scoped flow ingestion, exact integer aggregation and traffic investigation; exporter/protocol coverage depends on the documented collector path. |
| **Alerts and incidents** | Actionable queues, ownership, acknowledgment, bulk triage, service context, major incidents, problem investigations and recorded recovery/closure assessments. |
| **Operational coordination** | Reviewed on-call coverage, escalation and paging outboxes, maintenance, shift handover, runbooks and an independent watchdog. |
| **Recovery and evidence** | Signed backup/restore proofs, encrypted artifacts, custody/integrity records, retention and holds, recovery quarantine and access/evidence reconciliation. |
| **Host log forwarding** | Splunk Universal Forwarder to Atlas over pinned mutual TLS. Historical Sentinel records and encrypted queues remain retained; metrics continue through existing Telegraf/device paths. |

A typical investigation links an affected asset to its monitoring evidence, relevant logs and alerts, an owned incident, response commitments and recovery assessments. Available evidence, missing coverage and operator decisions remain distinct throughout the workflow.

Complete discovery/topology, broader collector and application coverage, enterprise workflows, supported fleet operation and production release gates remain active work in the [capability register](docs/ENTERPRISE_FEATURE_GAP_REGISTER.md) and [detailed backlog](MISSING_FEATURE_TASKS.md).

## Architecture

AETHER ATLAS extends one Go backend and one Svelte console. Operational metadata, time-series samples, original logs, search projections and protected evidence have distinct storage and recovery responsibilities.

| Component | Technology and responsibility |
| --- | --- |
| **Operator console** | Svelte 5, TypeScript and Vite; triage, investigation, configuration and administration. |
| **API and workers** | Go HTTP services, background processing and administration commands. |
| **Operational state** | PostgreSQL with pgx, migrations and authorization/RLS controls; assets, configuration, incidents, receipts and audit records. |
| **Metric collection and storage** | Existing Telegraf integrations and VictoriaMetrics. The Telegraf-based Aether Atlas NOC Agent fork is under development; central delivery and installed qualification remain open. |
| **Logs** | Native log collection, an encrypted original journal, PostgreSQL metadata and VictoriaLogs search projection. |
| **Identity and ingress** | OIDC authentication; the local commissioning profile supplies Keycloak and a Caddy HTTPS gateway. |
| **Evidence and recovery** | Protected artifacts, independent signing trust and explicit verification/reconciliation procedures. |

Accepted telemetry, searchable data, notification delivery and verified recovery are separate states. For example, a durable log receipt does not establish immediate search visibility, and a successful backup does not establish restored service health.

The base Compose profile provides PostgreSQL, identity, HTTPS ingress, the API and workers. Metrics, logs, native endpoint transport, paging and platform monitoring require their documented configuration or profiles. The source architecture is not a promise that every service is enabled by default.

See [architecture](docs/ARCHITECTURE.md), [data and API design](docs/DATA_MODEL_AND_API.md), the [OpenAPI contract](api/openapi.json) and [architecture decisions](docs/ARCHITECTURE_DECISIONS.md).

## Host log forwarding

Splunk Universal Forwarder is the selected host-log collector, with AETHER ATLAS as the ingestion and search destination. The local raw-TLS listener authenticates a pinned client certificate and binds it to an approved source, asset and site. Raw transport has no Splunk indexer acknowledgement, source-offset provenance or exactly-once guarantee.

The forwarder runs independently of `make dev`; stopping collection leaves the console available. Legacy Sentinel autostart is retired. Its encrypted backlog, identity, keys, schemas and historical evidence remain intact for separate recovery. UF does not replace native FIM/software inventory or CPU metrics; existing Telegraf and device collectors remain separate.

Use the [Splunk forwarder setup and operating contract](docs/log-intelligence/SPLUNK-FORWARDER.md). Historical native documentation remains in the [Sentinel guide](docs/sentinel/README.md) for compatibility and recovery, not automatic activation.

## Telegraf-based agent

The **Aether Atlas NOC Agent** is an additive development fork of Telegraf in
[`aether-agent/`](aether-agent/docs/aether/README.md). Its upstream engine,
plugins and original CLI are retained; the fork adds a separate `aether-agent`
command. It is not yet an authenticated, centrally managed or production-
qualified replacement for deployed collectors. See the [fork audit](aether-agent/docs/aether/FORK_AUDIT.md),
[verification record](aether-agent/docs/aether/VERIFICATION.md) and
[seven-stage plan](docs/plans/AETHER-AGENT-FORK.md).

## Quick start

### Prerequisites

Use a Linux development machine and run the local launcher as a normal user.

| Requirement | Version or purpose |
| --- | --- |
| **Go** | 1.26.11 or a compatible patched 1.26 toolchain; the module declares Go 1.26.0. |
| **Node.js and npm** | Node.js 24; frontend dependencies are declared in `frontend/package.json` and its lockfile. |
| **PostgreSQL** | PostgreSQL 17 server/client tools for the disposable local development database. |
| **Python** | Python 3.11+ for integration/schema checks and existing adapters. |
| **Commissioning tools** | Docker Engine with Compose v2 and OpenSSL for the containerized HTTPS/OIDC profile. |

Keep `go`, `node` and `npm` on `PATH`. The development launcher also supports `NOC_GO` and `NOC_PG_BIN` for explicitly selected Go/PostgreSQL executables; see [development setup](docs/DEVELOPMENT.md).

Initial dependency downloads and container image preparation require network access or an internal mirror/cache. Runtime is designed for self-hosted local services; a source checkout alone is not a qualified offline installation bundle.

### Start the development console

From the repository root:

```bash
make install
make dev
```

Open **<http://127.0.0.1:9258>**. The launcher creates a local PostgreSQL database, builds the API, starts its development workers and launches the console.

Development credentials are stored in `.local/dev-credentials.json`; the test reviewer account is stored in `.local/dev-reviewer-credentials.json`. These are private generated files, not credentials to commit or share. This profile uses local password authentication and starts without synthetic data. Keep it on loopback; use the HTTPS/OIDC commissioning procedure for an installed environment. Existing identifiable bootstrap fixtures can be inspected with `python3 scripts/remove-local-demo.py` and removed with `--apply`; the helper retains a private pre-removal database archive and refuses unknown dependencies.

Stop the launcher with `Ctrl+C`. See [development and commissioning](docs/DEVELOPMENT.md) for database selection, the two-account review flow and service configuration.

### Build the application

```bash
make build
```

The build writes the API, worker, administration, log collection/evidence/WAL tools, `aether-sentinel` and `noc-neighbor-capture` binaries to `bin/`, and the console bundle to `frontend/dist/`. Review the [Makefile](Makefile) for the exact targets. The [neighbor capture guide](docs/TOPOLOGY_NATIVE_CAPTURE.md) covers finite read-only Linux LLDP/CDP collection, protected originals and exact HTTPS delivery; the tool is not automatically enabled.

## Deployment and commissioning

The containerized local installation uses deployment-owned credentials, OIDC identities and HTTPS. Begin on an isolated commissioning host:

```bash
node deployment/configure.mjs --host noc.local --identity-host identity.noc.local
make images
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml up -d postgres identity gateway
make migrate
```

The configuration generator creates private installation files under `.local/deployment/` and refuses to overwrite an existing installation directory. Ingress binds to loopback by default.

Continue with [development and commissioning](docs/DEVELOPMENT.md) to configure local DNS and certificate trust, create the operator in the IdP, enroll its immutable identity, create and activate a workspace, and start application services. Collector, native endpoint, telemetry store and paging setup have separate trust and approval requirements.

For installation, upgrades and recovery, use the relevant runbooks:

- [Installation and upgrades](docs/INSTALLATION_AND_UPGRADES.md)
- [Deployment and security](docs/DEPLOYMENT_AND_SECURITY.md)
- [Telegraf collection](docs/TELEGRAF_COLLECTION.md)
- [Log ingestion and source collection](docs/log-intelligence/INGESTION.md)
- [Legacy SENTINEL recovery documentation](docs/sentinel/DEPLOYMENT.md)
- [Aether Atlas NOC Agent fork](aether-agent/docs/aether/README.md)
- [Paging and response coordination](docs/RESPONSE_COORDINATION.md)
- [Backup and restore proofs](docs/BACKUP_AND_RESTORE_PROOFS.md)
- [Recovery schema compatibility](docs/RECOVERY_SCHEMA_COMPATIBILITY.md)

The required database schema is declared in [dbschema/schema.go](backend/internal/dbschema/schema.go). Apply the matching migration set with the matching application build. Historical artifacts retain their original schema and verification scope; they do not qualify a current installation or complete multi-store restore.

## Security and operational boundaries

The platform implements backend authentication, role-based access control, workspace/site/audience authorization, versioned changes, independent approval where required and retained audit records. Telemetry, logs, external responses and uploaded artifacts are treated as untrusted inputs.

Secret provisioning, certificate trust, network access, privileged collector capabilities, backups and operating ownership belong to the installation. The development profile is separate from installed identity. Production changes and destructive recovery operations require explicit authorization and the applicable recovery procedures.

Core behavior follows three rules:

- **Show the evidence:** preserve source observations, missing data, uncertainty and the scope of each verification result.
- **Control changes:** validate current authority and reviewed configuration before operational actions.
- **Verify recovery:** check restored data, services and dependencies; retain independent evidence of the result.

See the [threat model](docs/THREAT_MODEL.md) and [log security model](docs/log-intelligence/SECURITY.md). Hashes and signatures establish integrity under their trust assumptions; they do not prove an uncompromised source.

## Verification

Run these commands from the repository root on a prepared build host:

```bash
make check
make test
make build
```

`make verify` runs those three targets together. Additional checks are available for the relevant change:

```bash
# Backend concurrency checks
(cd backend && go test -race ./internal/... -count=1)

# Browser workflows; requires the configured Playwright browser
npm --prefix frontend run e2e

# Read-only generated capability-register consistency
python3 scripts/generate-feature-register.py --check
```

Some integration cases require a disposable PostgreSQL server, installed collectors, TLS/OIDC services or other declared dependencies. Read [testing and acceptance](docs/TESTING_AND_ACCEPTANCE.md) and each runner's prerequisites first. `NOC_TEST_ADMIN_URL` must identify a dedicated test server, never a production database.

Passing component tests and browser fixtures establish their recorded scope. Skipped tests, unexecuted installed scenarios and historical build snapshots are not release evidence. Current results and source identities are retained in [build status](docs/BUILD_STATUS.md), [task records](task.md) and subsystem verification ledgers.

## Production readiness

AETHER ATLAS remains in active development. Production acceptance requires a supported device/OS/source matrix, installed identity and isolation checks, real notification delivery, coordinated multi-store backup/restore, offline installation and upgrade/rollback, security review, measured workload/failure behavior and accountable operating ownership.

The enterprise workload of **10,000 devices, 20 sites, 5 workspaces and 100 concurrent operators** is a verification target, not demonstrated capacity. HA, PITR, RPO/RTO, retention and sustained ingestion/search performance require deployment-specific evidence.

Use the [pilot support matrix](docs/PILOT_SUPPORT_MATRIX.md), [execution roadmap](docs/EXECUTION_ROADMAP.md) and [acceptance criteria](docs/TESTING_AND_ACCEPTANCE.md) to assess readiness.

## Repository layout

```text
backend/            Go API, workers, collectors, administration and migrations
frontend/           Svelte/TypeScript operator console and browser tests
deployment/         Container definitions, configuration and service profiles
scripts/            Development, contracts, qualification and build tooling
tests/integration/  Integration, schema and installed-service checks
api/                OpenAPI contract
docs/               Architecture, security, runbooks and verification records
third_party/        Retained third-party source and notices
```

## Documentation

Use the [project-status index](docs/PROJECT-STATUS.md) for current records and subsystem navigation.

| Need | Start here |
| --- | --- |
| **Build and run locally** | [Development and commissioning](docs/DEVELOPMENT.md) |
| **Understand the design** | [Architecture](docs/ARCHITECTURE.md) · [ADRs](docs/ARCHITECTURE_DECISIONS.md) · [Data/API](docs/DATA_MODEL_AND_API.md) |
| **Operate the console** | [Operator experience](docs/OPERATOR_EXPERIENCE.md) · [Command center](docs/COMMAND_CENTER.md) · [Response cockpit](docs/RESPONSE_COCKPIT.md) |
| **Configure collection** | [Telegraf](docs/TELEGRAF_COLLECTION.md) · [Aether Atlas NOC Agent fork](aether-agent/docs/aether/README.md) · [Legacy SENTINEL recovery](docs/sentinel/README.md) · [Logs](docs/log-intelligence/README.md) · [Discovery](docs/NETWORK_DISCOVERY.md) |
| **Investigate and respond** | [Numeric conditions](docs/METRIC_CONDITIONS.md) · [Service diagnostics](docs/SERVICE_DIAGNOSTICS.md) · [Major incidents](docs/MAJOR_INCIDENTS.md) · [Problems](docs/PROBLEM_MANAGEMENT.md) |
| **Protect and restore evidence** | [Backups](docs/BACKUP_AND_RESTORE_PROOFS.md) · [Encrypted storage](docs/ENCRYPTED_BACKUP_STORAGE.md) · [Retention/holds](docs/RETENTION_AND_HOLDS.md) · [Recovery review](docs/RECOVERY_REVIEW.md) |
| **Review scope and progress** | [Requirements](docs/PRODUCT_REQUIREMENTS.md) · [Capability register](docs/ENTERPRISE_FEATURE_GAP_REGISTER.md) · [Backlog](MISSING_FEATURE_TASKS.md) · [Build status](docs/BUILD_STATUS.md) · [Task registry](task.md) |
| **Evaluate a release** | [Pilot matrix](docs/PILOT_SUPPORT_MATRIX.md) · [Testing/acceptance](docs/TESTING_AND_ACCEPTANCE.md) · [Installation/upgrades](docs/INSTALLATION_AND_UPGRADES.md) |

## Contributing

Read [AGENTS.md](AGENTS.md) and the [engineering charter](docs/PRINCIPAL-ENGINEER-SPEC.md) before making changes. Preserve working behavior and user modifications, reuse existing services and controls, and keep product behavior AI-free.

Run checks appropriate to the change and record their actual scope. Update [task.md](task.md), affected contracts/runbooks and material build evidence. Significant architecture or dependency changes belong in the existing ADR register; generated capability outputs come from the editable catalogue.

## Licensing

A repository-wide license has not been declared. Third-party components retain their respective licenses; the retained Telegraf WAL source includes its [license notice](third_party/telegraf-wal/LICENSE).
