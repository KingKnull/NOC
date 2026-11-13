# Connector and site engineering

Status: proposed v0.2 · 3 November 2026

## First supported collection model

Use Telegraf for hosts, VMware, firewalls/devices over SNMPv3 and HTTP/TCP probes. The NOC owns enrollment/independent approval and centrally generated fixed configuration templates. Authenticated numeric batches enter local VictoriaMetrics, while separate heartbeat/sample checks feed the existing coverage alarms. See [Telegraf collection](TELEGRAF_COLLECTION.md). OpenTelemetry is deferred until application traces are needed.

Monitor collector, time-series store and site paths independently. Telegraf is the supported collection path.

The application runs no generic discovery scan or arbitrary remote command from an event payload. Onboarding explicitly approves targets, protocols, profiles, ownership, rate and network path. Credentials stay in the local vault or NMS according to their authoritative role.

## Connector contract

Every connector has an owner, workspace/site scope, source/version compatibility, approved destination/protocol, credentials reference, collection/reconciliation schedule, timeout/retry limits, durable checkpoint, last successful observation, gap detection and repair method.

The adapter maps source asset/rule/interface identities to stable local assets and conditions. The generic event contract binds recovery to the original occurrence. Transport retries preserve source event ID and immutable content. Unsupported/uncertain ordering triggers current-state reconciliation and evidence, not a fabricated clock-based sequence.

Health states distinguish ready, degraded, stale, unauthorized, incompatible and disconnected. A healthy TCP connection is not proof of recent complete telemetry. Heartbeats/checkpoints contain bounded operational metadata without secrets.

## Site disconnection and buffering

Qualify Telegraf output buffering at the installed version. The generated 10,000-metric memory buffer is not durable across collector restart; measure outage budgets and data loss. Configure source action retries or an explicitly supported persistent forwarding path where event delivery requires one.

For any forwarding spool, persist accepted upstream items before acknowledging them, encrypt/protect the spool, cap disk/age/bytes, retain stable identities and expose rejected/lost/gap counters. Size it from measured outage duration and event volume. Full disk cannot yield a false successful acknowledgement.

On reconnect, use bounded overlap/checkpoints and idempotency, prioritize current faults/recoveries, reconcile active source state and identify coverage gaps. If complete history cannot be recovered, mark the missing interval and preserve unknown availability. Do not claim uninterrupted detection from a current-state snapshot.

## Device and protocol qualification matrix

| Capability | Initial responsibility | Evidence required before support |
| --- | --- | --- |
| ICMP/TCP/HTTP/DNS availability | NMS/approved local probes | Failure/recovery, timing, source location and freshness |
| SNMPv3 device/interfaces | Telegraf authPriv templates | Auth/privacy, counters/reset, errors/discards, interface identity and bandwidth units |
| Legacy SNMPv2c | Exception-controlled NMS profile | Management-network restriction, protected community and accepted ownership/risk |
| Servers/VMs | Approved Telegraf host/vSphere templates | Host/resource identity, permissions, CPU/memory/disk and silent-agent behavior |
| Routing/VPN/wireless/environment | Vendor-specific approved profile | Representative BGP/OSPF/tunnel/AP/facility failure and recovery evidence |
| TLS/synthetic service checks | Approved local/independent probe locations | Certificate/DNS/auth failure, latency/availability semantics and dependency scope |
| Syslog/logs/traces/flows | Selected local backends in v1 | Transport/auth, retention/privacy, access isolation and investigation usefulness |
| gNMI/streaming telemetry | Qualified v2 connector | Subscription/backpressure, reconnect/schema and vendor compatibility |
| Config/privileged diagnostics | Approved backup/bastion tools in v1 | Scope/credential/session control, integrity, rollback and restore |

Record manufacturer/model/firmware, template/MIB/API versions, expected checks, intervals, licensing and supported limitations. A generic SNMP response does not certify device health/routing/HA behavior. Discovery is rate-limited and approved for fragile devices.

## Commissioning checklist

1. Approve site ownership, workspace scope, network path, protocols and device credentials.
2. Verify local DNS/time/certificate trust and configured source version.
3. Import assets into review with stable source IDs and provenance; resolve duplicate IP/name and unknown ownership.
4. Assign required profiles/service mappings and freshness bounds.
5. Test firing/recovery, duplicate/disordered delivery and temporary source/site loss.
6. Test API pagination, token expiry/rotation, limits/backoff and durable checkpoint repair.
7. Validate real local paging/acknowledgement and independent stale-collector detection.
8. Record protocol/device support, known gaps, owner, next review and acceptance evidence.

## Local notification and ITSM adapters

Paging adapters must expose accepted/sent/failed/ambiguous delivery, original human-acknowledgement deadline and independent fallback. Callbacks authenticate, bind to a stored local delivery ID and reject replay. The UI can record an authorized human acknowledgement when the gateway provides no direct acknowledgement protocol; distinguish its source.

Local ITSM integration starts with links. Before bidirectional sync, choose authority per status/priority/assignment field, stable external IDs, origin markers, loop prevention and conflict handling. An ITSM outage must not block local incident coordination.

## Connector qualification gate

The implemented Telegraf templates support numeric host/vSphere/SNMP/probe samples, approved configuration revisions and separate heartbeat/sample coverage. The source-neutral inventory/review foundation has no current Telegraf discovery producer; use manual asset onboarding until reviewed resource mapping is added. Commission expected-check profiles independently; see [MONITORING_COVERAGE.md](MONITORING_COVERAGE.md) and [INVENTORY_RECONCILIATION.md](INVENTORY_RECONCILIATION.md). Bulk review, template governance and live fleet qualification remain pending.

Use recorded redacted fixtures plus representative live local systems. Test permissions, protocol versions, source mapping, stale/no-data detection, site buffering/gap reporting, replay and redaction. Keep a supported-version/device matrix with release evidence. Unqualified connectors remain disabled or explicitly scoped experimental profiles.
