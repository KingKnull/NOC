# ANIE repository audit

Date: 2 December 2026. Task: NET-ANIE-001. Phase 1 of the user-authorized
Network Intelligence Engine implementation. This phase changes documentation
only. It does not qualify the existing network features or complete ANIE.

Implementation: `IMPLEMENTED` for this repository investigation; ANIE overall
`IN_PROGRESS`. Verification: `PARTIAL` overall, with passing scoped Go baselines,
20 explicitly skipped installed checks. The initial pre-existing frontend failure
was independently corrected during the audit; a source-pinned follow-up passes.
Qualification: `NOT_APPLICABLE` for this report; ANIE product `UNQUALIFIED`.
Blocker: `NONE` for continued implementation. No network outside loopback was
probed; no installed service, device configuration, credential or schema changed.

## Evidence and scope

Both supplied specifications were read before repository investigation. Their
complete eight-phase scope remains active; this audit does not substitute a
scanner, library, protocol decoder or graph UI for the requested subsystem.

The initial revision was `2b4dc3f`; a concurrent commit advanced HEAD to
`dfc83e8` during inspection. The audited input hashes did not change across that
transition. Existing unrelated modifications were preserved. Source identities,
commands, actual outcomes, named skips and the frontend error are retained in
[the audit evidence](evidence/anie-audit-20261202.json). That record is a source
inspection/baseline record, not a complete compiled-input or installed attestation.

Read the [implementation plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md) with this
report. Root engineering instructions, the principal-engineer charter, project
index, relevant task history, source, consumers, migrations 001–047, runtime
grants, API contract and active Svelte files were inspected. No more-specific
`AGENTS.md` was found under the affected backend, frontend, docs, scripts or API
trees. Historical status text was checked against current source rather than
accepted as proof of integration.

## Existing implementation and reuse

