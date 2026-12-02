# Aether Network Intelligence Engine implementation plan

Date: 2 December 2026. Registry: NET-ANIE-001 in [task.md](../../task.md).
Authority: the two user-supplied network-engine specifications. Scope: complete
the full engine and integration, incrementally, as one engineer. Production
deployment, destructive data operations and live-device scans require their
separate explicit authorization; ordinary implementation and controlled local
verification are already authorized.

Read the [current audit](../reports/NETWORK_ENGINE_AUDIT.md) before changing
source. Phase 1 is complete for repository investigation. Phases 2–8 are open.
The full objective is `IN_PROGRESS` / `PARTIAL` / `UNQUALIFIED`, blocker `NONE`
for development. A passing component slice never closes the overall objective.

## Invariants and ownership

1. Keep Go, PostgreSQL, Svelte 5, Telegraf, VictoriaMetrics and VictoriaLogs.
   No new database, broker, cache, competing graph API or duplicate inventory.
   ANIE discovers/correlates; Telegraf owns numeric telemetry acquisition.
2. `assets` remains device inventory; candidates and explicit reviewed adoption
   remain the intake. Extend identities/aliases/evidence with workspace/asset
   FKs rather than a parallel current device catalogue. Extend existing
   interface/VLAN registries; immutable protocol observations are evidence,
   not a second authority for names/relationships.
3. Extend existing `/discovery`, `/snmp` and `/topology/graph` conventions. Keep
   existing response fields and signed cursor/current-authority behavior.
   Existing `/link-graph` remains a legacy bounded evidence view, not the new
   ANIE primary graph. Retain its claims/VLAN facts without equating labels
   with device identity.
4. No device writes, exploitation or routing sessions. Scope allowlists,
   exclusions, OID allowlists, global/subnet/device rate/concurrency budgets,
   response/row/time/retry bounds and cancellation apply before every start.
   Network work occurs outside PostgreSQL publication transactions.
5. Current user/workspace/site/audience/approver/source/credential authority,
   leases/generations and normal-installation recovery fences govern both
   execution and publication. A schedule cannot turn expired approval into
   standing authorization. Bind scheduled identity and audit every action.
6. Preserve originals, immutable observations, clocks, reviewer decisions,
   existing revisions, idempotent mutations and atomic state/audit/change/event
   boundaries. No automatic removal/health/identity merge from silence or
   weak names/IP/MAC evidence. Unknown, stale, unsupported, unmonitored and
   incomplete are separate from zero/down/removed.
7. Every connection has stable endpoints, relationship type, source, first/last
   observation, evidence references, confidence, state and expiry. Preserve
   original directional reports while producing one canonical connection for
   agreeing reverse observations. Physical/logical/LAG/VLAN/routing/wireless/
   inferred remain distinct; inference never renders as confirmation.
8. No mandatory cloud dependency or AI functionality. Keep protocols/vendors
   optional and use deterministic evidence-based classification/correlation.

## Phase 1 — repository audit

Deliverable: [gap report](../reports/NETWORK_ENGINE_AUDIT.md) and
[source/command evidence](../reports/evidence/anie-audit-20261202.json).

Acceptance: inspect architecture, assets/inventory, topology endpoint/contract/
consumer, migrations/isolation, Telegraf/SNMP/metrics, alerts/incidents, auth/RBAC,
jobs/audit, active frontend and OpenAPI. Identify reuse, missing implementation,
integration/model/API/security/performance gaps and priorities. No code change.

Result: complete for inspection. Baseline: 74 scoped Go pass events/20 installed
skips; initial dashboard Svelte check failed, then concurrent correction and a
source-pinned follow-up check passed. All remain bounded evidence.

## Phase 2 — discovery foundation

2 December transport increment: the single pinned gosnmp runtime and strict
read-only response boundary are now implemented and checked; see the
[transport report](../reports/ANIE_SNMP_TRANSPORT.md) and
[configuration guide](../operations/SNMP_CONFIGURATION.md). Library/license
selection and this transport increment do not need repeating. The complete
credential/identity/durable-execution foundation remains open.

