# AETHER ATLAS production blueprint

Status: proposed v0.2 · 3 November 2026

## Product standard

AETHER ATLAS, the **Infrastructure Intelligence Platform**, is a locally installed operational platform with one coherent console and explicit ownership of every signal, action and recovery procedure. **See Everything. Understand Everything. Control Everything.** An operator should quickly establish what failed, which services may be affected, who owns the response, what evidence is trustworthy and what action is permitted.

Quality is demonstrated through correct behavior during failures, clear operator decisions and repeatable local installation/recovery. The system must remain useful with internet egress blocked, expose uncertainty instead of presenting missing data as healthy, and preserve evidence of actions and service restoration.

## Architectural commitments

- Local identity, secrets, telemetry, schedules, evidence and administration are part of the supported deployment. Optional external integrations never become accidental core dependencies.
- The operating organization owns infrastructure and data. Workspaces separate management domains within its installation.
- Accepted events are durable; repeated delivery does not duplicate state; delayed recovery cannot resolve a newer occurrence.
- A stale worker cannot commit after lease takeover. Network side effects use stable IDs and explicit ambiguous-result repair.
- Maintenance has absolute expiry enforced at decision time, not only by a timer job.
- Service health and impact retain source, freshness, policy version and uncertainty. A component fault is evidence, not automatic proof of service downtime.
- Operator actions, policy versions, approvals and evidence are auditable. UI hiding is not a permission boundary.
- Offline bundles and supported host profiles make installation, upgrades, rollback and recovery reproducible.

## Quality gates and traceability

| Capability | Requirement | Build task | Acceptance evidence | Gate |
| --- | --- | --- | --- | --- |
| Workspace-safe access | F-001, F-003 | B-03–B-05 | AC-01–AC-04 | Foundation |
| Durable occurrence processing | F-006, F-007, F-038 | B-06–B-08, B-23 | AC-05–AC-08, AC-25 | Pilot |
| Local/site connector integrity | F-010, F-011, F-037 | B-06, B-08, B-22 | AC-10, AC-23, AC-28 | Pilot |
| Local coordination and handover | F-017–F-022 | B-10, B-12–B-14 | AC-11–AC-13, AC-16, AC-29 | Pilot |
| Policy expiry and preview | F-020, F-039 | B-13, B-24 | AC-26, AC-27, AC-32 | Pilot/v1 |
| Fast accountable operator workspace | F-005, F-040 | B-09, B-25 | AC-22, AC-34 | Pilot/v1 |
| Offline installation and updates | F-034, F-036, F-045 | B-21, B-29, B-30 | AC-21, AC-30, AC-35 | Production |
| Trust boundaries and abuse defense | F-041 | B-26 | AC-01–AC-05, AC-31 | Foundation/Production |
| Local reliability and recoverability | F-032, F-033, F-042 | B-17, B-20, B-27 | AC-18–AC-20, AC-33 | Production |
| Protected evidence and local portability | F-031, F-044, F-045 | B-28–B-30 | AC-17, AC-19, AC-36 | Production |

Detailed requirements, tasks and tests are authoritative in their respective registers. A gate passes only with stored evidence on the supported environment; a document or simulated happy path alone does not pass it.

## Supported operation levels

| Level | Required operational proof |
| --- | --- |
| Foundation | Local bootstrap, identity, workspace isolation, audit and receipt correctness |
| Pilot | Representative devices, real local notification/acknowledgement, maintenance, freshness, handover, backup restore and offline daily work |
| Production | Qualified hardware/topology, full enterprise load, fenced failover/PITR, protected evidence and signed offline install/update/rollback |
| v1 | Explainable topology/IPAM, configuration restore, approved sessions, selected telemetry and validated local ITSM/SLO integration |
| v2 | Deterministic isolated approved remediation, execution evidence and verified rollback; AI scope retired under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) |

The pilot can have a declared bounded topology. Production cannot claim site/host independence before power, network, storage, identity and paging dependencies have been exercised.

## Product priorities

Make the command center useful to the shift lead and the alert/incident workspace fast for operators. Put service impact, ownership, freshness and next commitments ahead of decorative charts. Keep installation and platform-health functions accessible to authorized local administrators.

Invest first in detection correctness, local operations, evidence and recoverability. Add topology and advanced analytics when data quality supports them. Every new tool needs an authoritative role, operating owner, support matrix, storage budget and documented failure behavior.

## Definition of production readiness

The release manifest identifies exact artifacts and compatibility. Named owners can install and restore it without internet, exercise its isolation boundaries, detect and route representative outages, explain its service measurements and operate its upgrade/continuity procedures. The acceptance register records measured performance and open operational exceptions with expiry. No isolation, accepted-event-loss or critical-paging defect remains unresolved at launch.