| Area | Current implementation and boundary | Reuse |
| --- | --- | --- |
| Runtime/storage | Go backend; PostgreSQL/pgx workspace operational state; existing worker binary. `backend/go.mod` declares Go 1.26.0, README requests patched 1.26; active console is Svelte 5.39.5/TypeScript/Vite. | Existing deployment, transaction, API and console architecture; no new service or store. |
| Assets and review | `assets` has stable UUIDs and unique workspace/connector/source identity. `inventory.go` retains source snapshots, candidates, drift and reviewed adoption; bulk import exists. Address discovery uses provisional IP identities, not hardware identities. | Retain assets as authoritative inventory; enrich through evidence and review. Do not create a second device inventory. |
| Address discovery | `internal/discovery` supports literal IPv4/IPv6 and canonical CIDRs, exclusions, TCP, optional IPv4 ICMP/reverse DNS, bounded workers/rate/cancellation. At most 64 addresses in the union before exclusions, four target expressions, eight ports, eight workers, 30 seconds. IPv6 ICMP explicitly unavailable. | Extend existing approved plans, runs and inventory producer. Current limits do not implement the requested /24 or /16 discovery. |
| Discovery governance | `platform/discovery.go`, migration 025: immutable scope/config, independent approval, expiry, permanent revocation, current requester/approver/site checks before probe starts, idempotent runs, transactional audit/change. Runs execute in the HTTP request; expired address-discovery leases are presented as interrupted/unverified. | Keep authority and review contracts when moving execution to workers. |
| SNMP transport | `internal/snmp` is an existing custom read-only GET/GETNEXT/GETBULK stack with strict BER bounds, v2c and v3 authPriv SHA-1/AES-128, OID allowlisting, retries and UDP tests. No gosnmp dependency is present. | Evaluate extensions against this working engine and ADR-041; do not introduce a competing transport without a superseding decision. |
| SNMP governance | `snmp_workflow.go`, migration 033: reference-only provisioned credentials, immutable plans, independent approval/revocation, run leases/idempotency, commit-time authority recheck, admitted LLDP batches and retained endpoint evidence. Four literal IP:port targets maximum; selected families only `lldp`, `arp`, `fdb`. | Existing API, approval, safe summaries, topology admission and run provenance. No durable scheduling/cancel API currently exists. |
| Passive neighbors | `neighborcapture` parses bounded receive-only LLDP/CDP, supports Linux AF_PACKET/kernel-loss accounting, preserves frame evidence; `neighbordelivery` provides protected spool/exact HTTPS receipt delivery. | Existing CDP acquisition must be distinguished from missing remote CDP-MIB polling. Preserve packet originals/loss semantics. |
| Remote neighbors | `snmp/lldp.go` decodes remote chassis/port identities, descriptions/system strings and local port IDs. Workflow publishes contract-valid LLDP observations under an approved observer profile. | Extend LLDP data retention and mappings, add CDP-MIB separately. No complete neighbor management-address/capability model yet. |
| IP/MAC and port evidence | `snmp/endpoints.go` reads legacy IPv4 ARP and BRIDGE-MIB FDB, bridge-port→ifIndex→ifName helpers. Migration 034 retains immutable observations. `internal/endpoint` joins bounded source rows, groups ambiguity and ages evidence; workspace candidate/group APIs and inventory-review routing exist. | Preserve verbatim evidence and ambiguity. This is not complete VLAN-aware IP→MAC→switch-port correlation or stable device identity. |
| Interfaces/VLAN/claims | `interfaceentities.go`, `vlanentities.go`, `linkmap.go`, migrations 035–037: versioned governed names, interface endpoints, VLAN memberships, cable/circuit claims, conflicts, rename/retract. Device endpoints use labels rather than authoritative asset FK bindings. | Extend these current registries and keep observed facts separate from operator claims; do not duplicate them. |
| Main graph | `topology_graph.go`: existing `/topology/graph`, signed actor/workspace/query/current-authority/revision-bound pages; current chassis-to-asset binding; opaque unresolved neighbors; one-sided/reciprocal/conflict/unresolved links; clocks, completeness, evidence and fresh/stale/unknown. | This remains ANIE's graph API. Preserve current cursor/security and response fields. |
| Additional graph view | `linkgraph.go` already serves `/link-graph`, a depth-1–3 bounded adjacency view of claims, neighbor rows and VLAN membership (200 nodes/500 edges). Origins remain separate. | Adapt its data/logic behind the main graph where appropriate. Do not create another ANIE graph endpoint or silently reinterpret legacy labels as hardware identity. |
| History | `topology_history*.go` exposes retained publication snapshots and comparison with current-authority filtering. Originals, revisions and evidence references survive. | Reuse source history; it explicitly is not historical rendered topology or thresholded device/link-removal detection. |
| Telegraf | `collectors.go`: approved fixed collectors, independent enrollment, configuration export, authenticated ingress→VictoriaMetrics. Server injects workspace/connector/asset/site labels and rejects reserved label overrides. `if_index`, `interface`, `agent_host` can be retained. | Keep telemetry in Telegraf/VM; use exact approved bindings rather than matching arbitrary labels or IP alone. |
| Existing SNMP metrics | Telegraf `snmp_v3` template polls uptime, ifIndex, operStatus and 32-bit in/out octets. Generic metric query, freshness/coverage and threshold/alarm systems exist. | Extend the approved template for HC counters/status/errors/discards where needed; no ANIE traffic poller. |
| Events/incidents | `events.go` has idempotent event receipts, PostgreSQL leased jobs with generation fencing/SKIP LOCKED, event processing into alerts/incidents and an existing worker loop. | Reuse event ingestion/outbox patterns; event `jobs` are receipt-bound, not a generic arbitrary discovery queue. |
| Security and audit | `scope`, `allowed`, `visible`, current membership checks, CSRF, workspace RLS and composite foreign keys; `Tx.Audit`, `Tx.Change`, mutation cache and recovery gateway fences. Migration 044/runtime grants cover existing domain tables. | Every new worker, row/API, cursor and evidence lookup must retain workspace/site/audience and normal-installation fences. |
| Active frontend | `OperationsWorkspace.svelte` mounts `TopologyGraph.svelte`: SVG zoom/pan, search, site/relationship/freshness filters, node/link selection, bounded page loading and visible limitations. No graph library dependency. | Extend this Svelte 5 runes implementation and current design system. No replacement graph package is justified yet. |

