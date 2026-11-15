# Dashboard UI/UX audit and execution

Date: 15 November 2026. Task: **DASH-UI-001**. Scope: all console destinations and existing dashboard surfaces, missing dashboard inventory, and execution of the available-data improvements below. This report supports the existing task/feature registries; it does not replace them.

## Outcome and evidence boundaries

The executed increment adds a fixed dashboard directory and focused service, collection, response and infrastructure views. The roadmap/code recheck below keeps all five destinations under Command center, preserving eight primary modes. Custom dashboard definitions, governed widgets and several domain measurement pipelines are still missing.

Source baseline: `2e8ef8c`, with existing operator/log/Sentinel workspace changes preserved. Individual source identities in the evidence manifests distinguish each verification increment from this revision and from concurrent work. Stack: React 19, TypeScript, Vite, existing local fonts and semantic design tokens. No framework, storage, API, identity or dependency replacement. Product remains AI-free.

Source inspection covers navigation, App, CommandCenter, OperationsWallboard, LogIntelligence, MetricExplorer, InfrastructureMetrics, OperationalPanels, incident closure, service, collector, Sentinel, discovery, network/flow investigation and the capability catalogue. Browser audit exercises every permitted top-level destination at desktop and mobile widths with explicitly labeled development fixtures and unavailable-source responses. Existing browser regressions cover populated logs, metrics, incidents, queues, replay and permissions. Screenshots establish visual behavior in fixtures, not installed collection, RLS, recovery, capacity or production qualification.

## Pre-execution baseline: existing screens and dashboard coverage

This table records the initial inspection, before the available-data increment. Service, collection and response overviews and the dedicated infrastructure entry are now implemented as described in the execution ledger and roadmap crosswalk. Broader measurement and qualification limits remain open.

| Area / destinations | Existing UI and data | UX finding / limit |
| --- | --- | --- |
| Command center (`overview`) | Ranked faults, ownership, paging deadlines, collector gaps, major response, service review, recent updates; scoped `/command-center` | Good action hierarchy. Missing groups incorrectly default to zero; freshness and response validation lag the wallboard. |
| Operations wallboard | Fullscreen modal, six attention groups, freshness, connection status, session/access errors | Present despite legacy UI-010 “missing” text. Fixed display does not complete custom definitions or dedicated display-session acceptance. |
| Alert queue | Search, severity/acknowledgement filters, rule-health summaries, personal/shared views, versioned bulk triage | Useful investigation surface; rule/evaluation health is not estate health. |
| Incidents | Closure summary, filters, templates, major command, response cockpit, outcomes and workstreams | Partial incident performance dashboard; current closure clocks are separate from verified restoration and outage duration. |
| Services | Catalogue, component relationships, diagnostic context and assigned ownership | No dedicated service overview; configured relationships do not establish complete topology or blast radius. |
| Asset inventory | Asset queue, monitoring coverage and per-asset diagnostics; CPU/memory grid/table above queue | Two different operator tasks share a long page. A dedicated metrics destination can reuse the current component without removing the existing entry. |
| Discovery review | Reviewed candidates, inventory batches and bounded discovery tooling | Inventory workflow exists; automatic topology/history, IPAM/VLAN/DNS/DHCP dashboards do not. |
| Metric explorer | Collector picker, scoped historical queries, exact units, series, chart and readings table | Evidence-aware explorer exists. Broad prebuilt infrastructure packs, persisted metric panels and saved multi-panel definitions remain absent. |
| Log Intelligence | Dashboard, explorer, sources, rules, saved searches and investigation; query histogram/fields/columns | Dashboard exists, but entry opens explorer. Hourly analytics and installation spool usage have distinct scope; restricted users must retain explicit unavailable states. |
| Shift handover | Owned handover records and frozen incident/problem context | Workflow exists; no separate shift workload/commitment dashboard. |
| Paging outbox, on-call coverage, paging routes | Delivery/acknowledgement evidence, reconciliation, calendar and approved routes | Controls exist across three destinations; no dedicated response overview. Queue records cannot prove human delivery or coverage. |
| Maintenance | Approved maintenance records and suppression scope | Queue exists; no estate change/maintenance timeline dashboard or general change-management subsystem. |
| Runbooks, problems & known errors | Versioned guidance, investigations, cause confidence, corrective commitments | Operational knowledge exists; automated execution and measured runbook effectiveness are separate gaps. |
| Collectors & integrations | Collector evidence/configuration, replay/backout/repair, native Sentinel fleet, discovery controls | Detailed controls exist. No concise collection-gap overview. Native contact is not metric/log/software/FIM coverage. |
| Monitoring templates, classification policies | Versioned definitions, approved bindings, policy previews/backtests | Governance controls exist; dashboard must link to these rather than add alternate mutation controls. |
| Evidence reports | Incident opening, human acknowledgement, approved outcomes, current observation coverage; audited CSV | Useful scoped reports; SLA, SLO/error budgets and general capacity reports require missing measurement contracts. |
| Event quarantine, audit trail, evidence retention | Reconciliation and governed evidence controls | Operational queues exist; no security posture/vulnerability/compliance score dashboard. Scores need defined evidence and integrations. |
| Workspace lifecycle | Activation/suspension/archive controls, blockers and retention | Administration exists; retain current authority, optimistic versions and approval boundaries. |
| Local platform | Dependency/configuration cards and worker/backlog evidence | Installation cards can show literal “undefined” for absent fields. This is not HA or independent watchdog qualification. |

