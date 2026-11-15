# AETHER ATLAS architecture

Status: proposed v0.2 · 3 November 2026

Implementation check: 14 November 2026. This is a target architecture. The current application uses Go/pgx/PostgreSQL, React, approved Telegraf and local VictoriaMetrics; Compose/configuration also includes local Keycloak and optional Prometheus. Redis, vault, Grafana/Alertmanager and database HA integrations/topologies are not implemented here. The [current gap audit](PROJECT_GAP_AUDIT.md) records source and qualification limits.

## Local system topology

```mermaid
flowchart LR
    U[Operator workstations] --> E[Local HTTPS ingress]
    E --> UI[Bundled React console]
    E --> A[Go API replicas]
    ID[Local Keycloak and directory] --> A
    V[Proposed local vault] -.-> A
    T[Approved Telegraf hosts and site collectors] --> A
    A --> TS[(Local VictoriaMetrics samples)]
    A --> D[(Local PostgreSQL; HA unimplemented)]
    A -.-> R[(Proposed Redis; no current client)]
    W[Go workers] --> D
    W --> P[Local paging gateways]
    W --> O[Protected evidence and backup storage]
    M[Local Prometheus and Grafana] --> A
    M --> W
    X[Independent watchdog and fallback route] --> E
    CLI[nocctl on approved administration host] --> E
```

All core components reside in approved local management networks. Optional external systems have explicit integration/network contracts. This logical diagram does not by itself establish HA or independent power/network paths.

## Modules and processes

Use one Go codebase with identity/workspaces, inventory/services, connectors, events/alerts, incidents, maintenance, schedules/notifications, handover/knowledge, reports/evidence, audit and platform modules. Run API, worker and administration CLI separately. Each domain exposes operations with invariants rather than uncontrolled cross-module writes.

PostgreSQL stores authoritative records, receipts, jobs, outbox, audit and current telemetry admission reservations. A future Redis integration may hold shared limits/caches only after its role is implemented and qualified. Database transactions atomically persist a domain transition, its history, audit, UI invalidation and notification intent. Paging network side effects occur after commit through workers.

Telegraf sample ingress has a separate boundary: commit a PostgreSQL attempted-write reservation, write to VictoriaMetrics, then revalidate and commit operational coverage/detector evidence. External sample acceptance is not atomic with the final domain transaction. Reservations are not refunded on store or operational-commit failure; retained samples alone do not prove accepted coverage. See [telemetry admission](TELEMETRY_ADMISSION.md).

## Workspace and privilege boundaries

An installation can operate one workspace or several separately administered management domains. API membership and site/service scopes are checked before opening a transaction. Set workspace/actor context locally; operational records are workspace-owned.

Force RLS on workspace-owned tables with a non-owner, non-superuser runtime role. Composite `(workspace_id, id)` relationships prohibit cross-workspace links. Cache keys, jobs, object paths, exports, search counts and streams carry the same context; note audiences are checked separately from workspace membership.

The dispatcher reads a restricted ready-job metadata surface: ID, workspace, type, due time and lease generation, with no event/incident payload. The worker opens a workspace-context transaction to process that job. Implement the metadata surface with deliberately narrow grants and reviewed SQL; there is no ordinary global payload-querying worker role.

A platform administrator has local infrastructure powers but application access to operational domains remains explicit. Host root/database administrators are trusted infrastructure actors. A compromised runtime that can execute arbitrary SQL may change application context; RLS supplements reviewed authorization and parameterized SQL, not protection from total application/host compromise. See the threat model.

## Identity, secrets and connectivity

Serve the UI and API from one internal HTTPS origin. Use backend-managed OIDC authorization-code/PKCE with state/nonce validation and verified issuer/audience/signature/time claims. Session cookies are secure, HttpOnly and SameSite with CSRF checks on mutations. No browser-local-storage credentials.

Local identity supports local accounts, MFA and optional AD/LDAP federation. Authorize by verified issuer/subject plus local membership, not email or arbitrary directory group claims. Revoke sessions/streams within 60 seconds. Directory/IdP outages follow tested, narrow emergency procedures; do not add a public unrestricted recovery endpoint.

A connector credential binds to one workspace and configured connector. Incoming payloads do not select a workspace. Store hashed inbound credentials and local-vault references for upstream secrets. Management targets/protocols are configured and approved; payload URLs cannot initiate arbitrary network access.

