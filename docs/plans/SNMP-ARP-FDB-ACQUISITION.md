# Plan: SNMP ARP and MAC acquisition (NET-SNMP-003)

**Status:** implemented as bounded acquisition slices NET-SNMP-001/002/003, in
continuous roadmap execution. **Scope boundary:** this plan governs acquisition
and retention of protocol-derived endpoint observations only. The reconciliation
join (approved observations with aging and multi-interface ambiguity producing
endpoint records) and the inventory identity-candidate routing remain open NET-003
continuation work; nothing here approves those outcomes.

## Acceptance criteria (from the feature register)

- Build: no protocol-derived ARP/MAC acquisition or endpoint reconciliation.
- Acceptance: join approved ARP/FDB observations with aging and multi-interface
  ambiguity; stale entries cannot establish live presence.
- Data/API: timestamped ARP/FDB observations, interface binding and identity
  candidates.

## Settled decisions (ADR-043)

- Endpoint facts never enter the topology batch: `topology.Batch.Validate` is
  intentionally strict (`RemotePort` mandatory, LLDP/CDP only), so ARP/FDB rows
  land in a dedicated governed store, `snmp_endpoint_observations`.
- Plan configs carry an immutable `tables` set (1-3 of `lldp`, `arp`, `fdb`);
  stored plans without the key behave as single-table `lldp`. Proposals state
  the set explicitly.
- Rows are append-only evidence: insert-only grants plus an immutable write
  fence (no DELETE/UPDATE), workspace RLS, per-workspace (5,000) and per-run
  (100) capacity fences.
- Multi-interface ambiguity is preserved exactly: the same address behind
  several interfaces stays several rows with distinct source identifiers
  (`snmp-arp-<key>` / `snmp-fdb-<key>`), never merged or aggregated.
- Evidence rows carry full provenance: plan/run/config/profile hashes,
  observed_at, and the table index of the source row as `if_index` (ARP ifIndex;
  FDB bridge port). `if_name` is resolved through ifName where available (FDB
  via dot1dBasePortIfIndex when the agent exposes it) and stays NULL otherwise —
  never invented. Rows are exactly what the device reported.
- Staleness is explicit: `GET /snmp/runs/{id}/endpoints?fresh_seconds=N` bounds
  the query window and answers carry the standing limitation that stale rows
  cannot establish live presence and absence of a row cannot establish absence
  of an endpoint.

## Layers (completed)

1. **Engine (NET-SNMP-003 M1, `4037743`)** — strict ARP/FDB/ifName decoders in
   `backend/internal/snmp/endpoints.go` following the LLDP decoder contract:
   wrong-shaped index branches fail closed with `ErrUnexpected`, unmapped rows
   keep `Valid=false` and are never coerced, FDB bridge ports resolve through
   dot1dBasePortIfIndex only when observed, validation is pure before I/O.
2. **Workflow and store (NET-SNMP-003 M2, `7fd6bc8`)** — migration 34
   (`snmp_endpoint_observations` + fences + recovery bridge through schema 34),
   per-table read-only walks under the existing budgets, endpoint-row admission
   beside the topology batch under one commit-time authority recheck (mid-run
   revocation publishes nothing), the shared `max_rows` budget, and the
   `GET /snmp/runs/{id}/endpoints` evidence route with a bounded freshness
   filter.
3. **UI and contract (NET-SNMP-003 M3)** — `SnmpPanel` fact-family selection,
   endpoint evidence rendering with the staleness limitation, endpoint
   evidence validators (no secrets under any key, shape/ambiguity/provenance
   checks), and the OpenAPI contract (`SnmpEndpointObservation`,
   `SnmpEndpointList`, `GET /snmp/runs/{id}/endpoints`, `tables` in
   `SnmpConfig`).

## Continuation slices (open)

1. **Reconciliation join (NET-003)** — join approved ARP/FDB observations with
   aging and multi-interface ambiguity into endpoint records behind its own
   capability, plan and approval; stale rows must not establish live presence;
   inventory identity-candidate routing for non-LLDP rows stays unmodified until
   that slice. **M1 of this slice is implemented** (`backend/internal/endpoint`):
   the pure deterministic join (binding-identity candidates, ambiguity groups,
   verbatim evidence clocks, recent/stale presence bounded by the caller's
   window, fail-closed validation) with green unit tests. **The workflow
   slice is implemented**: evidence rows carry the reporting agent whose
   table namespace binds the source index ((agent, source row) row identity),
   and `GET /snmp/endpoint-candidates` serves the workspace reconciliation
   with `fresh_seconds` presence classification (aging visible; stale served
   as stale). **Identity-candidate routing into inventory review is
   implemented**: candidates publish into the governed review channel beside
   discovery candidates (awaiting_review, per observing connector, verbatim
   clocks) and the untouched adoption contracts keep enforcing the aging
   rule - stale bindings carry `unobserved` and can never import as positively
   observed. The candidate UI is implemented (the
reconciled-candidates section renders bindings with aging and preserved
ambiguity under strict validators).
2. **Grouped endpoint view — IMPLEMENTED (19 November 2026)**
   (`GET /snmp/endpoint-groups`, pure `endpoint.GroupBy`, and the grouped
   view UI with conservative-presence validators) — aggregate the reconciled
   candidates by identity (`ambiguity_group`) into endpoint groups behind
   `GET /snmp/endpoint-groups?fresh_seconds=N`: one item per physical
   identity carrying the union of its network addresses, every interface
   binding with per-binding presence and verbatim clocks, and the group's
   conservative presence (a group is recent only when its freshest binding
   is recent; stale groups stay stale and can never establish live
   presence). Presentation and routing contracts stay untouched; grouped
   rows remain candidates.
3. **Estate qualification** — nothing here approves vendor estate, device or
   production operation.
