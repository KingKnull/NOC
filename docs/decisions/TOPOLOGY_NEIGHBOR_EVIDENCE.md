# ADR-036 supporting decision — reported-neighbor topology

Accepted for user-authorized development on17 November2026; implementation and
qualification are recorded independently. [Plan](../plans/TOPOLOGY-NEIGHBORS.md).

The current device-census ingestion marks omitted devices absent. Interface and
neighbor observations have different identity/aging/omission semantics; adding
them to that envelope would corrupt inventory authority. The existing approved
asset and connector identities remain authoritative.

Retain separately admitted bounded LLDP/CDP neighbor batches and exact receipts,
versioned link projections and immutable bounded graph generations in existing
PostgreSQL as ordinary public UUID tables. Use composite FKs, forced RLS, ordinal/
original-body provenance validation, least privilege and quarantine fences.
Reuse existing workspace transaction/audit/change boundaries and topology-specific
UI cursors. Explicit quotas bound append-only growth; future retention/deletion
requires the existing hold/ledger contract rather than unsupported cleanup.

Govern immutable observer profiles through independent current-authority approval.
Typed chassis aliases resolve only through current approved bindings. Ambiguity,
protocol age and incomplete observations remain explicit. Report neighbor
adjacency separately from physical cables, interface inventory or operational
health. Both endpoints require current site/workspace authority; hidden mapped
and unresolved endpoints use equivalent opaque stubs. Fixed-time generation
pagination reauthorizes every request and detects profile/query/revision drift.

Native SVG plus an equivalent keyboard list/detail view extends existing React
components/tokens without a new graph library. No new service, database, broker,
identity or AI capability. Native SNMP/ARP/FDB acquisition and complete automatic
topology remain open until their own real implementation/qualification.

Migration031 must preserve exact schema/recovery admission and include additive
upgrade/replay, restricted-role isolation and original-row recovery evidence.
Production execution requires explicit approval and a verified backup; this
development decision grants none. Code rollback retains all new originals/history
without automatic schema downgrade. Older signed schema030 recovery uses its
matching release before a separately reviewed upgrade; historical evidence is
never rewritten. Alternatives rejected: overloading inventory censuses, guessing
links from addresses, an overlapping graph store, and an unintegrated canvas.
