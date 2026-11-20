# ADR-044: Physical and logical link mapping (NET-005)

- Status: Accepted. M1 (link claims, schema 35), M2 (scoped link graph), M2b (versioned interface inventory entities, schema 36) and M3 (versioned VLAN membership entities, schema 37, plus the graph's native `vlan` origin) implemented 19 November 2026. Family v1 scope complete; estate/device/production qualification open.
- Scope: NOC only. No vendor estate, device or production operation is claimed.

## Problem

Ports, circuits, VLANs and logical links have no native representation.
The platform retains normalized neighbor rows (LLDP/CDP, ADR-038), interface
binding evidence (ARP/FDB, ADR-043) and relationship mappings (NET-017), but
cannot represent a physical cable, a provider circuit or a VLAN membership as
a first-class, versioned, provenance-carrying entity - and cannot represent
two sources disagreeing about the same link without silently dropping one.

## Decision (M1: link claims)

1. **Claims, not truth.** Physical and logical links are *claims* recorded
   with provenance. A claim says "source S observed at T asserts that this
   link exists with these endpoints". The platform never infers topology
   that no source claimed, never merges claims, and never resolves
   disagreements silently.
2. **Entities.** `link_claims` (schema 35) carries `kind` ("cable" |
   "circuit"), a name, an optional provider identifier (circuits), exactly
   two endpoints (`endpoint_a`, `endpoint_b`; each a device label plus
   interface identity: if_index and/or if_name), provenance (`source` in
   manual | snmp_run | lldp_observer; `source_ref` required for non-manual),
   `observed_at` verbatim, and `state` (active | retracted). Records are
   versioned and bounded like every other retained entity.
3. **Distinct relationships stay distinct.** A cable is one physical
   segment between exactly two ports. A circuit is a provider-managed
   relationship that may span many cables; it never pretends to be a cable.
   Logical links (VLAN membership, dependency edges) land in later
   milestones of this family and never reuse the cable/circuit kinds.
4. **Conflicts are represented, not resolved.** Two active claims of the
   same kind that bind the same endpoint (device + interface identity) to
   different link names are in conflict. Both claims are retained and both
   reads surface `conflict: true` with the conflicting claim ids; only an
   explicit retraction resolves a conflict. Absence of claims never
   establishes absence of links.
5. **Provenance is mandatory.** Every claim records its source and verbatim
   `observed_at`. Manual claims record the operator through the audited
   action trail; derived claims must name their run/observer in
   `source_ref`.
6. **Scope.** Claims are workspace-scoped; reads are `read` authority
   scoped; create/retract are engineer actions with idempotency keys,
   If-Match versioning and audit entries.

## Non-goals (M1)

- Scoped graph queries and path enumeration (M2: adjacency views built
  from claims + retained neighbor rows, with claims always distinguished
  from observed adjacency).
- VLAN entities and interface inventory as separate registries (later
  milestones).
- Any automatic reconciliation of conflicting claims.

## Decision (M3: VLAN membership entities)

1. **One row, one logical relationship.** A `vlan_entities` row (schema 37)
   governs exactly one statement: VLAN `<vlan_id>` (1..4094) with governed
   `name` is carried on one interface endpoint (`device` plus if_index and/or
   if_name). VLAN membership never reuses the cable/circuit claim kinds: a
   trunk carrying many VLANs is many rows, and a row never claims a cable.
2. **Versioned, provenance-carrying, immutable identity.** `vlan_id`, the
   endpoint identity and the provenance (`source` in manual | snmp_run |
   lldp_observer, `source_ref` required for non-manual, verbatim
   `observed_at`) are immutable at the SQL fence. Only the governed name
   changes, under exact If-Match versioning; retraction is terminal and rows
   are retained as provenance history.
3. **Conflicts are represented, not resolved.** Active entities with the same
   `vlan_id` under different governed names surface `conflict: true` with each
   other's ids on every read and on create. Nothing is renamed, merged or
   dropped automatically; only explicit rename or retraction changes the
   picture. Absence of entities never establishes absence of VLANs.
4. **Three surfaces, never merged.** Governed entity registries, source link
   claims and retained observed rows remain separate evidence streams. The
   graph presents them side by side with distinct origins; it never converts
   one into another.
5. **Native graph representation.** The scoped link graph carries a third
   origin `vlan` with `vlan_membership` edges from the carrying device
   endpoint to the representation node `vlan:<id>`. Label equality is
   representation, not topology inference.

## Non-goals (M3)

- Protocol-driven VLAN discovery (SNMP bridge/VLAN tables) as an automatic
  producer; membership is governed evidence only.
- Cross-device VLAN path/topology inference and per-VLAN span analysis.
- Any automatic reconciliation of conflicting membership names or precedence
  between interface inventory, claims and memberships.

## Consequences

- Operators can record cable and circuit facts with full provenance and
  see disagreements instead of losing them.
- Conflict annotation is computed at read time over active claims (bounded
  workspace scope, cap 100 rows); it never mutates rows.
- The register line "versioned interface/link/circuit entities and scoped
  graph queries" is satisfied at v1 scope: claims (M1), the scoped graph (M2),
  interface inventory (M2b) and VLAN memberships with the native `vlan` graph
  origin (M3). Estate, device and production qualification remain open.
- Disagreement is a first-class, permanent state: three registries can
  disagree about the same endpoint or VLAN and the platform shows it rather
  than picking a winner.
