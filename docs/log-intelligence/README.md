# AETHER ATLAS Log Intelligence

This module adds deterministic collection, normalized search, rule evaluation,
incident integration and separately preserved evidence to the existing Go and
React application. It has no AI, model, external AI API or SaaS runtime dependency.
Core services are self-hosted. Production qualification remains open.

## Implementation and ownership

| Area | Existing implementation reused | Log module change |
|---|---|---|
| Ingestion | Connector credentials, workspace admission transactions | Authenticated item/batch API; bounded RFC3164/5424 UDP/TCP/mTLS listeners |
| Storage | Existing protected storage-key provisioning | AES-GCM durable journal; VictoriaLogs v1.54.0 search projection; PostgreSQL metadata only |
| Search | Workspace/site membership and operator session | Bounded AETHER query AST, safe backend translation, scoped pagination and exact analytics |
| Parsing | Existing collector operating conventions | Versioned JSON, text, Syslog and deterministic Linux/network classifiers |
| Alerting | Existing classification and notification outbox | Scoped log findings and deduplicated alert linkage |
| Incidents | Existing incident creation/lifecycle and ownership | Rule findings create/update incidents; scoped log references and investigation view |
| Identity | Existing OIDC sessions and hashed collector credentials | No additional authentication system |
| Authorization | Current workspace/site roles, CSRF, forced PostgreSQL RLS | Source/rule review, raw-original and evidence access checks |
| Audit/evidence | Existing audit ledger, offline key provisioning and recovery contracts | Receipt/audit metadata, protected snapshots, independent manifest verification |
| Frontend | React/TypeScript/Vite and existing console components | Dashboard, explorer, sources, rules, saved searches and investigation controls |

Anomaly detection (volume, frequency, novelty, statistical, behavioral,
sequence) is implemented with deterministic statistics only; see
[ANOMALY_DETECTION.md](ANOMALY_DETECTION.md) and ADR-046. Isolation Forest and
all other ML paths are excluded by ADR-011.

PostgreSQL migration **023** adds `log_records` and immutable
`log_record_history`. The current central database compatibility contract is
schema30 with the complete ordered migration ledger; see
[recovery compatibility](../RECOVERY_SCHEMA_COMPATIBILITY.md). Migration023 is
the historical introduction of log metadata, not the current installation schema.
Log metadata stays outside generic operational collection endpoints.

## Acceptance boundaries

An accepted HTTP event has both an encrypted durable original in the configured
journal and a committed PostgreSQL receipt. Search indexing is asynchronous.
Ordinary host loss is outside local-disk durability unless the deployment supplies
and qualifies replication. Unknown/malformed logs remain searchable when admitted.

Search projections exclude original byte payloads. Restricted original inspection
and evidence export use separate authorized, audited endpoints. Hashes verify
consistency against a trusted reference; they do not establish source truth.
Evidence snapshots survive ordinary journal deletion and VictoriaLogs expiry.

VictoriaLogs automatic retention is global. Selective lifecycle controls and legal
hold coordination require additional tested orchestration; a stored policy draft
does not enforce indexed deletion. See [architecture](ARCHITECTURE.md) and the
[implementation ledger](IMPLEMENTATION.md) before making release claims.

## Operator and administrator documentation

- [Architecture and backend capability decision](ARCHITECTURE.md)
- [Ingestion and remote Linux forwarding](INGESTION.md)
- [Search](SEARCH.md) and [query language](QUERY-LANGUAGE.md)
- [Detection catalogue and coverage requirements](DETECTION-RULES.md)
- [Security](SECURITY.md) and [retention](RETENTION.md)
- [Deployment](DEPLOYMENT.md) and [backup/restore](BACKUP-RESTORE.md)
- [OpenAPI contract](../../api/openapi.json) and [log visibility/field guidance](SEARCH.md#pagination-and-total-counts)
- [Acceptance contracts](../LOG_INTELLIGENCE_ACCEPTANCE.md)

Every verification result applies to its recorded source and environment. Browser
fixtures, component tests and local backend integration do not establish supported
device coverage, enterprise throughput, HA or production readiness.
