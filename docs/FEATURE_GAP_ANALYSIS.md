# Feature gap analysis

Policy supersession, 14 November 2026: optional AI scope in this historical analysis is retired by [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Preserve prior feature counts and IDs as historical context; implement only the deterministic automation/diagnostics scope with current authorization and acceptance evidence.

Historical assessment. Use the [14 November project gap audit](PROJECT_GAP_AUDIT.md) and [build status](BUILD_STATUS.md) for current implementation facts and qualification limits.

Status: proposed v0.2 · 3 November 2026

For the current source-reviewed inventory and feature-by-feature acceptance/dependencies, use the [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md). This earlier specification analysis remains historical context. The later [declared telemetry workload model](TELEMETRY_WORKLOAD_MODEL.md) fills a bounded planning gap; measured enterprise capacity and runtime disk enforcement remain open.

## Review finding and corrected scope

The original 2,248-line enterprise specification is a strong operational reference. It covers monitoring, topology, incident/change/problem management, security, resilience, staffing and governance. It does not define an installable software product, schemas, APIs, installation artifacts or implementation tasks.

AETHER ATLAS is an on-premises Infrastructure Intelligence Platform providing NOC operating workflows for a large device estate, with local installation ownership and optional isolated operational workspaces. This gap analysis was written before implementation; the current code and verification evidence are recorded in [BUILD_STATUS.md](BUILD_STATUS.md). The later 22-area product checklist is assessed in [maturity review](MATURITY_REVIEW.md), which separates absent features from unqualified implementation and scopes release priorities. Appendix A's `TBD` fields are template statuses, not evidence of failed features.

Security, backup, escalation, maintenance and inventory already exist in the baseline. The principal work is turning those requirements into executable software/integration contracts and adding the local product lifecycle.

## Missing product/engineering decisions

| Gap | Why it matters | New contract / requirement |
| --- | --- | --- |
| Local product/ownership boundary | Determines server/runtime, identities, data and administration | Installable Linux suite and locally operated dependencies; F-004 |
| Offline installation/update | Disconnected operations cannot fetch packages, UI assets or cloud identity | Signed bundles, trusted keys, qualified host profile and upgrade paths; F-036, F-045 |
| Node/site commissioning | Host/proxy readiness and approved network scope need verification | Preflight, enrollment, resource/health checks; F-037 |
| Workspace and privilege model | Separately managed domains need safe application access | RLS/scopes, note audiences and controlled administration; F-001–F-003 |
| Local identity/secrets | Core login/credential access must not require hosted services | Local OIDC/MFA/AD mapping and on-premises vault; F-003, F-010 |
| Local on-call/paging | External services cannot be assumed | Stored schedules, gateway acknowledgement and independent fallback; F-018 |
| Concrete operator product | Baseline lists capabilities without interaction design | Dense command center, evidence/detail and keyboard flows; F-005, F-040 |
| Event/data/API contract | Integrations need stable identity/state and permission semantics | Schema, receipts, composite relationships and OpenAPI; F-006, F-007 |
| Leased-worker correctness | Delayed workers can overwrite or repeat work after takeover | Generation fencing, ambiguous-side-effect repair; F-038 |
| Policy approval and preview | Rules can create noise or conceal faults | Immutable policy versions, exact diff and no-side-effect preview; F-039 |
| Real platform SLIs | A healthy dashboard or completed-job histogram can hide overdue work | Eligibility/denominators, deadline counters, burn-rate and independent probes; F-042 |
| Distribution trust/security assurance | Local deployment still faces artifact/browser/credential abuse | Threat model, negative tests and signed provenance; F-041 |
| Protected evidence lifecycle | Ordinary files/checksums do not establish provenance or holds | Protected manifests, custody/retention and restore/deletion ledger; F-044 |

## Baseline requirements needing engineering detail

Section references point to [the original specification](../enterprise_noc_complete_specification.md).

| Baseline | Reference | Implementation gap / requirement |
| --- | --- | --- |
| Service ownership and catalogue | 2.4 | Stable owner/scope/measurement policy; F-013 |
| Inventory and coverage | 5.4, 11 | Source identities, field provenance, reviewed gaps/lifecycle; F-012, F-014 |
| Alert engineering | 5.7–5.8 | Version, duration/hysteresis, resolver/routing and priority policy; F-015, F-039 |
| Self-monitoring/data quality | 5.10, 16.4 | Freshness, source gaps, processing/notification/storage lag; F-033, F-042 |
| Topology and impact | 6 | Redundancy-aware graph, explainable recommendation and unknown state; F-016, F-024 |
| Flow/performance/carriers | 7 | Local backends, privacy, qualified signals and supplier case links; F-023, F-027 |
| Event/incident lifecycle | 8 | Receipt/occurrence identity, disorder, closure evidence and concurrency; F-006, F-007, F-017 |
| Major incidents/escalation | 8.4–8.5 | Commander, stored schedules, human acknowledgement, fallback/cadence; F-018, F-019 |
| Problem/change/maintenance | 9–10 | Local ITSM authority/links and exact approved suppression/expiry; F-020, F-023 |
| Configuration/IPAM | 10.3, 11.3 | Protected backup/diff/restore, local NetBox conflicts; F-025, F-026 |
| Automation/AI | 12 | Isolated approved runner, local optional retrieval and evaluated recommendations; F-029, F-030 |
| Knowledge/handover | 3.5, 13.2 | Immutable versions/snapshots, acceptance, ownership/review; F-021, F-022 |
| Privileged access | 14.3 | Local bastion/gateway, target/action scope and session evidence; F-043 |
| Audit/security | 14 | Scoped identities, trust boundaries, protected audit and abuse tests; F-031, F-041 |
| HA/backup/continuity | 15 | Local failure domains, fencing/PITR, recovery order and actual objectives; F-032 |
| Data lifecycle/capacity | 16 | Workspace budgets, fairness, storage/retention math and hold rules; F-008, F-044 |
| Service reporting | 19, Appendix C | Missing/overlapping intervals, redundancy and policy versions; F-028 |
| Roadmap/acceptance | 22–23 | Dependency backlog, planned tests and stored release evidence; F-034, F-035 |

## Decisions that remain installation-specific

Confirm vendor/device/firmware mix, site/management network paths, existing NMS/IPAM/ITSM, virtualization/physical hosts, local directory/vault, paging hardware, storage/backup location, retention obligations and staffing. These are deployment choices, not reasons to leave the software's interfaces undefined.

Facilities, competency/training, supplier agreements and the broader 30-document governance set in section 27 need named operational owners. The software build package does not imply those records or the entire NOC operation are already complete.

## Priority

First prove local installation/identity and access boundaries. Then deliver durable monitoring-to-incident handling, local paging, freshness, maintenance, evidence and restore. Production requires signed offline updates, fenced HA and measured enterprise capacity. Add topology/diagnostics/automation only with qualified source data and explicit authority.

The requirement, roadmap and acceptance registers retain deferred baseline capabilities. Original requirements are not silently removed because the first release is narrower.
