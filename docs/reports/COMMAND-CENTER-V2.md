# Command Center V2, Obsidian Intelligence and repository repair

20 November 2026. Implementation is complete for the supported console and global
color system. Verification passes the declared component, schema and production-
build browser scopes. Installed/production operational qualification remains open.

## Architecture and audit

The application remains React 19/TypeScript/Vite with shared CSS layers, local
Inter/JetBrains Mono, lazy workspaces and URL-backed workspace/query/selection
state. Go/pgx/PostgreSQL owns operations; Telegraf/VictoriaMetrics and deterministic
log collection retain their existing boundaries. The Command Center reads the
existing authenticated summary. The existing snapshot/SSE mechanism invalidates
it, with the existing abortable background-aware fallback timer; no extra polling
architecture or dependencies were introduced.

Existing cursor queues, server search/sorting, saved/shared views, bulk-triage
journals, current-record reads, response cockpit, incident coordination, notes,
audience-filtered timeline and reviewed service relationships were reused.
Authorization, CSRF, membership/site scope, optimistic versions, audit and outbox
confirmation remain on the backend. Bounded snapshot arrays never supply global
health totals.

The audit found overlapping alert previews, a decorative posture strip, buried
queues/domains, generic idle investigation steps, mixed navigation grouping and
unqualified inventory-to-health assumptions. An outdated dashboard-directory
message also incorrectly described existing saved dashboards as unavailable.

## Result and modified areas

| Area | Files / behavior |
| --- | --- |
| Operational hierarchy | `frontend/src/CommandCenter.tsx`, `command-center.css`, `App.tsx`: eight evidence-defined counters, actual queue composition, incident/response/collection attention, infrastructure/services/coverage and recent response activity |
| Backend aggregates | `backend/internal/platform/command_center.go`, `command_estate.go`: full scoped attention totals, active incidents, unacknowledged critical alerts, monitoring failures, batched approved-check evidence and bounded estate projection |
| Truthful client contracts | `frontend/src/commandEstate.ts`, `commandSummary.ts`: count/denominator/row/scope validation, explicit legacy/overflow/unavailable states |
| Investigation | `InvestigationContext.tsx`, `InvestigationDetail.tsx`, `ResourceTable.tsx`: source clocks, affected infrastructure, recorded service context, occurrence clocks, evidence, timeline and contextual pivots; existing audited response actions/notes retained |
| Navigation | `navigation.ts`: all 34 existing destinations retained once under Command Center, Operations, Infrastructure, Observability, Service Intelligence and Knowledge & Governance; repeated overview tab strip removed |
| Global palette | `tokens.css`, shared/module CSS, `typography.css`, `favicon.svg`: Obsidian surfaces and exact semantic base hues, accessible foreground variants, module cues, shared chart/badge/button states and restrained cyan/teal interaction |
| Accessibility | `LoginScreen.tsx`, `OperatorPreferences.tsx`, `consolePreferences.ts`, `App.tsx`: visible text in control names, CSS-derived browser chrome and account-popover Escape preserving investigations; fleet checkbox/reflow corrected |
| API contract | `scripts/generate-openapi.py`, `agent_proof_openapi.py`, `api/openapi.json`: additive summary schema and truthful documentation of existing body-signed collector authentication |
| Regression evidence | Command Center/estate/navigation/component/browser tests and current-contract collector fixture helpers; existing negative qualification tests remain strict |

Incoming repository work extracted `ResourceTable` and `InvestigationDetail` from
`App.tsx` and moved metrics styling into its own stylesheet. The merge repair
preserves those modules and carries the local operational behavior into them.
Repeated top-level design-system rules were consolidated while preserving semantic
colors. All three conflict texts were removed; Git is no longer in a merge state.
Concurrent host-log and separately commissioned queue work were preserved.

## Data definitions and limitations

Health requires current event-fed availability within 300 seconds and a verified
enabled collector binding. Healthy additionally requires all approved periodic
checks current. Missing/stale/binding-incompatible evidence is unknown; recent
confirmed down/unreachable state is unavailable. Critical asset state and critical
alert severity are separate facts. Coverage is current checks divided by approved
expected checks; unprofiled assets remain separately visible, and an absent
expected-check denominator stays unknown.