## UI/UX findings and priority

These are task execution priorities; catalogue release priorities retain their existing meanings.

| ID | Priority | Finding | Execution / acceptance |
| --- | --- | --- | --- |
| DUX-01 | First | Dashboards scattered across operational queues and Administration | Add a dashboard directory with real destinations and a wallboard action; reachable from sidebar, palette, URL and keyboard. |
| DUX-02 | First | Missing command groups are rendered as zero and can imply a clean queue | Missing categories show “Unavailable”/a dash; only a returned valid zero is an empty queue. Validate foreign/malformed summaries and fence requests to current authority. |
| DUX-03 | First | Command center lacks its own aging/disconnected snapshot disclosure | Show snapshot age/clock uncertainty separately from the live update stream; retain explicit suspended/archived semantics. |
| DUX-04 | First | No focused service, collection or response overview | Compose scoped backend attention groups and full snapshot collection counts, with bounded record lists and actionable links. Never derive healthy percentages, uptime, coverage or SLA from inventory counts. |
| DUX-05 | Next | Metrics and asset administration share one long screen | Expose the existing CPU/memory grid/table as a dedicated infrastructure metrics destination; preserve the asset-page entry and query/units/error behavior. |
| DUX-06 | Next | Installation cards can display “undefined” | Absent fields show “Unknown”; data-load errors remain visible. |
| DUX-07 | Verify | Responsive navigation, chart/table overflow, keyboard focus and contrasting status cues | Test 320/390px, tablet RTL, desktop, both themes and reduced motion; retain independent table scrolling. |
| DUX-08 | Follow-up | Inconsistent dashboard interval/scope conventions | Current sources have different semantics: attention “as of now”, metrics 15-minute query, logs last-hour analytics, explicit UTC report intervals. Display those semantics; future universal filters require query contracts. |
| DUX-09 | Follow-up | Custom layouts, saved panels and viewer display sessions absent | Keep UI-008/UI-009 and full UI-010 acceptance open; dashboard directory is not a widget editor. |
| DUX-10 | Follow-up | English-only labels despite existing RTL/layout and Arabic fonts | UI-015 translation lifecycle remains missing; RTL smoke tests do not establish Arabic localization. |

## Pre-execution baseline: missing dashboards and backend prerequisites

“Missing” here describes a dedicated operational dashboard, not necessarily the whole module. Source presence and catalogue implementation/qualification remain independent.

