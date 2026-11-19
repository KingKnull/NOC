# Bounded ARP/FDB endpoint observation acquisition

ADR-043; 17 November 2026. Accepted for development in the authorized roadmap.
NET-SNMP-003 implements the acquisition slice of NET-003 (ARP and MAC
discovery) over the ADR-041 engine and ADR-042 workflow. Endpoint
reconciliation with asset/neighbor identity, interface/cable/circuit/VLAN/
dependency discovery, and estate/production qualification remain queued.

The neighbor contract governs adjacency facts (observer chassis/port to
remote chassis/port) and admits only LLDP/CDP shaped rows. ARP caches and
bridge forwarding databases describe endpoint bindings instead: an address
pair (network address and/or MAC) observed behind a local interface. Forcing
them into neighbor rows would invent remote-port identity that does not
exist. Acquire them as their own fact family.

The existing read-only SNMP engine gains strictly bounded decoder support for
the standard address-resolution tables: `ipNetToMediaNetAddress`/
`ipNetToMediaPhysAddress` (ARP cache: ifIndex plus network address index to
physical address), `dot1dTpFdbAddress`/`dot1dTpFdbPort` (bridge FDB: MAC
index to local bridge port), and `ifName` (interface binding). All retrieval
stays GET/GETNEXT/GETBULK only under the allowlist and the same finite row,
byte, time and retry budgets. Raw values that cannot be represented as
validated MAC or network identities are reported unmapped and never coerced.
Entry type/status columns are not interpreted at acquisition: the rows are
what the device table held at collection time.

Approved plans select an explicit immutable table set (`tables`: 1–3 unique
entries of `lldp`, `arp`, `fdb`); stored plans without the key retain their
existing single `lldp` behavior and hash. A run admits collected endpoint
rows into a governed retention store (`snmp_endpoint_observations`) beside
the ordinary topology batch used for LLDP neighbor rows: each row carries
plan/run/profile-hash provenance, the collection clock, the table source,
the source row identifier, the interface binding (the source table's index —
ARP ifIndex or FDB bridge port — plus the ifName resolved through ifName or
`dot1dBasePortIfIndex` only when the agent exposes it, never invented), and
the validated identity pair (network address
and/or MAC). Rows are never aggregated or merged: the same MAC behind
multiple interfaces remains multiple observations, preserving
multi-interface ambiguity exactly as observed. Retention is bounded (run
row budget plus a workspace cap) with no purge or delete operation, and
admission remains inside the same commit-time authority recheck: mid-run
revocation publishes nothing.

Evidence is served as immutable per-run endpoint lists with an optional
freshness filter (`fresh_seconds`). A row is evidence that the polled device
reported the binding at `observed_at`; it is never live-presence evidence
for the endpoint. Consumers that join endpoint observations with neighbor,
asset or identity data must apply aging themselves: stale entries cannot
establish live presence, and absence of a row never establishes absence of
an endpoint. Identity-candidate routing into inventory review and the
reconciliation join itself are the queued NET-003 continuation, not claimed
here.

Non-qualification is preserved: no reconciliation or live-presence claims,
no inventory adoption, no ARP/FDB-based topology links, no interface
monitoring, and no estate or production certification.

## Reconciliation join semantics (decided 17 November 2026)

The NET-003 continuation join is a pure, deterministic reconciliation over
retained approved observations (`backend/internal/endpoint`, M1 implemented;
workflow routing remains queued):

1. Evidence rows carry the **reporting agent target** whose table namespace
   binds the source index (ifIndex namespaces are per device); the pair
   (agent, source row identifier) identifies one source row. The join keys
   candidates by binding identity (agent, physical address, source table
   index, resolved name) and never joins rows across agents. Rows that
   differ in any component never merge; their shared physical address places
   them in one **ambiguity group** across interfaces and across agents, so
   the same MAC behind several interfaces or devices stays several
   candidates exactly as observed.
2. Evidence clocks are carried verbatim per source row. The join never
   freshens a clock: a candidate's `ObservedAt` is the freshest joined
   evidence and `OldestEvidenceAt` stays visible alongside the per-row
   evidence list.
3. **Stale entries cannot establish live presence**: presence classifies
   `"recent"` only when the freshest joined evidence lies inside the
   caller's freshness window at the reference clock, and `"stale"` otherwise.
   No candidate ever claims `"live"`, and absence of candidates never
   establishes absence of endpoints.
4. Duplicate source rows fail closed with `ErrInvalidObservation`, as does
   any wrong-shaped observation; reconciliation never coerces invalid
   evidence.
5. Identity candidates are candidates only: `GET /snmp/endpoint-candidates`
   serves the reconciliation over the workspace's retained evidence with
   `fresh_seconds` classifying presence (default 86400; aging stays visible:
   stale candidates are served as stale, never hidden and never freshened).
   The routing slice is implemented: at run completion the reconciled
   candidates publish into the governed inventory review channel beside
   discovery candidates (`source_type` "Endpoint identity candidate",
   `awaiting_review`, one row per observing connector, shared ambiguity
   group preserved). Routing never adopts anything: the existing explicit
   operator contracts (import/ignore/reopen) are untouched, and the import
   gate keeps enforcing this decision — a binding whose freshest per-connector
   evidence is older than the 24-hour routing window carries
   `source_status` "unobserved" and can never import as positively observed.
   Evidence clocks ride along verbatim; republishing refreshes only
   `source_status`/`observed_at` and never operator dispositions.