The subsequent [ADR-061 credential increment](../reports/ANIE_SNMP_CREDENTIALS.md)
implements exact startup workspace/site/target grants, bounded private-file/
duplicate-safe JSON loading, access audit, revision pins/restart rotation and
scoped Svelte metadata/read fencing. No migration or new secret store. Persistent
rotation journals/rolling replicas and stable identity/durable execution remain
open; do not repeat completed transport or credential stages without a changed
input or new failure.

Execute in this order, with source/current-worktree rechecks before each write:

- Reproduce A01 (whole-run timeout), A02 (per-agent observer attribution) and
  A04 (revocation before starts) using real loopback/scripted SNMP and current
  API fixtures. Correct the original cause without breaking ARP/FDB-only
  multi-agent evidence or rewriting retained plans/results. Preserve explicit
  partial/timeout/cancel outcomes and original observations.
- Record an ADR for transport selection, approved credential workspace/site/
  target binding, identity extensions and durable execution/schema/API changes.
  Review the actual pinned gosnmp license/security/maintenance/API before any
  replacement; reuse or replace the custom engine coherently, never run two
  competing stacks. Keep the read-only boundary and hostile-response tests.
- Extend approved discovery scopes with explicit allowed/excluded ranges,
  literal IPv4/IPv6 validation and bounded streaming /24,/16 enumeration.
  Avoid expanding CIDRs into unbounded in-memory queues; validate hard total
  budgets before polling. Preserve approved immutable scope history.
- Extend existing discovery/SNMP run ownership with durable due/claim/owner/
  generation/attempt/progress/cancel metadata and worker lifecycle. Reuse
  existing worker/transaction/heartbeat patterns. Event jobs require event
  receipts; do not repurpose them as arbitrary discovery records. Define
  short transactions, lease reclaim/restart, ambiguous final commit and safe
  duplicate poll/publication behavior.
- Add approved recurring schedules, jitter/backoff, bounded queues and graceful
  shutdown. Configure separate availability (suggested 30–60s), interface status
  (60s), neighbors and ARP/FDB (5–15m), full rediscovery (6–24h) and observation-
  driven reconciliation per scope/device type. Suggestions are editable
  starting values, not universal defaults or current implemented schedules.
  Resolve retained-run/evidence quota exhaustion before enabling recurrence.
- Acquire system MIB sysName/sysDescr/sysObjectID/uptime/location/contact,
  entity serial/vendor/model and available engine/chassis identifiers with
  evidence. Classify supported device categories conservatively using multiple
  independent signals; retain unknown and confidence/explanation.
- Acquire IF-MIB/ifXTable metadata: index/name/description/alias/MAC/admin/oper/
  speed/MTU/type/lastChange, stable identity/aliases and nullable unavailable
  fields. Do not duplicate Telegraf's traffic polling. Inventory review and
  manually registered assets must both join the same authoritative device.
- Add bounded API/OpenAPI operations for scope/run/schedule/progress/cancel/
  worker state and discovered device/interface evidence. Add explicit manual
  duplicate resolution and classification with audit/versioning. Preserve
  current approval and asset-adoption semantics.

Acceptance: valid/unsupported/unreachable/partial/duplicate/renamed/readdressed
devices; missing/invalid/conflicting identity; no weak automatic merge; safe
large/IPv6 scopes/exclusions/rate limits; workspace/site/credential denials;
current-authority revocation; worker crash/reclaim/cancel/retry; PostgreSQL loss
and ambiguous publication; durable progress/history/audit and graceful stop.

## Phase 3 — physical topology

- Retain and extend passive LLDP/CDP; implement remote CDP-MIB and complete
  LLDP capabilities/management address/typed port mapping and poll provenance.
- Correct bridge/ifIndex/name mapping and maintain per-device stable interfaces
  across rename/reboot. Resolve both endpoints using strong identities or
  explicit reviewed aliases; keep unresolved/conflict states visible.
- Persist canonical typed physical connections with first/last clocks,
  expiry/state/confidence/evidence, consolidating reverse reports once while
  preserving directional originals and parallel links. Keep LAG/member and
  operator cable claims distinguishable from observed adjacency.
- Reconcile incrementally with configurable consecutive-observation/absence
  thresholds. Partial/unsupported/out-of-scope/admin-disabled runs cannot
  establish removal. Preserve time-series identity and history on renames.

Acceptance: LLDP/CDP, reverse/missing reverse, duplicate/conflicting neighbors,
parallel links, interface rename/ifIndex reuse, device rename/address change,
temporary unreachability, disappearance threshold, LAG and inferred connections.