| Dashboard | Current readiness | Existing feature anchors / prerequisites | Execution decision |
| --- | --- | --- | --- |
| Dashboard directory | Existing views can be linked immediately | UI-008/UI-009 remain distinct | Execute fixed directory now. |
| Service overview | Recorded service count and bounded down/degraded/unknown attention available | INT-002/INT-005/INT-008; INT-009/INT-010/INT-011/INT-013 for availability/objectives/budgets/history | Execute recorded-context overview now; omit invented availability. |
| Collection health | Scoped connector/assets counts and stale/unseen attention available | TEL-003/TEL-005, INTEG-014; actual source evidence | Execute gap overview now; disk/queue/store health stays in existing detailed panels. |
| Response overview | Unowned faults, acknowledgement queues, failed pages, major incidents available | Existing paging/on-call/incident endpoints | Execute recorded response overview now; no delivery or acknowledgement inference. |
| Dedicated infrastructure metrics | Verified Linux Telegraf CPU/memory grid/table already implemented | Existing telemetry and field contracts | Execute dedicated entry now; unsupported collectors stay explicit. |
| Custom dashboard editor / saved widgets | No dashboard definition or widget schema/query budget lifecycle | UI-008 → UI-009/UI-007; UI-009 → INTEG-007 | Remains missing; needs governed schemas, bounds, persistence, authorization and ADR review. |
| Network topology / redundancy / path health | Discovery and individual protocol diagnostics exist; estate graph absent | NET-007/NET-008/NET-009; reviewed graph and freshness | Backend prerequisite; no decorative topology. |
| Network bandwidth / interface / wireless / firewall | Network/flow investigation exists; not a complete live estate dashboard | MON-009/MON-012/MON-013, approved SNMP/flow identities and counter/reset semantics | Integrate supported monitoring packs and complete-history queries first. |
| IPAM, VLAN, DNS/DHCP | Asset identity is not authoritative IP allocation/DNS/DHCP state | NET-016, declared address/VLAN/configuration sources | Missing operational models and source synchronization. |
| SLI/SLO, error budget and historical SLA | Recorded response reports are not service-level measurements | INT-009–INT-013, REP-002–REP-004; service windows, exclusions, numerator/denominator | Implement measurement contracts before dashboard. |
| Capacity / saturation / trends | Current CPU/memory and per-collector admission evidence exist; no fleet trend/forecast | REP-016–REP-020, TEL-005, DEP-019; retained utilization/saturation/errors and declared workloads | Missing aggregation and statistical capacity contract; no ML forecasting. |
| Applications/APM/traces | No distributed trace pipeline; generic metric explorer is not APM | TEL-012/TEL-016; instrumentation/correlation/retention design | Missing backend/instrumentation. |
| Synthetic user journeys and location comparison | Synthetic foundations partial; broad location qualification open | MON-032, independently configured probes and outcome history | Requires real probe coverage and comparison queries. |
| Database, container and virtualization | Generic telemetry may be queryable; dedicated supported packs are incomplete | MON-028/MON-029 and actual hypervisor/DB interfaces | Requires approved metric/schema packs and supported-estate evidence. |
| Backup, disaster recovery and recovery verification | Installation backup configuration and SQL evidence exist | MON-015, CFG-008, DEP-009/DEP-010/DEP-011/DEP-013 | Requires actual backup runs, independent restore verification and multi-store/key reconciliation. |
| Security posture, vulnerability, compliance/access | Sentinel FIM/software and audit controls exist; posture aggregation absent | Current FIM/software evidence, vulnerability integrations, security/audience policy | Do not infer clean security from no changes/findings. |
| Certificates / environmental / hardware | Some detailed protocol/native certificate evidence exists | MON-018/MON-017, real PKI/sensor/hardware identities | Requires supported sources, expiry/severity rules and measured freshness. |
| Changes / maintenance / automation effectiveness | Maintenance, runbooks and problems exist; broader change/execution evidence absent | Current maintenance/problem/runbook records; governed execution/change history | Missing cross-module measurement and general change model. |
| Multi-site executive/customer portal | Current workspace/site RBAC exists; separate audience portal does not | UI-019/UI-020, SEC-001; reviewed audience isolation and complete aggregation | Future governed audience views; no tenant-global client aggregation. |
| Full platform reliability / HA watchdog | Local dependency/work queue cards exist | DEP-007/DEP-017/DEP-019 and actual store/worker/watchdog evidence | Dedicated enterprise assurance remains unqualified. |

## Execution plan

Implementation starts only after this report and plan are written, as requested.

