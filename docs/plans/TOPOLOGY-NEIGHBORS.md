# Retained neighbor evidence and operational topology

17 November 2026. User-authorized roadmap continuation following the dashboard
status inquiry. Principal owner: AETHER-PRINCIPAL-001; explicitly delegated
backend, database and frontend implementation. Follow ADR-036, existing stable
NET-003/NET-004/NET-005/NET-008 requirements, the engineering charter and current
source. This first vertical slice implements reported LLDP/CDP neighbor evidence;
native acquisition, ARP/FDB, physical cable/circuit inventory and full automatic
topology qualification remain separate open requirements.

## Accepted implementation boundary

Keep strict device-census imports unchanged. Reuse approved assets, connectors,
bearer credentials, workspace transactions/audit/change cursors and the React
console. No new broker, identity, store, graph library or discovery inference.

Add an independently approved, immutable connector topology profile: one existing
observer asset and site, exact typed local chassis aliases (at most eight),
allowed LLDP/CDP protocols, freshness budgets and profile identity/version/hash.
Resolve remote assets only through current approved observer identity bindings.
Duplicate identity claims remain ambiguous. Names, IP proximity, source_id and
LLDP port numbers do not establish device or interface identity. Implement real
proposal/approval/revocation with current server authority and retained history;
reuse suitable existing governance primitives after source inspection.

Admit bounded schema1 neighbor batches through current connector credentials:
immutable batch UUID, exact profile hash, observed/received clocks, at most100
rows/256KiB and unique source row identities. Retain original typed chassis/port
identifiers and optional observed TTL/age; absent values remain absent. Exact
retries return the original receipt; changed bytes conflict. Approval/profile/
credential changes must fence in-flight commits. Invalid, foreign, duplicate,
oversized, stale/future and quota-exhausted submissions never return false success.

Persist three ordinary public PostgreSQL domains: immutable admitted batches and
receipts; versioned reported-neighbor links; immutable bounded graph generations.
Composite workspace/source/asset FKs, forced RLS, provenance/ordinal constraints,
indexes, least-privilege grants, quarantine write fences and exact retry identities
are mandatory. Validate projected item identities against retained original batch
items; JSON ordinals alone are not referential integrity. Reuse topology-specific
ui_changes cursors for generations; unrelated alert changes must not retire pages.
Initial history is append-only with explicit bounded quotas and capacity failure;
do not invent topology hold/deletion/retention behavior outside existing contracts.

Reconcile exact one-sided, reciprocal, conflicting and unresolved observations.
Keep relationship, freshness and observation completeness independent; expired
evidence does not prove link/device failure. Preserve cycles and ambiguity. Changed
or revoked source authority leaves retained history and cannot remain current
graph authority. Generation/as_of paging must bind query, current actor/workspace/
role/sites and source/profile authority. Both mapped endpoints require current
read/site permission. Hidden mapped and unresolved remote endpoints expose the
same observation-derived opaque stub, with no hidden UUID/name/site/open action.

Build a real Infrastructure→Topology view with native SVG and equivalent
keyboard list/detail navigation, actual site/relation/freshness queries, refresh,
revision-bound pagination and current-generation error/loading/empty states.
Use existing React/tokens/icons/typography and asset-open navigation. Controls
must affect actual API queries and persistence; no fabricated nodes or statistics.
Implement profile governance and batch inspection surfaces needed to operate the
slice. The view describes reported neighbor evidence, not certified cables/health.

## Ownership and verification

- Database agent: migration031, runtime grants, exact schema-ledger/recovery bridges,
  database constraints/RLS/provenance/quarantine tests and actual upgrade/replay/
  persistence/isolation/original-row recovery evidence. Coordinate shared files.
- Backend agent: deterministic topology model/reconciliation, governed profiles,
  ingest/graph API, storage integration and minimum server/model/Store wiring;
  request/response contracts and unit/API/real-pgx failure/concurrency tests.
- Frontend agent: new topology/profile/detail modules and styles, API types,
  minimum App navigation wiring, component/route/browser accessibility/current-
  authority/paging/error tests. Preserve concurrent App/CSS edits.
- Principal: ADR/plan/task/evidence integration, cross-subsystem review, final
  combined verification and roadmap reconciliation. Coordinate migration before
  current-schema evidence; earlier schema030 captures remain immutable.

Acceptance includes actual persistence/exact retry/changed-payload refusal,
revoked profiles/credentials/current sites, contradictory typed identities,
one-sided/reciprocal/conflicting/unresolved/stale evidence, FK/ordinal corruption,
transaction rollback and concurrent duplicate admission, page drift/expiry/query
tampering, opaque hidden endpoints, browser keyboard/list/detail/filter/refresh/
governance flows and failure notifications. Execute full current check/test/build.
Fixtures do not qualify native SNMP/device estates, production load or full NET-008.

## Compatibility and recovery

Migration031 is additive development, never an authorized production operation.
Back up the current database and preserve exact release/migration/keys before an
approved deployment. No automatic SQL downgrade or destructive rollback: revert
consumers while retaining topology originals/history and a supported matching
release. Restore older schema030 signed archives in matching-release isolation,
then independently review any upgrade/new proofs; do not weaken exact admission
or relabel historical evidence. New tables must remain identical across physical
quarantine/current-authority reconciliation except explicitly designed controls.
Run disposable migration, role/RLS and current-schema recovery checks. No normal
history deletion or operational configuration/device change is authorized here.
