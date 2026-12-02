# Aether Network Intelligence Engine architecture

Date: 2 December 2026. Task: NET-ANIE-001.
[Full implementation plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md),
[repository audit](../reports/NETWORK_ENGINE_AUDIT.md),
[topology and identity contract](NETWORK_TOPOLOGY_MODEL.md).

## Status and existing ownership

ANIE is `IN_PROGRESS` / `PARTIAL` / `UNQUALIFIED`. This document distinguishes
implemented ownership from the accepted contracts for remaining development.
It does not certify a continuously operating discovery engine or estate.

| Responsibility | Current authoritative implementation |
| --- | --- |
| Device inventory and adoption | Existing PostgreSQL `assets`, connector inventory candidates and explicit inventory review; no parallel discovered-device catalogue. |
| Governed interfaces/VLANs | Existing `interface_entities` / `vlan_entities`; current device labels are not stable asset bindings. |
| Address discovery | Existing approved `discovery_plans` / `discovery_runs`; finite central TCP, optional ICMP/reverse DNS, reviewed candidate intake. |
| SNMP acquisition | Existing `snmp_plans` / `snmp_runs`; manual synchronous bounded LLDP/ARP/FDB, one governed observer per LLDP target. |
| SNMP protocol/security | One private pinned gosnmp runtime behind existing read-only Get/Walk; strict response, size, OID, deadline and authority boundaries. |
| Secret custody | Deployment-owned startup profiles with exact grants/revisions; bounded private Linux files or protected environment, never secret values in PostgreSQL/API/UI. |
| Main graph | Existing `GET /api/v1/workspaces/{ws}/topology/graph` and `topology_graph.go`, currently bounded reported-neighbor graph; no additional ANIE graph API. |
| Metrics | Existing authenticated Telegraf ingress and VictoriaMetrics; ANIE does not replace or duplicate telemetry collection. |
| Diagnostics/events | Existing deterministic logs/VictoriaLogs, audit/change, event/alert/incident infrastructure; topology event integration remains unfinished. |
| Operator console | Active Svelte5 review/profile/neighbor views and SNMP controls; complete device/interface/progress/history workflows remain unfinished. |

The existing separate link graph is a legacy evidence-adjacency view. It does
not become a second ANIE device graph. The product remains self-hosted and
AI-free; no new database, broker, identity provider or mandatory cloud service.

## Implemented execution boundaries

An engineer proposes an immutable finite plan; a different current lead/admin
approves it for a finite validity. Execution and publication retain current user,
workspace/site/audience, approver, connector/profile, credential and lease checks.
Network work occurs outside short PostgreSQL transactions. One whole-collection
deadline spans agents, tables, walks, authority checks and retries; cancellation
interrupts UDP reads. Current authority is checked before every datagram and
publication. Already-sent packets cannot be recalled.

Plans store references and revisions, never secret values. Access audit/run
admission commits before working credentials are acquired. The SNMP-specific
loader owns `_FILE` handling; generic executable secret bootstrap must not read
or copy SNMP files into a second environment source. See
[configuration](../operations/SNMP_CONFIGURATION.md),
[security](../operations/NETWORK_DISCOVERY_SECURITY.md) and ADR-059–061.

Successful protocol transport is not device health, hardware identity, physical
cabling, completeness or service recovery. Explicit unknown/missing/stale/
unsupported/partial states remain distinct from zero, down or removed. ARP/FDB
bindings are endpoint evidence, not proof of physical links or unique devices.

## Accepted durable execution contract — not implemented yet

[ADR-062](../decisions/ANIE_DURABLE_DISCOVERY.md) extends the existing discovery
and SNMP run ownership rather than repurposing receipt-backed event jobs or
introducing a duplicate queue service. Background admission must durably return
queued state before network work, then expose bounded progress/cancel/history.
Existing inline clients remain explicitly supported; new console background
requests must say queued, never completed, when only admission succeeded.

Each worker attempt pins run/plan/workspace versions, owner and monotonically
increasing claim generation. Claims, safe audit and credential acquisition are
separate from network work; every datagram/progress/publication checks current
claim authority. Reclaim is bounded and may repeat uncommitted read-only requests.
A stale worker cannot publish, cancel or finish its successor. Ambiguous commits
are resolved by retained-state reads, not blind re-execution.

The API, standalone worker and embedded worker share one domain implementation
and private credential provider. Worker identities identify executors, while
current human requester/approval membership remains the operation's authority.
Bounded pools/queues, fair due-work selection, backoff, shutdown, health and
failure states are required. Recovery quarantine and workspace version changes
invalidate old execution even after later reactivation. No scheduled job turns
expired approval into standing authorization.

No new migration/schema version is present for this contract yet. Current schema
is47. The next execution migration must preserve prior rows/constraints, normal
installation and forced-RLS fences, update exact migration/recovery/readiness
contracts, refuse unknown object collisions and qualify replay/rollback paths.

## Remaining data flow and integration

System/interface discovery must publish immutable protocol evidence tied to the
approved asset/target/source revision, then enrich existing reviewed inventory
and stable interface aliases. Never manufacture vendor/model/classification or
merge hardware from a management address, hostname or MAC alone. See the
[identity contract](NETWORK_TOPOLOGY_MODEL.md).

Retain directional LLDP/CDP originals while correlating agreeing reverse facts
into one typed canonical physical connection. Keep LAG, VLAN, routing, wireless
and inferred relationships separate, including confidence/time/expiry/evidence.
Correct bridge-port versus ifIndex namespaces before broader ARP/FDB joining.
Add IPv6 ND, VLAN-aware tables and read-only routes/BGP/OSPF facts separately.

Map Telegraf connector/config revision, permitted metric labels and stable
asset/interface identities explicitly. Leave high-volume values in
VictoriaMetrics. Unsupported/missing/stale counters remain nullable; HC precision,
reset/discontinuity and rate calculations need their own actual verification.
Extend the existing graph additively with bounded scoped filters/details/history,
thresholded idempotent events and explained incomplete dependencies/paths.

Approved recurrence depends on bounded durable execution, retained-evidence
quotas/holds/archival and independent workload budgets. Current plan/run caps
must not be bypassed by deleting evidence. Suggested polling intervals are
configuration starting points, not implemented schedules or capacity guarantees.

## Verification and delivery gates

Use controlled loopback/scripted agents for protocol/failure cases and actual
restricted PostgreSQL/TLS for persistence, audit, authority, claim/restart/cancel,
recovery and ambiguous-commit behavior. Keep fixtures, component labs, installed
processes, actual vendor devices and production acceptance distinct. Verify
source/API/schema/UI consumers and active Svelte behavior for each increment.

The [full plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md) retains all eight phases
and every explicit completion requirement. Architecture contracts alone do not
close a feature. Actual vendor/estate targets, production activation and disruptive
credential/infrastructure changes require their separately approved procedure.