## Phase 4 — L2/L3 intelligence

- Extend legacy ARP/FDB with IPv6 ND, VLAN-aware Q-BRIDGE tables, mapping/status/
  clocks and separate raw bridge-port versus resolved ifIndex identities.
- Correlate IP→MAC→VLAN/VRF→switch/interface across reporting agents only with
  matching source namespaces and time-bounded evidence. Preserve duplicate IP,
  multi-IP/MAC, movement, virtual/shared MAC, trunks/LAG, wireless and unmanaged
  segments as ambiguity rather than inventing a physical device/link.
- Acquire routes/default gateways/connected/static and read-only BGP/OSPF
  neighbor/status MIBs. Investigate read-only device APIs only where justified;
  do not require routing credentials for basic topology or establish sessions.
- Add evidence-explained dependency/path/redundancy/SPOF analysis after reliable
  base topology. Preserve unknown path segments and route versus physical
  adjacency; do not claim a definitive path from incomplete observations.

Acceptance: IP/MAC/port cases above, stale ARP, moved binding, mixed VLAN/VRF,
unsupported tables, route/adjacency change, partial path and redundant links.

## Phase 5 — Telegraf integration

- Bind approved Telegraf agent/connector→asset/device→management address→stable
  interface with workspace/site/config-revision/ifIndex label evidence. Reject
  unknown/ambiguous/mismatched identities; never use arbitrary label equality
  as authorization or assume an address has not been reassigned.
- Extend the single approved SNMP template with HC counters, discontinuity/
  uptime, interface speed/status/errors/discards where supported. Preserve
  existing configured collectors through reviewed revisions. Keep numeric
  series in VictoriaMetrics and diagnostics in existing logs where appropriate.
- Query bounded permitted metrics for node/interface/link health, availability,
  traffic and utilization only when measurable. Handle rollover/reset/gaps and
  units correctly; unavailable/stale/unmonitored stays explicit and nullable.

Acceptance: device/interface mapping, missing/stale metrics, unknown labels,
identity mismatch, 64-bit precision, rollover/reset/reboot, zero versus absent,
actual authenticated Telegraf ingress/VM query and tenant/site isolation.

## Phase 6 — existing topology API, changes and history

- Extend `/api/v1/workspaces/{ws}/topology/graph` additively with typed device/
  interface nodes and physical/logical/routing/VLAN/LAG/wireless/inferred
  relationships, confidence/evidence/clocks/freshness/limitations and nullable
  health/telemetry. Preserve legacy directional reports or compatibility fields
  while exposing canonical connections; no second ANIE graph endpoint.
- Add device type, segment, VLAN, status, relationship type and discovery scope
  filters within current workspace/site/audience authorization. Preserve signed
  actor/query/generation/current-authority cursor fences and bounded pages.
- Extend existing history with stable identity/relationship changes and bounded
  as-of views, retaining source originals/comparison. Generate thresholded,
  idempotent topology events into existing alerts/incidents; retries and the
  same observation/change must not produce duplicate alerts.
- Expose discovery/worker/polling health, topology freshness and incomplete
  collection distinctly. Measure SQL plans/rows/bytes, workspace lock occupancy
  and incremental reconciliation on representative scales.

Acceptance: backward compatibility, all filters/page boundaries/authority
changes, scoped evidence/detail/history, event duplicate delivery/flap control,
thresholded failures, absence versus incomplete and measured query budgets.

## Phase 7 — active Svelte frontend

Read the UI skill/design system before substantive interface work. Extend the
current `TopologyGraph`/operations screen with runes and existing design tokens:
interactive zoom/pan/search and required filters; device/interface/link panels;
vendor/model/IP/type/serial/uptime/counts/neighbors/discovery/telemetry/health;
interface name/description/MAC/speed/MTU/admin/oper/utilization/errors/discards/
neighbors/VLAN; new/unknown/failed/partial discovery and freshness indicators;
manual/scheduled controls, cancellation/progress and change history.

Use actual backend-authorized workflows. No unavailable values shown as zero,
fake buttons, synthetic operational values or invented certainty. Keep loading,
error, empty, stale and permission-denied states; safe rendering of hostile
SNMP strings, keyboard/focus, reduced motion, contrast and responsive details.
Evaluate existing SVG performance before adding any graph library; review
licensing/maintenance/cost and choose at most one if evidence justifies it.

