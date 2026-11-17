# Read-only native neighbor capture

ADR-038; 17 November 2026. Accepted for development within the user-authorized
roadmap. Owners: principal engineer with explicitly requested capture, delivery
and frontend agents. NET-004 remains a bounded capability, not a qualified estate.

The current topology API admits exact independently governed normalized LLDP/CDP
observations, but does not acquire packets. Existing TCP/ICMP discovery has a
different scan/census contract. Telegraf metrics and Sentinel's sample outbox do
not carry the neighbor batch/receipt contract. Preserve those collectors and
their semantics. Implement reusable Go capture and delivery packages, exposed
through one finite `noc-neighbor-capture` tool; no new service, database, broker,
remote execution gateway or dependency.

Capture is Linux receive-only AF_PACKET on one explicit deployment-authorized
Ethernet interface, with only selected LLDP/CDP multicast memberships, no
promiscuous mode, transmission, shell, automatic scanning or configuration push.
Keep CAP_NET_RAW out of the API and ordinary enrolled collectors. The local
observer chassis and port are explicit protected deployment bindings to the
approved profile; never infer them from a frame source, ifIndex or name proximity.
Only currently supported strict Ethernet/VLAN/LLDP/CDP forms normalize; malformed
or unsupported forms remain explicit statistics, not guessed identities.

Every collection has finite time/frame/byte bounds. Passive coverage always has
`complete:false`; silence cannot prove absence. Retain protocol TTL, including
withdrawal TTL zero. Batch time is collection end; age is the conservatively
rounded elapsed local hold time since actual receipt, not a remote-cache clock.
Source row IDs bind the approved explicit observer asset plus the exact typed
protocol/local/remote chassis/port tuple,
independently of TTL and optional TLVs. Keep the latest received frame per typed
row, including exact repeated advertisements and zero-TTL withdrawals, with
explicit duplicate/collapsed counters. This prevents packet variations from
creating duplicate current projected neighbors. Only the selected admitted frame
is its original; discarded input is not acknowledged. Packet hashes bind retained
bytes, not independent device authenticity.

Reuse the existing HTTPS connector bearer API and its current profile, credential,
observer, workspace/site, quarantine, quota and transaction fences. Protected
configuration pins profile definition/ID/version/hash and exact origin/trust;
definition hashes use the existing recursively sorted map representation.
The local configuration is an operator assertion, not current server approval.
No redirect, insecure TLS or alternate authentication fallback is permitted.

Reuse existing private-file and durable publication utilities for a bounded
exclusive local spool. Publish immutable exact batch wire bytes and raw frame
provenance before sending. Retain originals after an exact validated 202 receipt;
network failures, ambiguous responses, malformed receipts and revocation leave
pending bytes/identity unchanged. Archive receipts separately; acknowledge only
after their durable publication. Bound acknowledged originals and orphan staging
as well as pending entries; quota exhaustion is an error, never silent deletion.
No exactly-once delivery or unlimited/lossless capture claim.

Frontend uses existing source governance and original/batch/detail APIs to explain
coverage, freshness and exact row provenance. Local process invocation remains an
operator action; the console cannot start privileged host capture. No native-origin
trust is inferred from normalized source-row text.

Rollback stops the finite tool and preserves protected config, pending originals
and receipts; previous topology consumers/APIs remain compatible. No schema or
destructive migration is introduced. Host/storage/key-loss recovery of the local
spool needs a separately commissioned backup; signatures and server retention do
not prove it. Protocol spoofing and host administrator access remain threats.

Verification requires parser negatives, real namespace-isolated packet sockets,
durable restart/failure/security/receipt tests, actual existing API admission and
current revocation, plus current UI checks. Synthetic frames qualify transport
and normalization only; actual vendor/device topology, passive network loss,
SNMP polling, Windows/macOS and production deployment remain open.