## Detection and processing

1. Authenticate the connector and enforce workspace state, byte/event limits, fair admission and backlog/storage budgets.
2. Validate the envelope and canonical hash. Commit receipt and processing intent before returning accepted status.
3. Map source assets/conditions and preserve unknown mappings in review/quarantine.
4. Deduplicate immutable source event identity; model each failure/recovery occurrence separately.
5. Apply only ordered/proven state under an occurrence lock and current worker lease generation. Reconcile uncertain source state rather than guessing from arrival time.
6. Evaluate the approved policy version, current absolute maintenance bounds, ownership and service context.
7. Commit alert/history/audit/UI change and eligible outbox intent atomically.
8. Deliver bounded, fenced notification attempts; record gateway delivery and human acknowledgement separately.
9. Reconcile inventory, active faults, gaps and checkpoints continuously with bounded upstream load.

The reliability and connector documents define failure cases and proof obligations. Delivery is at least once with domain idempotency. Exactly-once external messaging is not assumed.

## Scheduling and side effects

Jobs use leased claims with monotonically increasing generations and database-clock expiry. Before every state commit, verify current generation, owner and lease validity. Renewals and completion use conditional writes; a paused stale worker cannot commit after takeover. Long-running network activity occurs outside database transactions.

No lease can retract a network request already sent. Use stable notification/execution IDs and upstream idempotency/reconciliation. Ambiguous outcomes become explicit repair states. If a future release includes Redis for admission, it must qualify conservative rejection/degradation during Redis outage while PostgreSQL-owned jobs and incidents retain their authority. The current process has no Redis dependency or implemented Redis outage mode; durable telemetry admission fails closed when PostgreSQL reservation state is unavailable.

Use weighted rotating workspace scheduling, bounded concurrency and reserved capacity for recovery/overdue paging. A storm must not monopolize the queue. Add NATS only after measured contention or site/ingestion requirements justify a second durability boundary.

## Authoritative systems

| Domain | Authority | Conflict rule |
| --- | --- | --- |
| Local membership/roles | NOC application | Directory authenticates; explicit approved mappings grant membership |
| Device observations | Local NMS/qualified source | Update source-owned fields and preserve freshness/provenance |
| Service owners/criticality | NOC application | Observations do not overwrite accountable ownership |
| IPAM/DCIM | Existing local NetBox, or initial limited inventory | Declare field authority before integration/migration |
| Incident lifecycle | NOC application initially | Local ITSM links first; field authority/loop prevention before sync |
| Telemetry history | Local purpose-built backends | Authorized links/queries; no unbounded raw series in operational DB |
| Secrets | Local vault | Recovery/rotation owned by security; no copy into event evidence |
| Audit/evidence | Operational ledger plus protected storage | Corrections append; verification/retention are separate controls |

## Service health and UI updates

Derive service health from approved checks and freshness policy. Missing validated service signals yield unknown service health with component observations and operator-assessed impact. Component failures are not automatically service downtime when redundancy may exist. v1 impact recommendations retain evidence/provenance and the measurement policy.

SSE carries scoped resource invalidations, not unrestricted event payloads. Snapshot includes a consistent cursor; replay returns committed changes after it. Allocate workspace-local cursors with transactional serialization so a later-committing change cannot fall below an already issued watermark. A raw sequence allocated before commit is insufficient. LISTEN/NOTIFY is a wake-up hint, not durable replay history.

Authenticate replay, cursor and visibility on every connection, cap streams, recheck revocation and signal full resync when history expires. Coalesce browser invalidation; make freshness/connection state visible.

## Scale and installation

The proposed enterprise profile requires local redundant API/workers, qualified PostgreSQL HA/PITR and isolated evidence/backups. Redis failover is required only if the declared release includes an implemented Redis role. No enterprise profile is qualified yet. Current-schema database admission and bounded archive/restore evidence are recorded in [recovery compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md); coordinated external-store/key recovery remains unqualified. Site monitoring follows approved connectivity/proxy profiles. Hardware and network failure domains are explicit in the deployment document.

Larger installations can add site/management-zone collectors or separate operational cells only after measurement. Cells need stable workspace routing, ownership, backup and a fenced migration plan; merely multiplying instances is insufficient. Offline installation/update and node diagnostics are first-class platform deliverables.
