# Log Intelligence architecture

The subsystem extends the existing Go/pgx/PostgreSQL platform and React console. Identity, workspace/site authority, incidents, notification intents, audit, retention controls, and cryptographic infrastructure remain application-owned. The module has no AI, machine-learning, external AI API, or SaaS runtime dependency.

## Ownership boundaries

| Boundary | Authority and purpose |
| --- | --- |
| Approved source / collector credential | Workspace, source identity, site and configuration provenance |
| PostgreSQL log metadata | Sources, rules, saved searches, receipts, detections, evidence references, search history and retention configuration |
| Encrypted bounded journal | Exact original bytes and recoverable accepted event payloads |
| VictoriaLogs | Masked persistent searchable event envelopes and deterministic analytics |
| Existing incidents / outbox | Incident lifecycle and notification delivery intent |
| Preserved evidence | Fixed investigation artifacts, integrity manifests and custody controls |

Migration 023 creates workspace-owned `log_records` and append-retained `log_record_history` with forced RLS and recovery/workspace write fences. It does not put every raw log event in PostgreSQL. Metadata may retain hashes and references; originals remain in protected filesystem storage.

`logintel.Backend` separates write, search, event lookup and health from platform business rules. Exact analytics is an optional explicit backend capability; an unsupported backend cannot provide decorative statistics. The first backend is VictoriaLogs.

The journal uses AES-GCM with workspace/event identity as associated data, private filesystem permissions, interprocess admission locking, byte/event limits, disk reserve, and synchronized exclusive publication. Its key derives through the existing recovery storage-key infrastructure under a distinct log-journal context. This adds no independent key-management service.

Source-level normalization preserves original bytes and SHA-256 while producing a masked search record. Rules use deterministic query/matching/window logic. A stable producer identity is scoped to workspace and source; byte-identical content under separate producer identities remains separate events. Conflicting content under the same identity is rejected.

## Durable acceptance and indexing

Platform ingestion creates staged metadata, durably publishes the encrypted event, then commits accepted receipt state. It must not return durable acceptance solely because an in-memory buffer contains the event. Failures between journal and database steps are recoverable from receipt identity and exact retained payload; ambiguous client outcomes are retried with the same producer identity.

The log worker is distinct from ordinary incident/paging workers and uses bounded batches/deadlines. External indexing cannot be part of a PostgreSQL transaction. VictoriaLogs delivery therefore remains at least once. Search envelopes retain stable event IDs, and backend queries deduplicate replay copies before counts/paging.

VictoriaLogs JSONline may skip invalid lines while returning HTTP success. The adapter validates its own complete encoded batch and verifies every workspace-scoped event ID plus masked payload hash through readback before returning backend-write success. Visibility verification has bounded retry delay. This verifies indexed content visibility; it is not a claim of storage-media durability or source truthfulness.

## Storage decision: VictoriaLogs v1.54.0

The community v1.54.0 Linux binary and official API documentation were inspected and exercised locally. It supports JSONline ingestion, field/full-text/time filtering, deterministic sort/limit pipelines, exact grouped identity counts, health, private authenticated HTTP, and persistent per-day partition storage. These capabilities fit the existing VictoriaMetrics-oriented local architecture without replacing metrics storage.

The adapter stores fixed-precision UTC event/receipt time fields and a typed masked event envelope. It does not expose LogsQL to operators. A query AST and allowlisted fields generate escaped filter expressions; the adapter independently adds workspace and allowed sites, query timeout, and partial-response rejection. Response bounds and scope/ordering validation provide defense against a broken or incorrectly configured backend.

### Retention capabilities and limits

Community v1.54.0 exposes a global `-retentionPeriod`, with a minimum of one day. It also exposes `-retention.maxDiskSpaceUsageBytes` and `-retention.maxDiskUsagePercent`, which may discard older day partitions under pressure, and `-storage.minFreeDiskSpaceBytes`, which stops acceptance. It has no inspected community `retentionFilter` flag for workspace/category/severity policy exceptions.

The optional deletion API, enabled by `-delete.enable`, accepts an arbitrary backend filter at `POST /delete/run_task` and returns an asynchronous task ID. Completion is observed through `/delete/active_tasks`. v1.54.0 supports a separate `-deleteAuthKey`; use a private key file if provisioning it. Deletion rewrites data and is documented for exceptional use, so routine selective-retention throughput must be measured before committing to it. Ordinary operators must never receive this API, key, or arbitrary filter access.

Consequently, global VictoriaLogs retention alone cannot enforce the prompt's per-workspace/category/severity policies or legal holds. A PostgreSQL policy row is an intent, not proof of external-store enforcement. Full selective retention requires a tested implementation using appropriate storage routing or controlled asynchronous deletion, with exact hold/evidence exclusions and auditable completion. Until that exists and is exercised against the real backend, the capability must remain explicitly incomplete.

Investigation artifacts are preserved outside ordinary VictoriaLogs retention. Do not apply pressure-driven deletion to evidence storage or claim the log store is immutable. Hashes establish content consistency relative to a trusted reference; source authenticity, protected custody, signing trust, complete manifests, and retention are separate properties.

### Availability, backup and consistency

The initial backend is one local service, not a qualified HA topology. PostgreSQL, the encrypted journal, VictoriaLogs partitions, evidence artifacts, and recovery keys have distinct backup/restore boundaries. A database-only backup cannot recover the module's accepted raw evidence. Coordinated restore must reconcile receipts and indexing while maintaining installation quarantine and current access/hold policies.

The current query cutoff uses receipt time. Ordinary new ingestion does not enter an earlier cutoff, but delayed indexing of old accepted events and concurrent backend retention can change results. VictoriaLogs has no inspected transactional search snapshot across calls. Preserve a fixed evidence acquisition when strict repeatability is required.

## Verified scope

The local v1.54.0 backend test actually executed ingestion, duplicate delivery, scoped search, cursor paging, exact analytics, and health. Unit/HTTP-adapter tests exercise injection/budget validation, foreign or malformed rows, raw-original rejection, and private backend-origin rules. These checks do not prove HA, physical-disk durability, production capacity, complete selective retention, or real-device collection. Release claims must cite stronger evidence for those scopes.