Acceptance: current Svelte check/tests/build and API-backed browser fixtures,
complete authorized device/interface/link/control workflows, paging/workspace
switch cancellation, responsive/accessibility/error states and honest missing
values. Reconcile the existing dashboard type-check defect independently; do
not claim archived React coverage proves active Svelte behavior.

## Phase 8 — production qualification and documentation

Run appropriate full Go vet/tests, focused/full relevant races, frontend type/
regressions/build/browser, Python contract/migration checks, non-owner SQL/RLS/
grants/recovery, real worker restart/cancel/partial failure/DB loss/duplicate
events, strict network-scope/credential/error tests and measured scope/graph/
poller load. Use disposable controlled SNMP agents/lab fixtures; keep simulator,
loopback, installed and real-vendor results separate. Actual estate/production
qualification requires approved targets/credentials/environment and accountable
acceptance; do safe preparation before requesting that specific authorization.

Create/update these required documents as their implementation becomes real:

- `docs/architecture/NETWORK_INTELLIGENCE_ENGINE.md`
- `docs/architecture/NETWORK_TOPOLOGY_MODEL.md`
- `docs/operations/NETWORK_DISCOVERY.md` (link/adapt current `docs/NETWORK_DISCOVERY.md`)
- `docs/operations/SNMP_CONFIGURATION.md`
- `docs/operations/NETWORK_DISCOVERY_SECURITY.md`
- `docs/reports/NETWORK_ENGINE_AUDIT.md`

Cover actual architecture, identities, protocols/security/rotation, Telegraf,
API/model/migrations/recovery, schedules/limits, failure modes, verification and
deployment. Keep existing task/index/build records and related contracts current.
Update existing feature records only for demonstrated behavior; do not rewrite
generated catalogues or silently promote historical checkboxes to qualification.

## Completion audit

Before closing NET-ANIE-001, map every specification requirement and test case to
current source/API/schema/UI and executed evidence. Verify all 16 capabilities,
all eight phases, all six documents, manual/scheduled scope-safe discovery,
classification/interface/LLDP/CDP/IP-MAC-port/canonical physical and logical
relationships, exact Telegraf/main-graph integration, change/history/dependency
semantics, missing/stale states, isolation/credentials and restart/partial-failure
behavior. Check source identities after concurrent changes. Explicitly retain
failed/skipped/unqualified gates. Do not mark the full goal complete while any
required delivery or verification remains open.

## Next executable action

ADR-059 execution, ADR-060 transport and ADR-061 scoped credential increments are
implemented with retained evidence. The subsequent
[executable-bootstrap correction](../reports/ANIE_SNMP_BOOTSTRAP.md) closes the
shared generic-loader call-chain gap and preserves direct/private-file authority.
The [engine architecture](../architecture/NETWORK_INTELLIGENCE_ENGINE.md) and
[stable topology identity contract](../architecture/NETWORK_TOPOLOGY_MODEL.md)
now define current ownership and required asset/interface/evidence semantics.
[ADR-062](../decisions/ANIE_DURABLE_DISCOVERY.md) is accepted durable-execution
design; migration/worker/API implementation remains NOT_STARTED. Current schema47
and inline runs remain authoritative. Do not repeat completed audit/library/
transport/credential/bootstrap stages without changed inputs or a new failure.

Next implement ADR-062: inspect the then-current migration ledger; extend existing
SNMP/address run state and owner/generation/attempt/workspace-version fences with
matching readiness/recovery/compatibility; factor one shared domain runtime;
implement durable background admission, reclaim/restart, cancellation/progress,
bounded pools/health/shutdown and actual restricted SQL/process/API verification.
Do not claim queued work is already running or completed, or let a stale worker
publish its successor. Preserve inline/history and credential/source authority.

Then complete governed retention/schedules/large approved scopes and system/
interface acquisition, explicit asset/FK/alias/manual conflict resolution and all
later phases. Label-based entities stay readable and unresolved until reviewed;
management IP, ifIndex and a per-client engine pin are not persistent hardware
identity. Persistent rotation journals/rolling replicas and actual vendor/estate/
capacity/production gates remain open. Full Phase2 and ANIE stay IN_PROGRESS.
