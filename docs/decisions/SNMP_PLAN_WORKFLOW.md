# Approved SNMP plan/approve/run workflow with protected credential transport

ADR-042; 17 November 2026. Accepted for development in the authorized roadmap.
NET-SNMP-002 implements the governed orchestration layer over the ADR-041
read-only engine. ARP/FDB/interface/cable/circuit/VLAN/dependency discovery,
estate and production qualification remain queued.

The ADR-041 engine can acquire bounded LLDP neighbor evidence, but the earlier
workflow layer that mediated approval, credential transport and governed row
publication was lost before qualification. Rebuild it with governance as the
primary property: an operator cannot collect remote neighbor evidence without
independent approval, and secret material never moves through the API, the
store, audit/changes history, or any response at any point.

Credential transport is operator-provisioned `NOC_SNMP_CREDENTIALS` (or
`NOC_SNMP_CREDENTIALS_FILE`) profiles: a strict JSON envelope mapping public
`credential_ref` names to v2c community strings or v3 authPriv credentials,
loaded at process start, validated to exact key sets, held only in memory and
zeroized after use. API requests carry only the `credential_ref` and its public
kind (`v2c` or `v3-authPriv`); the workflow resolves the secret at collection
time and never persists or echoes it. Maximum 16 provisioned references.

Plans mirror the approved discovery-plan discipline: immutable finite targets
(literal IP:port endpoints, 1–4), destination connector and approved topology
profile hash, budgets, and a stated reason and validity; a different current
lead/admin approves with an explicit review reason; approval sets a bounded
expiry (1–1440 minutes); revocation is permanent and blocks new runs. State
transitions, plan/run versioning, idempotent run receipts, and capacity limits
(50 plans, 100 runs per plan) are enforced by database fences and triggers.

A run re-verifies authority, profile hash and binding at start and again before
publication; mid-run revocation produces `authorization_changed` with zero rows
published and no admission. Collected neighbor rows are admitted only as an
ordinary `topology.Batch` through the existing governed ingestion pipeline:
strict contract validation, credential-state and profile-hash/binding
verification, idempotent receipt retention, provenance metadata (plan/run
identifiers, per-row source identifiers), and topology generation publication.
No links, health, absence, or coverage are inferred; only LLDP neighbor
identity is published. Explicit truncation (`max_rows`) and per-agent partial
failure are preserved in immutable run evidence.

Non-qualification is preserved: this workflow does not qualify the estate,
discover ARP/FDB/interface/cable/circuit/VLAN/dependency facts, rotate or
manage credentials, or certify production use.
