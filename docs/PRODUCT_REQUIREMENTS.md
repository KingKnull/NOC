# AETHER ATLAS product requirements

Status: proposed v0.2 · 3 November 2026

Product-policy update: 14 November 2026. [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) prohibits AI in every product deployment, including optional/local features. F-030 is retired with its stable ID retained for traceability; historical catalogue references do not reactivate it. Deterministic rules/statistics and separately approved automation remain in scope.

## Product definition

AETHER ATLAS is an **Infrastructure Intelligence Platform** installed on premises and operated by the organization managing its networks. Its tagline is **See Everything. Understand Everything. Control Everything.** It provides the enterprise NOC operating workflows. Core identity, telemetry, workflows, notification routing, evidence, administration and upgrades run locally. Optional external integrations are explicitly configured and may be disabled.

The platform provides one coherent operator workspace over integrated monitoring and infrastructure tools. It runs on supported Linux hosts; it includes application services, local collectors/integrations, administration tooling and offline installation artifacts.

The enterprise verification envelope is 10,000 monitored devices, 20 sites, 5 isolated workspaces, 100 concurrent sessions, 50 normalized operational events/second sustained and 500/second for a 15-minute storm. Device samples remain in their telemetry systems. Pilot deployment starts with 100–500 representative devices and expands only after evidence supports the target.

## Ownership and access

A deployment belongs to its operating organization. A workspace is an optional boundary for a management domain, department or separately operated network. Sites and services live inside workspaces. Users select a workspace when performing operational work.

| Role | Default responsibility |
| --- | --- |
| Viewer | Read permitted service, alert and incident information |
| Operator | Triage, acknowledgement, incident updates, runbook guidance and handover |
| Engineer | Service/inventory mapping, monitoring policy proposals and approved diagnostics |
| NOC lead | Major incident coordination, assignment/escalation and operational approval |
| Workspace administrator | Scoped membership, connector configuration and policy approval; no self-approval |
| Platform administrator | Local nodes, identity integration, upgrades, backup and platform configuration |
| Auditor | Read permitted audit/evidence; no operational changes |

Platform administration does not automatically grant application access to every workspace. Temporary application support access has reason, approver, scope and expiry. Host root and database administration remain highly trusted powers owned by the organization; RLS does not protect against a compromised host administrator.

Use local Keycloak or an approved on-premises OIDC identity provider, with local accounts and optional AD/LDAP federation. Enforce site/service scopes and note audiences server-side. Keep critical emergency identity and recovery procedures usable when the ordinary directory is unavailable.

## Requirement register

The register describes target deliverables. Several now have partial implementation; use [BUILD_STATUS.md](BUILD_STATUS.md) for current code and verification rather than treating every requirement as complete. Foundation, Pilot, Production, v1 and v2 are build gates; incident priorities are P1–P4. Role labels identify implementation ownership until named people are assigned.

