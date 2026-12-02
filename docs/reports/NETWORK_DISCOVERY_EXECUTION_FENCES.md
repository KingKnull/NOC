# ANIE Phase 2 — SNMP execution fences

Date: 2 December 2026. Task: NET-ANIE-001. Decision:
[ADR-059](../decisions/NETWORK_DISCOVERY_EXECUTION_FENCES.md).

Implementation: `IMPLEMENTED` for the three execution/attribution corrections
below. Verification: `PASSED` for the declared scoped component/loopback/race/
vet/build snapshot, with 20 installed SQL/recovery skip events retained.
Qualification: `UNQUALIFIED` for installed SQL, devices/estate and production.
Blocker: `NONE` for continued safe development. Full Phase 2 and ANIE remain
`IN_PROGRESS` / `PARTIAL` / `UNQUALIFIED`.

The [Phase 1 audit](NETWORK_ENGINE_AUDIT.md) and
[complete implementation plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md) retain
the entire user objective. This increment neither completes discovery foundation
nor replaces device identity, durable jobs, scheduling or later phases.

## Reproduced causes

The new regressions were run against the unchanged product implementation before
the correction. All three tests failed; exact evidence is retained in
[the execution record](evidence/anie-execution-20261202.json).

1. A one-second LLDP collection against a delayed loopback UDP agent issued
   eight requests and took **1.804336477 seconds**. `Client.Walk` reset the full
   budget for every column, while the collection checked its deadline only
   between agents.
2. Revoking the actual approved workflow plan on receipt of the first real UDP
   request still allowed **eight requests**. The existing final commit fence
   correctly suppressed publication, but execution checked authority only at
   start, not before the following requests.
3. LLDP-only and mixed LLDP/ARP proposals accepted two target agents under one
   observer profile (201). A seeded approved historical multi-target plan also
   reached collection and created a run. No per-target observer mapping existed
   to justify attributing several devices' observations to that one chassis.

An earlier shell precheck from the backend directory failed with exit127 because
`rg` was absent from that shell PATH; no tests ran in that invocation. The
corrected explicit toolchain/root command produced the genuine failures above.

## Changes and compatibility

- `collectSNMPLive` now passes one collection deadline through all agents,
  selected families, walks, requests, current-authority checks and retries.
  Child timeouts cannot extend that deadline. No lease or approval is extended.
- `snmp.Config.Authorize` is an internal non-serialized callback. `writePacket`
  invokes it before each datagram, including v3 engine discovery and transport/
  report retries, and checks the context again afterward. Failed authority
  returns the fixed `ErrAuthority`; internal authorization errors are not copied
  into public run diagnostics.
- The workflow callback reuses existing current requester/approver/workspace/
  site/immutable-plan/profile/source/run-lease checks in short `Store.With`
  transactions. Network I/O remains outside the transaction. Failed or
  unavailable authority cancels the collection before later agents can start.
  The separate commit-time authority fence remains unchanged.
- A canceled context interrupts an active UDP read through a deadline callback.
  The client waits for a started callback to finish before another request can
  set its own deadline; a late callback cannot poison a later operation.
- New LLDP proposals and new LLDP runs require exactly one target for the
  approved observer. Unsupported new or historical multi-target neighbor scopes
  return 400 `snmp_observer_binding_required` before run creation/collection.
  Historical plans/configuration/results stay readable and immutable; existing
  idempotent run replay still returns its retained result without network work.
  Endpoint-only ARP/FDB plans retain their existing multi-agent capability.
- The SNMP generator and generated OpenAPI were updated through the existing
  helper. Exactly three `SnmpConfig` description locations changed: total
  budget, target semantics and the overall description. The documentation also
  corrects the earlier inaccurate claim that an omitted port defaults to161;
  the existing validator already requires an explicit IP:port.

Already-sent datagrams cannot be recalled. A revocation racing a completed
current-authority check may leave that bounded in-flight request; neither it nor
its response grants permission to publish after revocation. This is not an atomic
transaction spanning PostgreSQL and a network device.

There is no migration, dependency, new endpoint, new service, equipment write,
credential change, installed-service restart or production deployment. The
existing custom read-only transport is retained for this correction; the
transport-extension decision remains open in the full foundation plan.

## Executed checks

Go 1.26.10 linux/amd64; private repository Go scratch directory. Test events
include nested subtests, not a count of independent top-level scenarios.

| Command from `backend/` | Actual result |
| --- | --- |
| `go test ./internal/platform -run '^TestSNMP(CollectionSharesDeadline\|RequestsRecheck\|MultiTarget)' -count=1 -json` before correction | Exit1; all three regressions fail as described above. |
| Same focused command after correction | Exit0; three pass events. |
| `go test -race ./internal/snmp ./internal/discovery ./internal/topology ./internal/endpoint -count=1 -json` | Exit0;51 pass events,0 skips/failures. |
| `go test -race ./internal/platform -run '^Test(SNMP\|Topology\|Discovery\|InterfaceEntity\|VlanEntity\|LinkGraph\|LinkClaim\|BuildLinkGraph)' -count=1 -json` | Exit0;36 pass events,20 named installed SQL/recovery skips,0 failures. |
| `go vet ./internal/snmp ./internal/platform` | Exit0. |
| `go build ./...` | Exit0 for the backend build snapshot. |

New transport checks use actual loopback UDP for denial before v2 requests and
v3 discovery, denial after v3 discovery, reauthorization before a transport
retry, authorization consuming the remaining deadline, and cancellation of an
active five-second-timeout request within the test's one-second cancellation
bound. The workflow checks use a controlled actual SNMP agent plus memory-backed
API authority: revoke after the first datagram, observe exactly one request and
zero admitted neighbor batches/links. Historical multi-target reads, rejection
before collector/run creation and endpoint-only multi-target proposals are
covered. Existing SNMP, discovery, graph/history and entity/claim regressions
remain covered by the declared race commands.

Test/helper goroutines are joined during the controlled mini-agent cleanup.
All recorded checked inputs were unchanged through verification. The evidence
contains hashes, command outcomes, initial failures, named skips and separately
reported later source drift, if any. This is not a complete compiled dependency
manifest or a cryptographic binary attestation.

## Limits and next action

No installed PostgreSQL/per-datagram authorization, vendor device, browser,
whole application test suite, polling capacity or production acceptance was
executed. Twenty opt-in SQL/recovery skips are **not** passes. Per-packet database
authorization adds bounded round trips and must be measured with real SQL before
capacity qualification; do not weaken the fence to obtain throughput.

The one-target neighbor guard prevents unsupported source attribution. It is
temporary protection, not the required complete multi-device identity model.
Scope/device/interface identity, credential workspace/site/target policy and
rotation, raw bridge-port versus ifIndex handling, per-family/partial discovery,
durable claim/restart/cancel/progress, recurring schedules, retention, routing,
Telegraf/main-graph integration, canonical connections, changes/dependencies and
active Svelte controls all remain in the authorized full objective.

Next executable work: inspect the pinned SNMP library/license/security surface
and existing v3 engine-discovery validation; decide the single read-only
transport extension, credential/target authority and stable asset/interface
identity contracts in the continuing foundation ADR work, then implement durable
discovery execution and system/interface acquisition. Do not mark Phase2 or
ANIE complete from these corrections.