1. Add a fixed **Dashboard directory**, plus **Service overview**, **Collection health**, **Response overview** and **Infrastructure metrics** destinations under **Command center**. Preserve eight primary modes, existing destinations and URL/history behavior. The initial ninth-mode implementation was corrected during the roadmap/code recheck below.
2. Share bounded command-summary reading/validation and freshness presentation between the command center and new overviews. Validate workspace, renderable metadata, counts and group kinds; abort obsolete reads and invalidate current-authority transitions. Missing categories remain unavailable.
3. Use backend full-count fields for registered assets/services/connectors, and server-ranked groups for attention. Do not aggregate the snapshot's bounded entity arrays into estate totals. Each panel states its observation scope/clock, shows bounded-list disclosures and navigates to authorized records/queues.
4. Keep existing operational typography, dark/light tokens, semantic status colors, logical-direction layout and reduced-motion support. Signature: a clear “choose the operational question” dashboard directory followed by evidence-stamped attention panels and direct investigation actions.
5. Correct missing installation field labels. Run type checking, component regressions, build and browser/axe/reflow checks. Save screenshots and real command outcomes; update task, backlog, build-status and project-status records.

No API/schema migration, dependency adoption, production deployment or live infrastructure change is required. New overview data uses current read authorization; all mutations remain in existing backend-authorized workflows. Missing domain dashboards stay explicit work with their backend prerequisites, rather than rendering empty operational claims.

## Internet references consulted

Reviewed on 15 November 2026 for information architecture and accessibility, not component copying or product dependencies:

