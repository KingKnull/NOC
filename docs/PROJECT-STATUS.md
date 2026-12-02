# AETHER ATLAS — project-status index

2 December hard-audit remediation (AUD-REPO-20261202-FIX):
[first implementation report](reports/HARD-AUDIT-REMEDIATION-2026-12-02.md),
[portable results](reports/evidence/hard-audit-remediation-20261202.json) and
[plan](plans/HARD-AUDIT-REMEDIATION-2026-12-02.md) supersede the audit's HA-001
next action. Seven findings implemented with scoped evidence; HA-006/007 have
real mitigations but remain IN_PROGRESS/PARTIAL for broader hot-path capacity
and immutable APT/built-release acceptance.95 frontend cases,10 scoped Go race
events/zero skips, actual private PG rollback/fence recovery and six original
agent packages pass.17 distinct browser cases have11 initial plus6 corrected
label passes under unpinned Chrome157. Original6557 identities preserved in a
Git-only export; source image/override checks and synthetic Compose rendering
pass. Full platform UNQUALIFIED; historical failures/fixture whitespace and
production gates remain explicit. No operating service/deployment/migration
or live credential change. Next: representative retained-size/concurrency
measurement for remaining hot transactions, preserving audit/commit fences.

2 December repository hard audit:
[report](reports/REPOSITORY-HARD-AUDIT-2026-12-02.md),
[portable results](reports/evidence/repository-hard-audit-20261202.json) and
[scope plan](plans/REPOSITORY-HARD-AUDIT-2026-12-02.md) cover all major subsystem
boundaries with a frozen dirty-source inventory and targeted local verification.
Nine open findings include the actual metric-envelope/chart mismatch and13
ignored original agent fixtures. Three baseline issues were corrected by
concurrent commits and narrowly rechecked; the audit did not modify product code.
Frozen full Go/Python/fixture-browser runs remain failed/partial with explicit
skips, despite compiler/build/scoped passes. Report IMPLEMENTED; document
qualification NOT_APPLICABLE, full platform UNQUALIFIED. Current-source drift,
pinned-browser absence and installed/restore/capacity gates remain explicit.
Next candidate: HA-001 canonical-envelope regression and localized adapter fix;
audit findings do not authorize unrelated roadmap or production operations.

