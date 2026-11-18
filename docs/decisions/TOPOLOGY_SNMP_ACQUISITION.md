# Bounded read-only SNMP/MIB acquisition

ADR-041; 17 November 2026. Accepted for development in the authorized roadmap.
NET-SNMP-001 implements a bounded NET-004 remote neighbor-evidence slice.
ARP/FDB/interface/cable/circuit/VLAN/dependency discovery, protected
target/credential transport, estate and production qualification remain open.

Native Linux LLDP/CDP capture acquires neighbor evidence only from the local
observer host. Remote device neighbors require polling approved targets, but an
SNMP stack that can transmit SET operations is a write capability this product
must not hold. Introduce an SNMP engine that is read-only by construction: the
codec can encode only GET, GETNEXT and GETBULK requests; SET/INFORM/TRAP
transmission types are unconstructible, and any response carrying a write PDU
fails closed. MIB retrieval is restricted to an explicit OID allowlist with
finite rows, bytes, time and retry budgets, mirroring the finite approved
discovery-probe discipline.

Support SNMPv2c and SNMPv3 authPriv (SHA-1 authentication, AES-128-CFB privacy)
matching the existing approved Telegraf SNMP template posture. SNMPv3 engine
discovery, time synchronization and report handling are bounded and read-only;
localized keys and passphrases are held only in memory and zeroized after use.
Community strings and USM credentials in this slice are configured locally by
approved operators; protected target/credential transport and storage are a
separate queued item and are not claimed here.

Decode only bounded LLDP-MIB remote-neighbor identity rows
(lldpRemTable chassis/port identifiers and system name/description) and local
port identity (lldpLocPortId), producing neighbor observations in the existing
neighbor evidence contract shape: protocol, chassis/port identities and
freshness, with explicit unknown states. Never infer physical links, removals or
device health from absent, truncated or failed responses. SNMP acquisition
produces source observations only; reconciliation with native capture rows stays
in the existing governed neighbor pipeline and no automatic topology claim is
made.

Verification requires actual loopback UDP integration against a scripted
read-only test agent serving canned LLDP-MIB responses for both v2c and v3
authPriv, codec bounds tests, key-localization/authentication/privacy
correctness checks, and explicit refusal tests for SET request construction,
write PDU responses, oversized varbind lists and budget exhaustion. No vendor
estate, production or device qualification is claimed.
