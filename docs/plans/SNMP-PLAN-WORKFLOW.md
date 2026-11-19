# Approved SNMP plan/approve/run workflow with protected credential transport

Plan for NET-SNMP-002 under [ADR-042](../decisions/SNMP_PLAN_WORKFLOW.md).
Governed orchestration over the ADR-041 read-only engine. Queued and
explicitly not claimed: ARP/FDB/interface/cable/circuit/VLAN/dependency
discovery, estate/production qualification, credential rotation or management,
traps/informs.

## Existing substrate

`backend/internal/snmp` is the read-only-by-construction engine (GET/GETNEXT/
GETBULK only, v2c + v3 authPriv, bounded budgets, LLDP-MIB neighbor identity
into `backend/internal/topology`'s neighbor contract).
`backend/internal/platform/topology_ingest.go` is the governed `topology.Batch`
admission pipeline (strict contract, credential-state and profile-hash/binding
verification, idempotent receipts, topology generation publication).
`backend/internal/platform/discovery.go` holds the approved plan/approve/run
discipline that this workflow mirrors.

## Implementation

- Schema 33 (`backend/db/migrations/033_snmp_workflow.sql`): `snmp_plans` and
  `snmp_runs` with state machines, approval-separation, immutability and
  revocation fences, workspace RLS, capacity limits (50 plans, 100 runs/plan),
  regenerated recovery bridge through 33; runtime grants update-only.
- Secret transport (`backend/internal/platform/snmp_workflow.go`):
  `NOC_SNMP_CREDENTIALS[_FILE]` strict JSON envelopes, ≤16 `credential_ref`
  profiles, exact key sets, memory-only working copies zeroized after use.
  Requests carry only `credential_ref` + public `credential_kind`.
- Workflow: propose (immutable targets/profile/budgets/reason/validity),
  independent approve (review reason + bounded expiry), revoke (permanent),
  run (idempotent receipts, retained lease), inspect (plan + retained runs).
- Publication: rows admitted only as ordinary `topology.Batch` through
  `admitTopologyBatch` with plan/run provenance metadata; mid-run revocation
  suppresses admission (`authorization_changed`, zero published); `max_rows`
  truncation is explicit; completed evidence is immutable.
- API/UI: 7 endpoints under `/snmp` (OpenAPI in `scripts/snmp_openapi.py`),
  `frontend/src/SnmpPanel.tsx` with secret-rejecting validators and evidence
  rendering.

## Verification

- `backend/internal/platform/snmp_workflow_test.go`: governance/secret-exclusion
  and publication (incl. store-wide secret-leak scan), mid-run revocation and
  truncation accounting, real UDP loopback engine/agent publication through the
  governed pipeline, secret provisioning bounds.
- `backend/internal/snmp` engine tests remain green (read-only refusal, v3
  authPriv, budgets, loopback).
- `frontend/tests/snmp-workflow.test.mjs`: plan/run evidence validators, secret
  rejection, approval-separation and bounds forging.
- OpenAPI regeneration diff is additive (snmp paths/schemas plus schema-33
  const/enum bumps only).

Non-qualification preserved: no production certification, estate qualification,
ARP/FDB/interface/cable/circuit/VLAN/dependency discovery, or coverage claims.
