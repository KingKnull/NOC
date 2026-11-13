# Operator experience

Status: proposed v0.2 · 3 November 2026

## Operator outcomes

The shift lead needs to see which services need attention, which incidents lack ownership and which promises are due next. An operator needs to validate a signal, understand its source/freshness, assign impact, coordinate a response and preserve evidence without moving through unrelated tools.

The primary workspace is a command center with a stable navigation shell, a dense actionable queue and a contextual investigation panel. Charts support a specific investigation; they do not displace incident ownership, stale collectors or escalation deadlines.

## Information architecture

| Area | Main operator questions |
| --- | --- |
| Operations | What needs attention now? Who owns it? What is overdue? |
| Alerts | What was observed? Is it current? Is this a duplicate, symptom or separate occurrence? |
| Incidents | What is affected? What was tried? Who acts next? What proves restoration? |
| Estate | What assets/services/sites are covered? What is unknown or unsupported? |
| Maintenance | What exact scope is approved? When does suppression expire? |
| Knowledge and handover | What guidance applies? What commitments survive the shift? |
| Evidence and reports | What do measurements show and which policy/source produced them? |
| Local platform | Are nodes, collectors, storage, identity, paging and backups usable? |

Show active workspace, operating timezone, current role and connection state persistently. Opening an authorized record in another workspace requires an explicit workspace change and fresh permission check. Restricted notes/actions never appear merely because a user guesses a route.

## Command center layout

Use a narrow persistent navigation area, a service-impact/commitment strip, the main queue and a resizable detail panel. At smaller widths, the investigation panel becomes an accessible route/dialog. Keep queue filters and selected record in the URL so refresh and deep linking preserve context.

The impact strip displays observed service health/uncertainty, open major incidents, oldest unacknowledged alert, stale collectors and due communications. Each value links to its underlying authorized records and explains its source/time. Unknown health is an explicit label.

Queue columns: technical severity, actionable/acknowledgement state, service or unassigned impact, site/asset, summary, owner, occurrence age, last observation and next deadline. Default sorting prioritizes actionable impact and overdue ownership; allow explicit reversible user sorting. Stable row identity is the alert occurrence, not its position.

## Investigation panel

Organize detail as impact/ownership, observation/evidence, timeline, related service/assets, routing/maintenance and approved actions. Show source version, occurrence ID, applied policy, freshness and any uncertainty. Distinguish observed facts, operator assessment and correlation recommendation.

Use one clearly labeled primary action appropriate to state, such as acknowledge, assign or create incident. Restoration and closure are distinct actions with required evidence. Policy and maintenance approvals show scope/version/diff. Approved diagnostics in v1 display privilege, target, session recording and stop conditions before execution.

## Keyboard and action rules

- Provide a discoverable command palette and consistent keyboard navigation. Shortcuts do not bypass permission or approval checks.
- Acknowledge/assign the selected explicit records; bulk work shows count/scope and per-record results. Live arrivals are never silently added to an existing selection.
- Keep focus stable when new events arrive, and announce significant status changes without reading every incoming row.
- Saved views store query definitions; scope is rechecked at execution. Shared views cannot expose unauthorized counts or filter facets.
- Mutations show server-confirmed result. Optimistic display must not claim a successful page, approval or closure before commit.
- Concurrent edits show conflict and current version; do not silently overwrite another operator's decision.
- Dangerous or privileged actions use concrete target/scope/risk review. Ordinary triage remains fast without repetitive confirmations.

## Visual system

Use a restrained graphite interface with clear text hierarchy, cyan for navigation/selection, amber for warnings and distinct critical/error treatment. Always pair color with label/icon/state. The console bundles Inter and JetBrains Mono locally for consistent disconnected rendering, with Cairo as the documented Arabic fallback while IBM Plex Sans Arabic remains unavailable. See [the typography implementation](TYPOGRAPHY.md). Operators can choose dark/light presentation, comfortable/compact table density and an RTL layout foundation; translation coverage and formal locale qualification remain separate work.

Keep compact tables readable, with adequate row targets, adjustable density, tabular numbers and visible focus. Charts label units, interval, source and missing periods. A dark command-center theme and optional light theme must meet reviewed contrast; do not assume a palette passes accessibility without measurement.

Target WCAG 2.2 AA: keyboard access, semantic table/form/dialog behavior, screen-reader names, contrast, reduced motion and usable zoom/reflow. Operator browser assets/fonts/icons work locally without CDN access.

## State vocabulary

| State | Required presentation |
| --- | --- |
| Loading | Preserve layout; distinguish initial load from background refresh |
| Empty | Explain no matches versus no monitored coverage; offer permitted next action |
| Unknown | Explain missing validated signal, owner or coverage |
| Stale/disconnected | Last successful update/time, affected source and safe retry/resync |
| Suppressed | Exact reason, scope, approver/policy and absolute expiry |
| Conflicting | Current version and a deliberate reconcile action |
| Partial failure | Per-record outcome, successful changes and retryable remaining work |
| Unauthorized | Safe access message without disclosing hidden records |
| Degraded platform | Which local dependencies/workflows are affected and continuity guidance |

## Performance and usability acceptance

Use server-side keyset pagination, indexed bounded search, virtualization and debounced live invalidation. Retain a bounded client cache rather than loading every retained event. Heavy exports run as jobs. Default to one stream per tab with connection limits and clear resync.

Test with the enterprise dataset and a rapid event stream. Target first usable queue within 2 seconds on the agreed local workstation/network after authentication, excluding unsupported hardware; ordinary server list p95 remains below 1 second. Record client render latency, long tasks, memory growth and response freshness.

Run scenario-based review with L1/L2/shift leads: locate a critical fault, assess stale evidence, create/assign an incident, inspect scoped maintenance, validate restoration and accept a handover. Measure completion errors and time against the organization's current workflow. No decorative scoring substitutes for these results.
