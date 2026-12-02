# Network discovery execution design

Stage2, 2 December2026. Native agent discovery is not implemented by this design.

The NOC already has approved discovery/SNMP plans and finite read-only acquisition
in `backend/internal/{discovery,snmp}` and `platform/{discovery,snmp*}.go`.
Telegraf already provides metric collection with `snmp`, `ping`, `net_response`,
`http_response`, `dns_query`, `x509_cert`, `vsphere` and container inputs. Reuse
them; do not create a second polling engine for operational metrics.

Agent-side discovery must execute a **current approved** immutable plan bound to
workspace/site/agent/source/targets/protocols/credential references and expiry.
No discovery by default. Restrict CIDRs/explicit addresses, total address budget,
concurrency, per-site and per-target rates, timeout, retries, wall budget,
response bytes, rows and retained result bytes; cancellation applies to every
socket/goroutine. Explicitly approved SNMPv2c is an exception; prefer v3 authPriv.
No writes, broadcast/multicast probes or inferred permission from reachability.

Current central SNMP limits:1–4 explicit host:port agents,1–32 allowlisted OIDs,
100–5000ms timeout,0–1 retries,1–60s wall budget,1–256 rows and512–65535 bytes.
Those bounds must not disappear when extracting a shared execution package.
Scope/rate/schedule support beyond them is new work, not evidence of current
implementation. Central `internal` package import restrictions need a reviewed
shared-library extraction with both consumers tested, rather than copying BER,
USM, LLDP or central authorization code into another module.

Collect interface/vlan/system/vendor/router/switch/firewall information only
where exposed with declared MIB/model support. LLDP/CDP, ARP and MAC/FDB each
have distinct evidence semantics. Report source, observation time, stable typed
identity signals, completion/truncation/errors, first/last seen and duplicates;
an address alone never uniquely identifies a device. Inventory proposals go to
existing review/reconciliation, not automatic central asset creation.

Each scheduled run requires a bounded durable identity and current authority;
backoff/jitter must not extend an expired plan. Revocation stops new acquisition
and replay admission remains separately authorized. Preserve partial results
as partial without asserting absence from an incomplete walk. Test with local
mock v2c/v3 devices, response limits, timeouts, cancellations, overlapping IDs,
duplicate responses and malformed packets; never scan a production subnet from
automated tests. Verify actual approved-plan → acquisition → retained result →
inventory review → metric/topology binding before marking discovery complete.
