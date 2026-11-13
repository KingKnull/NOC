# Operations templates

Status: proposed v0.2 · 3 November 2026

Complete these locally with approved values and named owners. Every record has workspace/scope, owner, version, approval state, last review and evidence. These templates start the original specification's broader governance set; staffing/facilities/training/supplier documents still need accountable owners.

## Installation and support scope

```text
Deployment ID / release / host profile / installation evidence:
Organization / accountable NOC owner / platform owner:
Workspaces/sites and supported service/device/vendor scope:
Monitoring-only versus permitted operational control:
Coverage hours, staffing, competency and engineering availability:
Local network/DNS/NTP/CA/identity/vault dependencies:
Collector/NMS versions, management paths and credential authority:
Local paging/on-call routes, acknowledgement and independent fallback:
Storage, retention/hold, backup locations and recovery/key custody:
Offline release media, signing trust and base-OS patching owner:
Known gaps/exceptions, owner/approval/expiry:
Activation and production acceptance references:
```

## Service catalogue

```text
Workspace / service ID / name:
Business/technical owner / resolver team:
Sites/users/criticality/support hours:
Required components, redundant paths and external/internal dependencies:
Approved service probes, source location and freshness:
Availability/SLI formula, measurement policy/version and unknown treatment:
Maintenance/exclusion policy:
Recovery priority / RTO / RPO:
Paging/escalation, supplier/carrier cases and runbooks:
Coverage/acceptance evidence / next review:
```

## Coverage and device qualification

| Workspace/site/asset/service | Owner | Device/firmware/profile | Expected signal/interval/freshness | Last tested | Gap/action owner | Evidence |
| --- | --- | --- | --- | --- | --- | --- |
| `<scope>` | `<person/team>` | `<qualified versions>` | `<approved checks>` | `<UTC>` | `<gap/owner>` | `<reference>` |

Include lifecycle/configuration-backup status and source provenance. Unknown ownership or missing checks are gaps. A general SNMP response does not validate routing, redundancy, VPN or wireless health.

## Alert and policy record

```text
Workspace / policy ID / immutable version / owner/reviewer:
Source/version, stable condition and occurrence mapping:
Approved scope, threshold/duration/hysteresis and recovery:
Technical severity / business impact/urgency rule / resolver:
Freshness/gap policy:
Dedup/grouping and explainable dependency behavior:
Exact suppression/maintenance scope and absolute bounds:
Local notification/ack deadline/fallback and schedule reference:
Runbook / approved diagnostic risk and authority:
Bounded preview results/limitations / distinct approval / activation:
Firing/recovery/disorder/duplicate/stale acceptance evidence:
Last/next review:
```

## Incident/major incident

```text
Workspace / incident / linked occurrences/services:
Impact, priority/urgency and observed/estimated detection time:
Acknowledgement / owner/resolver / major commander:
Trusted observations, freshness, evidence and uncertainty:
Timeline, decisions, workstreams and permitted actions:
Audience: operational or restricted:
Communications lead / recipients / next promised update:
Supplier/carrier/ITSM/change/problem references:
Restoration time/validation, workaround and remaining risk:
Resolution summary / closure code/owner:
Confirmed/probable/unknown cause:
Corrective actions, owners, due dates and verification:
```

## Local escalation/on-call

| Priority/trigger | Responsible schedule/team | Human ack target | Functional escalation | Update owner/cadence | Independent fallback |
| --- | --- | --- | --- | --- | --- |
| P1 major outage | `<local roster>` | `<approved>` | `<L2/L3/carrier>` | `<commander/cadence>` | `<separate path>` |
| P2 degradation | `<roster>` | `<approved>` | `<resolver>` | `<owner/cadence>` | `<path>` |
| P3 limited impact | `<queue/roster>` | `<approved>` | `<policy>` | `<policy>` | `<policy>` |
| P4 minor/informational | `<queue>` | `<policy>` | `<policy>` | `<policy>` | `<policy>` |

Record timezone, rotation, holiday/override precedence, uncovered-period escalation, last contact/gateway test and carrier/voice/internal hardware dependencies. Validate DST and the next coverage window. Gateway acceptance is not human acknowledgement.

## Maintenance/change

```text
Workspace / change / category / reason:
Requester/implementer / distinct authorized approver:
Exact assets/services/operational rules in scope:
UTC start/end and displayed operating timezone:
Risk/impact, pre-change baseline and communications:
Implementation, validation, timeout/stop and rollback:
SOC/security handoff or separately approved exception:
Approval/cancellation/expiry evidence and active-fault re-evaluation:
Result/incidents/follow-up owner:
```

## Runbook

```text
Workspace/reusable scope / ID/title/version:
Owner/reviewer/review date / applicable services/profiles:
Purpose, prerequisites and minimum access:
Risk: read-only/reversible/service-impacting/high risk:
Diagnostic steps/expected evidence and decision points:
Approved action, required authority and exact target:
Timeout/stop conditions and escalation:
Rollback/alternative recovery and validation:
Evidence to attach / last test result:
```

Pilot runbooks provide guidance. v1 sessions/v2 execution require their separately accepted target/privilege/approval/recording contracts.

## Handover

```text
Workspace / shift bounds/timezone / outgoing/incoming owner:
Open priority incidents and next commitments:
Unacknowledged/suppressed/stale alerts and collector gaps:
Degraded services/workarounds/risks:
Active maintenance/change expiry and pending approvals:
Supplier/carrier cases and promised communications:
Platform/identity/paging/storage issues and continuity state:
Next actions, named owners and deadlines:
Immutable snapshot time / incoming acceptance:
```

## Recovery and security handoff

```text
Deployment/workspace / incident / recovery or SOC owner:
Failure/security reason, observed scope and preserved evidence:
Independent communications and containment authority:
Approved recovery point / fenced writers/gateways:
Local DNS/time/CA/identity/vault/database/evidence dependencies:
Key/media custody and restore/deletion-revocation checks:
Upstream/current-fault and ambiguous-notification reconciliation:
Validation and actual RPO/RTO/lost-data window:
SOC/NOC responsibilities, communications and next update:
Corrective actions and reviewed acceptance evidence:
```

## Ownership and exceptions

| Activity | Accountable role | Responsible delivery |
| --- | --- | --- |
| Scope/service acceptance | Service owner | NOC lead/engineers |
| Coverage/alert quality | Monitoring owner | Network/integration engineers |
| Incidents and local paging | NOC lead/commander | Operators/resolvers |
| Production changes/diagnostics | Authorized engineering owner | Approved implementer |
| Identity/secrets/privileged access | Security owner | Identity/platform administrators |
| Local installs/HA/backups/recovery | Platform service owner | Platform engineers |
| Staffing/training/continuity | NOC manager | Shift leads and specialists |
| Security response | SOC owner | SOC with coordinated NOC actions |

| Exception/scope | Missing requirement/risk | Impact/control | Named owner | Approval/expiry | Evidence/closure |
| --- | --- | --- | --- | --- | --- |
| `<ID/scope>` | `<gap>` | `<control>` | `<person>` | `<approved date>` | `<reference>` |

Deferred v1/v2 work is tracked separately from a pilot operating exception. Staffing/authorization matrices use actual coverage hours, workload and competency as specified in original sections 3.4–3.6. No unresolved isolation, accepted-data-loss or broken critical paging control passes production sign-off.