## Requirement coverage

These assessments concern current source, not operational qualification.

| Required capability | Status | Remaining work |
| --- | --- | --- |
| 1 Device discovery | Partial | System/entity identity acquisition, evidence-based classification, identity history and robust target→asset binding. |
| 2 Interface discovery | Partial | Actual IF-MIB inventory/status/metadata acquisition and reconciled authoritative asset binding; current registry is governed input. |
| 3 Physical topology | Partial | Canonical connection identity and bidirectional consolidation, endpoint/port mapping, LAG awareness; neighbor observations alone do not certify cables. |
| 4 Logical topology | Partial | Governed VLAN records exist; acquire VLAN/LAG/wireless facts, keep distinct relationship types. |
| 5 Neighbors | Partial | Passive LLDP/CDP and polled LLDP exist; CDP-MIB, capabilities/management address, source attribution and full metadata retention remain. |
| 6 IP/MAC | Partial | IPv6 ND, namespace-correct cross-table/cross-device joins, VLAN/VRF scope, duplicate/virtual addresses and movement semantics. |
| 7 Switch-port mapping | Partial | Preserve bridge-port versus ifIndex and bind to current interface identity, trunk/LAG/wireless/unmanaged ambiguity. |
| 8 Routing | Missing in discovery engine | Route/default/connected/static/BGP/OSPF read-only acquisition, retained evidence and separate adjacency types. Existing traffic/session intelligence is a different capability. |
| 9 Network health | Partial infrastructure | Exact topology→device/interface telemetry mapping, nullable health/utilization with stale/unsupported/unmonitored states and scoped incident context. |
| 10 Change detection | Partial source comparison | Thresholded idempotent network events, flap suppression, complete-census/expiry rules and disappearance distinctions. |
| 11 Unknown devices | Partial | Unresolved graph stubs and reviewed candidates exist; robust unknown-device identity/classification and new-device indicators remain. |
| 12 Inventory enrichment | Partial | SNMP identity/interface metadata, serial/chassis/engine identities, collision handling and explicit manual resolution. |
| 13 Historical topology | Partial | Source publications/comparison exist; canonical relationship/device history and bounded as-of view remain. |
| 14 Dependencies/paths | Missing in ANIE | Evidence-explained L2/L3 path segments, upstream/downstream/redundancy/SPOF analysis, explicit incomplete segments. Manual asset-service relations are not discovered paths. |
| 15 Scheduling | Missing | Durable approved recurring scope/device/family schedules, jitter/backoff, distinct configurable cadences, pause/cancel and restart semantics. |
| 16 Workers | Missing for discovery | Existing event/log/paging workers provide patterns; discovery needs durable claim/generation/progress/retry/health and graceful stop. |

## Integration and data-model gaps

1. Remote discovery requires a pre-existing approved observer asset/profile.
   There is no integrated initial SNMP system-identification→reviewed asset→
   stable per-device polling binding lifecycle. Creating parallel device rows
   would make this worse; extend assets/candidates and attach typed evidence.
2. Assets lack a multi-identifier, workspace-scoped alias/evidence model for
   serial/chassis/base-MAC/engine-ID with validity, conflicts and explicit
   resolution history. Hostname/IP/vendor/model must not independently merge
   devices; a virtual/shared MAC must not be treated as unique hardware.
3. Governed interface identity includes index/name/label. Renames, ifIndex reuse
   after reboot and device label changes need stable asset/interface IDs plus
   time-bounded aliases and immutable source observations. Speed/MTU/type/MAC/
   admin/oper/lastChange and explicit unavailable fields are not acquired yet.
