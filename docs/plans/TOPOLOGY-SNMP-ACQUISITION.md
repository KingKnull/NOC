# Bounded read-only SNMP/MIB acquisition

Plan for NET-SNMP-001 under [ADR-041](../decisions/TOPOLOGY_SNMP_ACQUISITION.md).
Bounded NET-004 remote neighbor-evidence slice. Queued and explicitly not
claimed: protected target/credential transport and storage, API/UI plan
approve/run workflow integration, ARP/FDB/interface/cable/circuit/VLAN/dependency
discovery, estate/production qualification, traps/informs.

## Existing substrate

`backend/internal/discovery` is the finite approved probe discipline (bounded
targets, ports, budget, explicit approval workflow in
`backend/internal/platform/discovery.go`). `backend/internal/topology` and the
neighbor evidence contract carry protocol/chassis/port identities and freshness.
The approved Telegraf `snmp_v3` template fixes the expected posture: SNMPv3
authPriv with SHA-1/AES. No native SNMP codec exists.

## Implementation

1. `backend/internal/snmp/ber.go` — minimal strict BER codec. Bounded depth,
   bounded element sizes, minimal-length enforcement, indefinite lengths
   rejected. Integer/OctetString/Null/OID/Sequence plus the SNMP application
   types needed for varbinds (Counter32/64, Gauge32, TimeTicks, Opaque).
2. `backend/internal/snmp/pdu.go` — varbind/PDU codec. The encoder constructs
   only GET, GETNEXT and GETBULK requests; a SET or other write PDU cannot be
   constructed through any exported API. The decoder accepts only RESPONSE and
   REPORT PDUs and fails closed otherwise.
3. `backend/internal/snmp/message.go` — SNMPv2c messages (version + community +
   PDU) and SNMPv3 messages (globalData, USM securityParameters, scopedPDU).
4. `backend/internal/snmp/usm.go` — SNMPv3 USM per RFC 3414/3416/4186: SHA-1 key
   localization, HMAC-SHA1-96 authentication, AES-128-CFB privacy, engine
   discovery and bounded time-synchronization report handling. Secrets live in
   byte buffers that are zeroized on close.
5. `backend/internal/snmp/client.go` — finite read-only client. Config bounds:
   1–4 agents, 1–32 allowlisted OIDs, 100–5000 ms timeout, at most 1 retry,
   64 KiB response cap, 256-row per-walk cap, 60-second wall budget. GET,
   GETNEXT and bounded GETBULK subtree walks over real UDP. Truncation,
   timeout and budget states are explicit; nothing is inferred from silence.
6. `backend/internal/snmp/lldp.go` — bounded LLDP-MIB decoding: lldpRemTable
   identity columns keyed by (timeMark, localPortNum, remIndex) and
   lldpLocPortId local port identity. Produces neighbor observation records in
   the existing contract shape (protocol, chassis/port identities, system
   name/description, freshness) with explicit unknown states.

## Verification

1. Codec unit tests: BER round-trips and strict bounds (oversize, deep nesting,
   non-minimal lengths, indefinite lengths), PDU round-trips, write-PDU refusal
   (construction and receipt), varbind limits.
2. USM unit tests: key localization vectors, HMAC-SHA1-96 truncation,
   AES-128-CFB encrypt/decrypt round-trip with the RFC IV construction,
   tampered authentication rejection, replayed/out-of-window engine-time
   rejection.
3. Actual loopback UDP integration: a scripted read-only test agent serving
   canned LLDP-MIB responses; v2c and v3 authPriv acquisitions over real
   sockets; bounded-walk termination and truncation states; zeroize-close.
4. Run `go test ./internal/snmp -count=3`, `-race`, gofmt/vet, then the full
   backend suite for regressions.

## Status

17 November 2026 — PARTIAL PASS, actual and reproducible. Implementation is
complete for the bounded engine slice. Verification in this restricted
environment: `go test ./internal/snmp -count=1` passes all 20 tests, `-count=3`
passes, and `-race` passes; the suite includes actual loopback UDP integration
against a scripted read-only agent serving canned LLDP-MIB identity rows over
both SNMPv2c and SNMPv3 authPriv (engine discovery, sealed requests, bounded
GETBULK walks, allowlist refusal, wrong-passphrase refusal, row truncation and
budget states), strict codec bounds (minimal integers/OIDs, non-minimal
lengths, indefinite lengths, oversize elements), write-PDU refusal at both
construction and receipt, USM key localization/authenticity/privacy round-trips
with tamper rejection and secret zeroization. Backend gofmt/vet/build pass and
the focused Topology/History regression suite passes against the restricted
PostgreSQL 17.9 lab. Full backend race-suite reconciliation and independent
estate/production acceptance remain open; protected target/credential
transport, API/UI workflow integration and ARP/FDB/interface/cable/circuit/
VLAN/dependency discovery remain queued and unclaimed.