2 December documentation/toolchain reconciliation:
[task record](../task.md#doc-aud-002--console-stack-fork-and-toolchain-reconciliation--2-december-2026)
corrects the active Svelte 5 stack and dates the React-era gap audit as a
historical snapshot. The Telegraf-based Aether Atlas NOC Agent fork remains
IN_PROGRESS/UNQUALIFIED. Current-checkout Node24 frontend tests (13 files),
Svelte/Vite build and Go1.26.10 backend compile pass; full backend tests,
browser E2E and installed/production qualification were not run. The separate
unsupported-toolchain archive result is recorded without promoting it to a
full-suite pass. Exact evidence is in [build status](BUILD_STATUS.md).

2 December ANIE executable bootstrap follow-up:
[Correction/evidence](reports/ANIE_SNMP_BOOTSTRAP.md) closes generic
LoadSecretEnv pre-reading/copying SNMP files before the private provider. Four
pre-change cases/five fail events; final direct70 races/2 named skips, actual
private-file PG17.12/schema47/HTTPS/UDP race1 pass, vet/command builds pass.
Direct full backend3274 passes/135 skips; five unrelated source drifts are
recorded, owned inputs stable. No production action; owned cluster stopped,
zero helper DBs/roles. [Engine](architecture/NETWORK_INTELLIGENCE_ENGINE.md),
[identity model](architecture/NETWORK_TOPOLOGY_MODEL.md) and
[ADR-062](decisions/ANIE_DURABLE_DISCOVERY.md) define accepted remaining contracts.
Next implement durable run/schema/recovery/worker/API ownership and true queue/
cancel/progress/restart states. Design is not implemented durable execution;
full Phase2/ANIE IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE.

2 December ANIE scoped credential foundation:
[ADR-061/report](reports/ANIE_SNMP_CREDENTIALS.md), [configuration](operations/SNMP_CONFIGURATION.md),
[security](operations/NETWORK_DISCOVERY_SECURITY.md) and
[source/results](reports/evidence/anie-snmp-credentials-20261202.json) implement
exact startup workspace/site/target grants, safe private-file/JSON loading,
revision pins, access audit/replay and narrow Svelte metadata/read fencing.
Direct parser21 passes; isolated90 workflow races/22 named skips, vet/build and
3265 backend passes/135 skips; separate actual restricted PG17.12/schema47/
HTTPS/loopback race passes, API26/Svelte check/build/frontend87/browser3 pass.
Adverse fixture/selector/concurrent compile attempts retained. No migration/live
service/device/credential/production operation. Owned SQL/preview labs stopped;
zero helper databases/roles. Full Phase2/ANIE IN_PROGRESS/PARTIAL/UNQUALIFIED.
Next stable asset/interface and durable job/schema/recovery contracts, then
execution/progress/cancel/schedules/retention/large scopes and acquisition.
Persistent rotation journals/rolling replicas/vendor/estate gates remain open.

2 December ANIE bounded gosnmp runtime:
[ADR-060/report](reports/ANIE_SNMP_TRANSPORT.md), [configuration](operations/SNMP_CONFIGURATION.md)
and [source/results](reports/evidence/anie-snmp-transport-20261202.json) record
reproduced downgrade/identity/discovery/bounds failures and the replacement
read-only runtime.125 scoped race pass events/20 installed skips, vet/build/
module/notice checks pass. Initial full suite failed a raw-TLS staged-receipt
fixture race; accepted-state barrier preserves300ms/all originals/denials,
6 focused race passes and final3211 backend passes/133 skips. Failed attempts
remain retained; stable checked inputs, only fixture differs across full runs.
Full Phase2/ANIE IN_PROGRESS/PARTIAL/UNQUALIFIED; next credential grants/safe
loading/audit/rotation and stable identity, durable execution and acquisition.
No schema/new endpoint/store, service/device/credential/production action.

2 December ANIE Phase2 execution increment:
[ADR-059/report](reports/NETWORK_DISCOVERY_EXECUTION_FENCES.md) and
[source/results](reports/evidence/anie-execution-20261202.json) retain3 reproduced
failures and corrections: one SNMP collection deadline, cancellation/current
authority before datagrams, and one governed observer per LLDP target. Historical
reads/endpoint-only multi-agent behavior remain.87 scoped race pass events/20
installed skips/0 failures, scoped vet/backend build pass, checked inputs stable.
No migration/service/device/credential/production action. Full foundation/ANIE
active/IN_PROGRESS/PARTIAL/UNQUALIFIED. Next pinned transport/security/license
and credential/target/stable identity decisions, durable jobs/schedules and
system/interface acquisition; [full eight-phase plan](plans/NETWORK-INTELLIGENCE-ENGINE.md).

2 December ANIE repository audit completed:
[report](reports/NETWORK_ENGINE_AUDIT.md), [full implementation plan](plans/NETWORK-INTELLIGENCE-ENGINE.md)
and [source/results](reports/evidence/anie-audit-20261202.json) establish reuse of
existing discovery/SNMP/asset/interface/VLAN/neighbor/history/Telegraf paths and
remaining gaps.74 scoped Go pass events/20 installed skips; initial dashboard
type error retained, concurrent correction and source-bound follow-up check pass.
Phase1 changed documentation only. Full NET-ANIE-001 active/IN_PROGRESS/PARTIAL/
UNQUALIFIED; next Phase2 whole-run SNMP budget/current authority/observer binding,
then complete the remaining foundation and all eight phases. No migration,
service/device/credential/production operation. Concurrent work preserved.

2 December source review of cancellation and authority fences:
[actual dependency outage plan](plans/DATABASE-DEPENDENCY-OUTAGES.md#bounded-cancellation-and-authority-review--2-december-2026)
records that canceled native projection can retain its two-minute claim until
expiry, preserving offset/original and avoiding false indexing while allowing
an ambiguous duplicate on retry. Native and log workers both recheck authority
before committing indexed state, though an already accepted external write
cannot be rolled back. Current source retains producer observation time without
establishing a freshness SLO. Existing cancellation tests use memory stores;
real VM/VL clean-stop cases do not cover cancellation or revocation in-flight.
This was a documentation/source-review increment; no tests or live services ran.
Next: actual authenticated VM cancellation and authority barriers with separate
SQL and external query evidence. Full mandate remains active/PARTIAL/UNQUALIFIED.

2 December actual VL-process outage continuation:
[separate actual VM/VL dependency results](reports/DATABASE_DEPENDENCY_OUTAGES.md)
and [plan](plans/DATABASE-DEPENDENCY-OUTAGES.md) now include a new native file-log/
non-owner PG47/VL1.54.0 race case: stopped VL/closed listener/unavailable health,
two exact originals/accepted+unconfirmed receipts/released claims, indexed0/
failure delta2, honored stored due time and new authenticated PID with two scoped
queryable events. One new pass/zero skips/failures; both VL processes/PG exit0,
DB/role census0/0, no owned group and directory removed. Only opt-in log fixture
differs from preceding751 inputs, all product inputs match; no producer rebuild
or prior passed stage repeated. Full mandate active/PARTIAL/UNQUALIFIED; wider
failure/freshness/backpressure, lifecycle/IO/deployment, pre-existing data/current047
coordinated restore and enterprise capacity remain open.

2 December actual VM-process outage continuation:
[new worker/native-library/SQL/original/VM race evidence](reports/DATABASE_DEPENDENCY_OUTAGES.md)
and [plan](plans/DATABASE-DEPENDENCY-OUTAGES.md) retain exact originals and
retry_pending/offset0/released claim during a real owned VM stop/closed port.
The actual stored30s retry deadline is honored before a new authenticated VM PID
permits indexed offset1/query; revocation retains the original. One new case
passes/zero skips/failures; both VM processes/PG exit0, child DB/role census0/0,
no owned group and directory removed. Only opt-in test fixture changes;751 inputs
otherwise match preceding standalone scope, all product inputs unchanged, prior
passed stages not repeated. Full mandate active/PARTIAL/UNQUALIFIED; next VL
process outage/wider reliability, lifecycle/IO budgets and coordinated047 restore/
capacity. This is synthetic client-library data, not pre-existing VM-data recovery.

2 December standalone native-store reliability continuation:
[actual CPU/log/certificate/VM/VL evidence](reports/DATABASE_NATIVE_STORES.md)
extends the earlier client-library-only branch. Two actual race cases pass on
the same751-input current047 snapshot: actual kernel33 CPU series with settled
crash/restart/exact retry, and two log originals/real scoped VL plus generation2
renewal/lost replies/preserved provenance and actual historical VM visibility.
Corrected only a stale CPU test allowlist, authenticating its known bootstrap
seal and proving corrupt-copy refusal without mutation. Initial failure retained;
two successful labs clean, DB/role census0/0, no owned process groups. Actual59
producer inputs/hash justify reuse without rebuild. Only two skipped fixtures
differ from the prior full suite; product code unchanged and passed stages not
repeated. Full mandate active/PARTIAL/UNQUALIFIED for wider dependency failures,
freshness/backpressure, lifecycle/IO budgets, coordinated047 recovery and capacity.

2 December authenticated native-client VM continuation:
[actual native-library TLS/SQL/original/VM branch](reports/DATABASE_NATIVE_VM.md)
and [plan](plans/DATABASE-NATIVE-VM-QUALIFICATION.md) supersede only the prior
optional branch's NOT_RUN prerequisite. Reproduced missing query authentication;
fixture now authenticates/checks status and logs current schema. One race case
passes on PG17.12/current047 and authenticated VM1.154.0, with indexed receipt,
offset1/query and preserved exact original. Real client protocol with synthetic
sample, not standalone host measurement. Both labs clean, DB/role census0/0.
Only the previously skipped fixture differs from the prior751 inputs; production
inputs match and completed stages were not repeated. Full mandate remains active/
PARTIAL/UNQUALIFIED for standalone delivery, broader reliability, lifecycle/IO
budgets, coordinated047 restore and capacity.

2 December Phase4 metrics/logs continuation:
[VM response-completion correction and actual store evidence](reports/DATABASE_TELEMETRY_RELIABILITY.md),
[plan](plans/DATABASE-VM-WRITE-AMBIGUITY.md) and
[operating semantics](operations/DATABASE_OPERATIONS.md#telemetry-write-completion-and-ambiguous-outcomes)
record the reproduced false204 and safe bounded correction.131 focused race
passes/four opt-in skips; actual PG47/VM1.154.0 ambiguous-write/unchanged SQL/
explicit-retry/zero/missing case and separate VL1.54.0 scope/paging/analytics case
pass. Full backend vet/tests/build exit0,3151 passes/128 explicit skips;751 final
inputs agree. Failed baseline/fixture and post-test reporting parser are retained;
the actual VM case was independently read back, not rerun. All owned stores
stopped/removed; no operating service/migration/capture-state change. Full mandate
active/PARTIAL/UNQUALIFIED; broader reliability, native-to-VM delivery, lifecycle,
IO/deployment budgets and coordinated047 restore/capacity remain open.

2 December native capacity continuation:
[implemented observation/evidence](reports/DATABASE_NATIVE_CAPACITY.md),
[plan](plans/DATABASE-NATIVE-CAPACITY-OBSERVABILITY.md) and
[metrics contract](PLATFORM_METRICS.md#native-original-capacity-observations)
add fixed-memory copied native retained-capacity observations, with real age/
timestamp, invalid/unknown and other-handle limits. Scraping adds no native
filesystem/SQL scan or kernel-lock wait; admission still uses actual scans.
Fifteen functional race cases, scan/copy case, three actual native/SQL/protected
HTTPS cases and full backend vet/tests/build pass;3140 passes/127 explicit
skips,749 agreeing inputs. Child-only actual EFBIG preserves the original and
invalidates usage. No migration/layout/operating service/retention change.
Full mandate active/PARTIAL/UNQUALIFIED; next reviewed lifecycle/IO budgets,
VM/VL reliability and coordinated047 recovery/capacity, not cache-based deletion.

2 December populated flow continuation:
[SQL growth/bounds, safe errors and native pilot](reports/DATABASE_FLOW_STORAGE.md)
supersede the previous flow-measurement next action. Actual current SQL/HTTP
stops concurrent admission at5000, preserves duplicate/failed-batch state and
retains rows despite age. Fixed reproduced SQL disclosure and400/503 status
misclassification without changing known400 messages or storage/schema. Ten
race cases pass/one explicit native skip, then installed Telegraf1.40.3 pilot
passes separately with3 exact records/outage/restart/site checks. Current full
backend vet/tests/build exit0,3133 passes/127 explicit skips;745 inputs agree.
All owned clusters/children/roles removed; no operating service/retention change.
Full lifecycle/VM/VL/recovery/capacity mandate stays active/PARTIAL/UNQUALIFIED;
next bounded native capacity observation and reviewed lifecycle contracts.

2 December native payload continuation:
[source and actual three-cohort observations](reports/DATABASE_PAYLOAD_LIFECYCLE.md),
[lifecycle plan](plans/DATABASE-PAYLOAD-LIFECYCLE.md) and
[existing retention contract](RETENTION_AND_HOLDS.md) distinguish encrypted
native originals from SQL receipts/snapshot metadata and bounded flow evidence.
Two native cases pass in the retained initial run; a stale FIM hand-built
heartbeat drops permanent accounting and fails as it should. The fixture now
asserts that refusal, preserves actual reports and passes its full native/SQL/
race case separately. No receiver/storage/migration/lifecycle change. Native
footprints do not qualify retention, flow workload, actual VM, growth or capacity.
Only the previously skipped FIM test differs from the prior pool/full-suite
snapshot; production inputs are identical. Full mandate active/PARTIAL/UNQUALIFIED;
next populated flow/cap/atomic-failure and safe lifecycle/observability work.

2 December database admission continuation:
[DB-AUD-003/004 report](reports/DATABASE_POOL_OBSERVABILITY.md),
[operations](operations/DATABASE_OPERATIONS.md#current-pool-and-admission-policy--schema047)
and [metrics](PLATFORM_METRICS.md#postgresql-pool-and-workspace-admission) record
corrected clocks after admission, finite configurable setup and authenticated
pool/SQL/transaction phase/exporter instrumentation. Current25 focused/306 SQL
race cases plus1 batch case pass, zero test-level fails/skips; full backend vet,
3133 unit/component passes/124 declared skips and worker build exit0.744 source
inputs agree; original wrapper classification failure retained. No migration/
operating change; all owned clusters removed. Full mandate remains active/
PARTIAL/UNQUALIFIED. Next native payload lifecycle, remaining operation budgets,
VM/VL reliability and coordinated047 recovery/capacity; no fleet sizing claim.

2 December Phase3 command continuation: [current verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-command-center-and-wallboard-verification) and [task](../task.md#ui-015--phase-3-command-center-and-wallboard--2-december-2026) record the overview/wallboard nested command/estate integration. 25 runes components, zero diagnostics, 68 unit cases, 146 full Chromium cases and 8 extra visual cases pass; desktop top/estate/table, mobile dark/light and real fullscreen reviewed. Overall verification PARTIAL: concurrent collector test compilation blocks selected Go tests before execution; failures retained, sources preserved. Qualification remains UNQUALIFIED. Next: rerun command contracts after that repair and continue Dashboard Directory/Saved Dashboards against actual shared-view/dashboard capabilities. Full Phase 3–9 directive remains active.

2 December 2026 database source is now047: [log-work correction](reports/DATABASE_LOG_WORK_PLANS.md)
uses strict indexed clock classification/readiness plus bounded legacy merges,
preserving SQL clock/error/fairness/RLS and receipt authority.146 distinct SQL/
race events across matched scopes,2340 clock comparisons and48 actual implemented
plans qualify the component;10k due custom-plan22.942→0.667ms/4156→59 hits is a
point synthetic observation. All-legacy latency/buffer work is worse and retained.
Full backend vet/tests exit0 (3128 passes/112 skips); later skipped-dashboard-test
evidence drift is separately compiled/vetted.001–046 unchanged,047 frozen;
all owned clusters stopped/removed. No operating migration/service action.
Next DB-AUD-003/004 workspace/pool wait/hold/deadline/observability measurements.
Full six-phase mandate remains active; capacity/coordinated047 restore/production
UNQUALIFIED.

2 December Phase 2 continuation: [shell verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-2-verification) and [task](../task.md#ui-015--phase-2-global-design-system-and-shell--2-december-2026) record implemented global token/font/theme/shell consolidation.24 runes components, zero diagnostics,61 unit cases and129 Chromium cases pass, zero skips/flakes; covered WCAG 2.2-tag checks and eight dark/light desktop plus mobile/finder visual reviews pass.232/64/56 geometry, independent scrolling and truthful manual snapshot/context controls are active. Full directive remains IN_PROGRESS/UNQUALIFIED for complete routes/installed/production. Next authorized batch: Command Center and Operations Wallboard actual nested command-center/estate integration; retain all concurrent database/collector work.

2 December agent fork: [source/backend audit](../aether-agent/docs/aether/FORK_AUDIT.md),
[six designs/entry index](../aether-agent/docs/aether/README.md),
[full seven-stage plan](plans/AETHER-AGENT-FORK.md) and
[actual verification](../aether-agent/docs/aether/VERIFICATION.md) are recorded.
All6,554 files of pinned public upstream commit a88640e3 match, with3 pre-existing
READMEs; no imported original changed. Linux native CLI/runtime/producer/private
health/lease foundations, new-code/race tests, selected core/CLI tests, supported
vet and default full-registration binary/process checks pass at their declared
scopes. Full request remains IN_PROGRESS/PARTIAL/UNQUALIFIED; broad test timeout,
raw generated-parser vet diagnostics, central delivery/offline/management/device/
packaging and Windows gates remain explicit. Next is Stage4 secure existing204
metric-ingress acknowledgement and durable outage/restart qualification, reusing
current NOC authority. No deployment or production change. See
[task record](../task.md#agent-fork-001--telegraf-fork-audit-and-linux-foundation--2-december2026).

2 December Phase 1 continuation: [current verification](AETHER_ATLAS_VERIFICATION_REPORT.md#phase-1-verification)
and [task record](../task.md#ui-015--phase-1-svelte-5-runes-migration--2-december-2026)
supersede the earlier missing-PATH/browser limitation for this frontend scope.
All19 active Svelte components now use runes; compiler gate, zero Svelte
diagnostics,8 unit-test files, production build and114 Chromium cases pass with
zero frontend skips/flakes. Actual asset/incident detail shapes, bounded history,
late reads and retained response identities are covered;8 final desktop captures
were reviewed. Go 1.26.10 explicit path:17 scoped contracts/vet pass;1 live-pgx
skip (`NOC_TEST_ADMIN_URL` absent). Installed/full-route/production remains
UNQUALIFIED. The full directive stays active. Next authorized work is
[Phase2 token/shell consolidation](AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md#phase-2--design-system-and-shell),
including contained/collapsible navigation,24px titles and truthful status
semantics. Preserve all concurrent database/collector work and rollback evidence.

2 December database Phase2 runtime-domain repair: [report](reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md)
records additive schema044,13 repaired RLS/grant integrations,17-family-table
capability readiness and a reproduced/repaired Zeek key-identity fence. Actual
final PG17.12 race scope passes185 events/zero skips including117 drift cases
and retained96-table043→044 upgrade/full replay. Full backend vet/tests pass
(3112 test/subtest passes;97 declared skips). All owned clusters removed; no
production migration/service operation. Full audit remains IN_PROGRESS/PARTIAL/
UNQUALIFIED. Next: DB-AUD-002 measured bounded SQL pager selection, followed by
remaining optimization/store/lifecycle/recovery/capacity phases. Phase1 records
remain explicitly frozen043 rather than being rewritten as current qualification.

2 December database audit baseline: [Phase1 report](reports/DATABASE_AUDIT.md),
[all96 tables/43 migrations](reports/DATABASE_SCHEMA_INVENTORY.md),
[ownership](architecture/DATA_OWNERSHIP_MATRIX.md),
[isolation](architecture/TENANT_ISOLATION.md),
[operations](operations/DATABASE_OPERATIONS.md) and
[performance/capacity](reports/DATABASE_PERFORMANCE_BASELINE.md) are saved
before application edits. Actual isolated PG17.12 apply/replay/core RLS and
pooled pgx checks pass with zero skips;467 source identities still match and
owned cluster cleanup passes.13 newer tables lack runtime grants and RLS;
next is a reproduced, additive Phase2 integration repair. Full mandate stays
IN_PROGRESS/PARTIAL/UNQUALIFIED; no capacity/current-schema restore/production
claim. Existing backup/retention runbooks retain their authority and limits.

2 December Splunk diagnosis: [actual installed inspection](reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#missing-input-diagnosis--2-december-2026)
confirms the old 29 real file monitors were not migrated; only an empty test file
is enabled and journald is disabled. The service has restarted since the earlier
copy, and current Atlas readiness/storage/TLS checks pass. Diagnosis is verified;
restored delivery remains UNQUALIFIED. Next: real input migration with explicit
service-account access/capture-boundary checks, then exact delivery proof. No
runtime or permission change was made. The broader database audit stays unfinished.

Updated: 2 December 2026. This is a navigation and continuity index, not a second implementation registry or a production certification. Read current source and the evidence relevant to the active task; historical summaries can lag ongoing development.

2 December Phase 0 continuation: the current active Svelte/Go/OpenAPI/storage
source was re-inspected against the enterprise directive. The six required
reports now exist: [master audit](AETHER_ATLAS_MASTER_ENGINEERING_AUDIT.md),
[design system](AETHER_ATLAS_DESIGN_SYSTEM.md), [page specifications](AETHER_ATLAS_PAGE_SPECIFICATIONS.md),
[API matrix](AETHER_ATLAS_API_CAPABILITY_MATRIX.md), [roadmap](AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md)
and [verification report](AETHER_ATLAS_VERIFICATION_REPORT.md). The topology
route now renders the existing bounded authorized `/topology/graph` contract
with cursor paging, filters, provenance and explicit limitations; it no longer
uses the legacy asset-service relationship table as its primary view. Frontend
check/tests/build pass with Node 24 and zero skips/diagnostics. Go/browser/
installed acceptance remains open because Go is unavailable in this environment
and no live installation was commissioned. Scoped IMPLEMENTED/PASSED,
qualification UNQUALIFIED; roadmap work remains active.

21 November requested Splunk location: the [current host runbook](../deployment/splunk-forwarder/README.md)
now uses `/opt/splunkforwarder/etc/system/local` for all five configuration/TLS
files. Existing instance server settings are preserved by a narrow CA merge;
client/CA paths reference system-local. Private backup, native btool and byte/
permission checks pass; the service was not restarted (PID 646887 before/after).
[Placement evidence](reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#requested-system-local-placement--21-november-2026)
supersedes the earlier app-local location. Delivery remains NOT_RUN; journal is
disabled. Next: operator activation and exact proof, then collection commissioning.

21 November installed-forwarder follow-up: [current operating instructions](../deployment/splunk-forwarder/README.md)
and [removal/copy evidence](reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#old-runtime-removal-and-host-app-copy--21-november-2026)
supersede the earlier two-active-services/staged-only state. At user request,
the old user service and project-local package are deleted, with verified private
recovery state retained. The five app files are copied into `/opt/splunkforwarder`
and actual host native btool/hash/permission checks pass. The installed service
is active with unchanged PID and was not restarted to load the app. Delivery is
NOT_RUN; journal remains disabled. Next: operator activation/exact event proof,
then journal commissioning; private API/custody handoff remains unimplemented.

21 November natural anomaly readiness: [actual observations and input requirements](log-intelligence/ANOMALY_DETECTION.md#17-natural-readiness-and-behavioral-input-requirements--21-november-2026)
supersede the earlier below-minimum/zero-anomaly snapshot. Engine detecting;
at 03:52:05 local two volume baselines ready (21/20), three learning (15/1/1),
two anomalies in aggregate and the first inspected anomaly linked to a firing
alert. Behavioral has no baseline; complete sampled-day input is only 12 eligible
auth/IAM events against 20 prior observations per user. The page now explains
those prerequisites. Typecheck, 48 frontend tests, build and 34 selected Chromium
cases pass. Detector settings and the UI check's 34 authored rule records are
preserved; 33 remain catalogue rules. Scoped IMPLEMENTED/PASSED, qualification
UNQUALIFIED for accuracy/behavioral/full release/production. No runtime mutation
or restart. Next: genuine source commissioning and per-user observation, then
independent adjudication; external image non-equivalence stays open.

21 November queued enterprise transformation: the [retained user master brief](plans/AETHER-ENTERPRISE-TRANSFORMATION.md)
starts **after** the existing Svelte migration is finished and verified.
Enterprise implementation is NOT_STARTED; this is requirements recording, not
the Phase 1 audit. Phase 1 inventories actual routes/APIs/data and produces the
five named reports, then stops for explicit **“Proceed to Phase 2”** before
enterprise frontend edits. Proposed chart/graph installations require approval;
later turns stay within one phase and 2–3-module batches, with Svelte-check,
build and zero modified-file compatibility syntax at phase completion.
The current manifest lacks Tailwind/chart/graph/Svelte-check packages and active
components use compatibility syntax; the later audit must reconcile those
baseline facts rather than assuming the requested target is already installed.

21 November Svelte handover/maintenance: [bounded continuation](reports/SVELTE-HANDOVER-MAINTENANCE-20261121.md)
restores packet preparation/history/category paging/incoming acceptance and exact
maintenance target/expiry proposal/review/approval/cancellation. Frozen capture
stays separate from current bounded context; source faults and security paging
are not treated as recovered by maintenance. TypeScript,48 frontend tests,
production build,81 current Chromium cases and seven existing backend handler
contracts pass with zero skips. Covered mobile/desktop accessibility checks and
fixture screenshots pass inspection. Full migration remains IN_PROGRESS and
installed/production qualification remains open. Next: exact Command Center/
wallboard projection and completeness contracts, then remaining audit parity.

21 November host-installed Splunk UF: [ready configuration and administrator steps](../deployment/splunk-forwarder/README.md)
target the existing `/opt/splunkforwarder` system service as `splunkfwd`, instead
of extracting another project-local package. Preparation and isolated native
btool validation pass; actual installation/cutover/delivery are not performed.
The private bundle includes only the existing client identity and CA certificate.
[Continuation evidence and boundaries](reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#host-installed-forwarder-configuration--21-november-2026)
record two active services, required journal permission review, the private API/
custody file handoff gap and old helpers' unchanged project-local target.
Next: reviewed administrator install, old-service stop and exact delivery proof.

21 November approved runtime follow-up: [actual baseline progress](log-intelligence/ANOMALY_DETECTION.md#16-approved-runtime-follow-up--21-november-2026)
supersedes the staged-only operating status below. Preflight already found a
concurrent reload containing the bounded-reader path, so no redundant service
restart was sent. Three volume baselines advanced 11/10/7→13/12/8 samples; API
readiness, later real UF intake/search and actual browser reads pass. Six
configurations/two enabled and 33 rule records remain preserved. Scoped local
verification PASSED; full release/accuracy/behavioral coverage UNQUALIFIED.
The externally built Go 1.26.0 image differs from the staged/tested Go 1.26.10
candidate; no whole-image equivalence is claimed. Next:20 complete samples and
source/user qualification, with supported-toolchain release review separate.

21 November Svelte paging/on-call: [bounded continuation report](reports/SVELTE-PAGING-ONCALL-20261121.md)
restores the outbox, delivery/event evidence, current responder and weekly/monthly
coverage, ordinary shift/route proposals and independent approval/cancellation.
Exclusive route mounts and aborted superseded reads replace CSS-hidden duplicate
views; closed mobile navigation no longer remains focusable. All 38 frontend
checks, 53 current production-preview Chromium cases and nine existing backend
top-level contracts pass, zero skips. Browser fixtures do not qualify live paging
or production operation. This supersedes the migration's earlier missing-Chromium
limitation. Full migration IN_PROGRESS; next: handover/maintenance and remaining
action/projection parity, including explicit recurrence/replacement boundaries.

21 November enabled-detector investigation: [oversized cold-start repair](log-intelligence/ANOMALY_DETECTION.md#15-oversized-cold-start-window-repair--21-november-2026)
fixes a reproduced source path that exhausts the anomaly deadline paging an
oversized day before smaller-window fallback. Exact counts now enforce unchanged
anomaly 50,000/rule 100,000 budgets early; no partial evidence or reduced samples.
Five new regressions,30 scoped platform tests normally/under race,118 logintel
tests, vet/build and 1 separate actual disposable lifecycle pass; explicit live
opt-in skips remain recorded. Source IMPLEMENTED/scoped PASSED; candidate staged,
running backend not reloaded and installed/accuracy/production UNQUALIFIED.
At 02:42 local Core had two enabled configurations, learning and zero baselines/
anomalies; a concurrent behavioral activation was observed and preserved.
Next: explicitly approved shared-stack reload, then read-only baseline/result
observation. Per-attempt progress/error reporting and source fields remain open.

21 November anomaly detector controls: [active Svelte continuation](log-intelligence/ANOMALY_DETECTION.md#14-active-svelte-detector-controls--21-november-2026)
restores separate Enable/Disable, explicit revision/settings review, exact
CSRF/version updates and stored confirmation. Backend engine/storage/baseline
state stays separate from the bounded configuration list; failures, permissions
and late-scope replies are handled explicitly. TypeScript, 29 frontend tests,
production build, 34 Chromium cases and 4 existing backend contracts pass.
Actual local read at 01:58 Africa/Tripoli on 21 November reports six configured,
one already enabled, engine learning, zero baselines/anomalies; all detector and
33 rule records unchanged. IMPLEMENTED/PASSED for this bounded control route;
operational/full migration/production UNQUALIFIED. No live configuration write
or manual evaluation. Next candidate: read-only source/worker/baseline review
of the existing learning state; remaining action/editing parity stays open.

21 November collector replacement: [LOCAL-OPS-004](../task.md#local-ops-004--replace-local-sentinel-with-splunk-universal-forwarder--21-november-2026)
selects real Splunk UF10.6.2.5 with Atlas as the pinned raw-mTLS destination.
Independent user-service lifecycle, native journald/checkpoint, exact originals,
real browser and TLS denials pass locally. Sentinel autostart/process/listener and
old-source enablement are retired; all10,000 pending native events/keys/history
remain retained. [Report and limits](reports/SPLUNK-FORWARDER-CUTOVER-20261121.md)
record raw no-ACK delivery, file overlap and superseded scripted-journal fragments.
IMPLEMENTED/PASSED for local cutover; fleet/lossless/recovery/production UNQUALIFIED.
Next: operate UF/renew TLS; old quarantined-receipt recovery is separately scoped.
Operational continuation adds `make forwarder-status`: actual UF-owned receiver
socket, TLS identity/expiry, readiness and separate acceptance/search clocks.
All19 scoped Python checks and live Make/Python reads pass. No runtime restart or
security change; an observed SIGKILL sender remains unknown. The report records
this bounded follow-up and actual certificate renewal dates.

21 November log explorer: [bounded active-console continuation](reports/LOG-EXPLORER-REFINEMENT.md#active-svelte-explorer-continuation--21-november-2026)
restores query/time/order/page controls, honest counts, exact cursor boundaries,
safe expansion, paused refresh and masked detail/separate audited original
inspection in the existing Svelte entrypoint. TypeScript,20 frontend tests,
production build and all 20 current Chromium cases pass, including 11 explorer
cases and five neighboring P 0 route assertions. Actual local search 100 rows/
303,377 matches and Next/Previous preserve query/bounds/cutoff;33 rule records
unchanged. IMPLEMENTED/PASSED for this bounded scope; operational detection/full
migration/production UNQUALIFIED. Original denial/digest evidence is fixture-only;
ordinary local search audit/history persists. Archived React failures stay
historical. Next candidate: remaining histogram/export/save/streaming/evidence
parity and representative installed acceptance, as scoped in the
[plan](plans/SVELTE-LOG-EXPLORER-PARITY.md).

21 November log rules: [active-console continuation](log-intelligence/DETECTION-RULES.md#active-console-continuation--21-november-2026)
preserves ADR-050's concurrent Svelte migration and restores this feature on the
served Detection rules route. Versioned Enable/Disable/historical testing,
independent review and pinned19 mapped/14 unmapped references are verified.
Ten frontend checks, production build and all9 current Chromium cases pass;
actual local33-rule UI/API reads preserve32 draft/one testing. Legacy archive
retained. IMPLEMENTED/PASSED for this bounded route; full migration/operational
accuracy/production UNQUALIFIED. The old React explorer failures stay historical,
not passing current tests. Next: reviewed source-qualified rule activation;
full explorer parity remains in the separately authorized migration work.

21 November Svelte migration: [UI-015](../task.md#ui-015--svelte-console-migration-and-dashboard-audit-foundation--21-november-2026)
now serves a complete Svelte 5 console through the Vite entrypoint. The shell
covers authentication, workspace/site scope, grouped navigation across all
audited areas, command-center priorities, queue-first records, source-backed
investigation, versioned response controls, log explorer/rules/detectors,
handover/maintenance, paging/on-call and the remaining dashboard/governance
destinations. The formerly generic destinations use the scoped maturity
workspace and preserve loading, failed, successful-empty and unknown states.
React packages and the active React entrypoint are removed; the prior
implementation remains only as the non-served rollback archive
`frontend/archive/react-console-legacy.tar.gz`. TypeScript, 49 frontend tests,
production build and 82 production-preview Chromium cases pass with zero
failures/skips. Installed identity, persistence, collector, load, cross-browser
accessibility and production qualification remain open.

20 November log rules: [Enable/Disable and MITRE ATT&CK references](log-intelligence/DETECTION-RULES.md#enabledisable-controls-and-attck-references--20-november-2026)
are IMPLEMENTED with existing independent approval/version/testing requirements.
All33 catalogue IDs have pinned20.1 dispositions (19 mapped/14 unmapped); new
findings retain immutable reference provenance. Scoped17 Go tests/races,16
components,25 contract checks, build/vet and five new browser workflows pass;
actual local33-rule controls/mappings are verified. Broader browser27/29 is
PARTIAL: both explorer failures reproduce with the original component overlay
and remain in UI-014/DASH-UI-001. Operational accuracy/production UNQUALIFIED.
No automatic rule enablement or migration. Next: existing explorer acceptance
follow-up and independently reviewed source-qualified rule activation.

20 November memory policy: [fixed-cap removal](reports/LOCAL-COLLECTOR-DASHBOARD-20261120.md#fixed-memory-cap-removal--20-november-follow-up)
removes the768MiB byte allowance and default Compose1GiB container cap. Local
restart/readiness/real Chromium search,21 focused Node cases and Compose rendering
pass; host-aware automatic sizing replaces the byte cap. Upstream's query guard
remains. No Compose deployment or data reset; intake recovery remains separate.

20 November investigation: [UI-LOG-012](reports/ENTERPRISE-INVESTIGATION-WORKFLOW.md)
applies all four accepted engineering-brief corrections and implements the host →
logs → authorized original → incident-evidence handoff in the existing stack.
Authority-scoped context preserves exact bounds, filters, cursors and event
references; originals are never cached. Seven new production-browser workflows,
339 frontend cases, type/build/font checks and 11 scoped backend tests normally
and with race detection pass. Overall verification PARTIAL: broader Chromium
32 passed/two shared-style failures, retained in UI-014/DASH-UI-001. Installed,
load and recovery acceptance remain UNQUALIFIED. Next: the recorded navigation/
font acceptance follow-up, then commissioned representative installed evidence.

20 November catalogue installation: [all 33 rule drafts/configurations](log-intelligence/DETECTION-RULES.md#local-catalogue-installation--20-november-2026)
are present in local Core network:32 new drafts plus the existing SSH rule in
testing. Actual API create/readback/scope/definition/preservation checks pass;
no missing/duplicate catalogue IDs, enablement or product-code change. Research
rules and six anomaly detectors unchanged. IMPLEMENTED/PASSED for configuration;
operational qualification UNQUALIFIED. Next: per-rule telemetry/threshold/site
review, historical tests and independent activation through the existing workflow.

20 November local operation: [collector/dashboard repair](reports/LOCAL-COLLECTOR-DASHBOARD-20261120.md)
separates Sentinel failure from the development console and fixes retained-history
search memory use. Thirteen focused Node cases, logintel package/vet and actual
browser/API/index reads pass. The10,000-event native queue still encounters
quarantined `protected_original_missing` receipts; its originals and approvals
are retained. Host metrics are disabled in this approved profile. Next: reviewed
outbox-to-receipt/original recovery and a commissioned metrics profile.

20 November live anomaly check: [current activation and verification](reports/LOG-ANOMALY-REVIEW.md#live-activation-check--20-november-2026)
finds all six detectors disabled in both local workspaces: no baselines/anomalies,
VictoriaLogs available and 311,586 shared-journal events retained. Fresh 49 Go
top-level passes include a separately executed disposable actual-store lifecycle;
one frontend control test and three Chromium fixture workflows pass. Initial
opt-in skips and Node 26 versus README Node 24 scope are explicit. Assessment
IMPLEMENTED/PASSED/NOT_APPLICABLE; operational accuracy/capacity UNQUALIFIED.
No live enablement or product change. Next: reviewed detector activation when
commissioned, then baseline/signal verification. Earlier review findings below
describe their pinned older source; current running overview reports stats-v2.

20 November Sentinel review: [current-source gaps and operator questions](reports/SENTINEL-REVIEW-20261120.md)
records existing host PID3370926 as the duplicate-instance cause, missing archive/
remove and direct SMTP/Outlook/Telegram/SMS setup, rejected dashboard starter YAML,
retained quotas, typed head blocking and remaining estate/recovery acceptance.
Scheduled renewal/signed configuration/Debian lifecycle/FIM incidents and the
80-record index batch already exist; older missing claims are historical. Review
IMPLEMENTED/PASSED/NOT_APPLICABLE:269 Go top-level passes/34 explicit skips,
40 named frontend passes, scoped vet/build and template reproduction. No product
or live change; full Sentinel UNQUALIFIED. Next: bounded template/startup guidance
correction, then removal/channel design when implementation is commissioned.

20 November anomaly review: [DET-013 correctness and dataset review](reports/LOG-ANOMALY-REVIEW.md)
confirms incremental-history, cooldown/occurrence and sequence-duration gaps with
eight synthetic probes. Full logintel121 passes/two explicit live-store skips;
this verifies the review, not corrected behavior. Remediation NOT_STARTED and
product UNQUALIFIED. Loghub2.0 supplies parser annotations; AIT supplies dataset
analysis/sequence provenance. Neither new benchmark ran. Next: correctness fixes
when authorized, before independent parser/sequence accuracy evaluation.

20 November topology: [NET-004 parallel-link regression](reports/TOPOLOGY-INTEGRATION.md#parallel-links-regression--20-november-2026) verified at the Go package boundary and through the HTTPS API on disposable PostgreSQL 17.12, including exact peer ordinals and site isolation. Native-device and production qualification remain open.

20 November explorer: [Log Intelligence refinement](reports/LOG-EXPLORER-REFINEMENT.md)
is IMPLEMENTED/PASSED for the existing React/Vite visual scope. Type/build,
290 frontend cases, 38 production-build browser cases and local font/typography
checks pass; installed/production remains UNQUALIFIED. Compact status, readable
path-safe previews, complete expansion, truthful totals/parse states and table/chart
polish preserve operational workflows. Next: separately authorized representative
installed-data operator acceptance; see UI-LOG-011 in [task.md](../task.md).

20 November local Sentinel: [expanded host-log activation](reports/LOCAL-HOST-LOGS-20261120.md)
keeps all25 discovered current host files plus API/whole live journal enabled.
Protected access now passes; all six installer files reached capture checkpoints,
and exact June originals/historic search are verified. Source timezone is corrected.
The51-snapshot finite import continues; full receipt/index verification remains
PARTIAL.7,053,239 older journal records and six large files are verified encrypted
archives, not complete searchable history under the one-million-record bound.
Next: monitor/reconcile the already-running finite import. Broader production
qualification remains open; old stores/concurrent changes are preserved.

17 November repository audit: the targeted centralized-typography lint violation
in `topology.css` is fixed. Node 24 typecheck,256 frontend component tests, production
build/font checks, Python443 tests/184 explicit prerequisite skips, and a local
188/188 browser E2E run pass. The E2E run used a temporary Chromium153 package,
not the pinned Playwright Chromium156; this does not qualify installed/production
behavior. Lazy-loaded operator workspaces reduced the built entry chunk from
961.62kB to352.54kB (106.64kB gzip); the largest deferred chunk is79.91kB and the
Vite large-chunk warning is gone without raising its threshold. Go and local
PostgreSQL17 remain unavailable. Feature-catalogue consistency remains blocked by
seven absent historical evidence artifacts. None of these checks certify product
or production readiness. See the [scoped audit report](reports/REPOSITORY-AUDIT-2026-11-17.md).
Its implementation reads per-socket `PACKET_STATISTICS` with explicit
measured/unsupported/unknown states. GitHub Actions run
[44160161672](https://github.com/KingKnull/NOC/actions/runs/44160161672) passed
scoped Go race tests, platform integration compilation, vet, and build. Its hosted
runner denied the required isolated user/network namespace, so native saturation
and PostgreSQL/API acceptance were explicitly `NOT_RUN` and remain unqualified.
See the [plan](plans/TOPOLOGY-CAPTURE-LOSS-ACCOUNTING.md) and [task record](../task.md).
The Verify workflow now defers the strict catalogue check until after independent
CI suites so its known missing-file blocker cannot mask their results. The broader
P0–P3 roadmap and installed/production gates remain open.

## Engineering policy

Root [AGENTS.md](../AGENTS.md) and the [Principal Engineer charter](PRINCIPAL-ENGINEER-SPEC.md) govern repository work. The product is strictly AI-free under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Prior optional AI feature IDs remain historical records and are excluded from implementation. One primary agent works within the current user-authorized task.

## Authoritative records and architecture entry points

Current continuation: [NET-SNMP-002](../task.md#net-snmp-002--approved-snmp-planapprove-run-workflow-with-protected-credential-transport)
adds the approved SNMP plan/approve/run workflow with protected credential
transport under [ADR-042](decisions/SNMP_PLAN_WORKFLOW.md) over the ADR-041
engine. Schema 33 (`snmp_plans`/`snmp_runs`) carries state machines, approval
separation, immutability/revocation fences, RLS, capacity caps and a
regenerated recovery bridge. Secrets travel only as operator-provisioned
`NOC_SNMP_CREDENTIALS[_FILE]` profiles referenced by `credential_ref`; they
never enter requests, store, audit/changes or responses and working copies are
zeroized. Plan → independent approve → revoke/run workflows verify profile
hash and binding at start and before admission; collected LLDP neighbor rows
are admitted only as ordinary `topology.Batch` through the governed pipeline
with idempotent receipts, provenance and generation publication. Mid-run
revocation suppresses admission (`authorization_changed`, zero rows published);
`max_rows` truncation is explicit; completed evidence is immutable. Four
platform workflow tests pass (governance/secret-exclusion with a store-wide
secret-leak scan, mid-run revocation + truncation, real UDP loopback
engine/agent publication, secret bounds); snmp engine tests remain green;
frontend typecheck and 266 component tests pass; OpenAPI regeneration is
additive. The increment is IN_PROGRESS/PARTIAL/UNQUALIFIED pending independent
acceptance; ARP/FDB/interface/cable/circuit/VLAN/dependency discovery and
estate qualification remain queued.

Previous continuation: [NET-SNMP-001](../task.md#net-snmp-001--bounded-read-only-snmpmib-acquisition)
adds the bounded read-only SNMP/MIB acquisition engine under
[ADR-041](decisions/TOPOLOGY_SNMP_ACQUISITION.md): `backend/internal/snmp` is
read-only by construction (GET/GETNEXT/GETBULK only; write PDUs unconstructible
and refused at receipt), supports SNMPv2c and SNMPv3 authPriv with bounded
approved budgets and bounded LLDP-MIB identity decoding into the existing
neighbor contract with explicit unmapped states. All 20 package tests pass
including actual loopback UDP integration for both protocol variants; `-count=3`
and `-race` pass; gofmt/vet and focused Topology/History regression against the
restricted PostgreSQL 17.9 lab pass. Frontend typecheck, 262 component tests,
production build, typography/assets and all 80 contrast checks pass; all 28
topology E2Es pass under a temporary Chromium 153. Earlier continuation
records ([NET-TOPOLOGY-004](../task.md#net-topology-004--kernel-drop-accounting-and-topology-navigation)
and [NET-TOPOLOGY-005](../task.md#net-topology-005--retained-source-observation-comparison))
remain retained in the task record and evidence directory.
frontend verification pass (262 component tests, all 28 topology E2Es); backend
gofmt/vet and focused topology/history tests pass with `-race` against the memory
store and disposable restricted PostgreSQL 17.9 after bootstrapping go1.26.11
from official sources in this restricted network. The full backend race suite
passes 23 of 25 packages, including every topology, history, recovery and
logcollector test; the two failing packages predate this increment and lie
outside its code (one signed fixture review drift case in internal/platform;
three internal/sentinel mutation cases needing finer stat timestamp resolution
than this sandbox kernel provides). The task remains
IN_PROGRESS/PARTIAL/UNQUALIFIED pending independent acceptance. Approved
read-only SNMP/MIB acquisition remains in the executable queue.

Previous continuation: [NET-TOPOLOGY-003](../task.md#net-topology-003--native-passive-neighbor-acquisition)
implements finite receive-only Linux LLDP/CDP acquisition, observer-scoped stable
rows/latest withdrawals, protected durable exact HTTPS delivery and real topology
original/intake views under [ADR-038](decisions/TOPOLOGY_NATIVE_CAPTURE.md).
Scoped verification PASSED: actual isolated packet sockets/3 tests, actual API/
restricted PostgreSQL/2 races, independent602 source/archive/13 artifact identities,
current check/test/build, and actual normal/race console7 phases/22 reads each.
NET-004/NET-008 source coverage is partial; device/fleet/loss/host-loss/production
qualification remains UNQUALIFIED. [Evidence](reports/TOPOLOGY-NATIVE-INTEGRATION.md),
[procedure](TOPOLOGY_NATIVE_CAPTURE.md), [handoff](../planning/CODEX_HANDOFF.md).
Next local work: measured AF_PACKET kernel-drop/receive accounting and isolated
saturation tests, then approved read-only SNMP/MIB acquisition. Historical complete
capture/recovery labs below retain their frozen source scope and must not be rerun
without a new justified change/failure. No production operation occurred.

Previous continuation: [NET-TOPOLOGY-002](../task.md#net-topology-002--signed-profile-governance-recovery)
implements the missing signed current-profile recovery vector under
[ADR-037](decisions/TOPOLOGY_PROFILE_RECOVERY.md) and
[the plan](plans/TOPOLOGY-PROFILE-RECOVERY.md). Payload schema2, additive032,
same-transaction import and exact original-row review are IMPLEMENTED. Scoped
verification PASSED:162 actual SQL races/8 logical-restore events,real HTTPS/React
normal/race7 phases each,full backend2664 pass events/90 skips,Python443 tests/
134 skips and vet. Physical001/independent verifier pass8 physical races/zero
skips,45 SQL events,four target pairs/all80 tables/two workspaces,943.53s and
574 sources/501 artifacts/34 signatures/16 prefixes with no source deltas or
cleanup failures. It proves one explicitly signed synthetic later profile
revocation per target pair,not independently latest-source custody.
[Integrated evidence](reports/TOPOLOGY-RECOVERY-INTEGRATION.md).
Next local work: native NET-004 read-only LLDP/CDP acquisition using the existing
source/profile/credential boundaries. Existing schema031 results below
remain historical evidence for their frozen sources. Normal recovery release,
native discovery and production qualification remain open.

Active next work: [NET-TOPOLOGY-001](../task.md#net-topology-001--reported-neighbor-topology-vertical-slice)
implements real reported-neighbor admission, retained PostgreSQL links/generations
and React topology/profile/governance views under [ADR-036](decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md)
and [the accepted plan](plans/TOPOLOGY-NEIGHBORS.md). User explicitly requested
subagents and asked about topology dashboards. Backend/database/frontend ownership
and exact next checks are in [handoff](../planning/CODEX_HANDOFF.md). Implementation
IMPLEMENTED for the bounded slice,verification PASSED for its declared scope,qualification UNQUALIFIED; no native acquisition,
full automatic-topology or production claim. Existing inventory authority and
schema030 evidence remain preserved. [Final integrated checks](reports/TOPOLOGY-INTEGRATION.md)
pass actual restricted PostgreSQL/HTTPS/browser,54 SQL races,8 encrypted logical
restore events,251 frontend units,183 full browser cases,full backend2625 pass
events/77 skips,Python443 tests/136 skips and full build. Earlier approval/site/
geometry/contrast/runner failures are retained. Current physical003 and its
independent verifier pass8 physical races/45 transaction events,four target pairs/
all80 tables,nonempty topology/profile preservation,566 source/501 artifact/
34 signature/16 prefix checks and cleanup. Current source agrees. Physical002
was interrupted/incomplete and physical001 covers frozen earlier DDL. Next local
dependency: signed current-profile checkpoint/recovery authority; no normal
recovery release or full automatic-topology qualification is claimed.

17 November user-authorized frontend/backend/database increments: frontend
fleet import validates whole response bindings, preserves exact retries and
fences stale authority/session results; backend operational SSE rechecks current
session/site authority and bounds transport; runtime PostgreSQL admission now
rejects inherited/assumable administration/ownership/host/global-write powers.
Separate actual pooled workspace isolation covers concurrent commits, blocking,
rollback/error/cancel/reset and cross-scope denial. Reports:
[import](reports/INVENTORY-IMPORT-RESPONSE-SAFETY.md),
[stream](reports/OPERATIONAL-STREAM-HARDENING.md),
[frontend stream](reports/OPERATIONAL-STREAM-FRONTEND.md),
[admission](reports/RUNTIME-DATABASE-ADMISSION.md),
[pool](reports/POOLED-WORKSPACE-ISOLATION.md).
Their scoped tests pass with exact limitations; full catalogue capabilities and
installed/production qualification stay open. Frontend sustained-stream refresh
and CLOSED-stream recovery source is implemented with237 unit/15 browser passes;
its165 captured/201 frozen inputs,277 artifacts and current scoped App/helper agreement independently verify. Earlier typography/inventory
captures do not automatically qualify later shared frontend changes.

[Recovery JSON/clock corrections](reports/RECOVERY-ORIGINAL-JSON-GUARD.md) pass135
actual PG17.12/schema030 race events/zero skips/three repetitions plus vet,
cleanup and independent verification. Retained old-code SQL reproduces actual
unknown-key erasure; the Go evidence phase now refuses before mutation. Exact
relational audit/lifecycle clocks are checked. Unknown-key reconciliation remains
unsupported pending a migration; trusted SQL is outside this Go guard.
Frozen physical installed008 independently passes four target pairs/all77 tables,
eight race events/zero skips/980.04s and32 SQL events. Final physical installed010
PASSED8 race events/zero skips/four targets/all77 tables/987.07s and45 actual
SQL events. Independent555 source/497 artifact/34 signature/16 prefix verification
and owned cleanup pass with no owned source deltas, including eight distinct
unsigned actual check observations/digests. Full newer physical controls/holds/
ledger/custody/DEP-012/G4 remain open.
[Final aggregate](../artifacts/verification/physical-original-rows-20261117/summary-final.json).
[Handoff](../planning/CODEX_HANDOFF.md) retains live handles/next action.

Current full backend passes2614 events/69 named external skips; full vet and
combined build pass. Python suite passes442 tests/136 declared skips. Final
`make verify` passed (current local check/test/build scope). Earlier /tmp ENOSPC, noncanonical scratch paths and
missing npm PATH failures are retained; no security/test requirement is relaxed.
The catalogue consistency check still fails absent historical telemetry-capacity-021.json;
no evidence is invented and no production readiness claim is made.

17 November [transaction-local gate/audit integrity](reports/ROADMAP-PHYSICAL-PROOFS.md#transaction-local-gate-and-audit-integrity--17-november-2026)
closes the reproduced unchanged-receipt tamper gap in physical quarantine retry
and both access/evidence phases, including legacy consumers. Frozen installed001
passes four target pairs/all77 tables,8 race events/0 skips/599.12s,27 actual SQL
events/0 skips,545 scoped race events/15 named external skips, scoped vet and
owned cleanup. [Verified aggregate](../artifacts/verification/physical-gate-integrity-20261117/summary.json)
checks545 frozen source identities/441 hashes/30 signatures/16 log prefixes/
retained receipts with no source deltas. Bounded IMPLEMENTED/PASSED/PILOT_VALIDATED;
full physical/DEP-012/G4 stays IN_PROGRESS/PARTIAL/UNQUALIFIED. Failed before001
is retained defect evidence. No migration, dependency, runtime grant or production
change. Next: complete fresh physical original/reference/unknown-field/newer
restriction/hold/ledger review; [handoff](../planning/CODEX_HANDOFF.md) records it.

17 November [physical quarantine and current-authority phases](reports/ROADMAP-PHYSICAL-PROOFS.md#quarantine-and-current-authority-phases--installed007)
pass frozen PG17.12/schema030 installed007: four target pairs/all77 tables,
eight required race events/zero skips in591.70s, actual gate-wait/committed-field
refusal/rollback, signed quarantine/current cohort, complete access/evidence,
partial workspace failure/resume, stable retry and receipt/audit tamper denials.
Three actual transaction events/zero skips,319 regressions/three live skips,
2568 full backend events/70 explicit external skips, full vet and final20
journal races pass. [Verified aggregate](../artifacts/verification/physical-quarantine-20261116/summary.json)
checks544 source files/441 hashes/30 signatures/16 log prefixes/owned cleanup.
Bounded IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical/DEP-012/G4 IN_PROGRESS/
PARTIAL/UNQUALIFIED. The sole later journal test delta has separate evidence.
Next: complete fresh physical original/reference/unknown-field/newer access/
hold/ledger review, then remaining deterministic roadmap requirements. No
migration, new dependency/runtime grant, operational release or production change.
Catalogue consistency separately FAILS on unavailable historical
`telemetry-capacity-021.json`; [backlog](../MISSING_FEATURE_TASKS.md) preserves it.
[Handoff](../planning/CODEX_HANDOFF.md) records commands, failures and next action.
This supersedes the older quarantine next-action navigation below.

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

[Retained physical WAL integrity](reports/ROADMAP-PHYSICAL-PROOFS.md#retained-wal-selection-and-record-integrity--installed014)
extends the base component below: installed014 verifies12 complete segments/
foreign-header/CRC/missing/unknown-member denials with source stopped, four target
restores/47 CLI outcomes,20 new component/245 frozen Go passes/three live skips,
eight installed events/zero skips and owned cleanup. Scoped driver exits0;
all525 captured inputs match,283 artifact hashes/17 signatures/16 log prefixes
verify. Bounded WAL IMPLEMENTED/PASSED/PILOT_VALIDATED; full physical integration
IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE. Next: encrypted physical archive
publication/sealing/extraction and publication-bound current-authority review.
WAL observations remain unsigned and do not establish a requested time/name
target; no WAL CLI is added. Earlier013 failures/results retain their scope.

[Physical base capture/admission](reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013)
extends ROADMAP-PHYSICAL-007 under the [archive plan](plans/ROADMAP-PHYSICAL-ARCHIVE.md).
Installed013 qualifies actual2023-entry vendor-verified product capture,
concurrent unsupported-migration refusal before files, nine CLI commands/47
outcomes and four target restores.225 frozen Go passes/three skips,282 artifact
hashes/522 inputs/17 signatures and cleanup verify. Final regression wrapper
exits1 for unrelated concurrent Sentinel test drift; owned recovery/CLI inputs
remain unchanged. Failed010 and missing deployment-fixture attempt stay retained.
Bounded base IMPLEMENTED/PASSED/PILOT_VALIDATED; full integration IN_PROGRESS/
PARTIAL/UNQUALIFIED, blocker NONE. Next: retained-WAL integrity/encrypted archive
publication/sealing/extraction and publication-bound current-authority review.
Production/Sanad commissioning remain open; earlier evidence retains its scope.

[Operator/release backlog campaign](plans/ROADMAP-OPS-BACKLOG.md) and
OPS-BACKLOG-001 authorize sequenced clearance of unfinished operator/integration
and real-infrastructure checklists on a disposable local lab. Phase 0 registry
and G0 disposable-lab matrix rows are in place. Phase 1 targets installed
OIDC/session on the operator path, paging-evidence browser smoke, URL
history/reload/race tests and measured task times. Prior IDENTITY-004 and
INSTALLED-003 pilots remain separately scoped; GOV-001/G0–G6/production stay
UNQUALIFIED. Concurrent Sentinel/PITR dirty work is preserved and not owned by
this campaign. Next: execute Phase 1 qualification slices and retain evidence.

[Physical reference/inspection proofs](reports/ROADMAP-PHYSICAL-PROOFS.md) and
ROADMAP-PHYSICAL-007 implement the first ADR-034 proof layer without weakening
logical admission. Final frozen installed009 passes four separate signed
time/name targets/full fingerprints, actual manual early-pause refusal and
existing WAL/promotion/RLS/quarantine cases. Eight installed race pass events/
zero skips,194 frozen recovery/dbschema passes/three declared live skips,
compile/vet,264 artifact hashes/515 source identities/16 signatures/16
live-log prefixes and owned cleanup verify. Six earlier installed runs (001–005,007) remain
failed. Controlled proof scope PILOT_VALIDATED; complete physical archive/
current-authority/content/holds/review and DEP-012/G4 remain IN_PROGRESS/
UNQUALIFIED. Next: product archive and
fresh reconciliation/review through existing quarantine. No operational Sentinel
source change/state/process work is selected; CLI dependencies are read-only frozen inputs. Prior drill evidence retains its scope.

Six physical proof CLI commands now pass41 actual outcomes (24 positives/17
denials), three frozen CLI races/vet/build and retained-byte checks. Protected
inputs/exclusive outputs/reference authentication precede target credentials.
[Operator runbook](PHYSICAL_RECOVERY_OPERATOR.md). Passing008/193 events stays historical.

[Physical PostgreSQL/WAL target recovery](reports/ROADMAP-PITR-RECOVERY.md) and
ROADMAP-PITR-006 pass final frozen installed005: actual checksummed17.11/schema030
basebackup/encrypted archive/recovered key copy, four exact time/name targets,
77 full table fingerprints and three unreached-target negatives. Timeline2
promotion/restart/non-owner RLS and SQL quarantine/session/credential fences pass.
One required race test/seven subtests/eight pass events, zero skips/failures,
compile/vet,82 artifact hashes/66 source identities and owned cleanup verify.
Four failed predecessors remain failed. Private same-host SQL fixtures qualify
the bounded pilot; full DEP-012/G4/production/Sanad acceptance stays UNQUALIFIED.
Physical clone identities remain unchanged; logical distinct-target admission
is not bypassed. Next: physical artifact/isolation/current-authority/review ADR
and integration qualification, then HA/fencing/disconnected lifecycle and
remaining gates. Sentinel/shared operational services are outside this lab.

[Coordinated platform recovery](reports/ROADMAP-MULTISTORE-RECOVERY.md) and
ROADMAP-MULTISTORE-005 pass final frozen installed008:77 actual SQL tables,
76 metric series/samples, two daily log partitions, eight exact originals and
four evidence bundles restore through real pg_restore/vmrestore/partition/journal
paths. Current role/site/revocation/holds reconcile while sessions/credentials
are revoked and operations remain fenced. One required race test/five phases,
zero skips/failures, compile/vet,583 source inputs,80 artifact hashes/eight
signatures/53 vendor-backup files and owned cleanup verify. Same-host local-auth
fixtures/manual quiescence/private key copies qualify the controlled pilot only;
full G0–G6/native/independent custody/HA/PITR/production acceptance stays open.
Seven earlier failures are retained, including pinned vendor exporter shutdown
panic and concurrent compilation. Next: physical PostgreSQL17 base-backup/WAL
target recovery, then HA/fencing/offline signed lifecycle. Sentinel untouched.

[Installed OIDC/current-authority acceptance](reports/OIDC-INSTALLED-ACCEPTANCE.md)
and ROADMAP-IDENTITY-004 fix production HTTP discovery endpoints/redirects and
false logout success on SQL deletion failure.25 scoped race events and frozen
installed008 one required test/11 integrated checks/seven real browser flows
pass without failures/skips;785 source inputs/44 built files and owned cleanup
verify. Actual Keycloak26.4.7, non-owner PostgreSQL17.11/schema030 and trusted
HTTPS establish the controlled technical scope. Browser SPKI trust, Keycloak
start-dev/H2 and owner SQL mutations retain explicit limits. IdP disable blocks
new login but does not revoke existing eight-hour app sessions; local current
permissions, expiry and persisted logout remain authoritative. MFA/AD/LDAP,
production identity/CA, independent Sanad acceptance and full G0–G6 remain open.
Next: coordinated actual original/key/SQL/VM/VL recovery, then HA/PITR/offline
release and remaining deterministic capabilities. Sentinel source/processes and
operational services are untouched; seven earlier failed attempts remain failed.

[Signed Sentinel Debian lifecycle](reports/SENTINEL-SIGNED-RELEASES.md) and
SEN-RELEASE-001 now implement build/verify/install/update/retained rollback/
uninstall and explicit pending-operation resume. Two signed development versions,
15 actual native/dpkg/validation tests with zero skips, seven wrapper SIGKILLs,
real dpkg lock refusal/resume and570 scoped Go race events/nine exclusions pass.
Source006509 non-cache identities, signed bundles, failures and runbook are
retained. Qualification is bounded to Debian13/amd64 private-root installation
and opaque state preservation. Full Sentinel/Linux/platform remain
IN_PROGRESS/PARTIAL/UNQUALIFIED. The operating local mTLS agent was preserved;
740 ACKs/736 captures in60s do not drain the near-capacity queue. Input unavailable
labels also include admission pressure; they alone do not establish access gaps.
Next: bounded native/API/console health distinctions and measured durable drain/
fairness, then remaining families/estate/fleet/resources/SBOM/provenance/commissioned
system account/publisher and coordinated actual originals/keys/store recovery.

[Current Sentinel transport/systemd acceptance](reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md)
and SEN-TRANSPORT-032/SEN-INSTALLED-001 in [task.md](../task.md) now implement
optional exclusive per-agent HTTPS tokens with independent policy review and
new-key activation proof. Four actual fresh/legacy mTLS/token configuration cases
pass in each of two non-owner PostgreSQL17/native labs, including hardened
transient user services. Actual current-user journal originals/cursor reopen and
read-only system-manager measurements also pass; helper/output/config hash fixes,
source archives, scoped race/UI checks and failures are retained. Bounded pilot
validation does not certify the full Linux release. The local mTLS profile was
preserved and still approaches its10000-event limit despite progressing ACKs.
Next: source-gap/drain/capacity measurement, then signed Debian distribution/
state-preserving lifecycle and remaining family/fleet/estate/coordinated recovery
gates. The unrelated current dashboard OpenAPI error remains failed.

[Installed monitoring/recovery/console qualification](reports/ROADMAP-INSTALLED-LOOP.md)
and ROADMAP-INSTALLED-003 now execute the previously open technical paths:9-stage
real monitoring loop,6-stage Linux API/store outage/WAL replay,5-stage interrupted
COMMIT/API-process recovery, full4-test platform database recovery and5-test
operator/real-browser scope. Race-enabled scopes and47 SQL cases per pilot run
pass with zero skips/failures;17 browser checks, immutable source/build archives
and owned process/container cleanup are retained. Controlled combinations
PILOT_VALIDATED; full G0–G6 remains UNQUALIFIED. Sentinel code/processes are
preserved and its one dedicated SQL case is explicitly excluded. User designates
Sanad as installation/operator/reviewer; independent review and actual estate/
IdP/gateway details remain open in the pilot matrix. Next: local OIDC/current-
session/browser acceptance and coordinated actual originals/key/SQL/VM/VL restore,
then remaining capability and release gates. Earlier failed runs stay historical.

[Unknown log fields/application formats](reports/LOG-NORMALIZATION-FORMATS.md)
and LOG-PARSE-001 diagnose dominant ClickHouse text missing its parser, VMware
`-LEVEL` mistaken for hostname, and older structured logs outside the default
24-hour/newest100 page. Three strict parsers and explicit page/window/field
availability controls are implemented.277 frozen-library race events, seven
parser-upgrade replay race events,18 frontend components/16 browser fixtures,
typing/build/vet and139 unique masked indexed compatibility inputs pass their
declared scopes. Historical accepted/indexed records stay unchanged; no Sentinel,
original/index or shared-service changes. Installed new-ingestion remains
UNQUALIFIED pending an owner-controlled API load and actual new-event check.
Use31-day/custom intervals and pagination for history. Full roadmap/identity/
stream/custody/estate/coordinated recovery acceptance remains open.

[Current recovery CLI/database qualification](reports/ROADMAP-RECOVERY-CLI.md)
and ROADMAP-RECOVERY-002 independently verify the concurrent schema030 smoke
repairs, then genuine encrypted PostgreSQL restore and47 non-native SQL checks.
The repaired pilot runner exposes `recovery-database --race`, respects the Go
cache, uses loopback TCP and retains private diagnostics. Final129 race events
and47 SQL cases pass with zero skips/failures;65 exercised identities match.
Database boundary PILOT_VALIDATED; full platform recovery attempt failed on a
concurrent native compile error and remains incomplete. No Sentinel files or
processes changed. Next: full platform recovery/installation/current-content
acceptance after the owner's compile repair, then installed identity/browser and
monitoring-loop/multi-store/estate gates. Full roadmap remains active.

The [log workspace completion](reports/LOG-OPERATOR-WORKSPACE.md) records automatic
24-hour log visibility, compact query/facets, patterns, severity brushing and
bounded stream/forensic pivots. LOG-UI-001 also fixes large retained-journal startup
deadlines and volume/total/severity contradictions during index catch-up. Actual
local reads/default-browser checks pass; installed stream/custody and optional
native token authentication remain independent unfinished work. Native certificate
authorization is preserved. The final existing host profile has loaded the fixed
backend; search/storage reads pass and aggregate total/severity reconcile. Keep
one launcher running; installed stream/session/custody acceptance is next.

[Non-Sentinel roadmap/code retest](reports/NON-SENTINEL-ROADMAP-RECHECK.md) and
ROADMAP-RECHECK-001 in [task.md](../task.md) fix log originating-session disclosure,
current-schema/full-ledger qualification runners and collector fixture failures.
Six recovery catalogue/backlog descriptions now preserve the020/021 issue as
historical. Component/browser/scoped race/vet/build checks pass their scopes;
final Python has one concurrent dashboard route-contract error and121 exclusions,
earlier broad races remain failed/incomplete, and shared-view/server source drift
is disclosed. Overall PARTIAL/UNQUALIFIED; full roadmap/G0–G6 stay open. Sentinel
is reserved for the user's other computer. Next: complete the owning dashboard
OpenAPI contract, current CLI smoke-schema fixtures, then actual installed
monitoring/identity/RLS/paging/recovery acceptance.


The [dashboard UI/UX audit and execution](reports/DASHBOARD-UI-UX-AUDIT.md) now
maps every console destination and missing dashboard to its data prerequisites.
Command center exposes a fixed directory, service/collection/response
overviews and dedicated infrastructure metrics with real scoped data, unavailable
states and canonical investigation links. Type/build,210 component and77 fixture
browser tests pass; installed/production acceptance remains unqualified. The
report retains earlier failures and screenshots, and DASH-UI-001 in
[task.md](../task.md) owns this increment. UI-010's existing fixed wallboard is
partial; custom dashboard/widget definitions and domain measurement pipelines
remain open. Next dashboard action: installed current-site/revocation acceptance,
then UI-009 governed widget/query contracts before UI-008 persistence.

The [roadmap/code crosswalk](reports/DASHBOARD-UI-UX-AUDIT.md#roadmap-and-code-recheck--15-november-2026)
corrects the initial ninth mode back to eight and reconciles existing partial
shared-view/wallboard code with still-missing custom definitions and measurements.
Current recheck: typing/build,210 component/78 browser fixture tests pass with
stable source pins; overall added-check verification PARTIAL because existing
command-palette centralized-typography lint fails. Original evidence is preserved
beside the separate recheck manifest. Installed acceptance and G0–G6 remain open.


The local development console now loads the configured Log Intelligence store
and protected spool from `.local/logs-dev`. [The deployment guide](log-intelligence/DEPLOYMENT.md)
documents provisioning and subsequent startup; [LOG-LOCAL-001](../task.md#log-local-001--local-log-store-and-protected-spool--14-november-2026)
records passing authenticated empty-store health/search/analytics, access denials
and retained credential/permission checks. The subsequent
[local Sentinel API-log setup](sentinel/LOCAL-API-LOGS.md) now enrolls this host
and collects actual API logs, with exact original/index visibility and normal
restart/key/queue preservation checked through the existing development approval
accounts. [SENTINEL-LOCAL-001](../task.md#sentinel-local-001--enrolled-local-api-log-collection--15-november-2026)
retains that bounded pilot; fleet, recovery/capacity and production qualification
remain separate.

The SEC503 localhost/offline increment now includes a shared incident network
window, reviewed Zeek/Suricata metadata, owned findings, coverage disclosures,
advisory record-size baselines and scored original exercises. Its installed/native
and browser evidence, limits and reproducible commands are in
[the local SEC503 runbook](LOCAL_SEC503_PILOT.md). This is bounded pilot validation,
not qualification of the complete platform or production sensors.

The [SEC503 real-store follow-up](reports/SEC503-REAL-STORE.md) now qualifies the
declared offline metadata path through actual VictoriaLogs and the built console,
including historical clock correction, controlled missing-index replay repair,
API/journal reopen and current site revocation. The original indexing test-double
evidence remains historical. Next SEC503 action: an operator completes the fresh
worksheet and obtains independently reviewed acceptance. The [guided entry](LOCAL_SEC503_PILOT.md#guided-operator-entry)
now prompts for those answers with one local command, preserves exact/unknown
values and prepares a pending hash-bound review; fixture/tooling checks do not
complete human acceptance. The four newly named
Elastic screenshots were rechecked in [the existing assessment](reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md);
The subsequent authorized [operator exploration increment](reports/OPERATOR-EXPLORATION-REFINEMENTS.md)
implements query-bound log histograms/fields/columns, scoped alert rule health and
filters, a Telegraf Linux CPU/memory grid/table, and reviewed incident templates
with persistent queue filters. Its separate localhost PostgreSQL/VM/VL/browser
pilot passed actual queries, template persistence and retirement. Frozen-source
component and regression evidence belongs to OPS-UI-001 in [task.md](../task.md),
not to the earlier SEC503 pilot or concurrent Sentinel work. The separate
[recorded-closure summary increment](reports/INCIDENT-CLOSURE-SUMMARIES.md) now
adds exact opening-to-current-closure samples/exclusions, reopening clock fences
and explicit UTC/site console summaries. Bounded disposable PG/HTTPS/built-console
qualification is separate from verified restoration/outage time. Native/fleet
grid support, general index rebuild and independently reviewed human acceptance
remain open.

| Need | Existing record and role |
| --- | --- |
| Current implementation/session work | [task.md](../task.md); authoritative implementation/session registry |
| Detailed remaining capability work | [MISSING_FEATURE_TASKS.md](../MISSING_FEATURE_TASKS.md); inspect current source before using older baseline rows |
| Complete capability inventory | [Feature register](ENTERPRISE_FEATURE_GAP_REGISTER.md); [editable catalogue](feature-register/catalogue.json), generated JSON/CSV; preserve IDs and generator contract |
| Changes and verification history | [BUILD_STATUS.md](BUILD_STATUS.md), task increments, [verification artifacts](../artifacts/verification/summary.json), and subsystem ledgers |
| System architecture and integrations | [ARCHITECTURE.md](ARCHITECTURE.md), [decisions](ARCHITECTURE_DECISIONS.md), and actual consumers in `backend/internal/platform/` |
| Database/API contracts | [DATA_MODEL_AND_API.md](DATA_MODEL_AND_API.md), [OpenAPI](../api/openapi.json), migrations in `backend/db/migrations/` and runtime/recovery validators |
| Security | [THREAT_MODEL.md](THREAT_MODEL.md), [deployment/security](DEPLOYMENT_AND_SECURITY.md), [log security](log-intelligence/SECURITY.md) |
| Logs | [Log module overview](log-intelligence/README.md), [architecture](log-intelligence/ARCHITECTURE.md), [implementation/qualification ledger](log-intelligence/IMPLEMENTATION.md) |
| Native endpoint agent | [AETHER SENTINEL audit](AETHER_SENTINEL_AUDIT.md), [native implementation](sentinel/README.md), [log receipt/restart evidence](reports/SENTINEL-LOG-RECEIPTS.md), [enrolled real-store log evidence](reports/SENTINEL-ENROLLED-LOGS.md), [native ownership ADR-012](ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection); Linux release remains unqualified |
| Native storage pressure/replay | [Known-staging/kernel report](reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md), [enrolled metric pressure report](reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md), [metric refusal accounting](reports/SENTINEL-CAPACITY-ACCOUNTING.md), [runbook](sentinel/STORAGE-PRESSURE.md); bounded pilots only, log/typed accounting and fleet/release gates remain open |
| Collector storage failure/fix evidence | [Installed filesystem failure](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md), [isolated WAL candidate](ATLAS_SENTINEL_WAL_CANDIDATE.md); original recovery with reported drops is not loss-free acceptance |
| Audits and delivery order | [Project gap audit](PROJECT_GAP_AUDIT.md), [enterprise source audit](ENTERPRISE_NOC_SOURCE_AUDIT.md), [execution roadmap](EXECUTION_ROADMAP.md) |
| Release requirements and acceptance | [Product requirements](PRODUCT_REQUIREMENTS.md), [testing/acceptance](TESTING_AND_ACCEPTANCE.md), [pilot support matrix](PILOT_SUPPORT_MATRIX.md) |
| Installation and operation | [README](../README.md), [development/commissioning](DEVELOPMENT.md), [installation/upgrades](INSTALLATION_AND_UPGRADES.md) |

## Source reconciliation and limits

The inspected source uses Go/pgx/PostgreSQL, React19/TypeScript/Vite, Telegraf/VictoriaMetrics and deterministic log/journal/VictoriaLogs. Native control-plane027, certificate history028 and typed software records029/FIM030 extend the same architecture. Common schema compatibility declares30 with complete ordered migration-set admission. Earlier schema evidence retains its original scope. [Software inventory evidence](reports/SENTINEL-SOFTWARE-INVENTORY.md) proves its native-process/mTLS/PostgreSQL slice and typed SQL archive/restore; it does not certify coordinated endpoint/original/metric/log-store recovery. See the [recovery contract](RECOVERY_SCHEMA_COMPATIBILITY.md) and exact source manifests before applying any qualification to current shared code.

The feature inventory retains 309 rows, but older summaries have differing implementation counts. Use the editable catalogue and generator consistency check for catalogue totals, then reconcile new source increments against the affected rows. Do not copy baseline counts into new claims or automatically mark capability acceptance passed.

Application source changes and untracked implementation work were already present during adoption. They were preserved; this documentation work did not qualify them. The [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md) records the exact scope and documentation checks. Existing live identity/RLS/device/paging/restore/HA/capacity release gates remain subject to their own evidence; this adoption closes none.

## Active work and next executable action

[NET-SNMP-003](../task.md#net-snmp-003--arp-and-mac-discovery-bounded-acquisition-slice)
(ARP and MAC discovery, bounded acquisition slice under
[ADR-043](decisions/SNMP_ARP_FDB_ACQUISITION.md)) is the active increment:
schema 34's immutable `snmp_endpoint_observations` store, per-table read-only
collection walks, endpoint-row admission beside the topology batch under one
commit-time authority recheck, and `GET /snmp/runs/{id}/endpoints` immutable
evidence with a bounded freshness filter are implemented across commits
`4037743` and `7fd6bc8`, with the SnmpPanel fact-family selection, endpoint
evidence validators and the OpenAPI contract in this increment. Five platform
workflow tests, the engine decode suite, the focused topology/discovery
regression and 267 frontend tests are green. Verification is PARTIAL PASS;
qualification remains UNQUALIFIED and independent acceptance is pending. Next
executable action: NET-005 v1 scope is complete (M1 link claims, M2 scoped
  graph, M2b interface inventory, M3 VLAN membership entities with the native
  `vlan` graph origin - all with represented conflicts and provenance); next
  is dependency discovery and estate qualification, then the remaining TEL-023
  halves (agent transport, scheduled execution, differential/removal semantics,
  host-state projection — the governed evidence contract M1 is implemented) and
  TEL-024 live sensor capture with periodic in-progress observations (sensor
  enrollment, script-set governance, run receipts and namespaced session keys
  are implemented), on top of the completed NET-003
  (acquisition, reconciliation, routing and the grouped endpoint view with
  conservative group presence and verbatim clocks)
reconciliation and routing (`backend/internal/endpoint` join, GET
/snmp/endpoint-candidates, and candidate publication into the governed
inventory review channel with untouched adoption contracts - stale entries
cannot establish live presence and cannot import as positively observed),
then endpoint groups, cable circuits, VLANs, dependency discovery and estate
qualification.

[Approved configuration recovery](reports/SENTINEL-APPROVED-CONFIGURATION.md)
now completes ADR-028's component increment: signed native responses, online
legacy adoption, independent publication/recovery and retained cache continuity
when renewal advertises a newer desired revision. Frozen790 native/128 API race
events pass with nine/16 named exclusions;36 SIGKILL and14 kernel ENOSPC cases
pass with zero skips; scoped vet/build/API/evidence checks pass. Implementation
`IMPLEMENTED`, scoped verification `PASSED`, qualification `UNQUALIFIED` for
installed/production operation, blocker `NONE`. Full Sentinel/platform remains
unfinished. Next: installed non-owner PostgreSQL/native-process signed/legacy
configuration, applied high-water and renewal-before-apply acceptance.

The [bounded metric replay report](reports/SENTINEL-METRIC-REPLAY.md) closes
SEN-REPLAY-001's scheduler/newest-source slice against frozen sources. Native349/
platform76 race events pass with two/11 named exclusions; installed004 passes
three events/zero skips through actual native/mTLS/non-owner PostgreSQL30/VM,
preserving32 originals per case, fresh receipts before drain and <21MB native RSS.
Full-backend001 separately fails compilation under workspace ENOSPC; the tool-
approved disposable-cache reset preserves source/evidence/keys/spools. Fresh
complete backend002 has finished `FAILED` (2172 pass/49 exclusions/six configuration
fixture failures; vet/build pass). Corrected fixtures/current configuration tests
pass separately in the scoped configuration capture; no full regression or later
shared-source qualification is claimed. Task `IMPLEMENTED/PASSED/PILOT_VALIDATED` only within
the bounded report; full ENG-002 remains `IN_PROGRESS/UNQUALIFIED`. Next: complete
installed configuration acceptance, then deterministic security-event
mapping/remaining estate/release/coordinated actual recovery gates. Preserve
independently active configuration/publication and operator work.

**ENG-002 — build the entire platform:** active, with agents explicitly authorized by the user. [Full build plan](plans/FULL-PLATFORM-BUILD.md) and [task.md](../task.md) retain the entire requirement/capability/release scope. Recovery integrity and bounded approved discovery have retained installed lab evidence. Native Linux system/process/service/probe scheduling, encrypted outbox and direct mTLS/enrollment/configuration/receipt source now exist; central installed verification is underway. The [native console/listener runbook](sentinel/DEPLOYMENT.md), [discovery report](reports/NETWORK-DISCOVERY-VERIFICATION.md) and [native component ledgers](sentinel/README.md) distinguish their exact scope. Remaining families, certificate renewal, unified logs, packaging/updates, enterprise workflows and production gates remain required.

Frontend typing,162 tests and eight hydrated native-console fixture checks passed. Python regression ran364 tests with122 skips, exit0; skips are not verification. Full backend suite, vet and seven-binary/frontend build passed in their recorded snapshots. Frozen schema027 native installed acceptance passed15 test events/0 skips using actual PostgreSQL17 and VictoriaMetrics1.154.0; [the retained report](reports/NATIVE-DISCOVERY-INTEGRATION.md) separates exact originals, receipts, query values and later request-budget regressions. Subsequent certificate028 source has its own pending qualification. The NET-001 catalogue remains partial, with broad supported-estate/protocol/identity and production acceptance still open.

**ENG-001 — adopt the principal engineering guidance:** complete within its documentation scope. Implementation and passing documentation verification are recorded in [task.md](../task.md) and the [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md). Product qualification is not applicable to this documentation-only task.

The native log receiving slice now passes controlled actual-daemon crash/restart/replay into protected originals and non-owner PostgreSQL27; [its report](reports/SENTINEL-LOG-RECEIPTS.md) pins sources/results and excludes actual VictoriaLogs/enrolled-log/fleet/storage/release qualification. Next: finish current installed recovery/discovery verification, integrate the reusable log runtime into the native enrolled daemon/configuration/health path, and run actual VictoriaLogs/tenant/restart negatives before extending backlog acceptance. Preserve unrelated ongoing work, keep implementation and qualification separate, and continue the full-project objective across sessions. The former schema020/021 mismatch remains historical; current integrity fixes enforce complete migration ledgers and nonblocking protected-file validation.

Native enrolled log forwarding now passes an actual separate Sentinel process through TLS1.3/mTLS, protected originals, non-owner PostgreSQL27 and VictoriaLogs1.54.0, including two SIGKILLs, deliberately lost replies and scope isolation. [The final report](reports/SENTINEL-ENROLLED-LOGS.md) pins source002,344 library/CLI and68 platform passing race test events, all four skipped external paths and independent live002 acceptance. Full Linux release remains unqualified. Next native identity dependency: certificate renewal/fingerprint history and retained-provenance replay, followed by native storage/fleet/resource and signed package/update qualification.

Schema028 now has independent [certificate-history database recovery evidence](reports/RECOVERY-CERTIFICATE-HISTORY-028.md): actual encrypted PostgreSQL archive/independent-key restore retained active/retired/pending history and old-fingerprint receipt metadata. Frozen installed races passed22 events/0 skips; full schema/recovery races129 events/0 skips;3 actual SQL upgrade/fingerprint/guard checks and scoped vet passed. These SQL fixtures do not qualify endpoint private-key possession, authenticated restored renewal, protected originals or metric/log store restoration. Next: complete the separately owned native renewal process/store acceptance and coordinated key/original/store recovery; full ENG-002 and production recovery remain IN_PROGRESS/UNQUALIFIED.


Native certificate continuity now passes the [schema028 manual/startup process/store pilot](reports/SENTINEL-CERTIFICATE-CONTINUITY.md): lost issuance/activation replies, retired-transport denial, unchanged queued provenance/keys/producer, exact historical originals and actual VM/VL visibility. Live014 runner/Go exit0, zero skips, no timeout, frozen source unchanged and cleanup complete;124 library/12 platform race events,26 SQL/API and7 frontend checks pass, with four excluded external component skips and scoped vet/builds. The report pins source archives and34 artifacts/history hashes. This supersedes the pending ordinary-renewal qualification above; genuine scheduled expiry, CA/expired-unissued recovery, native disk/fleet/resources, typed remaining families, signed distribution/update and coordinated actual keys/originals/store recovery remain open. Next: installed genuine-expiry and automatic-renewal-outage acceptance plus the existing typed-family plan; full ENG-002 and Linux release remain IN_PROGRESS/UNQUALIFIED.


Native genuine certificate expiry now passes [the source002/schema29 follow-up](reports/SENTINEL-CERTIFICATE-EXPIRY.md): two real daemon/mTLS tests verify same-HTTP2 configuration/telemetry denial after expiry, fresh handshake denial, persisted startup-due automatic renewal through activation outage beyond prior expiry, exact historical original/actual VM query and retained-connection denial after committed revocation. Lost issuance followed by expiry preserves pending/backlog but cannot restart ordinarily (exit1/no handler requests). Runner/Go exit0, zero live skips, no timeout, unchanged frozen source and cleanup complete;25 scoped race events pass with six itemized excluded external skips; vet/native/API builds and two parser tests pass. This supersedes the corresponding pending expiry follow-up above only within its declared archived scope; subsequent shared-tree changes and software inventory remain independently unqualified. Next identity dependency: approved same-agent expired-unreceived recovery retaining immutable backlog and fencing prior authority. Native disk/fleet/resource, remaining collector, signed distribution/update and coordinated actual key/original/store gates remain open; full ENG-002/Linux release stays IN_PROGRESS/UNQUALIFIED.


Native lost-issuance recovery now passes [the source003/schema29 follow-up](reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md). It retrieves only an already-issued valid pending certificate with the matching retained key/intent through current operator approval/export, then ordinary new-key activation and unchanged historical replay. Real deferred export-COMMIT failure and revocation after export are denied. Runner/Go exit0, three required live tests/zero skips, no timeout, unchanged source/cleanup complete;236 scoped passing race events with nine excluded external skips; vet/native/API builds and25 API/parser checks pass. Source/result/failure hashes are pinned; concurrent tree/software/UI work keeps independent evidence. This supersedes the bounded existing-valid-pending portion of the expired-unreceived gap above; unissued/expired candidates, key-loss and CA recovery remain absent. Next native release action: actual queue storage-pressure/restart qualification with retained original/backlog identity and explicit loss accounting. Fleet/resources, remaining collector qualification, signed distribution/update and coordinated actual key/original/store recovery remain open; full Linux/platform stays IN_PROGRESS/UNQUALIFIED.


Native typed software inventory029 now has a [source-bound integration report](reports/SENTINEL-SOFTWARE-INVENTORY.md) and [runbook](sentinel/SOFTWARE-INVENTORY.md). Final actual-process/dpkg2039/mTLS/non-owner PostgreSQL pilot passes crash/orphan replay, independent retries while numeric delivery continues, exact receipts, independent review and current scope/site/RLS/atomic publication negatives. Native213/scoped platform19/corrective25 race events pass; eight external platform skips are excluded. Actual encrypted schema029 archive/restore19 events preserves typed SQL metadata with unusable original references; four real SQL checks,23 API,177 frontend tests,17 hydrated offline cases, typing/build and complete frozen backend vet/build pass. Full four-package race001 timed out10m after two fixture failures and remains FAILED/incomplete; corrective runs do not turn it into full verification. The bounded inventory slice is IMPLEMENTED/PASSED/PILOT_VALIDATED; full ENG-002/Linux/platform stays IN_PROGRESS/UNQUALIFIED. Next native action: typed read-only FIM/policy/baseline integration, alongside independently retained storage/fleet/full-regression/release and actual key/store-recovery gates. Concurrent approved identity recovery remains separately owned.


Native known failed-staging recovery now passes [the source-bound storage lab](reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md): six actual tmpfs metric/log/software byte/inode ENOSPC cases preserve admitted originals/keys/checkpoints through SIGKILL/reaped writers and new-process restart, then local fixture ACK/next-sequence behavior. Kernel003 test/Docker/runner exit0, zero skips/no timeout and cleanup confirmed. Native003 passes312 scoped race events/two explicit excluded skips plus vet/native build; baseline old-writer failures and concurrent FIM export regression/correction are retained. [SEN-STORAGE-001](../task.md#eng-002--sen-storage-001--native-known-failed-staging-and-kernel-pressure--15-november2026) and [runbook](sentinel/STORAGE-PRESSURE.md) declare the component-only scope and artifact hashes. This supersedes the pending known-staging/native-kernel portion of the disk gate above; it does not qualify media/power/host/key loss, enrolled pressure/delivery, long/fleet/resource drain or continuous collection. Next native reliability action: enrolled bounded pressure and long offline replay with actual stores, live/historical fairness and durable rejection/loss reporting. Separate FIM and full Linux/platform release work remain IN_PROGRESS/UNQUALIFIED.


### Explicit native file integrity — 15 November 2026

[Integration report](reports/SENTINEL-FILE-INTEGRITY.md) and [runbook](sentinel/FILE-INTEGRITY.md): bounded explicit-file hashing/metadata, independent endpoint path authority, shared typed originals/receipts and additive030 current reviewed baselines now integrate with the existing daemon, SQL and React console. Installed002 passes actual separate process/mTLS/non-owner PostgreSQL30 real file changes/parent replacement/partial failure, orphan/SIGKILL/restart/exact receipts and atomic/authority/RLS/category negatives; one required test, zero skips, unchanged source and cleanup. Native301/platform73 race events pass with one/nine itemized exclusions. Actual encrypted SQL archive/restore19 events/zero skips preserves SQL FIM metadata; no actual original/store/key restore claim. Frontend188/check/build,19 offline hydrated cases,26 API checks, three SQL checks and complete frozen backend vet/native/API builds pass. Retained runtime-fixture/export/API failures were fixed without weakened bounds. [Aggregate](../artifacts/verification/sentinel-fim-final-030-001.json) pins artifacts and four archives; full backend races remain separately FAILED/incomplete. This slice is IMPLEMENTED/PASSED/PILOT_VALIDATED; full Linux/platform IN_PROGRESS/UNQUALIFIED. Next: independently active enrolled pressure, then deterministic native security/event and reviewed FIM incident/evidence contracts. Recursive watches, intermediate/actor claims, fleet/storage/resources, signed releases and coordinated actual recovery stay open.


### Enrolled native metric storage pressure — 15 November 2026

[Installed pressure report](reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md) and
[SEN-STORAGE-002](../task.md#eng-002--sen-storage-002--enrolled-native-metric-pressurereplay--15-november2026)
now qualify two bounded actual native/private-tmpfs byte/inode ENOSPC and restart
cases through mTLS, non-owner PostgreSQL30 receipts/protected originals and actual
VictoriaMetrics queries. Final installed004 runner/test exit0, three pass events,
zero skips/no timeout/confirmed cleanup; component004318 scoped race events with
two itemized excluded skips, kernel004 six cases and two parser tests pass.
Failed runner003 is retained and remains unqualified. Final source797-file archive
and16 direct/47 aggregate artifact hashes bind this metrics-only embedded-API
pilot. Concurrent runtime/software changes remain outside that qualification.
Implementation IMPLEMENTED, verification PASSED, declared scope PILOT_VALIDATED;
full Linux/platform IN_PROGRESS/UNQUALIFIED. This supersedes the pending enrolled
bounded metric pressure portion above only. Next reliability action: implement
durable capacity/rejection/loss accounting with explicit disk-full semantics,
then qualify log/typed/long/fleet replay fairness/resources. Standalone API/proxy,
signed packaging/update/rollback and media/power/host/key/coordinated actual
store recovery remain open. Preserve independently active FIM/operator work.

### Explicit file-comparison investigation — 15 November 2026

[Report](reports/SENTINEL-FIM-INCIDENTS.md), [operating contract](sentinel/FILE-INTEGRITY-INCIDENTS.md)
and [SEN-FIM-INCIDENT-030](../task.md#eng-002--sen-fim-incident-030--explicit-fim-investigation-incident--15-november2026)
record real protected-original comparison→ordinary incident integration, exact
retry after baseline advancement and current-authority/provenance fences. Final
native/mTLS/non-owner PostgreSQL30 installed005 passes one required test/zero
skips with COMMIT rollback and reviewer/disable/revoke negatives; platform00598
scoped race events pass with ten explicit external exclusions. Frontend191 tests,
eight hydrated offline checks, typing/build,26 API checks and complete frozen
backend vet/build pass. Three archives and58 artifact hashes retain exact sources
and failed attempts. The separate software timestamp fix passes real SQL/query
fixtures through nanoseconds/second rollover, without an installed software claim.
No migration or production operation. This FIM incident slice is
IMPLEMENTED/PASSED/PILOT_VALIDATED; full ENG-002/Linux/platform remains
IN_PROGRESS/UNQUALIFIED, and earlier full-backend races remain FAILED/incomplete.
Next: finish/qualify independently active durable metric capacity accounting
(SEN-STORAGE-003), then reviewed deterministic events/rules and remaining
replay/fleet/resources/signed-release/coordinated actual recovery gates. Generic
incident enum validation now has the separate bounded closure below.

### Exact incident priorities — 15 November 2026

[INC-PRIORITY-VALIDATION](reports/INCIDENT-PRIORITY-VALIDATION.md) fixes substring
admission of values such as `P1 P2` in manual incidents, incident templates and
queue/shared-view filters. All paths now accept exact P1–P4 values. Frozen source
verification passes 22 race test/subtest events with zero failures/skips, platform
vet and API build; rejected HTTP requests preserve incident/template/audit/UI
change counts. Included PostgreSQL 17 standalone projections are fixture evidence.
The manifest/archive and retained baseline failures pin their scope. No migration
or production operation. Implementation `IMPLEMENTED`, verification `PASSED` for
that scope, installed/production qualification `UNQUALIFIED`; full ENG-002 remains
`IN_PROGRESS / UNQUALIFIED`. Next: finish SEN-STORAGE-003 accounting recovery and
enrolled qualification, then deterministic native events and remaining fleet,
signed release and coordinated actual store/key recovery gates. Preserve active
operator/log work and earlier full-backend failure records.

### Native metric capacity-refusal accounting — 15 November 2026

[Report](reports/SENTINEL-CAPACITY-ACCOUNTING.md), [ADR-023](decisions/SENTINEL_CAPACITY_ACCOUNTING.md)
and [runbook](sentinel/STORAGE-PRESSURE.md) now qualify metric admission-refusal
lower bounds and explicit recovery gaps through existing queue/mTLS/SQL/console
contracts. Final installed004 passes two actual private-tmpfs/native/PostgreSQL30/
VM cases, three pass events/zero skips, exit 0/no timeout/complete owned cleanup.
Component332 scoped race events/two itemized exclusions, platform three races,
kernel six cases, frontend eight/typing/build,23 API/two parser tests and frozen
regeneration pass. Old startup corruption/missing-state failures and failed
auxiliary generator drift are retained; final fixes preserve failed inspection
and source-bound acceptance.24 direct hashes and aggregate155 companions pin
807-file backend/197-file auxiliary captures and history. This supersedes absent
metric-refusal accounting above only; all counts remain lower bounds, and
log/typed/source downtime loss is not inferred. Implementation IMPLEMENTED,
verification PASSED, bounded PILOT_VALIDATED; full Linux/platform IN_PROGRESS/
UNQUALIFIED. Next: bounded extended offline replay with actual stores, fresh-data
fairness and resource limits, then checkpoint-aware log/typed accounting. Signed
releases, standalone API/proxy, supported estate/full regression and media/actual
coordinated recovery remain open. Preserve independently active operator/FIM/log work.

### Metric accounting inspection and recovered contact — 15 November 2026

The [independent recovery follow-up](reports/SENTINEL-CAPACITY-RECOVERY.md)
and `SEN-STORAGE-003-RECOVERY` in [task.md](../task.md) close corrupt-accounting
inspection preservation and one-slot recovery with surviving refusal counts/time.
Final actual private-tmpfs/native byte case resumes mTLS/non-owner PostgreSQL30
contact and new samples under a disclosed uncertain baseline; both installed
ENOSPC cases pass, three events/zero skips, exit0/no timeout/complete owned cleanup.
Native332 race events/two exclusions, platform three races/zero skips, kernel six
cases and scoped vet/builds pass. Four807-entry archives and49 companion hashes
pin final sources and superseded prototypes. IMPLEMENTED/PASSED/bounded
PILOT_VALIDATED; full ENG-002/Linux/platform remains IN_PROGRESS/UNQUALIFIED,
and earlier full-backend races remain FAILED/incomplete. No migration/production
operation. Next reliability action: extended bounded offline replay with actual
stores, fresh-data fairness/resource bounds, then checkpoint-aware log/typed
accounting. Concurrent original capacity/operator/log qualification stays separate.

After collection, independent replay changes touched daemon/outbox selection.
Recovery source-alignment handoff001 is FAILED for changed outbox identity;
documentation/archive check002 retains that failure without extending the frozen
pilot to current replay. Verify the new delivery tree independently before
applying installed qualification to it.

### Native paced transport correction — 15 November 2026

[SEN-TRANSPORT-001 report](reports/SENTINEL-PACED-TRANSPORT.md) and
[transport contract](sentinel/TRANSPORT.md) close intentional-throttling timeout
failures without changing originals/receipts. Native349 library race events/two
explicit excluded skips, platform3+9/zero skips, vet/builds and installed metric
pressure/restart3/zero skips pass; captures retain clean top-level exits/cleanup
and815-input sources. Low-rate socket/restarted-spool/control progress is component
fixture evidence; existing-bandwidth native/PostgreSQL30/VM regression alone is
PILOT_VALIDATED. Failed old timeout/invalid counter/concurrent compilation/default
/tmp ENOSPC records remain retained. Implementation IMPLEMENTED, named verification
PASSED; sustained low-rate/fleet/full Linux IN_PROGRESS/UNQUALIFIED. No migration
or production change. Next: extend the [metric replay plan](plans/SENTINEL-METRIC-REPLAY.md)
to actual low-bandwidth native/store workload, live/control progress and measured
resources; preserve independently active replay/operator work.

### Full system-source minimum-bandwidth replay — 15 November 2026

[Report](reports/SENTINEL-MINIMUM-BANDWIDTH.md) and
[plan](plans/SENTINEL-MINIMUM-BANDWIDTH.md) qualify a bounded actual native/mTLS/
non-owner PostgreSQL30/VM run at1024B/s with a one-second network budget. Full
configured raw1063-measurement profile, two retained originals through crash/restart,
current receipt before history, separately approved config2 during upload and18
heartbeats pass. Historical drain560.257s, peak native RSS19.08MB/eight threads/
CPU0.197208% average; two current files remain authenticated and unacknowledged.
Installed002 required test/zero skips, clean exits/no timeout and builds/vet pass;
818 input identities and19 companion hashes retain failed001 and observation trace.
Implementation IMPLEMENTED for harness, scoped PASSED/PILOT_VALIDATED; full Linux/
platform IN_PROGRESS/UNQUALIFIED. Historical early503 is not a whole network outage;
API/domain remains embedded and identities are fixtures. No product/API/migration/
production change. Next: checkpoint-aware log/typed admission/gap accounting, then
remaining CPU/core/estate/signed-release/coordinated actual recovery gates. Raw CPU
ticks do not close the existing utilization-percentage requirement.


### Durable typed snapshot refusal accounting — 15 November2026

[Report](reports/SENTINEL-TYPED-CAPACITY.md), [plan](plans/SENTINEL-TYPED-CAPACITY.md) and SEN-STORAGE-004 in [task.md](../task.md) close durable software/FIM snapshot refusal lower bounds and shared heartbeat/operator reporting while collectors are disabled. Actual installed004native/mTLS/non-owner PostgreSQL30 pilot passes SIGKILL/restart/exact original/receipt and29 software/31 FIM refusal counts; one required test/zero skips, clean exits/no timeout,823 unchanged inputs. Native358/API89 race events with two/13 named exclusions, six real kernel cases,196 frontend/29 Python checks and vet/builds pass. Report pins six direct/73 companion hashes and failed fixtures/default-/tmp history. IMPLEMENTED/PASSED/bounded PILOT_VALIDATED; full Linux/platform IN_PROGRESS/UNQUALIFIED. No migration/production operation. Next: checkpoint-aware log backpressure/gap accounting, followed by typed enrolled kernel pressure and the remaining fleet/resources/estate/signed-release/coordinated actual recovery gates. Earlier full-backend race failures stay FAILED/incomplete; current source and archived scope remain distinct.


### Checkpoint-aware log accounting — 15 November2026

[SEN-STORAGE-005 report](reports/SENTINEL-LOG-ACCOUNTING.md), [plan](plans/SENTINEL-LOG-ACCOUNTING.md) and [contract](sentinel/LOG-ACCOUNTING.md) close log pressure/source-gap/oversized observations disappearing on successful poll/restart. Existing queue/contact/SQL/operator integration reports separate lower bounds and sticky uncertainty; blocked unread bytes remain retryable. Installed005native/mTLS/non-owner PostgreSQL30/VictoriaLogs one required test/zero skips/clean exits verifies616 blocked attempts, one source gap, two killed/reaped writers, three exact originals/receipts/index results and reviewed disablement. Native372/API106/CLI9 races, six component kernel cases,197 frontend/31 Python and frozen vet/builds pass; two/14 installed exclusions and failed attempts remain explicit.829 final source inputs/eight primary/77 companion pins retain evidence. Implementation IMPLEMENTED, verification PASSED, bounded PILOT_VALIDATED; full ENG-002/Linux/platform IN_PROGRESS/UNQUALIFIED. No migration/production operation. Next: enrolled log/typed kernel pressure through actual receipt stores, followed by the remaining journald/whole-network/fleet/resources/CPU/core/estate/signed-release/coordinated actual recovery gates. Earlier full-backend races stay FAILED/incomplete.


### Enrolled log/software/FIM kernel-pressure recovery — 15 November 2026

[Report](reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md),
[plan](plans/SENTINEL-LOG-TYPED-KERNEL-PRESSURE.md) and SEN-STORAGE-006 in
[task.md](../task.md) close bounded enrolled kernel byte/inode ENOSPC for all
three families. Installed003seven pass events/zero skips, six actual native/private
32MiB/512-inode tmpfs/mTLS/non-owner PostgreSQL30 cases retain exact original/
checkpoint/identity/receipt through crash/restart and lost committed replies.
File logs also verify actual VictoriaLogs/isolation.302 log blocks/9664 attempted
bytes,30 software/28 FIM attempts and one uncertain unclean restart per case
survive; inode publication exits1 without inventing ordinary refusal counts.
Runner/test/vet/build exit0/no timeout,829 unchanged source inputs, containers
removed and owned PostgreSQL stopped with zero disposable databases/roles.
Native372/API106 races with two/15 itemized exclusions, five frozen parser tests
and formatting pass. Nine direct/57 companion pins retain failed identity-lock
and socket-path setup history plus intermediate002. Implementation IMPLEMENTED,
scoped verification PASSED, bounded PILOT_VALIDATED; full Linux/platform remains
IN_PROGRESS/UNQUALIFIED and earlier full-backend races remain FAILED/incomplete.
No product/API/migration/dependency or production change. Next: native aggregate/
per-core CPU utilization with exact valid intervals and actual kernel/native/store
qualification; security-event/systemd/estate, whole-network/fleet/resources, signed
package/update/rollback and actual coordinated originals/keys/stores recovery remain.

Seven additional frozen pressure/log-accounting parser/API compatibility checks
pass in parser-compatibility002; missing OpenAPI prerequisite failure001 is
retained. Aggregate002 pins57 companions, including the earlier handoff check.


### Native aggregate/per-core CPU utilization — 15 November 2026

[Report](reports/SENTINEL-CPU-UTILIZATION.md), [contract](sentinel/CPU-UTILIZATION.md)
and SEN-CPU-001 in [task.md](../task.md) close exact native valid-interval
aggregate/core percentages and receiver consistency validation. Native002395
library/API002127 race pass events with two/16 named exclusions, installed003one
required race pass/zero skips, full frozen vet/API/native builds, eight parser/
23 API checks, stable OpenAPI regeneration and affected formatting pass. Actual
kernel/native/TLS1.3/mTLS/non-owner PostgreSQL30/VM verifies33 CPU rows, three
published originals/three fresh receipts, exact restart/lost committed reply and
new-baseline omission. All top-level exits0/no timeout/owned cleanup;834 captured
identities include379 inherited local-cache files. Aggregate001pins63 companions.
Implementation IMPLEMENTED, scoped verification PASSED, bounded PILOT_VALIDATED;
full Linux/platform IN_PROGRESS/UNQUALIFIED. No migration/store/endpoint/dependency
or production operation. Earlier full-backend races stay FAILED/incomplete.

Failed installed002 inspection integrity is retained; its exact temporary spool
state was not captured. Final installed003 confirms a settled publication/checkpoint
before SIGKILL, preserving unknown staging and narrowing acceptance honestly.
Next executable reliability action: [SEN-STORAGE-007](plans/SENTINEL-INTERRUPTED-PUBLICATION.md),
deterministic private-writer interruption evidence and authenticated non-destructive
restart reconciliation. Security-event/systemd/estate/whole-network/fleet/resources,
signed package/update/rollback/uninstall and actual coordinated original/key/SQL/
VM/VL recovery remain release gates. Raw VM storage remains float64/ms; reported
consistency/config hashes do not attest a compromised endpoint.


### Interrupted-publication record fix — 15 November2026

[Report](reports/SENTINEL-INTERRUPTED-PUBLICATION.md), ADR-027 and SEN-STORAGE-007
in [task.md](../task.md) retain51 controlled baseline observations (33 staging
refusals/18 opens) and implemented anonymous metric/typed exclusive publication.
32 candidate observations verify all16 record boundaries reopen while10 checkpoint
staging states still refuse. Existing producer/ciphertext/receipt/queue contracts
remain; unprivileged O_TMPFILE/proc-fd links replace named record staging and never
overwrite a destination. Unsupported mechanisms fail explicitly; filesystem/
service estate remains unqualified. No production fault switch/migration/store/
endpoint/dependency or operation.

Native397 library race passes/two named exclusions, three API lifecycle races/
zero skips, six actual kernel ENOSPC cases, installed metric3/family7 pass events/
zero skips, three frozen parser negatives and frozen vet/builds pass. Actual native/
mTLS/non-owner PostgreSQL30/VM/VL verifies exact originals/receipts, settled restart
and owned cleanup.307 companion pins include failed observer compile/deferred-
cleanup attempts and final sources; private stopped spools/keys remain locally.
All final command exits0/no timeout, owned DB stopped/zero disposable roles/databases/
probe/native children. Earlier full-backend races stay FAILED/incomplete.

SEN-STORAGE-007 remains IN_PROGRESS/PARTIAL/UNQUALIFIED; full Linux/platform remains
IN_PROGRESS/UNQUALIFIED. Component syscall overlays establish the problem/fix
boundaries; installed pressure regressions do not certify arbitrary native syscall
death. Next: implement [complete authenticated checkpoint candidates](decisions/SENTINEL_PUBLICATION_RECOVERY.md)
bound to target/prior-state/content/key/identity, validate owner originals/receipt/
sequence/cursor/accounting before promotion and crash-test recovery writes. Then
log/bootstrap/identity/configuration/renewal and filesystem/actual-store/estate
qualification; security/systemd/fleet/resources/signed release/actual recovery
remain open. CPU failed002 causation is still unproven despite the independent
source-level reproduction.


### Authenticated metric/typed checkpoint recovery — 15 November2026

[Report](reports/SENTINEL-INTERRUPTED-PUBLICATION.md), ADR-027 and SEN-STORAGE-007
now implement complete HMAC-bound metric/typed replacement candidates through
shared `spoolpublish`, with exact prior/content/key/agent/producer fences and
read-only owner validation of originals/receipt/sequence/history/marker/accounting
before promotion. Final crash003124 preserved/reaped observations and stable
second restarts pass. Ten actual byte/inode ENOSPC recovery cases preserve failed
repair state and resume sequence3; complete candidates/confirmed ACKs reconcile
on full tmpfs. Native443 races/three named exclusions, three API races/zero skips,
six existing kernel cases, installed metric3/family7 pass events/zero skips,15
frozen parser checks and scoped vet/builds pass with clean exits/no timeout.
823 new companions/two original-source reconstructions pin final/failed history;
61 source identities agree and plan/runner-only deltas stay disclosed. Owned DB
stopped/zero disposable databases/roles/native/probe children; keys stay private.
No migration/API/store/dependency or production operation. Earlier full-backend
races stay FAILED/incomplete.

Metric/typed checkpoint component implementation IMPLEMENTED/verification PASSED;
installed arbitrary syscall interruption remains UNQUALIFIED. Full SEN-STORAGE-007
and ENG-002/Linux/platform remain IN_PROGRESS/PARTIAL/UNQUALIFIED. Next: integrate
log publication/checkpoint validation and exact original/cursor/occurrence/
accounting crash/recovery tests, then bootstrap/identity/configuration/renewal and
actual filesystem/estate/store qualification. Security/systemd/fleet/resources/
signed releases/coordinated actual originals/keys/SQL/VM/VL recovery remain open.


### Authenticated log event/cursor publication — 15 November2026

[Report](reports/SENTINEL-LOG-PUBLICATION.md), ADR-027 and SEN-STORAGE-007 now
implement unnamed exclusive events and HMAC-bound complete log state candidates,
pinned private reads/writes and exact namespace/source/history/original/generation/
active/cursor/accounting validation before mutation. Invalid inspection preserves
all files; cursor progress never proves ACK. Begin/supersession/history retain
separate gates and unchanged save avoids unnecessary writes.

Final142 log/124 metric-typed controlled crash cases, eight actual byte/inode log
kernel recoveries, six corrected kernel pressure cases,505 scoped races/four
itemized exclusions, three API races/zero skips, eight enrolled pressure cases
(3+7 pass events/zero skips) and19 frozen parsers/vet/builds pass with clean exits/
no timeout/owned cleanup.1319 companions and three original-source reconstructions
pin source/results and direct-root/obsolete-ACK-fixture failures. Source comparison
limits earlier drift to the unused changed kernel fixture; current final backend
sources agree. Owned DB stopped/zero disposable databases/roles/children; keys
stay private. No migration/API/store/dependency or production operation.

Log component IMPLEMENTED/PASSED; enrolled settled-pressure compatibility alone
PILOT_VALIDATED. Full SEN-STORAGE-007/ENG-002/Linux/platform remains
IN_PROGRESS/PARTIAL/UNQUALIFIED; earlier full-backend races FAILED/incomplete.
Next: authenticated never-used bootstrap intent/state/key/marker recovery, then
identity/configuration/enrollment/renewal and syscall/filesystem/estate gates.
Security/systemd/fleet/resources/signed releases/coordinated actual originals/
keys/SQL/VM/VL recovery remain open.


### Initial queue state/key/marker recovery — 15 November 2026

[Report](reports/SENTINEL-BOOTSTRAP-PUBLICATION.md), ADR-027 and SEN-STORAGE-007 now implement complete private
never-used bootstrap bundles and permanent completion seals in metric/typed/log
owners. Whole-directory/exact-lock/identity/history/sequence/cursor/receipt/key
validation precedes recovery; unknown or previously used state fails preserved.
Existing initial bytes never overwrite, completed state never resets, and old
binary downgrade needs review. Receipt/API/store contracts remain unchanged.

Final170 initial/recovery SIGKILL cases, six actual kernel ENOSPC cases,580 scoped
race events/five itemized exclusions, three API races/zero skips and eight enrolled
metric/log/software/FIM pressure regressions (3+7 pass events/zero skips) pass.
124 metric/typed and142 log checkpoint regressions also pass; ten parser tests,
frozen vet/builds, clean top-level exits/no timeout/owned cleanup and465 matching
non-cache backend identities retain exact scope. 2631 companion pins plus exact
original/overlay archives preserve failed scan/stability/parser/helper attempts.
Owned DB stopped/zero disposable databases/roles/native/probe children; keys stay
private. No migration/dependency/new API/store or production operation.

File bootstrap component IMPLEMENTED/PASSED; enrolled ordinary/settled-pressure
compatibility alone PILOT_VALIDATED. Full SEN-STORAGE-007/ENG-002/Linux/platform
remain IN_PROGRESS/PARTIAL/UNQUALIFIED; earlier full-backend races FAILED/incomplete.
Next: reproduce interrupted locked-inode accounting initialization, implement
non-destructive never-used recovery, then identity/configuration/enrollment/renewal
and installed syscall/filesystem/estate gates. Security/systemd/fleet/resources/
signed releases/Windows/macOS/coordinated actual originals/keys/SQL/VM/VL recovery
remain open. Blocker NONE for continued development.


### Initial accounting ledger recovery — 15 November 2026

[Report](reports/SENTINEL-LEDGER-BOOTSTRAP.md), ADR-027 and SEN-STORAGE-007 now extend bootstrap schema2 through
exact inactive initial accounting slots for metrics, typed records and logs.
Recovery appends only a missing authenticated suffix in the same owned locked
inode; it never truncates, replaces or resets a completed/used ledger. Completion
binds slot hash/lock name and requires full accounting before normal slot/session
validation. Legacy file-only intent and migration/gap contracts remain separate.

Baseline18 observations retain nine partial-write restart refusals. Final36 ledger
and170 file-publication SIGKILL cases,18 actual kernel ENOSPC cases,646 scoped races/
six itemized exclusions, three API races/zero skips and eight enrolled metric/log/
software/FIM pressure regressions (3+7 pass events/zero skips) pass.124 metric/typed
and142 log checkpoint regressions,13 parser checks and frozen vet/builds pass with
clean top-level exits/no timeout/owned cleanup. Nine captures match468 current
non-cache backend identities; 2914 companion pins preserve exact original/overlay
sources, legacy-fixture failures and pre-hardening drift. Thirteen stopped test
binaries remain decoded/hash-verified gzip evidence, reclaiming109166203 bytes
under actual workspace pressure; source/queues/keys are intact.

Ledger component IMPLEMENTED/PASSED; enrolled normal/settled-pressure compatibility
alone PILOT_VALIDATED. Full SEN-STORAGE-007/ENG-002/Linux/platform remains
IN_PROGRESS/PARTIAL/UNQUALIFIED; earlier full-backend races FAILED/incomplete.
Blocker NONE for continued development. Next: inspect/fault-test identity/enrollment/
configuration/renewal writers and implement independent authenticated publication/
recovery. Installed syscall/filesystem/estate, security/systemd/fleet/resources,
signed releases/Windows/macOS/coordinated actual originals/keys/SQL/VM/VL recovery
remain open. Owned DB stopped/zero disposable databases/roles/native/probe children;
no migration/dependency/new API/store or production operation.


### Initial enrollment publication recovery — 15 November 2026

[Report](reports/SENTINEL-ENROLLMENT-PUBLICATION.md) and [plan](plans/SENTINEL-ENROLLMENT-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, close
initial intent/identity named-staging exposure and pre-network pending CSR/key
validation. Pinned bounded private-directory/lock checks preserve unknown/unsafe/
orphan state. Anonymous exclusive files retain the original token/CSR/key and
issued identity; only matching completed initial residue can be synced/rechecked
and cleaned without replacing identity. Renewal/configuration replacement remain
independent follow-ups.

Final447 library/CLI races/six named exclusions, five API/domain races/zero skips,
17 controlled/reaped SIGKILL boundaries, six real kernel byte/inode ENOSPC cases,
9 parser checks and scoped vet/native/API builds pass with clean exits. Final
source captures match 471 non-cache backend inputs. Retained failures
include fixture serialization/read-only temp/path-scope mistakes, disk reserve
refusals and the corrected nonexistent API build path. 21 verified completed
binaries are gzip-retained, reclaiming 178180270 bytes; source/keys/spools stay intact.
Owned children/container are absent; no DB/migration/new endpoint/store/dependency
or production operation. Earlier full-backend race failures stay FAILED/incomplete.

Component implementation IMPLEMENTED; scoped verification PASSED; qualification
UNQUALIFIED (component TLS/fault labs, no new installed SQL/store acceptance).
Full SEN-STORAGE-007/ENG-002/Linux/platform IN_PROGRESS/PARTIAL/UNQUALIFIED;
blocker NONE. Next: independent authenticated renewal intent/activated identity
publication and approved applied-configuration recovery; real security/systemd/
journald/estate/fleet/resources/signed-release/Windows/macOS/coordinated actual
original/key/SQL/VM/VL recovery remain open.


### Certificate renewal publication recovery — 15 November 2026

[Report](reports/SENTINEL-RENEWAL-PUBLICATION.md) and [plan](plans/SENTINEL-RENEWAL-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, implement
unnamed initial renewal intent and complete authenticated issuance/activation-
receipt/identity candidates with independent next-key, immutable request/current
manifest/history/receipt authority. Only a durably confirmed activation response
can precede a local manifest proposal; normal activation rechecks central authority.
Invalid/stale/unsafe state fails preserved, including expired-prior and duplicate
recovery. Older strict readers refuse the optional local activation receipt;
downgrade cannot delete fences. Finished identity/API/telemetry formats remain.

Final479 library/CLI races/seven named exclusions, five API/domain races/zero skips,
51 controlled/reaped SIGKILL cases,14 real kernel pressure cases, three validator
negatives and vet/native/API builds pass with clean exits/no timeout. 474
non-cache backend inputs match three final captures. Fixtures do not qualify
central activation or installed SQL/store/syscall/estate behavior. Owned children/
container are absent; no DB/migration/new endpoint/store/dependency/production
operation. Two completed previous binaries remain gzip-retained with original/
decoded hashes, reclaiming16589177 bytes; source/keys/spools are intact.

Component implementation IMPLEMENTED; scoped verification PASSED; qualification
UNQUALIFIED; blocker NONE. Full SEN-STORAGE-007/ENG-002/Linux/platform remains
IN_PROGRESS/PARTIAL/UNQUALIFIED; earlier full-backend race failures remain FAILED.
Next: approved applied-configuration publication/recovery, then remaining installed/
estate/security/journald/systemd/fleet/resource/signed-release/Windows/macOS and
coordinated actual original/key/SQL/VM/VL recovery gates.


### Sentinel per-input observations and finite drain — 15–16 November2026

[Report](reports/SENTINEL-LOG-HEALTH-DRAIN.md), [plan](plans/SENTINEL-LOG-HEALTH-DRAIN.md)
and SEN-HEALTH-033 in [task.md](../task.md) implement bounded poll observations,
legacy negotiation, receiver scope/clock/key fences and explicit console uncertainty.
Final frozen installed004 qualifies384 complete finite originals/receipts,128
crash-retained records, actual VL/non-owner SQL and seven report denials. Scoped
component/browser checks pass; historical failures and unrelated dashboard
contract error remain. No migration or operating revision5 endpoint change.

Observation/finite-lab IMPLEMENTED/PASSED/bounded PILOT_VALIDATED; full
Sentinel/Linux/platform remains IN_PROGRESS/PARTIAL/UNQUALIFIED. This supersedes
the signed-release next-action navigation for health distinctions above.
Next: full10000-event durable queue under the complete continuous selected
workload, measured capture/ACK/backlog/per-input progression in a disposable
actual-store lab; remaining estate/families/long/fleet/release/native multi-store
recovery gates remain open.

### Sentinel fair log attempts and continuous full queue — 16 November2026

[Report](reports/SENTINEL-FAIR-DRAIN.md), [plan](plans/SENTINEL-FAIR-DRAIN.md),
ADR-035 and SEN-DRAIN-035 in [task.md](../task.md) implement bounded input-attempt
rotation, preserving original/checkpoint/recovery/receipt authority.689 scoped
races/two named skips/13 exclusions, scoped vet and component checks pass. Three
full native envelopes FAILED;003 observed complete930.300s capture/drain then
exceeded its total indexing deadline. Independent retained SQL/original/current-
authority/VL case PASSED/zero skips for15,640 originals/receipts/index IDs,680 each
across23 inputs, tenant denials and restricted non-owner runtime. Bounded retained
reconciliation alone PILOT_VALIDATED; native timing/fleet/admission/capacity/real
journald/estate and full Sentinel/Linux/platform remain IN_PROGRESS/PARTIAL/
UNQUALIFIED. Goal active. All owned processes/clusters/containers stopped; actual
originals/SQL/VL/keys and failed evidence retained. No operating endpoint/migration/
product dependency change. Next: profile actual production-build ingestion stage,
original publication and acceptance commit under the same declared load, preserving
all security, receipt and checkpoint fences. [Combined source/results](../artifacts/verification/sentinel-drain-20261116/summary.json).

### Sentinel actual standalone API ingestion baseline — 16 November2026

[Report](reports/SENTINEL-STANDALONE-INGEST.md),
[plan](plans/SENTINEL-STANDALONE-INGEST.md),
[evidence](../artifacts/verification/sentinel-standalone-20261116/summary.json)
and SEN-DRAIN-035 qualify only the complete finite synthetic standalone pipeline:
actual non-race API/native/SQL17/VL PASSED/zero skips,15,640 originals/receipts/
current authority/index IDs,680/input, tenant denials/non-owner runtime; builds/
vet/cleanup pass. Capture/drain429.732s; API median0.150333401s/eight items. The
current20-receipt/second workspace worker ceiling is below23/s nominal producer.
Independent direct denials FAILED missing-workspace500 (SEN-AUTH-036); late
publication trace FAILED zero selected calls. Overall PARTIAL; full Sentinel/
Linux/platform UNQUALIFIED, goal active. Earlier failed envelopes remain FAILED.
Owned children/clusters/containers stopped; actual SQL/original/key/VL/source
retained; concurrent recovery changes preserved; operating endpoint unchanged.
Next: map the exact missing-workspace cursor constraint error to not-found and
verify actual SQL/updated API missing and real foreign-workspace denials. Then
bounded index scheduling without weakening claim/authority/rule/durability
budgets; publication attribution during ingestion and remaining estate/fleet/
family/release/coordinated recovery remain open.


### Sentinel workspace denial and indexing follow-up — 16 November 2026

[Current report](reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md) supersedes the standalone baseline's next action and denial/late-observer findings above. SEN-AUTH-036 is IMPLEMENTED/PASSED/bounded PILOT_VALIDATED: actual restricted PostgreSQL and six direct API denials pass, missing workspace404 and no accepted receipts/foreign cursor commits. Four bounded20-item indexing batches preserve all current-authority/claim/durability/global/rule limits. Frozen004 full finite actual non-race API/native/PG17/VL PASSED in1018.10s/zero skips for15640 originals/receipts/current authority/index IDs/680 per23 inputs,10000 backlog/180 ticks and required failures/tenant checks;24 scoped races/builds/vet/active syscall observer pass.547 sources/16160 private data files/SQL dump/cleanup independently verified. Earlier001–003 datasets/artifacts unavailable after runtime replacement; historical results cannot be rechecked here. Later WITH-query observer SQL/compile verification stays separate from frozen004.

Capture/drain380.917s then446.144s index wait leaves overall capacity PARTIAL/full Sentinel UNQUALIFIED. SEN-INDEX-037 [backend comparison](../artifacts/verification/sentinel-index-visibility-001.json) now PASSED/zero skips: three20/80-item writes, medians1.005376/1.009788s,380 masked IDs/tenant/lost-reply/stable-retry checks and clean owned shutdown. IN_PROGRESS/PARTIAL/UNQUALIFIED; product change NOT_STARTED/changed SQL/full pipeline NOT_RUN, blocker NONE. Next executable work: [review80-item transaction occupancy/rule fairness](plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md#measured-follow-up-sen-index-037), then justified bounded implementation/races/SQL/full unchanged23-input qualification. Operating services/configuration/keys/queues and concurrent recovery preserved; no migration/dependency/production change. Estate/families/admission/sustained/fleet/releases/coordinated actual recovery remain open.


### Enterprise typography — 16 November2026

[Audit and implementation](reports/ENTERPRISE-TYPOGRAPHY.md),
[plan](plans/ENTERPRISE-TYPOGRAPHY.md) and UI-TYPE-002 in [task.md](../task.md)
standardize all30 current React destinations around shared Inter/JetBrains Mono
roles, readable operational data, UTC display, numerical alignment, contrast and
responsive accessibility. Build/223 frontend tests/29 font checks/115 production-
build browser tests pass with zero test skips;180 workstation/theme observations,
36 before/50 after screenshots and140 unchanged frozen inputs retain fixture scope.
IMPLEMENTED/PASSED; installed/production UNQUALIFIED. Legacy Cairo Arabic fallback,
large JS bundle warning and independent manual/installed acceptance remain.
No backend/API/schema/dependency/migration/production change. Next: independent
operator review with representative installed data; unrelated roadmap not started.
[Evidence](../artifacts/typography-20261116/manifest.json).

17 November typography live follow-up: shared rem sidebar geometry and fluid
command-counter columns fix200% brand overlap/navigation crowding. Build/223
component/29 font checks/115 isolated production-browser tests pass/zero failures
or test skips;141 frozen inputs remain unchanged. Actual local-auth30-route/360
theme-size-scale observations,60 WCAG scans and48 focus checks pass their
empty/error scope. [Live aggregate](../artifacts/typography-live-20261117-manifest.json)
records final exit0/PARTIAL data acceptance,48 captures and retained attempts.
Both active workspaces lack operational records; log service is unconfigured.
Cached-font startup tracing also records command-summary queue displacement
0.257907; independent loading-geometry follow-up remains open. Typography
IMPLEMENTED; full requested populated acceptance PARTIAL/UNQUALIFIED. Next:
already commissioned permitted assets/collectors/alerts/logs and independent
screen-reader review. No backend/deployment/shared service operation.


17 November typography full continuation (supersedes the preceding open steps):
IMPLEMENTED; scoped verification PASSED; full operational acceptance PARTIAL and
production/human UNQUALIFIED. Final227 frozen inputs, build/237 component/166
production-browser tests/29 font checks pass; actual30-route plus five detail/
CPU-memory matrices cover420 observations/70 scans/48 focus checks/88 captures.
Peer11 flows/32 scans and native005 exact-table/message evidence pass. Summary
loading, log/device focus, full IP/controls/drawer reflow and readable scrolling/
light contrast are corrected. First/repeat startup0.083096/0.095355 replaces the
previous0.257907 insertion defect, without font/cache-attributed claims.
One actual host/112 actual log lines/one labeled exercise alert;8 main/4 peer
telemetry503 resource errors retain their separately diagnosed cache/time-window
boundary dependency. Human12-task worksheet explicitly deferred by user; busy
fleet/queue and production qualification remain open. Owned lab stops after
review; shared services/current concurrent inventory/stream work are preserved.
[Current audit](reports/ENTERPRISE-TYPOGRAPHY.md), [accessibility worksheet](reports/ENTERPRISE-TYPOGRAPHY-ACCESSIBILITY.md),
[final source/results/captures](../artifacts/typography-acceptance-20261117-manifest.json).
Next: separately authorized telemetry-boundary qualification and later accountable
human review with representative permitted data; no unrelated roadmap is started.


### Command Center V2, Obsidian and repository repair — 20 November 2026

[Current report](reports/COMMAND-CENTER-V2.md), [plan](plans/COMMAND-CENTER-V2.md)
and UI-COMMAND-008/UI-COLOR-009/DEV-REPO-010 in [task.md](../task.md) record the
supported console, global color system and resolved concurrent merge. Source/
component/schema/production-build browser checks pass with declared external
skips; installed/production qualification remains open. No release or migration
execution. Next: representative installed operator acceptance, with separately
commissioned queue work continuing after handoff.


20 November log anomaly completion: [DET-013 report](reports/LOG-ANOMALY-COMPLETION.md)
records IMPLEMENTED/PASSED for deterministic source/store/browser/CLI scope.
Definition/site and atomic version fences, host-only SQL alerts, fair rotation,
feedback/retrain/evidence controls and private held-out validation are complete.
Actual PG17.12/VictoriaLogs/HTTPS replay/rollback/denials and browser workflows
pass; full operational accuracy/capacity remains UNQUALIFIED because no reviewed
operational dataset is available. Next: representative approved labeled cohorts,
then sustained/multi-replica acceptance. Existing local API/Sentinel are preserved.

20 November Loghub follow-up: [BGL public benchmark](reports/LOG-ANOMALY-COMPLETION.md#loghub-bgl-public-benchmark--20-november-2026)
is complete for volume/frequency/novelty. Pinned archive/full 4,747,963-line parsing,
converter regressions and 18 actual offline CLI cohorts pass; the frozen held-out
week contains 205,675 events/383 labeled nonempty windows, with 1,633 unknown empty
intervals. False-positive rates 45.45%/39.67%/20.45% are adverse evidence, not an
accuracy acceptance pass. Full estate/production remains UNQUALIFIED. No live
ingestion or service changes. Next: reviewed representative estate cohorts and
agreed accuracy budgets before independent evaluation; no held-out tuning.