4. ARP's stored `if_index` is a real ifIndex; FDB's is a bridge-port number.
   `endpoint.bindingKey` uses the same integer field/name for both. The bridge
   mapping resolves a name but the true ifIndex is not retained as a separate
   identity. Unequal namespaces can prevent valid joins or make unresolved
   equal numeric values look compatible. Preserve raw index and explicit
   resolved interface identity before broadening correlation.
5. `topology.Reconcile` annotates each report and appends one output per report.
   Reciprocal reports remain two edges, with observation-row IDs, rather than
   the requested single stable connection containing both evidence references.
   Add canonical connection projection without losing originals/legacy fields.
6. SNMP neighbor contracts omit management addresses, capabilities and polled
   device system identity. Returned LLDP strings are not all carried into the
   governed graph; SNMP observations omit TTL/age, so recent polling is not
   sufficient to produce `fresh` under the existing freshness function.
7. Source comparison does not produce thresholded topology domain events.
   A missing/incomplete/failed poll cannot mean removed/offline. Need explicit
   unreachable thresholds, disabled/out-of-scope/unsupported states and
   duplicate-resistant event keys in the existing event pipeline.
8. Telegraf enrollment binds one connector to one asset. SNMP interface metrics
   have numeric ifIndex labels but no stable interface-entity mapping tied to
   discovery identity and observation time. The graph currently does no metric
   read. The 32-bit template cannot establish accurate high-speed rates across
   rollover/reset; use HC counters and discontinuity/uptime-aware rate semantics.
9. Source histories and fixed quotas are retained forever until full. Scheduled
   collection would exhaust 100 runs/plan, 5,000 endpoint rows/workspace and
   neighbor/generation quotas. A governed retention/recovery design must precede
   sustained schedules; do not delete evidence or inflate limits to hide this.

## API and frontend gaps

OpenAPI currently includes discovery plan/run, eleven SNMP operations, topology
profiles/graph/link/original/history, claims, interface/VLAN and adjacency
operations. `scripts/{discovery,snmp}_openapi.py` extend the existing generator.
There are no durable schedule, run cancel/progress/worker-health, complete device
identity/classification/duplicate-resolution, discovered-interface details or
routing-evidence APIs. Existing plan details embed bounded runs; they are not
general paginated run/history search. Preserve existing contracts and add bounded
pagination rather than unbounded lists or silent first-page truncation.

Main graph accepts site, relation state, freshness, limit and cursor. Required
device-type, segment, VLAN, status, link-type and discovery-scope filters are
missing. The graph has neither full device/interface nodes nor telemetry/health
or classification details. Unknown device stubs are not inventory devices.

The active Svelte console does **not** contain the former `SnmpPanel`/discovery
forms, endpoint groups, interface/VLAN controls or history panels described by
some older task entries. `MaturityWorkspace` provides generic collector and
candidate reads, not these governed workflows. Implement authorized controls
and evidence in active Svelte; archived React tests/components cannot prove it.
Graph device/port details, health/utilization, discovery progress/failures/new
devices, change history and required filters remain. Runes, loading/error/empty/
stale states, keyboard interaction and current design conventions are mandatory.

## Security and reliability concerns, in execution order

Findings below are source-inspection findings. Unexecuted network/attack cases
are not reported as reproduced vulnerabilities.