| ID | Deliverable | Gate | Owner |
| --- | --- | --- | --- |
| F-001 | Workspace isolation on database, API, jobs, streams, cache, attachments and exports | Foundation | Backend/security |
| F-002 | Local workspace creation, activation, suspension, archival and retention-aware removal | Pilot | Backend |
| F-003 | Local OIDC, AD/LDAP federation, scoped roles, revocation and controlled emergency/support access | Foundation | Identity/security |
| F-004 | Integrated on-premises operations layer with explicit monitoring/data authorities | Pilot | Backend/integration |
| F-005 | Accessible dense operator console with visible error/stale/unknown state | Pilot | Frontend |
| F-006 | Validated versioned event envelope, stable source identity and timestamps | Pilot | Integration/backend |
| F-007 | Durable receipt/jobs, idempotency, occurrence identity and ordered/reconciled transitions | Pilot | Backend |
| F-008 | Workspace quotas, fair processing, storage budget and measured enterprise capacity | Pilot/Production | Platform/backend |
| F-009 | Authorized SSE invalidations with catch-up, snapshot/resync and revocation | Pilot | Backend/frontend |
| F-010 | Locally held connector credentials, approved destinations and workspace bindings | Pilot | Integration/security |
| F-011 | Connector reconciliation, health, checkpoints, quarantine and bounded replay | Pilot | Integration |
| F-012 | Asset identity, site, owner, lifecycle and observed/configured field provenance | Pilot | Backend/frontend |
| F-013 | Service catalogue, technical/business ownership, support hours and manual relationships | Pilot | Operations/backend |
| F-014 | Monitoring profiles, coverage gaps and explicit healthy/degraded/down/unknown states | Pilot | Integration/frontend |
| F-015 | Versioned alert policies, resolver ownership and impact/urgency priority mapping | Pilot | Operations/backend |
| F-016 | Exact occurrence deduplication and manual grouping; explainable dependency correlation later | Pilot/v1 | Backend |
| F-017 | Incident assignment, acknowledgement, timeline, restoration evidence, closure and controlled reopening | Pilot | Backend/frontend |
| F-018 | Local on-call schedules, durable paging, human acknowledgement, deadlines and independent fallback | Pilot | Operations/integration |
| F-019 | Major incident commander, technical workstreams, decision log and communications cadence | Pilot | Backend/frontend |
| F-020 | Approved exact-scope maintenance, automatic expiry and firing-alert re-evaluation | Pilot | Backend |
| F-021 | Immutable shift handover snapshot and incoming ownership acceptance | Pilot | Backend/frontend |
| F-022 | Versioned sanitized runbooks with owner, reviewer, risk and review date | Pilot | Knowledge/frontend |
| F-023 | Change/problem/carrier links initially; controlled local ITSM synchronization later | Pilot/v1 | Integration |
| F-024 | Topology and redundancy-aware dependency graph with evidence and provenance | v1 | Integration/frontend |
| F-025 | Local NetBox/IPAM import, conflicts and scheduled reconciliation | v1 | Integration |
| F-026 | Protected configuration backup/diff/drift integration and tested restore | v1 | Network/security |
| F-027 | Local metrics/logs/traces/flows investigation and qualified streaming telemetry | v1/v2 | Integration/platform |
| F-028 | Incident/coverage reports initially; validated SLI/availability/error-budget reports later | Pilot/v1 | Operations/backend |
| F-029 | Isolated approved automation with immutable artifacts, timeouts and recovery | v2 | Automation/security |
| F-030 | RETIRED — former optional local AI assistance; excluded under ADR-011, ID retained for history | Retired | Product policy |
| F-031 | Transactional append-only audit and protected local/off-site copies | Foundation/Pilot | Security/backend |
| F-032 | Local HA, backup/PITR, recovery, independent paging and continuity | Pilot/Production | Platform |
| F-033 | Platform/collector self-observability, freshness and independent watchdog | Pilot | Platform |
| F-034 | Reproducible builds, reviewed migrations, signed artifacts and staged releases | Foundation/Production | Platform |
| F-035 | Named operating owners, staffing, device support matrix, access/license reviews and acceptance | Pilot/ongoing | NOC manager |
| F-036 | Signed offline installer/update bundle with manifest, SBOM and compatibility checks | Foundation/Production | Platform |
| F-037 | Hardware/node/site-collector commissioning and local capacity/health checks | Pilot | Platform/integration |
| F-038 | Lease fencing, failure matrix, replay invariants and deterministic correctness tests | Foundation/Pilot | Backend |
| F-039 | Immutable policy versions, approval diff, sample/replay preview and applied-version evidence | Pilot/v1 | Operations/backend |
| F-040 | Fast command center, saved views, command palette and incident-focused investigation | Pilot/v1 | Frontend |
| F-041 | Threat model, security abuse tests, artifact verification and trust-boundary review | Foundation/Production | Security |
| F-042 | Defined platform SLIs, burn-rate alerts and error-budget release decisions | Production | Platform/operations |
| F-043 | Approved network diagnostics and audited privileged sessions through a local gateway | v1 | Network/security |
| F-044 | Evidence checksums, protected manifests, legal holds and verified restore/deletion ledger | Production | Security/platform |
| F-045 | Offline upgrade/rollback, configuration portability and redacted local support diagnostics | Production | Platform |

