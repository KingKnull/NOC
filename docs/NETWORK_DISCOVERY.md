# Approved address discovery

This native Go slice performs finite, independently approved central address
probes and feeds the existing inventory review workflow. It uses actual TCP
connections, optional IPv4 ICMP echoes and optional reverse DNS. It does not
identify device hardware, establish health, infer absence or qualify monitoring
coverage. NET-001 remains partial. Separate governed SNMP/neighbor/ARP-FDB and
source-history implementations exist; their current limits and the remaining
ANIE work are described in the [network-engine audit](reports/NETWORK_ENGINE_AUDIT.md).
Complete device/interface/vendor discovery and installed estate acceptance
remain outstanding.

Existing assets are adopted through inventory review; discovery does not
silently create or reconfigure assets. The active console is Svelte5/TypeScript;
its collector/candidate views do not currently expose the older discovery/SNMP
plan forms. The approved workflow below is implemented through the API. Active
Svelte controls remain in the [ANIE plan](plans/NETWORK-INTELLIGENCE-ENGINE.md).

For the separate existing SNMP path, the [2 December execution correction](reports/NETWORK_DISCOVERY_EXECUTION_FENCES.md)
documents one run-wide budget, per-datagram authority checks and the current
single-observer LLDP constraint. These do not change address-probe semantics.
The [current SNMP configuration guide](operations/SNMP_CONFIGURATION.md) and
[bounded gosnmp transport report](reports/ANIE_SNMP_TRANSPORT.md) describe the
subsequent runtime/security increment. The [scoped credential follow-up](reports/ANIE_SNMP_CREDENTIALS.md)
adds exact grants, safe private provisioning, access audit and revision/restart
fences; persistent rotation governance and the full discovery foundation remain open.


## Immutable approved scope

An engineer/admin proposes a named workspace/site plan with a reason and
versioned configuration. A different lead/admin approves that exact plan for
1–1440 minutes. Approval creates a dedicated `native_discovery` connector with
the same site and immutable configuration hash. A plan cannot be edited to scan
different destinations. Propose a new plan for scope changes.

| Configuration | Enforced bounds |
| --- | --- |
| `schema_version` | Exactly `1` |
| `targets` | 1–4 literal IPv4/IPv6 addresses or canonical CIDRs; each range and their union contain at most 64 addresses before exclusions |
| `exclusions` | Up to 16 literal addresses/canonical CIDRs, removed before scheduling; at least one target must remain |
| `ports` | Up to 8 unique nonzero TCP ports; at least one TCP port or ICMP is required |
| `icmp`, `reverse_dns` | Explicit boolean opt-ins |
| `timeout_ms` | 100–1000 per probe/DNS lookup |
| `concurrency` | 1–8 address workers |
| `budget_seconds` | 1–30 seconds for the whole network run |
| `probes_per_second` | 1–64 shared outbound probe/DNS starts per second; idle time does not accumulate a burst |

Destinations cannot be hostnames, IPv4-mapped IPv6, zone-bearing addresses,
unspecified, multicast, link-local addresses or `255.255.255.255`. The service
returns the exact sorted `resolved_targets` after exclusions; target hostnames
are never resolved into destinations. Reverse DNS uses the deployment's system
resolver only when requested. An observed name is untrusted enrichment and is
not a device identity or permission.

Probes originate from the API host. IPv4 ICMP requires the host's raw-socket
privilege; an unavailable socket reports `capability_unavailable`. IPv6 ICMP
currently reports that capability state explicitly. The TCP implementation
connects and closes; it does not run scripts, obtain credentials or execute
remote commands. Do not grant general administrative privilege to make ICMP
appear operational.

## API and authorization

All paths are under `/api/v1/workspaces/{ws}/discovery` and use the existing
authenticated workspace/site/audience authorization and CSRF middleware.

| Method/path | Behavior |
| --- | --- |
| `GET /plans` | Current-authority visible plans |
| `POST /plans` | Bounded proposal; required reason and `Idempotency-Key` |
| `GET /plans/{id}` | Current plan plus visible retained runs |
| `POST /plans/{id}/approve` | Separate approver, required reason and exact `If-Match` version |
| `POST /plans/{id}/revoke` | Current approver authority, reason and exact version; irrevocably revokes this plan |
| `POST /plans/{id}/runs` | Current engineer authority, reason, exact version and `Idempotency-Key`; performs synchronous bounded network work |
| `GET /runs/{id}` | Retained evidence with current read authority; expired running leases are marked `interrupted_unverified` |

Every probe/DNS start checks current requester and approver authority, site,
approval expiry, connector scope, immutable configuration, plan version and
run lease. The run requester need not be the original proposer but must have
current engineer authority. Self approval is rejected. The entire workspace
admits one active bounded network run; retained runs carry a 40-second lease.
Revocation or authority changes cancel further starts. In-flight probes remain
bounded by their existing cancellation/timeout; revocation is not a claim that
no packet was already sent.

