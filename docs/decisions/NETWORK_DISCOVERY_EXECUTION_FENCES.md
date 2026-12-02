# SNMP execution budgets and observer attribution

ADR-059; 2 December 2026. Accepted for controlled development under NET-ANIE-001
Phase 2. This corrects the existing ADR-041/042 execution path; it does not select
a new transport, implement durable scheduling or qualify vendor devices.

The ANIE audit found that each MIB walk starts a fresh wall budget while the
workflow checks its run deadline only between agents. An eight-column LLDP run
can therefore exceed the approved total. The workflow also checks authority only
at run start/publication, and permits several agent addresses to publish under
one observer chassis without separate target-to-device bindings.

Use one collection context spanning every agent and selected MIB family. Each
walk/request inherits the remaining time. Cancellation interrupts an active
socket read; no later datagram starts after the context is canceled or expired.
Retain bounded failure/partial evidence; do not freshen clocks, extend a lease,
auto-retry a mutation, resume a scan or claim a complete result after timeout.

Add an internal, non-serialized current-authority callback before every outbound
SNMP datagram, including v3 engine discovery and retries. The workflow rechecks
current requester/approver/workspace/site/plan/config/source/profile/lease state
using existing short transactions; no network I/O occurs inside the transaction.
On failed/unavailable authority, stop further acquisition and return a fixed
public error without the internal error body. Publication retains its independent
commit-time authority fence. This is not atomic revocation of already-sent packets
or an already-in-flight UDP response; those remain bounded and cannot authorize
publication after revocation.

Until authoritative per-target observer identity is implemented, new LLDP plans
must contain exactly one target. Legacy multi-target LLDP plans remain readable
with immutable original configuration/history, but new runs fail explicitly
before creating a run or opening an agent. Endpoint-only ARP/FDB plans preserve
their existing four-target capability and agent-namespaced retained evidence.
This deliberately prevents unsupported attribution, rather than assigning several
devices one chassis. The complete ANIE foundation must later support many
devices through explicit approved target/device bindings and durable workers;
this guard does not satisfy that requirement or reduce the final scope.

No migration, data rewrite, dependency, new endpoint or background process is
needed. Extend existing SNMP OpenAPI descriptions to match required explicit
ports, one-observer LLDP and a run-wide budget. Existing signatures, successful
single-observer runs, historical reads, credential references, retained receipts
and endpoint-only multi-agent behavior remain compatible. A source rollback
must not be used to authorize unsafe attribution or bypass approval/revocation.

Verification must reproduce pre-fix excessive requests/time across columns,
continued polling after revocation and multi-target neighbor admission. Then
verify real loopback v2/v3 callbacks, retry/discovery coverage, canceled reads,
whole-run deadlines, no post-denial datagrams, historical-plan reads and
endpoint-only compatibility under focused tests/race checks. Installed SQL,
worker recovery, hostile vendor/security behavior and production qualification
remain separate open gates.
