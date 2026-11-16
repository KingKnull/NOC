# AETHER ATLAS — execution roadmap

16 November [publication-bound physical admission](reports/ROADMAP-PHYSICAL-PROOFS.md#publication-bound-admission--installed001)
implements four-domain base/archive/reference/inspection binding and protected
offline CLI. Frozen installed001 passes four target pairs/eight bindings/66 CLI
outcomes, eight race events/zero skips,302 regressions/three live skips,24 new
races/vet/build/cleanup;536 inputs/344 hashes/18 signatures/16 log prefixes verify.
Bounded IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical/DEP-012/G4 IN_PROGRESS/
PARTIAL/UNQUALIFIED, blocker NONE. [Current evidence](../artifacts/verification/physical-admission-20261116/summary.json).
Offline checks require fresh review and never release operations. [Review design](decisions/PHYSICAL_RECOVERY_REVIEW.md)
is accepted; next: same-transaction publication/current-checkpoint quarantine
admission with gate-wait race, then fresh all-workspace original/reference/
authority/content/holds review. Commissioned Sanad and independent acceptance
stay open; this supersedes earlier next-action navigation below.

16 November [encrypted physical publication/extraction](reports/ROADMAP-PHYSICAL-PROOFS.md#encrypted-physical-publication-and-extraction--runtime-resume-installed003)
passes fresh PG17.12 installed003: eight required events/zero skips, four signed
target pairs,54 CLI outcomes,277 frozen Go events/three declared live skips,
532 source identities/300 artifact hashes/18 signatures/16 log prefixes and
owned cleanup. Bounded archive IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical/
DEP-012/G4 remains IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE. [Current evidence](../artifacts/verification/physical-archive-runtime-resume-20261116/summary.json)
supersedes pending-run navigation below. Earlier ignored evidence was absent after
runtime replacement; historical claims are not currently revalidated. Fresh001/002
version failures stay FAILED. Next: mandatory publication-bound reference/inspection
and fresh current-authority/content/holds/original physical review through quarantine.
Private plaintext staging remains sensitive; production/Sanad acceptance stays open.

16 November [retained-WAL integrity](reports/ROADMAP-PHYSICAL-PROOFS.md#retained-wal-selection-and-record-integrity--installed014)
adds exact authenticated-base-bound segment/header/record checks. Installed014
passes actual12 segments/foreign-header/CRC/missing/unknown-member refusals,
four targets/47 CLI outcomes,245 frozen Go passes/three live skips and cleanup.
WAL observations are unsigned; requested targets and archive custody are separate.
Full physical/G4/G0–G6 remains UNQUALIFIED. Next: encrypted archive publication/
sealing/extraction and publication-bound current-authority review.

16 November [physical base capture/admission](reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013)
adds actual product vendor-verified capture, migration lock-before-admission
ordering and capture/seal/verify CLI. Installed013 passes four recovery targets,
2023 base entries, concurrent unsupported-migration refusal and47 CLI outcomes;
225 frozen Go regressions/three skips and cleanup verify. Whole-tree wrapper
rejection for unrelated concurrent Sentinel test drift is explicit. Bounded base
PILOT_VALIDATED; full physical/G4/G0–G6 UNQUALIFIED. Next: retained-WAL integrity,
encrypted archive publication/extraction and current-authority review.

16 November [ROADMAP-PHYSICAL-007](reports/ROADMAP-PHYSICAL-PROOFS.md) implements
separate signed physical reference/inspection and actual local process/log/
directory checks with exact kernel boot/PID/start ticks and independent startup
clocks. Four independently restored target comparisons, manual early-
pause denial, existing WAL/RLS/quarantine, source/signature/artifact/race and
cleanup scopes pass. Full physical archive/current-authority/content/holds/
review integration remains IN_PROGRESS; full DEP-012/G4/G0–G6 is UNQUALIFIED.
Next: product physical archive/current-
authority/review integration, then HA/fencing and remaining roadmap gates.

Six [physical proof CLI commands](PHYSICAL_RECOVERY_OPERATOR.md) now pass24
actual positive commands/17 denials, three frozen component races and retained
byte rechecks. Full archive and current-authority/review integration remains open.

15 November [ROADMAP-PITR-006](reports/ROADMAP-PITR-RECOVERY.md) passes a bounded
checksummed PostgreSQL17.11/schema030 physical backup/encrypted WAL drill after
source shutdown. Four exact target fingerprints, three incomplete-target
refusals, timeline2 restart/RLS/SQL quarantine, eight race pass events/zero skips,
compile/vet/artifact/source/cleanup checks pass. Private same-host SQL fixtures
advance technical evidence; full DEP-012/G4 and G0–G6 stay UNQUALIFIED. No
production recovery artifact/admission or independent Sanad acceptance is
established. This supersedes the earlier next-step selection of the physical
drill. Next: physical artifact/isolation/current-authority/review decision and
qualification, then HA/fencing/disconnected lifecycle and remaining gates.

15 November [ROADMAP-MULTISTORE-005](reports/ROADMAP-MULTISTORE-RECOVERY.md)
passes coordinated actual SQL/VM/VL/encrypted-journal/evidence/key restoration
for two controlled workspaces/sites. Full SQL fingerprints, exact store values,
originals/evidence and newer trusted access/holds verify; sessions/credentials
are revoked and quarantine remains. One required race test/five phases, frozen
compile/vet, artifacts/source/signatures and owned cleanup pass. This advances
the bounded technical G2 scope; local-auth fixtures, same-host temporary custody
and manual quiescence do not establish G0–G6 exit or operational release.
Next: PostgreSQL17 physical base-backup/WAL replay, then HA/fencing/disconnected
signed lifecycle and remaining deterministic capabilities. Sentinel untouched.

15 November installed identity qualification:
[ROADMAP-IDENTITY-004](reports/OIDC-INSTALLED-ACCEPTANCE.md) fixes insecure OIDC
discovery/redirect transport and false successful logout after SQL failure.
Real Keycloak26.4.7/HTTPS/non-owner PostgreSQL17.11/current-authority/browser
qualification passes11 integrated groups/seven browser flows, plus25 scoped
races, exact source/build/private-evidence and owned cleanup. These are controlled
technical G2 advances; Keycloak start-dev/H2, ephemeral trust and owner SQL
mutations do not certify production identity, MFA/AD/LDAP or human acceptance.
IdP disable blocks new login but leaves existing eight-hour app sessions subject
to local current authorization/expiry/logout. No G0–G6 exit is claimed. Next:
coordinated actual originals/keys/SQL/VM/VL recovery, then HA/PITR/signed offline
lifecycle and remaining deterministic capabilities. Sentinel remains untouched.

15 November installed qualification: [ROADMAP-INSTALLED-003](reports/ROADMAP-INSTALLED-LOOP.md)
now passes the actual9-stage Telegraf/HTTPS/SQL/VM monitoring loop, Linux outage/
WAL replay and interrupted COMMIT recovery, full platform database restore/
reconciliation and real-API operator browser scopes. Immutable source/build and
cleanup evidence retain their controlled technical boundaries. Earlier
unexecuted/failed records below remain historical. Sanad is the user-designated
installation/operator/reviewer; exact estate/IdP/gateway details and separate
review remain open. These results advance G1/G2 implementation qualification;
no G0–G6 exit, human/production acceptance, full multi-store recovery or missing
capability is declared complete.

15 November dashboard/code reconciliation: [DASH-UI-001](reports/DASHBOARD-UI-UX-AUDIT.md#roadmap-and-code-recheck--15-november-2026) implements fixed directory/service/collection/response/infrastructure destinations under Command center, preserving eight primary modes. B-09/B-25 usability is extended; UI-008/UI-009 remain missing and UI-010 partial. UI-007 shared-view definitions/lifecycle exist, superseding older queue text describing their code as absent; installed acceptance remains open. Fixture evidence does not close G0–G6 or replace the supported-estate/detection/identity/recovery queue below.

Current policy: [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) supersedes optional AI scope. All detection, investigation and automation remain deterministic; F-030/B-39/AUT-011/AUT-012 are historical, excluded entries. Use the [project-status index](PROJECT-STATUS.md) and current source to reconcile older schema/count snapshots before selecting work. The current user-authorized task defines execution scope.

14 November historical source audit: the [decision snapshot](PROJECT_GAP_AUDIT.md) recorded 309 catalogue rows (59 implemented foundations, 73 partial, 177 missing) and a schema-020 Go/schema-021 SQL recovery conflict. Subsequent [recovery compatibility work](RECOVERY_SCHEMA_COMPATIBILITY.md) supersedes that implementation blocker; current Go/SQL admission requires the complete schema030 migration set. The 15 November catalogue recheck counts 59 implemented, 78 partial and 172 missing; complete multi-store recovery and full-scope qualification remain open. The original audit ran no test suite or live qualification.

14 November counter-rate increment: optional independently approved monotonic uint64 rates now share exact rational live/backtest decisions, preserve raw counter/delta/interval evidence and disclose null first/reset/stale baselines. Guided authoring and report verification retain the existing current-authority boundaries. [Runbook](METRIC_COUNTER_RATES.md), Consolidated verification is pending (`../artifacts/verification/counter-rates-021.json`); [scoped browser evidence](../artifacts/verification/counter-rates-browser-021.json). No dependency or migration is introduced. Real units/device resets, installed transport/store/SQL/browser, G1 and production qualification remain open.

14 November telemetry workload increment: the offline `nocctl telemetry-workload` command now computes exact declared live/retry costs, retained series, synchronized first bursts, conservative outage WAL growth, shared-filesystem headroom and conditional recovery after ongoing arrivals. [Model and acceptance](TELEMETRY_WORKLOAD_MODEL.md), [verification](../artifacts/verification/telemetry-workload-021.json). Go race/admission interoperability and actual CLI denial/export/exit checks pass. This is a planning model, not measured capacity or quota enforcement; TEL-005/TEL-020 remain partial, DEP-019 remains missing, and G1/G4/release approval remain open. No dependency, migration or architecture change is introduced.

14 November managed storage guard increment: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](COLLECTOR_STORAGE_GUARD.md), [verification](../artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

14 November monitoring-loop evidence increment: the existing controlled-component runner now rejects empty or disconnected stages, binds current run/source/executable identities, validates original accepted ingress and independently checks replay admission debits. Source/race, Python adversarial/process and standalone PostgreSQL profile checks pass; the live scenario remains unexecuted. [Acceptance contract](MONITORING_LOOP_ACCEPTANCE.md), [verification](../artifacts/verification/monitoring-loop-evidence-021.json). GOV-001/G1, real pgx/RLS/device/recipient/recovery and release approval remain open. No dependency, migration or architecture change is introduced.

13 November telemetry admission increment: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](TELEMETRY_ADMISSION.md), [verification](../artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

13 November historical numeric-policy increment: exact operator-supplied history now replays the shared live numeric and evidence-gap state machines with explicit receipt clocks, unobserved initial state and disclosed ideal scheduling. The scoped no-write endpoint and editor show rejected frames, exact clocks, complete totals and bounded chart/event projections; current authority is rechecked before export. [Runbook](NUMERIC_POLICY_BACKTEST.md), [verification](../artifacts/verification/numeric-backtest-021.json). Native browser, installed collector/store/identity/database, real units and G1/enterprise qualification remain open. No database migration is introduced by this increment.

13 November numeric-policy editor increment: guided exact-series rule authoring now provides explicit inclusive thresholds, hysteresis, sampled delays, freshness, separate gap alarms and current-source structural validation. Canonical draft bytes/hashes, current membership/asset/version scope and independent approval remain separate; duplicate/case-aliased rule JSON is rejected. [Runbook](METRIC_CONDITIONS.md), [verification](../artifacts/verification/numeric-policy-editor-020.json). Sample preview/backtest, native browser execution (sandbox EPERM), real plugin/unit/identity commissioning and G1/B-41 qualification remain open.

13 November collector-backout console increment: the contextual repair workflow now supports exact original/current plan upload, independent restoration approval, inspected operator completion reports and independent expired-claim review. Old repair reset/release controls remain blocked after backout. Scope/provenance checks, exact plan disclosures, Go claim-hash compatibility and stale draft/submission fences are implemented. [Runbook](COLLECTOR_BACKOUT.md), [verification](../artifacts/verification/collector-backout-console-020.json). Native browser execution is blocked by sandbox EPERM; installed/live authority, postbackout restart, expired approval/source renewal, custody/holds and B-41 qualification remain open.

13 November paging-evidence increment: B-12/B-25 now expose current/retired delivery metadata and bounded retained claim/result/callback history in alert/incident investigations, with both-endpoint authority and explicit interruption/legacy uncertainty. [Runbook](PAGING_EVIDENCE.md), [verification](../artifacts/verification/paging-evidence-020.json). Live/browser/recipient/enterprise qualification and G1 remain open.

13 November monitoring-loop increment: the [controlled component scenario](MONITORING_LOOP_ACCEPTANCE.md) and guarded runner are prepared for installed Telegraf, real HTTPS/SQL/store/worker paths, separate paging callbacks and retained recovery assessment. Compilation and harness checks pass; live execution is not established because sockets and disposable services are unavailable. [Verification](../artifacts/verification/monitoring-loop-harness-020.json). GOV-001/G1 and production readiness remain open.

**Infrastructure Intelligence Platform**  
**See Everything. Understand Everything. Control Everything.**

Decision date: 4 November 2026; consolidated register added 5 November. This document orders delivery against the existing [full requirements](PRODUCT_REQUIREMENTS.md), [implementation backlog](IMPLEMENTATION_ROADMAP.md), [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md) and [acceptance register](TESTING_AND_ACCEPTANCE.md). It does not remove enterprise requirements or certify a release. Actual implementation and remaining work stay in [task.md](../task.md).

## Product focus and scope

Build a trustworthy on-premises NOC platform that detects infrastructure failures, explains the evidence and potential impact, coordinates accountable response, and retains proof of recovery. Organizations may isolate several customers or operational teams inside their installation; workspaces do not turn the product into hosted SaaS. Ordinary operation must work without public internet or AI.

The first workflow is: accepted fresh signal → correctly deduplicated fault → explicit service context/uncertainty → acknowledge → eligible owner → confirmed paging/engagement → incident coordination → observed clear plus operator validation → evidence-backed closure. Assignment, acknowledgement, gateway acceptance, recipient delivery and recovery are separate facts.

The competitive checklist is a capability inventory. It is not an instruction to implement every unchecked item before a pilot. Numerical quality scores are opinions without a defined rubric or operator measurements. Prioritize supported estate and measured workflow quality over module count.

The engineering target is correct operational outcomes during failure and adversarial activity. When the platform cannot establish the truth, it must report uncertainty. A collector disconnect is not healthy infrastructure; gateway acceptance is not delivery; an expired lease grants no authority; action success is not verified restoration. Cryptographic integrity is relative to trusted references and does not establish source truth. Any high-assurance claim requires defined mission/threat/scope, reproducible evidence, independent review and accepted residual risks; “DARPA-level” is not an engineering certification.

## Delivery gates

Gate order describes dependencies, not an unsupported calendar estimate. Assign actual people and evidence locations before scheduling a gate. Keep the foundation running while making small vertical changes; finish one selected connector or workflow before broadening it. Qualification begins alongside implementation and continues through every gate.

| Gate | Concrete deliverable | Existing foundation to finish/qualify | Exit evidence | Dependencies |
| --- | --- | --- | --- | --- |
| G0 — define the supported installation | Named pilot estate, installation profile, identity/gateway paths, evidence owners and hardware access | Telegraf/local VictoriaMetrics, enrollment, workspace roles, install tooling | Completed [pilot matrix](PILOT_SUPPORT_MATRIX.md); accepted organizational owners; reachable local lab systems; documented offline boundaries | None |
| G1 — deterministic detection and response | One real failure-to-recovery scenario with exact rule/identity semantics and usable investigation | Receipts/deduplication, coverage, paging, maintenance, incident/major workflows; approved [numeric conditions](METRIC_CONDITIONS.md) | Real collector signal fires once; replay cannot create another occurrence or refresh stale evidence; sampled clear works; page delivery and engagement proved; operator closes incident with retained evidence | G0; appropriate detector implemented before its test |
| G2 — secure installation credibility | Real isolation/identity, browser workflow, restart/reconnect and restore proof on the supported profile | RLS definitions, OIDC client, audit, recovery/quarantine and local packaging | Live pgx/RLS negative/concurrent tests; local IdP roles and revocation; browser keyboard/accessibility/conflict tests; restart and outage exercise; genuine encrypted DB/telemetry/evidence restore; clean disconnected installation and rollback | G1; qualifications may run earlier when infrastructure is available |
| G3 — infrastructure and detection depth | Discovery/reconciliation, explainable dependencies, bounded correlation/storm controls and device config history for selected estate | Inventory review/import, service ownership/links, priority classification, fixed SNMP/vSphere templates | Supported resources discovered and reconciled without silent adoption; versioned LLDP/CDP/ARP/MAC evidence where needed; qualified dependency/confidence/cycle/redundancy behavior; one config backup/diff and verified restore path | G0–G2; move specific topology/config work into G1 when pilot operations depend on it |
| G4 — supportable enterprise installation | Complete signed offline lifecycle, measured HA/PITR, data budgets, support/upgrade process and declared scale | Manifest signing, recovery controls, watchdog/platform metrics and deployment definitions | Measured RPO/RTO, failover/fencing/partition/restore exercises; release regression and independent acceptance; installation/upgrade/rollback proofs; observed load/soak results; accountable support coverage | G2; applicable G3 estate coverage |
| G5 — selected expansion | One needed observability or integration family at a time | Telegraf metrics, local operator APIs and fixed paging transport | One connector contract with auth, mapping, version compatibility, test fixtures, negative/failure/recovery tests and a qualified pack; actual pilot demand | G1–G4 appropriate to promised release |
| G6 — differentiators | Deterministic evidence-linked probable cause, approved isolated automation and market-specific localization | Tamper-evident evidence, operator reviews, offline signing and workspace boundaries | Reproducible rules/graph results and explicit uncertainty; authorization/approval/execution isolation/rollback tests; Arabic/RTL and operator testing when required; no AI product path | Trusted evidence and relevant G5 capability |

G4 remains a release requirement for the claimed enterprise/HA/scale profile; a constrained lab/pilot must disclose its smaller support scope. No gate becomes complete solely because code or documentation exists.

## Immediate implementation queue

1. Qualify the implemented deterministic numeric rules and [selected-value evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md) against the existing collector templates: exact identities/units, sampled delays, hysteresis, missing/untrusted evidence, retirement and the operator distinction between source evidence and assessment. Implemented fixture checks do not complete this real-estate gate.
2. Select the first actual Linux host, SNMPv3 device, vCenter version and probe/gateway/identity paths in the pilot matrix. Do not mark the entire families supported from generic templates.
3. Run the first real collector → store → alert → page → incident → clear → validation scenario, alongside PostgreSQL/RLS and browser qualification. Preserve the trace, versions, timestamps, recipient evidence and recovery artifact.
4. Qualify [whole-query queue sorting and personal browser views](QUEUE_VIEWS.md) and [explicit bulk acknowledgement/assignment](BULK_ALERT_TRIAGE.md), now implemented with query/authority-bound pagination, atomic restore, selected-version capture and per-record commit/conflict/unavailable outcomes. Pending batch recovery across same-tab reload/reauthentication, complete-result validation and synchronous duplicate-submit fencing now have focused native-browser evidence. Add governed shared/install-side saved views and installation-side attempt retrieval across tab/browser/device loss. Deep links, investigation width and the full workflow still require installed browser/operator tests.
5. Close buffering/backpressure/cardinality/retention gaps and restart/restore gates. Select discovery/topology and configuration backup scope against the pilot's actual incident needs.

Optional [collector-host capacity alarms](COLLECTOR_BUFFERING.md) now persist storage-pressure/unverified-inspection episodes and independent-gateway retries, with pinned configuration and read-only spools. Qualify the actual service identity, gateway and external watchdog freshness; enforced native WAL/disk quota, oldest queued age, safe backlog repair and measured outage/drain budgets remain P0 work. Durable central attempted-write/series budgets and scoped visibility are now implemented in [telemetry admission](TELEMETRY_ADMISSION.md); measured multi-replica pressure and actual collector/store qualification remain open.

Use register IDs to make this work reviewable: GOV-001/002 for the live loop and allowed failure conclusions; SEC-001–005 for current authority, RLS and identity; PAG-005–012/020 for delivery, deadlines, uncertainty and gateway readiness; TEL-003–007/020 for loss/storage/freshness/backlog budgets; UI-002/012–014/018/021 for operator and reconnect behavior; DEP-002/004–015/017/019/020 for offline, HA, restore, watchdog, capacity and degraded-mode gates. Prerequisites identify acceptance dependencies and allow independent implementation to continue while real infrastructure is unavailable.

Live tests need access to the organization's local systems and actual device versions. If the current environment cannot run them, record the limitation and continue independently implementable work; do not substitute fixture results for the live gate.

The collector admission increment now reproduces and fixes old-configuration coverage publication after a failed request, with both coverage clocks and all operational detector/metadata changes in one revalidated domain transaction. Its [verification record](../artifacts/verification/collector-admission-020.json) qualifies handler/domain behavior only. Add installed multi-connection schedules for configuration/profile replacement, credential rotation, disablement and a failure after the first coverage recovery. Pass only when the rejected admission leaves no operational changes; retained external store writes must remain distinct from accepted coverage. Independent collector reapproval with matching API/worker builds establishes the new profile-provenance contract.

## Priority corrections

B-41 now includes [serialized-batch replay review](COLLECTOR_REPLAY_REVIEW.md) and [bounded native-WAL capture](COLLECTOR_WAL_EXPORT.md), separate from admission or repair approval. The [repair control workflow](COLLECTOR_REPAIR.md) now adds admission fences, retained disposition/approval/report/release and post-release source evidence. The optional [managed host path](COLLECTOR_HOST_FENCING.md) now adds inherited leases, durable restart fences and scoped locked capture. [Signed authority snapshots and current one-use claims](COLLECTOR_AUTHORIZATION.md) now bind the local challenge to current API state. The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now checks complete original files/record selection, consumes a fresh claim under the managed locks and retains originals/fence through an atomic directory exchange with interruption inspection. The separate [local release executor](COLLECTOR_LOCAL_RELEASE.md) now verifies the exact repaired spool and has installed managed replay evidence under test authority. The separate [original-preserving backout](COLLECTOR_BACKOUT.md) now retains both original/current spools under a new current claim and keeps both fences. Continue with postbackout reconciliation/restart, consumed-backout review/retry, production authority/custody, quotas and measured live API/store/backlog/recovery drainage. A capture or review result cannot complete those acceptance gates.

Deterministic thresholds, deduplication, coverage, local identity/isolation, paging verification, restoration and the operator workflow are foundational. Correlation and storm protection must be bounded and explain their grouping/suppression; never hide faults on an unqualified dependency assumption. Qualification of distributed collector outages/buffering matters before claiming multi-site resilience.

Deterministic statistical thresholds/anomaly rules follow clean telemetry, stable baselines, maintenance semantics and operator feedback. SLOs follow owned service signals and validated availability intervals; planning their measurements can start earlier. Conventional capacity projections follow trustworthy historical data and measured capacity. Kubernetes and tracing are selected expansion, unless the first supported estate makes a particular capability necessary earlier. AI product scope is retired under ADR-011.

Configuration backup/diff is an early network-NOC candidate, with protected secrets, attribution, versioning and tested restore. Generic log/APM expansion should not displace it without pilot evidence. Local VictoriaMetrics already belongs in the base stack; it is not a future integration milestone. One local identity and paging integration belongs in G1/G2. LDAP/AD may be supplied through a commissioned local OIDC IdP; direct LDAP is a separate connector decision.

## Stack and operating cost

Retain Go, React/TypeScript/Vite, PostgreSQL, Telegraf and local VictoriaMetrics. PostgreSQL owns operational transactions, authorization boundaries, audit references and current durable telemetry admission. VictoriaMetrics owns metric samples. Telegraf handles approved collection; the NOC controls enrollment/configuration, evidence interpretation and response. This tree has no Redis integration; include Redis in a release claim only after defining, implementing and qualifying its required role. Do not add another database until a selected log/flow/trace workload has retention, query, isolation and measured-capacity requirements.

Track per-installation/workspace/source ingestion rates, bursts, label cardinality, quotas, disk reserve, retention, noisy-source signals, backlog age, retry policy and store availability. Existing per-request sample limits are not sustained quotas. Upstream experimental disk buffering is not bounded storage. Historical metric deletion/holds and backups must be proved independently of PostgreSQL retention and recovery.

## Measurements that decide readiness

Record operator time and errors for triage, ownership, page verification, incident creation and closure. Review conflict/reconnect behavior, keyboard access and responsive on-call use with real operators. Proposed pilot usability targets must be approved and measured before any claim that the product is fast or easy.

Retain the documented enterprise targets: 10,000 devices, 20 sites, five workspaces, 100 operators, 50 sustained events/s, 500 burst events/s, receipt p95 below 500 ms, list p95 below one second and burst recovery below ten minutes. They remain unproven; record workload, data/label distribution, hardware, duration, concurrency, failures and measurements. Do not extrapolate them from unit tests or a small synthetic UI preview.

## Suggested product decisions

Use eight primary operator modes and contextual administration. Keep alert evidence, owner, original deadline, paging outcome, relevant changes and next action together. Add a new module only when it shortens an accepted workflow or completes a named installation requirement.

Differentiate with evidence integrity, observed versus assessed recovery, accountable ownership, explainable uncertainty, offline installation/recovery and isolated operational workspaces. Optional Arabic/RTL can be an early pilot requirement for the target operators; its priority should come from those operators, not the availability of a translation library.

## Additional execution recommendations

Define one supported failure contract at a time: exact device/version, collection method, selected series, breach/absence semantics, owner, expected response and independent recovery proof. Start with one host, one network device and one service path when that matches the available estate. Do not turn generic SNMP or vSphere templates into universal vendor claims.

Track each deliverable through distinct states: designed, implemented, fixture-verified, installed-path verified and accepted for the declared release. Record the evidence and accountable person for the transition. A count of passing tests is useful implementation evidence; operator task time, recipient delivery, restored content and actual isolation failures determine the appropriate live gate.

Treat unknown infrastructure evidence as an operator concern. Healthy heartbeats cannot replace missing selected values, recovered metrics cannot establish service recovery, and assigned ownership cannot establish responder engagement. Keep these facts and the next eligible action together in the command center and investigation workflow.

Evaluate competitors by category: Zabbix/SolarWinds/Datadog for monitoring, BigPanda/ScienceLogic for correlation, ServiceNow for ITSM/CMDB, PagerDuty for response, and Prometheus/Grafana/OpenTelemetry for telemetry. Select integrations and comparisons that strengthen the on-premises response workflow; simultaneous feature parity across those categories is not an exit gate.

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. The subsequent [local release executor](COLLECTOR_LOCAL_RELEASE.md) now verifies the actual repaired spool and enables installed managed replay under test authority. Original-bound spool backout, custody/holds, quotas, live API/store delivery and full operating qualification remain open.

13 November consumed-backout retry increment: exact local expired-claim/current-layout evidence now supports separate independent API claim review and a fresh signed replacement source. Complete old source/claim/review history and the permanent release block remain intact; new claim and cached retries recheck reviewer eligibility. Host execution rejects changed original/current/evidence before claim and exchange, including consumed claims with no backout intent. [Runbook](COLLECTOR_BACKOUT.md), [evidence](../artifacts/verification/collector-backout-retry-020.json). Postbackout reconciliation/restart, expired approval/unclaimed-source renewal, custody/holds, quotas and live recovery acceptance remain unfinished; B-41/TEL-003/TEL-020 stay partial and unqualified.