| ID | Priority | Evidence and required correction |
| --- | --- | --- |
| ANIE-A01 | P1 correctness/scope | `collectSNMPLive` tests a run deadline only between agents; `walkAgent` passes the original request context and each `Client.Walk` starts its own full budget. A multi-column walk can outlive the approved run budget/lease. Apply one parent timeout across all agents/families, preserve cancellation, test actual loopback stalls and no post-deadline starts. |
| ANIE-A02 | P1 identity | SNMP config permits four agents but `snmpRun` selects one profile's first local chassis and sends it to all agents; collection emits neighbor IDs based on LLDP table indexes without agent namespace. There is no proof that all targets are the same observer. Enforce exact target→observer authority and per-source identity before publishing multi-agent device/link facts. Preserve retained rows and endpoint-only multi-agent evidence. |
| ANIE-A03 | P1 credential isolation | Provisioned `snmpSecrets` are installation-wide; credential listing returns all reference names/kinds to any workspace reader and proposal only checks reference existence. No credential-reference workspace/site/allowed-target policy or use/rotation history exists. Add explicit authorized bindings, safe access audit and rotation without secrets in API/store/logs. Deployment-owned secret files need documented permissions and bounded safe loading. No secret leak was observed by baseline tests. |
| ANIE-A04 | P1 current authority | Address probes recheck before starts; SNMP rechecks at run start/publication, not before each network request. Revocation suppresses publication but is not proof that polling stopped. Add bounded in-flight cancellation and current scope checks before starts, including schedules/workers. Never claim already-sent packets were recalled. |
| ANIE-A05 | P1 data correctness | ARP/FDB raw-index namespace mismatch and report-per-edge graph identities above must be corrected before broader automatic correlation. Weak-name/IP/label equality cannot authorize identity or infer cable presence. |
| ANIE-A06 | P1 recovery | HTTP-bound runs have no discovery worker resume/attempt generation. SNMP run reads do not reconcile expired running leases. Define terminal uncertainty, durable progress, cancellation acknowledgement and stale-worker write rejection; retry a read-only poll only under still-current approved authority. |
| ANIE-A07 | P2 transport qualification | Custom SNMP protocol/security code increases maintenance responsibility; current v3 algorithm profile is fixed. Validate hostile responses, engine/report/auth state and cancellation; evaluate maintained gosnmp behind a narrow read-only adapter before any dependency choice. |
| ANIE-A08 | P2 error surfaces | Retained per-agent errors use `err.Error()`. Define bounded public error categories and safe diagnostics, ensure hostile values/addresses cannot inject control text or leak credentials. Validate foreign-workspace/site detail and pagination paths independently. |

## Performance and scalability

- Existing 64-address discovery and four-agent SNMP limits are safe finite
  component limits, not enterprise capacity evidence. /24 and /16 support needs
  streaming bounded enumeration/queues, authorized supernet/subset checks,
  exclusions and per-device/per-subnet/global rate and concurrency limits.
- `discoveryRows` reads up to 5,001 workspace rows and several APIs filter in Go.
  Graph reconciliation scans reports pairwise (up to 1,000) and is repeated for
  pages/details. Profile binding performs multiple current-authority lookups.
  Keep existing fences while designing indexed bounded projections/keyset
  pagination, incremental updates and deterministic indexed correlation.
- Publication creates a generation from current retained source rows. It is not
  a scalable incremental canonical graph or arbitrary historic graph engine.
- `Store.With` holds a workspace cursor lock for serialized state/audit/change
  publication. No network I/O may enter that transaction. Batch observations
  within bounded commit budgets; measure contention and fairness before tuning.
- SNMP currently serializes agents; no per-subnet limiter, discovery queue
  backpressure, family-specific cadence, jitter, retry scheduler or discovery
  worker health exists. Keep availability/status/neighbor/ARP-FDB/rediscovery
  cadences separate; topology reconciliation follows new observations.
- Do not store high-volume counters in PostgreSQL, add another datastore,
  replace/fork Telegraf for topology, or add a broker/cache for this task.

## Library investigation

On 2 December the official gosnmp repository API reported the project unarchived,
last pushed 1 December, and release `v1.47.0` published 23 October 2026. Its
release notes describe v3 authentication/panic security fixes. GitHub's license
metadata returned `NOASSERTION`; inspect the actual pinned license before
adoption rather than assuming a license from search text. Primary references
and exact reviewed metadata are in the evidence JSON. This is investigation,
not a selected dependency, license approval or security certification.