Estate scans cap at 2,000 records per inventory collection, with batched check
observations and six metadata rows per domain. Overflow returns unavailable estate
aggregates, while full attention totals remain usable. This is a bounded synchronous
projection, not qualified large-estate capacity. Collector buckets use approved
Telegraf freshness budgets or 120 seconds. Heartbeat availability does not establish
telemetry completeness. Service state remains recorded context requiring service-
level validation and reviewed relationships; an empty queue never proves health.

Measured service availability, aggregate service coverage, complete dependency
blast radius, cross-family ingestion latency, failed jobs and configuration drift
are unavailable in this aggregate. Existing diagnostics and domain workspaces remain
accessible. Inventory, collector families or metrics were not fabricated.

## Executed verification

Environment: this Debian workstation, Node 24.16.0, Go 1.26.10, PostgreSQL 17
standalone/schema tests and local Chrome 157. Browser data is explicitly labeled
fixture data; it does not certify actual identity, RLS, fleet or production use.

| Check | Actual result |
| --- | --- |
| Frontend type check and production build | PASS |
| Frontend components | 288 PASS, zero failures/skips; includes concurrent queue helper regressions |
| Global palette lint | 184 dark/light contrast checks PASS; no component color literals, exported icon matches source tokens |
| Typography/font packaging | PASS; 21 local WOFF2 integrity/license checks and production byte identity |
| Full merged backend tests | 3,001 PASS, 90 explicit external prerequisite skips, command exit 0 |
| Backend vet and all command builds | PASS |
| Python integration/schema suite | 447 run, 311 PASS, 136 explicit prerequisite skips, zero failures |
| Frozen production-build browser scenarios | 80 PASS, zero failures/skips; 34 route IDs, mobile/desktop, both-theme loading, enlarged text, populated queue, selection, saved/shared behavior, authorization and SSE lifecycle |
| Git conflict/diff checks | No remaining merge markers or unmerged paths; whitespace checks PASS |

Initial failed runs are retained. They exposed inherited layout displacement, the
idle inspector, preference-control labels/popover cancellation, a fleet checkbox
expanding beyond its column, stale fixture schema declarations and incomplete
signed-endpoint metadata. Two development-browser runs were interrupted by source
reloads during concurrent merge/editing; the frozen production run passes.

Historical monitoring-loop JSON remains unchanged. Only explicitly synthetic unit
fixture input adapts its database declaration to the current schema (42); this is
not an executed SQL result. Negative tests still reject skipped/incomplete labs,
old or malformed ledgers, weakened role/reviewer evidence and production claims.
Signed collector POSTs are documented as Ed25519 envelopes over TLS 1.3 with a
closed request schema and explicit authentication extension. They do not accept
operator cookie credentials; all session-based workspace mutations retain CSRF.
No runtime authentication control was changed to obtain passing tests.

Evidence: [source/results manifest](../../artifacts/command-center-v2/evidence/manifest.json),
[logs](../../artifacts/command-center-v2/evidence/),
[plans](../plans/COMMAND-CENTER-V2.md),
[color plan](../plans/OBSIDIAN-COLOR-SYSTEM.md), ADR-046.

## Screenshots

Comparable empty/legacy-summary browser fixtures at 1920px:
[before dark](../../artifacts/command-center-v2/screens/before-dark-1920.png),
[after dark](../../artifacts/command-center-v2/screens/after-empty-dark-1920.png),
[before light](../../artifacts/command-center-v2/screens/before-light-1920.png),
[after light](../../artifacts/command-center-v2/screens/after-empty-light-1920.png).
Populated labeled fixtures:
[1600px](../../artifacts/command-center-v2/screens/after-populated-dark-1600.png),
[1920px](../../artifacts/command-center-v2/screens/after-populated-dark-1920.png),
[mobile](../../artifacts/command-center-v2/screens/after-populated-dark-390.png).

## Completion and next action

Supported Command Center and Obsidian implementation: IMPLEMENTED. Declared
verification: PASSED. Qualification: UNQUALIFIED for installed/production use.
No deployment or execution of incoming migrations 41–42 was performed by this
work. Missing measurements and the synchronous estate budget remain explicit.

Next: operator acceptance using representative permitted installed assets,
collectors, services and incidents, with backend authorization and actual source
freshness. Separately commissioned queue improvements may continue after merge
handoff; unchanged module KPI labels based on bounded snapshots need their own
review and are not estate-health qualification.