- [Grafana dashboard best practices](https://grafana.com/docs/grafana/latest/visualizations/dashboards/build-dashboards/best-practices/): audience/question hierarchy, resource USE and service RED/golden-signal organization, related dashboard navigation. Only metrics actually supplied by AETHER can be displayed.
- [Google SRE: Monitoring Distributed Systems](https://sre.google/sre-book/monitoring-distributed-systems/): distinguish symptoms, monitoring measurements and dashboard response context; expose latency/traffic/errors/saturation when instrumentation exists.
- [WCAG 2.2](https://www.w3.org/TR/WCAG22/), [target size minimum](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum), [status messages](https://www.w3.org/WAI/WCAG21/Understanding/status-messages): keyboard/reflow/focus, 24px minimum with defined exceptions; use 44px primary operational targets as a stronger project design choice. Automated axe checks do not establish full WCAG conformance.

No targeted component inspiration was needed; implementation reuses the repository's components and design tokens.

## Verification and execution ledger

Before execution: frontend type check **PASSED**; component suite **201 passed, 0 failed, 0 skipped**. Initial browser startup failed inside the sandbox. The approved browser run reached Chrome but **44 tests failed before page creation** because video recording required missing Playwright ffmpeg. A single-test retry confirmed the same prerequisite. The dedicated audit configuration preserves screenshots/traces and disables optional video; the ordinary configuration remains unchanged.

Final implementation outcomes, screenshot identities and verification are recorded below after execution. All claims apply to their declared fixture/component scope. Installed/production identity, RLS, collectors/stores, capacity, failover and recovery are not qualified by this audit.

### Executed result

Implementation: **IMPLEMENTED** for the fixed-directory/available-data dashboard increment. Verification: **PASSED** for the declared frontend/component/browser scope. Qualification: **UNQUALIFIED** for installed/production behavior. Blocker: **NONE** for this increment; missing domain dashboards retain the prerequisites above.

The initial increment shipped a ninth Dashboards navigation mode and five URL/history/palette destinations: dashboard directory, service overview, collection health, response overview and infrastructure metrics. The roadmap recheck corrected the primary-mode placement under Command center; all destinations remain. The directory links ten actual console destinations plus the existing wallboard; its links remain usable when attention data cannot load. Service/collection summaries use full permitted inventory counts, not the 200-row snapshot arrays. Attention panels preserve server totals, show at most four ranked records and open canonical investigation/queue routes. The dedicated infrastructure destination reuses the verified grid/table and retains the existing asset-page entry.

Command center and overviews now share scoped summary validation, abort handling, browser foreground/online polling and explicit snapshot freshness. Missing categories stay unavailable. Foreign site/workspace, malformed counts and unexpected record kinds fail closed. A manual Refresh forces priorities/platform/infrastructure reads even when the snapshot cursor is unchanged. Installation cards show Unknown for absent values. Wallboard focus returns to its initiating control after Escape, including React StrictMode.

Executed audit corrections also fix the responsive log tab container, wrapping template controls, semantic ARIA on the native fleet distribution, full accessible command-button content and training-banner contrast in the light theme. Concurrent log/fleet/operator refinements were preserved; this report does not claim authorship or backend qualification of those increments.

These results and the original manifest describe the initial increment before the eight-mode correction. Current recheck evidence is recorded separately below.

| Check | Actual result / scope |
| --- | --- |
| `npm --prefix frontend run check` | Exit 0; current TypeScript frontend. |
| `npm --prefix frontend run test` | Exit 0; **210 passed, 0 failed, 0 skipped**. Seven new dashboard tests cover count bounds, missing vs zero, full-count fields, escaping, scope/kind validation, directory navigation, freshness and no-record URL state. Existing navigation test updated for the added mode. |
| `npm --prefix frontend run build` | Exit 0; Vite production build. Existing single JS bundle remains large: 871.88 kB minified / 241.60 kB gzip. Code splitting remains a performance follow-up; build warning was not suppressed. |
| `NOC_CHROME_BIN=/usr/bin/google-chrome npm --prefix frontend run e2e -- --workers=2 --config playwright.dashboard-audit.config.ts` | Exit 0; **77 passed** in 46.3 seconds. Includes the 29-destination audit (28 permitted fixture screens plus retention access fallback), four new dashboard interaction/state/reflow scenarios and existing queue/log/metric/incident/fleet regressions. Normal video recording remains dependent on ffmpeg. |
| Browser accessibility/reflow | Desktop 1440px and mobile 390px across permitted destinations; dedicated 320px light/RTL dashboard, existing 320px/tablet-RTL/reduced-motion/forced-colors checks. No critical/serious axe violations in the all-destination audit; dedicated dashboard light/RTL and existing accessible command-center checks have zero axe violations. This is automated coverage, not complete WCAG/manual assistive-technology acceptance. |
| `python3 scripts/generate-feature-register.py --check` | Exit 0; 309 rows, 45 requirement and 44 acceptance references preserved. UI-010 reconciled to partial, preserving unqualified acceptance; UI-003 name reconciled to added dashboard navigation. Generated outputs regenerated through the existing script. |
| `git -c core.whitespace=blank-at-eol,blank-at-eof,space-before-tab,cr-at-eol diff --check` and affected local document links | Exit 0; 639 local links checked with zero missing paths. The standard diff check flags the generator's existing CSV CRLF line endings; the CRLF-aware check preserves the CSV contract and still checks trailing whitespace. Initial source/evidence identities retained in `artifacts/dashboard-audit/manifest.json`; subsequent roadmap correction is separately identified below. |

Toolchain used: Node `/home/maverick/.nvm/versions/node/v24.16.0/bin`; npm on the same PATH; system `/usr/bin/google-chrome`. The test Vite server bound localhost only. No production listeners, deployment, real data deletion, migration, identity change or additional dependency was performed.

The first screenshot/trace browser pass returned **62 passed / 6 failed** and exposed command-label/ARIA/reflow issues. An intermediate pass returned **68 passed / 5 failed** while fixes were being applied; another returned **74 passed / 3 failed**, identifying accessible command content, wallboard focus and light-theme training contrast. The component pass before navigation expectations were updated returned **209 passed / 1 failed**. Those failures were corrected; they are not reported as passing evidence. Baseline failures/screens are retained separately from final screenshots under `artifacts/dashboard-audit/baseline-browser` and `baseline-screens`.

Representative final fixture screenshots:

- [Dashboard directory desktop](../../artifacts/dashboard-audit/screens/dashboards-desktop.png)
- [Service overview desktop](../../artifacts/dashboard-audit/screens/service_dashboard-desktop.png)
- [Collection health desktop](../../artifacts/dashboard-audit/screens/collection_dashboard-desktop.png)
- [Response overview mobile](../../artifacts/dashboard-audit/screens/response_dashboard-mobile.png)
- [Collection health at 320px, light/RTL](../../artifacts/dashboard-audit/screens/collection-light-rtl-320.png)

Next executable acceptance: exercise these views against the configured installed workspace with real service/collector records and independently reviewed current site revocation. Next missing dashboard development: governed widget definitions/query budgets (UI-009), then persisted custom dashboards (UI-008), using existing shared-view authorization. Domain dashboards require the real measurement contracts in the inventory above. Large-bundle performance remains a separate recorded follow-up.

## Roadmap and code recheck — 15 November 2026

The user requested comparison against the roadmap and actual code after execution. Inspected [execution roadmap](../EXECUTION_ROADMAP.md), [implementation backlog](../IMPLEMENTATION_ROADMAP.md), [UI acceptance](../UI_ACCEPTANCE.md), current catalogue/prerequisites, frontend consumers, backend projections, migrations and OpenAPI. This comparison covers dashboard-related requirements; it does not certify the whole platform or activate its remaining backlog.

| Roadmap / feature | Actual code and contract | Result / remaining requirement |
| --- | --- | --- |
| Eight primary modes; B-25, UI-003/UI-004 | [navigation](../../frontend/src/navigation.ts), [URL restoration](../../frontend/src/consoleLocation.ts), App integration | Corrected ninth-mode mismatch: all five dashboard destinations now belong to Command center. Eight modes and 29 unique destinations remain; URLs/history/palette are preserved. |
| B-09/B-25, UI-001/UI-021 | [command summary endpoint](../../backend/internal/platform/command_center.go), [scoped reader](../../frontend/src/useCommandSummary.ts), [validation](../../frontend/src/commandSummary.ts), [freshness](../../frontend/src/DashboardFreshness.tsx) | Fixed current-priority views reuse authenticated scoped reads, reject malformed/foreign summaries and expose aging/disconnection. Supports G1/G2 usability; does not complete actual SSE/revocation/identity/operator acceptance. |
| B-11/B-35, INT-002/INT-005/INT-008 | [focused views](../../frontend/src/DashboardWorkspace.tsx), snapshot full `Count` with permitted sites in [server](../../backend/internal/platform/server.go) | Recorded service inventory/state and fault context displayed. Missing INT-009 availability intervals, INT-010 objectives and INT-011 budgets prevent SLA/SLO dashboards; manual links do not prove dependency impact. INT-013 and REP-002–REP-004 remain incomplete. |
| B-12/B-14/B-25 and response reports | `/command-center` ranks existing notifications, unowned/unacknowledged faults and major incidents; focused views open existing queues | Response overview implemented for recorded attention. No confirmed-delivery ratio, engagement analytics, workload model or recovery-verification cohort added; REP-011/REP-013/REP-015 remain missing. |
| TEL-003/TEL-005, REP-012 | Snapshot full connector counts and server-ranked stale/unseen/future heartbeat groups | Collection-gap overview implemented. Counts/contact do not establish metric/log/software/FIM coverage or complete collector-health KPIs. Replay/store/fleet controls retain their own authority and evidence. |
| REP-019/REP-020, DEP-019 | [InfrastructureMetrics](../../frontend/src/InfrastructureMetrics.tsx): approved `host_linux` Telegraf CPU/memory only, up to 24 collectors/page and four concurrent reads | Dedicated entry reuses readings and grid/table; unsupported collectors explicit. No historical fleet trends, multi-resource utilization aggregation or measured enterprise capacity added. |
| UI-007 shared views | [backend lifecycle](../../backend/internal/platform/shared_views.go), [SharedQueueViews](../../frontend/src/SharedQueueViews.tsx), versioned `/shared-views` paths in [OpenAPI](../../api/openapi.json) | Existing partial implementation, including workspace/site definitions and controlled lifecycle. Older roadmap/UI-acceptance text saying wholly unfinished is superseded for code presence. Installed/accessibility/concurrency acceptance remains open. |
| UI-008/UI-009 custom dashboards/widgets | No dashboard/widget API paths in inspected OpenAPI; no supporting definition/widget persistence in inspected platform source/migrations. New views are fixed React compositions | Both remain missing. Prerequisites: UI-008 → UI-009/UI-007; UI-009 → INTEG-007. Need governed query/capability budgets, storage, ownership/audience policy and full-stack verification before an editor can operate. |
| UI-010 wallboard | [OperationsWallboard](../../frontend/src/OperationsWallboard.tsx): scoped fixed summary, freshness, session/access failures, fullscreen/focus restoration | Partial implementation reconciled correctly. UI-008/SEC-005 dependencies, dedicated scoped display sessions and installed long-running wall-display acceptance remain open. |
| UI-011–UI-016/UI-020 and G0–G6 | Fixture browser/reflow/axe evidence; existing RTL layout support | Fixtures support frontend verification only. Firefox, full release viewport matrix, 200% zoom, screen-reader and installed real-authority workflows remain required. Arabic translations and executive service portal remain missing; UI-020 depends on INT-009/SEC-001. No delivery gate closed. |

Execution priority remains the roadmap's supported estate, actual deterministic detection/response, identity/RLS and recovery gates before optional capability expansion. This increment shortens existing workflows without introducing alternate storage, collector, identity or mutation systems. Custom/domain-dashboard development remains future work; this comparison does not authorize production operations.

The initial manifest and screenshots are retained unchanged. Recheck output uses `artifacts/dashboard-audit/roadmap-recheck-001/`; the runner now accepts `NOC_DASHBOARD_AUDIT_DIR` so reruns preserve prior evidence.

Implementation: **IMPLEMENTED** for the roadmap comparison and eight-mode correction. Verification: **PARTIAL** across the additional checks below: core frontend/browser regressions passed; the pre-existing centralized-typography lint failure remains. Qualification: **UNQUALIFIED** for product operation; the documentation comparison itself has no production qualification. Blocker: **NONE** for the comparison/correction; release typography cleanup remains recorded in the existing backlog.

| Recheck | Executed outcome |
| --- | --- |
| Frontend TypeScript / component / production build | Each exit 0; **210 component tests passed, zero failures/skips**. Build retains its unsuppressed bundle warning: 871.88 kB JS / 241.63 kB gzip. |
| System-Chrome fixture browser suite | Exit 0; **78 passed in 56.3 seconds**. Chrome **157.0.8103.78**, Node **24.16.0**, localhost Vite; screenshots/traces, video off. Current test discovery is 78; the earlier 77-test evidence stays historical. Original sandbox server-start failure (exit 1) is retained separately; the permitted retry passed. |
| Source stability / visual review | 157 verification/source inputs pinned before checks and unchanged afterward. Reviewed corrected directory desktop and 320px light/RTL screenshots. Original manifest remains unchanged; current identities/results are in [recheck manifest](../../artifacts/dashboard-audit/roadmap-recheck-001/manifest.json). |
| Catalogue consistency | Exit 0; 309 rows, all 45 requirements and 44 acceptance references preserved. No catalogue status or dependency change required by this recheck. |
| Local documentation / diff | 786 local document paths checked, zero missing. CRLF-aware `git diff --check` exits 0, preserving generated CSV line endings. |
| `npm run check:ui-assets` | **FAILED**, exit 1: `command-palette.css: typography must use the centralized roles` at its existing `font: var(--type-body)` declaration. That declaration and checker restriction are present in HEAD and unchanged by this increment. Lint aborts before font integrity/license checks, so those checks are not reported as passing. No checker relaxation or unrelated typography refactor performed. |

Compared with the initial source manifest, the recheck includes the navigation/
navigation-test and evidence-directory changes plus preserved LogIntelligence
source/browser-test changes. The latter are existing workspace work, not edits
made by this roadmap correction. All six deltas are itemized in the recheck
manifest; none of the 157 pinned inputs changed during the executed checks.

Next dashboard acceptance remains installed current-site/revocation workflows. Missing feature development remains UI-009 governed widget/query budgets before UI-008 persisted definitions, subject to roadmap priorities and actual source prerequisites. Broader domain dashboards and G0–G6 stay open.