The recommendation is to keep the existing engine during Phase 1 and make the
retain-versus-gosnmp-adapter choice explicitly before substantial transport
expansion. ADR-041's read-only wire/response requirements, OID/budget controls,
v3 algorithms, cancellation, simulator coverage, maintenance and licensing are
acceptance criteria. Never install a second competing production SNMP client.

## Executed verification

Toolchains found outside default PATH: cached Go 1.26.10 and Node 24.16.0.
Default `/usr/local/go` was 1.25.0; the default lerd Node was 22.23.5. Tests used
the README-compatible cached tools; no toolchain/dependency installation occurred.

| Command | Actual result and scope |
| --- | --- |
| `cd backend && go test ./internal/discovery ./internal/snmp ./internal/topology ./internal/endpoint -count=1 -json` | Exit 0; 44 test/subtest pass events, zero skips/failures. Components and controlled loopback, no vendor or installed-network claim. |
| `cd backend && go test ./internal/platform -run '^Test(SNMP\|Topology\|Discovery\|InterfaceEntity\|VlanEntity\|LinkGraph\|BuildLinkGraph)' -count=1 -json` | Exit 0; 30 pass events, 20 named opt-in installed SQL/recovery skip events, zero failures. Skips are not installed passes. |
| `npm --prefix frontend run check` | Exit 1; runes gate passed, svelte-check reported one TypeScript error in pre-existing `DashboardsWorkspace.svelte:41`: local `history` function shadows browser history, so `history.replaceState` is invalid. No network source was edited to obtain a pass. |

No race suite, full backend/application suite, browser suite, actual SNMP vendor
lab, non-owner SQL lab, scheduler restart, load/capacity, VM interface correlation
or production acceptance was run in this audit. After the baseline failure,
concurrent work changed the dashboard call to `window.history.replaceState`. A
justified recheck on that changed input exits 0 with zero errors/warnings; its
hash, result and unchanged-during-check confirmation are retained separately in
the evidence JSON. This task did not change that application file or erase the
initial failure. Historical reports keep their
original snapshot/scope and do not fill these gaps.

## Prioritized continuation

Phase2 follow-up on 2 December: A01/A02/A04 were reproduced and their first
execution/attribution corrections implemented and checked under
[ADR-059 and the scoped execution report](NETWORK_DISCOVERY_EXECUTION_FENCES.md).
The tables above retain the Phase1 baseline; they are not rewritten as if that
correction or full ANIE existed during the audit. Credential/identity/worker/
schedule and remaining protocol/integration/qualification work stays open.

Follow all eight phases in [the plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md).
First write focused regressions for A01/A02/A04 and correct finite execution/
source attribution before expanding system/interface discovery. Resolve the
credential-scope and durable execution contracts in an ADR; extend existing
plans/runs, assets/candidates and interface registry. Then complete physical,
L2/L3, Telegraf, main-graph/change/history, active Svelte and qualification work
in the user's order. The independently corrected dashboard compile failure and its changed-source
check are recorded in the existing backlog for continuity. Full ANIE remains
active and incomplete.


### 2 December transport continuation

The retained Phase1 library/transport findings above are superseded only for
the [ADR-060 runtime increment](ANIE_SNMP_TRANSPORT.md): pinned gosnmp, strict
response bindings, exact counters, authority/cancellation and packaging are
implemented with executed source-bound evidence. The initial response-security
and adapter/full-suite failures remain retained. Credential workspace/site/
target grants, safe file loading/rotation and stable inventory identity remain
next under the same full plan; this does not close the discovery foundation or
any later ANIE phase.

### 2 December credential continuation

The [ADR-061 credential increment](ANIE_SNMP_CREDENTIALS.md) supersedes A03 only
for its declared startup workspace/site/target grants, bounded private-file/JSON
loader, access audit and revision/restart contract. Existing configs/history stay
readable; old unpinned plans cannot execute. Actual restricted SQL/HTTPS/loopback
and source/UI checks retain overlay and skipped ownership/recovery limits.
Stable asset/interface identity, persistent rotation governance, durable workers/
schedules and full ANIE qualification remain open. No production operation.
