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
