# Topology observations and central correlation

Stage2, 2 December2026. The existing NOC topology service is authoritative.

Reuse `backend/internal/topology`, `platform/topology_*.go`, native-capture and
SNMP/LLDP implementations and their source contracts in
`docs/TOPOLOGY_NEIGHBORS_API.md` and `docs/TOPOLOGY_NATIVE_CAPTURE.md` in the parent.
Do not build a second topology database or replace the existing graph/history.
Extract narrowly shared protocol libraries only with an ADR and both consumers'
test coverage; internal import boundaries prohibit direct cross-module reuse.

Existing neighbor ingress is POST `/api/v1/ingest/{connector}/neighbors` with
connector authentication and a current independently approved topology profile.
It accepts a strict six-key schema1 batch: `schema_version`, `batch_id`,
`profile_hash`, `observed_at`, `complete`, `observations`, at most256KiB. The
server resolves current profile/site/observer/source authority before exact
receipt replay and stores immutable raw normalized payload/hash/provenance.

Each observation identifies source row, LLDP/CDP protocol and typed local/remote
chassis/port; optional TTL and reported age preserve stale/withdrawal evidence.
The source row is observer scoped, stable for the typed relationship and not
an assumed device UUID. Preserve packet originals privately under bounded
retention where capture requires them. Passive capture batches are incomplete;
a silent capture does not establish no neighbors. SNMP walk completion must be
reported explicitly. ARP/FDB and VLAN relations are separate future adapters,
not synonymous with a physical cable.

Central correlation/reconciliation owns source/destination device resolution,
interface mapping, duplicate identity conflicts, confidence, discovered versus
inferred classification, physical versus logical relation, first/last verified,
changes, expiry and stale relationships. An unresolved destination remains
unresolved. Never infer cables from subnet membership or create a host-to-switch
link without specific evidence. Use existing graph generations/history and
authorization; an exact old receipt is not proof the observed link is current.

Tests must cover typed-identity ambiguity, reciprocal/one-sided reports, LLDP/
CDP equivalence/conflict, TTL0, staleness, incomplete walks, payload replay,
revocation during retry, authorization and relation provenance. Existing central
tests are reusable evidence only for their own revision/scope; full
agent-acquisition → persistent queue → authenticated receipt → central graph
must run with disposable local devices/stores before agent topology is tested.