## Operating workflows

### Commission a site

Declare support scope and ownership. Approve protocols, targets and device credentials in the local secrets system. Connect the site's NMS/proxy through permitted management paths. Import assets with source IDs, review unknown/conflicting records, assign profiles and service owners, then test detection, recovery, local notification and connector failure before accepting coverage.

### Detect, triage and restore

Accept and persist the event, associate its condition/occurrence, reconcile uncertainty and show an actionable alert. The operator assesses affected services and priority, acknowledges and creates/links an incident. Approved policies may page on an alert directly; operator-created incidents are the pilot default. Technical recovery requires service validation before incident resolution and closure.

### Maintain and hand over

A different authorized person approves a scoped maintenance window. Matching operational paging is time-bounded; evidence remains visible and unrelated/security handoffs continue. Expiry/cancellation re-evaluates active faults. Handover records open incidents, suppression, changes, vendor commitments and risks, then captures incoming acceptance.

### Operate without internet

Local sign-in, dashboard assets, monitoring, incident updates, schedules, configured local notifications, runbooks, audit, backup and node administration work with internet egress blocked. Use local DNS, time, CA and package artifacts. Cellular/telephone gateways and optional remote services have separate dependency checks; disconnected WAN sites follow connector buffering/reconciliation policy.

## Screen inventory

| Screen | Required content |
| --- | --- |
| Command center | Impacted services, actionable queue, oldest unacknowledged fault, site/collector freshness and operational commitments |
| Alerts | Filtered dense table, detail evidence, condition/occurrence, rule version, acknowledgement and grouping |
| Incidents | Assignment/priority, timeline, workstreams, audience-specific notes, external cases and restoration/closure evidence |
| Inventory and services | Stable IDs, owners, profiles, provenance, dependencies, lifecycle and coverage |
| Maintenance | Scope, approval, UTC bounds, visible remaining time and expiry evidence |
| Handover and knowledge | Stable shift snapshots, acceptance, versioned runbooks and review reminders |
| Local integrations | Targets, sync/checkpoints, credentials rotation, protocol qualification and repair |
| Reports and evidence | Explicit formulas, missing intervals, controlled exports and audit |
| Platform administration | Nodes, storage, local identity, certificates, backup/restore, updates and support diagnostics |

[Operator experience](OPERATOR_EXPERIENCE.md) defines interactions and usability targets. [Installation and upgrades](INSTALLATION_AND_UPGRADES.md) defines node operations and release artifacts.

## Engineering targets

- Durable event acceptance p95 < 500 ms at the sustained envelope for valid approximately 1-KiB events.
- Actionable alert publication p95 < 5 seconds from committed receipt; ordinary list reads p95 < 1 second under concurrent load.
- No accepted-event loss in replay/restart/storm tests. After the planned storm, processing age returns below 30 seconds within 10 minutes; healthy workspaces retain steady publication targets.
- Workspace isolation and note audiences hold on every access path; ordinary revocation takes effect within 60 seconds.
- Proposed production API availability: 99.9% monthly. Operational database RPO ≤ 5 minutes, RTO ≤ 60 minutes; telemetry backends and site paths have separately measured objectives.
- Offline functional and upgrade tests pass with external internet blocked. No CDN, telemetry upload, hosted identity or online license activation is necessary for core operation.

Targets become commitments only after verification and staffing support them. Poll intervals, site outages and human response are measured separately from application latency.

## Release boundaries

The pilot delivers a dependable local detection-to-response workflow. Production adds complete local HA/recovery, signed offline operations and evidence gates. v1 adds topology/IPAM, configuration history, controlled diagnostics, selected telemetry and ITSM synchronization; v2 adds deterministic approved automation. AI product scope is retired under ADR-011. Commercial licensing/billing systems, public status publishing and unrestricted remote execution require separate product scope.
