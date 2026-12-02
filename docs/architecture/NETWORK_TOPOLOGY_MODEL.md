# Network topology identity, evidence and relationship contract

Date: 2 December 2026. NET-ANIE-001.
[Engine architecture](NETWORK_INTELLIGENCE_ENGINE.md),
[implementation plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md),
[current source audit](../reports/NETWORK_ENGINE_AUDIT.md).

Status: accepted design for remaining implementation. Existing entity/source
ownership below is implemented; proposed stable bindings/canonical relationships
are not yet claimed as shipped APIs, migrations or qualified behavior.

## Entity identities and current limits

| Item | Authority / stable reference | Interpretation |
| --- | --- | --- |
| Device | Existing workspace-scoped `assets.id` UUID | Operator-owned inventory entity; not an IP address or connector's source label. |
| Candidate | Existing connector/source identity plus candidate UUID | Intake evidence awaiting explicit review; not automatically a managed device. |
| Observer | Independently approved profile's existing `observer_asset_id` and profile hash | Current SNMP LLDP plan binds one literal target to one governed observer; no automatic device bootstrap. |
| Interface | Existing `interface_entities.id` UUID | Governed interface entity. Its current device label/index/name tuple lacks a physical asset FK and persistent alias model. |
| VLAN | Existing `vlan_entities.id` UUID and source VLAN facts | Scope matters; a numeric VLAN ID alone is not a globally unique segment. |
| Source observation | Existing source/batch/run/row references and observed clock | Immutable evidence; receipt/publication time is separate from observation time. |
| Relationship | Existing directional neighbor reports / governed link claims | Current reports do not yet provide one stable canonical physical connection per agreeing endpoint pair. |

Do not rename/re-key assets because a hostname or management address changed.
Do not automatically adopt a candidate, merge two assets, or rewrite an agreed
manual identity decision because new telemetry matches a weak signal.

## Required device binding and conflict semantics

Extend existing assets with bounded identifier evidence/aliases using workspace+
asset foreign keys; this is subordinate identity evidence, not a second device
inventory. Identifier records need source kind/reference, namespace, value,
observation times, state/version and review provenance. Retain original source
values alongside their validated normalized comparison forms.

Potential signals include serial/vendor namespace, chassis identity, base MAC,
SNMP engine identity and existing reviewed asset/source bindings. No one signal
is universally unique: virtual/shared MACs, cloned engine IDs, default serials,
renames and address reassignment are real ambiguity. Unknown/invalid/common
placeholder identifiers cannot become strong evidence. A v3 transport engine
pin lasts one client acquisition and is not persistent hardware identity.

Resolution must return explicit unresolved, candidate-match, corroborated or
conflict evidence with explanations. Independent strong signals may support a
reviewed candidate match; weak names/IP/MAC labels cannot silently authorize a
merge. Conflicting identifiers across multiple assets remain visible. Manual
resolution requires current access to every affected site/entity, exact versions,
reason and atomic state/history/audit/change. Preserve both original assets and
observations rather than silently deleting one to remove a conflict.

An approved acquisition binding must pin exact target, asset UUID, source/profile
revision and credential reference/revision. Future multi-target plans require a
separate explicit binding for every target. Unexpected persistent identity/engine
changes create conflict/unresolved outcomes and block automatic reassignment;
operator review is required before trusting replacement hardware at the same IP.
Historical observations retain the original asset/binding revision.

## Required interface identity and aliases

Add explicit workspace+asset FK binding to the existing interface registry,
keeping old label-based entities readable and unresolved until reviewed. Existing
interface UUIDs are the stable references; `ifName`, `ifDescr`, aliases, ifIndex,
MAC and discovered hardware-port identifiers are evidence/aliases.

An ifIndex belongs to a particular observed device/inventory or boot generation.
It must not automatically identify the same port after a reboot/index reuse.
Interface names may change; virtual/aggregate ports may share MACs. A reviewed
stable physical-port identity or corroborated alias mapping can preserve the
interface UUID across rename/reindex. Otherwise expose unresolved/conflict state
and retain the prior mapping; do not fabricate continuity from tuple equality.

Preserve time-bounded index/name/hardware aliases and their source generation.
Expose aggregate/member relationships separately from individual physical ports.
Unsupported name, MAC, speed, MTU, admin/oper status and telemetry remain explicit
missing values. A missing interface in a partial/failed run does not retract it.

## Required canonical relationship identity

A physical connection uses stable asset/interface endpoint references and an
explicit relationship type. Canonicalize an undirected physical endpoint pair
once; agreeing reverse LLDP/CDP observations become evidence for that one
connection while their directional originals remain intact. Keep parallel member
ports as separate connections. An aggregate link is a distinct relationship,
not a reason to collapse physical members.

Logical/VLAN/VRF, routing adjacency, LAG membership, wireless association,
operator claim and deterministic inference require their own typed namespaces
and direction/context where applicable. A numeric VLAN or matching IP/MAC alone
cannot establish identity or a cable. Raw bridge-port numbers cannot be joined
as ifIndex values without the actual device-scoped mapping chain.

Every relationship needs stable ID, type, endpoint references, evidence sources,
first/last observation clocks, confidence, current state and expiration/staleness.
Direct observation, corroboration, inference and unknown are distinct categories.
Confidence is not health; reverse agreement is not physical cable certification.
Conflicts and missing reverse reports remain explicit rather than inventing a
confirmed edge. Old label-only evidence remains unresolved compatibility data.

## History, telemetry and state changes

Identity/alias revisions preserve historic graph endpoints on rename/readdress.
Record topology changes against stable entities and original comparison evidence.
Use configurable consecutive-observation/absence thresholds and idempotent event
keys. Partial, unsupported, canceled, failed, out-of-scope or administratively
disabled acquisition cannot prove disappearance or automatically set offline.

Telegraf mappings pin connector/config revision, workspace/site, asset and stable
interface identity plus approved label evidence. Unknown, ambiguous or mismatched
labels do not authorize metrics access or prove device identity. Keep numeric
series in VictoriaMetrics and represent missing/stale/unmonitored data honestly.

Use the existing primary topology graph API with additive typed fields and
bounded current-authority filters/detail/history. Preserve original reports and
existing consumers. Dependencies/paths must identify unresolved segments and
explain inferences; incomplete evidence cannot support a definitive L2/L3 path.

## Implementation gates

The current schema/API does not yet implement the FK/identifier/alias/canonical
connection extensions described here. Before writing that migration, inspect
current consumers/recovery/retention, record its specific ADR, qualify workspace/
site/FK/version/claim boundaries and preserve old entities and source originals.
Acceptance includes renamed/readdressed devices, cloned/duplicate identities,
manual conflict resolution, interface rename/reboot/index reuse, reciprocal/
missing/conflicting/parallel links, missing/stale telemetry and isolated history.
