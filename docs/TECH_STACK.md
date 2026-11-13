# AETHER ATLAS technology stack

Status: selected architecture v0.2; implementation 0.1.0 · 3 November 2026

## Selected foundation

Use an installable Linux application suite with a Go modular monolith, separately runnable API/workers, a React/TypeScript browser console and local PostgreSQL. Reuse mature network-monitoring tools. Local ownership, offline support and recoverability are selection requirements.

| Component | Selection | Responsibility |
| --- | --- | --- |
| Host platform | Ubuntu Server 24.04 LTS initial qualification | Supported kernel, networking, storage, service manager and security updates |
| UI | React, TypeScript, Vite | Bundled SPA assets served from the local HTTPS origin |
| Navigation/data/tables | TanStack Router, Query and Table | URL-preserved views, bounded server queries and virtualized operational tables |
| Components/charts | Tailwind, accessible Radix primitives, Apache ECharts | Consistent interaction and evidence charts; React Flow for v1 topology |
| API/workers/CLI | Go, chi, pgx, sqlc, goose | Domain logic, connectors, explicit SQL/migrations and planned `nocctl` administration |
| Operational database | PostgreSQL 17 initial qualification | Workspace RLS, entities, receipts/jobs/outbox and audit; HA/PITR separately configured |
| Default production database HA | Patroni with three etcd voters, unless an approved existing local HA service is used | Quorum, controlled promotion and fencing; qualify operational recovery before production |
| Ephemeral shared state | Redis | Shared token buckets and bounded caches; no authoritative incident or paging state |
| Default production Redis HA | Primary/replica with three Sentinel voters, unless an approved existing local service is used | Supported failover and conservative admission during counter/state uncertainty |
| Network monitoring | Telegraf | Approved host/vSphere/SNMP/probe templates, independent enrollment and heartbeat/sample alarms |
| Time-series samples | Local VictoriaMetrics | Authenticated scoped ingestion/queries; raw numeric history kept outside operational PostgreSQL |
| Identity | Local Keycloak; approved on-premises OIDC alternative | Local accounts, MFA, AD/LDAP federation; application owns scoped authorization |
| Secrets | Local OpenBao or existing organization vault | Protected credential references, rotation and separately tested key/recovery material |
| Self-observability | Local Prometheus, Grafana and Alertmanager | Platform metrics/alerts; independent watchdog outside the primary stack |
| Local paging | Configured SMTP/voice/SMS/internal paging gateways | Stored on-call schedules, human acknowledgement, routing and independent fallback |
| Objects/backups | Existing local S3-compatible storage or approved NAS/storage appliance | Authorized evidence/export objects and isolated encrypted recovery copies |
| Delivery | Signed OCI archives and offline release manifest | Importable images, checksums, SBOM, migration compatibility and offline upgrade |
| Hosting | Local Linux containers; Compose in development | Known, maintainable topology; redundant VM/physical hosts for production |
| Verification | Go tests/race detector, Vitest, Playwright and k6 | Domain, integration, isolation, browser, offline, failure and load evidence |

The current implementation uses Go 1.26.10 with the standard-library HTTP router, pgx and explicit SQL migrations; React 19.2.0, TypeScript 5.9.3 and Vite 7.3.7 with a pinned npm lockfile; and PostgreSQL 17. The `nocctl` administration CLI, API/workers, development launcher and commissioning configuration generator exist. Strict frontend checking, production builds and backend compilation pass. The table includes planned libraries and supporting services: chi/sqlc/goose, TanStack, Radix/Tailwind/ECharts and Redis are not current application dependencies. Do not add them solely to match the architecture table.

Signed bundle code exists, but a clean disconnected installation, production installer, approved image digests and the complete compatibility matrix remain unqualified. Ubuntu 24.04/PostgreSQL 17 are initial qualification choices. New Telegraf/VictoriaMetrics code is partial integration work; it requires commissioning before operational support is claimed.

## Build and integration boundaries

Build workspace access, inventory/service context, connector normalization, alert/incident workflows, local schedules/escalation, maintenance, handover, audit, reporting and administration. Integrate collection, identity/secrets, time-series/log/flow storage and privileged device access.

Start with centrally approved Telegraf templates for the organization’s host/vSphere/SNMP/probe scope and a local VictoriaMetrics store. The NOC binds ingress credentials to approved integrations and injects workspace/asset labels; operators query only through authorized bounded NOC endpoints. Shared vCenter/interface series require reviewed resource mapping before claiming per-resource authorization. See [collection commissioning](TELEGRAF_COLLECTION.md).

For v1, prefer existing local NetBox, configuration-backup tooling and ITSM. Select one local log backend only when its use cases are agreed; avoid parallel overlapping stacks. Optional local AI requires explicit hardware/model-license and data-boundary evaluation; core workflows operate without it.

## Architecture choices and alternatives

Go suits concurrent connectors, long-lived streams and local packaging. React/Vite suits an internal console whose assets can be fully bundled. Explicit SQL keeps constraints, query plans and workspace predicates reviewable. PostgreSQL jobs keep the initial durability boundary small.

Python/FastAPI is viable if delivery skills strongly favor it; benchmark worker concurrency and packaging before changing the decision. LibreNMS is viable for network-centric estates with existing expertise. Existing OIDC/vault/monitoring tools should be reused when they satisfy local ownership and security contracts.

Kubernetes is appropriate when the organization already operates it well. Otherwise start on supported local hosts with an explicit HA design. Add NATS JetStream only after the database queue or regional/site ingestion needs fail measured targets. Kafka, a graph database, custom SNMP polling and a service per feature need a demonstrated benefit before adoption.

## Offline dependency policy

Bundle UI fonts/icons/assets, images, migrations, CLI and required documentation. No remote CDN or runtime package download. Configure local DNS, NTP, CA and identity. An internet-disconnected acceptance test must cover installation, daily work, configured local paging and upgrade.

External integrations are opt-in with documented destinations and failure behavior. Builds may use a controlled connected environment; operational hosts install verified artifacts from an internal repository or removable media. Mirror base-OS packages through the organization's approved patching process.

## Licensing and cost

Review the actual versions' licenses, redistribution terms, notices and model licenses before packaging. Include notices and an SBOM. Select a Redis version/distribution with approved terms; similarly qualify every bundled monitoring, identity, vault and storage component. Core operation has no online license-activation dependency.

Budget for physical/virtual hosts, redundant storage, backup isolation, site connectivity, modem/voice hardware where used, certificates, support, maintenance, rack/power/cooling and engineering staffing. Measure device templates, metric series, flows and retention separately from application event throughput. No currency estimate is reliable before hardware inventory and vendor/support quotes exist.

[Architecture decisions](ARCHITECTURE_DECISIONS.md) records consequences and evidence triggers for revisiting these choices.