A repeated run key/body returns the original retained run without new network
work, even if the original plan version has advanced. A changed body with the
same key conflicts. Current read/site authority is still required. The service
retains results under a separate five-second commit context after request
cancellation; it never resumes the network scan. If final persistence fails,
the outcome remains uncertain and must be inspected through retained state.
Server termination can leave a running record; an expired lease is not
fabricated completion evidence.

## Observations, inventory and evidence

Each row records the literal address, actual first probe start clock, bounded
names/DNS outcome, individual protocol/port outcomes and measured elapsed time.
Only `connected` or `echo_reply` is a positive reachability observation. Refused,
timeout, unreachable, cancelled, error and capability-unavailable states remain
explicit. Even a refusal can demonstrate a response without establishing a
service connection; it is not treated as an adoptable positive observation.

Only completed, still-authorized runs publish inventory. `discovery:ip:{address}`
is a provisional source identity, not hardware identity. Positive candidates
receive their actual first probe clock and retain a snapshot/batch plus the
exact run result. Snapshot completion time is separate from each row's probe
clock. The existing operator review/adoption flow is required to create an
asset. IP reuse and address reassignment require operator assessment.

Previous candidates are carried through an incomplete census. A later refusal
or silence marks a prior candidate `source_status=unobserved` while preserving
its original observation clock, snapshot and adopted asset relationship. It
does not mark an asset absent or change configured asset health. Snapshots and
publication audits distinguish `positive_observations`, `carried_observations`
and `census_complete=false`. `expected_count`/`source_records` count positive
observations only; carried candidates are not new observations. This semantics
does not change the generic complete-inventory protocol.

Plans/runs live in PostgreSQL migration025 with composite workspace/member/
connector foreign keys and forced workspace RLS. Runtime writes are subject to
normal-installation, active-workspace, immutable scope/provenance and retained
completed-evidence fences. DELETE is denied. Admission budgets are 50 plans per
workspace and 100 retained runs per plan; this slice has no purge/archive
operation. Capacity exhaustion is explicit and requires an approved retention
design rather than deleting evidence. Follow the common [schema/recovery
contract](RECOVERY_SCHEMA_COMPATIBILITY.md) for installation/upgrades; writing a
migration does not authorize production application or destructive rollback.

Proposals, approvals, revocations, run starts/completions and inventory
publication use the existing transactional audit/change/mutation boundary.
Recorded approval and successful probes are separate from recovery and
production qualification.

## Verification

The [discovery verification report](reports/NETWORK-DISCOVERY-VERIFICATION.md)
records exact executed outcomes, source hashes and limitations. Component tests
use explicit localhost listeners; none scan live customer networks.

From `backend/`, run the documented Go toolchain:

```sh
go test ./internal/discovery ./internal/platform -run '^TestDiscovery|^TestExact|^TestExclusions|^TestCancellation|^TestICMP|^TestNative' -count=1
go test -race ./internal/discovery ./internal/platform -run '^TestDiscovery|^TestExact|^TestExclusions|^TestCancellation|^TestICMP|^TestNative' -count=1
```

The installed test requires a PostgreSQL 17 administrator URI on an explicit
literal loopback host/port with database `noc_acceptance_lab`. It creates and
removes only uniquely named disposable databases/runtime roles, applies all
current migrations, verifies a non-owner/non-superuser/no-bypass-RLS runtime,
and uses ephemeral verified HTTPS and separate test SQL identities. Supply
credentials privately through the process environment. Explicitly opt in:

```sh
NOC_TEST_DISCOVERY=disposable-lab go test ./internal/platform -run '^TestDiscoveryInstalled' -count=1 -v
```

Set `NOC_TEST_ADMIN_URL` and private PostgreSQL authentication before this
command. A missing opt-in skips the test and is not installed verification.
This test does not certify OIDC/real identity-provider behavior, production
network permissions, SNMP/topology, HA or supported-estate acceptance.

For the active Svelte console, run the current type/runes check from the
repository root:

```sh
npm --prefix frontend run check
```

The archived React discovery/approval component and former SSR/browser checks
do not qualify the active console. Dedicated Svelte discovery/SNMP controls and
their API-backed browser acceptance remain open in the ANIE plan. Do not claim
that the current collector/candidate tables implement those forms. The
[ANIE audit](reports/NETWORK_ENGINE_AUDIT.md) retains the actual frontend check
failure, concurrent correction and changed-source follow-up result.

`scripts/discovery_openapi.py` supplies address-discovery schemas/routes to the
existing OpenAPI generator; separate topology and SNMP modules extend that same
contract. For the current remote SNMP execution regressions, actual commands and
limits, see the [execution report](reports/NETWORK_DISCOVERY_EXECUTION_FENCES.md).
