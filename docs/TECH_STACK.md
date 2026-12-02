# AETHER ATLAS technology stack

Architecture baseline: 3 November 2026 · source reconciliation: 2 December 2026.
This page separates the implemented stack from proposed deployment choices and
qualification targets. Source presence does not establish an installed or
production-qualified service.

## Current implementation

| Component | Current implementation and boundary |
| --- | --- |
| Operator console | Svelte 5, TypeScript and Vite in `frontend/src-svelte/`. The React console in `frontend/src/` is an offline rollback archive, not the active application. |
| API, workers and tools | Go modular backend, standard-library HTTP routing, pgx and explicit SQL migrations. The module declares Go 1.26.0; the documented build toolchain is Go 1.26.10. |
| Operational database | PostgreSQL; the migration set currently reaches 047. Backup, restore, RLS and production recovery have separate qualification gates. |
| Telegraf-based agent | The development fork under [`aether-agent/`](../aether-agent/docs/aether/README.md) adds the **Aether Atlas NOC Agent** command around the retained Telegraf engine. Its central authenticated delivery, management, offline release and fleet support remain unfinished and unqualified. |
| Metrics | Existing Telegraf integrations and local VictoriaMetrics paths. Commissioning and real-store behavior must be qualified for the installation before operational coverage is claimed. |
| Logs | Deterministic log collection, encrypted originals, PostgreSQL metadata and VictoriaLogs search projection, each with distinct durability and recovery boundaries. |
| Identity and ingress | OIDC application support; the local Compose profile provides Keycloak and HTTPS ingress. A configured profile is not evidence of a commissioned identity service. |
| Administration | `nocctl`, API/workers, development launcher and commissioning configuration generator are present. |

The active console dependencies are listed in [`frontend/package.json`](../frontend/package.json).
The source tree uses Svelte 5.39.5, TypeScript 5.9.3 and Vite 7.3.7. The
migration is recorded in [ADR-050](ARCHITECTURE_DECISIONS.md#adr-050--svelte-console-migration-and-route-parity-boundary).
Its React-era rollback files do not make React a current dependency.

The first v0.2 stack proposal named React, TanStack Router/Query/Table, Tailwind,
Radix, ECharts and React Flow. Those are not the active console stack; do not add
them merely to match that earlier proposal. The current console uses its Svelte
source and installed dependencies.

## Deployment choices and proposals

| Area | Status | Boundary |
| --- | --- | --- |
| Host platform | Ubuntu Server 24.04 LTS is an initial qualification target. | A supported OS bill of materials, clean disconnected install and upgrade/rollback remain open. |
| PostgreSQL | PostgreSQL 17 is the initial deployment target. | HA, PITR, fencing and coordinated restore need separate implementation and operational evidence. |
| Database HA | Patroni/etcd or an approved existing local HA service is a proposal. | No HA claim until failover, fencing and recovery are demonstrated. |
| Redis | No Redis client or application integration is present. | Do not treat Redis as a runtime dependency or add it without a measured requirement and explicit contract. |
| Identity and secrets | Local Keycloak/OIDC is available in commissioning configuration; OpenBao or an existing organization vault is a possible secrets provider. | Provider configuration, credentials, rotation, recovery and production operations require commissioning. |
| Self-observability | Optional Prometheus/VictoriaMetrics profiles and a separate watchdog exist in the deployment/docs. | These are not proof of a commissioned independent monitoring service. Grafana and Alertmanager are not current application integrations. |
| Paging | SMTP, voice, SMS or internal gateways can be configured around the existing schedules and paging workflow. | Gateway acceptance, recipient delivery and human acknowledgement are distinct states. |
| Object and backup storage | Existing local S3-compatible or approved NAS storage may be used where configured. | Evidence custody, keys, isolated recovery and retention need their own qualification. |
| Delivery | Signed bundle and OCI archive foundations exist. | Disconnected installation, approved image digests, SBOM/provenance, schema compatibility and rollback remain open. |

The Telegraf-based Aether Atlas NOC Agent is an additive development fork, not an
official InfluxData product. The imported Telegraf engine, original CLI, plugin
APIs and license are retained; the `aether-agent` directory contains upstream
material as well as the Aether command and design/evidence files. The fork's
standalone module identity remains upstream for compatibility and provenance.
See the [fork audit](../aether-agent/docs/aether/FORK_AUDIT.md),
[verification record](../aether-agent/docs/aether/VERIFICATION.md),
[execution plan](plans/AETHER-AGENT-FORK.md) and
[ADR-054](ARCHITECTURE_DECISIONS.md#adr-054--additive-telegraf-based-aether-agent-with-central-authority).
Do not remove upstream source or retained legacy recovery material as routine
cleanup: those files are part of the reviewed fork or preserve existing recovery
contracts. A specific retirement requires its own scope and impact review.

## Toolchain and verification

Use Go 1.26.10 or a compatible patched Go 1.26 toolchain, Node.js 24, and the
dependencies in the checked-in manifests. `backend/go.mod` declares Go 1.26.0;
`README.md` documents Go 1.26.10 and Node 24. PostgreSQL 17 and Python 3.11+
are required for the corresponding local database and integration checks. See
[development setup](DEVELOPMENT.md) for prerequisites and service boundaries.

Frontend tests, Svelte checking, a Vite bundle, backend compilation, full tests,
browser checks and installed qualification establish different scopes. A
command run with an unsupported toolchain or missing dependencies is an
environment-limited result, not a clean full-suite result. State the actual
runtime, dependencies, command, exit status and skips alongside each claim.

## Integration and offline boundaries

Use approved Telegraf configurations and scoped VictoriaMetrics access for
metrics. The NOC binds ingress credentials to approved integrations and injects
workspace/asset labels; operators query through authorized bounded endpoints.
Shared vCenter/interface series need reviewed resource mapping before claiming
per-resource authorization. See [collection commissioning](TELEGRAF_COLLECTION.md).

For network inventory and ITSM, prefer existing local NetBox, configuration
backup tooling and ticket systems where they meet the deployment's contracts.
Do not add overlapping collectors, stores, brokers or identity systems without
a measured need. The product remains strictly AI-free under
[ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance).

Bundle UI assets, fonts, images, migrations, CLI and required documentation. No
runtime CDN or package download is permitted. Configure local DNS, NTP, CA and
identity; an internet-disconnected acceptance test must cover installation,
daily operation, configured paging and upgrade. Build-time access to a controlled
mirror does not qualify the runtime installation as offline-ready.

Review actual versions, redistribution terms, notices and an SBOM before
packaging. Every external service remains opt-in with documented destinations,
failure behavior, ownership and recovery procedures.

[Architecture decisions](ARCHITECTURE_DECISIONS.md) records consequences and
evidence triggers for revisiting these choices.
