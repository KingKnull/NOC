# Telemetry contract and storage ownership

Stage2, 2 December2026. Reuse current backend contracts; proposed extensions
below are not implemented APIs. Source authority: parent
`backend/internal/platform/{actions,collectors,topology_ingest,flows}.go` and
`api/openapi.json`. A route's presence alone does not authorize a connector.

## Metrics: existing contract

POST `/api/v1/ingest/{connector}/telegraf` over configured HTTPS with an active
connector Bearer credential and an independently approved Telegraf definition.
Use the existing Telegraf JSON batch serializer with nanosecond timestamps:
`{"metrics":[{"name":"...","tags":{},"fields":{},"timestamp":0}]}`.
The illustrative zero timestamp is a shape example, not an admissible sample.
`renderTelegraf` in the backend sets approved definition revision/hash tags and
secret variables. Use its exported configuration rather than inventing URLs,
tenant IDs, credentials or incompatible tags.

Backend injects `workspace_id`, `connector_id`, asset/site and approved-definition
provenance, validates template/metric/tag/field/clock bounds and caps normalized
samples at2,000. Arbitrary claimed workspace/device labels are not authorization.
Avoid unsafe batching: one Telegraf metric may expand into multiple numeric
samples. The API checks current authority before capacity reservation and again
after the external VictoriaMetrics write. Success requires the final operational
transaction; a timeout or late conflict can still leave samples in the store.
The current successful response is **HTTP204 No Content**, written only after
the final transaction. A managed adapter must not interpret an unrelated200,
redirect destination or arbitrary2xx page as that exact acknowledgement.
Therefore retry preserves the original measurement timestamps but offers no
exactly-once or cross-store atomicity guarantee.

Record outcomes distinctly: accepted, retryable, permanently refused and
ambiguous. Preserve queue data for review on permanent refusals; never convert
401/403/400/422 into a success. Honor backpressure and bounded timeouts; validate
the actual HTTP output's response/redirect/proxy/TLS/error policy before choosing
it for managed deployments. Compression is only enabled where the receiver
actually supports and bounds decompression. Successful metric export is not
proof of device health, complete backlog delivery or current central policy.

## Nonmetric streams

| Stream | Authority/destination | Existing/proposed boundary |
| --- | --- | --- |
| Inventory | NOC reviewed inventory/CMDB in PostgreSQL | Existing reconciliation; generic `/inventory` currently restricted to lab/dev protocol, so no production Telegraf reuse without adapter |
| Neighbors | NOC topology profiles, normalized originals, graph/history in PostgreSQL | Existing `/api/v1/ingest/{connector}/neighbors`, schema1, strict profile/hash/body and exact receipt |
| Network/service health | Approved probe numeric metrics and separately accepted coverage | Existing templates; preserve method/source/timestamp; do not conflate TCP time with HTTP response time |
| Flow events | Existing bounded `/flows` pilot and future measured analytical boundary | Do not put per-conversation identities in metric labels or add ClickHouse solely because the master specification names it |
| Logs | Existing protected-original/VictoriaLogs intake | Preserve current raw-TLS/Sentinel authority, retention and custody; no new duplicate log collector |
| Agent health | Existing metric internal stats plus managed agent heartbeat | Process, collector, exporter, queue and central acceptance are separate; native heartbeat adapter requires authority work |

## Versioning and identity

Retain existing schemas: metric shape is the backend's current Telegraf contract;
neighbor batches use explicit schema1. Additive local health/producer state has
its own schema version. Do not wrap existing metric payloads in an unsupported
envelope. Backend-issued agent ID, local producer UUID, connector UUID,
workspace, site and observed device identities are distinct. Schema changes
require documented reader compatibility, migration/recovery and exact-replay
tests. Topology provenance includes typed local/remote chassis/port, source row,
protocol, observed time/age/TTL; central correlation supplies retained confidence
and verification rather than an agent-invented cable assertion.

## Offline guarantees to prove

Use native WAL for metrics and bounded outboxes only where a nonmetric protocol
requires stable IDs/original-byte receipts. Qualify normal restart, prolonged
disconnect, retry jitter, high load, full disk/inodes, quota/retention/priorities,
corruption, certificate expiry and current-policy revocation during replay.
Keep delivery clocks unknown when evidence is absent. Never delete a WAL or
quarantined original on startup to force progress. Existing disk-pressure guards
must retain authority across service restart; disk persistence by itself is not
an offline/lossless guarantee.


## Stage4 security finding from inspected code

`plugins/outputs/http/http.go` currently accepts any2xx, consumes a successful
response body without a byte cap and provides `non_retryable_statuscodes` that
returns success after logging intentional loss. The common HTTP client has no
redirect override in its output configuration and therefore uses Go's default
redirect handling. The backend's generated template selects this existing
output. Those semantics are not enough to assert an exact204 authenticated
managed-delivery acknowledgement or bounded/redirect-safe response handling.

Before commissioning the fork's central transport, add a narrowly reviewed
extension or a justified upstream-compatible hook that preserves existing users,
reuses the same Telegraf JSON/HTTP protocol and WAL, forbids credential-bearing
redirects/proxy forwarding, bounds response bytes/time, accepts only the actual
backend acknowledgement, retains refused/ambiguous batches and records a real
acknowledgement clock. Test real local TLS/CA/auth denials, malicious redirects,
wrong2xx, oversized bodies, outages and restart replay. Do not enable upstream
nonretryable-drop settings to turn failures into successful delivery. This is
open implementation work, not a second telemetry protocol or a reason to add a
new storage engine. Compression support and decompression bounds must also be
verified against the actual receiver before activation.
