# AETHER ATLAS — project task status

## AUD-REPO-20261202-FIX — hard-audit remediation — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IN_PROGRESS` overall. HA-001/002/003/004/005/008/009 `IMPLEMENTED`; HA-006 has scoped assessment budgets/measured SQL cancellation and HA-007 has strict npm/immutable image/CI controls, both broader findings remain unfinished. |
| Verification | `PARTIAL` overall.95 frontend cases/compiler/build pass;17 distinct new browser cases have11 initial plus6 corrected-label recheck passes, system Chrome157/fixture scope.10 scoped Go race pass events/zero skips, vet/API build, actual private non-owner PG17.12/schema048 cancellation/rollback/fence recovery pass. All6557 original agent identities match Git-only export and six affected packages pass. Five release/commissioning tests and isolated Compose rendering pass. Exact failed attempts, source boundaries, bundle warning and preserved original-fixture whitespace remain recorded. |
| Qualification | `UNQUALIFIED` for full installed/platform/estate/production. Actual PG proves only its controlled transaction/cancellation component. |
| Blocker | `NONE` for continued safe source/measurement work. Broader hot-path retained-size/concurrency acceptance, immutable APT/package set and actual built release artifacts/rollback remain open; no complete-current-tree pass inferred across concurrent edits. |
| Evidence | [Remediation report](docs/reports/HARD-AUDIT-REMEDIATION-2026-12-02.md), [portable results/source identities](docs/reports/evidence/hard-audit-remediation-20261202.json), [execution plan](docs/plans/HARD-AUDIT-REMEDIATION-2026-12-02.md), raw `artifacts/verification/hard-audit-remediation-20261202/`. Exact Aether fixture/metadata corrections staged for Git-only proof; no whole-tree staging, commit or push. No migration authored or operating service/deployment/credential changed; concurrent schema048 work preserved and exercised only in the owned lab. |
| Next action | Declare retained-size/concurrency cohorts for remaining transaction hotspots; measure actual PG hold/wait/memory behavior, then apply justified domain bounds without removing serialization or audit/commit fences. Continue immutable APT/artifact release work afterward. |

## AUD-REPO-20261202 — repository hard audit — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the requested repository-wide audit and Markdown report. Application remediation and roadmap execution were not started. |
| Verification | `PARTIAL` for product assurance: frozen backend vet/build/module integrity, Svelte check/tests/build/assets/colors, installed dependency tree and70 additive agent test events pass. Frozen full Go:3239 pass events/1 failure/133 skips; Python493 tests/1 failure/1 error/135 skips; unpinned Chrome157:177 pass/3 fail. Agent source integrity fails13 ignored/untracked original fixtures. Concurrent corrections receive2 selected Go and26 API-contract passes; no whole-current-tree pass inferred. Documentation/evidence checks are recorded with the audit artifacts. |
| Qualification | `NOT_APPLICABLE` for this documentation deliverable; full platform remains `UNQUALIFIED`. No installed database/device/recipient/restore/capacity or production qualification was commissioned. |
| Blocker | `NONE` for the report. Pinned Chromium is unavailable; actual-store/live gates were intentionally unconfigured. Source changed concurrently, so full-suite evidence is bound to the retained frozen snapshot. |
| Evidence | [Hard audit](docs/reports/REPOSITORY-HARD-AUDIT-2026-12-02.md), [portable results/source identities](docs/reports/evidence/repository-hard-audit-20261202.json), [scope plan](docs/plans/REPOSITORY-HARD-AUDIT-2026-12-02.md), raw `artifacts/verification/repository-hard-audit-20261202/`. Nine open findings and three separately rechecked concurrent corrections; initial environment/probe/browser attempts retained. No application/schema/dependency/runtime changes by this audit; existing work preserved. |
| Next action | Reproduce HA-001 using the actual collector telemetry JSON envelope, then make a localized active-chart adapter correction with unknown/zero and scope regressions. Other audit follow-ups remain queued in the existing backlog. |

## DOC-AUD-002 — console, stack, fork and toolchain reconciliation — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded documentation correction: identify Svelte 5 as the active console, distinguish the historical React proposal/rollback archive, and describe the Telegraf-based Aether Atlas NOC Agent fork and its unfinished qualification accurately. |
| Verification | `PARTIAL` overall. On this checkout, Node 24.16.0 `npm --prefix frontend run test` passed 13/13 files; `npm --prefix frontend run build` passed Svelte checking (zero errors/warnings) and Vite production bundling; Go 1.26.10 `go build ./...` exited 0. Targeted links and `git diff --check` on this task's files pass. Repository-wide `git diff --check` reports trailing whitespace in the concurrently modified generated `docs/feature-register/enterprise-feature-gap-register.v1.csv`; it was not changed here. Full Go tests, browser E2E, installed and production checks were not run. |
| Qualification | `NOT_APPLICABLE` for this documentation task. The Telegraf-based agent remains `UNQUALIFIED` for centrally authenticated delivery, managed configuration/updates, fleet, offline release and production. |
| Blocker | `NONE` for the documentation scope. The requested phrase “remove anything else” does not name a removal set; no upstream Telegraf sources or legacy Sentinel recovery material were deleted. |
| Evidence | [Technology stack](docs/TECH_STACK.md), [14 November gap-audit snapshot](docs/PROJECT_GAP_AUDIT.md), [README](README.md), [fork audit/verification](aether-agent/docs/aether/FORK_AUDIT.md), [AGENT-FORK-001](#agent-fork-001--telegraf-fork-audit-and-linux-foundation--2-december2026). The caller-reported archive result (Go 1.23.2, Node 22.16, no `frontend/node_modules`, seven static checks passed/twelve environment or dependency failures) was not reproducible from the current checkout: this session had Go 1.26.10 and Node 24.16.0 available by explicit path and frontend dependencies present. The archive result is partial environment evidence, not a full-suite pass. |
| Next action | If removal is intended, identify the exact paths/capabilities. The upstream engine, plugins, CLI, license and reference documentation are fork content; legacy Sentinel records and state code retain recovery compatibility. |

## UI-015 — Phase 3 Dashboard Directory and Saved Dashboards — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded `dashboards` and `custom_dashboards` frontend batch. The full Phase 3/full directive remains `IN_PROGRESS`. |
| Verification | `PARTIAL` overall; frontend/compiler/unit/build and fixture-browser/visual scope `PASSED`: zero Svelte diagnostics, 79 unit cases, production build and31 focused Chromium cases with zero skips/failures. A selected Go dashboard contract test could not execute because package compilation stopped at a concurrent Sentinel test error (`sentinel_live_test.go:359`, undefined `sentinelVMWriteBoundary`). |
| Qualification | `UNQUALIFIED` for installed identity/RLS/store persistence and production dashboard operation; fixture browser evidence does not certify them. |
| Blocker | `NONE` for the frontend batch. Backend package compilation currently blocks selected Go contract execution; no unrelated Sentinel source was changed. |
| Evidence | [Plan](docs/plans/AETHER-ATLAS-PHASE3-DASHBOARDS.md), [verification report](docs/AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-dashboard-directory-and-saved-dashboards), [31-case Chromium results/captures](artifacts/verification/saved-dashboards-20261202/). Source: `frontend/src-svelte/DashboardsWorkspace.svelte`, `DashboardEditor.svelte`, `DashboardPreview.svelte`, `dashboards.ts`; backend contract inspected in `backend/internal/platform/dashboards.go` and `shared_views.go`; OpenAPI paths in `api/openapi.json`. |
| Next action | Continue Phase 3 with server-paged, filterable alert triage on the existing bounded queue contract, then incident/response workflow depth. Rerun selected Go dashboard contracts after the concurrent test-package compile repair. |

No backend/API/schema/storage/dependency or operating-service change was made in this batch. A Svelte shadowing/parser issue in dashboard URL updates was reproduced and corrected to use the browser History API explicitly and a build-compatible default parameter; final compiler/build/browser evidence is after that correction. Existing worktree changes remain preserved.

## DB-AUD-008 — dependency cancellation and authority review — 2 December 2026

## DB-AUD-008 — dependency cancellation and authority review — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded source review and explicit next-case definition; product behavior unchanged. The complete Phase4/six-phase mandate remains `IN_PROGRESS`. |
| Verification | `PASSED` for source/test-path review of native projection, log indexing, store adapters and existing reliability cases; documentation references and consistency checked. No application tests or live store scenarios were run for this documentation increment. |
| Qualification | `UNQUALIFIED` for actual-store cancellation during in-flight writes, authority revocation during writes, freshness SLO, sustained backpressure, coordinated047 recovery and production. |
| Blocker | `NONE` for controlled follow-up. Cancellation can leave a native claim until its two-minute lease expires when the caller context prevents recording the ambiguous result. |
| Evidence | [Outage plan review](docs/plans/DATABASE-DEPENDENCY-OUTAGES.md#bounded-cancellation-and-authority-review--2-december-2026), `backend/internal/platform/sentinel_projection.go`, `backend/internal/platform/logs_worker_receipts.go`, `backend/internal/platform/telemetry_store.go`, `backend/internal/logintel/victorialogs.go`, `backend/internal/platform/logs_worker_reliability_test.go`. Existing memory tests and real clean-stop VM/VL cohorts have separate scopes. |
| Next action | Add a separately opted-in actual authenticated PG17/current047/VM1.154.0 barrier case for cancellation during a confirmed external write and a separate authority change during write. Verify SQL lease/offset/original state and independently query the store; retain at-least-once ambiguity explicitly. |

## DB-AUD-008 — actual log-store process outage — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for separately opted-in VL stop/restart mode and idempotent owned-child lifecycle in the actual native log fixture. Product code unchanged; full Phase4/six-phase mandate `IN_PROGRESS`. |
| Verification | `PASSED`:1 new actual race case/zero skips/failures on non-owner PG17.12/current047/authenticated VL1.54.0. Real VL stops/listener closes/health unavailable; two originals remain exact, receipts accepted+storage_write_unconfirmed with attempt1/released claims, indexed count0/failure delta2. Immediate pass honors stored due time; same-origin/data new PID/auth401 and actual due deadline yield2 scoped/masked queryable events. Both VL processes and PG exit0, DB/role census0/0, no owned group, directory removed. |
| Qualification | `UNQUALIFIED` for exhaustive timeout/cancellation/authority/backpressure/freshness, pre-existing VL-data/backup recovery, arbitrary crash/media/host loss, sustained capacity, coordinated047 restore and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for controlled continuation. Handled retry/accepted original is distinct from confirmed indexing. |
| Evidence | [VM/VL process results](docs/reports/DATABASE_DEPENDENCY_OUTAGES.md), [plan](docs/plans/DATABASE-DEPENDENCY-OUTAGES.md), `artifacts/verification/database-vl-process-20261202/`. Current751 identities differ from VM-run only in opt-in log fixture; all product/other750 inputs match. Actual producer hash/59-dependency attestation justify reuse without rebuild. Prior full suite/source and successful stages remain historical, not repeated. No operating service/credential/queue/checkpoint, migration/security/lifecycle change. |
| Next action | Review remaining bounded timeout/cancellation/current-authority/backpressure/freshness and qualify current047 coordinated recovery in new owned stores; preserve reviewed lifecycle/IO/deployment and capacity gates. Splunk input restoration remains separate and unfinished. |

## DB-AUD-008 — actual metric-store process outage — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for a separately opted-in VM stop/restart mode in the shared native-library fixture. Product code unchanged; full Phase4/six-phase mandate `IN_PROGRESS`. |
| Verification | `PASSED`:1 new actual race case/zero skips/failures on non-owner PG17.12/current047/VM1.154.0. Owned VM shutdown exit0 and closed port precede actual worker failure; exact original, retry_pending/offset0/released claim and pending agent state retained. Immediate pass claims0; stored30s deadline honored without clock/policy/lease/checkpoint edits. New VM PID with auth enforced yields indexed offset1/query; revocation preserves original. Both VM processes/PG stop exit0, DB/role census0/0, no owned test group, directory removed. |
| Qualification | `UNQUALIFIED` for standalone host sampling in this new case, VL-process outage, exhaustive failure/authority/backpressure/freshness, pre-existing VM-data recovery, arbitrary crash/media/host loss, coordinated047 restore, sustained capacity and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for continued controlled verification. A handled work-attempt count is not an indexed count; original receipt and downstream metric projection remain distinct. |
| Evidence | [Result](docs/reports/DATABASE_DEPENDENCY_OUTAGES.md), [plan](docs/plans/DATABASE-DEPENDENCY-OUTAGES.md), `artifacts/verification/database-vm-process-20261202/`. Current751 inputs differ from preceding standalone snapshot only in the opt-in native fixture; all product/other750 inputs agree. Prior full suite retains its historical source/scope, successful stages not repeated. No operating service/credential/capture-state, migration or security change. |
| Next action | Actual VL-process stop/restart with retained original/SQL pending/index/query behavior; broaden timeout/cancellation/authority/backpressure/freshness, then reviewed lifecycle/IO/deployment and current047 SQL/original/key/VM/VL restore/capacity. Separate Splunk input restoration remains unfinished. |

## DB-AUD-008 — standalone CPU/log/certificate store reliability — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the standalone CPU fixture's current authenticated bootstrap marker prerequisite and corruption-negative control. Product code unchanged in this continuation; full Phase4/six-phase mandate remains `IN_PROGRESS`. |
| Verification | `PASSED` for two new actual race cases on non-owner PG17.12/current047/authenticated VM1.154.0/VL1.54.0: standalone kernel33 CPU series, three original/three fresh receipts, settled-publication SIGKILL/restart, ingress503/lost committed reply/exact provenance; separate actual two-log/receipt/VL scope and two crashes plus generation2 certificate renewal with lost renew/activate replies, preserved ciphertext/key/producer and historical VM visibility. Both successful labs clean, DB/role census0/0; no remaining owned process group. |
| Qualification | `UNQUALIFIED` for fleet/sustained load, arbitrary crash/media/host loss, store-process outage, exhaustive current-authority/freshness/backpressure, coordinated047 restore and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for controlled continuation. Initial stale CPU marker fixture failure retained; its post-test child census NOT_RUN, entire owned cluster removed. Corrected fixture authenticates the exact marker and refuses a corrupt inspection copy without retained-byte mutation; unknown files are not deleted/allowed. |
| Evidence | [Report](docs/reports/DATABASE_NATIVE_STORES.md), [plan](docs/plans/DATABASE-NATIVE-VM-QUALIFICATION.md), `artifacts/verification/database-native-standalone-vm-20261202/` and `database-native-stores-20261202/`. Same751 inputs across successful CPU/renewal; only two previously skipped fixtures differ from prior full suite, all product inputs match. Exact producer hash and actual59-dependency graph justify reuse without rebuild. Prior passed stages not repeated; no operating service/credential/queue/checkpoint, migration/security/lifecycle change. |
| Next action | Extend actual dependency-store outages/timeouts/cancellation and current-authority/backpressure/freshness; complete reviewed lifecycle/IO/deployment and coordinated047 SQL/original/key/VM/VL restore/capacity. Preserve the distinction between actual kernel CPU and the deliberately seeded historical renewal metric. Separate Splunk input restoration remains unfinished. |

## DB-AUD-008 — authenticated native-library VM branch — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for opt-in fixture BasicAuth/status correction and stale schema log label. No product code change in this continuation. Full Phase4/six-phase mandate remains `IN_PROGRESS`. |
| Verification | `PASSED` for the newly exercised actual race scenario: native-library TLS1.3 enrollment/configuration/original/SQL-failure orphan/queue-reopen/retry/immutable fences/revoke plus real authenticated VM1.154.0 indexed receipt/offset1/query. One test passes/zero skips/failures on non-owner PG17.12/current047. Baseline reproduces query-auth failure with authentication retained; both labs prove unauthenticated401/authenticated200, child DB/role census0/0 and full owned cleanup. |
| Qualification | `UNQUALIFIED` for standalone daemon host measurements, exhaustive dependency/authority/outage/restart/backpressure/freshness, sustained capacity, coordinated047 recovery and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for controlled continuation. Prior full suite is retained at its exact source boundary, not rerun/relabelled; only the previously skipped live fixture differs from751 prior inputs and is now separately race-tested. All production inputs match. |
| Evidence | [Result](docs/reports/DATABASE_NATIVE_VM.md), [plan](docs/plans/DATABASE-NATIVE-VM-QUALIFICATION.md), `artifacts/verification/database-native-vm-20261202/`. Baseline and qualified source/commands/failures/cleanup remain. No operating service/data/credential/queue/checkpoint, migration, security relaxation or new infrastructure. |
| Next action | Qualify actual standalone producer projection and current-authority/ambiguous-retry behavior against owned authenticated VM; widen dependency outage/restart/backpressure/freshness and category-specific lifecycle/IO/deployment/coordinated047 recovery/capacity. Separate Splunk input restoration remains unfinished. |

## DB-AUD-008 — Phase4 metrics/logs response reliability — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the reproduced VictoriaMetrics false204 response-completion defect: reject failed/oversized bounded acknowledgement reads, preserve safe503, admission charges and caller-owned retry. Complete Phase4/six-phase mandate remains `IN_PROGRESS`. |
| Verification | `PASSED` for declared scopes:131 focused race pass events/four explicit live skips; actual disposable non-owner PG47/VM1.154.0 accepted-before-truncated-response,87 unchanged operational workspace tables, retained cost, explicit exact retry and valid-zero/missing queries; separate actual VL1.54.0 ingestion/search/scope/pagination/analytics case passes. Full backend vet/tests/build exit0,3151 test/subtest passes/128 explicit skips. |
| Qualification | `UNQUALIFIED` for actual native-producer projection to VM, exhaustive outage/cancellation/restart/backpressure/freshness, enterprise capacity, coordinated047 recovery and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for controlled continuation. Baseline/fixture/wrapper failures retained; actual VM case passed and was independently reconstructed after the reporting parser failed, without rerunning it. Post-test child database/role census NOT_RUN; entire owned cluster was stopped/removed. |
| Evidence | [Report](docs/reports/DATABASE_TELEMETRY_RELIABILITY.md), [plan](docs/plans/DATABASE-VM-WRITE-AMBIGUITY.md), [operations](docs/operations/DATABASE_OPERATIONS.md#telemetry-write-completion-and-ambiguous-outcomes); `artifacts/verification/database-vm-response-20261202/`. Native SQL/VM, VL and full regression751 identities agree; focused drift is only a previously skipped live fixture column spelling corrected before actual SQL execution. Source archive/member verification retained. All owned store processes/directories removed; no operating/migration/credential/queue/checkpoint/lifecycle change. |
| Next action | Extend actual dependency outage/cancellation/process-restart/backpressure and stale/missing/zero matrices. Before authenticated native-to-VM qualification, reproduce the optional live fixture's missing instant-query BasicAuth and repair the fixture rather than disabling authentication; that branch remains NOT_RUN. Continue category-specific lifecycle, synchronous IO/deployment budgets and coordinated047 SQL/original/key/VM/VL restore/capacity. Splunk input restoration remains a separate unfinished local-operations task. |

## DB-AUD-006/007 — native payload ownership and lifecycle — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IN_PROGRESS` for complete native/flow lifecycle. Original/SQL metadata baseline,5000/connector flow boundary/safe-error repair and fixed-size native capacity observations are `IMPLEMENTED`. Observations reuse actual complete scans/confirmed append, with real validity/time/age and unknown usage; native metrics add no filesystem/SQL/kernel-lock work and never govern admission/deletion. No storage/migration/durable layout/retention change. FIM accounting protection and scoped OpenAPI503 responses remain. |
| Verification | `PARTIAL` overall; current native-observation increment `PASSED`: pre-change scan baseline,15 functional race cases including actual child-only EFBIG, current scan/copy case and3 actual native/mTLS/PG47/protected HTTPS cases pass. Retained original/retry/reopen/typed/pending/unknown/quota/race/privacy/time semantics pass. Full current backend vet/tests/all-command builds exit0,3140 passes/127 explicit skips;749 source identities agree. Earlier flow10-case/native IPFIX checks and all failed pre-fix/fixture/wrapper evidence retain their own boundaries. Actual VM projection, reviewed lifecycle, sustained capacity and coordinated-recovery remain NOT_RUN/unqualified. |
| Qualification | `UNQUALIFIED` for reviewed reclamation, sustained/high-volume native/flow capacity, VM/VL, coordinated current-schema restore and production. Only the bounded3-record native loopback IPFIX/HTTPS/non-owner SQL pilot is `PILOT_VALIDATED`; numeric storage there is explicitly a test double. |
| Blocker | `NONE` for controlled continuation. Finite retained limits do not replenish; safe capacity refusal is not retention enforcement. |
| Evidence | [Native ownership](docs/reports/DATABASE_PAYLOAD_LIFECYCLE.md), [flow](docs/reports/DATABASE_FLOW_STORAGE.md), [current native observations](docs/reports/DATABASE_NATIVE_CAPACITY.md), [observation plan](docs/plans/DATABASE-NATIVE-CAPACITY-OBSERVABILITY.md), [retention](docs/RETENTION_AND_HOLDS.md); `artifacts/verification/database-native-capacity-20261202/combined-qualification.json` plus earlier source-bound payload/flow evidence. Getter copies allocate no heap in the measured race case; historical copy is not live truth or an admission speedup.749 current inputs/member-hash archive agree;001–047 unchanged. Owned SQL/roles/native children cleaned; no operating service/credential/queue/checkpoint/data change. |
| Next action | Category-specific reviewed dependency/hold/replay/tombstone/recovery rules before reclamation; preserve observations as metadata only. Qualify native422 behavior, synchronous filesystem/deployment budgets and sustained envelope. Continue actual VM/VL failure/backpressure/query/freshness and coordinated047 SQL/original/key/VM/VL recovery/capacity. Full six-phase mandate remains active. |

## DB-AUD-003/004 — measured pool admission and observability — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for corrected post-admission operation clocks, configurable bounded pool/workspace setup, independent rollback cleanup, safe503 and fixed-cardinality authenticated pool/SQL/With metrics plus optional loopback worker exporter. Existing cursor/UI-watermark/RLS/authority/recovery fences and pool sizes preserved. Full DB-AUD-003/004 and six-phase mandate `IN_PROGRESS`. |
| Verification | `PASSED` for the declared increment: baseline6 and smoke15 race events; current25 focused/306 SQL race cases plus1 dedicated SCRAM-loopback batch case, zero test-level fails/skips. Actual deadlock, commit cancellation/ambiguity, panic/rollback/PID reuse, internal/caller budgets and protected worker HTTP pass. Full backend vet/tests/worker build exit0;3133 unit/component passes/124 explicit test skips. All744 captured backend inputs agree. Original functional wrapper's no-test-package classification failure is retained and independently audited, not rerun or hidden. |
| Qualification | `UNQUALIFIED` for installed deployment, complete direct-operation/statement/transaction policy, deployment connection envelope, sustained/fleet/cold-cache capacity, coordinated047 multi-store restore and production. Full mandate verification `PARTIAL`. |
| Blocker | `NONE` for continued safe development. Five-second acquisition/admission defaults are finite but untuned; same-workspace serialization remains intentional, not optimized away. |
| Evidence | [Report](docs/reports/DATABASE_POOL_OBSERVABILITY.md), [plan](docs/plans/DATABASE-POOL-OBSERVABILITY.md), ADR058, [metrics](docs/PLATFORM_METRICS.md#postgresql-pool-and-workspace-admission); `artifacts/verification/database-pool-20261202/`. Controlled120ms hold clock lag122.114278→0.003647ms (pool),122.750786→0.008957ms (workspace), point observations only. No schema/historical migration/service/DSN/credential/queue/checkpoint change; owned clusters removed. |
| Next action | DB-AUD-006/007 native payload ownership/lifecycle inventory and measured retention contract; complete remaining direct-operation budgets and VM/VL failure/backpressure/freshness, coordinated047 SQL/original/key/VM/VL recovery and capacity. Preserve the complete user mandate and all historical failed evidence. |

## DB-AUD-005 — bounded log-worker scheduling — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for047 private expression due/recent/readiness keys, sparse legacy cohort and bounded canonical/legacy global merges. Original JSON/columns/history, staged-age/fairness/claims and workspace RLS remain authority; no new store/table/column/payload rewrite. |
| Verification | `PASSED` for the declared scopes:146 distinct SQL/race events across145 successful broad cases plus the prerequisite-corrected batch case, no unresolved fail/skip;2340 clock comparisons;48 actual old/current prepared plans and exact selected-object equivalence;043–046 upgrade/replay/custom-object preservation; full backend vet/tests exit0,3128 passes/112 declared skips. Only later drift is evidence reporting in the skipped installed-dashboard test; current platform vet/compilation passes separately. Preserve all initial skip/failure artifacts and source boundaries. |
| Qualification | `UNQUALIFIED` for enterprise/sustained/cold-cache load, representative legacy share, index write/WAL/IO growth, coordinated047 restore and production. |
| Blocker | `NONE` for continuing the full mandate. The all-legacy compatibility cohort remains scan/sort-bound with modestly higher measured latency and larger buffer work; not a universal performance improvement. |
| Evidence | [Current report](docs/reports/DATABASE_LOG_WORK_PLANS.md), [plan](docs/plans/DATABASE-LOG-WORK-PLANS.md), ADR057; `artifacts/verification/database-log-work-20261202/combined-qualification.json`, `qualified/`, `batch-loopback/`, `regressions/`, `current-compilation/`.10k due custom-plan old/current22.942/0.667ms and4156/59 hits; point observations, not percentiles/capacity.001–046 unchanged;047 frozen. All owned clusters/child DBs/roles cleaned; no operating migration/service/configuration action. |
| Next action | DB-AUD-003/004: measure workspace cursor wait/hold and pool acquisition/deadline/observability behavior without weakening UI commit-watermark/recovery fences. Native payload lifecycle, VM/VL failure/backpressure/freshness and coordinated047 recovery/capacity remain open. Full six-phase goal active. |

## DB-AUD-002 — bounded paging and schema046 — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for64-row SQL pages/targeted routing/escalation/dispatch/acknowledgement paths and045/046 indexes/projection. JSON remains authority; actual clock/claim/callback/recovery fences retained. |
| Verification | `PASSED` for181 current-source SQL/race events/zero failures/skips, owner-SQL migration collisions/replay, measured runtime/RLS plans,21-sample before/after and full backend vet/exit0. Broader regression remains `PARTIAL`: latest outer command exits143 after2686 passes/60 skips/no observed failures; no owned child remains and sender/cause is unknown. Older recovered output has3113 passes/106 skips/no failures but unknown wrapper exits/source agreement. |
| Qualification | `UNQUALIFIED` for enterprise capacity, active/sustained/fleet load, online migration, coordinated046 restore and production. |
| Blocker | `NONE` for the bounded paging component. Full backend attempt is interrupted, not passing. Current source compiles; only the missing io import and nonexistent realtime fixture timestamp were repaired in concurrent collector files, preserving other work. |
| Evidence | [Report](docs/reports/DATABASE_PAGING_BOUNDS.md), [plan](docs/plans/DATABASE-PAGING-BOUNDS.md), ADR055; `artifacts/verification/database-paging-20261202/`.10000 terminal-history synthetic p50 changes428.189406→0.788461ms and mean allocated bytes205465397→40513; not enterprise capacity. All owned SQL clusters stopped/removed. No operating migration, service, credential, source, queue or checkpoint action. |
| Next action | Current Go qualification is complete for this component. DB-AUD-005 now implements/qualifies the047 query correction; next measure workspace/pool occupancy and observability. Broader current-source regression outcomes are recorded with that increment. Full six-phase mandate stays active.046 physical backfill/validation/index scans need verified backup/WAL/disk/lock planning before approved live execution. |

## AGENT-FORK-001 — Telegraf fork audit and Linux foundation — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IN_PROGRESS` for the complete seven-stage user mandate. Stage1 audit/source-package-dependency inventories and six Stage2 designs are written. Additive Linux foundation is `IMPLEMENTED`: native CLI, one Telegraf runtime, exact-byte parse validation, persistent producer UUID, private state, kernel runtime lease and honest local health/counters. Existing engine/plugins/module/licenses and all6,557 imported files are unchanged. |
| Verification | `PARTIAL` overall. Full archive comparison matches all6,554 files of public upstream commit a88640e356fc1e35a10f63eb30f4a3a108a113b8, plus3 pre-existing READMEs. New-code21 top-level/34 test-subtest events and race checks pass with no skips; selected original/core/CLI scope648 pass events with18 explicit unbounded-disk-buffer capacity skips. Default Linux full-registration binary and two-run native process/duplicate/TERM/restart checks pass. Supported upstream `make vet` passes; raw default vet reports its existing generated-parser warnings. Whole-module short tests reached104 passing packages before the declared time limit; full compatibility is unfinished. Exact final artifact/check identities are in the linked evidence. |
| Qualification | `UNQUALIFIED` for central authenticated telemetry/agent health, offline delivery guarantees, actual devices, management/config/updates, Debian/systemd, Windows, fleet, capacity and production. Local producer identity is not a central agent enrollment. |
| Blocker | `NONE` for further safe development. Standalone fork ancestry/release trust, all-plugin finished test coverage and secure existing-protocol delivery remain open prerequisites; no missing central service is assumed from old documentation. |
| Evidence | [Audit](aether-agent/docs/aether/FORK_AUDIT.md), [full plan and fourteen acceptance gates](docs/plans/AETHER-AGENT-FORK.md), [verification/every command outcome](aether-agent/docs/aether/VERIFICATION.md), [changed files](aether-agent/docs/aether/CHANGED_FILES.md), [ADR054](docs/ARCHITECTURE_DECISIONS.md#adr-054--additive-telegraf-based-aether-agent-with-central-authority). Both supplied specifications are retained verbatim. Full binary lives under ignored `aether-agent/build/aether/`; parent Git identity is not used as fork provenance. No database/API migration, live service/credential/configuration or production operation by this increment. Concurrent unrelated work is preserved. |
| Next action | Continue Stage4: implement a narrow authenticated adapter/hook for the existing Telegraf JSON ingress with exact204 acknowledgement, redirect/proxy/response limits, measured acknowledgement clock and bounded backoff; prove disposable TLS/backend/WAL outage and restart behavior using existing storage/repair authority. Then execute the remaining stages in order. Do not repeat the completed audit/design or mark the full agent complete. |

## UI-015 — Phase 3 Command Center and Wallboard — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for this bounded frontend contract batch: dedicated overview/wallboard workspace, actual twelve nested groups/exact totals/eight-item bounds, coherent estate health/coverage/collector/type evidence and explicit aggregate unavailability. Real manual/30/60/120 polling, pause/error/cleanup, fullscreen/scale and owning versioned detail/queue navigation. Full Phase 3/full directive remains `IN_PROGRESS`. |
| Verification | `PARTIAL` overall. Frontend/compiler/unit/build/fixture-browser/visual `PASSED`:25 runes components, zero diagnostics, 68 unit cases, 146 full Chromium cases and 8 extra visual cases, zero skips/flakes. Covered WCAG2.2 tags, mobile keyboard scrolling, dark/light/fullscreen and all four desktop sizes. Selected Go contracts `FAILED` before execution on unrelated concurrent package compilation; no backend pass inferred. |
| Qualification | `UNQUALIFIED` for installed identity/RLS/stores, complete routes, persistent streams, comprehensive accessibility/performance and production. |
| Blocker | Backend test package currently fails at concurrent `aether_collectors_test.go:64` (`f.now` undefined); initial missing `io` import changed before retry. No blocker for safe independent dashboard frontend development. |
| Evidence | [Verification](docs/AETHER_ATLAS_VERIFICATION_REPORT.md#phase-3-command-center-and-wallboard-verification), [plan](docs/plans/AETHER-ATLAS-PHASE3-COMMAND.md), [81 frontend identities/results/captures and backend failures](artifacts/verification/command-workspaces-20261202/summary.json). No backend/dependency/schema/storage/credential/service change by this task; concurrent work preserved. |
| Next action | Rerun selected command Go contracts after the owning compile repair; continue Dashboard Directory and Saved Dashboards with actual shared-view/dashboard capabilities, scope, mutation versions/history and authorization. Remaining Phase 3–9 gates stay open. |

## UI-015 — Phase 2 global design system and shell — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for Phase 2 token/font/theme and shared shell. Extracted runes navigation/toolbar, local icons and notice/read primitives; 232/64/56 geometry, independent scrolling, 24px titles, all 43 IDs/alias, validated per-user preferences, native mobile/finder dialogs, actual workspace/session/environment context and truthful manual snapshot/outbox counts. Full directive remains `IN_PROGRESS`. |
| Verification | `PASSED` for declared compiler/frontend/unit/build/fixture-browser/visual scope: 24 runes components, zero diagnostics, 61 unit cases, 129 Chromium cases, zero skips/flakes. Automated covered WCAG 2.0/2.1/2.2 AA-tag checks; eight desktop dark/light captures and mobile/finder reviewed. Initial accessible-name/hidden-content and mobile-overlap failures retained and corrected. |
| Qualification | `UNQUALIFIED` for installed identity/RLS/stores, complete route features, comprehensive accessibility/performance/streams and production. |
| Blocker | `NONE` for next authorized source batch. Live qualification was not commissioned. |
| Evidence | [Verification](docs/AETHER_ATLAS_VERIFICATION_REPORT.md#phase-2-verification), [plan](docs/plans/AETHER-ATLAS-PHASE2-SHELL.md), [source identities/checks/captures/summary](artifacts/verification/svelte-shell-20261202/summary.json). No backend/dependency/schema/storage/credential/service change by this batch. Concurrent database/collector work preserved. |
| Next action | Phase 3 Command Center and Operations Wallboard: consume actual nested command-center `groups`/`estate`, retain exact totals/limits/scope, separate health/coverage/collector/ingestion dimensions, preserve aggregate unavailability and implement verified refresh/fullscreen. Then remaining phases/routes. |

## UI-015 — Phase 1 Svelte 5 runes migration — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for Phase 1 source migration in six verified batches of three: all 18 compatibility components migrated, existing runes topology retained, 19/19 active components now use runes. Normal check/build enforces the compiler/syntax gate. Asset relationships and incident coordination now follow the actual Go shapes, bounded cursors and explicit malformed/foreign/stale errors; superseded detail reads and late drawer mutation replies are discarded. Full 43-route feature/installed acceptance remains `IN_PROGRESS`. |
| Verification | `PASSED` for the declared frontend/compiler/unit/build/fixture-browser scope: 19 runes components, zero compatibility syntax/compiler warnings/Svelte diagnostics, 8 unit-test files, production build and all 114 Chromium cases with zero skips/flakes. Eight final asset/incident captures reviewed at all four required desktop sizes. Scoped Go: 17 memory/HTTP contracts and platform vet pass; 1 live-pgx skip. The eight detector proxy/clone regression failures are retained and corrected, with final full reruns passing. |
| Qualification | `UNQUALIFIED` for installed identity/RLS, real PostgreSQL/VictoriaMetrics/VictoriaLogs operation, comprehensive 43-route/accessibility/performance/stream acceptance and production. |
| Blocker | `NONE` for the next authorized Phase 2 source batch. `NOC_TEST_ADMIN_URL` is absent for the skipped live-pgx test. Full installed qualification was not commissioned. |
| Evidence | [Current verification](docs/AETHER_ATLAS_VERIFICATION_REPORT.md#phase-1-verification), [roadmap](docs/AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md), [summary/source identities](artifacts/verification/svelte-runes-20261202/summary.json), `frontend/scripts/check-svelte-runes.mjs`, `frontend/src-svelte/operational-details.ts`, final browser JSON and compiler inventory in the same evidence directory. The complete retained `audit ui ux` directive has 34,787 characters and a recorded SHA-256. No backend/dependency/schema/storage/service change by this frontend increment; concurrent work is preserved. |
| Next action | Execute Phase 2 shared token/shell consolidation: centralize active palette/type/spacing and fix sidebar containment/collapse, the 24px title scale and truthful status semantics; verify navigation/focus/mobile/four desktop sizes. The newer directive authorizes continued phases and supersedes the older queued audit-only stop. Keep the full goal active. |

## DB-AUDIT-001 — Phase2 runtime-domain repair — 2 December2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IN_PROGRESS` for the full six-phase mandate. DB-AUD-001/013/014 source repair `IMPLEMENTED`: additive044 enables/forces RLS on13 existing domains, supplies operation-specific runtime grants, checks17-family-table capabilities at readiness and repairs reproduced Zeek enrolled-key substitution. No historical migration altered. |
| Verification | `PASSED` for the declared increment: actual pre-fix failures retained; final PG17.12 race scope185 test/subtest passes/zero fails/skips,117 drift cases, populated043→044 upgrade/full replay with all96 tables' retained rows unchanged, existing pool/ledger/recovery-guard regressions. Full backend vet exit0; tests3112 passes/0 fails/97 declared skips. All owned clusters removed and final source hashes agree. Full audit verification remains `PARTIAL`. |
| Qualification | `UNQUALIFIED` for exhaustive SQL-backed HTTP/worker/producer integration, enterprise capacity, current044 coordinated restore, production and live rollout. |
| Blocker | `NONE` for the next controlled query slice. DB-AUD-002 SQL pager All/sort remains unbounded; migration deployment needs its separate authorized backup/lock window. |
| Evidence | [Repair/evidence scope](docs/reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md), [ADR053](docs/ARCHITECTURE_DECISIONS.md#adr-053--complete-existing-domain-runtime-grants-and-rls), [plan](docs/plans/DATABASE-AUDIT-RUNTIME-INTEGRATION.md); `artifacts/verification/database-domain-runtime-20261202/` retains failed and passing source-bound runs. Phase1 baseline remains frozen043. |
| Next action | Measure the current SQL pager at increasing retained notice counts, then implement and verify bounded due/lease selection preserving priority/routing/idempotency and ambiguous-outcome semantics. Continue remaining PG/VM/VL/lifecycle/recovery/capacity phases; do not mark the full goal complete. |

## DB-AUDIT-001 — Phase 1 database baseline — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IN_PROGRESS` for the full attached six-phase audit; Phase1 baseline `IMPLEMENTED`. Architecture/ownership/isolation/pool/query/security/recovery findings, all96 tables and all43 migrations are recorded before any application change. |
| Verification | `PASSED` for fresh isolated PG17.12 migration apply/replay with retained baseline kind, catalog census, core SQL RLS and actual pgx pooled isolation;9 test/subtest pass events plus package pass, zero fail/skip.467 source hashes match. Owned cluster removed. Broader verification `PARTIAL`; load/current-schema recovery/VM-VL failure matrix NOT_RUN. |
| Qualification | `UNQUALIFIED` for enterprise capacity, exhaustive isolation, current-schema coordinated recovery and production. |
| Blocker | `NONE` for the next verified repair.13 newer domain tables lack runtime grants and RLS; source existence/memory tests do not establish integration. |
| Evidence | [Audit](docs/reports/DATABASE_AUDIT.md), [full schema/migration inventory](docs/reports/DATABASE_SCHEMA_INVENTORY.md), [ownership](docs/architecture/DATA_OWNERSHIP_MATRIX.md), [performance baseline](docs/reports/DATABASE_PERFORMANCE_BASELINE.md); `artifacts/verification/database-audit-20261202/summary.json` and467 unchanged source identities at revision `ee5e0c2c5fa25078df38faa1cf6651da5f398f91`. |
| Next action | Phase2: reproduce restricted-role13-table failures, then additive RLS plus least-privilege grants and actual SQL/pgx/replay/recovery-compatibility regressions. Preserve all historical migrations and unrelated work. Full six-phase objective remains active. |

## UI-015 — Phase 0 audit and topology graph parity — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded Phase 0 and topology parity increment. The current checkout was re-inspected and documented in the six required Aether Atlas reports. The active topology route now uses the existing authorized `/topology/graph` response through `frontend/src-svelte/TopologyGraph.svelte`, including bounded cursor paging, filters, node/link selection, revision/expiry/provenance and explicit limitations. The previous asset-service relationship table is no longer the primary topology experience. |
| Verification | `PASSED` for frontend source scope: Node 24 `svelte-check` reports zero diagnostics, seven frontend unit suites pass with zero skips, Vite production build passes, and `git diff --check` passes. Existing topology live tests were inspected but not executed because `go` is unavailable on `PATH`. Browser/installed/production acceptance was not run. |
| Qualification | `UNQUALIFIED` for populated operational data, live identity/RLS, PostgreSQL/VictoriaMetrics/VictoriaLogs, browser visual review, stream reconnect and production. |
| Blocker | `NONE` for this source increment. Go verification is an environment prerequisite, not a code blocker. Remaining route parity and qualification work stays active. |
| Evidence | [master audit](docs/AETHER_ATLAS_MASTER_ENGINEERING_AUDIT.md), [design system](docs/AETHER_ATLAS_DESIGN_SYSTEM.md), [page specifications](docs/AETHER_ATLAS_PAGE_SPECIFICATIONS.md), [API matrix](docs/AETHER_ATLAS_API_CAPABILITY_MATRIX.md), [roadmap](docs/AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md), [verification report](docs/AETHER_ATLAS_VERIFICATION_REPORT.md), `frontend/src-svelte/TopologyGraph.svelte`, `frontend/tests/svelte-console.test.mjs`, `backend/internal/platform/topology_graph.go`, `api/openapi.json`. |
| Next action | Continue the authorized roadmap in bounded batches: finish source-backed route/action parity and the shared design-system/shell consolidation, then run installed representative-data and browser acceptance with the documented toolchains. Preserve the rollback archive and all current backend/storage boundaries. |

## LOCAL-OPS-004 — missing-input diagnosis — 2 December 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for diagnosis only; restoration is unfinished. The installed profile has one empty test-file monitor, disabled journald and none of the retired 29 real file monitors. No runtime/permission/service/checkpoint change. |
| Verification | `PASSED` for actual installed service/native btool/probe/UF-metric inspection, retained input comparison and bounded authenticated API/TLS checks. API ready, source enabled and search backend available; source-only last-hour search returns zero events. A restart occurred after the historical copy; missing inputs remain. No injected event or original read. |
| Qualification | `UNQUALIFIED` for restored delivery, capture parity/continuity and production. |
| Blocker | Real input migration remains incomplete. Verify intended `splunkfwd` file/journal access and initial capture/backfill boundary; private application files still require the documented bounded handoff. |
| Evidence | [Installed diagnosis](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#missing-input-diagnosis--2-december-2026), [current runbook](deployment/splunk-forwarder/README.md), `artifacts/verification/installed-splunk-config-20261121/diagnosis-20261202/read-only-observation.json`. Source revision `ee5e0c2c5fa25078df38faa1cf6651da5f398f91`; unrelated changes preserved. |
| Next action | Migrate the authorized explicit real inputs into system-local with access and capture-boundary checks, activate and prove exact search/original delivery. Do not restore the deleted runtime or reset retained state. The broader database audit remains unfinished. |

## LOCAL-OPS-004 — requested system-local placement — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` — copied `inputs.conf`, `outputs.conf`, `ca.pem` and `client-combined.pem` into the explicitly requested `/opt/splunkforwarder/etc/system/local`; merged only the Atlas CA setting into the existing instance `server.conf` and updated the output client path. Earlier app-local source files are unchanged and remain lower precedence. No service restart. |
| Verification | `PASSED` for file/configuration scope: five-file read-back/hash/owner/mode checks; actual service-account native btool check and effective input/output/server reads; effective CA/client paths match system-local. All unrelated server settings are preserved. Files are `splunkfwd:splunkfwd` 0600. Service remained active at PID 646887 before/after this operation; no delivery test. Scoped merge-preservation checks and Python compilation pass. |
| Qualification | `UNQUALIFIED` for activated delivery, collection parity/continuity and production. Journal remains disabled; only the existing commissioning-file input scope was copied. |
| Blocker | `NONE` for requested placement. Loading the copied configuration and commissioning real collection remain operating next steps. |
| Evidence | [Current runbook](deployment/splunk-forwarder/README.md), [placement report](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#requested-system-local-placement--21-november-2026), `artifacts/verification/installed-splunk-config-20261121/system-local/summary.json`. Root-private pre-change backup/diagnostics: `/var/backups/aether-atlas/splunk-system-local-20261121T021221Z`. Source app was already service-owned and service PID differed from the older snapshot at preflight; neither change was initiated by this placement operation. No credential is included in scripts or evidence. |
| Next action | Restart the installed service at the operator's chosen time to load the system-local files, verify exact labelled delivery/original, then commission journal scope and separately decide private API/custody handoff. Future edits must target system-local, not the lower-precedence app. |

## LOCAL-OPS-004 — old-runtime removal and installed app copy — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the user's requested stop/delete and configuration copy: disabled/stopped the old user service, removed its unit and extracted package, and copied the five app configuration/TLS files into `/opt/splunkforwarder/etc/apps/atlas_forwarder`. Retained verified private `etc`/`var` recovery state. The installed service was not restarted; no activation/delivery claim. |
| Verification | `PASSED` for removal/copy scope: old unit `not-found`/inactive/PID 0, no old processes, package absent; 421 recovery files/19,355,550 bytes match post-stop manifests. Atlas profile/TLS/bundle hashes preserved; API/UI HTTP 200 after removal. All five installed hashes match the prepared bundle; actual native btool parses the full host configuration as `splunkfwd`, with expected raw/TLS/CA settings and 19 disabled vendor input stanzas. Directories `root:splunkfwd` 0750, files 0640; original system-local server config and installed PID 499918 preserved. |
| Qualification | `UNQUALIFIED` for installed delivery, collection parity/continuity and production. Journal remains disabled and only the commissioning file input is enabled. Restart, exact test/original verification, journal permission/scope and private API/custody handoff remain separate from the completed file-copy request. |
| Blocker | `NONE` for the requested removal and copy. The first copy attempt stopped at sudo authentication before any `/opt` changes; authenticated retry succeeded. No credential was put in scripts, arguments or evidence files. |
| Evidence | [Current host runbook](deployment/splunk-forwarder/README.md), [removal/copy report](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#old-runtime-removal-and-host-app-copy--21-november-2026), `artifacts/verification/installed-splunk-config-20261121/removal/` and `installation/summary.json`. Private recovery archive: `.local/splunk-forwarder/retired-project-forwarder-20261121T014537Z`. Raw effective config diagnostics remain private. The CLI wrapper's ownership warning was resolved for validation by using native btool, without relaxing permissions. |
| Next action | An operator may restart the installed service to load the app, then verify an exact labelled event/original before commissioning journal scope. Do not restart/recreate the removed user runtime; no automatic restore or private-log permission relaxation. |

## DET-013 — natural readiness and behavioral input requirements — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` — the existing Svelte behavioral method description now states authentication/IAM category, both required identity fields and the per-user prior-observation minimum. Existing helper/browser cases verify the wording. No detector algorithm, API, schema, dependency or migration change. |
| Verification | `PASSED` for this bounded increment: typecheck, 48 frontend tests, production build and 34 selected production-Chromium cases, zero failures/skips; actual UI copy/configuration preservation and natural metadata/linkage reads. At 01:45:21 UTC / 03:45:21 Africa/Tripoli volume samples reached 20/19/14 and engine detecting. At 01:52:05 UTC / 03:52:05 local: ready volume 21/20, learning 15/1/1, two overview anomalies. The first inspected persisted volume anomaly has a matching firing alert with origin/anomaly/occurrence/condition linkage. |
| Qualification | `UNQUALIFIED` for operational accuracy, behavioral/per-host completeness, full-image release, sustained capacity/recovery/fleet/production. One linked statistical alert is not evidence of compromise or notification delivery. The existing external Go 1.26.0 versus staged/tested Go 1.26.10 non-equivalence remains open. Four unrelated Change-workflow files changed after the verification snapshot; core detector/test/backend inputs remained stable. No current-tree release claim. |
| Blocker | `NONE` for the completed bounded observation/copy increment. Behavioral has no baseline: at 01:35:29 UTC, complete searches found 0 eligible auth/IAM events in the recent hour and 12 in 24h, below the unchanged 20 prior observations per user. The inspected anomaly lacks hostname metadata, limiting attribution. |
| Evidence | [Operating record](docs/log-intelligence/ANOMALY_DETECTION.md#17-natural-readiness-and-behavioral-input-requirements--21-november-2026), [source/results manifest](artifacts/verification/log-behavioral-readiness-20261121/summary.json). Detector records match the initial hash; actual UI read preserved 34 authored rule definitions/states (33 catalogue plus one concurrent workspace record). No manual evaluation, injected log, original read, configuration/site/threshold/key/profile change, acknowledgement, incident creation, outbound message, service operation or deployment. Normal auth/search audit/history persists. |
| Next action | Commission genuine authentication/IAM source coverage with both identity fields, observe retained per-user readiness and independently adjudicate representative deviations. Preserve current settings and retained evidence; supported-toolchain whole-image release and worker diagnostics stay separately scoped. |

## UI-015 — queued enterprise transformation after migration — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `NOT_STARTED` for the enterprise transformation. The user's master requirements, all 43 target modules, design tokens, required reports and mandatory phase gates are retained in the [queued brief](docs/plans/AETHER-ENTERPRISE-TRANSFORMATION.md). This does not mark the existing migration complete or execute Phase 1. |
| Verification | `NOT_APPLICABLE` to product implementation for this requirements-only recording. Current manifest/scripts and compatibility-syntax observations were inspected; local references, module numbering, policy/gate consistency and diff are checked. No new application test or phase acceptance is claimed. |
| Qualification | `NOT_APPLICABLE` for the retained brief; future product/installed qualification remains open. |
| Blocker | Existing UI-015 migration and route/action parity are unfinished. Transformation starts only after migration is finished and verified. |
| Evidence | [Master requirements and execution protocol](docs/plans/AETHER-ENTERPRISE-TRANSFORMATION.md), current `frontend/package.json`, `frontend/tsconfig.json`, Vite configuration and representative compatibility-syntax reads. No `.svelte`, `.ts`, `.css`, dependency, backend or runtime edit by this recording. |
| Next action | Finish existing migration acceptance; then execute enterprise Phase 1 only and create the required reports. STOP after the audit and await the user's explicit “Proceed to Phase 2”. Chart/graph additions require the specified separate proposal/approval before installation. |

## LOCAL-OPS-004 — host-installed UF configuration — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the requested configuration preparation: public app templates and `scripts/prepare-installed-splunk-forwarder.py` stage an additive app for the existing `/opt/splunkforwarder` installation, using the retained pinned Atlas client identity and CA. The helper performs no package installation, source/selection mutation, service operation, permission grant or checkpoint/queue change. This is not an executed collector cutover. |
| Verification | `PASSED` for staged configuration: ten preparation/security/idempotency checks, Python compilation, current pinned client/key/trust/lifetime validation and native installed btool check/effective outputs/server/inputs in an isolated public-default configuration tree. All 19 installed vendor file/script/batch/fschange inputs are explicitly disabled. Full effective host system-local precedence and installed delivery are `NOT_RUN`; administrator checks remain in the runbook. Earlier invalid/incomplete btool invocations were not treated as passing evidence. |
| Qualification | `UNQUALIFIED` for installed delivery, capture continuity, API/custody file parity, fleet and production. The staged app collects only a labelled probe until reviewed journal/file enablement. |
| Blocker | `NONE` for configuration preparation. Host installation/cutover requires the documented administrator actions and a decision to interrupt the old collector. `splunkfwd` cannot read the private project API/custody files; a separate bounded handoff is required for that parity and was not implemented by this configuration request. |
| Evidence | [Host installation/configuration runbook](deployment/splunk-forwarder/README.md), [continuation report](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#host-installed-forwarder-configuration--21-november-2026), `artifacts/verification/installed-splunk-config-20261121/`. Host read: installed UF 10.6.2.5, system service active as `splunkfwd`; legacy user service also active. Private generated bundle is git-ignored; no server/CA private key is exported. No database/schema, application runtime, service or production change. |
| Next action | Review and install the staged app, check effective host btool precedence, stop the old service during a reviewed cutover and verify an exact labelled event/original. Then commission journal access/scope; decide the private application/custody handoff before claiming collection parity. The old status/commissioning/custody helpers still target the project-local instance. |

## DET-013 — approved runtime and baseline-progress follow-up — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` — preflight after the user's explicit restart approval found a concurrent API reload already running the bounded-reader helper and both 50,000-event anomaly call sites. No second restart, shared binary replacement or process signal was sent by this turn. Current collector/store profile, detector settings and concurrent source additions were preserved. |
| Verification | `PASSED` for actual local readiness/intake/browser and persisted sample progress: three volume baselines 11/10/7→13/12/8 samples, revision 2→116, with intermediate repeated counts remaining stable across cycles. API ready, storage available; later UF inspector passes with its owned established socket, actual acceptance about 1 s old and indexed projection about 4.5 s old. Actual browser verifies six detector cards/state pairs,2 enabled and 3 baselines, no mutation. Detector hashes and 33 rule records preserved. Initial UF-startup connection failure retained. |
| Qualification | `UNQUALIFIED` for full-image release, operational detection accuracy, behavioral coverage, sustained capacity/recovery/fleet/production. The external running image reports Go 1.26.0 and differs from the staged/tested Go 1.26.10 executable and strict function fingerprints; prior 149-test/30-race results are not reassigned to that entire external image. Loaded symbols/call sites and actual persistence establish only this bounded running behavior. |
| Blocker | `NONE` for the requested bounded local progress verification. Learning remains expected below the unchanged 20-sample requirement; zero anomalies observed. Three baselines belong to volume; behavioral has no baseline in this read and one volume group lacks hostname metadata. |
| Evidence | [Current operating record](docs/log-intelligence/ANOMALY_DETECTION.md#16-approved-runtime-follow-up--21-november-2026), [actual runtime summary](artifacts/verification/log-anomaly-learning-20261121/reload/summary.json), metadata/browser/captures/loaded-path checks in that directory. At 03:14:06 Africa/Tripoli on 21 November samples were 13/12/8. No manual evaluation, live log injection, original read, configuration/site/threshold/key/profile write or service operation by this turn; normal authentication/search audit/history persists. |
| Next action | Observe permitted groups until 20 complete retained samples, qualify user/host/source fields for behavioral/per-host coverage and separately qualify a supported-toolchain whole-image release. Preserve current settings and retained evidence; no automatic broad activation. |

## DET-013 — oversized cold-start learning-window repair — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` in source and a staged API binary. Bounded reads reject exact totals over the existing caller event cap after validating evidence; rules retain 100,000 and anomaly reads use their existing 50,000 cap. The existing cold-start fallback can run before the full-day paging deadline, persist non-ready samples and reuse retained history. Unknown counts, actual event/byte/page limits, cancellation, scope/cutoff/version/atomic commit fences and sample/threshold requirements remain intact. |
| Verification | `PASSED` for declared scope:5 new top-level regressions/20 pass events;30 scoped platform tests/56 events normally and with race detection;118 full logintel tests/331 events; scoped vet/API build. Platform selections each have 1 explicit disposable-lifecycle skip, separately executed successfully on owned PostgreSQL 17/VictoriaLogs/HTTPS with 1 pass/zero skips. Two other external VictoriaLogs opt-in tests remain skipped. Old source reproduced 2 failing top-level regressions after correction of an initial fixture-clock compile error. |
| Qualification | `UNQUALIFIED` for updated installed behavior, operational accuracy, sustained capacity and production. Actual read-only day 339,177 events/four 200-row pages 2.591 s and full hour 16,101/3.559 s support the diagnosis; no current worker per-attempt trace exists. New high-cardinality/deadline regressions are fault fixtures, not a busy actual-store benchmark. |
| Blocker | Shared-stack reload/maintenance approval for operating acceptance; `NONE` for source repair. Running PID 209590/executable remains unchanged and the candidate is not running. No shared service was restarted or signalled. |
| Evidence | [Current record](docs/log-intelligence/ANOMALY_DETECTION.md#15-oversized-cold-start-window-repair--21-november-2026), [plan](docs/plans/LOG-RULE-CONTROLS-ATTACK.md#21-november-enabled-detector-learning-investigation), [source/results/staged binary identities](artifacts/verification/log-anomaly-learning-20261121/summary.json). Core read changed from 1 to 2 enabled configurations because a concurrent behavioral revision 1→2 activation was observed; it was preserved, not initiated or reversed. At 02:42 local the backend still reported learning/zero baselines/anomalies. No detector/rule mutation, manual evaluation, injected log, original read, dependency/schema/migration or production action. Normal authentication/search audit/history side effects occurred. |
| Next action | Coordinate an explicitly approved shared development-stack reload using the existing private profile and preserved current settings, then observe baseline samples/results read-only. Per-detector failure/progress telemetry and source host/user field qualification remain separate follow-ups; do not weaken definitions or reset retained evidence. |

## DET-013 / UI-015 — active Svelte anomaly detector controls — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the bounded active detector route: real configuration/engine reads, explicit Enable/Disable with unchecked revision/settings review, exact CSRF/If-Match, authored-setting preservation, matching stored confirmation and no automatic write retries. Unknown fields block updates; permissions, partial/error states, keyboard review and stale-scope read/write replies are handled. Existing rules/explorer/P0 routes and archive are preserved. |
| Verification | `PASSED` for the declared scope: TypeScript, 29 frontend tests (8 new detector helper/component), production build, 34 production-Chromium cases (14 detector/11 explorer/8 rules/1 shell), 4 focused existing platform contract tests, zero failures/skips. Actual authenticated local read verifies six configurations and six Enable/Disable pairs, unchanged detector records and all 33 rule records. |
| Qualification | `UNQUALIFIED` for operational accuracy, baseline progress, full migration, installed state writes, capacity/recovery/fleet/production. Browser state writes use intercepted fixtures; Go tests use the existing component fixture. |
| Blocker | `NONE` for the control increment. At 01:58:21 Africa/Tripoli on 21 November the local engine reported one already-enabled configuration, learning, zero baselines/anomalies and available storage. This point read does not prove worker progress or successful detection. |
| Evidence | [Operating/current-console record](docs/log-intelligence/ANOMALY_DETECTION.md#14-active-svelte-detector-controls--21-november-2026), [plan](docs/plans/LOG-RULE-CONTROLS-ATTACK.md#21-november-detector-control-continuation), [source/results/captures](artifacts/verification/svelte-log-detectors-20261121/summary.json). Retained failed preview-accessibility and empty embedded-ID validation attempts are corrected. Node 26.13.0/Go 1.26.10/local Chrome used; README Node 24/other engines/full repository/new actual-store mutations not run. No backend/schema/dependency/migration, live activation, manual evaluation, log injection, service restart or production operation. Normal development authentication creates a session. |
| Next action | Inspect the existing enabled detector's approved source scope and read-only worker/baseline evidence to explain learning before claiming operational detection success. Configuration editing/manual evaluation/retrain/feedback/investigation and other migration parity remain open candidates. |

## LOCAL-OPS-004 — replace local Sentinel with Splunk Universal Forwarder — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` — user-selected Splunk UF 10.6.2.5 runs in an independent enabled unprivileged user service. Atlas remains the pinned raw-mTLS destination/search platform. Explicit `tls-raw` newline mode preserves existing RFC5425. `make dev` no longer builds/starts Sentinel or reads its locks; native process/listener are absent and its old source is disabled through the versioned audited API. Packaged journald and 25 prior readable host files plus API/probe files replace active local log collection. |
| Verification | `PASSED` for the bounded local cutover: 25 Node cases, three Python recovery/security cases, full logintel 118 top-level tests/331 passing events with two explicit live-store skips, three focused platform tests/eight passing events, raw framing and deployment-binding race checks, scoped Go vet, native btool/syntax, frontend typecheck/20 tests/build, real Chromium source/search/original and actual service stop/start/TLS denials. Exact file and native-journal MESSAGE originals/hashes verified, including a different identifier after full journal scope was enabled. |
| Qualification | `UNQUALIFIED` for fleet, capacity, gap-free capture, recovery or production. Raw TLS has no per-event durable application/indexer ACK or stable source offsets. Native raw output carries MESSAGE, not full journal/S2S provenance. Intermediate script fragments, possible losses/replays and initial file-history overlap are retained and documented, not erased or described as recovered. |
| Blocker | `NONE` for this local replacement. The old 10,000-event encrypted native backlog remains independently blocked on reviewed quarantined-receipt recovery; this task neither replays nor deletes it. |
| Evidence | [Installed report](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md), [operating contract](docs/log-intelligence/SPLUNK-FORWARDER.md), [ADR-051](docs/ARCHITECTURE_DECISIONS.md#adr-051--splunk-universal-forwarder-with-the-atlas-raw-tls-receiver), and `artifacts/verification/splunk-forwarder-cutover-20261121/`. All 10,009 enumerated retained queue/identity/key files, including 10,000 pending events, match SHA-256 census. Actual stopped-UF test leaves API ready/UI HTTP200; native9443 and Splunk management8089/Web8000 are closed. No schema migration, root installation, production deployment or security relaxation. Concurrent Svelte/rule work preserved. |
| Next action | Operate the documented user service and arrange TLS renewal before the 30-day leaf expiry; separately scope native receipt recovery. There is no automatic Sentinel fallback. Full UI parity, capacity and fleet qualification remain separate tasks. |

### LOCAL-OPS-004 operational status continuation — 21 November 2026

- Implementation: `IMPLEMENTED` — `make forwarder-status` inspects selected private identity, actual UF process and owned established Atlas socket, native journal checkpoint, server TLS/certificate dates, API/source/storage and separate acceptance/search observations. Shared canonical listener construction avoids policy duplication. Quiet/stale/unobserved clocks do not become delivery or outage claims.
- Verification: `PASSED` — all19 scoped Python checks, compilation, real Make/Python commands and live TLS/API/storage/source reads pass. The read-only inspector surfaced the observed active-UF/offline-receiver startup window and passed after readiness. No process restarts, key/permission/checkpoint/source/security changes, injected logs or original reads by this continuation; normal auth/search audit/history persists.
- Qualification: `UNQUALIFIED` for lossless/fleet/capacity/recovery/production. Blocker: `NONE` for this tool; both API/UF received SIGKILL at01:45:24 local, but the sender remains unknown and no OOM attribution is established. Existing user-owned launcher replacements were observed, not initiated here.
- Evidence: [operational follow-up](docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#operational-status-continuation--21-november-2026), `artifacts/verification/splunk-forwarder-cutover-20261121/status-followup/`. Actual leaves expire20 December2026 23:04:36 UTC; CA18 February2027 23:04:36 UTC.
- Next action: use the status command and arrange reviewed TLS renewal; collect sender evidence if SIGKILL recurs. Native receipt recovery remains separate and no automatic Sentinel fallback is introduced.

## UI-LOG-011 / UI-015 — bounded active Svelte explorer continuation — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for the active explorer increment: query/time/order/case/page controls, applied-query and cursor/cutoff fences, honest counts, message expansion, quoted pivots, paused relative refresh, authority-scoped masked detail and separate ephemeral audited originals with identity/digest checks. Existing rule controls, archive and neighboring P 0 routes are preserved. |
| Verification | `PASSED` for the declared scope: TypeScript,20 frontend tests, production build and 20 production-build Chromium cases (11 explorer/8 rules/1 shell covering five neighboring routes), zero failures/skips. Actual authenticated local search returned 100 rows from 303,377 exact matches and exercised Next/Previous with unchanged applied parameters/cutoff;33 operating rule records unchanged. |
| Qualification | `UNQUALIFIED` for full migration, operational detection accuracy, representative installed operator/accessibility acceptance, fleet and production. Original access/digest/denial cases use browser fixtures; local checks read no protected originals. |
| Blocker | `NONE` for the bounded increment. Node 26.13.0 used; README Node 24 and Firefox/WebKit not run. Histogram/export/save/streaming/incident-evidence parity remains open. |
| Evidence | [Plan](docs/plans/SVELTE-LOG-EXPLORER-PARITY.md), [current report](docs/reports/LOG-EXPLORER-REFINEMENT.md#active-svelte-explorer-continuation--21-november-2026), [source/results/retained attempts](artifacts/verification/svelte-log-explorer-20261121/summary.json). Select-locator and obsolete shell-assertion failures retained. Final review restored a dropped neighboring P 0 branch before fresh check/unit/build/browser verification. Search GETs create normal audit/history; no live rule activation, log injection, originals read, schema/dependency/migration/restart or production operation by this increment. |
| Next action | Scope the remaining archived explorer contracts and representative installed operator acceptance before implementing further parity; reviewed independent rule activation remains a separate operating workflow. |

## UI-015 — Svelte console migration and dashboard audit foundation — 21 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` — the production Vite entrypoint, authentication bootstrap, workspace scope, grouped navigation, command center, queue-first records, P0/P1/P2 source-backed workspaces, versioned response controls, log explorer/rules/detectors, handover/maintenance, paging/on-call and all remaining dashboard/governance destinations are served from `frontend/src-svelte/`. The maturity workspace maps the formerly generic destinations to their existing scoped API reads with route-specific evidence, search and empty/error/unknown states. The React console and harness remain only as the non-served rollback archive `frontend/archive/react-console-legacy.tar.gz`. |
| Verification | `PASSED` for the frontend migration scope: TypeScript check, 49 frontend tests, production build and all 82 production-preview Chromium cases pass with zero failures/skips. The new browser case walks all 15 formerly generic destinations through the rebuilt Svelte bundle and verifies scoped empty results. |
| Qualification | `UNQUALIFIED` — fixture/browser smoke only; no installed workspace, live collector, production identity, persistence, load or operator acceptance. |
| Blocker | `NONE` for migration implementation and browser verification. Installed identity, persistence, collector, load, accessibility across all engines and production qualification remain outside this frontend evidence. |
| Evidence | [ADR-050](docs/ARCHITECTURE_DECISIONS.md#adr-050--svelte-console-migration-and-route-parity-boundary), [migration plan](docs/plans/SVELTE-CONSOLE-MIGRATION.md), `frontend/src-svelte/`, `frontend/archive/react-console-legacy.tar.gz`, `frontend/tests/svelte-console.test.mjs`, `frontend/e2e/svelte-console.spec.ts`, package-lock and the 21 November 2026 check/test/build/browser outputs. |
| Next action | Qualify the rebuilt Svelte bundle against installed identity, persistence and representative operator data before removing the rollback archive or making production-readiness claims. |

### UI-015 paging/on-call continuation — 21 November 2026

- Implementation: `IMPLEMENTED` for the bounded three-route continuation — paging outbox and delivery/event evidence, server-clock primary/secondary coverage with weekly/monthly UTC horizons, ordinary shift/route proposals and independent approval/cancellation. Exclusive authority-keyed Svelte branches replace CSS-hidden duplicate views. Scope races, unknown/failed data, conflicts, lost-response retry identity, revoked/inactive writes, keyboard navigation and narrow layouts are explicit. Full migration remains `IN_PROGRESS`.
- Verification: `PASSED` for 38 frontend tests, TypeScript module check/build, all 53 production-preview Chromium cases (19 new paging/duty cases), nine existing backend top-level tests/13 pass events, zero skips, and diff checks. Current coverage view has no serious/critical axe violations; desktop/mobile fixture screenshots were visually inspected. Go module toolchain 1.26.0; Node 26.13.0; Chrome 157.0.8103.78.
- Qualification: `UNQUALIFIED` — browser APIs and handler stores are fixtures; no real notification, gateway, source, membership or duty-policy configuration was changed. Not installed PostgreSQL/concurrency, live delivery or production acceptance.
- Blocker: `NONE` for this slice. Recurrence/replacement gap review, notification acknowledgement/reconciliation and the remaining audit routes are explicit parity work, not completed capabilities.
- Evidence: [report and exact commands](docs/reports/SVELTE-PAGING-ONCALL-20261121.md), [continuation plan](docs/plans/SVELTE-CONSOLE-MIGRATION.md#pagingon-call-continuation--21-november-2026), `frontend/src-svelte/DutyWorkspace.svelte`, `PagingEvidence.svelte`, `duty.ts`, unit/browser cases and `artifacts/verification/svelte-duty-20261121/`.
- Next action: shift handover and maintenance against their real context/snapshot, audience, suppression-expiry and versioned-action contracts; preserve all current backend behavior and the prior-console archive until parity is verified.

### UI-015 handover/maintenance continuation — 21 November 2026

- Implementation: `IMPLEMENTED` for the bounded two-route continuation — handover preparation/history/frozen packet categories/incoming acceptance, and maintenance asset lookup/proposal/calendar/exact target-expiry review/independent approval/cancellation. Current bounded context is separate from capture-time evidence. Writes preserve CSRF, current versions, stable retry identity and stored-read confirmation; a changed packet cannot produce success. Full migration remains `IN_PROGRESS`.
- Verification: `PASSED` for TypeScript module check, all 48 frontend tests, production build, all 81 current Chromium cases (28 new change-workflow cases), seven existing Go handler regressions and diff checks; zero skips. Covered desktop/mobile main workspaces have no serious/critical axe violations and screenshots were inspected. Node 26.13.0 and Chrome 157.0.8103.78.
- Qualification: `UNQUALIFIED` — browser APIs and handler stores are fixtures. No live handover/maintenance write, source/worker/schema/dependency change, restart or production deployment. Installed PostgreSQL/identity/concurrency, suppression/paging and operator acceptance remain open.
- Blocker: `NONE` for this slice. The current packet omits collection-failure and complete change-ledger capture; live collection context stays separate. Before/after health comparison, complete maintenance audit evidence and other audit routes remain open work.
- Evidence: [bounded report and exact commands](docs/reports/SVELTE-HANDOVER-MAINTENANCE-20261121.md), [plan](docs/plans/SVELTE-CONSOLE-MIGRATION.md#handovermaintenance-continuation--21-november-2026), `frontend/src-svelte/ChangeWorkspace.svelte`, `changes.ts`, `HandoverPacket.svelte`, `MaintenanceAssetPicker.svelte`, unit/browser cases and `artifacts/verification/svelte-changes-20261121/`.
- Next action: review and correct Command Center/wallboard response-projection and completeness contracts before further operational acceptance; then continue the remaining authorized audit routes.

## LOCAL-OPS-003 — remove fixed log-backend memory caps — 20 November 2026

- Implementation: `IMPLEMENTED` — local VictoriaLogs now uses `-memory.allowedBytes=0` instead of the fixed 768 MiB setting. The optional Compose profile defaults both `NOC_LOGS_BACKEND_MEMORY` and `NOC_LOGS_BACKEND_CONTAINER_MEMORY` to zero: automatic backend sizing and no container memory cap. Explicit administrator overrides remain supported. The installed binary's automatic percentage/internal query guard remains; this is not a claim of unlimited upstream queries. Other services, query/response/pagination bounds, original quotas, security and data are unchanged.
- Verification: `PASSED` for the declared configuration/local scope — all 21 focused local-log/launcher/Sentinel tests passed with zero skips; Compose rendering confirmed no default container cap and retained explicit 2 GiB/3 GiB overrides. The authorized graceful development restart loaded `-memory.allowedBytes=0`; API readiness and frontend HTTP200 passed. Actual Chromium157 search displayed100 rows from298,775 matches with zero page errors. The index reports an automatic cache allowance of8,606,932,992 bytes; observed resident memory at that check was33,632,256 bytes.
- Qualification: `UNQUALIFIED` for production/Compose deployment, capacity or recovery. No production or Compose deployment was performed.
- Blocker: `NONE` for the fixed-cap removal. The pre-existing `protected_original_missing` intake/recovery blocker remains independent.
- Evidence: [deployment policy](docs/log-intelligence/DEPLOYMENT.md), [memory-policy follow-up](docs/reports/LOCAL-COLLECTOR-DASHBOARD-20261120.md#fixed-memory-cap-removal--20-november-follow-up), and `artifacts/verification/local-log-memory-20261120/`.
- Next action: fixed-cap removal is complete; the existing quarantined-receipt intake recovery remains the next separate operation.

Duplicate-start follow-up: the user's later `make dev` found the same already-running development stack started by LOCAL-OPS-003. Read-only host verification identified launcher4006033 owning API4006639 and Sentinel4015818; local-auth/development mode, API `ready` and console HTTP200 were confirmed. No lock removal, process signal or product change was needed. Use the existing console; an intentional terminal handoff must stop the launcher and await its children exiting before starting `make dev` again. These PIDs identify this observation only.

## UI-LOG-012 — repository-aligned investigation handoffs — 20 November 2026

| Field | Current outcome |
| --- | --- |
| Implementation | `IMPLEMENTED` for all four accepted prompt corrections and the bounded host → scoped logs → original → incident-evidence workflow. The existing enterprise plan now supplies a repository-specific brief/ten-module source crosswalk, preserves the actual stack/AI-free policy and links existing measurable enterprise release criteria. In-memory authority-scoped state preserves exact query bounds, filters, cursor trail, selection and drawer references across navigation; original bytes are re-authorized. Existing APIs are reused; incident timeline bounds, unchanged-query retries and clipped runtime/hostname controls are corrected. |
| Verification | `PARTIAL` overall: the new workflow scope passes nine unit cases, seven production-build Chromium cases across the four requested desktop sizes, the full 339-case frontend suite, TypeScript/build/21 font-asset checks and 11 backend top-level tests (39 pass events) normally and with race detection, zero skips; scoped vet passes. The broader browser run remains 32 passed/two failed: current shared-font 13px-versus-14px assertion and enlarged-text navigation interception. Those failures remain recorded in UI-014/DASH-UI-001; no checks were weakened or skipped. |
| Qualification | `UNQUALIFIED` — browser responses and application/search stores are fixtures; the backend uses real handlers and an encrypted temporary journal. No representative installed-source workflow, PostgreSQL/VictoriaLogs persistence, sustained capacity, native fleet, restart/host-loss or coordinated recovery acceptance ran. |
| Blocker | No implementation dependency remains for this slice. Broader UI acceptance has the two exact shared-style cases above; enterprise qualification requires separately declared installed/load/recovery evidence. |
| Evidence | [Implementation and qualification report](docs/reports/ENTERPRISE-INVESTIGATION-WORKFLOW.md), [accepted brief](docs/plans/ENTERPRISE-OBSERVABILITY-LOG-WORKSPACE.md#accepted-engineering-brief--20-november-follow-up), [retained source/results summary](artifacts/verification/investigation-workflow-20261120/summary.json). Existing unrelated backend, development-runner and visual-refresh edits are preserved. No API/store/schema/migration/dependency/deployment change. |
| Next action | Resolve the recorded UI-014/DASH-UI-001 navigation/font acceptance follow-up, then commission the report's representative installed-source workflow before making installed or enterprise qualification claims. Other dashboard roadmap items are not activated by this milestone. |

## LOCAL-OPS-002 — collector exit isolation and retained-log search — 20 November 2026

- Implementation: `IMPLEMENTED` for the two source fixes: optional Sentinel child failure no longer invokes whole-stack shutdown; native logging/startup failures also stay local. Core child failures retain shutdown/cleanup behavior. Log search selects bounded identity keys before grouping payloads and verifies both result sets without relaxing exact count, scope, cursor, ordering or raw-content controls.
- Verification: `PASSED` for 13 focused launcher/private-file tests (including TERM/KILL of disposable collector children while a sibling HTTP console stays available), the full logintel Go package with opt-in live-store skips, scoped Go vet, syntax and diff checks. Actual authenticated API search initially returned 298,774 matching events; a real local index read verified 101 identity/payload pairs in 0.538s. Chromium157 subsequently displayed 100 rows from 298,775 events through the real UI with zero page errors. The restarted local launcher loaded the source fixes during this session; no restart or signal was sent to live services by this task.
- Qualification: `UNQUALIFIED` for complete collection/recovery or production. Source/process regressions and local browser/read evidence do not certify live collector outage recovery or sustained intake.
- Blocker: current native queue remains at 10,000 events. Eight actual delivery heads have central receipts quarantined as `protected_original_missing`; matching queue originals, approved revision/hash/input scope and mTLS survive, but no authorized receipt-reconciliation action exists. Current approved Sentinel configuration deliberately disables system metrics; neither connector in the snapshot is an active Telegraf metric source.
- Evidence: [plan](docs/plans/LOCAL-COLLECTOR-DASHBOARD-REPAIR.md), [diagnosis and verification](docs/reports/LOCAL-COLLECTOR-DASHBOARD-20261120.md), and `artifacts/verification/local-collector-dashboard-20261120/`. One previously unaccepted retained event was retried through existing mTLS and accepted; bounded eight-head diagnostics remained refused. No queue file, checkpoint, original, key, approval, quarantine or schema was changed by a repair.
- Next action: implement and review hash/provenance-validated recovery of the quarantined receipt heads from the retained native outbox, preserving audit/current authority; separately commission an approved metrics profile before expecting host percentages.

21 November start request (00:46 Africa/Tripoli): Sentinel was already running as PID4183569 under development launcher4178311. Read-only process/executable and authenticated API checks confirmed active state, contact27.4s old, desired/applied revision10 and API ready. No duplicate was launched and no state/lock/configuration changed. Verification: `PASSED` for process/control contact only; collection/recovery remains `UNQUALIFIED`, with `unconfirmed` delivery and10,000 queued events. Next: preserve the single owner and address the separately recorded receipt-recovery blocker.

## Every-dashboard screenshot collection — 20 November 2026

- Implementation: `IMPLEMENTED` — captured the actual local console's 34 primary navigation pages, all nine Log Intelligence sections and operations wallboard. The [searchable gallery](artifacts/dashboard-screenshots-20261120/index.html) contains 44 desktop/full-page pairs (88 PNGs) and four overview sheets. The selected Core network workspace had no saved dashboards.
- Verification: `PASSED` for screenshot coverage and artifact integrity — zero capture failures or JavaScript page errors; PNG signatures/dimensions, SHA-256 hashes, every primary destination and gallery links checked. All overview sheets visually inspected. Capture and verification runners completed successfully; sandbox-blocked Chrome verification required a permitted retry. [Scope, commands and limitations](artifacts/dashboard-screenshots-20261120/README.md).
- Qualification: `NOT_APPLICABLE` — artifact collection, no application implementation or production qualification. Live empty/unknown states and the existing Collectors & integrations `/topology/profiles` HTTP 400 are preserved in the screenshots/manifest.
- Blocker: `NONE`. Next: review the gallery; no application repair or unrelated roadmap work started. No service/configuration/data change; pre-existing concurrent edits preserved.
- Folder follow-up: `IMPLEMENTED` / `PASSED` / qualification `NOT_APPLICABLE`; all 88 desktop/full-page PNGs and four overview sheets copied into the single flat [dashboard-screenshots directory](dashboard-screenshots/), with a [working gallery](dashboard-screenshots/index.html), zero subdirectories and all 92 copied PNG hashes matching their originals. Blocker `NONE`; next action: open the folder.


## Resource read states — failures are not empty or perpetual reading (NOC-12) — 20 November 2026

- Implementation: `IMPLEMENTED` — new `frontend/src/resourceState.ts` models a separately-loaded resource as `loading`, `ready` or `failed`, and `resourceClaim` makes "empty" reachable only from a completed, successful read. `retainFailure` keeps a failure and its original reason when an unrelated read succeeds or a later read goes pending. `PlatformPanel` renders the three states distinctly: a failed platform read now says "Platform state unavailable", states explicitly that this is not an empty fleet, and offers a retry that re-runs the read. The audit trail and quarantine backlog had the same structural defect — a failure left them as empty arrays and the message went only to the shared banner, which a later snapshot reload clears — so both now carry their own state and render an unavailable/retry surface instead of an empty table. The platform, audit and quarantine values are no longer `null`-able; a pending read and a failed read cannot collapse into the same rendering.
- Verification: `PASSED` for component/unit and build scope — frontend suite 322 passed, zero skipped (5 cases in `frontend/tests/resource-state.test.mjs`, one rendering `PlatformPanel` itself), TypeScript check and Vite production build passed, integration suite 450 tests OK (185 skipped). Mutation-checked: reporting a failed read as reading, rendering every state as loading, and letting a later success clear a retained failure each fail a case.
- Qualification: `UNQUALIFIED` — no browser case was executed (Playwright browser downloads are blocked here); the panel is verified by server-rendered markup, not observed in Chromium. Not a delayed-then-recovering live dependency read, and not operator acceptance.
- Blocker: `NONE`.
- Next: NOC-13 or NOC-15 in the same design-system group; the remaining P1s are NOC-08, NOC-14.

## Investigation evidence window — metric handoff and log round trip (NOC-10) — 20 November 2026

- Implementation: `IMPLEMENTED` — completes the NOC-10 slice merged in `0e53269`. `frontend/src/evidenceWindow.ts` now treats metrics as absolute-capable alongside logs, adds `metricWindowFields`/`intentFromFields` so a carried window maps onto the metric control's own `15m`/`1h`/`6h`/`24h`/`custom` fields and reads back from them, and replaces the one unsafe cast with that narrowing helper. Span limits became per tool: logs search up to 31 days and now remember up to 31 days, while flows and metrics stay at 24 hours, so a legitimate 7-day log interval is representable for logs and explicitly **not portable** to flows or metrics. `portableIntent`/`carryNotice` report that boundary in words instead of shortening the interval, and flows and metrics both render the notice. The log tool now remembers the exact evaluated UTC bounds rather than a rounded hour label, so its own applied window round-trips. `MetricExplorer` threads intent to `CollectorMetricExplorer`, and `App.tsx` keeps metrics in the same per-workspace store.
- Verification: `PASSED` for component/unit and build scope — frontend suite 317 passed, zero skipped (11 cases in `frontend/tests/evidence-window.test.mjs`), TypeScript check and Vite production build passed, integration suite 450 tests OK (185 skipped). Mutation-checked: silently applying absolute intent to flows, scope-blind recall, coercing a rejected intent to a default, letting a 7-day log interval be portable, and ignoring the per-tool span limit each fail a case. Two of those gaps were found only by running the mutations and then covered.
- Qualification: `UNQUALIFIED` — no browser case was executed (Playwright browser downloads are blocked here); the change is verified at module and type level only. Not installed workspaces, live metric queries, or operator acceptance.
- Blocker: `NONE`. NOC-10 is now complete for flows, logs and metrics at this scope; a full browser round trip remains unverified.
- Next: NOC-12, distinguish failed resource reads from empty and perpetual-reading states.

## Investigation evidence window — carry bounded time intent (NOC-10) — 20 November 2026

- Implementation: `IMPLEMENTED` for the window-intent core and both tool handoffs. New `frontend/src/evidenceWindow.ts` holds operator intent as either a relative window (`15m`/`1h`/`6h`/`24h`) or an absolute interval, keyed by authorized workspace *and* tool, in memory only — never in the URL, because a shared link must not restore another operator's evidence window. Malformed or over-long intent is rejected rather than coerced to a plausible default, and a rejected value never overwrites a good one. `carryIntent` is the honesty boundary: an absolute interval carried into the relative-only flow tool is reported as `unsupported` with the span and the nearest supported range, and is **not** applied. Flows remember the chosen range and display evaluated UTC bounds; logs seed from a carried window and display `logAppliedBounds` beside the result, so relative and absolute intervals are never presented as equivalent. `App.tsx` owns one store per workspace mount, so switching actor or scope restores nothing. The log summary string contract is unchanged.
- Verification: `PASSED` for component/unit and build scope — frontend suite 312 passed, zero skipped (7 new cases in `frontend/tests/evidence-window.test.mjs`), TypeScript check and Vite production build passed, integration suite 450 tests OK (185 skipped). Mutation-checked: silently applying absolute intent to flows, scope-blind recall, and coercing a rejected intent to a default each fail a new case.
- Qualification: `UNQUALIFIED` — no browser case was executed: Playwright's browser download is blocked here. The log form's own range control offers 1/6/24/168/744 hours, so a 15-minute flow window has no exact hour equivalent; only the *displayed* bounds and the inexpressible-mismatch path were verified, not a full round trip through a live log search. Not installed workspaces or operator acceptance.
- Blocker: `NONE` for this slice. The flow API remains relative-only, so carrying an absolute log interval into flows is reported, never approximated.
- Next: NOC-10 remains partial — the metric tool handoff and a full log-range round trip are not done.

## Operational status — separate severity, lifecycle and routing (NOC-09) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/OperationalStatus.tsx` maps the displayed dimension rather than borrowing a tone from another field. The alert queue, investigation and wallboard share severity and lifecycle labels. Acknowledgement and recorded routing remain separate. A recovered signal retains its recorded severity; a nonzero wallboard category count is not a severity. Major/degraded is orange, warning amber and maintenance blue. Topology evidence and query contracts are unchanged.
- Verification: `PASSED` — base `78fa994`; frontend suite 303/303, TypeScript/Vite build, six production-bundle Chromium cases. `frontend/e2e/signal-status.spec.ts` compares computed badge colors across surfaces in both themes and checks the tested severity and maintenance text/background pairs against 4.5:1. The queue-fold gate at both viewports and the stale/conflicting topology cases passed.
- Qualification: `UNQUALIFIED` — fixture tests, not a whole-console accessibility audit or installed workspace validation. Blocker: `NONE`. Next: NOC-10, preserve compatible time-window intent across authorized investigation pivots.

## Flow investigation — stable refresh and reading identity (NOC-11) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/FlowInvestigation.tsx` separates what a reading describes from why it is re-read. `flowReadIdentity` covers only base, authority, connector identity/version/site/definition and the applied query; the 30-second poll, manual refresh and workspace recheck vary a separate attempt value. Evidence already on screen therefore stays mounted and open receipt disclosures keep their position across a poll instead of being torn down on every cycle. `flowReadStatus` discriminates first read, in-place refresh, current, stale and unavailable: a retained reading is labelled as the last successful one and explicitly not current after a failed refresh, and a failure with no evidence reports unavailability rather than implying an empty estate. Evidence is still dropped whenever identity changes, so denial or scope change never restores a prior reading. No API, schema, auth or response-validation change.
- Verification: `PASSED` for component/unit and build scope — `npm --prefix frontend test` 302 passed, zero skipped (two new cases in `frontend/tests/flow-investigation.test.mjs`); TypeScript check and Vite production build passed; integration suite 450 tests OK (185 skipped). Mutation-checked: folding the attempt back into identity, or reporting a failed refresh as current, each fails a new case.
- Qualification: `UNQUALIFIED` — no browser case was executed: Playwright's browser download is blocked here (`cdn.playwright.dev`). Not installed telemetry, a live slow-link poll, or operator acceptance. Disclosure position is reasoned from React identity, not observed in Chromium.
- Blocker: `NONE` for source delivery; browser observation needs a runner with browser access.
- Next: NOC-12, distinguish failed resource reads from empty and perpetual-reading states.

## Queue-first operational layout (NOC-08) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/App.tsx`, `QueueSummary.tsx` and `console-usability.css` put the scoped summary, queue filters/search and actionable rows before supporting panels and preferences. Existing deadlines, summary provenance, rule evidence and management actions remain available. Log panel spacing follows the density preference.
- Verification: `PASSED` — see the measured per-route table in `docs/BUILD_STATUS.md`. Production bundles of base `0fbea1c` and the working tree were measured with the same `frontend/e2e/queue-fold.spec.ts` fixture. Frontend suite: 300 passed, zero skipped; TypeScript/production build passed; six targeted Chromium cases passed (geometry, saved views, keyboard/pointer investigation and coarse-pointer log density).
- Qualification: `UNQUALIFIED` — CSS viewport measurements on fixture data in Chromium, not installed-workspace performance or cross-browser qualification. Blocker: `NONE`. Next: NOC-09, distinguish severity, lifecycle and routing encodings without conflating unknown evidence with warning.

## MON-001 — freshness of the selected utilization series — 20 November 2026

- Implementation: `IMPLEMENTED` in `frontend/src/infrastructureReading.ts`. The inventory and command-center utilization views compare the selected series' last evaluation clock with the server snapshot's `as_of` and collector freshness budget. A newer reading for a different series can no longer label an old evaluation as measured. An expired evaluation keeps its timestamp but not a current percentage. A store evaluation clock is not proof of when a physical sensor sampled its value.
- Verification: `PASSED` at the frontend boundary. `frontend/tests/operator-exploration.test.mjs` reproduced the old `Measured` result for an expired root evaluation beside a current `/var` reading. The test also covers a future clock and a genuine zero at the inclusive freshness boundary. `npm run build` and `npm test` from `frontend` passed (302 tests, zero skips).
- Qualification: `UNQUALIFIED` for installed hosts. No change to ingestion, detector state, authorization, database or API. Next: exercise a collector that continues sending other measurements while the selected series stops.

## MON-001 — root filesystem metric identity — 20 November 2026

- Implementation: `IMPLEMENTED` in `frontend/src/infrastructureReading.ts`. The Linux infrastructure tile already queries the scoped `telegraf_disk_used_percent` matrix. It now selects exactly one `path="/"` series. Missing mount labels do not establish root identity, even on a device named `/dev/root`. An actual zero remains a measurement; multiple root series remain ambiguous. No query, authorization, database or collector contract changed.
- Verification: `PASSED` at the frontend boundary. The new case in `frontend/tests/operator-exploration.test.mjs` failed before the fix (unlabeled mount rendered as zero). From `frontend`, `npm run build` and `npm test` passed (301 tests, zero skips).
- Qualification: `UNQUALIFIED` for installed host monitoring; fixtures only. Blocker: `NONE` for the display fix. Next: exercise missing/root and ambiguous mount evidence through an approved installed Linux collector and console. TEL-021 native WAL qualification remains open and independent.

Browser follow-up: three Chromium 153 cases in `frontend/e2e/operator-exploration.spec.ts` passed against the production Vite build. Both inventory grid and table distinguish an unlabeled `/dev/root` device (no percentage), one explicit `/` at zero alongside a busy `/var` (measured zero), and two `/` devices (ambiguous, no percentage). The grid omits its meter for both non-measurements. Reproduce with `NOC_UI_PRODUCTION=1 npx playwright test --project=chromium operator-exploration.spec.ts -g 'root disk evidence'` from `frontend`. Responses were routed fixtures; this is browser verification, not installed collector acceptance.

## Maintenance — review before cancellation (NOC-07) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/MaintenanceCancellation.tsx` and `InvestigationDetail.tsx` separate opening a review from dispatch. Operators see the scoped window and asset IDs, site, state, version, absolute UTC interval and future-routing effect. A change of record version discards the review; confirmation uses the existing CSRF/version-checked action. On-call and paging route cancellation are unchanged.
- Verification: `PASSED` — on base `d77d49b`, all 300 frontend tests, TypeScript/production build and seven targeted maintenance Chromium tests passed. Five cancellation cases in `frontend/e2e/operator-ux.spec.ts` cover Escape/Back focus, duplicate activation, exact request, conflict/denial, changed version and read-only access.
- Qualification: `UNQUALIFIED` — production bundle with fixture API; no live cancellation or routing qualification. Blocker: `NONE`. Next: NOC-08, measure actionable queue rows at the two roadmap viewports before rearranging auxiliary panels.

## Runbook library — scoped reads and pagination (NOC-06) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/App.tsx` exposes the existing server-backed record search, cursor history and pager alongside runbook cards. Pending reads and failures have local status/retry; a successful zero-row read is labeled by page, query or permitted library. The existing versioned detail modal is unchanged.
- Verification: `PASSED` — on base `43990f9`, 300 frontend tests, TypeScript/Vite build and three production-bundle Chromium fixture tests passed: two runbook cases in `frontend/e2e/operator-ux.spec.ts` and the existing command-center search/pagination/pivot case. Denied reads, empty searches, a 201-row inventory, modal close and browser Back were exercised.
- Qualification: `UNQUALIFIED` — no installed workspace acceptance. Blocker: `NONE`. Next: NOC-07, require deliberate confirmation before maintenance cancellation.

## Flow analytics — scoped exporter discovery (NOC-05) — 20 November 2026

- Implementation: `IMPLEMENTED` — `FlowWorkspace` in `frontend/src/FlowInvestigation.tsx` now searches and pages permitted connector records rather than inferring exporter absence from the workspace snapshot. Search is applied by the server; IPFIX matching is page-local. A pending or failed lookup does not offer enrollment or display prior readings. Existing server binding and flow-response checks remain in force.
- Verification: `PASSED` — on base `8c4bdcb`, 300 frontend regressions passed, TypeScript/Vite production build passed, and both exporter cases in `frontend/e2e/operator-ux.spec.ts` passed in Chromium. Coverage: exporter after 200 unrelated connectors, search reset, compatible recheck, scope mismatch, 403/503 retry and completed empty result.
- Qualification: `UNQUALIFIED` — fixture browser evidence, not installed collector or device evidence. Blocker: `NONE`. Next: NOC-06, runbook loading, retry and scoped pagination.

## Maintenance target selection (NOC-04) — 20 November 2026

- Implementation: `IMPLEMENTED` — the maintenance form searches the existing permitted assets collection using its cursor, outside the 200-record workspace snapshot. Options and the selected-target review identify the asset by name, site and exact ID. Searching or turning a page clears the old selection; no approved window or change to routing is implied by the picker.
- Verification: `PASSED` — `npm --prefix frontend test` (300 passed), TypeScript/Vite production build and two Chromium fixture cases in `frontend/e2e/operator-ux.spec.ts` (asset after row 200, duplicate names, submitted ID and CSRF, denied lookup, out-of-scope response, retry and empty result). Base `8e04dcb`; source `frontend/src/MaintenanceAssetPicker.tsx`.
- Qualification: `UNQUALIFIED` — fixture browser coverage, not installed inventory or live maintenance. Blocker: `NONE`. Next: NOC-05, flow exporter lookup beyond the snapshot.

## Metric explorer — preserve query intent during authority rechecks (NOC-03) — 20 November 2026

- Implementation: `IMPLEMENTED` — `frontend/src/MetricExplorer.tsx` separates route-local intent from authorized samples. Rechecking a selected collector unmounts the reading, not the operator's compatible query. Overlays match returned series labels rather than array position.
- Verification: `PASSED` — frontend tests (300/300), production build/typecheck and both production-build Chromium metric cases in `frontend/e2e/operator-ux.spec.ts`. The delayed-read fixture changes the cursor, reorders series, changes the definition revision, denies a collector read and then restores access.
- Qualification: `UNQUALIFIED` — fixture browser and component coverage only; not installed telemetry. Blocker: `NONE`. Next: scoped, paginated maintenance selection (NOC-04); cross-view time-window handoff (NOC-10) is separate.

## Operator console — scoped queue summaries (NOC-01 / NOC-02) — 20 November 2026

- Implementation: `IMPLEMENTED` — queue summaries consume permitted snapshot totals and label bounded breakdowns with their sample size and clock. Registration, collector contact and measured availability are not interchangeable.
- Verification: `PASSED` for component markup, frontend regression suite, typecheck and production build. `npm --prefix frontend test`: 300 passed, 0 skipped. See `frontend/src/QueueSummary.tsx` and `frontend/tests/queue-summary.test.mjs` on base `c346edf`.
- Qualification: `UNQUALIFIED` — no browser, installed-data or operator acceptance in this slice. Blocker: `NONE` for component delivery.
- Next: exercise these summaries against a representative scoped workspace; continue the resource/intent states in step 2 of the [design system migration](docs/audits/DESIGN_SYSTEM_SPEC.md).

## NET-004 — parallel reported links — 20 November 2026

`IMPLEMENTED` and `VERIFIED` at the reconciliation-package boundary. Two disjoint port pairs on the same assets no longer conflict merely because both are reported in reverse. Each reciprocal report cites its matching observation. No change to asset identity, admission, authorization, persistence or API shape. The graph limitations text now acknowledges passive native capture.

Follow-up: extended the opt-in PostgreSQL/HTTPS acceptance test to verify both parallel links in both directions, reversed peer row order, exact batch/ordinal references in graph detail, and no corroboration for a site-restricted reader. The Verify workflow now explicitly enables this case on its disposable PostgreSQL service; adding the test does not itself qualify the change.

The merged test subsequently passed once normally and three times under race detection on disposable PostgreSQL 17.12 over HTTPS. This verifies the API-to-graph scenario with synthetic reports, not native discovery. NET-004 remains partial. This correction is neither `PILOT_VALIDATED` nor `PRODUCTION_QUALIFIED`. See the [regression and live execution evidence](docs/reports/TOPOLOGY-INTEGRATION.md#parallel-links-regression--20-november-2026).

## UI-LOG-011 — Log explorer visual refinement — 20 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — dark/teal React explorer typography, compact status/navigation, single truthful result summary, conditional parse chip, path-safe two-line log/value previews and complete expansion, grouped paging, one-line source/host, full-width histogram, neutral controls, severity tints and keyboard focus. Existing queries, data, permissions, streaming and custody workflows remain. |
| Verification | `PASSED` — TypeScript/production build, 290 frontend cases/zero skips, 38 production-build Chrome browser cases/zero skips, 21 local font/typography/packaging checks and diff check. Earlier failed attempts retained; all claims are scoped to local frontend/fixtures. |
| Qualification | `UNQUALIFIED` — no new installed-data or production qualification; representative human operator acceptance was not run. |
| Blocker | `NONE` for this authorized visual refinement. |
| Evidence | [Report](docs/reports/LOG-EXPLORER-REFINEMENT.md), [plan](docs/plans/LOG-EXPLORER-REFINEMENT.md), [final source/results/captures](artifacts/verification/log-explorer-20261120/summary.json); Node 24.16.0 / Chrome 157.0.8103.78 / disposable preview 9361. Shared changes and concurrent HEAD advancement preserved. No backend/schema/migration/dependency/deployment change. |
| Next action | Independently review the refined explorer with representative permitted installed logs when authorized; unrelated roadmap work is not activated. |

## TEL-021 — native producer replay acceptance harness — 20 November 2026

`IMPLEMENTED`, live execution pending. `TestTEL021LiveProducerWALReplacement` extends the API restart scenario: a real Telegraf process with a synced disk buffer reads a synthetic duplicate and an older clear-valued measurement. The test interrupts its unacknowledged write after store acceptance, stops both processes, empties the file input and requires byte-identical redelivery by the restarted collector. The same occurrence, detector state, authorized audit verdicts and store export checks apply. The initial firing batch is test-client supplied. No power-loss or production claim.

Binary identity preflight: before `--version` or either producer launch, the harness copies the binary into private test storage and checks its bytes against the Linux amd64 SHA-256 in [the installed pilot report](docs/reports/ROADMAP-INSTALLED-LOOP.md). For a separately reviewed build, set `NOC_TEST_TELEGRAF_SHA256` from independent provenance, not by hashing the candidate and trusting that result. Only the verified copy is executable. Three isolated race-enabled identity-test runs passed using inert fixture bytes; no Telegraf process was exercised.

Package-level follow-up: `go vet ./internal/platform` passed; the focused `-race -run '^TestTEL021'` run passed five cases and explicitly skipped both live cases. Negative opt-in check: a disposable executable that would report the expected version was rejected for a digest mismatch, and its execution marker was absent. Thus the integrated harness refused it before the version probe or service setup. No native redelivery claim.

Run `go test ./internal/platform -run '^TestTEL021LiveProducerWALReplacement$' -v -count=1` from `backend` with `NOC_TEST_TEL021_WAL=disposable-lab`, `NOC_TEST_TELEGRAF` pointing to the reviewed Telegraf 1.40.3 binary, and the dedicated loopback PostgreSQL and authenticated VictoriaMetrics settings below. Local Go 1.26.0 TEL-021 run: four detector tests passed; both installed tests explicitly skipped. No Telegraf binary was installed here. A skip is not acceptance evidence.

## TEL-021 — fired occurrence across a real API restart — 20 November 2026

`VERIFIED` from the HTTPS ingest boundary through PostgreSQL 17.12, the detector, the authorized audit endpoint and authenticated VictoriaMetrics v1.154.0 (1 ms deduplication). A separately approved synthetic collector fires a CPU rule. A replacement API process receives the identical batch and an older clear-valued batch: the same alert stays firing, all accepted detector state remains unchanged, both rejection reasons retain their source clocks, and the store exports the four expected CPU/heartbeat points without an extra replay copy. This case does not start Telegraf or prove native WAL redelivery.

From `backend`, opt into an **owned disposable** lab with `NOC_TEST_TEL021=disposable-lab`, `NOC_TEST_ADMIN_URL` (dedicated loopback `noc_acceptance_lab`), `NOC_TEST_MONITORING_TELEMETRY_URL` and the corresponding store password in `NOC_TEST_MONITORING_TELEMETRY_PASSWORD`. Run `go test -race ./internal/platform -run '^TestTEL021' -count=2 -v`. Executed with Go 1.27.2 and a temporary module file mapping declared dependencies to their source versions: five tests twice, ten passes, zero skips. Both lab services were stopped. No production/runtime changes.

## TEL-021 — installed evidence reconciliation — 20 November 2026

[Replay evidence and remaining acceptance check](docs/METRIC_CONDITIONS.md#tel-021-what-replay-evidence-establishes) distinguishes the frozen schema 030 producer/API/store run from the current detector and store component tests. Do not repeat the old retry-only case as proof that a delayed clear cannot recover a current occurrence. No installed rerun or qualification change in this review; TEL-021 remains partial.

## TEL-021 — live store replay across restart — 20 November 2026

`VERIFIED` at the single-node VictoriaMetrics import/export boundary with synthetic normalized points and the lab's 1ms deduplication setting. Three independent runs passed with no skips. After a graceful restart, a late sample and an exact replay were imported. Export returned exactly one logical sample at each expected millisecond and value, including a never-replayed baseline; a second restart preserved that result without further writes. This is not proof of physical deduplication, power-loss durability, or end-to-end Telegraf/API delivery.

Reproduce: set `NOC_TEST_VM_REPLAY_BIN` to an absolute path to a trusted VictoriaMetrics executable, then run `python3 -m unittest discover -s tests/integration -p test_telemetry_store_replay_live.py -v`. The test creates its own loopback processes and temporary storage. Executed with v1.154.0 built from tagged vendored source using Go 1.27.2 (binary SHA-256 `85a5a770972afe0cc2c1a33a97fe37916f60d165c104e5f200f50eda239f2115`); not an installed release-image qualification. No product dependencies changed.

## TEL-021 follow-up — audit visibility — 20 November 2026

The audit table now shows the recorded detector rejection reason and original sample timestamp separately from the audit record time. Only `condition.evidence_rejected` rows render these two fields; absent or malformed values do not fall back to the audit clock. This uses the existing workspace-authorized audit response, with no new read path or changes to detection state. TypeScript and all 294 frontend component tests passed (zero skips), including the new fixtures in `frontend/tests/metric-rejection-audit.test.mjs`. This verifies rendering, not installed browser acceptance or producer/store restart behavior; TEL-021 remains partial.

Browser follow-up: the production Vite build passed the Playwright case `authorized audit view distinguishes delayed and replayed sample evidence` in Chromium 153 (1 passed, zero skips). An unscoped auditor fixture sees the exact nanosecond sample clock on a delayed row and “not recorded” on a replay row with only an audit clock. The first launch lacked Chromium runtime libraries; the next attempt reached the view but the test expected the heading without its decorative slash. Both were resolved without changing product code. This uses routed API fixtures, not a live authorized backend or producer/store restart.

## TEL-021 — replay evidence timestamp validation — 20 November 2026

The existing collector commit/crash verifier checks a Telegraf batch against VictoriaMetrics exports before and after retry. It now requires positive integer JSON timestamps in the source batch (ns) and both exports (ms), rather than letting Python numeric equality accept floating-point substitutes. The regression covers all three inputs with recomputed hashes. Collector integration-test discovery: 166 cases, 99 passed, 67 skipped; no live Telegraf or VictoriaMetrics binary was installed or exercised here. This verifies the evidence checker, not end-to-end replay or production readiness.

## TEL-021 — WAL restart boundary — 20 November 2026

`VERIFIED` for the candidate `third_party/telegraf-wal` library only: `TestTEL021SyncedReplayAfterProcessExit` writes across small segments with sync enabled, truncates a consumed prefix and exits the writer process without closing the log. On reopening, the remaining indexes and opaque bytes retain arrival order, including an older timestamp and an exact duplicate. The full WAL module tests passed; the focused case passed three times under `-race` (Go 1.26.0; temporary module file pointing at the declared dependency source versions). No production code or module requirements changed. This is not a power-failure test or a real Telegraf delivery acknowledgment. Actual producer delivery and VictoriaMetrics replay/query behavior across restart remain unqualified.

## TEL-021 — duplicate, delayed and out-of-order telemetry — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` in the metric detector. A sample that arrives too late to be evidence — older than the accepted watermark (`out_of_order`), an exact replay of evidence already accepted (`exact_replay`), or inside a stretch the detector already refused (`rejected_watermark`) — is now **recorded as rejected** in the audit trail instead of being dropped after a 204. Before this the three paths returned a reason the caller threw away, so a sample that was discarded looked exactly like a sample that never arrived, and those are different facts. Recording deliberately does **not** touch sampled state: `trust_state` is a verdict about the evidence the detector is relying on, not a log of recent traffic, so a late arrival cannot overwrite it, cannot advance `last_sample_at`, cannot refresh `breach_since`/`recovery_since` and cannot reset a counter baseline — which is also why a replay still leaves sampled state byte-identical and can never clear a recorded uncertainty. Untrusted samples (`unsupported_identity_tags`, `future_clock`, `conflicting_sample`) keep the stronger contract they already had: recorded, with `breach_since`/`recovery_since` withdrawn so the run of evidence has to restart. Both classes share `recordRejection`, so the two paths cannot drift in what they record or in how they de-duplicate a retried batch. |
| Verification | `PASSED` for four new cases in `metric_condition_replay_test.go` driving the live ingest path: delayed and duplicate samples are recorded and distinguishable in audit, a replayed refusal cannot clear uncertainty, a late clear-valued sample cannot clear a firing occurrence, and a replay plus a delay delivered after a server rebuild against the same store are still refused and still recorded. Each of the three regression cases fails on the pre-change engine and passes on this one. Regression sweep `MetricCondition\|MetricCoverage\|MetricCounter\|MetricBacktest\|Collector\|Coverage\|Alert` clean, `gofmt`/`go vet` clean, and the full `go test ./...` at **30 packages ok** with 3 of the 4 known environmental sentinel/lab failure |
| Qualification | `PARTIAL` — the replay contract is now qualified in the detector and in ingress receipts, but **the detector is not the only place a sample can be dropped**. Whether the producer (Telegraf WAL) and the time-series store also replay idempotently is a separate claim this increment does not make, and a rejected sample is still not proven to be visible to an operator through the UI |
| Blocker | `NONE` |
| Evidence | `backend/internal/platform/metric_condition_engine.go`, `backend/internal/platform/metric_condition_replay_test.go`, [Build status](docs/BUILD_STATUS.md) |
| Next action | Qualify the producer and store replay contract for TEL-021 acceptance ("replay duplicates and stale samples across restart"), and surface rejected-sample evidence to an operator; TEL-021 stays **partial** until then |

## DET-013 — deterministic log anomaly detection — 20 November 2026

Current completion — 20 November 2026 (supersedes the original delivery status below):

| Field | Current completion record |
| --- | --- |
| Implementation | `IMPLEMENTED` — six deterministic detectors and existing store/API/console path, definition/site-bound baselines, atomic current-version/snapshot fences, fair bounded rotation, exact feedback/investigation/retrain versions, host-only SQL alert compatibility and private offline held-out cohort measurement through `nocctl log-anomaly-validate`. Migration 023 restart compatibility is retained; schema remains 043. |
| Verification | `PASSED` for the declared source/store/browser/CLI scope: Go 1.26.10 combined races (131 top-level passes/344 pass events/two named opt-in skips), actual PG17.12/VictoriaLogs/HTTPS lifecycle and SQL rollback/retry/tenant denials, current source builds, scoped vet, frontend type/build/52 reported regression files, three production-preview browser workflows and 24 API-contract checks. Received-cutoff validation follow-up and final catalogue/documentation evidence are itemized in the report/manifest. Earlier failures remain retained. |
| Qualification | `UNQUALIFIED` for full operational/production accuracy and capacity. The user-authorized Loghub BGL public prefix benchmark below now has measured rates, including high false-positive rates; it does not establish representative estate accuracy, sustained/multi-replica/fleet capacity or independent operator acceptance. |
| Blocker | `NONE` for implementation or the completed public benchmark. A reviewed representative operational dataset is still unavailable for estate accuracy qualification. Existing local API/Sentinel are preserved; a duplicate launcher refused the held instance lock, so no new full-stack restart is claimed. |
| Evidence | [Completion report](docs/reports/LOG-ANOMALY-COMPLETION.md), [plan](docs/plans/LOG-ANOMALY-COMPLETION.md), [source/results manifest](artifacts/verification/log-anomaly-completion-20261120/summary.json), [synthetic cohort example](docs/log-intelligence/anomaly-cohort.example.json). Private DB backup `.local/log-migration-backup-f6j91ob4`; no destructive migration, dependency, production deployment or live enablement. All owned disposable services stopped; user/concurrent work preserved. |
| Next action | Run the documented validation command on approved representative labeled operational cohorts, then measure sustained/multi-replica operation and obtain accountable acceptance. The detailed qualification checkbox remains open. |

Loghub BGL follow-up — 20 November 2026:

| Field | Public benchmark record |
| --- | --- |
| Implementation | `IMPLEMENTED` — reproducible offline BGL converter/runner; `public_benchmark` provenance and complete frozen novelty template history. No ML, ingestion, migration or live detector changes. |
| Verification | `PASSED` for pinned archive/full parsing, five Python boundary tests, Go logintel/nocctl regressions, scoped vet/build and 18 actual CLI cohorts. Repeat novelty report is byte-identical. Accuracy is measured, not an acceptance pass: volume TP25/TN192/FP160/FN6, frequency TP21/TN181/FP119/FN9/53 abstentions, novelty TP31/TN280/FP72/FN0. |
| Qualification | `UNQUALIFIED` — first-day training contains 2,040 alert-labeled lines among 7,197 events; seven held-out days contain 205,675 events in 383 labeled nonempty windows. 1,633 empty windows have unknown coverage. False-positive rates 45.45%/39.67%/20.45% apply only to classified windows; no test tuning. Statistical/behavioral/sequence coverage is unsupported by this conversion. |
| Blocker | `NONE` for the requested public benchmark. Representative reviewed estate labels/normal training, receipt/coverage semantics and agreed accuracy budgets are prerequisites for operational qualification. |
| Evidence | [Protocol](docs/plans/LOG-ANOMALY-COMPLETION.md#loghub-bgl-benchmark-protocol--20-november-2026), [results/attribution](docs/reports/LOG-ANOMALY-COMPLETION.md#loghub-bgl-public-benchmark--20-november-2026), [source-bound summary](artifacts/verification/loghub-bgl-20261120/summary.json), [commands/outcomes](artifacts/verification/loghub-bgl-20261120/verification.json), `scripts/validate-loghub-bgl.py`. Raw archive, staging data and cohorts stay private/gitignored under `.local/loghub-bgl/`; failed parser attempt retained. Existing services and concurrent UI changes preserved. |
| Next action | Obtain representative reviewed estate cohorts and define acceptable false-positive/miss budgets before independent held-out evaluation; any parameter development uses a separate calibration partition. Sustained/multi-replica acceptance remains open. |

Original delivery record, retained as historical evidence:

| Field | Current record |
| --- | --- |
| Implementation | `PARTIAL` — native Log Intelligence anomaly subsystem implemented without machine learning, per [ADR-011](docs/ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) and the new [ADR-047](docs/ARCHITECTURE_DECISIONS.md#adr-047--statistical-log-anomaly-detection-without-machine-learning). Six detectors (volume, frequency, novelty, statistical, behavioral, sequence) behind one `logintel.AnomalyDetector` interface use median/MAD robust z-score, EWMA, CUSUM, template lifecycle comparison and configured ordered sequences. Baselines persist their own bucket series in PostgreSQL, so evaluation is incremental instead of re-reading history. Explainable records keep anomaly score, deviation, confidence, severity, method and model version separately and state that the score is not a compromise probability. Correlation requires shared asset/host/source/user identity, and alerts reuse the existing alert/notification/maintenance/audit path. Migration 043 adds the `baseline`, `anomaly`, `detector_config`, `template` and `investigation` record kinds; API, console tabs and docs are included. Scoring is published rather than tuned: 60/20/20 for deviation/rarity/criticality, with criticality taken only from declared `asset_criticality` (undeclared is the medium default), so severity cannot be inflated by assuming an unknown host matters. Detector creation always yields a disabled draft (`201`) and enabling requires `state: "enabled"` plus `definition.enabled=true` in the same version-fenced request; a mismatch in either direction is `400` and writes nothing. Isolation Forest and every ML path are intentionally absent |
| Verification | Verified with a real Go 1.27.4 toolchain, obtained from the `go-bin` wheel on PyPI after `go.dev`, `proxy.golang.org` and the release-asset host proved unreachable. `go vet ./...` is clean across the whole backend, `go build ./...` succeeds, `go test -race ./internal/logintel/` passes, and all six `internal/platform` anomaly tests pass. `internal/platform` as a whole passes but needs ~333s under `-race` (`TestPagingReconciliationRetainsBoundedHistoryAndRejectsProofDrift` alone takes 30s plain / 333s raced), which is why CI isolates it in its own job. Frontend: `tsc` clean, 300/300 component tests, production build, openapi `--check`, feature-register `--check`. After the source-identity fix: `go vet ./...` clean and `go build ./...` succeeds across the whole backend, the full `go test ./...` is **33 packages ok, no failures** (~234s), `go test -race ./internal/sentinel/ ./internal/logintel/` passes, and the two mutation suites pass **20/20 consecutive runs** (`-count=20`) so the result is not a timing flake. Re-measured on master after the merge: all seven `TestFileIntegrityPinnedAndPostHashMutationDiscardDigest` subtests pass, 3/3 runs, and `make build`, `npm run check`, `npm run check:ui-assets` (21 WOFF2 + typography), the frontend suite, the 450 Python integration tests (185 environmental skips) and the full Go suite all pass locally. |
| Qualification | `UNQUALIFIED` — no false-positive/miss measurement on held-out operational data and no multi-replica worker qualification. A configured-but-disabled engine reports exactly that rather than a green state. |
| Blocker | `NONE` for the `/summary` scoped-count defect found and fixed after the merge: the SQL branch reported a state-less incident as closed (`NOT IN` over NULL is unknown) and treated a JSON-boolean `false` acknowledgement as acknowledged, while the memory branch of the same function, `ArchiveReadiness`, migration 006's lifecycle constraint and the `/summary` completeness guard all disagreed. Both branches now share one predicate each, with memory and live-PGX tests; the live test is written, compiles and **skipped** here because this runner has no PostgreSQL. Also `NONE` for the sentinel source-identity gap, which is now fixed rather than tolerated. The two failing tests were an oracle that could not fail: measured on this filesystem, `st_ctime` granularity is exactly **4ms** (200 rapid writes produced 2 distinct `ctime` values, minimum step 4,000,043ns), and 40 of 40 fixture-write-then-mutate pairs landed in the same tick, so an in-place same-size rewrite with the mtime restored left all seven identity fields byte-identical and attribute comparison was structurally blind to it. Corrected after re-measurement: the clock is coarse, not frozen — a 24,571-write/300ms probe produced 76 distinct ctime values with a 4,000,055ns minimum step — so the earlier "frozen timestamps" diagnosis in `docs/BUILD_STATUS.md` was wrong in mechanism and its "unfixable" conclusion is stale. The consequence for the code is unchanged. Attribute comparison cannot be repaired, so both collectors now verify content: `softwareSourceContentUnchanged` and the FIM verification re-hash re-read the source on a fresh descriptor and require the bytes to match what was actually parsed, and a canceled or expired context is reported as `collection_canceled` rather than as a change. CI is separately halted by an account billing limit. Qualification still needs a real event stream and labelled cohorts. |
| Evidence | [Anomaly detection record](docs/log-intelligence/ANOMALY_DETECTION.md), [ADR-047](docs/ARCHITECTURE_DECISIONS.md#adr-047--statistical-log-anomaly-detection-without-machine-learning), `backend/internal/logintel/anomaly_stats.go`, `backend/internal/logintel/anomaly_detectors.go`, `backend/internal/platform/logs_anomaly_pipeline.go`, `backend/internal/platform/logs_anomaly.go`, `backend/db/migrations/043_log_anomaly.sql`, `frontend/src/LogAnomalies.tsx` |
| Next action | Restore CI billing, then confirm the merged master run is green end to end. Produce labelled cohorts to measure false-positive and miss rates before any accuracy claim. |

20 November status review on `8c4bdcb`:

- Implementation: `IMPLEMENTED` for this status review only. Verification: `PASSED` for source/record inspection of the worker hook, six disabled-by-default detector configurations, API routes, console source and existing test definitions; no tests or live checks rerun.
- Qualification: `NOT_APPLICABLE` for the review; DET-013 remains partial and `UNQUALIFIED`. Missing evidence includes held-out operational false-positive/miss measurements, measured throughput/latency and multi-replica acceptance. Installed migration/application/enablement was not checked.
- Blocker: `NONE` for answering status. Evidence: current source and the linked implementation record; `MISSING_FEATURE_TASKS.md` still has an older DET-013 missing/absent-feedback description, while the editable catalogue correctly says partial. Next action: reconcile that older backlog description and obtain the operational qualification evidence before marking DET-013 complete; this review does not authorize rollout.

## TEL-023 / TEL-024 — installed-evidence harness — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `selftest` on both `cmd/noc-osquery-agent` and `cmd/noc-zeek-sensor`, emitting one digest-sealed `agentproof.Evidence` record covering configuration, key, capture and envelope sealing/verification. Scope is bounded by fixed `proves`/`does_not_prove` text (never operator-supplied), the digest covers every field so an edited check invalidates the record, and `selftest` submits nothing. `docs/INSTALLED_EVIDENCE.md` is the runbook that pairs a self-test record with the server's own answers to produce real installed evidence, and states what each artefact does and does not prove. |
| Verification | `PASSED` for the self-test cases in both binaries (including "a self-test must not claim acceptance", "a world-readable key fails the self-test" and "a missing log is a real local failure"), `go test ./internal/agentproof/` (12/12 with two new digest-immutability cases), `gofmt`/`go vet` clean, and the full `go test ./...` at **30 packages ok**. |
| Qualification | `UNQUALIFIED` — a self-test proves the local path only. Enrollment, acceptance and completeness exist only server-side, and the record states so in its own scope fields |
| Blocker | `NONE`; the harness exists and the runbook is written. What is outstanding is an operator running it on a real host and a real sensor deployment |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Installed evidence runbook](docs/INSTALLED_EVIDENCE.md), `backend/internal/agentproof/selftest.go`, `backend/cmd/noc-osquery-agent/main.go`, `backend/cmd/noc-zeek-sensor/main.go` |
| Next action | Run `docs/INSTALLED_EVIDENCE.md` on a real osquery host and a real Zeek sensor, then file the result and set Qualification to exactly the scope it supports |

## TEL-024 M5 — the Zeek sensor agent — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — `backend/cmd/noc-zeek-sensor` reads the connection records a Zeek deployment already wrote and submits one signed observation. Commands: `version`, `generate-key`, `check-config`, `capture`, `submit`, `run`. It never runs Zeek, decodes packets or interprets records; the reviewed script set produced them and the platform decides what they mean. Only in-window records are evidence, a repeated UID inside one window is one session with cumulative counters (a decreasing counter is a continuity break, excluded not summed), Zeek's `-` is unavailable and never read as zero, every exclusion is counted by reason with the observation marked `truncated` (which the platform then excludes from correlation), loss is always `unknown` because a file-reading sensor did not see the interface, and a missing log is an error rather than an empty observation. Packaging: `make sensor SENSOR_VERSION=…` and `deployment/noc-zeek-sensor.service`, unprivileged with an empty capability set and the log directory read-only. Key handling is shared with the osquery agent via `agentproof.WriteNewKey`/`LoadKeyFile`. |
| Verification | `PASSED` for `go test ./cmd/noc-zeek-sensor/` (5/5: configuration refusal matrix, real log lines with three exclusion categories, missing-log-is-an-error, sensor-domain envelope refused by the osquery verifier with a payload whose run reports unknown loss, generate-key/usage edges), `go test ./internal/zeekintel/` (21/21 including five capture cases), `go test ./internal/agentproof/` (10/10 including the two new key-file cases), a real stamped binary (`make sensor SENSOR_VERSION=0.1.0`) generating a `0600` key and refusing to replace it, `gofmt`/`go vet` clean, and the full `go test ./...` at **30 packages ok**. `PARTIAL` overall: the same four pre-existing environmental sentinel/superuser-lab admission failures reproduce on the base commit |
| Qualification | `UNQUALIFIED` — no installed evidence from a real sensor deployment. A refused submission never implies a sensor saw nothing; a truncated observation is excluded from correlation rather than treated as a complete hour |
| Blocker | `NONE` for the sensor agent; installed evidence from a real deployment remains open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), [Sensor guide](docs/ZEEK_SENSOR.md), `backend/cmd/noc-zeek-sensor/`, `backend/internal/zeekintel/capture.go`, `backend/internal/agentproof/keyfile.go`, `deployment/noc-zeek-sensor.service` |
| Next action | Collect installed evidence from a real Zeek deployment; TEL-024 stays **partial** until a real sensor delivers a capture through this path |

## TEL-024 M4 — cross-sensor correlation — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — `zeekintel.Correlate` and `GET /zeek/correlation` over retained observations, optionally narrowed by deployment and an overlapping capture window; schema unchanged, because correlation reads retained evidence and stores nothing new. Flows are grouped by **five-tuple, never a bare Zeek UID**, and each sighting is named by its namespaced key. Every flow states `sensor_count` and `sighting_count` separately, so a one-sensor flow stays visible and is never promoted or suppressed; a closure disagreement is `conflicted` with an open count rather than resolved; truncated observations are excluded because an incomplete session list would understate how many sensors saw a flow; every unusable sighting is listed with a reason; cross-deployment answers are flagged; an empty window is an empty answer, never coverage of zero traffic. |
| Verification | `PASSED` for `go test ./internal/zeekintel/` (16/16, five new correlation cases), `go test ./internal/platform/ -run ZeekCorrelation` (2/2 over two real sensors' retained evidence plus a truncated observation contributing nothing), `scripts/generate-openapi.py --check` (289 schemas / 237 paths / 274 operations, 0 unresolved refs), and the full `go test ./...` at 29 packages ok. `PARTIAL` overall: the same four pre-existing environmental sentinel/superuser-lab admission failures reproduce on the base commit |
| Qualification | `UNQUALIFIED` — no sensor-side capture agent for a live Zeek deployment and no installed sensor evidence. Correlation is a statement about what was observed by whom; it never asserts that a flow absent from every observation did not happen |
| Blocker | `NONE` for cross-sensor correlation; the sensor-side capture agent remains open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/internal/zeekintel/correlation.go`, `backend/internal/zeekintel/correlation_test.go`, `backend/internal/platform/zeek_transport.go`, `scripts/zeek_openapi.py` |
| Next action | Build the sensor-side capture agent (live Zeek log/session reading with deployment pinning), then installed sensor evidence; TEL-024 stays **partial** until a real sensor delivers a capture |

## TEL-024 M3 (transport) — signed sensor enrollment and capture submission — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — schema 42 `zeek_sensor_keys` (one Ed25519 public key per enrolled sensor, public half and fingerprint only, immutable identity, terminal retirement, unique per sensor) and `zeek_sensor_receipts` (append-only, unique per sensor/key/sequence and unique per nonce workspace-wide), five routes under `/zeek` (key list/enroll/retire, submission stream, `POST /zeek/sensor-submissions`), and a submission route authenticated by the **sensor's signature over TLS 1.3** rather than an engineer session. `agentproof` now carries a signed `Domain` plus a per-domain wire format, so an osquery envelope can never be read as a sensor capture even when one host holds both keys. The envelope's signed "pack" fields carry the sensor's deployment and its script-set revision and hash, the revision derived from the digest, so a sensor cannot assert a revision it was never enrolled with. A run and its opening observation are retained in one transaction; a later epoch inside the same envelope is refused. Shared `zeekStoreRun`/`zeekStoreObservationRow` keep the operator and signed routes from drifting in what they retain. |
| Verification | `PASSED` for `go test ./internal/agentproof/` (8/8, including cross-domain refusal in both directions and an unknown domain refused rather than defaulted), `go test ./internal/zeekintel/` (13/13), `go test ./internal/platform/ -run Zeek` (3/3, including `TestZeekSensorSubmitsOverSignedTransport`: a real capture over a real TLS 1.3 listener with no session and no CSRF token, reading back the retained run plus its opening observation and the contiguous receipt stream, and confirming replay, sequence-gap, cross-domain and plain-HTTP refusals), migration chain applied and replayed idempotently through **42** on PostgreSQL 17.11, `scripts/generate-openapi.py --check` (287 schemas / 236 paths / 273 operations, 0 unresolved refs), and the full `go test ./...` at 29 packages ok. `PARTIAL` overall: the same four pre-existing environmental sentinel/superuser-lab admission failures reproduce on the base commit |
| Qualification | `UNQUALIFIED` — no sensor-side capture agent for a live Zeek deployment, no cross-sensor correlation and no installed sensor evidence. Transport confidentiality is still TLS; a signature proves authorship, not secrecy. A refused submission never implies a sensor saw nothing, and a gap is named, never closed |
| Blocker | `NONE` for enrollment transport and capture submission; the sensor-side capture agent remains open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/db/migrations/042_zeek_sensor_transport.sql`, `backend/internal/platform/zeek_transport.go`, `backend/internal/zeekintel/transport.go`, `backend/internal/agentproof/agentproof.go`, `scripts/zeek_openapi.py` |
| Next action | Build the sensor-side capture agent (live Zeek log/session reading + deployment pinning), then cross-sensor correlation, then installed sensor evidence; TEL-024 stays **partial** until a real sensor delivers a capture |

## TEL-023 M3 (agent) — installed osquery agent and interval scheduling — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — `backend/cmd/noc-osquery-agent` runs the declared reviewed revision against a configured `osqueryi`, honours each query's declared interval (`osquery.Due`), assembles one capture with `osquery.Capture` and seals it with the host's enrolled Ed25519 key (`agentproof.Seal`) before posting to the agent submission route. The route now authenticates the **agent**, not an operator: it requires TLS 1.3 at the edge and then the envelope's own signature, key and contiguous sequence, refusing plain HTTP before any proof is evaluated — a headless agent has no session cookie or CSRF token and must never be handed an operator credential. The agent validates its own configuration against the platform's revision validator (never a looser local copy), refuses group/world-readable config or key files and short/non-base64 keys, reports every declared query in every capture (an unexecuted one is `error` with a reason, never omitted into `absent`), keeps `error`/`missing` distinct (an unrunnable binary is never `missing`), and stops on a failed submission instead of skipping a sequence. Commands: `version`, `generate-key`, `check-config`, `capture`, `submit`, `run`. Packaging: `make agent AGENT_VERSION=…` stamps the build identity, and `deployment/noc-osquery-agent.service` runs it unprivileged with an empty capability set. |
| Verification | `PASSED` for `go test ./cmd/noc-osquery-agent/` (7/7: config refusal matrix, missing-binary-is-an-error, real execution with three distinct states, interval honouring, sealed submission with a visible refusal, CLI edges, key loading), `go test ./internal/osquery/` (18/18 including five new agent cases), `go test ./internal/platform/ -run Osquery` (4/4 including `TestOsqueryAgentEndToEndSubmitsRealCapture`, which drives a real capture through a real TLS 1.3 listener with no session and no CSRF token, reads back projected host state and the contiguous receipt stream, and confirms both a replay and a plain-HTTP submission are refused), contract check (282 schemas / 233 paths, 0 unresolved refs), and the full `go test ./...` at 29 packages ok. `PARTIAL` overall: the same four pre-existing environmental `sentinel`/superuser-lab admission failures reproduce on the base commit |
| Qualification | `UNQUALIFIED` — no installed evidence from a real host running real `osqueryi`. Transport confidentiality is still TLS; a signature proves authorship, not secrecy. A failed capture is an error about the agent, never a fact about the host |
| Blocker | `NONE` — the agent, scheduling, key generation and packaging all exist; only real installed evidence is outstanding |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/cmd/noc-osquery-agent/`, `backend/internal/osquery/agent.go`, `backend/internal/platform/osquery_agent.go`, `docs/OSQUERY_AGENT.md` |
| Next action | Collect installed evidence from a real enrolled host running real `osqueryi`; TEL-023 stays **partial** until a real host reports through this path |

## TEL-023 M3 (transport) — signed osquery agent submissions — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` (transport half) — `agentproof` Ed25519 envelope verification whose signature covers host, key id, pack id/revision/hash, sequence, nonce, both clocks and payload digest, over a length-prefixed encoding rather than JSON; contiguous-sequence and installation-wide single-use-nonce replay protection; hard expiry with future-clock refusal; and schema 41 `osquery_agent_keys` (public half + fingerprint, immutable identity, terminal retirement, no key-id rebinding) and `osquery_agent_receipts` (append-only, unique sequence and nonce). Four governed routes under `/osquery/agent`; one public key authorizes exactly one host, a key never creates a host, rotation starts a fresh sequence, and a revoked host stops using a live key. `osqueryStoreRun` is shared with the operator route so the two paths cannot drift in what they retain. |
| Verification | `PASSED` for `go test ./internal/agentproof/` (6/6 adversarial), `go test ./internal/platform/ -run Osquery` (3/3 including the full agent lifecycle), `gofmt`/`go vet`, live migration chain through 41 on PostgreSQL 17.11, eleven DDL fence behaviours confirmed against real PostgreSQL, and `scripts/generate-openapi.py --check` (282 schemas / 233 paths / 268 operations, 0 unresolved refs). `PARTIAL` overall: the same four pre-existing environmental failures (`sentinel` same-second mtime, two live-PostgreSQL installation tests) reproduce on base `b70b6e3` |
| Qualification | `UNQUALIFIED` — no agent binary, no scheduled execution and no installed host evidence. A signature proves authorship, never secrecy: transport confidentiality is still TLS. A refused submission never implies a host did not run |
| Blocker | `NONE` for the transport and its governance; the agent binary and scheduling remain open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/internal/agentproof/`, `backend/internal/platform/osquery_agent.go`, `backend/db/migrations/041_osquery_agent_transport.sql`, `scripts/osquery_openapi.py` |
| Next action | Ship the agent binary (osquery query execution + interval honouring + sealing), then scheduled execution, then installed evidence from a real enrolled host; TEL-023 stays **partial** until a real host reports |

## TEL-024 M2 — periodic incremental in-progress Zeek observations — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — schema 40 append-only `zeek_observations` (`live`/`final` epoch per sensor+run, epoch-ordered, immutable, undeletable) with fences refusing duplicate epochs, live-after-final, a second final and a final at/below an existing epoch; `POST`/`GET /api/v1/workspaces/{ws}/zeek/runs/{id}/observations` and `GET .../runs/{id}/projection`; `Zeekintel.Fold`/`Project` counting a re-reported open session once via cumulative deltas, naming continuity breaks per key, reading omission as `unreported` rather than closure, excluding truncated observations, withholding an observed window end while `in_progress` and reporting an unobserved run as `unobserved` with a null session count. Epochs must match the receipt's sensor/run/window and the sensor must still be enrolled. |
| Verification | `PASSED` for `go test ./internal/zeekintel/` (11/11, five new fold/projection tests), `go test ./internal/platform/ -run Zeek` (2/2 over a three-epoch open window with cumulative re-sighting, omission and final close), live migration chain through 40 on PostgreSQL 17.11, eight fence behaviours confirmed against real PostgreSQL, `gofmt`/`go vet`, and `python3 scripts/generate-openapi.py --check` (277 schemas / 230 paths / 262 operations, 0 unresolved refs). `PARTIAL` overall: the same four pre-existing environmental failures (`sentinel` same-second mtime cases, two live-PostgreSQL installation tests) reproduce on base `8c1fad4` |
| Qualification | `UNQUALIFIED` — no live sensor capture, enrollment transport, cross-sensor correlation or installed sensor evidence. An observation is what a sensor had seen at one moment, never a ledger of traffic; an omission is a collection gap, never a closure; no epoch proves a capture gap was free of traffic |
| Blocker | `NONE` for the observation stream, fold and projection semantics; live capture and transport remain open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/internal/zeekintel/incremental.go`, `backend/internal/zeekintel/zeek_incremental_test.go`, `backend/db/migrations/040_zeek_observations.sql`, `backend/internal/platform/zeek.go`, `scripts/zeek_openapi.py` |
| Next action | Implement live Zeek sensor capture and its enrollment transport, then cross-sensor correlation and installed sensor evidence; TEL-024 stays **partial** until a real sensor delivers a capture |

## TEL-023 M2 — osquery differential/removal semantics & host-state projection — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — declared query keys (`key` must be one of the query's own columns; a non-column key is refused at validation and a pack binding it never becomes a revision), `Observation.Key`/`KeyReady`, a comparability gate that requires `value` + no drift + not truncated + declared unique key on **both** sides, `Compare` producing `added`/`removed`/`changed`/`unchanged` or an explicit `unknown` reason with zero adds/removals, and `ProjectHost` ordering runs by the verbatim source `finished_at` so a late-delivered older run never overwrites a newer one. New governed route `GET /api/v1/workspaces/{ws}/osquery/hosts/{id}/state?pack_id=<revision>&fresh_seconds=60..86400` (default 3600) serving per-query state/answered/key/key_ready/observed_at/expires_at/fresh/stale/row_count/drift/differential, `absent_queries`, and the projection's own limitations. Posture route now carries per-observation `key`, `key_ready` and `differential`. |
| Verification | `PASSED` for `go test ./internal/osquery/` (12/12, including 7 new differential/projection tests), `go test ./internal/platform/ -run Osquery` (2/2, including a three-run add/remove/error sequence), `gofmt`, `go vet ./internal/osquery/ ./internal/platform/`, `python3 scripts/generate-openapi.py` (269 schemas / 228 paths / 261 operations, 0 unresolved refs). `PARTIAL` overall: full `go test ./...` has four pre-existing environmental failures (`sentinel` file-integrity/software-inventory same-second mtime cases and two live-PostgreSQL installation tests) which fail identically on base `8c1fad4` with these changes stashed |
| Qualification | `UNQUALIFIED` — no osquery agent, TLS/CA enrollment transport, scheduled execution or installed host evidence; no real host has reported. A differential is a difference between two snapshots, never proof a host lacks or acquired a fact, never a health/availability verdict and never grounds to close an incident |
| Blocker | `NONE` for the contract, comparability, differential and projection semantics; agent transport and scheduled collection remain open |
| Evidence | [ADR-045](docs/decisions/OSQUERY_ZEEK_SCOPE.md), [Build status](docs/BUILD_STATUS.md), `backend/internal/osquery/differential.go`, `backend/internal/osquery/differential_test.go`, `backend/internal/platform/osquery.go`, `scripts/osquery_openapi.py` |
| Next action | Implement the osquery agent + TLS/CA enrollment transport, then scheduled execution, then installed host evidence; register TEL-023 stays **partial** until a real enrolled host reports |

## UI-AUDIT-003 — full frontend UI/UX, typography, a11y, RTL & performance remediation — 17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — completed Phases 1–4 of [docs/reports/FRONTEND-AUDIT.md](docs/reports/FRONTEND-AUDIT.md): bundled SIL OFL `IBM Plex Sans Arabic` 400–700 + pruned 18 orphaned/italic WOFF2s (`969,192 B` → `523,948 B` across 20 local WOFF2s), added metric-matched fallbacks & JetBrains Mono preload; expanded WCAG 2.2 AA & 1.4.11 dark/light semantic tokens in `tokens.css` (0 raw hex outside `tokens.css`, 0 undefined custom properties, 0 physical left/right box properties across all 16 stylesheets); resolved `topology.css` typography lint violation, added fluid wallboard typography, synced `docs/TYPOGRAPHY.md`; refactored CSS cascade order (`main.tsx`), added `metric-explorer.css` + `design-system.css`, desktop `.density-compact` (`@media (pointer: fine)`), RTL directional icon mirroring, and investigation split-pane pointer/keyboard resizer; hardened `api.ts` (204/non-JSON/HTML proxy errors, `Accept`, `401` expiry listener, non-HTTPS `generateId` & `copyText`), added `AbortController` cleanup, `<ErrorBoundary>`, and route-level `React.lazy` + `react-vendor` chunking (initial `index.js` `962 kB` → `352.23 kB` / `96.74 kB` gzip, 0 Vite warnings); hardened `backend/internal/platform/server.go` (`noListFileSystem`, immutable cache headers on `/assets/*` and `/fonts/*.woff2`, `font-src 'self'` CSP, `no-store` retained on HTML/API/auth); promoted `sentinel`, `flows`, and `network` destinations into navigation/URL/command palette; added safe 2-step `AccountMenu` (accurate OIDC vs local badge), gated dev-credentials note on `config.development`, UTC/local clock toggle, `j`/`k`/`r`/`?` shortcuts + `ShortcutsModal`, WAI-ARIA `LogQueryBar` combobox, modal `<dialog>` Sentinel agent drawer + collapsible uninstrumented columns, interactive zoomable `TopologyPanel` with bidirectional paging, multi-series/rate/stats `MetricExplorer` + Sentinel overview, cached threshold-aware `InfrastructureMetrics`, binary IEC `formatBytes`, consolidated `playwright.config.ts`, declared `postcss`, and fixed Node 22 portable `npm test` |
| Verification | `PASSED` for `npm run check`, `npm run build` (0 TS errors, 0 Vite warnings), `npm run check:ui-assets`, `node scripts/check-console-assets.mjs --dist --require-arabic` (20/20 local WOFF2 SHA-256 + OFL license + byte-identical dist), `node scripts/check-syntax.mjs`, `npm --prefix frontend run test` (`262/262` passed across 44 files including new `frontend-audit-remediation.test.mjs`), `node --test scripts/*.test.mjs` (`15/15` passed), `python3 scripts/generate-openapi.py --check`, `npm --prefix frontend audit` (0 vulnerabilities), and unified Playwright spec discovery (`582` tests across 15 files). `PARTIAL` overall: `go test ./...` for `backend/internal/platform/server.go`, `scripts/check-font-rendering.py` (`pango-view`), and live Playwright browser execution (`npm run test:ui`) could not execute in this sandbox because `go`, `pango-view`, and browser sockets are not installed |
| Qualification | `UNQUALIFIED` for installed live-browser, `go test`, and human operator/Arabic-speaker acceptance until run on a host with Go, PostgreSQL, Pango, and Chromium/Firefox/WebKit |
| Blocker | `NONE` for frontend source/build/unit/asset gates; external environment toolchain required for `go test`, Pango shaping verification, and live Playwright/axe runs |
| Evidence | [Frontend audit report](docs/reports/FRONTEND-AUDIT.md), [Typography documentation](docs/TYPOGRAPHY.md), [Font inventory & manifest](frontend/public/fonts/README.md), [Remediation test suite](frontend/tests/frontend-audit-remediation.test.mjs) |
| Next action | Run `go test ./...` in `backend/`, `python3 scripts/check-font-rendering.py`, and `npm run test:ui` (dark/light, LTR/RTL, 320px–3840px, axe-core) in a full CI/workstation environment |

## UI-TYPE-002 — enterprise operational typography — 16–17 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — shared Inter/JetBrains Mono scale across30 available destinations; aligned numerals/UTC/technical data; stable summary loading; named keyboard log/metric/address regions; scaled controls/detail layouts; focus/contrast corrections |
| Verification | `PASSED` for final frozen227-input build/typecheck,237 component tests/166 production-browser tests with zero failures/skips,29 font/license/packaging checks,420 real workstation/theme/100–200% observations/70 scans/48 focus checks/88 captures and peer11 flows/32 scans/native005. `PARTIAL` for full operational acceptance: eight main/four peer telemetry503 resource errors retained |
| Qualification | `UNQUALIFIED` for production/independent human acceptance; one actual host/one exercise alert/112 actual output logs do not qualify a dense fleet or busy queue;12 human worksheet tasks user-deferred |
| Blocker | `NONE` for frontend engineering. Separate VM cached evaluation-boundary/API503, representative workload and deferred human review limit qualification. Cairo fallback and existing bundle warning remain |
| Evidence | [Audit/report](docs/reports/ENTERPRISE-TYPOGRAPHY.md), [accessibility/worksheet](docs/reports/ENTERPRISE-TYPOGRAPHY-ACCESSIBILITY.md), [plan](docs/plans/ENTERPRISE-TYPOGRAPHY.md), [original captures](artifacts/typography-20261116/manifest.json), [final continuation aggregate](artifacts/typography-acceptance-20261117-manifest.json); earlier versions/failures preserved; actual startup0.083096 first/0.095355 repeat vs0.257907, without font/cache attribution |
| Next action | Preserve reviewed build/evidence; qualify the recorded telemetry query-contract fix within separately authorized scope; complete human worksheet later using representative permitted data. Owned lab stopped; no backend product/API/schema/dependency/migration or shared production operation by this task |


## OPS-BACKLOG-001 — operator/release backlog campaign — 16 November 2026

| Field | Current record |
| --- | --- |
| Implementation | `IN_PROGRESS` — Phase 0 registry complete; Phase 1 OIDC/ops-browser and paging-evidence qualification started. Full lines 592–629 remain open. |
| Verification | `NOT_RUN` for the campaign aggregate; prior IDENTITY-004 / INSTALLED-003 / paging-evidence fixture scopes stay as their own records |
| Qualification | `UNQUALIFIED` for GOV-001 / G0–G6 / production; disposable lab only when Phase 1 slices pass |
| Blocker | Named Sanad estate device/IdP/gateway/recipient versions still unsupplied for full G1; concurrent Sentinel/PITR dirty tree preserved and not modified by this campaign |
| Evidence | [campaign plan](docs/plans/ROADMAP-OPS-BACKLOG.md); prior [OIDC](docs/reports/OIDC-INSTALLED-ACCEPTANCE.md), [installed loop](docs/reports/ROADMAP-INSTALLED-LOOP.md) |
| Next action | Refresh disposable-lab G0 matrix rows; qualify installed OIDC/session on the operator ack→incident→close path; run `scripts/smoke-paging-evidence.mjs`; add URL history/reload/race tests and task-time evidence |

## SEN-RELEASE-001 — signed offline Debian lifecycle — 15 November 2026

- Implementation: `IMPLEMENTED` for ADR-029 signed build/verify/install/update/
  compatible retained rollback/uninstall and explicit interrupted-operation resume.
  Native build/installation inspection is read-only. Inert packages own only the
  executable/system unit; publisher, current bytes/database, state locks, canonical
  pending/history/cache and retained maximum-version fences preserve mutable state.
- Verification: `PASSED` for two actual development package builds/standalone
  verifications and final frozen15-test suite/zero skips, including seven reaped
  SIGKILLs, actual dpkg lock failure/resume, tamper/foreign signature/directive/
  script/unsafe state/database/cache/downgrade denials and opaque-byte/mode/inode
  preservation.570 Go race pass events/three packages and scoped vet pass; nine
  kernel/installed exclusions are explicit. No new frontend/full-API or production
  test was executed. Initial trust/cache/permission and real compressor ENOSPC
  failures remain retained; scratch propagation and directory/control validation
  corrections are in the final tool.
- Qualification: `PILOT_VALIDATED` only for Debian13/amd64/dpkg1.22.22 private
  non-root roots, actual native inspection and labelled opaque mutable fixtures.
  Enrollment/system-account commissioning, arbitrary dpkg/media interruption,
  publisher custody, supported estate/fleet/resources/SBOM/provenance and coordinated
  actual recovery remain `UNQUALIFIED`. Full Sentinel/platform stay
  `IN_PROGRESS / PARTIAL / UNQUALIFIED`; the full goal is active.
- Blocker: `NONE` for safe development. No PostgreSQL/native-state migration or
  production/local configuration/key/queue/process change. Owned test cases and
  child processes are cleaned up; signed evidence/private publisher labs are kept.
- Evidence: [report](docs/reports/SENTINEL-SIGNED-RELEASES.md),
  [runbook](docs/sentinel/RELEASES.md),
  [aggregate](artifacts/verification/sentinel-release-20261115/summary.json).
  Final source006509 non-cache identities/archives pin the verified tool/tests;
  package builds used source004 with the same native payload inputs. Concurrent
  OIDC/recovery/shared-source changes receive no inherited qualification.
- Next executable action: distinguish admission backpressure from source/read/
  integrity failure across native/backend/OpenAPI/console health contracts, then
  measure capture/ACK/drain and fairness with preserved originals in a disposable
  real-store lab. Read-only live evidence shows740 ACKs/736 captures in60s and−4
  queued events, same PID/executable,55,376kB RSS/37 threads and near-capacity queue.
  `input_unavailable` includes `ErrCapacity`; the labelled ClickHouse input was
  readable. Historical journal gaps remain separate. Do not loosen ACK durability
  or change the running revision5 mTLS profile. Remaining family/estate/fleet/full
  recovery/production gates remain active.

## SEN-TRANSPORT-032 / SEN-INSTALLED-001 — token/configuration/systemd acceptance — 15 November 2026

- Implementation: `IMPLEMENTED` for optional exclusive HTTPS-token transport,
  native/API/console governance, new-key activation proof, current-user journal
  selectors, shared trusted helpers and independent blank-output byte bounds.
  Installed runner now supports both modes and hardened transient user services;
  the least-privilege system unit/runbooks are prepared. Full Sentinel and signed
  distribution lifecycle remain `IN_PROGRESS`.
- Verification: `PASSED` in declared scopes:684 native/logcollector/CLI race
  pass events/10 explicit exclusions;130 Sentinel API/domain race events/17
  installed exclusions; two actual native/non-owner PostgreSQL17/schema30 labs,
  each four fresh/legacy mTLS/token cases/zero skips, one with hardened user
  services. Actual journal cursor/reopen preserves four originals/two stdout
  occurrences, and a separate actual system-manager read verifies exact values
  and monotonic uptime. Scoped vet, frontend type/build/217 tests, one mobile
  transport browser fixture, runner compilation/help and affected whitespace pass.
  `PARTIAL` overall:full API-contract test has22 passes/one unrelated dashboard
  route error; direct system-unit verification reports the uninstalled binary.
- Qualification: bounded `PILOT_VALIDATED` for actual native transport/configuration/
  PostgreSQL/user-manager/journal scopes. System-account installation, signed
  packages, installed operator identity/RLS, broad families/fleet/resources/estate/
  coordinated recovery and production remain `UNQUALIFIED`.
- Blocker: `NONE` for safe continued development. Initial `/tmp` compilation,
  browser working-directory, journal lifecycle/hash-roundtrip failures remain
  retained. No migration, new store/dependency, production operation or local
  configuration/key/queue/process change. Test-owned clusters/units are stopped.
- Evidence: [report](docs/reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md),
  [aggregate](artifacts/verification/sentinel-finish-20261115/summary.json),
  [token runbook](docs/sentinel/TOKEN-TRANSPORT.md),
  [systemd runbook](docs/sentinel/SYSTEMD.md); exact frozen installed sources and
  later read-only service test identities retain current/historical boundaries.
- Next executable action: investigate retained local revision5 backlog/source-gap/
  drain costs:388 ACKs versus390 captures in30s, queue9997→9999/10000 and two
  unavailable inputs. Preserve the live mTLS agent. Then finish ADR-029 signed
  Debian package verification/installation/update/compatible rollback/uninstall
  in disposable roots and remaining full-Sentinel acceptance gates.

## LOG-UI-001 — real log workspace and startup completion — 15 November 2026

- Implementation: `IMPLEMENTED` for the compact query/facet workspace, one refresh row, default 24-hour search, actual empty-state pivots, deterministic patterns, stacked/brushable severity volume, surrounding/session pivots and bounded stream/freeze into existing custody acquisition. Fixed retained-journal startup deadlines and internally contradictory multi-request histogram counts; lifetime parsing counters remain intact. Existing dashboard/native work is preserved.
- Verification: `PASSED` in declared scopes: frontend check/build and 210 component tests; 19 fixture log/operator browser tests; 77 top-level log library tests with an actual read-only local-store check; scoped journal/aggregate/pattern/tail races and Go vet; 15 local launcher/storage regressions. Real authenticated browser loaded 100 rows by default over 24 hours, one Refresh button and mobile reflow, without fixtures or mutations. The separate write-oriented real-store lab test skipped; earlier startup/socket/compile/harness failures are disclosed.
- Qualification: `PILOT_VALIDATED` only for existing read-only local API/VictoriaLogs/default-browser behavior. Installed stream/current-session/custody/capacity/host-loss/production remain `UNQUALIFIED`. No migration, key reset or production operation.
- Blocker: `NONE` for this increment. Native HTTPS per-agent tokens with optional mTLS remain unfinished; native certificate requirements are still enforced. Backlog parser coverage and governed dashboard/domain measurements retain their separate scope.
- Evidence: [completion report](docs/reports/LOG-OPERATOR-WORKSPACE.md), [plan](docs/plans/LOG-OPERATOR-WORKSPACE.md), [manifest](artifacts/verification/log-operator-workspace.json). Actual pre-fix 125,296 total/125,313 severity mismatch; fixed direct aggregate 128,348/128,348. The source's 893 parsing failures are cumulative, while the checked failed-parse interval returned zero. Counts are dated observations, not capacity qualification.
- Next action: the final existing host profile has loaded the fixed backend; authenticated search returned 145,049 events and aggregate total/severity both145,066. Keep one launcher running, then qualify installed stream/session and original custody; complete the separately authorized optional-token transport design/negative checks before altering certificate requirements.

## DASH-UI-001 — dashboard audit and available-data execution — 15 November 2026

- Implementation: `IMPLEMENTED` for the fixed dashboard directory, service/collection/response overviews, dedicated infrastructure metrics entry and audited UI fixes. Preserve the asset-page metric entry and all existing workflows. Command summaries now validate current workspace/site and metadata, distinguish unavailable from returned zero, disclose aging/connection state and refresh without requiring cursor changes. Wallboard focus, log/template reflow, fleet ARIA, training contrast and unknown platform values are corrected.
- Verification: `PASSED` for this frontend scope: TypeScript check/build exit0; 210 component tests/zero failures/skips; 77 fixture browser tests exit0; 29-destination audit with 28 permitted desktop/mobile screens and retention access fallback, dedicated 320px light/RTL, existing tablet/forced-color/reduced-motion and populated regressions. Catalogue regeneration/check preserves 309 IDs, 45 requirements and 44 acceptance references; links/diff checked. Normal video-mode browser prerequisites failed because ffmpeg is missing; audit uses screenshots/traces. Earlier 62/6, 68/5 and 74/3 browser and 209/1 component results stay disclosed in the report.
- Qualification: `UNQUALIFIED` for installed/production operation; UI fixture checks do not establish identity/RLS, actual collectors/stores, outage duration, SLA, capacity, HA or recovery. No API/schema migration, dependency or production operation.
- Blocker: `NONE` for this increment. Remaining domain dashboards require the real measurement/source contracts recorded in the audit; custom definitions/widgets remain UI-008/UI-009 work. UI-010 reconciled from obsolete missing text to partial, without closing its display-session acceptance.
- Evidence: [audit and execution report](docs/reports/DASHBOARD-UI-UX-AUDIT.md), [plan](docs/plans/DASHBOARD-UI-UX.md), [source/screenshot manifest](artifacts/dashboard-audit/manifest.json). Baseline `2e8ef8c`; existing concurrent log/Sentinel/operator work preserved. Node 24/system Chrome/localhost Vite. Production build retains the large-bundle warning (871.88kB minified/241.60kB gzip); performance follow-up recorded.
- Next action: installed current-site/revocation acceptance for the new views; then define governed widget/query budgets under UI-009 before persisted custom dashboard definitions under UI-008. This session executed the dashboard audit's available-data scope and did not start the unrelated platform roadmap.

Roadmap/code recheck: Implementation `IMPLEMENTED` — reconciled dashboard-related B/UI/INT/REP requirements against frontend/backend/OpenAPI/migrations; corrected ninth-mode navigation to eight primary modes under Command center, preserving all29 destinations. UI-007/UI-010 remain partial; UI-008/UI-009 and domain measurements remain missing/incomplete. Verification `PARTIAL` across added checks: type/build exit0,210 component tests/zero skips and78 browser fixture tests exit0 (56.3s), catalogue/link/diff checks pass; existing `check:ui-assets` fails in unchanged command-palette.css before font-integrity checks.157 pinned source inputs stayed unchanged during verification. Qualification `UNQUALIFIED` for installed/product operation; blocker `NONE` for this comparison/correction. Evidence: [crosswalk](docs/reports/DASHBOARD-UI-UX-AUDIT.md#roadmap-and-code-recheck--15-november-2026), [separate manifest](artifacts/dashboard-audit/roadmap-recheck-001/manifest.json); original77-test evidence preserved. Next: installed dashboard current-site/revocation acceptance; centralized-typography failure recorded in existing backlog; no unrelated roadmap implementation.


## ENG-002 / SEN-STORAGE-007 — approved configuration recovery — 15 November 2026

- Implementation: `IMPLEMENTED` for the ADR-028 signed native configuration/cache
  increment. Completed API negotiation/schema, exact legacy adoption, independent
  initial/replacement/recovery publication and renewal-before-apply cache continuity.
  Fresh selection keeps the enrollment floor; applied reporting and replacement
  remain monotonic. Unknown state and unrelated work are preserved.
- Verification: `PASSED` for frozen component scopes:790 native-library race
  events/nine named exclusions;128 Sentinel API/domain race events/16 installed
  exclusions;36 controlled/reaped SIGKILL boundaries/zero skips;14 actual kernel
  byte/inode ENOSPC cases/zero skips. Scoped vet/API/native builds, four parser
  negatives,23 API-contract tests and OpenAPI/diff/format/link checks pass. Captures
  exit0/no timeout/unchanged source, and the owned kernel container is absent.
- Qualification: `UNQUALIFIED` for installed SQL/stores, estate and production.
  Actual TLS/domain fixtures and kernel/overlay labs are component evidence only.
  Full SEN-STORAGE-007/ENG-002/Linux/platform remains `IN_PROGRESS / PARTIAL /
  UNQUALIFIED`; no migration, dependency/store/route or production change.
- Blocker: `NONE` for continued development. The reproduced renewal metadata/cache
  ordering bug is fixed. Retained failures: initial socket-denied regression/crash
  runs, pre-fix cache rejection and initial OpenAPI helper mismatch. Historical
  full-backend replay002 is `FAILED` (2172 pass/49 exclusions/six configuration-
  fixture failures; vet/build pass), not still running. Corrected fixtures/current
  configuration tests now pass in scoped captures; no new full-backend pass claimed.
- Evidence: [report](docs/reports/SENTINEL-APPROVED-CONFIGURATION.md),
  [plan](docs/plans/SENTINEL-APPROVED-CONFIGURATION.md),
  [source/result aggregate](artifacts/verification/sentinel-configuration-final-001.json).
  Go 1.26.10/Linux amd64, frozen exact sources/archives, private workspace scratch,
  component CA/activation fixtures and non-root network-disabled private tmpfs.
  Runner commands/modes and exact exclusions are retained in the report/aggregate.
- Next executable action: installed non-owner PostgreSQL/native-process signed
  desired/legacy configuration, applied high-water and renewal-before-apply restart
  acceptance. Then existing filesystem/estate/security/journald/systemd/fleet/
  resource/signed-release/Windows/macOS/coordinated actual original/key/SQL/VM/VL
  recovery gates; do not infer production readiness from this component increment.

## SENTINEL-LOCAL-001 — enrolled local API log collection — 15 November 2026

- Implementation: `IMPLEMENTED` — user selected AETHER ATLAS API logs only.
  Private development issuer/server TLS, a separate native original-storage key,
  retained endpoint identity, logs-only managed configuration and separate
  encrypted queues are configured in `.local/sentinel-dev`. The ordinary
  launcher mirrors actual API stdout/stderr into a private bounded 64 MiB
  append-only source file and owns the enrolled Sentinel process. Existing local
  Telegraf host asset, PostgreSQL, VictoriaLogs and login credentials are reused.
  No system/authentication logs, OS service, LAN listener or new migration added.
- Verification: `PASSED` — 13 focused storage/native-profile/process tests,
  actual preflight API/daemon builds and native configuration/PKI validation;
  two successful ordinary local start/enrollment/restart runs; 10 final actual
  service checks. These verify TLS1.3/issuer/loopback SAN, client-cert and unknown
  issuer denials, distinct test-account approval and requester self-approval
  denial, applied config/current log heartbeat, real API startup events from both
  launches, exact protected smoke originals, same marker IDs/count1 after restart,
  drained queue, preserved identity/applied config/queue keys and existing
  credentials, private files and another-workspace search exclusion.
- Qualification: `PILOT_VALIDATED` for this local development API-log path only.
  The existing operator and reviewer are development test identities; this is
  not independent human production approval. No browser, fleet/OS distribution,
  sustained capacity, power/host loss, signed package or coordinated store/key
  recovery qualification is implied.
- Blocker: `NONE` within the requested local scope. The first final-check attempts
  decoded a binary queue key as UTF-8 and failed; the verifier was corrected to
  read that key as bytes, and source-matched final verification passed. Both
  initial/final service loops ran without changing backend authorization.
- Evidence: [local runbook](docs/sentinel/LOCAL-API-LOGS.md),
  [bounded plan](docs/plans/LOCAL-SENTINEL-API-LOGS.md),
  [first delivery](artifacts/verification/local-sentinel-api-logs-first.json),
  [post-restart delivery](artifacts/verification/local-sentinel-api-logs.json),
  [final verification/source and binary hashes](artifacts/verification/local-sentinel-api-logs-verification.json).
  Commands: `python3 scripts/configure-local-sentinel.py` (exit0),
  `python3 scripts/configure-local-sentinel.py --connect` twice (exit0),
  `python3 scripts/configure-local-sentinel.py --verify` (10 checks, exit0),
  `node --test --test-isolation=none scripts/local-sentinel.test.mjs
  scripts/local-logs.test.mjs scripts/dev-processes.test.mjs` (13 passed/0 skipped).
  Final census:12 source events, including actual startup logs and two explicitly
  labeled development smoke markers; queue events0. IDs: agent
  `eb00e2f4-9df9-4b0e-b1e8-702456c11ac5`, source
  `2de7e167-1167-4987-8755-d6e0894a0544`, existing asset
  `ae058462-e108-4fb5-80a6-2d18cd26a17b`, Core network/Local host.
  Normal launcher/API/Sentinel/store output is retained privately in
  `.local/sentinel-dev/launcher.log`; keys/tokens are never printed.
- Next action: open the already-running console at `http://127.0.0.1:9258`,
  inspect native **debian** under Integrations and its source under Log Intelligence.
  Future `make dev` resumes the same profile after stopping the current launcher;
  run one launcher at a time. API log archival, independent key custody and the
  existing production gates remain separately scoped future work.

### SENTINEL-LOCAL-001 startup follow-up — 20 November 2026

- Implementation: `IMPLEMENTED` for the requested local Sentinel activation.
  Current runtime had no Sentinel/log-store profile and an empty host inventory;
  the retained Telegraf asset reference returned404. Prepared private profiles,
  reused the retained VictoriaLogs1.54.0 executable, registered the actual
  `debian` host under an explicitly development inventory connector, and enrolled
  the logs-only endpoint with the existing two development accounts. Historical
  Telegraf state remains untouched. The ordinary development launcher owns
  Sentinel PID397906, API397840 and VictoriaLogs397830; launcher PID397583.
- Verification: `PASSED` for actual native/API preflight builds, configuration/PKI
  validation, enrollment, searchable exact verification-marker original, process
  checks and current authenticated heartbeat: active agent, applied revision1,
  available API-log input, captured3/acknowledged3/queue0. Console visibility is
  `PARTIAL`: default search returns1 while direct authenticated event reads
  confirm3 stored originals/indexed events. Both startup events have
  `timestamp_status=future_skew`: source UTC inference parsed local04:17:52 as
  04:17:52Z despite receipt at02:17:53Z; the time window excludes them.
- Qualification: `UNQUALIFIED` for broader installed/production, host-system logs,
  sustained collection or recovery. This activation checks local API logs only;
  the one verification marker is labeled development data. No migration or
  product-source modification was made.
- Blocker: `NONE` for startup; local-time/default-UTC mismatch remains an open
  visibility defect. Initial standard connect stopped safely on missing asset404;
  a diagnostic future-window search returned400 because future windows are bounded.
  Neither failure was bypassed; direct authorized event reads established clocks.
- Evidence: [startup and event clocks](artifacts/verification/local-sentinel-start-20261120.json),
  [delivery](artifacts/verification/local-sentinel-api-logs.json), private
  `.local/sentinel-dev/activate-local-agent.py`, configuration/identity/logs and
  `.local/sentinel-dev/host-registration.json`. Revision73adc0176e9850eb171c304eb193f2a74ce76612
  plus preserved concurrent changes; native SHA256
  `4f91b37cf7334d864aa249bfc6035540d08805a7c6ffb0f924d70d0fbf397365`.
  Preparation, local-log setup, activation and final `--status` exited0;
  API `/health/live` reportsok. Agent240ace36-cb9e-43b7-818c-cf62501b34d4,
  asset00ea5f16-900b-4f46-bc80-e456030a6ef9,
  source0f805284-bdbe-47fe-8e8e-797fbd709ff6. Historical15November evidence above
  retains its separate scope; missing local runtime was not described as recovered.
- Next action: correct API-log timezone interpretation and define an authorized
  repair for retained event timestamps without replacing original bytes. Until
  then the two startup events fall outside current-time searches; Sentinel stays
  running at `http://127.0.0.1:9258` with TLS receiver127.0.0.1:9443.

## SENTINEL-LOCAL-002 — default host logs and retained installation history — 20 November 2026

- Implementation: `IMPLEMENTED` for expanded approved default scope, exact finite
  staging, source timezone correction and verified encrypted history preservation;
  `IN_PROGRESS` for complete51-snapshot finite import.25 host/application files,
  the existing API file and an explicit whole live journal stay enabled while
  historical inputs use remaining32-input slots. Previous identity/keys/queues/
  stores and concurrent product changes are preserved. No migration/new API.
- Verification: `PASSED` for five Python host-history tests and12 Node retained
  log/profile tests, zero skips; actual revised approvals/application, source
  timezone/current API startup visibility, exact sampled June installer original
  and historical search, copy hashes and independently decrypted archive.
  All six installer files reached their durable capture checkpoints (27,728
  source lines); final May31–June2 search10,050 events. `PARTIAL` for complete
  retained-history capture/receipt/index reconciliation; native10,000-event queue
  pressure remains measured, and the finite controller continues running.
- Qualification: bounded `PILOT_VALIDATED` for this actual local observed workflow
  and archive verification only; full historical searchable capacity, fleet,
  sustained operation, coordinated restore and production remain `UNQUALIFIED`.
- Blocker: `NONE` for selected-file access/default activation/finite continuation.
  Initial sudo/password failures were resolved by actual system-dialog
  authentication: ACL helper exit0/60files, recheck zero unreadable files/denied
  directories. Full older journal/ClickHouse indexing exceeds the existing
  one-million-original bound; encrypted archives are not searchable import.
  The old controller exited143 during a deliberate controller-only refresh;
  running services/queues remained intact and checkpoints resumed.
- Evidence: [report](docs/reports/LOCAL-HOST-LOGS-20261120.md),
  [actual scope/original/checkpoints](artifacts/verification/local-host-logs-20261120.json),
  [journal archive](artifacts/verification/local-host-journal-20261120.json),
  [source identities](artifacts/verification/local-host-logs-20261120-sources.json).
  New home storage `host-logs-20261120` keeps prior copies separate.51 finite
  snapshots plus six verified large-file archives/906,858,649 source bytes.
  Whole older journal export7,053,239 records/8,685,033,821bytes, encrypted gzip
  825,336,615bytes, exact decryption/count/hash verified/exit0. Recorded approved
  revision9; same enrolled agent240ace36-cb9e-43b7-818c-cf62501b34d4. Subsequent
  retained import continues in detached controller PID579111, with private
  append-only `.local/sentinel-dev/host-import.log`; revision8 keeps the current
  scopes active and33 finite snapshots remain pending at that observation.
- Next action: monitor the already-running finite import and reconcile actual
  receipt/index completion. Keep current capture and retained archives; larger
  searchable-history capacity requires a separately justified storage decision.

## LOG-LOCAL-001 — local log store and protected spool — 14 November 2026

- Implementation: `IMPLEMENTED` — `.local/logs-dev` contains retained private
  credentials, the existing storage-key format, a 1 GiB encrypted-spool runtime
  configuration and a local copy of VictoriaLogs v1.54.0. The development
  launcher starts the authenticated loopback store and loads this configuration
  on subsequent runs. No sources, synthetic log events or migration added.
- Verification: `PASSED` for eight configuration/security/process tests and seven
  actual local-service checks: authenticated health, exact empty search/analytics,
  unauthenticated API denial, missing/wrong backend-password denial, unchanged
  retained keys/login credentials and private file/directory permissions.
  The final ordinary launcher compiled and started the API and Vite successfully.
- Qualification: `PILOT_VALIDATED` only for local development storage configuration
  and the real empty-store API loop. Ingestion, source coverage, power/host loss,
  coordinated backup/restore, throughput and production remain `UNQUALIFIED`.
- Blocker: `NONE` within this configuration scope. The first activation failed
  because concurrent backend edits temporarily registered `alertRuleHealth`
  before its handler existed. Once the handler appeared, ordinary startup passed;
  no unrelated backend code was changed or bypassed. A read-only attempt during
  another concurrent restart found the API unavailable; the final start/check passed.
- Evidence: [actual local-service report](artifacts/verification/local-log-store-configuration.json),
  [deployment guide](docs/log-intelligence/DEPLOYMENT.md), retained private startup
  output `.local/logs-dev/dev.log`; source hashes and permissions in the report.
  Executed `node scripts/configure-local-logs.mjs --victorialogs-bin
  /tmp/aether-victoria-logs-v1.54.0/victoria-logs-prod` twice (exit0, retained reuse),
  `node --test --test-isolation=none scripts/local-logs.test.mjs
  scripts/dev-processes.test.mjs` (8 passed/0 skipped), syntax checks and the
  approved `python3 /tmp/noc-activate-local-logs.py --start` (7 checks, exit0).
  The disposable security fixtures do not provide backend qualification.
- Next action: this task is complete. Reload **Log Intelligence**, then enroll
  and independently approve an intended real source through the existing workflow.
  Independent storage-key custody and coordinated recovery retain their own gates.

15 November duplicate-start follow-up:

- Implementation: `IMPLEMENTED` — development startup checks configured
  log/API/console loopback ports before building or starting any services and
  gives an explicit existing-launcher message. The store's exclusive lock is
  retained; simultaneous-launch races still rely on that authoritative lock.
- Verification: `PASSED` — nine focused configuration/process tests, including
  a real occupied-port denial that preserves the existing listener and allows
  a retry after release. The first sandbox run failed that test with socket
  `EPERM`; the permitted-host run passed9/0 skipped. Actual second
  `node scripts/dev.mjs` exited1 with the new message before storage startup;
  replacement API/protected-spool health passed and keys/login credentials
  matched the initial configuration report.
- Qualification: `PILOT_VALIDATED` for the declared local development startup
  and existing-service checks only; ingestion/recovery/production gates unchanged.
- Blocker: `NONE`. The recorded background launcher3101023 had already exited;
  replacement3162214 was preserved and verified healthy. No replacement/user
  process or retained storage lock/data was removed.
- Evidence: [handoff/status report](artifacts/verification/local-log-store-handoff.json),
  source hashes and commands retained there; actual duplicate-start output and
  `node --test --test-isolation=none scripts/dev-processes.test.mjs
  scripts/local-logs.test.mjs` (9 passed, exit0), scoped syntax/document/diff checks.
- Next action: keep the current development terminal running and open the
  console at `http://127.0.0.1:9258`; enroll/review an intended real log source.
  Stop that launcher with Ctrl+C before running another `make dev`.

20 November startup-output explanation:

- Implementation: `IMPLEMENTED` — source inspection/explanation only; no runtime
  changes. `make dev` invokes the root npm launcher, which resumes configured
  VictoriaLogs with inherited terminal output. The pasted info messages show
  successful storage opening/authenticated readiness, not an error. The logged
  password value `secret` is redaction; the launcher supplies a private file.
- Verification: `PASSED` for inspection of `Makefile`, `package.json`,
  `scripts/dev.mjs`, `scripts/local-logs.mjs`, `scripts/local-sentinel.mjs` and the
  journal startup contract. API readiness precedes Sentinel/frontend startup;
  local retained-journal validation defaults to300 seconds and API waiting to330.
  Live health/timing for the pasted invocation `NOT_RUN`; no test suites run.
- Qualification: `NOT_APPLICABLE` for this explanation; no new runtime claim.
- Blocker: `NONE` for explanation. Later retained API-log database-socket and
  duplicate9443-listener failures are separate observations; they do not establish
  the cause of the pasted05:19 startup. No services/data/credentials changed.
- Next action: if startup stalls beyond its readiness window, inspect that
  invocation's API error and health response before choosing a repair.

## SEC503 — real-store localhost qualification — 14 November 2026

- Implementation: `IMPLEMENTED` — real-store/browser runner, capture-clock
  normalization and audited missing-network-index repair on authenticated exact
  replay; existing receipts/originals/worker and APIs reused. No SEC503 migration.
- Verification: `PASSED` for the final actual PostgreSQL17/schema28/VictoriaLogs
  metadata/crash/replay/console pilot, compatibility pilot,50 focused and242
  library passing race test events, scoped Go vet, two evidence-parser tests and
  built console assets. Four focused and one library installed-path skips retain
  their declared scope; both network installed scenarios execute separately.
  Seven real-API browser checks run across approved/revoked sessions.
- Qualification: `PILOT_VALIDATED` for offline native metadata → authenticated
  HTTPS → encrypted originals/non-owner PostgreSQL → actual VictoriaLogs search
  and built console. Human exercises, production sensors/identity/capacity and
  complete index census/multi-store recovery remain `UNQUALIFIED`.
- Blocker: `NONE` for technical localhost scope. Human acceptance needs an
  operator's completed answers and a named independent reviewer; neither was
  supplied. A blank packet is prepared, not scored as human qualification.
- Evidence: [report](docs/reports/SEC503-REAL-STORE.md),
  [final summary/source hashes](artifacts/verification/sec503-real-store-summary.json),
  [actual pilot](artifacts/verification/sec503-real-store-live-final.json),
  [operator handoff](artifacts/verification/sec503-real-store-operator/HANDOFF.md).
  Two real index crashes include controlled loss and replay repair of33 copies.
  Source/frontend/browser/index identities unchanged; cleanup complete; no pages.
  Earlier failed runs remain retained. All11 declared changed Go/script paths
  matched the shared tree at summary capture; broader concurrent native changes
  are outside this qualification. Source/native archives are locally retained.
- Next action: operator completes the13-question worksheet and retains scored
  answers with independently reviewed acceptance. The four named Elastic PNGs
  were visually checked again; [assessment](docs/reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md)
  and [existing backlog](MISSING_FEATURE_TASKS.md#operator-refinements-from-the-supplied-elastic-screens)
  record fields/query-histogram, rule-health, fleet-grid and incident-template
  extensions. This review does not start a UI redesign or unrelated roadmap.

15 November2026 acceptance-packet readiness recheck:

- Implementation: `IMPLEMENTED` for the existing prepared worksheet/handoff.
- Verification: `PASSED` for read-only checks of all13 blank answer fields,
  pending reviewer fields, matching dataset/pilot template hashes and all six
  retained source/result/archive pins. No answers or score report generated.
- Qualification: `NOT_APPLICABLE` for packet preparation; human acceptance
  remains pending and product qualification retains the earlier bounded scope.
- Blocker: completed operator answers and two different operator/reviewer
  identities have not been supplied. Evidence: [readiness checks and packet hashes](artifacts/verification/sec503-operator-readiness.json).
- Next executable action: complete the existing worksheet, score the submitted
  answers with the HANDOFF command, then retain a distinct reviewer's hash-bound
  acceptance. No application tests or service changes for this read-only recheck.

15 November2026 guided operator-entry follow-up:

- Implementation: `IMPLEMENTED` — existing `scripts/sec503-exercises.py
  --interactive` now prompts for a self-reported operator name and13 typed
  answers using the retained localhost packet. Unknowns remain null; decimal
  counters remain strings; no answer is generated. Private exclusive output
  creates answers, score and a dataset/answer/score-bound pending review draft.
  Existing manual scoring remains available; existing files are preserved.
- Verification: `PASSED` — seven actual CLI regressions/zero skips cover exact
  values, wrong/unsafe/unknown answers, EOF without writes, preexisting/aliased
  outputs, invalid input, mismatched/completed review templates, one-command
  defaults and manual malformed-list handling. Retained native dataset with
  the blank answer template scores0/13 in a disposable directory; original
  packet hashes remain unchanged. This is labeled fixture/tooling evidence.
- Qualification: `NOT_APPLICABLE` for exercise-entry tooling; human acceptance
  remains pending. Self-reported identity does not authenticate a reviewer.
- Blocker: `NONE` for the guide. Human answers and an independent completed
  review remain required. No backend/service/schema/dependency change.
- Evidence: [guide and limitations](docs/LOCAL_SEC503_PILOT.md#guided-operator-entry),
  [commands, seven checks and source/packet hashes](artifacts/verification/sec503-guided-entry.json).
- Next executable action: run `python3 scripts/sec503-exercises.py --interactive`
  yourself, then have a different reviewer complete the pending hash-bound review.

## SEC503 — localhost network investigation increment — 14 November 2026

- Implementation: `IMPLEMENTED` for the user-approved shared asset/time cockpit,
  reviewed IPFIX observation mappings, offline Zeek/Suricata metadata, owned
  finding lifecycle, coverage disclosures, advisory record-size baselines and
  original scored exercises. No packet database, AI feature or new migration.
- Verification: `PASSED` for complete backend regressions, frontend typing/build
  and 162 tests, six hydrated network browser checks, and the installed native
  metadata pilot. API/schema checks ran 70 tests: 69 passed, one standalone RLS
  check skipped; installed non-owner PostgreSQL current-authority revocation is
  separately exercised. Race/static outcomes are recorded in the verification
  summary: complete Go vet and focused platform/network/flow/log-receipt race tests passed at their executed snapshots.
- Qualification: `PILOT_VALIDATED` for original offline native metadata → HTTPS
  → encrypted canonical originals/PostgreSQL receipts → owned incident workflow.
  Production sensor visibility/loss, exporter model/firmware, continuous service
  packaging, VictoriaLogs indexing, retention/capacity and human commissioning
  remain `UNQUALIFIED`.
- Evidence: [runbook](docs/LOCAL_SEC503_PILOT.md),
  [source-bound verification summary](artifacts/verification/sec503-network-final.json),
  [installed proof](artifacts/verification/network-metadata-installed-final.json),
  [native manifest](artifacts/verification/network-native-pilot-final/manifest.json),
  [browser checks](artifacts/verification/network-browser/evidence.json),
  [original worksheet](artifacts/verification/network-operator-exercises-final/worksheet.md).
  Earlier failed adapter/fixture/scratch runs remain retained and are superseded
  only for this matching pilot scope. The current full platform goal is separate.
- Blocker: `NONE` within the delivered localhost/offline scope.
- Next action: run the original worksheet with an operator and retain their
  scored review. Real estate commissioning requires named observation points,
  exporter model/firmware and independent human reviewers; none are inferred.

## ENG-002 — full platform implementation

14 November 2026. Active user goal: **build the entire project**, with delegated agents explicitly authorized. The [full build plan](docs/plans/FULL-PLATFORM-BUILD.md) preserves the charter's 43 capability areas, existing active requirements/catalogue IDs, integration/release gates and native [SENTINEL scope](docs/AETHER_SENTINEL_AUDIT.md). ADR-011 excludes historical AI product work; implemented increments do not close the complete goal.

| Field | Current record |
| --- | --- |
| Implementation | `IN_PROGRESS` — recovery integrity fixes, native Linux core and approved discovery integration underway; complete platform remains unfinished |
| Verification | `PARTIAL` — backend suite passed after schema25 synchronization; frontend typing, 147 frontend tests and production bundle passed; Python suite ran359 with121 skips, so installed dependencies remain unverified |
| Qualification | `UNQUALIFIED` — no enterprise/pilot/production certification from these component checks |
| Blocker | No general implementation blocker. Installed estate/identity/paging/distribution/HA acceptance still needs its declared environments and evidence. |
| Evidence | [Build plan](docs/plans/FULL-PLATFORM-BUILD.md), [native core record](docs/sentinel/verification.json), [recovery contract](docs/RECOVERY_SCHEMA_COMPATIBILITY.md); current run logs under `/tmp/noc-atlas-*` pending final source-bound artifact |
| Next action | Complete disposable PostgreSQL migration/recovery/discovery proof, finish scan exclusions/rate control, then integrate enrolled native mTLS/queue/receipts/configuration and continue remaining capability work. |

Current boundaries: root integrates shared routes, navigation, runtime grants and authoritative records. Agents own recovery/dbschema, native SENTINEL package/CLI, and discovery engine/handlers/component. Other active flow/log work is preserved and coordinated before shared edits. Schema25 discovery migration and recovery bridge must remain coherent; baseline failures during the24→25 source transition were fixed rather than skipped.

The native core now observes actual Linux CPU/load/memory/swap/disk/network/filesystem state with strict YAML, exact decimal values, reset/gap semantics and bounded lifecycle. Its local CLI is explicitly unenrolled; transport, central management, complete collector families and signed installed packages remain required. Discovery now has real separately approved probes and inventory staging via existing workflows; SNMP/link topology and supported-estate qualification remain incomplete.

## ENG-001 — principal engineering guidance adoption

14 November 2026. Adopt the [repository instructions](AGENTS.md), [full charter](docs/PRINCIPAL-ENGINEER-SPEC.md) and [project-status index](docs/PROJECT-STATUS.md), adapted to the actual React/Go/PostgreSQL and existing telemetry/log architecture. [ADR-011](docs/ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) retires prior AI scope; F-030/B-39/AUT-011/AUT-012 remain historical IDs, excluded from implementation. Existing task and generated catalogue contracts remain authoritative and unchanged.

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — guidance, policy and active-document reconciliation |
| Verification | `PASSED` — scoped local links/ADR anchors, command declarations, task fields, AI policy, catalogue consistency and whitespace; application checks not run |
| Qualification | `NOT_APPLICABLE` — documentation-only task; no product/release gate closes |
| Blocker | `NONE` |
| Evidence | [Adoption report](docs/reports/PRINCIPAL-ENGINEER-ADOPTION.md); baseline HEAD `2858aeb` plus existing working-tree changes; no runtime change or migration |
| Next action | ENG-001 is complete within its documentation scope. For the next user-authorized audit/roadmap task, reconcile current migration/runtime/recovery and log/flow source with older records before selecting a fix. |

This entry introduces independent task fields for new/materially updated work. Legacy checkboxes retain their declared source/artifact meaning. Read older roadmap/audit material with the current AI-free policy and current source; this adoption does not certify prior test claims or launch unrelated backlog implementation.

## ENG-003 — Elastic and SENTINEL reference assessment

14 November 2026. Assess useful patterns from the supplied Elastic screenshots, master enterprise specification and SENTINEL enhancement list. Embedded implementation instructions in reference material do not expand this assessment into full-platform execution. Existing ENG-002 implementation work and user changes remain preserved.

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — source-informed reference comparison and dependency-based recommendations; no product implementation in this increment |
| Verification | `PASSED` — new report local links, assessment policy consistency and scoped documentation diff/whitespace; application and installed checks not run |
| Qualification | `NOT_APPLICABLE` — non-product assessment; no existing capability or release gate closes |
| Blocker | `NONE` |
| Evidence | [Reference review](docs/reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md), supplied images/text and selected source SHA-256 identities; initial HEAD `2858aeb`, later capture `df42849f252b6081b79655ec3562239b7687a27e` plus existing evolving working tree |
| Next action | Assessment complete. Candidate implementation: qualify the enrolled Linux sender/central receipt/query path and certificate/replay boundaries; for a selected UI increment, extend existing Log Explorer fields/columns and query-bound histogram. |

Use Elastic's search/filter/time, infrastructure grid, rule-health and incident presentation patterns within existing workflows. Retain the master specification's AI-free, evidence-based integration requirements; correct Svelte, competing task records and automatic technology adoption. Extend existing SENTINEL enrollment/queue/configuration source before advanced collectors; distinguish source presence, component evidence and installed qualification. Recommendations do not change catalogue priorities, create a second case system, or introduce Elastic/AI dependencies.

## ENG-004 — professional README

14 November 2026. Rewrite the repository entry point for operators, evaluators and developers, preserving AETHER ATLAS branding and the AI-free product contract. Describe the actual Go/React/PostgreSQL/telemetry architecture, current capability foundations, native SENTINEL, local development, isolated commissioning, security/recovery boundaries, verification commands and curated documentation navigation.

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — [README.md](README.md) rewritten; no application, dependency or migration change |
| Verification | `PASSED` — 73 local links/anchors, five shell blocks checked with `bash -n`, eight Makefile targets, package/toolchain/development/Compose declarations, policy consistency and documentation whitespace/diff |
| Qualification | `NOT_APPLICABLE` — documentation-only; application, installed service and production qualification were not executed |
| Blocker | `NONE` |
| Evidence | HEAD `e7560c6964f07715a82c45b949500ebf7c3857d5` plus existing changes; README SHA-256 before `e78d6c509db49b1a3346c8687a7b0614186f781c565dae38be1c970dccac98ad`, after `5ec1e8e9db9a591ce537b7f96697238fc1a3c1d0bcbb5e1a9ee7a8d35d93500e`; bounded `python3 -` documentation checker and `git diff --check -- README.md task.md docs/BUILD_STATUS.md MISSING_FEATURE_TASKS.md`, exit 0 |
| Next action | README task complete. Maintain the entry point when contracts change; separate documentation/licensing follow-ups are recorded in [the existing backlog](MISSING_FEATURE_TASKS.md#documentation-and-licensing-follow-ups). |

Corrected stale current-schema and blanket verification statements by linking the authoritative schema declaration and scoped evidence. Distinguished development fixtures from installed OIDC, base Compose services from separately configured collectors/stores, and workload targets from measured capacity. The initial link checker failed on an absent log deployment page; the README now links the existing ingestion guide and the final checker passed. Existing subsystem deployment references and the unspecified repository-wide license are recorded for separate follow-up; no license was selected or missing product functionality represented as shipped.

## ENG-002 increment — enrolled native log forwarding

14 November 2026. Continue the authorized Sentinel implementation by integrating existing Linux log collection/outbox with native approved configuration, enrollment identity, mTLS, protected originals/receipts and VictoriaLogs. [Report and gap map](docs/reports/SENTINEL-ENROLLED-LOGS.md), [operation/recovery contract](docs/sentinel/LOGS.md) and [ADR refinement](docs/decisions/SENTINEL_ENROLLED_LOGS.md) retain the exact scope.

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — bounded managed file/journal scopes, endpoint log queue, immutable native/config provenance, native forwarding/per-item acknowledgments, authority fences and separate log heartbeat health; full Sentinel release remains `IN_PROGRESS` |
| Verification | `PASSED` — source002 actual native child/mTLS/non-owner PostgreSQL27/VictoriaLogs crash/lost-reply/replay/isolation pilot; scoped race checks344 library/CLI and68 platform passing test events;26 Python/API checks; vet/four executable builds exit0;58 local documentation links,15 artifact pins,1,342 API references and the managed-log YAML example checked with no errors, affected whitespace check exit0. Four external skipped tests and earlier failed/timeout attempts are itemized and excluded. |
| Qualification | `PILOT_VALIDATED` — controlled enrolled file-forwarding/original/receipt/index path only; full Linux release `UNQUALIFIED`, no installed service/production commissioning |
| Blocker | `NONE` for this slice. Broader release depends on renewal, native storage/fleet/security/source/OS/resource qualification and signed packaging/updates. |
| Evidence | Source002 and auxiliary API/source002 archives, summary and exact artifact SHA-256 pins in the report; original working HEAD `a197551`, concurrent shared commit `8a33c26` preserved. All23 slice Go files matched final archive at summary capture; other source drift is itemized. No log-slice migration or production operation. |
| Next action | Implement certificate renewal/current-fingerprint history with immutable queued provenance and same-agent replay, then qualify expired/revoked/renewed native identities. |

Final supplemental review also corrected the outer256-KiB versus handler1-MiB log body-limit mismatch. Source003 passes the actual large-body mTLS/native subset (eight race test events) and repeat real-store crash/replay, clean exits and cleanup; a concurrent CLI diagnostic delta passes seven race test events. Supplement/source/artifact pins are retained in the report; source002 broad results remain scoped to their archive.

This increment completes the enrolled log-forwarding slice. It does not certify all required collectors, actual native journald/audit security-source mappings, performance targets, HTTP/2/failover/compression, full-disk/host-loss, signed packages or the complete latest shared tree. Native log-health API/storage exists; detailed central health rendering remains follow-up.

## Previous implementation and audit records

14 November audit: use the [current project gap audit](docs/PROJECT_GAP_AUDIT.md) for closure order. Current-schema backup/recovery has a [Go/SQL compatibility blocker](docs/RECOVERY_SCHEMA_COMPATIBILITY.md); it remains implementation work before live restore qualification. No release gate is closed by this documentation review.

Latest increment: 14 November 2026. Optional approved [monotonic counter rates](docs/METRIC_COUNTER_RATES.md) now use exact uint64 baselines and rational threshold decisions in the shared live/backtest engine, preserve exact evidence, show null unobserved intervals and support guided scale authoring. Consolidated verification is pending (`artifacts/verification/counter-rates-021.json`); [scoped browser evidence](artifacts/verification/counter-rates-browser-021.json). No dependency or migration is introduced; real source units/device semantics, installed qualification and the full roadmap remain open.

**Infrastructure Intelligence Platform**  
**See Everything. Understand Everything. Control Everything.**

Updated: 14 November 2026 · Implementation version 0.1.0 · Database migrations present through 021; installed qualification remains open.

Latest increment: 14 November 2026. Declared telemetry workload: the offline `nocctl telemetry-workload` command now computes exact declared live/retry costs, retained series, synchronized first bursts, conservative outage WAL growth, shared-filesystem headroom and conditional recovery after ongoing arrivals. [Model and acceptance](docs/TELEMETRY_WORKLOAD_MODEL.md), [verification](artifacts/verification/telemetry-workload-021.json). Go race/admission interoperability and actual CLI denial/export/exit checks pass. This is a planning model, not measured capacity or quota enforcement; TEL-005/TEL-020 remain partial, DEP-019 remains missing, and G1/G4/release approval remain open. No dependency, migration or architecture change is introduced.

Previous increment: 14 November 2026. Managed collector storage guard: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](docs/COLLECTOR_STORAGE_GUARD.md), [verification](artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

Previous increment: 14 November 2026. Monitoring-loop evidence integrity: the existing controlled-component runner now rejects empty or disconnected stages, binds current run/source/executable identities, validates original accepted ingress and independently checks replay admission debits. Source/race, Python adversarial/process and standalone PostgreSQL profile checks pass; the live scenario remains unexecuted. [Acceptance contract](docs/MONITORING_LOOP_ACCEPTANCE.md), [verification](artifacts/verification/monitoring-loop-evidence-021.json). GOV-001/G1, real pgx/RLS/device/recipient/recovery and release approval remain open. No dependency, migration or architecture change is introduced.

Previous increment: 13 November 2026. Telemetry admission reliability: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](docs/TELEMETRY_ADMISSION.md), [verification](artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

Previous increment: 13 November 2026. Historical numeric-policy preview/backtest now shares live sampled and gap state machines, preserving exact raw int64 history and receipt clocks. Current-bound read-only API/editor results distinguish rejected ingress, ignored/rejected/accepted values, separate threshold/gap cycles, complete totals and bounded chart/events. No operational records are written; source truth and ideal scheduling assumptions remain explicit. [Runbook](docs/NUMERIC_POLICY_BACKTEST.md), [verification](artifacts/verification/numeric-backtest-021.json). Native browser, installed/live commissioning, operational qualification and the full roadmap remain open. No database migration is introduced by this increment.

Previous increment: 13 November 2026. Guided numeric-policy editor now supports exact series identity, inclusive thresholds/hysteresis, explicit sampled delays/freshness and independent missing-value alarms. Current-source structural validation binds exact input/canonical hashes without operational writes; proposal and independent approval remain separate. [Runbook](docs/METRIC_CONDITIONS.md), [verification](artifacts/verification/numeric-policy-editor-020.json). Historical preview/backtest is now supplied by the later simulation increment; browser/live commissioning and the full roadmap remain open.

Previous increment: 13 November 2026. Collector backout console now supports exact original/current plan upload, independent approval, inspected operator completion reports and independent expired-claim review. Retained scope/provenance/Go-hash checks and stale draft/submission fences preserve both admission and restart fences. [Runbook](docs/COLLECTOR_BACKOUT.md), [verification](artifacts/verification/collector-backout-console-020.json). Browser/live authority, postbackout restart, expired approval/source renewal, custody/holds and the full roadmap remain open.

Previous increment: 13 November 2026. Paging evidence now connects current/retired deliveries and bounded retained claim/result/callback history to alert and incident investigations. Both-endpoint authority, query-bound continuation and obsolete-request fences preserve uncertainty; failed requests no longer fabricate gateway acceptance from delivery callbacks. [Runbook](docs/PAGING_EVIDENCE.md), [verification](artifacts/verification/paging-evidence-020.json). Live/browser/recipient/enterprise qualification and the full roadmap remain open.

Previous increment: 13 November 2026. Controlled monitoring-loop acceptance is prepared for real Telegraf/HTTPS/PostgreSQL/VictoriaMetrics, worker paging, explicit callbacks, incident response and separately assessed recovery. The runner rejects skips/incomplete evidence and preserves prior records. Only compilation, harness guards and related regressions are verified here; sockets and disposable services are unavailable. [Runbook](docs/MONITORING_LOOP_ACCEPTANCE.md), [verification](artifacts/verification/monitoring-loop-harness-020.json). GOV-001/G1 and production readiness remain unqualified.

Previous increment: 13 November 2026. Expired consumed-backout review/retry now retains complete original source/claim/review history and signs exact local evidence into a fresh replacement source. The host rechecks the unchanged original/current layout before claim/exchange while preserving both spools and the permanent release block. [Runbook](docs/COLLECTOR_BACKOUT.md), [evidence](artifacts/verification/collector-backout-retry-020.json). Postbackout reconciliation/restart, expired approval/unclaimed-source renewal, custody/holds, quotas and production recovery qualification remain open.

Previous increment: 13 November 2026. Original-preserving backout now binds exact original evidence and the actual reviewed current spool under separate independent approval/current signed claim. Both spools, identities and restart fence survive exchange and interruption. [Runbook](docs/COLLECTOR_BACKOUT.md), [evidence](artifacts/verification/collector-backout-020.json). Consumed-backout review/retry, postbackout reconciliation/restart, duplicate/rejected delivery handling, custody/holds, quotas and operational qualification remain open; B-41 stays incomplete.

Previous increment: 13 November 2026. Selected native rebuilding now stages exactly approved unchanged frames under a fresh signed claim and preserves every original record/fence through an atomic exchange. Installed Telegraf restores/emits the chosen record from a separate disposable copy; current source delivery/local release remain unqualified. [Evidence](artifacts/verification/collector-selected-replay-020.json) includes full selection, crash, deadline-rewind and delayed fresh-release challenge checks. B-41, local release/rollback, quotas and production qualification remain open.

12 November admission increment: Collector operational admission now commits both coverage clocks/recovery, numeric state, paging/audit/cursors and metadata in one revalidated workspace transaction. Replaced configuration/profile/site/source/credentials and later conflicts cannot commit partial evidence. Prior collector-definition clocks cannot qualify new-profile coverage. See [current source verification and limitations](artifacts/verification/collector-admission-020.json).

Source-sample/console increment: accepted sample freshness retains accepting-configuration provenance, preserves unknown versus zero age and leaves local backlog age unverified. Collector panels fence obsolete responses across requests/configuration/account/site/authority changes and clear failed sample refreshes. See [snapshot verification](artifacts/verification/collector-evidence-020.json).

12 November increment: bounded collector-query response validation now rejects foreign scope, malformed/partial/ambiguous evidence and unscoped store metadata without changing collector health. Focused tests preserve true zero and empty-result semantics; installed telemetry qualification remains open. See [source and qualification details](docs/TELEGRAF_COLLECTION.md).

**Overall: the local engineering foundation is built; the complete enterprise product and production qualification are unfinished.** Deployment stays on premises. The target is 10,000 devices, 20 sites, 5 isolated operational workspaces and 100 concurrent operators; those numbers have not been demonstrated.

Checked items below mean the described code or artifact exists. They do not mean its complete requirement, production milestone or real-infrastructure acceptance gate has passed. Open items include missing implementation and completed code still requiring operational proof.

The [Enterprise Feature Gap Register v1.0](docs/ENTERPRISE_FEATURE_GAP_REGISTER.md) consolidates 309 capabilities with stable IDs, missing work, acceptance, priorities and full JSON/CSV dependency/security/API/evidence records. It preserves all original requirements and acceptance gates; all full-scope qualification remains open. Use its P0/P1/P2/P3 ordering with the [execution gates](docs/EXECUTION_ROADMAP.md).

## Finished implementation and artifacts

- [x] Optional monotonic counter-rate policy, exact uint64/rational live/backtest semantics, original evidence and null baselines/resets/gaps; guided editor and forged-arithmetic/report checks. [Runbook](docs/METRIC_COUNTER_RATES.md), Consolidated verification is pending (`artifacts/verification/counter-rates-021.json`); [scoped browser evidence](artifacts/verification/counter-rates-browser-021.json); real units/device reset/rollover and installed qualification remain open.

- [x] Offline declared telemetry workload model: exact retry/admission/cardinality/burst costs, outage/WAL/shared-disk budgets and recovery after live arrivals; private exclusive reports and actual CLI 0/1/2 checks. [Acceptance](docs/TELEMETRY_WORKLOAD_MODEL.md), [evidence](artifacts/verification/telemetry-workload-021.json). Measured capacity, hard quotas and enterprise qualification remain open.
- [x] Guided numeric-policy editor and current-source draft validation: exact tags, explicit finite thresholds/strict hysteresis/sampled delays/freshness, independent gap alarms, canonical review/Go hash interoperability and retained draft/rebind/obsolete-response/duplicate-submit safeguards. Structural validation changes no policy/detector/alert/audit/paging records; independent approval remains separate. [Runbook](docs/METRIC_CONDITIONS.md), [evidence](artifacts/verification/numeric-policy-editor-020.json); sample preview/backtest, native browser and live plugin/identity/unit commissioning remain open.
- [x] Collector backout operator console: exact plan upload/disclosure, independent restoration approval, operator-only inspected reports and independent expired-claim review; original/current and Go claim-hash checks, stale-file/draft fencing and duplicate-submit guards. Backout episodes suppress old repair reset/release controls. [Runbook](docs/COLLECTOR_BACKOUT.md), [evidence](artifacts/verification/collector-backout-console-020.json); browser/live host/API qualification, renewal and postbackout restart remain open.
- [x] Paging evidence in investigations: current/retired delivery states, original deadlines and bounded retained claim/result/callback pages, both-endpoint scope/current cursor authority, unchanged retired snapshots and obsolete-request rejection. Lost responses remain distinct from acceptance. [Runbook](docs/PAGING_EVIDENCE.md), [evidence](artifacts/verification/paging-evidence-020.json); live/browser/recipient/capacity qualification remains open.

- [x] Expired consumed-backout review/retry: exact current local layout evidence, independent current claim review, bounded complete attempt history, separately signed replacement source and same-lock host revalidation preserve originals/current data and restart blocking. Installed Telegraf retry uses test keys/API claim doubles. [Runbook](docs/COLLECTOR_BACKOUT.md), [evidence](artifacts/verification/collector-backout-retry-020.json); operational acceptance and postbackout restart remain open.

- [x] Original-preserving collector backout: exact original/current evidence, independent current approval, admission-generation fencing, separate signed one-use host claim and atomic directory exchange preserve both spools and managed fence. Read-only inspection covers pre/postexchange interruption without resuming saved authority. [Runbook](docs/COLLECTOR_BACKOUT.md), [evidence](artifacts/verification/collector-backout-020.json). Postbackout reconciliation/restart, consumed-backout retry and full recovery acceptance remain unfinished.

- [x] Selected native rebuilding: complete exact ordered frame partitions, unchanged raw replay bytes, per-output contiguous native WAL indexes, private stage sync, v2 intent/completion binding and original/replacement inspection. [Runbook](docs/COLLECTOR_SELECTED_REPLAY.md) and [evidence](artifacts/verification/collector-selected-replay-020.json). The original index list is retained; staged count is separate from delivered replay. Local release/rollback and actual source delivery remain unfinished.

- [x] Source-bound local quarantine-all: exact archive/manifest/configuration/full-record selection checks, fresh one-use claim under both managed locks, synchronized atomic directory exchange, retained original bytes/fence, private intent/completion records and read-only interruption inspection. [Runbook](docs/COLLECTOR_QUARANTINE.md) and [evidence](artifacts/verification/collector-quarantine-020.json); selected rebuilding/replay, local release/rollback, quotas and operating qualification remain unfinished.

- [x] Collector host authority foundation: exact retained current snapshots, separate Ed25519 trust, managed host challenges and one-use short API claims with current actor/credential/profile/approval checks, durable local intent/retry and duplicate-use rejection. [Runbook](docs/COLLECTOR_AUTHORIZATION.md) and [evidence](artifacts/verification/collector-authority-020.json); selected replay, local release/rollback and operational qualification remain unfinished.

- [x] Optional managed Linux collector launch/fence/capture foundation: exact reviewed binary/configuration bindings, inherited revision-wide lease, durable restart intent, owned-process signaling and kernel-verified locked capture. [Commissioning runbook](docs/COLLECTOR_HOST_FENCING.md) and [evidence](artifacts/verification/collector-host-fence-020.json); signed/current-claim qualification, selected replay, local release/rollback and real installed acceptance remain unfinished.

- [x] Collector repair admission-fence and review controls: exact evidence/selection proposals, independent approval/report/release, current-member/binding checks, durable generation fencing of in-flight ingress and explicit post-release original-source evidence. Contextual console and API exist; [evidence](artifacts/verification/collector-repair-020.json) separates fixture/installed-native checks from unfinished local quarantine/replay, custody and operational qualification.
- [x] Bounded offline native Telegraf 1.40.3 WAL capture: exact configuration/segments and scalar/source-clock preservation, hashed decoder inode, changed/unsafe/recovery-state rejection and private no-overwrite archives for batch review. [Evidence](artifacts/verification/collector-wal-export-020.json) covers Go/Python and installed synthetic export/restart controls; live backlog, quotas, approved fenced repair and actual delivery qualification remain open.
- [x] Optional collector-host capacity alarms: exact config/collector/revision binding before read-only spool inspection, durable pressure/unverified hysteresis, independent gateway outbox/retry/recovery ordering and a separate systemd service profile. [Evidence](artifacts/verification/collector-capacity-watchdog-020.json) covers local filesystem/state/fixture behavior; installed permissions, actual delivery/shortage, quota enforcement and backlog qualification remain open.

- [x] Atomic collector operational admission after external-store acceptance: revalidated collector/asset/source/site/profile and credential hash/generation, both coverage receipts/recovery plus numeric/paging/audit/cursor/metadata state, whole-transaction rollback and retained accepting-definition history. Configuration-bound coverage rejects old/unbound provenance. Install matching API/worker builds and independently approve a new collector revision; external store writes and live qualification remain separate. See [admission details](docs/TELEGRAF_COLLECTION.md).

- [x] Accepted source-sample provenance/freshness and collector request-context guards: explicit missing/clock/prior-configuration states, newest-source age independent of unknown queued age, immutable identical-retry version, separate heartbeat/sample snapshots and obsolete/failed-result clearing. Matching API/console builds are required; installed/browser qualification remains open. See [collection evidence](docs/TELEGRAF_COLLECTION.md).

- [x] Read-only collector disk-capacity inspector with declared usage/reserve limits, bounded safe traversal, explicit unverified state and private no-overwrite evidence. Real Telegraf WAL metadata was inspected before restart and after synthetic backlog drain; queue emptiness/sample age and quota enforcement remain unverified. See [buffering and capacity](docs/COLLECTOR_BUFFERING.md).

- [x] Product identity: AETHER ATLAS name, descriptor, exact tagline, console/sign-in branding, browser metadata, local favicon and API title.
- [x] Build documentation: product requirements, recommended stack, architecture/decisions, API/data model, threat model, deployment, roadmap and acceptance register.
- [x] Consolidated enterprise feature gap register, editable catalogue, complete JSON/CSV exports and deterministic generator/checker. Source/planning validation does not qualify live capabilities.
- [x] Local development foundation: Go API/workers/`nocctl`, React/TypeScript/Vite console, PostgreSQL migrations and development launcher. Local console address: `http://127.0.0.1:9258` when the services are running.
- [x] Initial deployment tooling: Compose definitions, generated private local HTTPS/OIDC configuration, service credentials and migration/build commands.
- [x] Application authorization: workspace memberships, roles/site scopes, session/CSRF/revocation controls, PostgreSQL forced-RLS definitions, scoped queries and streams. Live identity/RLS qualification remains open below.
- [x] Workspace activation, suspension and archival with job/page fencing and retained-evidence access. Complete removal remains unfinished.
- [x] Durable event receipts/jobs, idempotency, source occurrence/clock ordering, stale-transition rejection, worker leases and mapping quarantine/replay controls.
- [x] Asset/service records, technical/business ownership, approved impact/urgency matrices and reviewed asset-to-service relationships.
- [x] Source-neutral inventory snapshot/review framework, drift/absence handling and atomic reviewed imports of up to 50 devices. Native discovery producers remain unfinished.
- [x] Monitoring profiles/templates with independent approval, explicit expected checks, immutable revisions, freshness/coverage states and retained observations.
- [x] Scheduled missing/stale-stream alarms, commissioning grace, maintenance/routing integration, source-clock recovery and worker-lag measurements.
- [x] Device check history and monitoring-change journals with retained profile/receipt provenance and scoped pagination.
- [x] Telegraf enrollment and fixed Linux-host, vSphere, SNMPv3-interface, HTTP and TCP templates; approved config export; numeric ingress/local VictoriaMetrics transport and scoped sample queries.
- [x] Approved numeric condition implementation: exact collector/asset/site/series binding, independent policy approval, inclusive thresholds with strict hysteresis, sampled firing/recovery windows, fresh ordered/replay/conflict safeguards, atomic alert/audit/paging state and retired-detector operator validation. Collector/alert controls are contextual; real device/store/browser qualification, guided configuration, rates and compound/enum logic remain open. See [numeric conditions](docs/METRIC_CONDITIONS.md).
- [x] Optional per-rule numeric evidence-gap alarms: independently approved delay/grace/severity, separate threshold and missing-value state, durable shared-worker evaluation without traffic, stream-policy/pause/resume controls, fresh-evidence-only recovery, retirement/assessment fences and scoped contextual UI. Healthy heartbeats cannot substitute for selected values. See [implementation and qualification limits](docs/NUMERIC_EVIDENCE_COVERAGE.md).
- [x] Execution roadmap and candidate pilot matrix: delivery/evidence gates, product focus, explicit stack/storage decisions and unqualified vendor/version/owner records; see [roadmap](docs/EXECUTION_ROADMAP.md) and [matrix](docs/PILOT_SUPPORT_MATRIX.md).
- [x] Optional reviewed Telegraf disk buffering: synchronized native WAL, private collector/revision-separated directories, protected systemd state directory and legacy configuration compatibility. Installed-binary SIGKILL/restart test restores original samples; disk capacity and live delivery qualification remain open.
- [x] Priority command-center API and UI: full scoped totals beyond snapshot pagination, firing faults/ownership, original acknowledgement deadlines, current paging failures, collector freshness, major communication commitments, recorded service evidence and recent alert/incident updates. Discovered blast-radius ranking and browser qualification remain unfinished.
- [x] Whole-query server sorting and personal browser views: response priority/oldest/owner/latest-update/original alert deadline orders, scoped keyset pagination, URL sort continuity, atomic current-authority restore, account/workspace-separated validated local definitions and explicit deadline/future-clock labels. Shared/install-side saved views and browser/load qualification remain open. See [scope and evidence](docs/QUEUE_VIEWS.md).
- [x] Bounded explicit bulk acknowledgement/assignment: 1–50 selected IDs with captured versions, current actor/site/target checks, savepoint-isolated per-record conflicts/unavailability, atomic successful changes/outcomes/audit/retry state and permission-rechecked replay. Same-tab reload/reauthentication recovery, synchronous duplicate-submit fencing and complete-result validation have focused native-browser evidence. Additive schema-020 authority function/grants and indexed same-site paging lookup require reapplying current definitions. Full-console/live/browser/load qualification and cross-device attempt retrieval remain open; see [bulk response](docs/BULK_ALERT_TRIAGE.md).
- [x] Eight primary navigation modes with contextual destinations; URL-preserved workspace/view/search/filter/sort/selection/page cursor and bounded previous-page trail; per-view context restored within a session. Canonical record lookup, authority/query-bound cached data, server sorting and linked investigation width are implemented; browser/history qualification and broader panel state remain open.
- [x] Response cockpit and controlled alert/incident owner assignment: verified eligible-member context, current scoped paging/incident/grouped-signal metadata, original deadlines, distinct gateway/delivery/engagement states, ownership history and recovery-review links. Assignment is separate from acknowledgement; valid prior ownership survives another operator's acknowledgement. Live/browser/concurrency qualification remains open.
- [x] Incident deadline and recovery-readiness presentation: complete permitted open workstream/communication totals, earliest known valid deadline, invalid/overdue/owner attention, historical/restricted evidence states and existing grouped-validation/command-stand-down requirements. Canonical validation text and native coordination/evidence links are available. Full browser/operational proof remains open; see [scope and evidence](docs/RESPONSE_READINESS.md).
- [x] Keyboard-operable investigation-width control with URL/session continuity, retained reassignment drafts and explicit current-version/eligible-target review. Browser resizing/focus/reconnection proof remains open.
- [x] Alert acknowledgement/ownership, incident timelines/transitions, restoration evidence, controlled reopening, operational/restricted notes and audit.
- [x] Problem investigations, reviewed hypotheses/workarounds, known errors, corrective tasks and incident relationships.
- [x] Major-incident command/comms roles, workstreams, decision/update records, cadence, review tasks and frozen handover commitments.
- [x] On-call schedules and weekly rotations, timezone/DST handling, reviewed exceptions, atomic replacements and explicit coverage-loss review.
- [x] Primary/secondary/fallback paging intents, fixed acknowledgement deadlines, retry/lease controls, authenticated callbacks and independently reviewed final-fallback resends.
- [x] Maintenance approval/expiry/re-evaluation, runbooks and shift-handover workflows.
- [x] Bounded scoped incident/coverage reports, metadata-only search and audited formula-protected CSV exports.
- [x] Initial platform metrics/readiness, separate-host watchdog code/systemd template and redacted local doctor/support export.
- [x] Watchdog freshness: new random request challenges, mandatory exact protocol/echo for healthy observations, replay/status-only/late-response rejection and preserved outage/recovery hysteresis. API echoes validated challenges after existing readiness checks; ordinary probes remain supported. Matching gateway commissioning and real separate-host/TLS qualification remain open. See [protocol and limits](docs/WATCHDOG.md).
- [x] Retention-policy approval, immediate holds, reviewed inventory compaction, append-only deletion ledger and signed checkpoints.
- [x] Recovery tooling: signed logical backup/manifests, encryption/key-recovery plumbing, complete-content capture, quarantine/access/evidence reconciliation and independent original-reference/recovery-review checks. Live recovery/release qualification remains open.
- [x] Offline artifact key generation/signing/verification foundation. Complete disconnected installer/update acceptance remains open.

Detailed implementation evidence: [build status](docs/BUILD_STATUS.md), [branding verification](artifacts/verification/aether-atlas-branding-020.json), [historical verification](artifacts/verification/summary.json), [Telegraf host-input verification](artifacts/verification/telegraf-installed-host-020.json) and [collector disk buffering](docs/COLLECTOR_BUFFERING.md).

## Verification completed

- [x] Selected native increment: 11 selected tests, 15 quarantine-all regressions, nine authority regressions, 28 host and 13 export regressions; 27 targeted Go race groups, 15 API contracts, vet and all-command/CLI builds. Installed Telegraf all-record and selected exercises preserve originals/fence; selected replay restores/emits one original record only from an isolated copy. Initial vet/CLI build ran out of `/tmp` space; successful builds use workspace scratch. Full SQL/HTTPS/systemd/release/rollback/delivery/scale acceptance remains open. See [evidence](artifacts/verification/collector-selected-replay-020.json).

- [x] Local quarantine-all increment: 15 Linux/filesystem/signature/interruption checks, nine authority regressions, 28 host regressions and 13 export regressions; one installed Telegraf 1.40.3 native-spool preservation/empty-replacement/fenced-restart exercise. Current API authority and gob decoding are explicit doubles in filesystem fixtures; installed Telegraf uses a real decoder and test signing keys with a doubled claim. Selected replay, rollback/local release, HTTPS/SQL/systemd/device/storage-power-loss and full recovery acceptance remain open. See [evidence](artifacts/verification/collector-quarantine-020.json).

- [x] Collector-admission increment: 71 targeted backend race cases plus six authority/ingress cases pass without skips or final failures; eight new top-level regression cases cover the defect and safeguards. Thirteen API contracts, Go vet and API/worker/CLI builds pass. The pre-fix failure is retained as evidence: HTTP 412 still produced two current checks under the replacement profile. Tests use domain/handler fixtures; installed concurrent pgx/RLS/credential/store/browser qualification remains open. See [verification](artifacts/verification/collector-admission-020.json).

- [x] Collector-evidence increment: 30 targeted backend race cases pass without skips, 71 frontend source/static cases and 12 API contracts pass; strict production build, hydrated fixture typing and Go vet/API build pass. Installed Telegraf native-WAL exercise is included in the targeted run using an isolated synthetic sink. Eight browser DOM cases are prepared but not executed because native Chromium cannot open required sandbox sockets. VCS stamping is unavailable in this workspace; API build uses `-buildvcs=false`. Installed HTTP/store/identity/RLS/gateway and actual queued-sample-age qualification remain open. See [verification](artifacts/verification/collector-evidence-020.json).

- [x] Watchdog freshness increment: full backend race suite 295 passed, nine conditional skips, zero failures; Go vet and API/worker/CLI builds pass. Python suite 84 passed/43 skipped, plus two new read-only preflight cases passed. Fresh challenge/replay/status-only/deadline/recovery-fence tests prove bounded source behavior. The first five-minute suite timeout is retained; the completed ten-minute run includes the full 64-revision history case. Actual TLS/gateway/separate-host and operator acceptance remain open. See [verification and limitations](artifacts/verification/watchdog-freshness-020.json).

- [x] Pending bulk-response recovery: 66 frontend regressions and strict production build pass; all 12 Playwright cases and the hydrated fixture type-check. Eight native Chromium 157 component-boundary checks pass, including actual page reload/sessionStorage, duplicate-submit fencing, malformed-success uncertainty, scope separation, cleanup/refresh failures and same-identity replay. Pending reviews also retain same-tab reauthentication semantics in code/fixtures. Full-console Playwright execution is socket-blocked; installed identity/gateway, cross-device retrieval and operator/accessibility acceptance remain open. See [current evidence](artifacts/verification/triage-recovery-020.json).

- [x] Queue ordering/personal-view increment: 284 top-level backend race cases passed, eight conditional skips and zero failures; seven focused queue/search race cases and nine API contracts passed. All 48 frontend regressions and the strict production build pass; Go vet and API/worker/CLI builds pass. Cache identities include account and structured site/query scope, and obsolete pages cannot update investigations. Seven Playwright browser fixtures are discovered and their test source type-checks; native Chromium launch is blocked by sandbox socket permissions, so browser/accessibility/history/storage-race acceptance remains open. See [verification record](artifacts/verification/queue-order-020.json).

- [x] Numeric evidence-coverage increment: 278 top-level backend race cases passed, eight conditional skips and zero failures; 38 focused numeric/coverage race cases, 39 frontend cases and eight API contracts passed. Strict frontend build, Go vet and API/worker/CLI builds passed; static actual-TSX previews at 900/320 pixels were inspected. Live installation, identity/RLS, device/store/gateway/browser and HA/restore/scale qualification remains open. See [current verification record](artifacts/verification/numeric-evidence-coverage-020.json).

- [x] Numeric-condition increment: full final backend race suite 267 top-level cases passed, eight conditional skips; all 11 focused numeric cases passed. All 35 frontend TSX/markup/callback/state cases and seven API contracts pass; strict frontend build, Go vet and API/worker/CLI builds pass. Native actual-TSX screenshots at 900/320 pixels are limited static evidence; live pgx/identity/device/store/paging/browser/HA/restore/scale gates remain open. See [verification record](artifacts/verification/metric-conditions-020.json).

- [x] Frontend strict TypeScript checking and Vite production build; Go vet and API/worker/CLI binary builds.
- [x] Backend domain/HTTP/race checks, including isolation, event ordering, workflows, paging, evidence and recovery fixtures. Latest full response-readiness race baseline: 256 top-level cases passed, eight conditional cases skipped (seven live qualifications and one optional native collector exercise). That baseline preceded the terminal-owner labeling refinement; nine final focused response cases pass against current source. Historical collector-focused checks passed ten cases. See [response-readiness verification](artifacts/verification/response-readiness-020.json), [earlier cockpit verification](artifacts/verification/response-cockpit-020.json) and [collector verification](artifacts/verification/collector-buffering-020.json).
- [x] Complete frontend suite after the response-readiness update: 29 TSX/markup/callback/state/transfer/readiness regressions pass, with strict production build, Go checks and six API contract cases. Native browser/DOM and live installation acceptance remain open.
- [x] Actual-TSX offline Chromium screenshots inspected at 900 and 320 pixels. This verifies limited static presentation; protocol/DOM/keyboard automation failed on socket restrictions and full application browser/accessibility qualification remains open.
- [x] Command-center verification: three focused backend race cases (including the exact generated SQL in standalone PostgreSQL) and 14 frontend TSX/markup/callback/navigation/URL-state regressions. The root test command includes frontend tests; actual browser/isolation/load qualification remains open. See [command-center evidence](artifacts/verification/command-center-020.json).
- [x] Real standalone PostgreSQL migration/constraint/permission/recovery-SQL checks in prior verification. These do not prove live pgx connection pools or RLS concurrency.
- [x] API route/operation, connector authentication and mutation-CSRF contract checks.
- [x] Deployment YAML parsing and local documentation-link checks.
- [x] Installed Telegraf 1.40.3 Linux-host input/JSON normalization exercise, with recorded sandbox input limitations.
- [x] Installed Telegraf 1.40.3 native disk-versus-memory crash/restart exercise; actual recovered JSON passes NOC ingress and old replay leaves gap alarms firing. The output/store are explicitly isolated test substitutes.

## Not finished — collection and monitoring

- [ ] Finish B-41: measured storage/outage/backpressure budgets, safe expired/rejected-backlog repair, staged config deployment/acknowledgement/rollback and raw telemetry retention/backup/capacity qualification.
- [ ] Qualify the oldest local queued-sample age and outage/drain envelope separately from newest accepted-source freshness; execute the prepared collector DOM lifecycle cases on a permitted browser host. Qualify the implemented configuration/profile/credential-replacement and whole-domain rollback schedules with live concurrent PostgreSQL/RLS/transport. External store writes remain outside the operational transaction.
- [ ] Add reviewed per-VM/host/interface asset discovery and mapping; resource appearance/disappearance, migration and host/cluster relationships.
- [ ] Qualify approved CPU/disk/probe numeric policies and optional evidence-gap alarms against real units, identities, disappearance/untrusted evidence and device failures/recovery. Qualify the implemented guided editor/structural validation; qualify the implemented operator-supplied historical backtest and exact monotonic counter-rate semantics; add compound/enum logic. Deterministic threshold/hysteresis/window and selected-value gap code is implemented; heartbeat/sample coverage and device/service availability remain separate.
- [ ] Implement network scanning, LLDP/CDP neighbors and ARP/MAC-derived discovery/topology.
- [ ] Decide and implement a NOC-owned endpoint agent if required; the current collector is third-party Telegraf.
- [ ] Add Hyper-V, Proxmox/KVM and Docker/Kubernetes discovery/coverage; public-cloud coverage is optional for a deployment that uses it.
- [ ] Complete VMware datastore/snapshot/HA/vMotion inventory/events and the representative version/permissions matrix.
- [ ] Add qualified vendor firewall HA/VPN/session/licence profiles, load balancers/ADCs, storage/SAN and backup-system job/missed-backup/restore-test monitoring.
- [ ] Add external database/application, SD-WAN/ISP/BGP and directory/DNS/DHCP/NTP service profiles.
- [ ] Add wireless controller/AP detail and UPS/generator/temperature/humidity/door-sensor profiles.
- [ ] Add inventory-wide certificate and licence expiry ownership, warning windows and reconciliation.
- [ ] Add real-user/end-user experience instrumentation and qualified synthetic probe locations/semantics.

## Not finished — operator and integration features

- [ ] B-31: discovered topology and redundancy-aware, explainable service impact.
- [ ] B-32: local NetBox/IPAM synchronization with field ownership and conflict handling.
- [ ] B-33: protected device configuration backup, diff, drift and validated restore.
- [ ] B-34: local syslog/log/trace/flow ingestion and investigation; qualified gNMI/streaming telemetry later.
- [ ] B-35/B-27: genuine service/platform SLIs, availability interval semantics, SLOs, error budgets and burn-rate decisions.
- [ ] B-36: local ITSM synchronization; native change risk/approval/scheduling/backout/post-review workflow remains absent.
- [ ] B-37: approved privileged diagnostics gateway and audited device sessions.
- [ ] B-38/M9: deterministic isolated approved remediation, retained execution evidence and verified rollback. B-39 optional AI scope is retired under ADR-011.
- [ ] Complete the investigation cockpit: qualified complete remote paging-attempt/callback provenance and recipient evidence, commissioned recovery-proof and service-impact views, discovered impact ranking and wider action commands. Qualify implemented bulk triage, owner/paging/related-record presentation, incident workstream/communications deadlines and recorded recovery/closure requirements on real infrastructure and browsers.
- [ ] Finish browser-qualified workflow continuity, wider panel-state/preferences and governed shared/install-side saved views with synchronization. Whole-query sorting, atomic restore and account/workspace-separated personal browser definitions are implemented. URL search/filter/sort/selection/page/width state still needs real history/reload, storage/concurrent-edit and request-race tests.
- [ ] Saved/custom dashboards and wall-screen mode; broader saved-view/command-center performance qualification.
- [ ] Dedicated mobile/on-call, poor-link/push behavior and device/browser qualification.
- [ ] Native qualified Teams/Slack/Telegram adapters or equivalent commissioned notification channels.
- [ ] Approved stakeholder directories, actual communications delivery and a scoped status-page workflow.
- [ ] General outbound webhooks, subscriptions and integration service-account management. Local authenticated APIs already exist.
- [ ] Arabic localization and RTL layout support.
- [ ] Full scenario training/simulation lifecycle, replay and scoring beyond development synthetic data.
- [ ] Native carrier/supplier ticket workflows and automatic incident recurrence/trend analytics.
- [ ] Capacity planning and forecasting, background enterprise reports and complete monitoring/telemetry retention/removal/hold enforcement.

## Not finished — real infrastructure and release acceptance

- [ ] Start/verify the complete installed stack on an authorized local host; current source/build checks do not establish a running commissioned installation.
- [ ] Live PostgreSQL/pgx/RLS/pooling/concurrency and cross-workspace isolation tests.
- [ ] Real local OIDC/AD/LDAP, identity revocation and emergency-access qualification.
- [ ] Actual Telegraf service/HTTP/TLS → NOC → VictoriaMetrics delivery; representative host, vCenter, SNMP and probe targets.
- [ ] Collector store/network/restart/dedup/backlog-age, disk exhaustion/corruption, power-loss and credential-change exercises.
- [ ] Real primary/fallback paging delivery, acknowledgement deadlines, callbacks, rotations/replacements/resends and separate-host watchdog failure exercises.
- [ ] Browser smoke, keyboard/screen-reader/accessibility, responsiveness and large live queue interaction checks.
- [ ] Complete signed offline install/update bundles, SBOM/provenance, hardware/node preflight, disconnected upgrades, migration compatibility and rollback.
- [ ] Actual protected backup/encryption/key custody, isolated complete restore/reference inspection, PITR and independently authorized recovery release.
- [ ] Local HA failover/fencing exercises with measured recovery objectives across app, database, identity, ingress, cache and paging failure domains.
- [ ] Sustained/burst/load/storage/WAL tests against the 10,000-device/100-operator target; prove fair processing during concentrated storms.
- [ ] Security review and full trust-boundary/artifact/diagnostic abuse acceptance on the installed product.
- [ ] Named accountable owners, actual device/vendor support matrix, staffing coverage, training records, supplier agreements and operational sign-off.
- [ ] Complete all applicable [F-001–F-045 requirements](docs/PRODUCT_REQUIREMENTS.md) and [AC-01–AC-44 acceptance scenarios](docs/TESTING_AND_ACCEPTANCE.md) with evidence matching their full scope. No full production milestone is claimed complete.

## Build order from here

1. **P0 — prove the operational loop:** real critical alert → deduplicate → establish evidence-based impact → acknowledge/assign → page → create/coordinate incident → detect recovery → close with proof. Exercise browser, PostgreSQL isolation, identity, collector/store, gateway and restart/restore on representative infrastructure. Set a measured operator task-time target and retain the results.
2. **P1 — enterprise NOC capabilities:** selected discovery/topology, vendor packs, device configuration backup/diff/verified restore, explainable correlation, service availability/SLOs and required NetBox/ITSM/protocol/log integrations. Add approved shared views, dashboards/wallboards and Arabic/RTL where required. Privileged execution, credential isolation, approvals and containment precede remediation. Move an exact capability forward when the pilot depends on it.
3. **P2/P3 — measured expansion:** deterministic correlation/statistical anomaly rules, conventional capacity projections, governed remediation, broader virtualization/containers/APM/tracing, mobile and supplier workflows; federation and marketplace follow trustworthy data and current-authority controls. AI scope is retired under ADR-011. P0 buffering, numeric-policy, bulk-triage, browser and recovery qualification remain release gates.
4. Complete M3–M5 reliable estate/response/pilot evidence, including operational drills, retained evidence, reports and named ownership; complete M6 disconnected installation/upgrade/rollback and M7 HA/PITR/security/SLI/load acceptance.
5. Deliver and qualify remaining M8/v1 and M9/v2 capabilities. Defer new standalone modules until the operational loop and its immediate dependencies are qualified; preserve all original requirements and acceptance gates.

## Product critique checked against current code

The critique is broadly supported; numerical scores are subjective and a source audit cannot replace operator/browser evaluation.

| Claim | Current finding |
| --- | --- |
| Too many navigation areas | Correct at the time of review; now eight primary modes expose the same 22 destinations contextually. Operator/browser validation remains open. |
| Basic overview | Correct at the time of review; now includes server-ranked faults, ownership, overdue acknowledgement/paging/freshness counts, major communications, recorded service health and recent updates. Incident investigation now includes workstream/communications deadlines and recovery requirements. Discovered impact ranking, full paging history and operational/browser proof remain open. |
| URL workflow continuity missing | Correct at the time of review; workspace/view/search/filter/sort/selection/cursors now persist in links with session view restoration, server queue ordering and atomic personal-view restore. Actual browser Back/Forward/reload, shared-view synchronization and broader panel state remain open; investigation width is implemented and linked. |
| No command palette or keyboard support | Needs correction: a navigation palette with Cmd/Ctrl+K and Escape exists. Action-oriented commands and complete keyboard/browser qualification remain to do. |
| No deadlines, evidence timelines or impact assessment | Needs correction: notification deadlines, record timelines, approved component/service links and incident impact/urgency assessment exist. The incident cockpit now unifies workstream/communications deadlines and recorded recovery/closure requirements. Complete attempt/evidence history, discovered topology and operational proof remain unfinished. |
| Unknown/stale health missing | Needs correction: explicit unknown/stale/disconnected states exist. Dashboard prioritization and evidence confidence across sources remain unfinished. |
| Frontend testing too weak | The latest retained run passes 66 frontend regressions, strict typing/build, type-checks 12 Playwright cases and passes eight focused native Chromium component checks including actual reload and pending-result recovery. Full-console installed interaction/accessibility/reconnection/conflict/performance qualification remains open. |
| Production/device qualification missing | Confirmed: isolated host-input/WAL tests and standalone SQL checks cover limited behavior. Complete live infrastructure, restore/HA/load, supported vendor matrix and operator trials remain open. |
| Too much breadth for a compelling first release | Valid product-risk assessment. Prioritize the operational loop and expose supporting modules contextually; keep the enterprise roadmap intact. |

The larger 22-area maturity checklist is reviewed in [maturity review](docs/MATURITY_REVIEW.md). It is a historical roadmap, not an absence inventory; broad vendor/protocol coverage is prioritized against the supported pilot rather than treated as universal P0. Its AI proposals are excluded under ADR-011.

## Stack and build commands

Current core: **Go + React/TypeScript/Vite + PostgreSQL + Telegraf + local VictoriaMetrics**. Local identity uses Keycloak/OIDC; initial packaging uses Compose and signed offline artifacts. Redis, local secrets-vault and redundant production host profiles remain architecture/commissioning work where required.

```bash
make install
make dev
make check
make test
make build
```

Use the documented Go 1.26.10/Node 24/PostgreSQL 17 development environment. These commands require the corresponding tools, dependencies and permitted local services. See [development/commissioning](docs/DEVELOPMENT.md), [technology stack](docs/TECH_STACK.md), [implementation roadmap](docs/IMPLEMENTATION_ROADMAP.md) and [current feature gap register](docs/IMPLEMENTATION_GAP_REGISTER.md).

Keep this file current when implementation, qualification or release evidence changes. A green unit test or successful build alone does not close a real-infrastructure acceptance task.

## TEL-011/TEL-013 — isolated localhost IPFIX pilot

14 November 2026. User selected localhost and an isolated IPFIX pilot because the exporter device/model is not yet known.

| Field | Current record |
| --- | --- |
| Implementation | `IMPLEMENTED` — bounded native IPFIX record ingress, exact counters, retained receipts, scoped traffic view and disposable pilot runner |
| Verification | `PASSED` — flow/API/schema regressions, complete backend suite and Go vet at the tested source snapshot; 147 frontend tests, type check/build; five offline Chromium checks |
| Qualification | `PILOT_VALIDATED` — original synthetic localhost exporter, authenticated TLS ingress and non-owner PostgreSQL; no estate/production acceptance |
| Blocker | Exporter model/firmware/field contract and independent human reviewers remain unknown for real-device commissioning |
| Evidence | [Runbook and boundaries](docs/LOCAL_SEC503_PILOT.md), [final native pilot](artifacts/verification/sec503-local-pilot-final.json), [browser evidence](artifacts/verification/flow-investigation-browser.json). Source hashes stayed unchanged during the final native run; cleanup completed. Schema suite: 45 pass / 1 standalone RLS skip; 25 API checks pass. |
| Next action | Qualify the first known exporter against required delta counters, clocks, declarations, restart/sampling semantics and chosen retention/capacity. Zeek/IDS/packet/forecast lifecycles remain separate work. |

This pilot retains at most 5,000 immutable records per collector across revisions; it makes no UDP completeness, actual header domain/template/sequence binding, sampling scaling, utilization or production-capacity claim. Numeric storage is a test double in the native flow scenario; the service diagnostic native contract uses local DNS/HTTPS fixtures and file output. Concurrent native collector/discovery/recovery work remains independently owned and is not qualified by this entry.


## SEN-AUDIT-20261114 — native AETHER SENTINEL gap audit and collector test cleanup

- Assessment implementation: **IMPLEMENTED**; coverage of all 22 specification sections, ten collector families and every first-Linux-release acceptance item in [AETHER_SENTINEL_AUDIT.md](docs/AETHER_SENTINEL_AUDIT.md).
- Native release implementation: **IN_PROGRESS**; unique endpoint enrollment/mTLS lifecycle, central configuration, native metrics/security/services, packages/upgrades and complete installed qualification remain required.
- Verification: **PARTIAL** overall. Frozen collector source 002 passes 16 test events under race, zero skipped tests, top-level exit 0; command package has no tests. Scoped Go vet and 24 Python evidence/build/source regressions pass, zero Python skips. Frozen focused log API race: 40 pass events, one export-fixture admission failure, exit 1. Initial build errors and outage-fixture timeout remain retained.
- Qualification: **UNQUALIFIED** for the native release. Component successes do not establish enrolled/installed endpoint or enterprise readiness.
- Code change: `backend/internal/logcollector/collector_test.go` releases the intentionally stalled TLS fixture before server cleanup and defers runtime cancellation. The actual two-second shutdown assertion remains intact; production log code was not changed by this audit.
- Decision: [ADR-012](docs/ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection) adopts user-requested native Linux endpoint ownership while preserving Telegraf/device paths and existing storage.
- Evidence: [audit check record](artifacts/verification/aether-sentinel-audit-checks-001.json), source/archive and trace pins in the report. [WAL follow-up](docs/ATLAS_SENTINEL_WAL_CANDIDATE.md) records original-batch recovery after actual ENOSPC, 160 reported byte-pressure drops, 18 itemized model skips and retained failed stop-deadline attempt. Candidate remains unsigned/uninstalled.
- Blocker: captured sender emits `raw_base64`/`collector_metadata`, receiving strict LogInput does not accept them; native identity/control-plane contracts and Linux release evidence remain incomplete. Incoming log export fixture failure is being handled by its owning work.
- Next executable action: recheck current sources, align and test the real log sender/receiver receipt contract, then complete native secure enrollment/persistent identity/mTLS/heartbeat through the actual backend. Preserve ongoing implementation by other authorized sessions.


## SEN-LOG-RECEIPTS-20261114 — native sender receiving contract and durable restart verification

- Implementation: **IMPLEMENTED** for the existing log receiving compatibility slice; full native Linux release **IN_PROGRESS**. Exact base64 originals, strict typed/canonical collector provenance, future-observation/input bounds, protected index projection, live-rule backfill/incomplete exclusion and permanent conflict item receipts are implemented. Migration026 fixes log quota scope admission while retaining existing metric balances/RLS/grants/fences; independently added migration027 supplies current native control-plane schema.
- Verification: **PASSED** within declared executed scopes. Frozen source006: actual daemon/TLS/non-owner PostgreSQL27 crash/restart/replay passes with original bytes/clocks, two distinct identical occurrences, committed receipts, outbox drain, clean SIGTERM, unchanged duplicate quota and cross-workspace RLS rejection. Race regressions:60 platform passes/one skipped readiness;373 library/schema/recovery passes/three external skips. Scoped Go vet/API-worker-log-daemon builds exit0. Independent final auxiliary archive:27 Python tests pass/no skips, including true025→026 upgrade and all23 API contracts.
- Qualification: **PILOT_VALIDATED** for the controlled source-token daemon→receiver→protected-journal/PostgreSQL receipt boundary; full enrolled Linux release **UNQUALIFIED**. Index backend is a test double, and API runs in a TLS test server.
- Evidence: [implementation, commands, all skips/failures and SHA-256 pins](docs/reports/SENTINEL-LOG-RECEIPTS.md), [source-bound summary](artifacts/verification/sentinel-log-receipts-final.json), [live receipt evidence](artifacts/verification/sentinel-log-postgres-live-005.json). Historical failed readiness/quota/fixture/concurrent-source attempts remain retained. Current receiving Go/migration bytes matched source006 at summary capture;12 other captured files had changed, including a new runner scenario. This does not qualify the full current tree.
- Security/contracts: existing log ingest/source/receipt routes; source token over verified TLS; no endpoint metadata authority. Encrypted provenance with exact int64 offsets, current credential/source checks, explicit item outcomes and bounded uncompressed requests. [Receiving decision](docs/decisions/SENTINEL_LOG_RECEIPTS.md) precedes implementation. Existing network routes now have generated contracts.
- Blocker: actual VictoriaLogs, enrolled log identity/config/health integration and complete storage/fleet/release qualification remain open; no production deployment was performed.
- Next executable action: integrate this reusable log collector/receipt path with the native enrolled daemon and run real VictoriaLogs indexing/search/restart/tenant negatives. Preserve poison items while adding fair progress before qualifying long offline backlogs.


## ENG-002 increment — native listener/console and bounded discovery — 14 November 2026

- Overall implementation: IN_PROGRESS — the full platform goal remains active.
- Bounded source increments: independently approved discovery/exclusions/rate/probe evidence/reviewed inventory; native Linux system, processes, read-only services and selected TCP/DNS/TLS/HTTPS probes; encrypted endpoint outbox, certificate-enrolled central original/receipt/configuration source, dedicated direct TLS listener, operator console and generated API contracts. Existing Telegraf/device collectors and concurrent work are preserved. NET-001 is partial in the editable catalogue and regenerated outputs.
- Verification: PARTIAL for this complete increment. Discovery installed schema025 HTTPS/non-owner PostgreSQL, race/4 SSR/13 hydrated browser checks passed in their declared snapshots. Native collector component/race/vet/build ledgers are retained under docs/sentinel. Root native console6 validators/8 hydrated synthetic checks, frontend typing/157 tests and Python364 tests passed; Python122 skips remain unverified. Native central installed PostgreSQL/actual VictoriaMetrics verification is underway. Earlier full-Go run found reserved-ID replacement and027 trigger-field bugs; fixes and new receiver probe scope are undergoing final checks. No failing run is relabeled passing.
- Qualification: UNQUALIFIED for the full native/platform/NET-001 scope. Recovery schema025 and separate log receipt027 proofs keep their original boundaries; they do not qualify current full multi-store restoration.
- Evidence: docs/reports/NETWORK-DISCOVERY-VERIFICATION.md, docs/sentinel/verification-processes-services.json, docs/sentinel/verification-probes.json, artifacts/verification/sentinel-console-browser.json. Root interim logs /tmp/noc-atlas-integrated-go-027-permitted.log, /tmp/noc-atlas-integrated-ui-027-second.log and /tmp/noc-atlas-integrated-python-027-final.log record actual failures/results; final source-bound report will supersede only its matching scope.
- Discovered/resolved issues: NewObject replaced preallocated native certificate/source/event IDs; PostgreSQL shared trigger evaluated nonexistent table-specific NEW fields; receiver initially rejected enabled probe collectors; configuration UI now binds workspace/site/asset, not only agent UUID. The checked-in Sentinel example was group-writable in this checkout and correctly refused; its permissions were restricted, CLI diagnostics now expose the bounded cause, and the sample check/observe commands passed. /tmp tmpfs exhaustion blocked schema/sandbox startup; only the recovery agent's unused regenerable cache was cleared, and scratch moved to workspace.
- Blocker: NONE for continued safe implementation; full installed/release evidence remains unfinished.
- Next action: finish actual native TLS/enrollment/configuration/outbox/exact-original/PG-receipt/VM-query/RLS/retry verification, retain final source hashes, then execute the typed remaining-family/renewal plan and the full platform backlog.


### ENG-002 increment verification closure — 14 November 2026

Bounded native/discovery implementation and verification are complete for the [integration report](docs/reports/NATIVE-DISCOVERY-INTEGRATION.md)'s declared slice; overall ENG-002 remains IN_PROGRESS and production UNQUALIFIED. Frozen native source005 at schema027 passed15 test/subtest events,0 failures/0 skips against actual TLS1.3/native Client, non-owner PostgreSQL17 and VictoriaMetrics1.154.0. It proved deliberate SQL-failure orphan preservation/retry, exact counter originals, committed receipts, queue restart/stable producer, independent desired/applied config, RLS/immutable evidence/revocation and actual uncached metrics query/value. Failures001–004 remain retained.

Full Go suite/vet/seven binaries/frontend build passed in their recorded snapshots; frontend162 tests/0 skips and Python364 tests/122 skips passed. Eight native browser synthetic cases/13 discovery cases remain distinct from installed qualification. A subsequent focused race check passed actual enrolled file/outbox/mTLS logs above256KiB after aligning outer native/legacy log route limits to1MiB. The disposable VM container was stopped, shared PostgreSQL cluster preserved, and no production deployment occurred. Logs/hashes are retained in artifacts/verification/atlas-native-discovery-integration-027.json.

New source moves to certificate history028 in a concurrent session; snapshot027 evidence does not qualify those changes. Next executable work: integrate and qualify the028 renewal/captured-fingerprint/outbox/recovery contract, then implement typed remaining collector families from docs/plans/SENTINEL-NEXT-FAMILIES.md and continue the full requirement/capability/release backlog. Exact source continuity, supported resource/storage/fleet failures, packages/updates, multi-store recovery, HA/PITR and production gates remain open.


### ENG-002 / REC-028 — certificate-history archive/restore verification — 14 November 2026

- Implementation: IMPLEMENTED for explicit schema028 native database recovery coverage in the existing installed backup test and a dedicated native SQL fixture/check helper. Overall platform implementation remains IN_PROGRESS. No new migration or product store was introduced by this increment.
- Verification: PASSED within the declared scope. Actual PostgreSQL17/shared-snapshot archive → genuine GnuPG/AES256 encryption → independent-key recovery → actual isolated pg_restore retained active/retired/pending certificates, native enrollment/configuration/agent metadata and old-fingerprint receipt sequence9007199254740993. Frozen installed snapshot002 passed22 race test/subtest events,0 failures/0 skips; complete schema/recovery race snapshot passed129 events,0 failures/0 skips;3 actual standalone SQL upgrade/fingerprint/recovery guard tests and scoped vet passed.
- Qualification: UNQUALIFIED for full native and multi-store disaster recovery. SQL credentials/hashes/journal references are explicitly unusable fixtures; no endpoint key possession, authenticated restored renewal, original-journal or VM/VL restore is claimed. Trusted complete backup authority is separate from non-owner runtime RLS.
- Evidence: [Source identities, commands, scope and artifact hashes](docs/reports/RECOVERY-CERTIFICATE-HISTORY-028.md), [installed snapshot002](artifacts/verification/recovery-history-installed-028-002.json), [complete recovery races](artifacts/verification/recovery-history-regression-028-001.json), [SQL upgrade/guard checks](artifacts/verification/recovery-schema-028-001.json). All754 frozen backend file identities stayed unchanged in each Go run and matched the working tree at evidence capture. Passing initial snapshot001 remains retained; a relative-scratch preflight failed before tests and was corrected. Helpers removed their own databases; shared lab and concurrent user/session edits were preserved.
- Blocker: NONE for further safe implementation. Full coordinated original/store/key restoration, production identity, HA/PITR, signed release/update and measured fleet/storage/RPO/RTO gates remain unfinished.
- Next executable action: finish the separately owned028 native mTLS/process/VM/VL renewal acceptance; verify a coordinated authority/history plus matching endpoint/outbox/original-key and actual store recovery before recovery claims; continue typed native-family and full-platform work under ENG-002.

Final documentation checks passed local report/navigation links,6 artifact pins and affected whitespace; [retained check](artifacts/verification/recovery-history-doc-check-028-001.json). Later concurrent platform network/renewal-live/log-ingest edits are outside these frozen runs; recovery/schema/migration028 identities still matched at review. Preserve source-bound scope on subsequent turns.


### ENG-002 / SEN-RENEW-028 — certificate continuity pilot — 14 November 2026

- Implementation: `IMPLEMENTED` for same-agent new-key issuance/activation, bounded retained capture history, protected pending/local manifest state and restartable metric/log metadata. Complete SENTINEL and platform implementation remain `IN_PROGRESS`.
- Verification: `PASSED` within the declared frozen-source scope. Live014 runner/Go exit0, one passing test/zero skips, no timeout, unchanged source and complete cleanup. It verifies lost issuance/activation replies, retired-transport denial, unchanged ciphertext/log key/producer, two daemon SIGKILLs/restarts, exact historical originals, PostgreSQL28 restricted-role fences/replay and actual VM/VL queries.124 library and12 platform race test/subtest events pass; four external platform skips are individually excluded.26 SQL/API and7 frontend checks, TypeScript, scoped vet and four command builds pass.
- Qualification: `PILOT_VALIDATED` for manual ordinary renewal/startup reconciliation and historical metric/log replay only; scheduled wall-clock expiry and the complete Linux release remain `UNQUALIFIED`. VictoriaMetrics returns a float64 projection; exact uint64 originals remain separate authoritative evidence.
- Evidence: [Report, commands, failures/skips and SHA256 pins](docs/reports/SENTINEL-CERTIFICATE-CONTINUITY.md), [aggregate](artifacts/verification/sentinel-renewal-final-001.json), [live014](artifacts/verification/sentinel-renewal-live-014.json). Source002/003 archives pin506/507 declared files;003 adds only the example YAML omitted by the initial failed library snapshot. All declared files matched the shared tree at final capture; later changes do not inherit qualification. Attempts001–013 and the initial library failure remain retained.
- Resolved qualification defects: default-settings cold-store query becomes visible just after the old10-second budget (10,063ms in live014); use a bounded45-second eventual query check with scope/unit/value validation. The foreign-workspace RLS negative now uses a transaction-local scope instead of failing an unrelated UI-cursor workspace FK. No production security or store setting was disabled.
- Contracts/security: existing native routes plus CSR renewal/activation under the same agent; current actual mTLS and database authority, immutable capture history, new-key possession, no permanent shared token, no arbitrary command execution, no production operations. Migration028 and v2 compatibility/recovery boundaries are documented.
- Blocker: `NONE` for this slice. Native storage/fleet/resource, scheduled expiry, approved CA/expired-unissued/history recovery, signed distribution/updates and coordinated actual key/original/store restoration remain required.
- Next executable action: add installed genuine-expiry/retained-connection/automatic-renewal-outage acceptance; continue the typed remaining-family plan without claiming security-source/package or full recovery completion. The independent database-history restore report retains its SQL-only scope.

Final renewal handoff checks passed127 local links,35 artifact hashes,13 Markdown pins, two complete source archive/manifest comparisons and affected diff whitespace. [Documentation evidence](artifacts/verification/sentinel-renewal-doc-check-001.json) retains the checked document identities. No application suite was rerun for documentation-only changes.

### OPS-UI-002 — recorded incident closure summaries (15 November 2026)

- Implementation: `IMPLEMENTED` — additive audited opening-to-current-closure
  report, exact rational mean, sample/exclusion counts, reopening clock fences,
  appended CSV columns and regeneration contract. React19/Vite Incidents and
  Reports reuse a compact UTC/site summary; foreign/incomplete evidence, failed
  refreshes and context changes clear prior values. Existing restoration and
  queue-filter contracts are preserved. No migration/dependency/production change.
- Verification: `PASSED` — eight scoped Go race tests/zero skips and platform
  vet,195 frontend component/regressions/zero skips, typing/build,27 API/generator
  checks/zero skips, four hydrated desktop/mobile Chrome fixtures with zero
  serious/critical scoped axe violations. Actual disposable PostgreSQL17/non-owner
  pgx/HTTPS/built-console pilot passes close/reopen/reclose, original-opening8s,
  independent pool reload, current site denial, unauthenticated denial and deferred
  audit-COMMIT failure with no report/audit delivery. Original failing expectations,
  compile timeout/full shared TMPDIR, accessibility and memory-fixture failures are
  retained; none is reported as passing.
- Qualification: `PILOT_VALIDATED` for that bounded labeled PG/API/built-console
  recorded-closure workflow only. Human acceptance, production IdP/deployment,
  historical source clocks, CSV browser-save and high-volume/fleet remain unqualified.
- Blocker: `NONE` within this slice. Evidence: [plan](docs/plans/INCIDENT-CLOSURE-SUMMARIES.md),
  [report and commands](docs/reports/INCIDENT-CLOSURE-SUMMARIES.md),
  [final evidence](artifacts/verification/incident-closure/final.json),
  [738-file source/build snapshot](artifacts/verification/incident-closure/source-001.json)
  and [unit-fixture supplement](artifacts/verification/incident-closure/unit-supplement-002.json).
  Final backend/installed checks use the extracted snapshots; independently active
  incident-priority and Sentinel/capacity changes retain separate qualification.
- Next executable action: operator acceptance of closure/cohort interpretation
  alongside the existing pending SEC503 worksheet. General protected-original
  index census/rebuild and native/fleet metric support retain separate scope.

### OPS-UI-001 — four operator exploration refinements (14 November2026)

- Implementation: `IMPLEMENTED` — all four user-authorized bounded refinements:
  exact query/time/as-of histogram and log fields/columns/page statistics;
  scoped rule-health and rule/group alert filters; paged approved Linux Telegraf
  total-CPU busy/memory grid/table; independently reviewed typed-runbook incident
  templates and status/priority/ownership filters. ADR018 reuses current stores,
  API/domain authority, SQL/memory paging and transactional provenance/audit.
  No new migration, collector, dependency or AI feature.
- Verification: `PASSED` for the declared archived component/split-regression,
  browser and localhost integration scopes. Frontend177 tests/zero skips,
  typing/build and six hydrated fixture checks pass; scoped vet exit0 and23 API
  checks/zero skips pass. Actual non-owner PostgreSQL17/VM1.154.0/VL1.54.0/API/built
  console pilot passes CPU2%, memory42%, exact log query/field selection,
  filter reload, independent-pool template provenance and retirement; Go/runner
  exit0, zero live skips, cleanup complete. Initial broad platform race run is
  `FAILED` at the default600.051s timeout. Two same-source continuation batches
  exit0 and complete the466-test platform inventory:438 top-level passes/28
  skips, alongside71 logintel top-level passes/one skip.1,053 unique passing
  test/subtest outcomes; all29 external skips are listed/excluded in the aggregate.
  This is split regression evidence, not a passing monolithic run.
- Qualification: `PILOT_VALIDATED` only for labeled localhost telemetry/indexed
  log query/display and durable template/incident integration. Actual native
  sampling, protected-original log ingress/receipt recovery, production IdP,
  independent human response acceptance, fleet/capacity and full product remain
  `UNQUALIFIED`. Separate temporary accounts are development review identities.
- Blocker: `NONE` within this four-slice scope. The original race timeout and
  early runner fixture/readback failures are documented; bounded actual store
  readback and unchanged security requirements pass. Existing unrelated
  Sentinel/schema/recovery work was preserved and gains no qualification here.
- Evidence: [plan](docs/plans/OPERATOR-EXPLORATION-REFINEMENTS.md),
  [report/commands/limits](docs/reports/OPERATOR-EXPLORATION-REFINEMENTS.md),
  [final aggregate and28 artifact hashes](artifacts/verification/operator-final-summary.json),
  [installed result](artifacts/verification/operator-installed/summary.json),
  [source hashes](artifacts/verification/operator-source-manifest.json) and
  [installed supplement](artifacts/verification/operator-installed-source-manifest.json).
  Both1,121-file source/build archives match exact manifests and remain unchanged.
  The supplement changes only runner/test diagnostics and identical-fixture
  retries. Authenticated read-only checks also passed on the existing9258 API;
  no service restart or new sample-data seeding. No production operation.
- Next executable action: open the existing localhost console and complete the
  SEC503 worksheet with independently reviewed answers. The implementation is
  complete; native/fleet metric support, closure cohorts and general index
  rebuild retain their separate backlog scope.


OPS-UI-001 generator continuity follow-up —15 November2026:

- Implementation: `IMPLEMENTED` — isolated `scripts/operator_openapi.py` is
  called by the central generator and preserves rule-health, queue filters,
  incident-template contracts and exact histogram query metadata. Copies
  overview-only response metadata to avoid mutating shared legacy log schemas.
  No runtime source, migration, dependency or authorization change.
- Verification: `PASSED` — reproduced23 API tests/one missing-route error;
  after correction23 API checks plus three real disposable-directory generator
  regressions pass/zero skips. Second generation is byte-identical; helper is
  idempotent and leaves unrelated families/shared search responses unchanged.
  Shared regenerated output matches the isolated expected operator delta.
- Qualification: `NOT_APPLICABLE` for generator tooling. Prior bounded runtime
  pilot evidence keeps its archived source; concurrent runtime is not requalified.
- Blocker: `NONE`. Evidence: [generator correction report](docs/reports/OPERATOR-EXPLORATION-REFINEMENTS.md),
  [26 checks/source/API/archive/failure evidence](artifacts/verification/operator-generator-final.json).
- Next executable action: retain API/generator regressions in ordinary checks;
  complete the independently reviewed human SEC503 worksheet separately.

### ENG-002 / SEN-EXPIRY-029 — genuine certificate-expiry pilot — 14 November 2026

- Implementation: `IMPLEMENTED` for the installed expiry qualification harness and complete-current-schema replay; full native Linux/platform remains `IN_PROGRESS`. No new runtime behavior, API contract or migration in this increment.
- Verification: `PASSED` for frozen source002 live acceptance and source001 component/static scope. Runner/Go exit0, two required tests pass, zero live skips, no timeout, unchanged source and complete cleanup. Real signed-leaf expiry denies configuration/telemetry on the exact retained HTTP2 connection and rejects a fresh expired-key handshake. Startup-due automatic renewal persists issuance through503 activation outage, commits generation2 after real prior expiry and replays the exact original into non-owner PostgreSQL29 and actual VictoriaMetrics (query visible10,734ms). Committed revocation denies retained-connection telemetry. Lost issuance/expiry restart exits1 without handler requests and preserves pending bytes/ciphertext/server history.25 scoped race events pass; all six external skips listed/excluded; scoped vet/native/API builds and two evidence-parser regressions pass.
- Qualification: `PILOT_VALIDATED` only for this startup-due automatic-outage/expiry/metric replay and fail-closed preservation slice. Weeks-long renewal threshold crossing, uninterrupted collection, standalone API/proxy, full native/Linux/platform release remain `UNQUALIFIED`.
- Evidence: [Expiry report, all skips/commands and SHA256 pins](docs/reports/SENTINEL-CERTIFICATE-EXPIRY.md), [aggregate](artifacts/verification/sentinel-expiry-final-001.json), [live002](artifacts/verification/sentinel-expiry-live-002.json). Source archives each contain392 declared files;002 changes only expiry test assertions relative to001. Fourteen artifacts are hash-pinned; both archives/manifests/frozen trees match. Ten shared-tree files already diverged at aggregate capture; later tree changes have no inherited qualification. Schema29 replay does not qualify concurrent software inventory.
- Contracts/security: reuse existing enrollment/CSR renewal/new-key activation/configuration/samples/operator-revoke/current SQL readiness. Only initial issuance is backdated to generate a genuine near-expiry leaf; subsequent clocks and TLS validation remain real. Both live child daemons shut down gracefully and are reaped. Retained integer original9007199254740993 remains distinct from float64 VM projection9007199254740992.
- Blocker: `NONE` for this pilot. Expiry before a validated issuance reaches the endpoint strands ordinary recovery; approved same-agent CA/expired-unreceived/expired-pending/history recovery remains absent. Native ENOSPC/EDQUOT/inodes/power/host loss, long/fleet fairness/resources, remaining typed families, signed packages/updates and coordinated actual endpoint/original/store recovery remain required.
- Next executable identity action: define an approved same-agent expired-unreceived recovery contract with prior authority fenced and immutable backlog/intent/keys preserved; keep native disk/fleet and independently active typed-family work under their own acceptance scopes. No production deployment or destructive operation occurred.

Expiry handoff verification passed424 local links,15 artifact hashes,12 Markdown pins, two complete392-file archive/manifest comparisons, runner command discovery and affected diff whitespace; [check002](artifacts/verification/sentinel-expiry-doc-check-002.json). The retained first scan rejected unchanged committed Markdown line-break whitespace at task.md:185; the corrected scan preserves that unrelated line and checks new whitespace. No unrelated application suite was rerun.


### ENG-002 / SEN-RECOVER-029 — retained lost-issuance recovery — 15 November2026

Implementation: IN_PROGRESS. Verification: NOT_RUN for complete slice; initial component attempt failed only an expected409 versus existing412 conflict mapping and remains retained. Qualification: UNQUALIFIED. Blocker: NONE for safe implementation. Scope: ADR019 existing-pending public issuance approval/export, explicit stopped-endpoint intent inspection and protected import followed by ordinary new-key activation, preserving identity/producer/originals. No new generation, migration, CA override or production operation. Plan: [lost issuance recovery](docs/plans/SENTINEL-LOST-ISSUANCE-RECOVERY.md). Frozen406-file source001 is running library/platform races, vet/builds and three required actual expiry/recovery daemon/PostgreSQL/VM scenarios. Next action: inspect source-bound outcomes, fix related failures, retain final hashes/results/limits.


SEN-RECOVER-029 closure — Implementation: IMPLEMENTED for the bounded existing-valid-pending recovery slice; full native/platform IN_PROGRESS. Verification: PASSED for source003 live and source001 component/static/API scope. Qualification: PILOT_VALIDATED for actual stopped-endpoint inspection/import/new-key mTLS activation, non-owner PostgreSQL29 and exact historical metric/actual VM replay; full Linux release UNQUALIFIED. Blocker: NONE for this slice; unissued/expired-pending/key-loss/CA recovery remains absent. [Report](docs/reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md) and [aggregate](artifacts/verification/sentinel-recovery-final-001.json) pin24 artifacts and three406-file snapshots. Live003 runner/Go exit0, three required tests/zero skips, no timeout, unchanged source, complete cleanup; real deferred approval-COMMIT failure returns no export/audit, and revocation after export denies activation while retaining manifest/backlog. Library220/platform16 passing race events; all nine external skips itemized/excluded; scoped vet/native/API builds and23 API/two parser tests pass. First preflight conflict expectation and source002 projection failures remain retained; source003 uses owned workspace TMPDIR and bounded failed-store diagnostics without changing store/TLS/durability. Underlying source002 store failure remains unproven; native pressure qualification is still required. Exact uint64 originals remain separate from float64 metric projections. No new migration or production operation. Next executable action: actual native queue storage-pressure/restart qualification with immutable backlog and explicit loss accounting; preserve independently active software/UI work and unsupported identity/CA/key-loss recovery gates.

Recovery handoff checks passed464 local links,25 artifact hashes, nine Markdown pins, three complete406-file archive comparisons, current recovery runtime/harness identity and affected diff whitespace; [documentation evidence](artifacts/verification/sentinel-recovery-doc-check-002.json). Initial link scan found the old absent PROTOCOL.md target; corrected CONTROL-PLANE links to existing transport documentation and actual ADR014. Concurrent software generator module/call and the new recovery route are preserved; those later generator refinements retain independent qualification. No unrelated frontend/application suite was rerun.


### ENG-002 / SEN-SOFTWARE-029 — typed native software inventory — 15 November 2026

- Implementation: `IMPLEMENTED` for bounded dpkg observation, canonical typed originals, separate encrypted events queue/receipt transport, enrolled scheduling/health/backoff/renewal integration, scoped SQL receipt/snapshot/publication, real React review controls and generated APIs. Overall ENG-002/Linux/platform remains `IN_PROGRESS`.
- Verification: `PASSED` within the [integration report](docs/reports/SENTINEL-SOFTWARE-INVENTORY.md)'s declared scope. Final installed005: real frozen native process observes2039 host packages, mTLS/non-owner PostgreSQL29, retained SQL-failure orphan, independent retry backoff with healthy numeric progress, SIGKILL/restart/exact receipt, independent review and current scope/RLS/atomic-pointer/site/order/partial/disable/revoke negatives; runner/Go exit0, one pass, zero skips, unchanged source and child/database cleanup. Native213 race events/zero skips; scoped platform19 passes/eight external skips excluded; corrective25 passes/zero skips; schema029 actual encrypted archive/independent-key restore19 passes/zero skips; four standalone SQL upgrade/replay/fingerprint checks and23 API checks pass. Frontend177 tests/zero skips, TypeScript/build and17 hydrated intercepted browser cases pass; complete frozen backend vet/build pass.
- Qualification: `PILOT_VALIDATED` only for the bounded native-process/mTLS/PostgreSQL inventory workflow. Browser/delta changes are explicitly synthetic fixtures; schema029 restore uses unusable SQL credential/original references. Full platform/Linux and coordinated actual key/original/VM/VL recovery remain `UNQUALIFIED`.
- Migrations/contracts: additive029; forced RLS/immutable receipts, complete schema/readiness/recovery guards and explicit endpoint-owned records storage. Deferred constraints require receipt/snapshot and reviewed snapshot/current pointer to commit together. Publication reviewer differs from both configuration actors; incomplete or older observations never imply package removal. No host package operation or production deployment.
- Failed/incomplete verification: broad four-package race001 retains767 passes, two fixture failures, eleven skips and a default10-minute platform timeout; outer runner exited143. It is FAILED/incomplete and not broad passing qualification. Corrective/native reruns resolve missing external example snapshot and a report fixture's nonexistent foreign workspace. Remaining unrelated platform races need a separately budgeted continuation. Earlier component/installed/upgrade failures are retained.
- Evidence: [report and reproducible runner](docs/reports/SENTINEL-SOFTWARE-INVENTORY.md), [aggregate artifacts/source/archive pins](artifacts/verification/sentinel-software-final-029-001.json), [operation/recovery contract](docs/sentinel/SOFTWARE-INVENTORY.md), [ADR017](docs/decisions/SENTINEL_TYPED_SOFTWARE_INVENTORY.md). Source basef832b43 plus exact frozen file identities; subsequent shared changes do not inherit verification.
- Blocker: `NONE` for continued safe implementation. Remaining supported package-manager/held-package/batching/reclamation, FIM/security/container/database/hardware/network, resource/fleet/storage/host-loss, signed packages/update/rollback, coordinated actual restore and production gates remain open. Concurrent approved lost-issuance recovery keeps its independently owned evidence.
- Next executable action: define typed read-only FIM observation plus independently reviewed policy/baseline integration using the existing native original/receipt architecture; preserve separate storage/fleet and full-regression gates and the entire ENG-002 backlog.

Final software documentation/contract handoff:453 local links,29 artifact pins,two complete frozen-source archives,1432 API references and183 unique operation checks pass; the separated software generator is consistent. Final frontend source identities stay unchanged across check/177 tests/build. [Retained check](artifacts/verification/sentinel-software-doc-check-029-001.json). Later shared operator/alert-health changes remain outside installed005 qualification. Full platform/build objective remains open.


### ENG-002 / SEN-FIM-030 — explicit native file integrity — 15 November 2026

- Implementation: `IMPLEMENTED` for bounded explicit-file/local-allowlist SHA256/metadata capture, shared typed queue/original/receipt, enrolled lifecycle/health, additive030 and independently reviewed baseline APIs/React controls. Overall ENG-002/Linux/platform remains `IN_PROGRESS`.
- Verification: `PASSED` in the [integration report](docs/reports/SENTINEL-FILE-INTEGRITY.md)'s declared frozen scope. Installed002 runner/Go exit0, one required pass/zero skips, unchanged source and own-child/database cleanup: actual private-file content/mode/replacement/missing/reappearance/parent replacement and budget-failure capture through real native process/mTLS/non-owner PostgreSQL30; forced SQL orphan/SIGKILL/restart/exact receipt, independent review, detached snapshot/receipt COMMIT rejection, category/RLS/site/sequence/capture/disable/revoke/forged-health negatives. Native003301 race events/zero failures/one excluded storage skip; platform00273 passes/nine listed external skips excluded. Actual encrypted SQL archive/independent-key restore19 events/zero skips; three standalone SQL upgrade/replay/fingerprint checks, full frozen backend vet/native/API build and26 API checks pass. Frontend188 tests/zero skips, check/build and19 intercepted hydrated browser checks pass. Component collector169/review47 race events supplement their independent scopes.
- Qualification: `PILOT_VALIDATED` only for the bounded installed native observation/baseline workflow. Browser inputs and component observations are labeled fixtures; archive originals/credentials/key references are unusable SQL metadata fixtures. Complete Linux/platform, coordinated actual endpoint/original/VM/VL/key restore and production acceptance remain `UNQUALIFIED`.
- Migrations/security: additive030 extends existing receipt category gate, forced-RLS FIM snapshots/current baselines, category-correct and current authority fences, deferred atomic commit constraints, grants/current complete-ledger/checkpoint/recovery guards. Normal collection never approves baseline; reviewer differs from both configuration actors; incomplete/changed-policy/changed-parent observations infer no deletion. Original software canonical bytes and existing source/evidence preserved.
- Failures retained: native001297 passes/three failing runtime fixture events/two skips used1MiB below provisioned8MiB health minimum; corrected fixture only. Collector export regression caught omitted local-path privacy glue; fixed. API00122 passes/one missing concurrent rule-health-route error; owner's generator correction yields26 passing checks. Earlier broad software race timeout stays FAILED/incomplete; no full-backend-race success is claimed.
- Evidence: [aggregate and four complete source archives](artifacts/verification/sentinel-fim-final-030-001.json), [operating contract](docs/sentinel/FILE-INTEGRITY.md), [ADR020](docs/decisions/SENTINEL_FILE_INTEGRITY.md), [plan](docs/plans/SENTINEL-FILE-INTEGRITY.md). Basef832b43 plus exact frozen file identities; later shared-tree changes inherit no qualification. No production operation occurred.
- Blocker: `NONE` for further safe engineering. Recursive watch/rescan/overflow, reviewed rule-to-incident/evidence acquisition, typed FIFO fairness/batching/reclamation, native security/container/database/hardware/network profiles, pressure/fleet/resources, signed releases/updates and full recovery/production gates remain unfinished.
- Next executable action: finish independently active enrolled storage pressure; define the next deterministic native security/event and reviewed FIM incident/evidence contract under the existing integration architecture, preserving the complete ENG-002 backlog.

Final FIM handoff:539 local links,49 artifact pins, four complete archives (795/795/795/794 files),1474 API references and186 unique operations pass;20 integrating core files still match final installed002 source. Runner help/Python compilation and affected whitespace pass. [Documentation evidence](artifacts/verification/sentinel-fim-doc-check-030-001.json). Later concurrent pressure/operator/log changes retain separate scope.

Discovered backlog — ENG-002 / SEN-SOFTWARE-ORDER: Implementation `NOT_STARTED`; Verification `NOT_RUN`; Qualification `UNQUALIFIED`; Blocker `NONE`. Existing software latest-summary ordering uses RFC3339Nano string order, which misorders whole-second and fractional timestamps. New FIM summaries use timestamp order with a regression. Next action: fix software ordering in its own bounded source/test increment without altering previous frozen evidence.


### ENG-002 / SEN-STORAGE-001 — native known failed staging and kernel pressure — 15 November2026

- Implementation: `IMPLEMENTED` for current-writer prepublication cleanup, preserved ambiguity and an isolated source-bound tmpfs runner/test. Full SENTINEL/platform remains `IN_PROGRESS`. No format, API, store, identity or migration change. Existing/concurrent FIM and other work are preserved. [ADR021](docs/decisions/SENTINEL_FAILED_PUBLICATION.md), [plan](docs/plans/SENTINEL-NATIVE-STORAGE-PRESSURE.md), [runbook](docs/sentinel/STORAGE-PRESSURE.md).
- Verification: `PASSED` within the frozen declared scope. Kernel003 passes six metric/log/software × byte/inode ENOSPC cases, zero skips, actual SIGKILL/reap and new-process recovery, exact admitted file/canonical hashes and next-sequence/local matching-receipt checks; Docker/test/runner exit0, no timeout, confirmed cleanup. Native003 passes312 race test/subtest events in four libraries, with two explicit excluded skips; scoped vet/native build exit0. Kernel race-suite skip passes independently without race; actual dpkg-query comparison is not exercised here.
- Qualification: `PILOT_VALIDATED` only for known failed-staging and bounded native queue/kernel/process semantics. Full Linux/platform remains `UNQUALIFIED`. Metric checkpoint failure invokes the actual writer directly; logs and matching receipts are fixtures. No actual enrolled daemon/central store pressure or media/host-loss durability is claimed.
- Failed history: original writer baseline001 exits1 with retained staging in metric/software byte cases (four other cases pass); native002 exits1 after concurrent FIM export failure (311 passes/one failure/two skips), corrected by its owner and passed in native003. Both failed source/log records remain retained. Kernel001/002 and native001 retain their earlier passing scopes.
- Evidence: [source identities, scope, commands and14 SHA256 pins](docs/reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md), [aggregate46 companion pins](artifacts/verification/sentinel-pressure-final-001.json). Final kernel/native archives each contain793 frozen files including the runner; all declared files stayed unchanged during each run. Later concurrent tree changes do not inherit qualification.
- Blocker: `NONE` for safe continuation. Rejected observations are not a persisted loss ledger. EDQUOT, ext4/xfs journal/fsync/close faults, crash during publication, power/host/key loss, prolonged/fleet/resource acceptance, signed releases/updates and coordinated actual endpoint/original/store recovery remain open. No production operation.
- Next executable action: qualify enrolled daemon/actual ingestion-store delivery under bounded queue pressure and prolonged offline replay, measuring live/historical fairness and durable rejection/loss reporting; preserve separately owned FIM work.

Final SEN-STORAGE-001 handoff checks pass45 local links,14 Markdown artifact pins,46 aggregate companion hashes,task/ADR anchors,owned source identities,affected whitespace,Python runner compilation and Go formatting. [Retained check](artifacts/verification/sentinel-pressure-doc-check-001.json). Four concurrently changed test files are itemized in that check; final archived results do not qualify the entire current shared tree. Queue writer/test/runner identities still match both final captures.


### ENG-002 / SEN-STORAGE-002 — enrolled native metric pressure/replay — 15 November2026

Implementation: IN_PROGRESS for a bounded installed metrics acceptance harness (no new product protocol/store/schema). Verification: FAILED for retained attempts001/002; final003 running. Qualification: UNQUALIFIED pending complete actual enrolled process/mTLS/restricted PostgreSQL30/VictoriaMetrics result. Blocker: NONE. [Plan](docs/plans/SENTINEL-ENROLLED-STORAGE-PRESSURE.md). Real private tmpfs byte/inode failure paths are exercised with an actual native executable, then preserved producer/backlog restarts in the same container. Initial failures are harness defects: Docker archive API omitted tmpfs files; later query assertion used a fixture name instead of actual memory.total. Corrected without weakening product security/storage checks. Frozen archives/results retain failures; repeated kernel/component checks cover the extended runner. Next: inspect final installed003, fix related defects, retain hashes/cleanup/exclusions and update qualification. Long/fleet backlog fairness, logs/typed installed pressure, durable rejected/loss ledger, media/power/host/key loss and full Linux production gates remain open.


SEN-STORAGE-002 closure supersedes the preceding in-progress status; failed history remains retained.

- Implementation: `IMPLEMENTED` for the bounded enrolled metrics pressure/replay acceptance harness, private disposable runner environment and complete Go-output evidence parsing. No product API/schema/migration or production change. Full native/platform remains `IN_PROGRESS`.
- Verification: `PASSED` for installed004: actual separate native process/private tmpfs byte and inode exhaustion, restart/reap, unchanged identity/producer/canonical originals, real mTLS/non-owner PostgreSQL30 receipts and historical VictoriaMetrics query; root plus two case pass events, zero skips, clean runner/test exit0, no timeout and confirmed owned-container cleanup. Component004 passes318 scoped race events with two excluded skips (`TestNativeQueueStoragePressure` passes independently; actual dpkg comparison is outside this increment), plus vet/native build. Kernel004 passes six cases/zero skips; parser regressions pass two tests/zero skips. These archives retain independent source scopes; no full backend or current-tree suite is claimed.
- Qualification: `PILOT_VALIDATED` only for this short three-admitted-sample installed metrics path with an embedded receiving API. Full Linux/platform remains `UNQUALIFIED`; tmpfs/restart evidence does not establish media or host-loss durability.
- Evidence: [Report with16 direct artifact pins](docs/reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md), [aggregate47 companion pins](artifacts/verification/sentinel-pressure-enrolled-final-001.json), [runbook](docs/sentinel/STORAGE-PRESSURE.md). Final installed snapshot contains797 files and stayed unchanged during execution. At handoff, concurrent `sentinel_runtime.go` and `sentinel_software.go` changes differ from that archive; owned test/runner/writer/parser identities still match.
- Failed history: installed001 omitted tmpfs inspection; installed002 queried the wrong metric; installed003 Go cases passed but runner failed parsing split output, exit1. The incomplete003 result and separate failure/cleanup supplement remain unqualified. Final004 fixes these harness defects without weakening storage/security acceptance. Initial scratch preflight failure remains retained.
- Blocker: `NONE` for this increment. Durable rejected/loss accounting, installed log/typed pressure, prolonged/fleet replay fairness and CPU/RSS, signed packaging/update/rollback, standalone API/proxy and media/power/host/key/coordinated-store recovery remain open.
- Next executable action: define and implement durable capacity/rejection accounting with honest disk-full semantics, then qualify extended replay/fairness and remaining release gates. Preserve independently active FIM/software/operator work.

SEN-STORAGE-002 [handoff check](artifacts/verification/sentinel-pressure-enrolled-doc-check-002.json) records documentation links/anchors,16 Markdown pins,47 companion hashes,797 archived file identities, owned source/formatting/Python checks and the two concurrent runtime/software changes. The initial001 checker incorrectly included unrelated historical trailing whitespace; its failed result is retained and the check scope corrected without editing that line. It does not extend qualification to changed files or the full current tree.

### ENG-002 / SEN-FIM-INCIDENT-030 — explicit FIM investigation incident — 15 November2026

- Implementation: `IMPLEMENTED` for current-authorized FIM comparison→ordinary incident, bounded server-generated provenance, transactional audit/change/two-cache deduplication, real React create/exact retry/source disclosure and generated API. No migration or production operation. [ADR022](docs/decisions/SENTINEL_FIM_INCIDENTS.md), [plan](docs/plans/SENTINEL-FIM-INCIDENTS.md), [operating contract](docs/sentinel/FILE-INTEGRITY-INCIDENTS.md).
- Verification: `PASSED` within the [report](docs/reports/SENTINEL-FIM-INCIDENTS.md)'s declared scopes. Final installed005: actual separate native process/private file changes/mTLS/non-owner PostgreSQL30, source-linked incident and ordinary detail, deferred COMMIT rollback, exact/fresh-key retries after baseline advancement, reviewer/configuration-approver withdrawal and disable/revoke denial; runner/Go/build exit0, one required pass/zero skips, unchanged800-file snapshot and own-child/database/role cleanup. Platform00598 passing race events/ten individually excluded external skips. Frontend191 tests/zero skips, eight hydrated offline browser checks, TypeScript/build,26 API/regeneration checks and complete frozen backend vet/build pass. Prior full-backend races remain FAILED/incomplete; no broader pass is claimed.
- Qualification: `PILOT_VALIDATED` only for the bounded actual FIM/native/mTLS/PostgreSQL incident workflow. Browser/component observations and SQL timestamp rows are explicit fixtures. Overall ENG-002/Linux/platform and coordinated actual recovery/production remain `IN_PROGRESS / UNQUALIFIED`.
- Evidence: [aggregate58 artifact pins](artifacts/verification/sentinel-fim-incident-final-030-001.json), three complete source archives and134 UI/API/test/runner/contract file identities; basef832b43 plus exact frozen identities. Initial scratch absence, typing/reply-order assertion failures, nonexistent lab administrator and two browser selector failures remain retained; corrected without credential changes or relaxed product checks. Final provenance compares both originals and their actual approved configuration actors; priority accepts exactly one enum value and source ID must match the agent. Later shared-tree changes inherit no qualification.
- Software-order follow-up supersedes the earlier NOT_STARTED entry: implementation `IMPLEMENTED`, verification `PASSED` for memory and actual PostgreSQL temporary-row query including18 nanosecond observations/second rollover/opposing IDs/latest16/workspace/agent filters; standalone qualification `UNQUALIFIED`. Original source timestamps/bytes remain intact; no installed software-slice qualification is inferred.
- Blocker: `NONE`. Next executable action: finish/qualify independently active SEN-STORAGE-003 durable capacity accounting, then reviewed deterministic event/rule and remaining replay/fleet/release/recovery gates. Preserve the full ENG-002 backlog and independently active operator/log work.

Final [FIM incident handoff check](artifacts/verification/sentinel-fim-incident-doc-check-003.json):31 local links,58 artifact pins, both800-file archives,134 archived UI/contract identities, owned-source equality, scoped FIM API regeneration and affected whitespace pass. Eight concurrent shared UI/API changes and an independently active report-route/three-schema generator difference are itemized and excluded. Initial whole-tree handoff001/002 failures remain retained. This closes the bounded FIM incident increment without qualifying newer capacity/report source or the full platform.

Discovered follow-up — ENG-002 / INC-PRIORITY-VALIDATION: Implementation `NOT_STARTED`; Verification `NOT_RUN`; Qualification `UNQUALIFIED`; Blocker `NONE`. Generic incident creation still uses substring matching for priority and can admit a multi-value string. This new FIM endpoint rejects it. Next action: tighten the existing generic incident enum validation with a bounded API regression without changing incident lifecycle or unrelated work. Evidence: `backend/internal/platform/actions.go` incident create branch, source inspection only.

### ENG-002 / INC-PRIORITY-VALIDATION — exact incident priorities — 15 November 2026

This closure supersedes the preceding source-inspection follow-up.

- Implementation: `IMPLEMENTED` — exact P1–P4 validation shared by manual incident creation, incident-template creation and queue/shared-view filters. Reject multi-value and malformed priorities before new records are published; preserve existing authorization, transactions and historical rows.
- Verification: `PASSED` — frozen source of 806 files source scope:22 passing race test/subtest events, zero failures/skips, platform vet and API build exit 0. New authenticated HTTP checks verify all accepted values and unchanged incident/template/audit/UI-change counts after rejection. Existing template review/application, idempotency, incident lifecycle/ownership, response scope and service-priority revocation regressions pass. One PostgreSQL 17 standalone response-projection fixture is included; live incident pgx/RLS and browser acceptance were not run.
- Qualification: `UNQUALIFIED` for installed/production use; full ENG-002 remains `IN_PROGRESS / UNQUALIFIED`.
- Blocker: `NONE` for this correction. No migration, dependency, production operation or frontend change.
- Evidence: [Report](docs/reports/INCIDENT-PRIORITY-VALIDATION.md), [source-bound commands/results/archive](artifacts/verification/incident-priority-verification-001.json). All captured files remained unchanged and matched the shared tree at run end. Initial memory-audit fixture failure and subsequent real multi-value baseline failures are retained with hashes. An earlier separate capacity-check compilation failed because `/tmp` was full; using existing workspace cache/scratch then passed scoped capacity races, without extending its installed qualification.
- Next executable action: finish SEN-STORAGE-003 corruption/recovery/enrolled accounting qualification and retain its independent results, then deterministic native event/rule coverage and the full platform release/recovery backlog. Preserve active operator/log work and earlier full-backend `FAILED/incomplete` evidence.

Final [handoff check](artifacts/verification/incident-priority-doc-check-001.json)
passes report links, retained log/archive hashes, all 806 archived source identities,
changed-code equality, required new regression events and affected diff whitespace.
Later shared changes to `incident_closure_reports_test.go` and
`sentinel_pressure_live_test.go` are itemized and do not inherit this verification.

### ENG-002 / SEN-STORAGE-003 — native metric capacity accounting — 15 November 2026

Implementation: `IN_PROGRESS`; verification: `NOT_RUN`; qualification: `UNQUALIFIED`; blocker: `NONE`. [ADR-023](docs/decisions/SENTINEL_CAPACITY_ACCOUNTING.md) and [plan](docs/plans/SENTINEL-CAPACITY-ACCOUNTING.md) define bounded authenticated preallocated lock metadata, durable metric-admission-refusal lower bounds, unclean-session uncertainty and existing heartbeat/operator integration. Preserve queue original/state/identity/receipt semantics and concurrent FIM/operator work. No database migration or production change. Next: implement metric accounting and run actual private-tmpfs/enrolled persistence plus failure/restart/API/console checks; long/fleet, log/typed, media/release/coordinated recovery remain open.

SEN-STORAGE-003 closure — Implementation: `IMPLEMENTED` for metric capacity-refusal lower bounds, authenticated preallocated lock slots/session gaps, fail-closed accounting, safe startup inspection and existing heartbeat/SQL/operator/API integration. Full SENTINEL/platform `IN_PROGRESS`. Verification: `PASSED` for final installed003/component003/platform003/kernel003 and auxiliary002. Qualification: `PILOT_VALIDATED` only for the short metric/private-tmpfs/actual-daemon/mTLS/non-owner PostgreSQL30/VictoriaMetrics path; full Linux release `UNQUALIFIED`. Blocker: `NONE`.

Evidence: [report](docs/reports/SENTINEL-CAPACITY-ACCOUNTING.md), [aggregate124 companions](artifacts/verification/sentinel-capacity-final-001.json), [ADR-023](docs/decisions/SENTINEL_CAPACITY_ACCOUNTING.md), [runbook](docs/sentinel/STORAGE-PRESSURE.md). Final installed has root plus two pass events/zero skips, runner/test exit 0, no timeout, unchanged frozen source806 files and complete owned cleanup. Byte case reports29 sample/30,653 measurement refusal lower bounds and one uncertain restart; inode failure reports0 ordinary refusals with one uncertain restart, preserving originals and actual receipts/query/fresh collection. Component332 scoped library race events/two excluded skips, platform three races/zero skips, kernel six cases/zero skips, frontend eight component tests/typing/build,23 API/two parser tests and frozen regeneration pass. Scoped vet/native/API builds pass. Auxiliary source197 files is independent; concurrent operator/local-log changes receive no qualification.

Retained failures: isolated old outbox with current corruption regressions fails orphan-checkpoint and missing-state cases (root plus two fail events, Go exit1). Final startup validates accounting before any recovery and refuses retained metadata without state. Earlier captures001/002 retain their pre-correction scopes. Auxiliary001 passes individual checks but runner exits1 after concurrent operator helper/regeneration drift; auxiliary002 aligns/freeze-checks API bytes and passes. Initial Node PATH failure127 is recorded and corrected using existing Node 24.16.0. Failed/partial history remains pinned rather than promoted to passing verification.

No new database migration, ingestion endpoint, store, collector, external dependency or production change. Preserve lock metadata with state/originals/keys; older strict receivers require receiver-first upgrade, and an old agent is not an accounting-preserving rollback. Metric counters are admission-refusal lower bounds, not total source loss. Next executable action: a bounded extended offline replay exercise with actual stores, concurrent fresh observations and queue/drain/resource/fairness bounds, followed by checkpoint-aware log/typed accounting. Signed packages/update/rollback, supported estate, full regression and media/power/host/key/coordinated store recovery remain separate open gates.

### ENG-002 / SEN-STORAGE-003-RECOVERY — accounting inspection and recovered contact

15 November 2026. Accounting authentication now precedes orphan-checkpoint/history writes; nonempty accounting with missing state cannot create replacement state. One-slot recovery preserves authenticated lower bounds/rejection time under a new uncertain reporting baseline. Actual native/private-tmpfs slot corruption/restart resumes mTLS/non-owner PostgreSQL30 contact and new sample delivery. Earlier capacity/operator/log work retains its independent scope.

| Field | Recorded result |
| --- | --- |
| Implementation | `IMPLEMENTED` — inspection preservation and recovered accounting/contact |
| Verification | `PASSED` — final native332 passing race events/two itemized exclusions; three platform races/zero skips; six kernel cases/zero skips; installed byte/inode cases, three events/zero skips; scoped vet/builds and two parser tests |
| Qualification | `PILOT_VALIDATED` — bounded private-tmpfs/native/mTLS/PostgreSQL30/VM metric recovery only; full ENG-002/Linux/platform remains `IN_PROGRESS / UNQUALIFIED` |
| Blocker | `NONE` for this increment; long/fleet/resources, supported estate/full regression, signed release and coordinated actual recovery gates remain open |
| Evidence | [Recovery report](docs/reports/SENTINEL-CAPACITY-RECOVERY.md), [aggregate49 companions/four archives](artifacts/verification/sentinel-capacity-recovery-final-001.json), [documentation/archive check](artifacts/verification/sentinel-capacity-recovery-doc-check-002.json), [source-alignment failure](artifacts/verification/sentinel-capacity-recovery-doc-check-001.json), [ADR-023](docs/decisions/SENTINEL_CAPACITY_ACCOUNTING.md) |
| Next action | Bounded extended offline replay with actual stores, concurrent fresh observations and measured queue/drain/fairness/resource bounds, then checkpoint-aware log/typed accounting |

Final installed byte recovery preserves28 sample/29,596 measurement refusal lower bounds and exact last-refusal time, discloses a changed baseline/uncertainty and resumes SQL contact/new receipts. Inode write ambiguity remains0 ordinary refusals plus uncertainty. Runner/test exit0, no timeout, unchanged frozen807-entry source, reaped writers and complete owned-container cleanup. Four archives match their manifests and all five owned source files match at collection. Reset-counter prototype001/002 and baseline startup failures remain historical; no full-current-tree qualification follows from them. No migration, API-format/dependency change or production operation. Preserve concurrently updated original accounting/operator/log records and earlier failed/incomplete full-backend verification.

At collection, all captured sources matched. Subsequent concurrent replay work changed daemon/outbox selection and added metric delivery; source-alignment handoff001 is `FAILED` for the changed outbox file and remains retained. Startup/accounting recovery code is unchanged by that delta, but current replay requires separate qualification. Documentation/archive check002 verifies scoped links, nine Markdown pins,49 companion hashes and3,228 archived input identities plus formatting; its scope excludes current-source equivalence. Documentation qualification is `NOT_APPLICABLE`; it adds no product qualification beyond the archived pilot.

SEN-STORAGE-003 [handoff verification](artifacts/verification/sentinel-capacity-doc-check-001.json) records scoped documentation links/anchors,24 Markdown pins,124 companion hashes, complete final archived input identities, owned source/formatting/Python checks and concurrent drift. No full current-tree or production qualification is inferred.

SEN-STORAGE-003 final004 supersedes final003 for preserved one-slot recovery and the complete current increment. Implementation `IMPLEMENTED`; verification `PASSED` for installed004/component004/platform004/kernel004 and unchanged auxiliary002; qualification `PILOT_VALIDATED` for the bounded metric/process/store scope; full Linux/platform `IN_PROGRESS / UNQUALIFIED`; blocker `NONE`. Final installed root plus two pass events/zero skips, exit0/no timeout/807 frozen files/cleanup; byte case retains29 sample/30,653 measurement refusal lower bounds. Its additional actual daemon corruption/reopen preserves those authenticated lower bounds under a new uncertain baseline and resumes mTLS/PostgreSQL contact plus fresh sample delivery. Conservative recovered-session count is not proof of another process crash. Earlier003's recovery-baseline reset is historical and does not qualify preservation.332 library races/two itemized excluded tests, three platform races, six kernel cases and existing eight frontend/23 API/two parser checks plus scoped vet/build/type/regeneration pass.

[Final report](docs/reports/SENTINEL-CAPACITY-ACCOUNTING.md) and [aggregate155 companion pins](artifacts/verification/sentinel-capacity-final-002.json) retain24 direct hashes, earlier aggregate/failed handoff and final source identities. Initial handoff001 failed on concurrent owned-source changes, not promoted to a pass. [Final handoff check](artifacts/verification/sentinel-capacity-doc-check-002.json) records final/archive/owned equality and unrelated shared-tree drift. Independently produced recovery/operator artifacts and unexecuted full-tree/browser/production paths receive no qualification. Next remains bounded extended offline replay/fresh-data fairness/resource acceptance, followed by checkpoint-aware log/typed accounting and signed release/coordinated recovery gates. No migration/production change.

### ENG-002 / SEN-TRANSPORT-001 — paced uploads and bounded network time — 15 November2026

The native client no longer consumes its network timeout during deliberate local
byte pacing. A finite size/rate wall deadline, certificate/caller caps and separate
single telemetry/control slots preserve stalled-network bounds and control
progress. All original bytes/keys/event IDs and exact receipt deletion remain.

| Field | Recorded result |
| --- | --- |
| Implementation | `IMPLEMENTED` — existing-client deadline and bounded request correction |
| Verification | `PASSED` — native349 library race events/two excluded environment skips; platform three and expanded nine races/zero skips; scoped vet/native/API builds; installed byte/inode root plus cases three events/zero skips, exit0/no timeout/complete owned cleanup |
| Qualification | `PILOT_VALIDATED` for existing-bandwidth native/mTLS/PostgreSQL30/VM pressure/restart regression only; low-rate sustained native/store and full Linux/platform `UNQUALIFIED` |
| Blocker | `NONE` for further safe work |
| Evidence | [Report](docs/reports/SENTINEL-PACED-TRANSPORT.md), [plan](docs/plans/SENTINEL-PACED-TRANSPORT.md), [aggregate47 companions](artifacts/verification/sentinel-paced-transport-final-001.json); final native/platform/installed815-input archives and retained failures |
| Next action | Actual low-rate native/store replay with concurrent collection/control traffic and measured service/arrival/fresh-receipt/resource bounds under the existing metric replay plan |

The actual mTLS component fixture reopens an encrypted spool and sends its exact
2915-byte uint64-counter sample in3.337 seconds at1024 B/s with a one-second
network budget, while heartbeat/configuration progress. Its receipts are synthetic.
Stalled headers/body/early response/socket write, busy slot/caller cancellation,
exact retry and finite wall/expiry/network budget tests pass. Two library skips
require independent kernel/dpkg environments and are excluded. Initial invalid
counter fixture and genuine old-client timeout are retained; platform001 concurrent
unfinished replay-test compilation and platform003 default /tmp ENOSPC failures
remain failed. Corrective platform004 uses private workspace scratch and passes.
No migration, API envelope/endpoint, dependency or production operation. Preserve
independently active metric replay, accounting, operator and incident work; earlier
failed/incomplete full-backend races stay failed. Signed releases, standalone
API/proxy, checkpoint-aware log/typed accounting and coordinated actual recovery
remain open.

SEN-TRANSPORT-001 [handoff check](artifacts/verification/sentinel-paced-transport-handoff-001.json) passes22 scoped links, seven initial direct pins,47 companion hashes,2445 archived source identities and all seven owned Go-file/formatting checks. Concurrent replay live-test drift remains outside current-tree qualification.


### ENG-002 / SEN-REPLAY-001 — bounded native metric replay — 15 November 2026

Implementation: `IN_PROGRESS`. Verification: `PARTIAL` — frozen native349 race test/subtest events pass with two explicit external skips; frontend195 tests, typing/build, API23/parser4 and regeneration pass. New actual mTLS ordering/freshness checks pass two tests. Installed001 fails at harness compilation; installed002 fails its resource measurement, which includes the race-test parent before exec. A real isolated fork/exec probe establishes that discrepancy. Corrected resource monitor and installed003 are running; no installed qualification is claimed yet. Qualification: `UNQUALIFIED`. Blocker: `NONE` for safe work.

[ADR-025](docs/decisions/SENTINEL_METRIC_REPLAY.md) and [plan](docs/plans/SENTINEL-METRIC-REPLAY.md) retain full scope: existing-spool historical/current-run opportunities, independent retries, bounded attempts/shared bandwidth, renewal fencing, exact receipts and newest-source reporting. No migration or production operation. Failed originals are retained; the current-run classification is admission after startup, not proof of a fresh source clock.

Evidence: `artifacts/verification/sentinel-replay-native-001.json`, `sentinel-replay-auxiliary-001.json`, `sentinel-replay-installed-001.json`, `sentinel-replay-installed-002.json` and the separate platform logs retain their exact scopes and failed history. Next: inspect complete installed003, fix related failures, retain source/resource/cleanup evidence, complete integrated regressions, and continue full ENG-002 collector/recovery/release work.

SEN-REPLAY-001 closure supersedes that in-progress entry within the bounded slice.
Implementation: `IMPLEMENTED`. Verification: `PASSED` for frozen native002349 race
events/two itemized exclusions, platform00176 events/11 installed exclusions,
auxiliary001195 frontend/23 API/four parser tests plus typing/build/regeneration,
and installed004 three required pass events/zero skips, clean exits/no timeout/
reaped writers/unchanged source. Qualification: `PILOT_VALIDATED` for two actual
32-original native/mTLS/non-owner PostgreSQL30/VM replay cases only. First current
receipts arrive0.869/0.745s after restart before historical drain; originals drain
in12.099/11.914s, peak native RSS19,013,632/20,062,208 bytes. Exact hashes, producer,
durable retry receipts and newest SQL source pair remain preserved. Blocker:
`NONE` for safe development; full ENG-002/Linux/platform stays `IN_PROGRESS /
UNQUALIFIED`. No migration/production operation.

[Report](docs/reports/SENTINEL-METRIC-REPLAY.md) and
[aggregate](artifacts/verification/sentinel-replay-final-001.json) retain final
archives and failed installed001/002/resource probe/initial socket attempts.
Full-backend001 is separately `FAILED` before test execution because the workspace
filled; tool-approved clearing of only the disposable Go cache preserves all
source/evidence/spools/keys. Backend002 finished `FAILED`:2172 pass/49 exclusions/
six configuration-fixture failures; vet/build pass. Corrected fixtures/current
configuration tests pass separately in the configuration component capture; no
full-backend passing claim. Later shared changes do not inherit the archived pilot.
Next: installed configuration acceptance, then verified deterministic
security mappings and remaining installed/estate/fleet/release/actual recovery
requirements. Preserve independently active operator and native publication work.

### ENG-002 / SEN-TRANSPORT-002 — full system-source minimum-rate native replay — 15 November2026

| Field | Recorded result |
| --- | --- |
| Implementation | `IMPLEMENTED` — actual installed minimum-bandwidth verification harness; no product behavior change |
| Verification | `PASSED` — final installed002 one required test/zero skips, runner/Go exit0/no timeout, native/API builds and native/platform vet; unchanged818-input source |
| Qualification | `PILOT_VALIDATED` — bounded full configured system-source native/mTLS/non-owner PostgreSQL30/VM exercise at1024B/s; full ENG-002/Linux/platform remains `IN_PROGRESS / UNQUALIFIED` |
| Blocker | `NONE` for further safe work |
| Evidence | [Report](docs/reports/SENTINEL-MINIMUM-BANDWIDTH.md), [plan](docs/plans/SENTINEL-MINIMUM-BANDWIDTH.md), [aggregate19 companions](artifacts/verification/sentinel-minimum-bandwidth-final-001.json), retained installed001 failure, final source and observation/hash trace |
| Next action | Checkpoint-aware log/typed admission/gap accounting under the existing reliability work, then remaining native CPU/core collector, estate and release/recovery gates |

Full initial profile:1063 measurements/all eight configured raw source capabilities,
178123-byte canonical seed plus one actual-daemon observation, settled SIGKILL/reap
and actual process restart retaining producer/key/originals. The current-run receipt
arrives204.420 seconds after restart while history remains. Both historical exact
receipts/originals drain in560.257 seconds;18 heartbeat/two configuration retrieval
receipts and actual separately approved revision2 application pass during upload.
Native peak RSS19079168 bytes/eight threads/average CPU0.197208% of one CPU; peak
ciphertext766662 bytes/four files under16MiB/128-record queue. Two unacknowledged
current files remain authenticated on local reopen; this is not full queue drain.

Historical early503 fault reads64 bytes then closes its connection; it is not a
whole control-plane/network outage or capacity/source-loss count. One seed is an
actual in-process kernel observation; later data uses real separate native daemons.
API/domain is embedded with fixture requester/reviewer identities; no IdP/proxy/
fleet/all-collector/media qualification. Initial001 failed an incorrect expectation
of redundant configuration fetch on cached restart; revised002 uses actual approved
configuration during upload. Failure is retained. No migration/dependency/new API
or production operation; preserve independently active replay/operator work.

The source inspection reconfirms the existing audit's missing explicit native CPU
utilization percentage: raw ticks/transitions and float64/ms VM projection exist;
exact originals retain uint64/nanosecond metadata. That source-only gap is recorded
in the detailed backlog and does not erase the bounded transport/resource pilot.


### ENG-002 / SEN-STORAGE-004 — durable typed snapshot refusal accounting — 15 November2026

- Implementation: `IMPLEMENTED` for independent software/FIM snapshot refusal lower bounds in the existing authenticated fixed-slot typed queue, restart/gap recovery, fail-closed inspection and shutdown error propagation; existing heartbeat/operator/API/console integration reports the shared queue once even with both collectors disabled.
- Verification: `PASSED` for final native002358 library race test/subtest events (two explicit external skips), kernel001six real byte/inode ENOSPC cases with typed software assertions, platform00489 API race events (13 named exclusions), installed004one required actual daemon/mTLS/non-owner PostgreSQL30 test/zero skips, full frozen backend vet/builds,196 frontend tests/check/build and29 Python schema/parser/API tests. Source archives and exact failures are in [the report](docs/reports/SENTINEL-TYPED-CAPACITY.md).
- Qualification: bounded logical-capacity native/process/store loop `PILOT_VALIDATED`; full ENG-002/Linux/platform remains `IN_PROGRESS / UNQUALIFIED`. Kernel cases use local fixture ACKs; they do not qualify enrolled typed kernel ENOSPC. Counters are refused snapshot attempts, not distinct changes or package/file/log/downtime loss.
- Blocker: `NONE`. No migration/dependency/new endpoint or production operation. Current disabled-collector ingestion fences remain intact; originals replay before disabling and unacknowledged files remain retained.
- Evidence: installed004823 unchanged frozen inputs,29 software/31 FIM refusal lower bounds, SIGKILL/reaped restart with one unclean gap, exact original/SQL receipt, approved config2 with both collectors disabled and shared accounting retained, final local empty queue, native/runner/build exits0/no timeout. Six direct report hashes and aggregate73 companions retain null-package/missing-session/invalid-reserve fixtures, default-/tmp ENOSPC failures and earlier captures. Earlier full-backend race failures remain `FAILED/incomplete`.
- Next executable action: checkpoint-aware log backpressure/gap accounting without treating unread retryable bytes as dropped events, then remaining typed enrolled-pressure/fleet/resources/estate/signed-release/coordinated actual recovery gates. Preserve independently active operator/replay/log work.

SEN-STORAGE-004 [handoff inspection](artifacts/verification/sentinel-typed-capacity-doc-check-001.json) verifies13 original links, six primary pins,73 companions, ten archives/8216 file identities and15 owned current inputs; final backend/runner match the current tree and only the plan closure differs. The report additionally pins the inspection itself. This does not qualify unrelated current-tree work or a production release.


### ENG-002 / SEN-STORAGE-005 — checkpoint-aware log pressure and gaps — 15 November2026

- Implementation: `IMPLEMENTED` for separate durable blocked-attempt/attempted-byte, source-gap and oversized-read lower bounds in the existing encrypted log queue; authenticated fixed slots reuse existing lock/key/namespace/source/agent identity. Ordinary capacity preserves offsets/cursors; write uncertainty stops capture/delivery and propagates shutdown failure. Missing state/key, corruption/legacy/recovery and unclean sessions disclose uncertainty without replacing admitted evidence.
- Verification: `PASSED` for native004372 race events/two named excluded skips; platform002106 API race events/14 itemized installed exclusions; kernel002six actual byte/inode ENOSPC cases; static002nine CLI races/zero skips plus frozen full backend vet and API/native/log builds;197 frontend/31 Python checks/typing/build/regeneration. Installed005one required native/mTLS/non-owner PostgreSQL30/VictoriaLogs test passes with zero skips, runner/Go exit0/no timeout, unchanged829-input source and reaped native children. Disposable database and kernel container cleanup are confirmed.
- Qualification: bounded logical-pressure/native/store scenario `PILOT_VALIDATED`; full ENG-002/Linux/platform remains `IN_PROGRESS / UNQUALIFIED`. Kernel pressure is a separate component lab with local fixture ACKs. Earlier full-backend race failures remain `FAILED/incomplete`.
- Blocker: `NONE` for further safe work. No migration/dependency/new endpoint or production operation.
- Evidence: [Report](docs/reports/SENTINEL-LOG-ACCOUNTING.md), [plan](docs/plans/SENTINEL-LOG-ACCOUNTING.md), [contract](docs/sentinel/LOG-ACCOUNTING.md) and [aggregate77 companion hashes](artifacts/verification/sentinel-log-accounting-final-001.json). Final pilot retains616 blocked attempts/17248 attempted bytes, one copytruncate observation/two unclean restarts, three exact originals/SQL receipts/actual index results and reviewed configuration2 disablement. Eight direct report pins retain final sources/logs and failures, including malformed fixture/dependency/timing attempts and a reproduced diagnostic-output SIGTERM race fixed without weakening stalled-output errors.
- Next executable action: enrolled log/typed kernel pressure through actual receipt stores with retained checkpoint-aware reports/originals; then remaining journald/whole-network/fleet/resources, native CPU/core coverage, supported estate, signed-release/update/rollback and coordinated actual store/key recovery gates. Counters describe attempts and uncertainty, not distinct lost events.

SEN-STORAGE-005 [handoff inspection](artifacts/verification/sentinel-log-accounting-doc-check-001.json) passes15 links/eight primary pins/77 companion hashes, 10 archives/8274 file identities and scoped Go formatting. Final backend/runner matches the current tree; only the plan status closure differs from its archived startup state. The report pins this inspection separately and preserves all earlier failures.


### ENG-002 / SEN-STORAGE-006 — enrolled log/typed kernel pressure — 15 November2026

- Implementation: `IMPLEMENTED` for the enrolled six-case installed harness and guarded existing pressure runner/evidence qualification; no product behavior/API/migration/dependency changed.
- Verification: `PASSED` for final installed003seven pass events/zero skips, six native/private-tmpfs/mTLS/non-owner PostgreSQL30 cases, exact originals/receipts, log VictoriaLogs query/isolation, lost committed replies, accounting, fresh collection/ACK and reaped restart/SIGTERM. Full frozen backend vet/API/native builds pass; native001372 race events/two explicit exclusions and platform001106 races/15 named installed exclusions pass their separate scopes; five frozen parser tests/formatting pass.
- Qualification: bounded enrolled kernel-pressure/recovery `PILOT_VALIDATED`; full ENG-002/Linux/platform stays `IN_PROGRESS / UNQUALIFIED`. tmpfs is volatile, API/domain/identities are fixtures behind actual sockets; no physical-media/fleet/production qualification.
- Blocker: `NONE`. [Report](docs/reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md), [plan](docs/plans/SENTINEL-LOG-TYPED-KERNEL-PRESSURE.md) and [aggregate57 companions](artifacts/verification/sentinel-families-pressure-final-002.json) pin exact sources/results/failures.
- Evidence:829 unchanged final frozen inputs, six complete evidence markers, runner/Go/build/vet exit0/no timeout, owned containers absent and owned PostgreSQL stop/zero disposable databases/roles. Byte cases retain302 log blocks/9664 attempted bytes,30 software/28 FIM refusal attempts; inode cases stop exit1/zero ordinary refusals. All retain one uncertain unclean restart and admitted originals (two logs/three typed each); recovered writers exit0. Initial001 identity-inspection lock failures, intermediate002 and PostgreSQL Unix-socket setup failure remain retained. Earlier full-backend races remain `FAILED/incomplete`.
- Next executable action: implement the existing native aggregate/per-core CPU utilization requirement from complete valid counter intervals, preserving exact counters and guest/reset/gap/boot/time semantics, then qualify actual kernel→native→receipts/stores. Security-event/systemd/OS-estate, whole-network/fleet/resources, signed packages/update/rollback and coordinated actual stores/keys recovery remain release gates. No full-objective completion claim.

Seven additional frozen pressure/log-accounting parser/API compatibility checks
pass in parser-compatibility002; missing OpenAPI prerequisite failure001 is
retained. Aggregate002 pins57 companions, including the earlier handoff check.

SEN-STORAGE-006 [handoff002](artifacts/verification/sentinel-families-pressure-doc-check-002.json)
passes85 affected-document links/nine primary pins/57 companions, seven
archives/4154 source identities. Final backend/runner/parser match the shared
tree; only plan closure differs. Report pins the inspector separately.


### ENG-002 / SEN-CPU-001 — native aggregate/per-core CPU utilization — 15 November2026

Implementation **IMPLEMENTED**; verification **PASSED** in the declared scopes;
qualification **PILOT_VALIDATED** for bounded installed native CPU delivery;
blocker **NONE** for this increment. [Report](docs/reports/SENTINEL-CPU-UTILIZATION.md),
[contract](docs/sentinel/CPU-UTILIZATION.md), [plan](docs/plans/SENTINEL-CPU-UTILIZATION.md)
and ADR-026 retain exact raw basis, aggregate/core percentages, withholding on
invalid intervals, shared receiver recomputation and receiver-first compatibility.
- Verification: native002395 race pass events/two exclusions; platform002127/
  16 itemized exclusions; actual installed003one required race pass/zero skips,
  three retained originals/three fresh receipts/33 VM CPU rows, exact restart/
  lost receipt replay, runner/test/vet/build exits0/no timeout. Eight frozen parser
  and23 API checks, unchanged regeneration/Go formatting pass. Final capture834
  entries includes379 inherited cache files; qualification applies to archived
  inputs. Aggregate001pins63 companions; owned cluster stopped with zero disposable
  databases/runtime roles/native children and removed socket directory.
- Failure/limits: installed002FAILED on inspection queue integrity; exact failed
  spool state unavailable, interrupted staging only a hypothesis. Final harness
  confirms a settled checkpoint before SIGKILL, preserves unknown staging and
  cannot qualify arbitrary-write crash recovery. Earlier full-backend races stay
  FAILED/incomplete; full Linux/platform stays IN_PROGRESS/UNQUALIFIED. No migration/
  new endpoint/store/dependency or production action. Inherited work preserved.
- Next: [SEN-STORAGE-007 plan](docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md),
  deterministic private-writer interruption with preserved evidence and safe
  authenticated restart reconciliation, then remaining security/systemd/estate/
  fleet/resources/signed-release/coordinated actual recovery gates.

### ENG-002 / SEN-STORAGE-007 — interrupted-publication restart reconciliation

Implementation **IN_PROGRESS**; verification **PARTIAL**; qualification
**UNQUALIFIED** for the complete task; blocker **NONE** for continued development.
[Report](docs/reports/SENTINEL-INTERRUPTED-PUBLICATION.md),
[plan](docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md) and ADR-027 retain anonymous
metric/typed exclusive publication, authenticated metric/typed checkpoints and
preserved failures. The [log-owner follow-up](docs/reports/SENTINEL-LOG-PUBLICATION.md)
now closes event/cursor publication in its named scopes; bootstrap/identity/
configuration/renewal and full qualification remain incomplete. Full ENG-002/
Linux/platform stays IN_PROGRESS/UNQUALIFIED. The first/second increment bullets
below retain their historical scope; the latest log record follows them.
- Implemented: unnamed private inode write/fsync, exclusive unprivileged proc-fd
  link and directory fsync in metric/typed record writes; unchanged ciphertext/
  identity/receipt contracts. Conflicts preserve existing destinations/candidates
  when possible; unsupported mechanisms fail explicitly. Added controlled crash
  runner/two test-only overlays/three evidence negatives and exact/unsafe/conflict
  unit checks. No product fault switch, migration/new store/endpoint/dependency.
- Verification: baseline00351 preserved cases/33 staging refusals/18 opens;
  anonymous-records00132 observations, all16 record boundaries reopen and10
  checkpoint cases still refuse. Native397 race passes/two exclusions, API3 races/
  zero skips, six real kernel cases, installed metric3/family7 pass events/zero
  skips through native/mTLS/non-owner PostgreSQL30/VM/VL, parser3/frozen vet/builds
  pass.307 companion pins retain failed001/002 and source archives; owned cluster
  stopped with zero disposable databases/roles/probe/native children. Private
  stopped queues/keys are retained locally, not exported in source archives.
- Limits: component syscall overlays are not installed interruption qualification;
  actual installed tests verify settled-crash/ENOSPC compatibility. Log/
  bootstrap/identity/configuration/renewal recovery and filesystem/proc estate
  remain incomplete. Old full-backend races stay FAILED/incomplete. CPU failed002
  exact causation remains unproven; its state was unavailable.
- Current increment: metric/typed complete authenticated checkpoint candidates,
  read-only prior-state/owner validation, atomic promotion/recheck and preserved
  ambiguous recovery failures.124 final controlled crashes/recoveries and10 actual
  kernel byte/inode recovery cases pass. Native443 scoped race pass events/three
  itemized exclusions and15 frozen parser checks pass; actual enrolled regression
  status/pins are in the report. Initial runner-boundary/parser missing-source
  failures stay retained. No migration/store/API/dependency or production change.
- Next executable action: integrate [log publication and checkpoint recovery](docs/decisions/SENTINEL_PUBLICATION_RECOVERY.md)
  with exact original/cursor/occurrence/accounting validation and preserved
  interruption/recovery tests; then bootstrap/identity/configuration/renewal and
  actual syscall/estate/store qualification. Preserve legacy unknown staging and
  the full active objective; no production action.

Second-increment final evidence:124 crash/recovery cases,10 new kernel recovery
cases,443 scoped races/three named exclusions, three API races, six existing
kernel cases and eight enrolled metric/log/software/FIM cases (3+7 pass events,
zero skips) pass with15 parser checks/vet/builds/clean exits/no timeout.
823 new companion hashes and two original-source reconstructions preserve failures
and exact scope; owned DB stopped/zero disposable databases/roles/children.
Metric/typed checkpoint component IMPLEMENTED/PASSED; arbitrary native syscall
interruption UNQUALIFIED. Full task remains IN_PROGRESS/PARTIAL/UNQUALIFIED.
No migration or production action. Next remains log publication/checkpoint owner
recovery and original/cursor/occurrence/accounting interruption verification.


### Authenticated log event/cursor publication — 15 November2026

[Report](docs/reports/SENTINEL-LOG-PUBLICATION.md), ADR-027 and SEN-STORAGE-007 now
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

[Report](docs/reports/SENTINEL-BOOTSTRAP-PUBLICATION.md), ADR-027 and SEN-STORAGE-007 now implement complete private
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

[Report](docs/reports/SENTINEL-LEDGER-BOOTSTRAP.md), ADR-027 and SEN-STORAGE-007 now extend bootstrap schema2 through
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

[Report](docs/reports/SENTINEL-ENROLLMENT-PUBLICATION.md) and [plan](docs/plans/SENTINEL-ENROLLMENT-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, close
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

[Report](docs/reports/SENTINEL-RENEWAL-PUBLICATION.md) and [plan](docs/plans/SENTINEL-RENEWAL-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, implement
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


## DEV-COMPILE-001 — Sentinel unused-import startup repair — 15 November 2026

- Implementation: `IMPLEMENTED` — removed unused `strconv` from
  `backend/internal/sentinel/client.go` and unused `os` from
  `backend/internal/sentinel/configuration_publication.go`; preserved concurrent work.
- Verification: `PARTIAL` — full backend compilation passed with
  `GOCACHE=<repo>/.cache/go-build GOTMPDIR=<repo>/.cache/dev-compile-tmp
  GOTELEMETRY=off /usr/local/go/bin/go build -buildvcs=false ./...` in `backend`
  (exit0, Linux/amd64, module-selected Go1.26.0). Actual `make dev` compiled API
  and Sentinel and started the API/TLS listener, then exited2 because the existing
  Sentinel instance held the identity lock (`sentinel_instance_active`). The first
  sandbox startup attempt exited2 on loopback `EPERM`; permitted-host rerun
  established the independent lock conflict. `git diff --check` passed.
- Qualification: `NOT_APPLICABLE` for this compilation repair; no installed or
  production acceptance claimed and no migration/security-control changes.
- Blocker: complete launcher startup requires the owner to stop the existing
  local Sentinel process, PID3866187, started15 November02:19:51, using the same
  `.local/sentinel-dev/sentinel.yaml`. That pre-existing process was preserved;
  the failed launcher stopped its own children.
- Evidence: working tree based on HEAD `273b09b26321b95b0468004f904decc9c7b51741`;
  immediate post-edit SHA256 client `191ff0b9c9671cb9021c1478d259de4a7c8e1fd9a45f1dfcc6e3c021f6568c86`,
  configuration publication `4f61ddd2232a28b5f913f5852201012ba6af9b623d36ece8460866f828d48a48`.
  Independent concurrent source edits continued afterward; this is working-tree
  compilation/startup evidence, not a frozen recovery qualification.
- Next action: stop the existing Sentinel through its owning terminal/service,
  then run `make dev` again. Keep identity/queue lock files and retained data intact.

## DEV-DISK-001 — project folder size inspection — 15 November 2026

- Implementation: `IMPLEMENTED` — completed the requested disk-usage explanation;
  no cleanup, runtime changes or migrations performed.
- Verification: `PASSED` for current local filesystem inspection only. GNU `du`
  measured 11,540,258,816 allocated bytes (11.54 GB / 10.75 GiB) and
  10,812,063,444 apparent bytes. The reported 16 GB was not reproduced;
  historical size and the originating display were not inspected.
- Qualification: `NOT_APPLICABLE` — development-folder inspection.
- Blocker: `NONE` for the explanation.
- Evidence: Linux workspace, inspected working tree at HEAD
  `af009f40d5391d1ce62d8f9b7cf9fe9ee0be14fc`; concurrent changes preserved.
  `du -s -B1 .`, `du -s -b .`, `du -s -l -B1 .`, directory breakdowns and
  `df -h .` exited0. Largest allocated categories: `.cache` 6,718,070,784 bytes
  (Go build/module caches and snapshots), `.local` 3,704,033,280 bytes
  (including `.local/atlas-build` 3,112,972,288 and PostgreSQL 412,037,120),
  `artifacts` 883,679,232 bytes (mostly retained verification evidence).
  Main caches: `.cache/go-build` 2,608,041,984,
  `.cache/telegraf-wal-candidate` 2,107,289,600,
  `.cache/sentinel-log-go-cache` 1,752,403,968 bytes.
  Inspected `.gitignore` and runner cache settings; these directories are ignored
  by Git but remain on disk. Source, retained evidence, identities and stores
  were preserved. Measurements are a live snapshot, not a filesystem freeze.
- Next action: if cleanup is requested, identify inactive regenerable caches and
  distinguish them from retained source/evidence and operational state before
  removing any files; the current request authorizes explanation only.

## ROADMAP-RECHECK-001 — non-Sentinel roadmap/code retest — 15 November2026

- Implementation: `IMPLEMENTED` for scoped recovery/source reconciliation,
  originating-session log-query/download fences, current-schema/full-ledger
  monitoring/Linux/commit qualification validators, preserved historical/current
  Go serialization fixtures and collector test readiness/import repairs.
  Original full-roadmap objective remains incomplete; user reserved Sentinel
  for another computer and authorized parallel non-Sentinel work.
- Verification: `PARTIAL` overall.176 non-Sentinel frontend component/76 browser
  fixture cases, typing/build;49 scoped API race events;250 log-library race
  events/two installed exclusions; one current-schema fixture race;559 initial
  library events/five exclusions;833 final selected platform events/21 exclusions;
  43 collector tests/25 timeout repetitions, scoped vet/six command builds pass.
  Final Python383 =261 passed/121 skipped/one API-contract error for concurrent
  `/dashboard-widgets` routes missing OpenAPI operations. Earlier5m broad race
  timeout and pre-fix download/collector failures remain retained, not relabelled.
  Current asset check passes29 bundled font integrity/license checks after
  independent stylesheet changes; its earlier lint failure stays historical.
- Qualification: `UNQUALIFIED` for installed/product/release behavior;
  `NOT_APPLICABLE` for documentation and fixture-harness repairs. No native-agent
  qualification, new endpoint/response schema, migration or production operation.
- Blocker: `NONE` for safe development. Full-current-tree verification needs the
  owning concurrent dashboard increment's complete OpenAPI contracts; installed
  loop qualification needs explicit disposable admin/store settings. Final broad
  test source drift in `shared_views.go`/`server.go` is recorded independently.
  Initial path validation found one missing concurrent LOG-UI-001 aggregate
  manifest; its owner subsequently published it. Recheck816 paths/zero missing
  targets and catalogue/whitespace pass; independent dashboard API recheck fails.
- Evidence: [report](docs/reports/NON-SENTINEL-ROADMAP-RECHECK.md),
  [plan](docs/plans/NON-SENTINEL-ROADMAP-RECHECK.md),
  [aggregate source/command/results](artifacts/verification/roadmap-retest-20261115/summary.json)
  at HEAD2e8ef8c, Linux/amd64/module-selected Go1.26.0/Node 24.16.0; scoped
  identities and failures retained. Catalogue309 IDs/45 requirements/44 gates
  and six partial recovery statuses preserved; generated consistency passes.
  Actual monitoring-loop preflight exits2/schema30 with missing lab settings;
  no live scenario or installed service was contacted. Dedicated Sentinel source,
  tests/runners/processes were not changed; shared compilation dependencies exist.
- Next executable action: owning dashboard work supplies its route contracts,
  then rerun the existing complete-route test against settled source. Reconcile
  current CLI smoke backup/installation schema21 fixtures, execute meaningful
  denials with a current isolated CLI, then run the repaired current-schema
  monitoring/Linux/commit labs and remaining identity/RLS/paging/estate/coordinated
  recovery gates. Arbitrary collector named-publication interruption remains open.

## ROADMAP-RECOVERY-002 — current CLI/database recovery qualification — 15 November 2026

- Implementation: `IMPLEMENTED` for the pilot runner's explicit database-only
  scope, race option, cache selection, loopback TCP listener and retained private
  Go/SQL/startup diagnostics. Concurrent source-bound smoke repairs are preserved
  and independently verified, not attributed to this increment.
- Verification: `PASSED` for four current CLI smokes/28 check groups, four helper
  tests and final exact-runner frozen-source database lab:129 Go test/subtest race
  events and47 actual PostgreSQL17 SQL cases, zero skips/failures.65 exercised
  source identities match current files; diagnostic hashes/mode0600 and clean
  owned-cluster cleanup pass. `PARTIAL` for broader roadmap/recovery scope.
- Qualification: `PILOT_VALIDATED` for genuine current-schema database archive/
  encryption/restore and declared non-native SQL isolation/recovery only. Full
  platform/native/identity/estate/coordinated store/key recovery remains
  `UNQUALIFIED`; documentation/tooling itself is `NOT_APPLICABLE`.
- Blocker: `NONE` for independent development. Full platform attempt failed
  shared compilation on a concurrent native edit. Its generic SQL invocation
  passed47 and failed one native-specific fixture case; failure retained. Final
  explicit database scope excludes three platform/five operator workflows and
  that native SQL case; exclusions do not relabel the broader attempt.
- Evidence: [report](docs/reports/ROADMAP-RECOVERY-CLI.md),
  [plan](docs/plans/ROADMAP-RECOVERY-CLI.md),
  [aggregate](artifacts/verification/roadmap-recovery-cli-20261115/summary.json),
  [exact final lab](artifacts/verification/roadmap-recovery-cli-20261115/pilot-recovery-database-004.json).
  Linux/amd64/Go 1.26.10/PostgreSQL17/GnuPG, HEAD2e8ef8c plus pinned working-tree
  inputs. Original HEAD schema21 fixture failures, earlier wrapper/build/startup
  failures, a scoped runner overlay and14 unexercised concurrent source deltas
  remain disclosed. `NOC_SMOKE_CLI` selects a separate binary; final lab uses
  `qualify-pilot-components.py --run --suite recovery-database --race` with fresh
  evidence, `/var/tmp` scratch and explicit cache. No migration, runtime endpoint,
  production operation, Sentinel source/process change or operational data deletion.
- Next executable action: when the owner resolves the shared compile error, run
  full platform quarantine/installation/current-content recovery qualification,
  then installed identity/session/browser and monitoring-loop scenarios with
  explicit disposable services. G0–G6 and applicable missing capabilities remain
  open; this increment does not redefine the full roadmap objective.

## LOG-PARSE-001 — Unknown fields and retained log history — 15 November 2026

- Implementation: `IMPLEMENTED` for strict ClickHouse text/default Go slog/exact
  VMware USB normalization and truthful explorer page/window/field availability.
  Missing formats caused dominant Unknown and false `-INFO` hostnames; newest100
  within24hours hid older structured journal events. No historical reclassification.
- Verification: `PASSED` for final parser68 and frozen-library277 race pass events,
  final parser-upgrade seven race events/six subtests, zero skips/failures; two
  explicit library real-write/native-enrollment-file exclusions remain unexecuted.
  Frontend typing/build,18 selected components/16 browser fixtures with320px
  reflow/axe, scoped vet/diff and139 unique masked indexed compatibility inputs
  pass. Initial format/RE2/library-setup/browser-fixture failures and transient
  API503 are preserved, not relabeled. No whole-backend/final-tree claim.
- Qualification: `UNQUALIFIED` for installed new-ingestion, collection completeness,
  capacity, originals/store recovery and production. Read-only existing API/store
  observations and fixture/library evidence retain their independent boundaries;
  documentation/test additions are `NOT_APPLICABLE` for product qualification.
- Blocker: owner-controlled loading of the reviewed backend is required for new
  live admissions; shared launcher/API/Sentinel are deliberately left intact.
  `NONE` for independent non-Sentinel roadmap development.
- Evidence: [plan](docs/plans/LOG-NORMALIZATION-FORMATS.md),
  [report](docs/reports/LOG-NORMALIZATION-FORMATS.md),
  [aggregate](artifacts/verification/log-unknown-20261115/summary.json),
  [replay regression](artifacts/verification/roadmap-continue-20261115/parser-upgrade/report.json).
  HEAD2e8ef8c plus four parser files, four frontend files and one new platform test;
  45 frozen library/66 scoped replay/149 frontend inputs remain stable in their
  recorded runs. Go1.26.0 library and1.26.10 replay, Node 24.16.0/system Chrome;
  real masked localhost index/API reads, encrypted private fixture journal and
  fixture index/browser. VMware compatibility reconstructs its indexed header;
  no exact originals were downloaded. Default page157,219 total/100 returned,
  31-day journal51,982 total/100 returned are19:44UTC snapshots, not coverage claims.
- Next executable action: owner loads the reviewed API and checks genuinely new
  admissions/timezone; use Last31days or earlier custom intervals, parser filters
  and top pagination to inspect retained history now. Preserve historical
  original/normalization/receipts. Continue installed session/stream/custody,
  monitoring/identity/estate and coordinated recovery gates from existing records;
  full roadmap/G0–G6 stays open and Sentinel remains with its other-computer owner.

## ROADMAP-INSTALLED-003 — installed monitoring/recovery/operator qualification — 15 November 2026

- Implementation: `IMPLEMENTED` — explicit recorded `--exclude-native` in the
  existing pilot runner, frozen-source execution/evidence and current runbook/
  status continuity. Existing runtime behavior/validators are preserved.
- Verification: `PASSED` for five scoped installed-component runs:9-stage real
  monitoring loop;6-stage Linux API/store outage/WAL replay and5-stage separate
  API COMMIT rejection/SIGKILL recovery with races;4 full platform recovery tests/
  13 pass events and5 operator tests/5 pass events, races and47 SQL cases each;
  no skips/failures. Isolated React build passes and actual API browser passes17
  keyboard/persistence/reconnect/axe checks at320/375/768/1024/1440 widths.
  Source/archive/private-output hashes and owned cleanup pass.
- Qualification: `PILOT_VALIDATED` for the exact controlled Linux/Telegraf/HTTPS/
  PostgreSQL/VictoriaMetrics/database restore/real-API console scopes only.
  G0–G6/full enterprise/production identity/human/device/release and coordinated
  actual original/key/SQL/VM/VL recovery remain `UNQUALIFIED`.
- Blocker: `NONE` for continued independent development. User designates Sanad
  as installation/operator/reviewer; the same owner is not independent review.
  Actual intended device/IdP/gateway versions, recipients and commissioning
  details remain unsupplied. One dedicated native SQL case is excluded in each
  pilot run; every required recovery/operator test executes. No native daemon/
  identity code or operating process is changed.
- Evidence: [report](docs/reports/ROADMAP-INSTALLED-LOOP.md),
  [plan](docs/plans/ROADMAP-INSTALLED-LOOP.md),
  [aggregate](artifacts/verification/roadmap-installed-20261115/summary.json),
  [pilot designation](docs/PILOT_SUPPORT_MATRIX.md). HEAD2e8ef8c +568/570/778
  archived frozen input identities, unchanged snapshots and44 archived built
  files. Later7/6/4 source deltas are separately disclosed. Debian13/amd64,
  Go 1.26.10, Telegraf1.40.3, pinned cached VM image, PostgreSQL17 and Chrome157.
  Commands: `run-collector-lab.py --run --scenario monitoring-loop`; `--race
  --scenario linux-reliability`; `--race --scenario commit-recovery`;
  `qualify-pilot-components.py --run --suite recovery --race --exclude-native`
  and `--suite operations --race --exclude-native`, all exit0 against frozen
  source/new private loopback labs. Actual COMMIT scenario starts/reaps5 API/5
  collector children. Zero matching remaining lab PostgreSQL processes or
  containers. Earlier compilation, wrapper and unexecuted records retain their
  original failures/limits. No migration, runtime API, dependency install or
  production/operational change.
- Next executable action: qualify local OIDC/current-session/revocation against
  PostgreSQL and a real browser; then coordinated actual original/key/SQL/metric/
  log-store recovery and release/failure gates. Obtain Sanad's intended estate/
  gateway profile and separate acceptance before support claims. Remaining
  deterministic capability implementation and all G0–G6 requirements remain
  within the unchanged full roadmap goal.


## ROADMAP-IDENTITY-004 — OIDC transport and installed authority — 15 November 2026

- Implementation: `IMPLEMENTED` for issuer/discovery URL checks, guarded
  discovery/token/JWKS/redirect transport with15-second bounds, truthful persisted
  logout and an isolated installed identity qualification harness. Production
  URLs reject HTTP, credentials/fragments and issuer queries; development HTTP
  and secure provider queries/cross-host paths remain supported. No migration,
  API/dependency or production configuration change.
- Verification: `PASSED` for25 scoped race pass events/zero failures/skips,
  frozen installed008 one required test/11 integrated checks/zero failures/skips,
  seven real browser flows/24 check occurrences, independent React build,
  platform vet/Python/Node syntax and source/build/hash/private-mode/owned cleanup.
  Corrected discovery baseline reproduces three insecure advertised endpoints;
  installed006 reproduces false200 on PostgreSQL logout-delete refusal. Seven
  earlier failed setup/driver/product attempts remain retained, not relabeled.
- Qualification: `PILOT_VALIDATED` for the controlled Keycloak26.4.7/production-mode
  API/non-owner PostgreSQL17.11/schema030/current-authority/browser combination.
  Keycloak start-dev/H2, ephemeral CA/browser SPKI pin and owner SQL mutations
  limit acceptance. Production/MFA/AD/LDAP/directory/automatic IdP-session
  revocation/separate API-process restart and independent Sanad acceptance remain
  unqualified. Sanad names installation/operator/reviewer; no independent review
  is inferred. Full roadmap/G0–G6 remains active and `UNQUALIFIED`.
- Blocker: `NONE` for development; exact commissioned IdP/estate and independent
  acceptance remain external qualification prerequisites.
- Evidence: [plan](docs/plans/OIDC-INSTALLED-ACCEPTANCE.md),
  [report](docs/reports/OIDC-INSTALLED-ACCEPTANCE.md),
  [aggregate](artifacts/verification/roadmap-identity-20261115/summary.json).
  HEAD2e8ef8c plus retained785 exact inputs/44 built files; frozen sources and
  captured worktree agree, archives verify. Go 1.26.10/Node 24.16.0/Chrome157.0.8103.78,
  Keycloak digest and private output/command/failure identities are retained.
  No matching owned clusters/containers remain; temporary credentials/keys/realm
  are removed after services stop. Reload-cancelled reads and intentional TLS/
  SQL failures remain visible in the final output.
- Next action: coordinated actual encrypted original/key/SQL/VM/VL recovery with
  isolated restored targets/current access and hold reconciliation; preserve
  SQL-only qualification. Then HA/PITR/offline release, supported estate and
  remaining deterministic capabilities. Sentinel source/processes and shared
  deployed services remain untouched.


## ROADMAP-MULTISTORE-005 — coordinated platform restore — 15 November 2026

- Implementation: `IMPLEMENTED` for the frozen-source actual SQL/VM/VL/encrypted
  journal/evidence/key restore drill using existing recovery contracts. Pinned
  vendor backup/restore, private stopped-target partition copies, source freezing,
  current-authority/hold reconciliation and honest failure/cleanup evidence are
  complete. No migration/product API/storage-format or operational change.
- Verification: `PASSED` for final installed008 one required race test, five
  integrated phases, zero skips/failures/timeouts; frozen platform compile/vet,
  Python syntax,583 source/archive identities,80 artifact hashes/private modes,
  eight signatures/payload hashes,53 actual archived vendor-backup files and
  complete owned cleanup.77 SQL tables,76 metric series/samples, two daily log
  partitions, eight exact originals/four evidence bundles match. Wrong/missing
  keys, digests/ciphertext/vendor-file/SQL tamper, incomplete partitions and scope
  negatives fail. Current role/site/revocation and two holds per workspace apply
  with stable retries; recovered sessions/credentials are revoked and release
  remains fenced. Seven earlier installed failures remain failed, including
  vmbackup shutdown panic006 and concurrent dependency compilation007.
- Qualification: `PILOT_VALIDATED` for the controlled same-host two-workspace/
  two-site platform recovery combination. Local-auth development fixtures,
  private temporary custody and manual quiescence do not prove production/IdP/
  native endpoint/host-power-media/key-loss/HA/PITR/long retention or independent
  Sanad acceptance. Full roadmap/G0–G6 remains active and `UNQUALIFIED`.
- Blocker: `NONE` for continued independent development; commissioned estate,
  separate custody/failure domains and acceptance remain qualification prerequisites.
- Evidence: [plan](docs/plans/ROADMAP-MULTISTORE-RECOVERY.md),
  [report](docs/reports/ROADMAP-MULTISTORE-RECOVERY.md),
  [aggregate](artifacts/verification/roadmap-multistore-20261115/summary.json).
  PostgreSQL17.11/schema030, Go 1.26.10, Telegraf1.40.3, GnuPG, VM/tools1.154.0 and
  VL1.54.0; final11.42s race scenario and1.374004s quiesced capture are bounded lab
  timings, not general RPO/RTO. Tagged vendor source supports the empty metrics-
  listener workaround; no panic is accepted as backup success. Sentinel untouched.
- Next executable action: qualify PostgreSQL17 physical base-backup/WAL replay
  and explicit recovery-target boundaries in new private targets, preserving its
  SQL-only scope, then HA/fencing/disconnected signed lifecycle and remaining
  deterministic capabilities. Keep the full roadmap active.

ROADMAP-MULTISTORE-005 documentation handoff: Python syntax/owned Go formatting/selected diff checks and313 local-link targets pass. [Handoff](artifacts/verification/roadmap-multistore-20261115/handoff.json) confirms all three owned source files still match frozen installed008; two later unrelated native source changes receive no inherited qualification. Post-run Go/Telegraf/GnuPG2.4.7/PG17.11 binary hashes are retained. Full roadmap stays active; next is physical PostgreSQL17/WAL recovery-target qualification.


## ROADMAP-PITR-006 — physical PostgreSQL/WAL target recovery — 15 November2026

- Implementation: `IMPLEMENTED` for the bounded frozen physical/WAL lab;
  [report](docs/reports/ROADMAP-PITR-RECOVERY.md) and [plan](docs/plans/ROADMAP-PITR-RECOVERY.md).
- Verification: `PASSED` for final installed005: one required race test/seven
  target subtests/eight pass events, zero skips/failures,19.59s; frozen recovery
  compilation/vet,82 artifact hashes,66 archived/current inputs and cleanup pass.
  Four predecessor runs remain `FAILED`; evidence-publication helper failure is
  retained separately. No unrelated suite is claimed.
- Qualification: `PILOT_VALIDATED` only for private same-host PostgreSQL17.11/
  schema001–030 SQL fixtures, actual checksummed basebackup/WAL,1979 base files/
  17 archive files, recovered encrypted bytes/private key copy and77 full table
  fingerprints. Exact B-exclusive/B-inclusive/named-after-B/C-inclusive targets
  pass; missing/corrupt WAL/future target exit without promotion. Named timeline2
  restart/RLS and existing SQL quarantine/session/credential fences pass.
  Full DEP-012/G4/native/production/Sanad acceptance remains `UNQUALIFIED`.
- Blocker: `NONE` for safe continued development. Physical clones preserve
  cluster/database identities; an independent physical artifact/review decision
  is required before product admission. Existing logical distinct-target
  verification is not invoked or bypassed; quarantine digest is a SQL fixture.
- Evidence: [aggregate](artifacts/verification/roadmap-pitr-20261115/summary.json),
  exact source archives/tool identities/raw server logs/encrypted base-WAL bundle
  and separate private test-key custody. Source stops before restores; original
  base/WAL/plaintext bundle/key files are removed; all owned targets/source stop
  and temporary directories are removed. No product migration/API/dependency,
  operational service/configuration or production change.
- Documentation handoff: [checks and identities](artifacts/verification/roadmap-pitr-20261115/handoff.json)
  retain Python syntax/Go formatting/local-link/diff verification and current
  frozen-source matches. Later shared changes receive no inherited qualification.
- Next executable action: draft physical artifact/isolation/current-authority/
  review ADR and acceptance, qualify in new isolated clones, then HA/fencing/
  disconnected release and remaining deterministic capability gates. Warm tiny
  timings do not establish accepted RPO/RTO, independent custody or host loss.


## ROADMAP-PHYSICAL-007 — physical proof and authority integration — 16 November2026

- Implementation: `IN_PROGRESS` for full physical archive/operator/current-
  authority/content/holds/quarantine/review integration. Proof-library/local-
  inspector/operator-CLI component `IMPLEMENTED` under [ADR-034](docs/decisions/PHYSICAL_RECOVERY_PROOFS.md)
  and [plan](docs/plans/ROADMAP-PHYSICAL-PROOFS.md); [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md).
- Verification: `PARTIAL` for full integration; `PASSED` for final frozen
  installed009/eight race pass events/zero skips/failures, four separate signed
  targets/actual manual early-pause refusal, frozen compile/vet and194 recovery/
  dbschema regression pass events/three explicit live-scope skips.264 artifact
  hashes/515 source identities/16 signatures/16 live-log prefixes and
  owned cleanup verify. Six installed predecessors (001–005,007) stay `FAILED`; default
  /tmp ENOSPC and formatting-cwd mistakes are separately recorded.
- Kernel correction: exact boot/PID/start-ticks and connected backend-parent
  checks replace startup clock proximity. Passing006/171 events and failed007/
  173 regression events remain retained historical scopes. Final194 events
  include kernel parsing, integer precision, stale/exited identities and slow startup.
- Operator CLI: six commands/41 installed outcomes (24 positives/17 denials),
  three frozen CLI races/vet/build and actual retained-byte rechecks pass.
  [Runbook](docs/PHYSICAL_RECOVERY_OPERATOR.md); private inputs, exclusive outputs
  and authentication before target credential reads preserve no-release semantics.
- Qualification: controlled same-host PostgreSQL17.11/schema030 C/SQL_ASCII
  SQL-fixture proof scope `PILOT_VALIDATED`; full ROADMAP-PHYSICAL-007/DEP-012/G4/
  production/Sanad acceptance `UNQUALIFIED`. Signers are temporary lab keys;
  source origin/custody remain reviewed declarations, endpoint refusal an
  instantaneous observation, and current-authority SQL quarantine hash a fixture.
- Blocker: `NONE` for further safe roadmap implementation. Separate physical
  domains preserve cluster/database identity and strict logical distinct-target
  admission. Unsupported routing/logging/profile and false release fail.
- Evidence: [aggregate](artifacts/verification/physical-proofs-20261116/summary.json),
  exact final/failed source archives, encrypted base/WAL, signatures/raw server
  logs/kernel boot-PID-start-ticks/independent start clocks/manual gate/failure outcomes and private keys outside bundles.
  No migration/dependency/new service/store/runtime permission/production or
  operational Sentinel source/state/process change.
- Next executable action: product physical backup/
  archive/encryption publication plus fresh authority/content/holds/independent
  reference and physical review through existing quarantine transactions. Keep
  full topology/custody/RPO/RTO/HA/fencing and remaining capability gates active.

ROADMAP-PHYSICAL-007 base increment —16 November2026:

- Implementation: `IMPLEMENTED` for checksummed normal local PG17 base capture,
  complete filesystem/vendor admission and three protected base CLI commands;
  full archive/current-authority/content/holds/physical review `IN_PROGRESS`.
- Verification: scoped `PASSED`: final installed013 one required race test/eight
  pass events/zero skips in257.64s, four separate recovery targets and actual
  concurrent committed-migration refusal before capture files. Product base2023
  entries/52,942,711 bytes; nine CLI commands/47 outcomes (27 positive/20 denials),
  four CLI races/frozen compilation/vet,282 artifact hashes/522 source inputs/
  17 signatures/16 log prefixes and complete owned cleanup verify. Frozen Go
  recovery/dbschema/full-CLI225 passes/three named live skips. Full integration
  `PARTIAL`. Whole-tree source wrapper exits1 for unrelated concurrent Sentinel
  test drift; owned recovery/CLI inputs match. Failed initial missing deployment
  JSON fixture, failed010 vendor directory normalization and initial verifier
  helper-name failure are retained; passing011/012 remain pre-race-fix scope.
- Qualification: controlled same-host PostgreSQL17.11/schema030 SQL-fixture base
  `PILOT_VALIDATED`; full ROADMAP-PHYSICAL-007/DEP-012/G4/production/Sanad
  commissioning `UNQUALIFIED`. No SQL snapshot/content or release claim.
- Blocker: `NONE`. READ COMMITTED takes SHARE migration lock before admission
  reads and holds it through final capture admission; actual unsupported031
  ledger fixture is restored to030 before real backup. No product migration.
- Evidence: [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013),
  [source-bound summary](artifacts/verification/physical-proofs-20261116/summary013.json),
  [archive plan](docs/plans/ROADMAP-PHYSICAL-ARCHIVE.md),
  [operator commands](docs/PHYSICAL_RECOVERY_OPERATOR.md#physical-base-capture-and-admission).
  Sources/artifacts/private key copies/failed history remain. No dependency,
  new store/runtime permission/production or operational Sentinel source/state/
  process change. Warm checkpoint timing is not accepted capacity/RPO/RTO.
- Next: retained-WAL integrity, encrypted physical archive publication/sealing/
  exclusive verified extraction and publication-bound reference/inspection/
  current-authority/content/holds review. Full roadmap remains active.

ROADMAP-PHYSICAL-007 retained-WAL increment —16 November2026:

- Implementation: `IMPLEMENTED` for authenticated-base-bound, exact retained-WAL
  selection/file/header/record integrity; full encryption/publication/extraction/
  current-authority physical review remains `IN_PROGRESS`. Unsigned observations
  and existing base/proof commands do not constitute the missing archive layer.
- Verification: scoped `PASSED`: installed014 actual12 complete1MiB segments/
  12,582,912 bytes with stopped source, foreign-system-header/CRC-corrupt-record/
  missing-segment/unknown-member refusals and exact restored recheck. Same run
  retains2023 base entries, migration refusal, four targets/47 CLI outcomes,
  eight installed race events/zero skips in263.45s, four CLI races/vet/compile
  and cleanup.20 new WAL component race events/zero skips and245 frozen recovery/
  dbschema/full-CLI passes/three named live skips pass. Scoped driver exits0;
  all525 captured inputs match,283 artifact hashes/17 signatures/16 log prefixes
  verify. Earlier013 missing-fixture/source-wrapper failures remain retained.
  Full integration `PARTIAL`.
- Qualification: `PILOT_VALIDATED` for declared same-host PG17.11/schema030
  SQL-fixture range only; full ROADMAP-PHYSICAL-007/DEP-012/G4/production/Sanad
  commissioning `UNQUALIFIED`. No selected time/name target or release claim
  follows from WAL integrity. No new WAL CLI exists.
- Blocker: `NONE`. Exact start/end/segment/byte/metadata bounds, Linux-amd64 PG17
  header layout and trusted matching pg_waldump remain supported-profile fences.
- Evidence: [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#retained-wal-selection-and-record-integrity--installed014),
  [source-bound summary](artifacts/verification/physical-proofs-20261116/summary014.json),
  frozen archives/raw outcomes/official header contracts and private test keys.
  No migration/store/dependency/runtime permission/production or operational
  Sentinel source/state/process change. Lab encryption/extraction stays fixture
  behavior; original/retained evidence is preserved.
- Next: encrypted physical archive publication/sealing/exclusive verified
  extraction, then publication-bound reference/inspection/current-authority/
  content/holds review. Full roadmap goal remains active and incomplete.

## SEN-HEALTH-033 — per-input observations and finite drain — 15–16 November2026

- Implementation: `IMPLEMENTED` for pending/available/attention poll observations,
  bounded simultaneous/unknown issues, optional authenticated legacy negotiation,
  transactional scope/clock/key validation and truthful console detail.
- Verification: `PASSED` for declared component/browser and final frozen finite
  installed scopes:686 native race pass events/two named skips/13 explicit
  exclusions;139 broader API race events/zero skips and10 updated health events;
  final installed004 one required race test/zero skips,384 exact originals/input
  identities and receipts,128 retained crash records, three128-record inputs,
  actual VictoriaLogs scope denials and seven unchanged-state non-owner SQL report
  denials. Scoped vet/Python syntax,221 frontend tests/types/build and two mobile/
  accessibility browser fixtures pass. Broader API contract retains22 passes/one
  unrelated dashboard-widgets error. Initial compile/path/index-batch/ffmpeg
  failures remain recorded.
- Qualification: `PILOT_VALIDATED` only for the controlled finite three-file
  native/mTLS/PostgreSQL17/current schema030/VictoriaLogs combination. Full
  Sentinel/Linux/platform and continuous/fleet/resources remain
  `IN_PROGRESS / PARTIAL / UNQUALIFIED`; no whole-product completion is inferred.
- Blocker: `NONE` for safe development; commissioned estate and independent
  acceptance remain qualification prerequisites.
- Evidence: [report](docs/reports/SENTINEL-LOG-HEALTH-DRAIN.md),
  [plan](docs/plans/SENTINEL-LOG-HEALTH-DRAIN.md),
  [aggregate](artifacts/verification/sentinel-health-20261115/summary.json),
  [installed004](artifacts/verification/sentinel-health-installed-004.json).
  HEAD2e8ef8c plus517 frozen inputs; backend identities still match. Two later
  documentation changes are excluded from inherited qualification. After restart,
  376 new receipts committed in12.470794666s while all384 records were acknowledged
  and256 remaining records captured. Finite measured rate is30.1504443 new receipts/s,
  not sustained capacity.472 raw CPU/RSS samples and exact tool/build identities
  remain. Owned native/VL children/databases/roles were reaped/removed and private
  PostgreSQL clusters stopped; runtime fixtures were cleaned, stopped roots/source/
  logs remain. No DB/native migration, dependency or operating endpoint change.
- Next action: qualify the full10000-event durable queue under the complete
  continuous selected workload, measuring per-input capture/ACK/backlog progression
  in a disposable actual-store lab. Preserve revision5 and all remaining estate/
  family/long/fleet/release/coordinated native recovery gates.

## SEN-DRAIN-035 — bounded fair log attempts and continuous drain — 16 November2026

Historical baseline entry. The current-mount indexing increment below and
[current report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md) supersede its next
action/denial/observer findings; earlier results and missing-artifact limits
retain their historical scope.

- Implementation: `IMPLEMENTED` — bounded fair attempts in both transports, full/retained/standalone labs and measured observers. Ordered recovery, originals/checkpoints and per-item durable ACK authority remain. No new product runtime change in the standalone profiling increment.
- Verification: `PARTIAL` overall. Earlier689 scoped races/two named skips/13 exclusions, scoped vet/component checks and actual retained15,640-original/SQL/current-authority/VL case PASSED. Three earlier full native/race-enabled envelopes remain FAILED. New actual non-race standalone API/native/SQL/VL full finite case PASSED in1042.81s/zero skips:15,640 byte-exact originals/receipts/current authority/index IDs,680/input, tenant denials/restricted runtime. All three builds/scoped vet/cleanup passed. Independent direct-denial scope FAILED on nonexistent-workspace500; filesystem-only trace FAILED with zero selected calls after capture/drain. These failures remain separate.
- Qualification: bounded `PILOT_VALIDATED` retained-dataset reconciliation and complete finite synthetic standalone data pipeline only. Full Sentinel/Linux/platform, sustained/fleet/admission/estate/journald/release/recovery remain `UNQUALIFIED`; goal active. OIDC discovery fixture/SQL-created sessions/TLS relay are not installed identity/proxy qualification.
- Blocker: `NONE` for safe engineering. No migration/product dependency/operating endpoint/source/profile/key/queue/process/production change. All owned native/API/VL/PG/container children stopped; protected originals/keys/SQL/VL/source/failures retained. Concurrent recovery modifications preserved.
- Evidence: [fair plan/report](docs/reports/SENTINEL-FAIR-DRAIN.md), ADR-035, [historical11-file evidence](artifacts/verification/sentinel-drain-20261116/summary.json), [standalone plan](docs/plans/SENTINEL-STANDALONE-INGEST.md), [standalone report](docs/reports/SENTINEL-STANDALONE-INGEST.md), [standalone source/results](artifacts/verification/sentinel-standalone-20261116/summary.json). New capture/drain429.732s,1852 normal eight-item requests median0.150333401s/p95 0.225503222s. Native sampled RSS43,748/60,180KiB; API27,692KiB. Final5,482,227-byte private SQL dump retained/hash-verified. Frozen sources unchanged; only concurrent physical_backup_live_test.go differs from current tree. Earlier race-enabled timing is independent; stage/publication attribution remains incomplete.
- Next executable action: SEN-AUTH-036 missing-workspace response and real SQL/updated API missing/existing foreign-workspace denials, then qualify bounded indexing scheduling above its current nominal20/workspace/s ceiling versus23/s producer without weakening claim/current-authority/rule/durability budgets. Publication-stage tracing must occur during active ingestion. Full Sentinel remains `IN_PROGRESS / PARTIAL / UNQUALIFIED`.

## SEN-AUTH-036 — missing native workspace denial — 16 November2026

- Implementation: `IMPLEMENTED` — `Store.With` maps only PostgreSQL23503/public/ui_cursors/ui_cursors_workspace_id_fkey to ErrNotFound. Transaction/installation/workspace/cursor locking and authorization order remain; unrelated FK failures propagate. Native404 already exists in OpenAPI; no migration.
- Verification: `PASSED` for current-mount standalone004 restricted PostgreSQL race preflight and six direct actual non-race API denials: missing404, existing foreign/anonymous/forged-header/foreign-source401, operator native-route404; zero accepted receipts/foreign cursor commits. Current cursor preserved, missing callback/cursor absent, unrelated asset FK propagates and real foreign asset remains invisible. Full pipeline is recorded separately under SEN-DRAIN-035.
- Qualification: bounded `PILOT_VALIDATED` for disposable actual SQL/API denial scope; installed IdP/proxy/estate/full Sentinel remain `UNQUALIFIED`.
- Blocker: `NONE` for safe development; operating endpoint/configuration/keys/queue unchanged.
- Evidence: [current report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md), `artifacts/verification/sentinel-standalone-ingest-004-workspace-errors.log`, frozen004 source manifest and private `runtime/direct-native-denials.json`. Earlier standalone001 denial FAILED and remains historical; artifacts001–003 are unavailable on this mount after runtime replacement, not independently rechecked here.
- Next executable action: SEN-INDEX-037 — 80-item SQL transaction/rule review and justified bounded implementation with unchanged receipt/current-authority/durability fences; final004 and backend comparison001 evidence/cleanup retained and verified. Full Sentinel remains `IN_PROGRESS / PARTIAL / UNQUALIFIED`.


ROADMAP-PHYSICAL-007 encrypted archive increment —16 November2026:

- Implementation: `IMPLEMENTED` for authenticated base/WAL publication, bounded
  USTAR/gzip, existing AES256/MDC encryption/round trip, independent archive
  signing, exclusive complete/vendor-checked extraction and four archive CLI
  commands. Full publication-bound current-authority physical review `IN_PROGRESS`.
- Verification: scoped `PASSED`: fresh PG17.12/schema030 installed003 eight race
  events/zero skips in313.07s, four signed target pairs/all77 tables,54 CLI outcomes
  (31 positives/23 denials), wrong-key/ciphertext refusal/destination preservation,
  source/base/WAL/key-removal recovery, compile/vet and cleanup.277 frozen Go
  events/three named live skips; independent verifier exit0 rechecks532 source
  inputs,300 artifact hashes,18 signatures and16 log prefixes. Full scope `PARTIAL`.
  Fresh001 tool-version preflight and002 hardcoded live-test version failures
  remain `FAILED` with cleanup. Earlier ignored evidence directories/pending jobs
  were absent after runtime replacement; prior claims remain historical.
- Qualification: `PILOT_VALIDATED` for declared same-host temporary-custody SQL
  fixtures only; full physical/DEP-012/G4/production/Sanad `UNQUALIFIED`.
- Blocker: `NONE` for safe development. No automatic release; ambiguous late
  completion publication preserves residue, exclusive outputs never overwrite,
  seal/verify retain private plaintext staging. Arbitrary syscall/power death,
  host/media/key loss, archive lifecycle/monitoring, HA/fencing/capacity and
  independent commissioned acceptance remain unqualified.
- Evidence: [current report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#encrypted-physical-publication-and-extraction--runtime-resume-installed003),
  [fresh aggregate](artifacts/verification/physical-archive-runtime-resume-20261116/summary.json),
  [plan](docs/plans/ROADMAP-PHYSICAL-ARCHIVE.md).
  Source revision `d0fdeda` plus explicit runner/live-test17.12 version settings;
  exact vendor version fences remain. No migration/store/dependency/runtime
  permission/production or operational Sentinel source/state/process change.
- Next executable action: authenticated publication-bound reference/inspection
  source/base/WAL/replay admission, explicit physical review format, fresh complete
  current-authority/content/holds/original checks through existing quarantine.
  Full roadmap remains active and incomplete.


## SEN-DRAIN-035 — current-mount indexing verification — 16 November 2026

- Implementation: `IMPLEMENTED` — up to four fresh20-item/8MiB batches under shared7s index time; independent7s due-rule time, global rotation/eight workspaces/two slots/15s cycle and claim/version/current-authority/durability fences preserved. Later profiler-only correction includes leading WITH queries; no migration/dependency/operating service change.
- Verification: `PASSED` for frozen004 complete finite actual native/non-race API/PG17/VL case in1018.10s, one required test/zero skips:15640 byte-exact originals/receipts/current authority/index IDs,680/input,10000 backlog,180 ticks, outages/lost reply/SIGKILL/reopen/poison/tenant/restricted runtime.24 focused worker/rule race events/zero skips; actual SQL/six API denials, three builds/vet and active syscall observer pass. Overall drain/capacity scope `PARTIAL`: serial index visibility still lags. Later observer SELECT/compile pass separately; frozen004 does not qualify that edit.
- Qualification: bounded `PILOT_VALIDATED` complete finite synthetic data pipeline/SQL/API denials; full Sentinel/Linux/platform `IN_PROGRESS / PARTIAL / UNQUALIFIED`.
- Blocker: `NONE` for safe engineering. Operating collector/API/configuration/keys/queues and concurrent recovery work preserved. Earlier001–003 artifacts/private datasets absent after runtime replacement; historical results cannot be independently rechecked here.
- Evidence: [report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md), [final004](artifacts/verification/sentinel-standalone-ingest-004.json), [retained verifier](artifacts/verification/sentinel-standalone-ingest-004-verified.json), [measurements](artifacts/verification/sentinel-standalone-ingest-004-measurements.json). Revision d0fdeda plus547 frozen files/archive members; nine logs/16160 private retained files hash-verified.5,496,197-byte0600 SQL dump,15640 encrypted originals/keys/VL retained; owned children/container/PG stopped, roles/database/password removed. The verifier's initial wrong-metadata-field KeyError is retained and corrected.
- Measurements: capture/drain380.917s; index wait after census446.144s; all-indexed21:03:32.679486006Z.1842 successful normal eight-item requests median0.129183183s/p95 0.204452018s;50 overlap trace.27 insert/135 query requests in30s match pinned one-second backend buffering. Four sequential batches do not establish a throughput improvement. Host/environment changes and concurrent work preclude causal cross-baseline capacity claims.
- Next executable action: SEN-INDEX-037 below; estate/families/admission/sustained/fleet/releases/coordinated actual original/key/SQL/VM/VL recovery gates remain open.

## SEN-INDEX-037 — bounded index visibility batching experiment — 16 November 2026

- Implementation: `IN_PROGRESS` — frozen disposable20/80-item backend comparison implemented and run; one80-item/8MiB workspace batch is implemented with the same total selected bound80.
- Verification: `PARTIAL` — actual isolated VictoriaLogs comparison001 PASSED, one test/zero skips, three alternating writes per size: median20-item1.005376s,80-item1.009788s.380 exact masked identities, foreign workspace/site denials, lost committed reply ambiguity and stable retry passed; source/service/password cleanup verified. Current scoped25 race tests/zero skips pass before the later byte-budget test. Restricted PostgreSQL whole80-claim/final-update rollback,40/40 selection, acceptance-before-backend, concurrent cursor access and expired-claim stable retry pass/zero skips. Frozen standalone005 full pipeline and final expanded races are running or pending; no full changed-worker pipeline pass yet.
- Qualification: `UNQUALIFIED`.
- Blocker: `NONE` for the disposable experiment. Preserve shared7s index/independent7s rule/30s claims/global workspace budgets, exact masked-ID verification, originals/retries/current authority/audit and all failure/recovery checks. No forced flush or production operation.
- Evidence: [measured follow-up plan](docs/plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md#measured-follow-up-sen-index-037), [current report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md), [backend experiment](artifacts/verification/sentinel-index-visibility-001.json), frozen fixture/driver/source manifest and004 retained SQL/VL counters/vendor source. Backend-only observed mean rates19.82/79.25 events/s are not native/SQL/fleet capacity.
- Next executable action: finish frozen standalone005 unchanged23-input acceptance, independently verify retained sources/data/cleanup and run final scoped races including the byte-budget regression. Shared7s index/independent7s rule/global/claim/authority/durability limits remain.


## ROADMAP-PHYSICAL-007 publication-bound admission —16 November2026

- Implementation: `IMPLEMENTED` for four-domain signed physical publication/
  base/reference/inspection binding and protected offline admission CLI;
  full physical current-authority/content/holds/immutable-original review `IN_PROGRESS`.
- Verification: scoped `PASSED`: frozen PG17.12/schema030 installed001 eight race
  events/zero skips in342.84s; four separately restored target pairs/all77 tables,
  eight publication checks, signed beyond-WAL-pair refusal,66 CLI outcomes
  (35 positive/31 denials), authority-before-byte/destination preservation,
  compile/vet and cleanup.302 frozen regression events/three declared live skips,
  24 new admission races/zero skips pass. Independent verifier exit0 checks536
  current source identities,344 artifact hashes,18 signatures/16 log prefixes.
  Initial unit001 fixture-inode failure stays `FAILED`; corrected unit002 passes
  without changing the product gate. Full product verification `PARTIAL`.
- Qualification: `PILOT_VALIDATED` for bounded same-host SQL/signature/retained-byte
  lab only; full physical/DEP-012/G4/production/Sanad acceptance `UNQUALIFIED`.
- Blocker: `NONE` for safe development. Offline results require fresh review and
  never release quarantine. Custody/source fencing/host/media/key loss/archive
  lifecycle/monitoring/HA/capacity/commissioning/independent acceptance stay open.
- Evidence: [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#publication-bound-admission--installed001),
  [aggregate](artifacts/verification/physical-admission-20261116/summary.json),
  [plan](docs/plans/ROADMAP-PHYSICAL-ADMISSION.md). Frozen source revision
  `d0fdeda` plus captured owned delta files; all536 identities match at verification.
  No migration/store/dependency/runtime permission/production or operational
  Sentinel source/state/process change. Negative signed pair envelopes are
  temporary; retained outcomes/frozen assertions carry that narrower evidence.
- Next executable action: implement publication/current-checkpoint-bound quarantine
  with gate lock before comparison and actual wait-race test, then fresh complete
  original/reference/current-authority physical review/check through existing
  reconciliation transactions. [Review format/transaction design](docs/decisions/PHYSICAL_RECOVERY_REVIEW.md)
  is accepted; its full implementation/qualification remain required. Full roadmap
  remains unfinished; no automatic release or logical-domain coercion.


## ROADMAP-PHYSICAL-007 — quarantine and current-authority phases —17 November 2026

- Owner: AETHER-PRINCIPAL-001; one primary engineer.
- Implementation: `IMPLEMENTED` for publication/current-checkpoint-bound
  quarantine and complete workspace access/evidence commissioning. Full fresh
  physical original/reference/unknown-field reconciliation review `IN_PROGRESS`.
  Physical quarantine compares after the actual exclusive gate wait, commits
  receipt/audit atomically, preserves its observation clock on retry and denies
  changed outer receipt/audit. New `physical-reconcile` authenticates the complete
  cohort and retains exact receipt/checkpoint fences inside existing serializable
  access/evidence transactions. Legacy consumers on physical gates also enforce
  the cohort. Partial/ambiguous failures never report complete reconciliation.
- Verification: scoped `PASSED` — frozen PG17.12/schema030 installed007 eight
  race events/zero skips in591.70s, four target pairs/all77 tables, actual gate
  waits/committed-field denials/rollback, quarantine/current phases/partial
  failure/resume/stable retry/receipt/audit denials and cleanup. Three actual
  SQL transaction events/zero skips,13 scoped races/one live skip,319 regression
  events/three live skips,2568 full backend events/70 explicit external skips,
  full vet and final20 journal races/zero skips pass. Independent verifier exit0
  rechecks544 source files,441 artifact hashes,30 signatures and16 log prefixes.
  Full physical original/current-content review verification stays `PARTIAL`.
- Qualification: bounded `PILOT_VALIDATED` for disposable same-host SQL/CLI
  admission/current phase scope; full physical/DEP-012/G4/production remain
  `UNQUALIFIED`. Newer physical holds/ledger/original review, custody/estate,
  source fencing/host/media/key loss/HA/capacity/RPO/RTO remain required.
- Blocker: `NONE` for safe development. No migration/store/dependency/runtime
  grant, production operation or operational collector configuration change.
  Preserve concurrent frontend/operator/telemetry work. Earlier001/002 failures,
  installed003 total-context expiry, interrupted004 and005 absent-cursor fixture
  failure remain `FAILED`; each runner confirms owned cleanup. Default-/tmp
  compilation failed ENOSPC; corrected disk-backed scratch races passed.
  Installed006 fully passed three targets, then failed the after-C note-row
  assumption; that target intentionally has no notes. The final fixture changes
  retained users.name on every target and restores exact original fingerprints.
- Evidence: [reconciliation plan](docs/plans/ROADMAP-PHYSICAL-RECONCILIATION.md),
  [accepted transaction decision](docs/decisions/PHYSICAL_RECOVERY_REVIEW.md),
  [operator contract](docs/PHYSICAL_RECOVERY_OPERATOR.md); frozen current sources,
  actual SQL/test/CLI logs in `artifacts/verification/physical-quarantine-20261116`.
- Evidence supplement: [verified aggregate](artifacts/verification/physical-quarantine-20261116/summary.json)
  and [current report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md). All integrating
  owned sources match frozen007; the sole later journal test ESRCH delta has
  independent20-race evidence. Historical failed runs and unavailable catalogue
  evidence remain explicit, with no inherited production qualification.
- Next executable action: implement the complete fresh physical original/
  reference/newer-authority/hold/ledger review without logical-proof conversion,
  then continue dependency-ready roadmap work. Full master roadmap remains active.


## QA-JOURNAL-001 — synchronize admitted-original cancellation evidence —17 November 2026

- Owner: AETHER-PRINCIPAL-001. Implementation: `IMPLEMENTED` for the regression
  fixture correction; collector product behavior is unchanged. Child PID-file
  publication occurs before event output and queue admission. The test now waits
  for the real durable pending original before cancellation and treats only
  ENOENT/ESRCH as a disappeared /proc process, retaining live-descendant/error
  refusal and the original admission/reaping deadlines.
- Verification: `PASSED` —20 final race repetitions/zero skips, scoped journal
  vet, full backend2568 pass events/70 explicit service-dependent skips. The later
  ESRCH test-only correction has separate final race evidence. Initial full
  backend failed premature-admission assertion; focused001 passed19/20 but failed
  an actual /proc ESRCH disappearance. Failed logs remain retained.
- Qualification: `NOT_APPLICABLE` for test synchronization; no additional
  collector/estate/storage/production qualification. Blocker: `NONE`.
- Evidence: `artifacts/verification/physical-quarantine-20261116/checks.json`,
  `journal-cancellation-races001.log`, final002, `backend-tests001.log`, final002
  and `journal-final-vet.log`; current source is
  `backend/internal/logcollector/journal_security_test.go`.
- Next executable action: continue the active physical admission/current-authority
  implementation and required original-row review. Full roadmap remains unfinished.

## REVIEW-MISSING-001 — verify pasted missing-feature counts — 17 November 2026

- Owner: AETHER-PRINCIPAL-001. Implementation: `IMPLEMENTED` for bounded
  metadata comparison and review documentation; no product changes.
- Verification: `PASSED` for catalogue JSON counting and transcribed-ID
  comparison: 309 catalogue rows (59 implemented/78 partial/172 missing),
  missing priority counts 11/103/51/7. Pasted checklist has 214 distinct IDs,
  priority counts 11/148/48/7; 140 missing/36 partial/33 implemented/five unknown,
  32 missing IDs omitted and 68 priority mismatches. Sampled names/source confirm
  existing IDs were also relabelled. No application/runtime tests were executed.
  Catalogue generator consistency separately `FAILED` (exit1), missing historical
  `artifacts/verification/telemetry-capacity-021.json`; no evidence fabricated.
- Qualification: `NOT_APPLICABLE` for the review; existing product gates stay
  unqualified. Blocker: `NONE` for counting; historical artifact is required for
  full generated catalogue evidence consistency. Catalogue date15 November can
  lag later implementations; full physical/DEP-012 remains unfinished.
- Evidence: [review](docs/PASTED_REVIEW_FACT_CHECK.md#pasted-172-missing-features-checklist--17-november-2026),
  [input IDs/counts/catalogue hash and discrepancies](artifacts/verification/pasted-missing-review-20261117.json),
  current catalogue/ADR-011 and sampled command-center/auth/on-call source.
- Next executable action: use exact current catalogue identities and task/evidence
  when exporting the planning backlog; exclude retired AI work. Continue the
  previously authorized fresh physical original/reference/hold/ledger review
  recorded in the handoff without treating this pasted checklist as authoritative.

## ROADMAP-PHYSICAL-008 — transaction-local gate/audit integrity — 17 November 2026

- Owner: AETHER-PRINCIPAL-001. Implementation: `IMPLEMENTED` for shared physical
  gate/receipt/audit verification before every access/evidence write or retry,
  including legacy consumers and quarantine retry. Purely logical contracts stay.
- Verification: scoped `PASSED` — actual PG17.12/schema030 transaction regressions
  pass27 events/zero skips; scoped recovery/dbschema/platform/CLI races pass545
  events/15 named external skips; scoped vet passes. Frozen installed001 passes
  eight race events/zero skips in599.12s, four target pairs/all77 tables,
  admission/current phases/partial failure/resume/stable retry/tamper denials
  and owned cleanup. Independent verifier exit0 checks545 source identities/
  441 artifact hashes/30 signatures/16 log prefixes/receipts; no source deltas.
  Frozen before001 fails25 events/two passes/zero skips, reproducing22 leaf
  acceptance defects; its owned cleanup passed. Failed evidence is retained.
- Qualification: `PILOT_VALIDATED` for bounded same-host SQL/CLI integrity scope;
  full physical/DEP-012/G4 remains `IN_PROGRESS`/`PARTIAL`/`UNQUALIFIED`.
- Blocker: `NONE` for safe development. No migration, grant, new dependency,
  operational collector change or production operation. Full original/reference/
  unknown-field/newer-controls/holds/ledger and external custody/HA/RPO/RTO remain.
- Evidence: [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#transaction-local-gate-and-audit-integrity--17-november-2026),
  [plan](docs/plans/ROADMAP-PHYSICAL-RECONCILIATION.md#transaction-local-gate-and-audit-integrity--17-november-2026),
  `artifacts/verification/physical-gate-integrity-20261117` frozen sources and logs;
  `backend/internal/recovery/physical_gate.go`, platform caller and actual pgx
  negative regressions; [verified aggregate](artifacts/verification/physical-gate-integrity-20261117/summary.json).
  Installed runner session63501 completed exit0; do not poll or restart it.
- Next executable action: implement the accepted complete fresh physical original/
  reference/unknown-field/newer-authority/hold/ledger review without logical-proof
  conversion or enterprise recovery gate completion. Current handoff retains
  exact commands, failures, results and independent qualification prerequisites.


## ROADMAP-PHYSICAL-009 — fresh physical original-row review — 17 November 2026

- Owner: AETHER-PRINCIPAL-001. Implementation: `IMPLEMENTED` for separate physical
  capture/seal/verify/fresh-check, same-snapshot original reference/host admission,
  exact original-baseline access plans, unknown-column comparison, signed
  control/compaction deltas, prefix/append linkage and independently computed counts.
  Later peer-review corrections add pre-mutation unrepresented-JSON refusal,
  exact relational phase clocks and distinct unsigned fresh-check observations.
- Verification: `PARTIAL` for the full requirement. Frozen installed008 passed
  eight race events/zero skips, four target pairs/all77 tables,32 actual SQL
  events/zero skips in980.04s; cleanup and independent553-source/497-hash/
  34-signature/16-log-prefix verification passed. Later clock/JSON transactions003
  pass135 race events/zero skips/three repetitions with whole-database rollback
  fingerprints; old-code baseline reproduces actual policy JSON erasure.
  Final physical installed010 PASSED8 race events/zero skips, four targets/all77
  tables,45 actual SQL events/zero skips in987.07s; cleanup and independent555
  frozen sources/497 artifact hashes/34 signatures/16 prefixes verify, with no
  owned source deltas. Eight initial/resumed fresh-check observations retain
  actual distinct IDs/clocks and the signed manifest digest.
- Qualification: bounded `PILOT_VALIDATED` for declared same-host SQL/physical
  fixtures; full physical, combined newer physical hold/ledger, DEP-012/G4 and
  production remain `UNQUALIFIED`. No parent requirement flag is completed.
- Blocker: `NONE` for locally executable work. Unknown original control JSON
  reconciliation is deliberately refused until a migrated preservation contract
  exists; direct trusted SQL is outside this Go guard. Independent estate/custody,
  HA/media/key loss/capacity/measured RPO/RTO require external commissioning.
- Evidence: [plan](docs/plans/ROADMAP-PHYSICAL-RECONCILIATION.md),
  [operator procedure](docs/PHYSICAL_RECOVERY_OPERATOR.md#read-only-originalreference-review),
  [report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md),
  [guard report](docs/reports/RECOVERY-ORIGINAL-JSON-GUARD.md),
  `artifacts/verification/physical-original-rows-20261117` preserves all attempts,
  frozen sources, actual logs, manifests and independent verifiers.
- Next executable action: continue the authorized topology vertical slice, retaining
  separate combined actual physical newer control/hold/ledger qualification and
  develop the compatible unknown-JSON preservation migration. Frontend/API
  integration is `NOT_APPLICABLE` to private commissioning tools. No product
  migration, new store, dependency, runtime grant or release operation.

## ROADMAP-TEAM-001 — user-authorized parallel ownership — 17 November 2026

- Owner: primary engineer integrating frontend/backend/database subagents;
  delegation explicitly requested by the user in the active session.
- Implementation: `IMPLEMENTED` for scoped fleet-import safety, backend stream
  authority/transport bounds, runtime database admission, pool-isolation coverage
  and frontend stream-refresh recovery. The full roadmap remains `IN_PROGRESS`.
  Root owns physical recovery and global integration; no agent replaces dirty work.
- Verification: `PASSED` for the declared scoped increments and current local
  make-verify check/test/build. Full integrated installed acceptance remains open.
  Current full backend passes2614 test events/69 named external skips; full vet
  passes. Python suite passes442 tests/136 declared skips. Scoped evidence below
  retains exact environments and distinct verification/qualification.
- Qualification: `UNQUALIFIED` for full integrated product/production. Blocker:
  `NONE` for local integration; catalogue --check fails missing historical
  telemetry-capacity-021.json. No copy exists in local Git history; never fabricate it.
- Next executable action: implement the real neighbor-evidence topology vertical
  slice in coordinated backend/database/frontend ownership. All former test handles
  are closed; preserve completed frozen evidence and concurrent user changes.


## ROADMAP-TEAM-002 — scoped subsystem implementation evidence

| Unit / owner | Implementation | Verification | Qualification | Blocker / next action | Evidence |
| --- | --- | --- | --- | --- | --- |
| NET-022/NET-002 import response — frontend agent | IMPLEMENTED | PASSED:232 frontend tests,9 browser cases,typecheck/build,162 source/34 artifact verification | UNQUALIFIED for installed pgx/source/operator workflow | NONE; qualify complete actual source ingestion, persistence and operator loop | [Import report](docs/reports/INVENTORY-IMPORT-RESPONSE-SAFETY.md) |
| SEC-001/SEC-005 operational SSE — backend agent | IMPLEMENTED | PASSED:32 final scoped races/zero skips,vet; originating-session/current membership/site/write/flush/cancellation negatives | UNQUALIFIED for installed RLS/IdP/proxy/HTTP2/capacity | NONE; qualify installed authority and transport load | [Stream report](docs/reports/OPERATIONAL-STREAM-HARDENING.md) |
| SEC-002 runtime admission — database agent | IMPLEMENTED | PASSED:27 actual PG17.12/schema030 races/zero skips,vet,cleanup,533 archived source/9 artifact verification | PILOT_VALIDATED for declared same-host component only | NONE; full isolation/worker/estate acceptance remains | [Admission report](docs/reports/RUNTIME-DATABASE-ADMISSION.md) |
| SEC-002 pooled isolation coverage — database agent | IMPLEMENTED (test-only; no leak reproduced) | PASSED:27 actual PG race cases/zero skips,three repeats/216 workload increments,blocking/rollback/reset/FK negatives,vet,cleanup,534-source/9-artifact verification | PILOT_VALIDATED for bounded Store.With pool scenario only | NONE; full worker/job/collector/estate isolation remains | [Pool report](docs/reports/POOLED-WORKSPACE-ISOLATION.md) |
| AC-19/AC-36 original JSON/phase clocks — backend+root; database verification | IMPLEMENTED for guard/comparator; unknown-key import unsupported | PASSED:135 actual PG race events/zero skips/three repeats,exact full-database denial fingerprints; old-code erasure reproduced,vet/cleanup/verifier pass | PILOT_VALIDATED for SQL/TEMPLATE component only | NONE for guard; develop migrated unknown-key preservation and complete actual physical current-control cases | [Guard report](docs/reports/RECOVERY-ORIGINAL-JSON-GUARD.md) |
| UI-014 live stream refresh — frontend agent | IMPLEMENTED | PASSED:237 tests/typecheck/build,15 browser cases/zero skips;165 captured/201 frozen frontend-public identities,277 artifact hashes and current scoped App/helper agreement verified | UNQUALIFIED for actual installed identity/store/browser/load | NONE; integrate final frozen build/evidence without inheriting typography/current external deltas | [UI stream report](docs/reports/OPERATIONAL-STREAM-FRONTEND.md) |

No row closes an entire catalogue capability or release gate. Frontend/backend
fixtures and actual disposable PostgreSQL component evidence retain distinct scopes.
Production deployment, destructive migration, operational credentials and running
collector configurations were not changed. AI features remain retired by ADR-011.


## NET-TOPOLOGY-001 — reported-neighbor topology vertical slice

- Owner: AETHER-PRINCIPAL-001 coordinating user-authorized backend/database/frontend
  agents. Original requirements: NET-004/NET-005/NET-008; native NET-003/004
  acquisition, full interface/circuit inventory and automatic-topology qualification
  remain open. Priority: P1 dependency-ready work following verified foundations
  and the user's specific dashboard/topology inquiry.
- Implementation: `IMPLEMENTED` for the bounded normalized reported-neighbor
  workflow: governed profiles,current-authority typed admission,retained originals/
  links/generations and integrated React graph/list/detail/source controls. Native
  acquisition remains `NOT_STARTED`; full NET-003/004/005/008 requirements are open.
- Verification: `PASSED` for this bounded normalized API/UI/SQL/recovery slice. Final
  installed011 independently PASSED actual PostgreSQL/HTTPS/browser normal/race,
  54 SQL race events/zero skips,8 encrypted logical-restore events/zero skips,
  49 standalone executions/one declared RLS skip,36 runner-fixture tests,vet and
  cleanup. Root full backend PASSED2625 events/77 external skips; Python443 tests/
  136 skips; frontend251 units/type/build and183 full browser cases/zero skips.
  573 backend source/archive identities and235 frontend inputs match current source.
  Physical003 PASSED8 physical race events/zero skips,45 transaction events,
  four target pairs/all80 tables,nonempty topology/profile preservation,934.76s,
  cleanup and independent566 source/501 artifact/34 signature/16 prefix checks.
  Current source agrees with frozen evidence. Physical001 covers earlier DDL;
  interrupted physical002 remains incomplete and retained.
  Qualification:
  `UNQUALIFIED`. Blocker: `NONE` for local implementation; native/device/estate/
  capacity and production qualification need their independent evidence.
- Evidence: [ADR-036](docs/ARCHITECTURE_DECISIONS.md#adr-036--retained-reported-neighbor-topology),
  [supporting decision](docs/decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md),
  [plan/acceptance/ownership](docs/plans/TOPOLOGY-NEIGHBORS.md),
  [executed database scope](docs/reports/TOPOLOGY-DATABASE.md),
  [integrated frontend](docs/reports/TOPOLOGY-FRONTEND.md),
  [root integration/retained failures](docs/reports/TOPOLOGY-INTEGRATION.md),
  retained attempts in `artifacts/verification/topology-neighbor-schema-20261117/`.
- Next executable action: inspect and implement signed current-profile
  checkpoint/recovery authority under a compatible reviewed proof contract before
  a future recovery release; native acquisition,
  ARP/FDB,physical mapping and full automatic-topology work remain separate open
  requirements. Do not treat the tested graph as full NET-008 completion.
- Compatibility: additive migration031 development only; no production execution,
  auto-downgrade, destructive history cleanup or operational credential/device change.
  Matching-release schema030 evidence remains immutable. Existing inventory device
  censuses and approved asset responsibilities are preserved.


## MASTER-EVIDENCE-001 — historical catalogue references

- Owner: AETHER-PRINCIPAL-001. Implementation: IMPLEMENTED for the reference
  census and crosswalk link-base correction; no historical evidence is recovered.
- Verification: PARTIAL — master generation/check and real source/document links
  pass except the declared missing historical artifacts. Full catalogue check
  FAILED at telemetry-capacity-021.json. Qualification: NOT_APPLICABLE for this
  record; no product qualification follows from metadata consistency.
- Blocker: seven historical references are missing under artifacts/verification/:
  collector-storage-guard-021.json,monitoring-loop-evidence-021.json,
  monitoring-loop-harness-020.json,telemetry-capacity-021.json,
  telemetry-workload-021.json,triage-recovery-020.json,watchdog-freshness-020.json.
- Evidence: root current integration/link census and generation results in
  artifacts/verification/topology-integration-20261117/. Existing topology source/
  test/proof artifacts independently pass; the missing older references do not
  become passing evidence or disappear from the original catalogue.
- Next action: recover exact original artifacts from trusted retained snapshots,
  verify identities,then rerun the existing full catalogue checker. Continue
  independent authorized implementation; never fabricate replacement history.

## NET-TOPOLOGY-002 — signed profile governance recovery

- Owner: AETHER-PRINCIPAL-001 coordinating user-authorized backend/database/frontend
  agents. Requirements NET-004/NET-005 and DEP-012 recovery integrity; dependencies
  NET-TOPOLOGY-001 and ROADMAP-PHYSICAL-009. Priority P1 foundation correction before
  extending native acquisition or using recovered profile authority.
- Implementation: IMPLEMENTED for the bounded profile-governance recovery extension. Payload schema2 captures the complete bounded
  connector/profile governance census. Additive032 imports exact valid retained
  history extensions in the existing quarantined evidence transaction; original
  raw connector overlay/count review is integrated with fresh physical review.
- Verification: PASSED for declared local integration. Backend126 component races/
  14 named infrastructure skips plus6 final capture races/zero skips and vet;
  database162 actual SQL race events/zero Go skips,8 encrypted logical restore,
  49 standalone/one RLS skip and36 fixture checks; actual HTTPS/React normal/race
  each7 phases/22 API reads/zero axe issues. Root full backend2664 pass events/
  90 declared skips,vet and Python443 tests/134 skips pass;27 generated API checks
  pass. Physical001 passes8 physical races/zero skips,45 SQL transaction events,
  four target pairs/all80 tables/two workspaces and943.53s; one measured signed
  later-profile revocation per pair,exact original/reference review,stable retry/
  partial failure/resume/tamper denial,574 source/501 artifact/34 signature/16 prefix
  independent checks and cleanup pass with zero source deltas. Qualification: UNQUALIFIED
  for commissioned recovery, independently latest custody,native estate and production.
- Blocker: NONE for local development. Historical catalogue references remain
  separately blocked under MASTER-EVIDENCE-001; production/device/custody/release
  qualification is not supplied by this local implementation.
- Evidence: [ADR-037](docs/decisions/TOPOLOGY_PROFILE_RECOVERY.md),
  [plan/acceptance](docs/plans/TOPOLOGY-PROFILE-RECOVERY.md). Current root artifacts
  `artifacts/verification/topology-profile-recovery-20261117/`, separate database
  and UI frozen runs retain their own source identities and outcomes.
  [Root integrated report](docs/reports/TOPOLOGY-RECOVERY-INTEGRATION.md) links
  final frozen/current inputs,actual outputs,retained failures and limits.
- Next action: inspect the existing native discovery/Telegraf acquisition and
  credential-governance boundary,then implement approved read-only LLDP/CDP
  acquisition feeding the current normalized profile admission contract under
  NET-004. Preserve device-census semantics and qualify actual protocol/device
  coverage separately. Combined newer physical hold/ledger/multistore recovery
  and independent release/HA/custody gates remain open.
- Compatibility: preserve031 and historical schema1 canonical bytes/signatures.
  No production migration/deployment, destructive downgrade, new store/dependency,
  credential/device change, AI feature or normal-operation release.

### NET-TOPOLOGY-003 — native passive neighbor acquisition

- Owner: AETHER-PRINCIPAL-001 coordinating user-authorized backend capture,
  database/delivery and frontend agents. P1; requirements NET-004/NET-008 and
  collector resource foundation TEL-004; dependencies NET-TOPOLOGY-001/002 and
  current schema032 authority. IDs follow the editable repository catalogue;
  TEL-009 names log ingestion/search and is not this native-capture task.
- Implementation: IMPLEMENTED for bounded read-only Linux LLDP/CDP collection,
  observer-scoped stable row IDs/latest withdrawal, private durable exact HTTPS
  delivery and integrated topology original/detail/intake views. No new schema,
  service, external dependency or production operation.
- Verification: PASSED for the declared scope. Final root frozen installed002
  passes142 component race events/2 explicit native prerequisites, then3 actual
  isolated native tests and2 actual API race tests including restricted PostgreSQL
  with zero skips. Independent602 source/archive/13 artifact checks and cleanup
  pass with no source deltas. Delivery120 races/zero skips; capture102 component
  races/2 opt-in skips, vet/fuzz/compilation; frontend19 scoped units/20 browser
  fixtures and actual normal/race7 phases/22 reads each pass. Current `make verify`
  exits0:256 frontend units, full Go tests/vet, Python443 tests/134 explicit skips,
  all builds. Default Go command output does not enumerate optional live skips.
- Qualification: UNQUALIFIED for device estates, kernel loss/fleet operations,
  local-spool host-loss recovery and production. Fixture protocol/identity data
  qualifies only the actual isolated component/integration paths.
- Blocker: NONE for the completed local slice. Actual permitted devices and
  accountable estate acceptance are absent; MASTER-EVIDENCE-001 still blocks
  generated catalogue consistency on seven missing historical artifacts.
- Evidence: [ADR-038](docs/decisions/TOPOLOGY_NATIVE_CAPTURE.md),
  [plan](docs/plans/TOPOLOGY-NATIVE-CAPTURE.md),
  [integration/commands/source identities](docs/reports/TOPOLOGY-NATIVE-INTEGRATION.md),
  [operator procedure](docs/TOPOLOGY_NATIVE_CAPTURE.md). Failed unsafe-parent
  fixtures and native descriptor-guard installed001 remain retained. Strict
  private-file, isolated-namespace, receipt, current-authority and contrast checks
  were preserved; latest typed rows and stale batch displays were corrected.
- Next action: implement measured AF_PACKET kernel-drop/receive accounting with
  explicit unsupported/unknown states and isolated saturation/failure tests under
  NET-004/TEL-004. Preserve original/receipt/authority bounds. Then extend approved
  read-only SNMP/MIB acquisition; ARP/FDB/interface/cable/circuit/VLAN/dependency
  and full automatic topology remain open alongside release/security/HA/recovery gates.

### REPO-AUDIT-001 — automated repository baseline — 17 November 2026

- Owner: AETHER-PRINCIPAL-001. Scope: current whole-repository automated baseline
  and targeted UI lint correction; the multi-phase roadmap/audit request remains
  in progress and is not represented as complete.
- Implementation: IMPLEMENTED for moving22 existing topology semantic typography
  declarations into the centralized stylesheet; no selector or token changes.
- Verification: PASSED for Node 24.22.3 frontend typecheck,256 component tests,
  production build, typography/font integrity/package checks and Python443 tests/
  184 explicit prerequisite skips. PARTIAL overall: Go test/vet/build and browser
  E2E NOT_RUN because this environment has no Go toolchain or browser executable.
  Catalogue consistency remains blocked by seven absent historical evidence files.
- Qualification: UNQUALIFIED for product, installed or production readiness.
- Findings: frontend build retains the 961.62kB minified JavaScript chunk warning;
  no threshold was suppressed. Initial Node22 invocation lacked Node 24's test
  isolation option; the declared Node 24 toolchain passed without source workaround.
- Evidence: [repository audit report](docs/reports/REPOSITORY-AUDIT-2026-11-17.md).
  No migration, dependency, production operation or synthetic historical evidence.
- Next action: continue NET-TOPOLOGY-003 measured AF_PACKET receive/kernel-drop
  accounting and isolated saturation/failure tests; complete remaining roadmap
  dependencies with full required toolchain and external qualification inputs.

### NET-TOPOLOGY-003 follow-up — AF_PACKET socket receive/drop accounting

- Owner: AETHER-PRINCIPAL-001. Scope: per-socket Linux receive accounting only;
  no wire-wide or lossless capture claim.
- Implementation: IN_PROGRESS. Added a one-time `PACKET_STATISTICS` query before
  the finite AF_PACKET socket closes. Results distinguish measured (including an
  explicit zero), unsupported, and unknown with bounded reason codes. Legacy
  retained capture JSON remains readable as unmeasured. Added component state /
  compatibility tests and isolated namespace saturation/counter-decoding tests.
- Verification: NOT_RUN for Go in this checkout because no Go toolchain is present.
  No Go test, race, vet, build or isolated namespace test is claimed.
- Qualification: UNQUALIFIED. No device-estate or production claim.
- Blocker: Go 1.26.10 and the owned namespace lab are not available locally. Attempt
  remote CI for compile and component tests; run isolated saturation acceptance only
  in a host that satisfies the dedicated unshare/veth prerequisites.
- Evidence: [plan](docs/plans/TOPOLOGY-CAPTURE-LOSS-ACCOUNTING.md) and updated
  [operator interpretation](docs/TOPOLOGY_NATIVE_CAPTURE.md). No schema or
  dependency change; passive admission/original/receipt bounds are unchanged.

### NET-TOPOLOGY-003 follow-up verification — 17 November 2026

- Implementation: IMPLEMENTED for the socket-accounting slice. Workflow changes
  gate privileged namespace acceptance on an explicit hosted-runner capability
  probe; they do not weaken or substitute the isolated saturation test.
- Verification: PASSED for Go 1.26.10 race tests of capture/delivery/CLI packages,
  platform integration test compilation, `go vet` on all affected packages, and
  CLI build in GitHub Actions run [44160161672](https://github.com/KingKnull/NOC/actions/runs/44160161672).
  The runner denied `unshare --user --map-root-user --net`; therefore native packet,
  PostgreSQL/API, and cleanup acceptance were `NOT_RUN`, not passed. The earlier
  lab failure [44159699393](https://github.com/KingKnull/NOC/actions/runs/44159699393)
  was specifically `unshare: write failed /proc/self/uid_map: Operation not permitted`.
- Qualification: UNQUALIFIED. No isolated saturation result, permitted target
  device evidence, installed acceptance, or production claim.
- Blocker: privileged user/network namespace runner is required for isolated
  packet and PostgreSQL/API lab acceptance. Do not bypass isolation or convert its
  absence into a passing acceptance result.
- Evidence: [accounting plan](docs/plans/TOPOLOGY-CAPTURE-LOSS-ACCOUNTING.md),
  [operator guide](docs/TOPOLOGY_NATIVE_CAPTURE.md), dedicated workflow
  `.github/workflows/native-neighbor-capture.yml`. The run's retained-artifact
  download returned EOF in this environment; step conclusions and runner
  annotation are the available evidence. Full `Verify` run
  [44160931187](https://github.com/KingKnull/NOC/actions/runs/44160931187) also
  failed at the grouped source/generated-assets step. Local reproduction passed
  TypeScript and UI asset checks but confirmed the register check is blocked by
  missing ignored historical evidence `artifacts/verification/telemetry-capacity-021.json`.
  No synthetic file was added; all seven missing historical references remain.
- Next: obtain an isolated Linux runner permitting the required user/network
  namespaces; complete saturation, PostgreSQL/API and cleanup acceptance, then
  continue dependency-ordered roadmap work and whole-project audit fixes. The
  entire roadmap/audit request remains IN_PROGRESS.


### REPO-AUDIT-001 follow-up — 17 November 2026

- Implementation: IMPLEMENTED for route/panel lazy loading and strict CI check
  ordering; no route, data, authorization, or evidence semantics changed. Deferred
  chunks retain the existing local CSS/font assets.
- Verification: PASSED — Node 24.22.3 typecheck,256/256 frontend component tests,
  production build,29 local font/license checks, Python443 tests/184 explicit
  prerequisite skips, and188/188 browser E2E in5.8 minutes. The local E2E browser
  was Chromium153 from an npm package, not Playwright's pinned Chromium156.
  Production entry is352.54kB/106.64kB gzip, down from961.62kB/264.46kB; largest
  deferred chunk79.91kB; no chunk-warning threshold was changed. `git diff --check`
  passes. Go full-suite and native AF_PACKET/PostgreSQL acceptance remain NOT_RUN
  locally; the isolated hosted runner denied namespaces.
- Audit fixes: browser typography check now treats HTTP304 as a valid cached font
  response; forced-color focus E2E now uses real Tab navigation. `Verify` now runs
  its strict generated-catalogue evidence gate last so that the known missing
  historical artifact does not suppress independent verification suites.
- Qualification: UNQUALIFIED for installed/product/production readiness.
- Blocker: seven historical catalogue evidence artifacts and local Go/PG17 remain
  unavailable; CI will establish full Go/browser outcome after workflow run. Native
  packet acceptance still needs a runner allowing the isolated user/network namespace.
- Evidence: [audit report](docs/reports/REPOSITORY-AUDIT-2026-11-17.md),
  [project-status index](docs/PROJECT-STATUS.md), `.github/workflows/verify.yml`.
  No dependency or migration change; temporary Node/Chromium/ffmpeg packages stayed
  outside tracked dependency manifests.
- Next: run updated full Verify workflow; recover the seven evidence files from
  trusted originals; perform native lab on a permitted host; continue the
  dependency-ordered P0–P3 roadmap. The user's broad roadmap/audit directive
  remains IN_PROGRESS, not complete.

### NET-TOPOLOGY-004 — kernel drop accounting and topology navigation

- Owner: AETHER-PRINCIPAL-001 coordinating explicitly requested backend,
  database/delivery and frontend agents. P1; requirements NET-004/NET-008/TEL-004,
  dependencies NET-TOPOLOGY-003 and existing signed-page/current-authority fences.
- Implementation: IMPLEMENTED for actual kernel accounting, additive protected
  originals, streaming retained status, bounded failed-capture diagnostics and
  reauthorized Previous paging/zoom/keyboard controls. Full requirements remain open.
- Verification: PASSED for the declared scopes. Root installed001 passes187 component race events/four
  default native prerequisite skips, then five actual isolated native tests and
  two actual API/restricted PostgreSQL races with zero skips. Independent608
  current/source-archive identities/14 artifact hashes and owned cleanup pass.
  Synthetic512-frame saturation measures512 received/509 dropped/buffer2304;
  reset/queued-byte/cached-accounting/reopen/cancellation paths pass. Delivery165
  races/zero skips and capture132 component races/four native prerequisites,
  vet/build/compilation pass. `make verify` passes258 frontend units/zero skips,
  type/build, full Go vet/default tests, Python445/134 explicit prerequisites and
  all binaries, with no declared source deltas during the run. Final frontend
  attempt004 passes21 scoped units/type/build/27 browsers/zero skips,855 inputs/
  44 build/24 artifact identities. Actual installed001 normal/race each pass one
  restricted PG/HTTPS test/eight browser phases/22 reads/zero API/page/axe errors,
  1464 inputs/44 build/33 artifacts and cleanup. Previous is fixture-only for
  installed three-edge data. Retained failed attempts preserve their actual scope.
- Qualification: UNQUALIFIED; actual device/fleet/host-loss/production and
  independent operator/screen-reader/security/HA/capacity/recovery gates remain.
- Blocker: NONE for local work. MASTER-EVIDENCE-001 still blocks catalogue
  generation on its seven unavailable original artifacts.
- Evidence: [ADR-039](docs/decisions/TOPOLOGY_KERNEL_ACCOUNTING.md),
  [plan](docs/plans/TOPOLOGY-KERNEL-ACCOUNTING.md),
  [executed results and exact commands](docs/reports/TOPOLOGY-KERNEL-INTEGRATION.md).
  Width/reset/modulo observations are not exhaustive network-loss measurements.
  Legacy bytes/API/schema/receipts/authority remain intact; rollback preserves
  new originals and requires a compatible reader. No new dependency/migration.
- Next action: NET-TOPOLOGY-005 implements bounded retained-observation comparisons
  from existing records while approved remote SNMP/MIB target/credential transport
  remains in the queue. Preserve prior frozen evidence; no full history/native/
  physical/release gate is closed by the completed bounded kernel slice.

### NET-TOPOLOGY-005 — retained source-observation comparison

- Owner: AETHER-PRINCIPAL-001 coordinating user-requested backend/database/frontend
  agents. P2/v2 source requirement NET-007; bounded existing NET-008 substrate.
  Full native/physical prerequisites and capability acceptance remain open.
- Implementation: IMPLEMENTED for the bounded slice. Origin-gated snapshot
  list/direct lookup, authority-bound cursors and stable-key comparison are in
  `backend/internal/platform/topology_history*.go`; this increment adds the
  lazy authorized history/comparison UI, strict response contracts, additive
  OpenAPI operations and focused regression coverage. Fixed a comparison-page
  offset bug that returned empty rows whenever a continuation existed. Existing
  navigation/browser source and retained topology storage remain unchanged.
- Verification: PARTIAL PASS. Frontend typecheck/production build and all 262
  component tests pass; all 28 topology E2Es pass, including lazy loading,
  snapshot selection, comparison paging, responsive overflow and axe checks.
  OpenAPI generation/check, JSON parsing, typography/assets/colors and diff
  checks pass. E2E used temporary Sparticuz Chromium 153 with video disabled,
  not pinned Playwright Chromium 156. Backend: real go1.26.11 bootstrapped from
  official sources; gofmt/vet pass; focused topology/history tests pass with
  `-race` against the memory store and disposable restricted PostgreSQL 17.9,
  including descending keyset paging, changed rows across comparison cursor
  pages, hidden-origin filtering before disclosure and refused hidden direct
  lookups. Regression fixes outside this slice: duplicate test type name in
  neighborcapture; bounded mid-exit settle window in the logcollector journal
  cancellation test. Full `go test -race ./...` (with pg_dump client tools and
  the `noc_acceptance_lab` database) passes 23 of 25 packages, including every
  topology, history, recovery and logcollector test; the two failing packages
  predate this slice and lie outside its code (one signed fixture review drift
  case in internal/platform; three internal/sentinel mutation cases needing
  finer stat timestamp resolution than this sandbox kernel provides).
- Qualification: UNQUALIFIED for production/native/physical/estate operation.
  Blocker: NONE for this bounded local slice; independent acceptance and the
  full native/physical capability remain open.
- Evidence: [plan](docs/plans/TOPOLOGY-OBSERVATION-HISTORY.md),
  [ADR-040](docs/decisions/TOPOLOGY_OBSERVATION_HISTORY.md), generated
  `api/openapi.json`; existing031/032 retained link IDs/publication origins and
  current historical profile/batch visibility. Snapshot records do not retain
  historical labels/physical validity; recorded clocks can be nonmonotonic, so
  order by revision.
- Next action: track the pre-existing signed fixture review drift case and the
  stat-timestamp-sensitive sentinel cases as separate defects, then keep
  NET-007/native/physical qualification and approved read-only SNMP/MIB
  acquisition queued.

### NET-SNMP-001 — bounded read-only SNMP/MIB acquisition — 17 November 2026

- Owner: AETHER-PRINCIPAL-001 coordinating user-requested backend agents.
  P1; requirement NET-004 remote neighbor evidence under
  [ADR-041](docs/decisions/TOPOLOGY_SNMP_ACQUISITION.md); bounded approved
  scope. Estate/production qualification and full automatic topology remain
  open.
- Implementation: IMPLEMENTED for the engine slice in `backend/internal/snmp`.
  Read-only by construction: the BER codec and request builders can only
  produce GET, GETNEXT and GETBULK; SET/TRAP/INFORM transmission is
  unconstructible and any write PDU received in a response position fails
  closed. SNMPv2c and SNMPv3 authPriv (SHA-1 HMAC-SHA1-96, AES-128-CFB,
  RFC 3414 key localization and secret zeroization; bounded authoritative
  engine discovery and time-drift report retry). Finite approved budgets: 1–4
  explicit host:port agents, 1–32 allowlisted OIDs, 100–5000 ms timeout, 0–1
  retries, 1–256 rows per walk, 512–65535 byte responses, 1–60 s wall budget.
  Bounded IEEE 802.1AB LLDP-MIB decoding (lldpRemEntry columns 4–10 and
  lldpLocPortId) into the existing governed neighbor contract
  (protocol/chassis/port identities and freshness) with explicit unmapped
  states; raw values that cannot be represented as contract-valid Identities
  are reported, never coerced. Protected target/credential transport, API/UI
  plan-approve-run workflow integration and ARP/FDB/interface/cable/circuit/
  VLAN/dependency discovery remain queued and are not claimed.
- Verification: PARTIAL PASS. gofmt/vet/build pass; `go test ./internal/snmp`
  passes 20 tests including actual loopback UDP integration against a scripted
  read-only agent (v2c and v3 authPriv walks, engine discovery, wrong-key and
  allowlist refusals, truncation/budget states), strict codec bounds,
  write-PDU refusal at construction and receipt, and USM
  localization/authentication/privacy tamper rejection; `-count=3` and
  `-race` pass. Focused Topology/History regression passes against the
  restricted PostgreSQL 17.9 lab. Full-suite reconciliation pending this
  environment's final record. No vendor estate, device or production
  operation.
- Qualification: UNQUALIFIED for estate, production or device operation.
  Blocker: NONE for this bounded engine slice; approved target/credential
  transport and estate acceptance remain open.
- Evidence: [plan](docs/plans/TOPOLOGY-SNMP-ACQUISITION.md),
  [ADR-041](docs/decisions/TOPOLOGY_SNMP_ACQUISITION.md); tests in
  `backend/internal/snmp/{ber_pdu,usm,agent}_test.go`.
- Next action: approved read-only SNMP/MIB target/credential transport and the
  API/UI approve-run workflow, then remote neighbor rows into the governed
  pipeline; ARP/FDB/interface/cable/circuit/VLAN/dependency discovery and
  estate qualification stay queued.

### NET-SNMP-002 — approved SNMP plan/approve/run workflow with protected credential transport — 17 November 2026

- Owner: AETHER-PRINCIPAL-001 coordinating user-requested backend agents.
  P1; requirement NET-004 orchestration under
  [ADR-042](docs/decisions/SNMP_PLAN_WORKFLOW.md); rebuild of the lost
  workflow layer over the ADR-041 engine. ARP/FDB/interface/cable/circuit/
  VLAN/dependency discovery and estate/production qualification remain open.
- Implementation: IMPLEMENTED. Schema 33 (`snmp_plans`/`snmp_runs`) with
  proposal/approval/revocation and run state machines, approval separation,
  immutability and revocation fences, workspace RLS, capacity limits (50 plans,
  100 runs/plan), and the recovery bridge regenerated through 33. Protected
  credential transport is operator-provisioned
  `NOC_SNMP_CREDENTIALS[_FILE]` profiles (≤16 strict-JSON references,
  v2c/v3-authPriv), referenced only by `credential_ref` + public
  `credential_kind`; secrets never enter requests, store, audit/changes history
  or responses, and in-memory working copies are zeroized. Workflow: propose
  (immutable literal targets/profile/budgets/reason/validity), independent
  approve (review reason, bounded expiry 1–1440 min), permanent revoke,
  idempotent bounded runs with retained leases, immutable run evidence with
  per-agent outcomes and exact rows expected/acquired/published accounting.
  Collected LLDP neighbor rows are admitted only as ordinary `topology.Batch`
  through the governed ingestion pipeline with profile-hash and binding
  verification, idempotent receipts, plan/run provenance metadata and topology
  generation publication; mid-run revocation suppresses admission
  (`authorization_changed`, zero published); `max_rows` truncation is explicit.
  API: 7 secret-free endpoints under `/snmp` (OpenAPI
  `scripts/snmp_openapi.py`); UI: `SnmpPanel` plan/approve/revoke/run with
  secret-rejecting evidence validators.
- Verification: PARTIAL PASS. gofmt/vet/build pass; four workflow tests in
  `backend/internal/platform/snmp_workflow_test.go` pass: governance/secret
  exclusion and publication (including a store-wide secret-leak scan), mid-run
  revocation and truncation accounting, a real UDP loopback engine/agent
  collection published through the governed pipeline, and secret provisioning
  bounds. `backend/internal/snmp` engine tests remain green. Frontend `tsc`
  plus 266 tests (including 4 new SNMP evidence tests) pass. OpenAPI
  regeneration diff is additive (snmp paths/schemas plus schema-33 enum
  bumps). Full-suite reconciliation pending this environment's final record.
  No vendor estate, device or production operation.
- Qualification: UNQUALIFIED for estate, production or device operation.
  Blocker: NONE for this bounded workflow slice; estate acceptance and the
  queued discovery families remain open.
- Evidence: [plan](docs/plans/SNMP-PLAN-WORKFLOW.md),
  [ADR-042](docs/decisions/SNMP_PLAN_WORKFLOW.md); migration
  `backend/db/migrations/033_snmp_workflow.sql`; tests in
  `backend/internal/platform/snmp_workflow_test.go` and
  `frontend/tests/snmp-workflow.test.mjs`.
- Next action: ARP/FDB/interface/cable/circuit/VLAN/dependency discovery
  families and estate qualification stay queued; continue the roadmap queue.

### NET-SNMP-003 — ARP and MAC discovery (bounded acquisition slice) — 17 November 2026

- Build: PARTIAL. Protocol-derived ARP/MAC **acquisition** is implemented as
  bounded slices NET-SNMP-001 (engine), NET-SNMP-002 (workflow) and this slice;
  **endpoint reconciliation is not implemented** and remains the open NET-003
  continuation.
- Implementation: IMPLEMENTED for acquisition/retention under ADR-043. Schema
  34 adds immutable `snmp_endpoint_observations` (insert-only grants, RLS,
  per-workspace 5000 / per-run 100 capacity fences, recovery bridge through
  34). Plan configs select an immutable table set (1-3 of lldp/arp/fdb; absent
  means single-table lldp). Collection walks and decodes only the selected
  families with strict fail-closed decoders; FDB bindings resolve bridge ports
  through dot1dBasePortIfIndex and ifName only when observed, never invented.
  Publication admits endpoint rows beside the topology batch under one
  commit-time authority recheck (mid-run revocation publishes nothing); the
  shared max_rows budget governs; no neighbor or graph rows are invented.
  Rows preserve multi-interface ambiguity exactly with source-row identifiers
  and full provenance. `GET /snmp/runs/{id}/endpoints` serves immutable
  evidence with a bounded freshness filter and the standing limitation that
  stale rows cannot establish live presence.
- Acceptance: PARTIAL PASS for acquisition. Observations are timestamped,
  interface-bound and ambiguity-preserving; the approved-join with aging that
  produces endpoint records ("stale entries cannot establish live presence") is
  the explicit continuation slice and is NOT claimed here.
- Data/API: `snmp_endpoint_observations` rows (table_source, source_row_id,
  if_index/if_name, network/phys addresses, observed_at, plan/run/config/profile
  provenance) and `GET /snmp/runs/{id}/endpoints` (contract
  `SnmpEndpointObservation`/`SnmpEndpointList`).
- Verification: PARTIAL PASS. gofmt/vet/build clean; all 34 migrations apply
  cleanly to a scratch database; five platform workflow tests pass (endpoint
  tests asserting 3 rows retained with zero topology rows published, duplicate
  MAC across two interfaces preserved as two rows, evidence provenance and
  freshness bounds); engine decode suite green; focused
  Topology/History/Discovery/SNMP/Ingest/Recovery/Physical regression passes;
  frontend tsc clean and 267/267 tests pass (endpoint evidence validators);
  OpenAPI regeneration check passes. No vendor estate, device or production
  operation.
- Qualification: UNQUALIFIED for estate, production or device operation.
  Blocker: NONE for this acquisition slice; the reconciliation join and
  queued families remain open.
- Evidence: [plan](docs/plans/SNMP-ARP-FDB-ACQUISITION.md),
  [ADR-043](docs/decisions/SNMP_ARP_FDB_ACQUISITION.md); migration
  `backend/db/migrations/034_snmp_endpoint_observations.sql`; tests in
  `backend/internal/snmp/endpoints_test.go`,
  `backend/internal/platform/snmp_workflow_test.go` and
  `frontend/tests/snmp-workflow.test.mjs`.
- Reconciliation join (NET-003 continuation, 17-19 November 2026): M1 pure
  deterministic join in `backend/internal/endpoint` (binding-identity
  candidates with ambiguity groups, verbatim evidence clocks, recent/stale
  presence bounded by the caller's freshness window, fail-closed validation;
  semantics in ADR-043) and the workflow slice: evidence rows carry the
  reporting agent whose table namespace binds the source index ((agent,
  source row) row identity; colliding source rows across agents both
  survive), and `GET /snmp/endpoint-candidates` serves the workspace
  reconciliation with `fresh_seconds` presence classification - aging stays
  visible, stale entries can never establish live presence, and absence of
  candidates never establishes absence of endpoints. Identity-candidate
  routing into inventory review is IMPLEMENTED (19 November 2026): candidates
  publish into the governed review channel beside discovery candidates
  (awaiting_review, one row per observing connector, verbatim evidence
  clocks, ambiguity groups preserved) and the explicit operator adoption
  contracts are untouched - the import gate itself enforces the aging rule
  (stale bindings carry `unobserved` and cannot import as positively
  observed; fresh candidates stay behind the inventory scope gate; operator
  dispositions survive republishing). Seven workflow tests green. The
  NET-003 register lines (Build/Acceptance/Data-API) are covered with these
  boundaries; the candidate UI is implemented (the
  reconciled-candidates section renders bindings with aging and preserved
  ambiguity under strict validators).
- Grouped endpoint view (19 November 2026): `GET /snmp/endpoint-groups`
  IMPLEMENTED (pure `endpoint.GroupBy`; conservative group presence; stale
  groups can never establish live presence; verbatim clocks; OpenAPI
  SnmpEndpointGroup[Binding/List]; endpoint 7/7, TestSNMP 8/8) and the
  grouped view UI IMPLEMENTED (SnmpGroupEvidence with per-binding presence
  and verbatim clocks under conservative-presence validators; frontend
  suite 269/269).
- NET-005 M1 (19 November 2026): versioned link claims IMPLEMENTED
  (schema 35 `link_claims`; ADR-044; cable/circuit claims with two
  interface endpoints, mandatory provenance, verbatim clocks; conflicts
  SURFACED not resolved - disagreeing active claims annotate each other
  and only explicit retraction resolves them; GET/POST /link-claims +
  retract; LinkClaim 3/3, dbschema 3/3).
- NET-005 M2/M2b/M3 (19 November 2026): M2 scoped link graph IMPLEMENTED
  (`GET /link-graph`: bounded depth 1-3 traversal over active claims and
  retained observed neighbor rows, origins never merged, deterministic
  edge ids, 200/500 caps). M2b versioned interface inventory IMPLEMENTED
  (schema 36 `interface_entities`: governed name per interface endpoint,
  rename under exact If-Match, immutable identity/provenance). M3 versioned
  VLAN membership entities IMPLEMENTED (schema 37 `vlan_entities`: one row
  governs "VLAN <vlan_id> (1-4094, governed name) carried on one interface
  endpoint", no cable/circuit kind reuse, conflicts = same vlan_id under a
  different governed name always represented, never resolved; rename/retract
  under exact If-Match) and the graph gains the native third origin `vlan`
  with `vlan_membership` edges to `vlan:<id>` nodes. Verification: gofmt/
  vet/build clean (dbschema Current=37); VlanEntity 3/3, LinkClaim 3/3,
  InterfaceEntity 3/3, LinkGraph 2/2; full `go test ./...` leaves only the
  three known environmental sentinel/fixture failures.
- osquery/Zeek roadmap addition (17 November 2026): ADR-045 adds TEL-023
  (osquery endpoint inventory/posture telemetry, MISSING - zero prior
  repository references) and TEL-024 (Zeek network session metadata, PARTIAL -
  pinned offline 9.0.1 pilot plus `zeek` source/profile projection and
  network source/finding routes exist; live enrollment, script-set
  governance, run-namespaced UIDs, incremental periodic observations and
  loss/lag accounting do not). Catalogue 309 -> 311 rows with prerequisites,
  regenerate JSON/CSV/Markdown, task-queue entries, ADR index and SEC503
  improvement cross-links. `scripts/generate-feature-register.py` now warns
  about gitignored `artifacts/` references instead of aborting; `--check`
  passes for 311 rows. Scope only - no collector, adapter or correlation
  implemented.
- TEL-023 M1 (17 November 2026): governed osquery evidence contract
  IMPLEMENTED (schema 38 `osquery_packs`/`osquery_hosts`/`osquery_runs`;
  nine `/osquery` routes; immutable pack revisions with declared columns and
  freshness windows and explicit supersession; exact host enrollments with
  terminal revocation; append-only runs bound to revision + definition hash;
  posture keeping value/missing/error/absent distinct with per-answer
  freshness, expiry and column drift; `never_reported` instead of an implied
  healthy host; internal/osquery 6/6, platform workflow 1/1, live migration
  chain 38, nine DDL fences verified against PostgreSQL 17.11, contract
  255 schemas/220 paths). Half of TEL-023 remains: agent/transport,
  scheduled execution, differential semantics and host-state projection.
- TEL-024 M1 (17 November 2026): Zeek sensor governance and run receipts
  IMPLEMENTED (schema 39 `zeek_sensors`/`zeek_runs`; eight `/zeek` routes;
  immutable reviewed script sets and declared visibility paths; immutable
  per-run receipts bound to deployment/engine/script hash and capture window;
  measured-or-unknown loss with exact integer per-mille and capture lag,
  `unknown_loss` never `complete`; coverage with measured/unknown counts,
  worst loss/lag, visible window and staleness; run-namespaced session keys
  that refuse a bare UID; internal/zeekintel 6/6, platform workflow 1/1, live
  migration chain 39 after fixing two real index defects, eleven DDL fences
  verified against PostgreSQL 17.11, contract 266 schemas/227 paths).
- TEL-023 M2 (17 November 2026): osquery differential/removal semantics and
  host-state projection IMPLEMENTED. A query may declare a `key` that must be
  one of its own columns; results carry `key`/`key_ready`. Two snapshots are
  compared only when both are comparable (state `value`, no drift, not
  truncated, declared key unique and present) - otherwise the pair is `unknown`
  with an explicit reason and zero adds or removals, so silence never becomes a
  removal. A differential reports added/removed/changed/unchanged between two
  clocks and states that a removal is when a key stopped appearing, not when it
  disappeared. `GET /osquery/hosts/{id}/state` projects one host for an exact
  revision and bounded freshness (60-86400 s), ordering history by the verbatim
  source `finished_at` and never by arrival; the newest observation wins even
  when it is an error, with no fallback to an older clean answer; per-query
  clocks/expiry/drift are preserved, absent queries stay listed, and a host
  that never reported has every declared question absent with no clock.
  internal/osquery 12/12, platform osquery workflow 2/2 over three runs,
  ten `/osquery` routes, contract 269 schemas/228 paths/261 operations.
  Remaining for TEL-023: agent + TLS/CA transport, scheduled execution and
  installed host evidence.
- TEL-023 M3 transport (17 November 2026): signed agent submissions
  IMPLEMENTED. Ed25519 signature over every acted-on field (host, key, pack
  id/revision/hash, sequence, nonce, both clocks, payload digest) with a
  length-prefixed encoding; contiguous sequence and installation-wide
  single-use nonce, so a gap is refused rather than skipped; hard expiry and
  future-clock refusal; schema 41 `osquery_agent_keys`/`osquery_agent_receipts`
  make replay protection a database guarantee, not per-process memory. One
  public key authorizes one host, a key never creates a host, retirement is
  terminal for in-flight submissions, rotation restarts the sequence, and a
  revoked host stops using a live key. Four `/osquery/agent` routes; all
  refusals share one error. Found and fixed a real defect: the endpoint checked
  only `sequence > last`, so 3 was accepted after 1 and the gap vanished.
  agentproof 6/6, platform agent workflow 1/1, live migration chain 41, eleven
  fence behaviours, contract 282 schemas/233 paths. Remaining for TEL-023: the
  agent binary, scheduled execution and installed evidence.
- TEL-024 M2 (17 November 2026): periodic incremental in-progress
  observations IMPLEMENTED. Schema 40 adds append-only `zeek_observations`
  (`live`/`final` epoch per sensor+run, ordered by the sensor's epoch and never
  a wall clock, immutable; fences refuse duplicate epochs, live-after-final, a
  second final and a final at or below an existing epoch). Three routes:
  `POST`/`GET /zeek/runs/{id}/observations` and `GET /zeek/runs/{id}/projection`;
  an epoch must match its receipt's sensor/run/window and the sensor must still
  be enrolled, so retirement is terminal for the stream. The fold counts a
  re-reported open session once via cumulative deltas (three reports summing to
  1150/12 honestly total 750/10), names continuity breaks per key without
  summing across them, reads omission as `unreported` rather than closure
  (counting unreported sessions and sightings separately), excludes truncated
  observations, withholds an observed window end while `in_progress` and
  reports an unobserved run as `unobserved` with a null session count. Found
  and fixed a real defect by probing PostgreSQL 17.11: a `STORED` generated
  column is NULL inside a `BEFORE INSERT` trigger, so a fence reading
  `NEW.epoch` allowed an out-of-order final epoch. zeekintel 11/11, platform
  Zeek workflow 2/2, live migration chain 40, eight fence behaviours, contract
  277 schemas/230 paths. Remaining for TEL-024: live capture, enrollment
  transport, cross-sensor correlation and installed evidence.
  Remaining: live capture/transport, periodic in-progress observations,
  cross-sensor correlation, installed evidence.
- Next action: dependency discovery and estate qualification, then the
  TEL-023 remaining halves (agent transport, scheduled execution,
  differential/removal semantics, host-state projection) and TEL-024 live
  sensor capture with periodic in-progress observations.

### DEV-BUILD-001 — development Go scratch filesystem — 17 November 2026

- Implementation: IMPLEMENTED. `scripts/dev.mjs` defaults `GOTMPDIR` to private
  `.cache/go-tmp` (0700), creates the directory before Go runs, and preserves an
  explicit override. Both `make dev` and `npm run dev` use the same launcher.
  [Development instructions](docs/DEVELOPMENT.md#local-development) document it.
- Verification: PASSED for syntax, actual API compilation and affected diff
  checks. Initial `df -hT` measured `/tmp` tmpfs at100%, only6.8MiB available;
  workspace had16GiB available and inode exhaustion was absent. The API build
  passed with `/tmp` still at100%/3.1MiB available and disk-backed scratch.
  Node 24 `--check scripts/dev.mjs` and scoped `git diff --check` exit0.
- Qualification: NOT_APPLICABLE — development tooling, no product release gate.
- Blocker: NONE for the fix. This session's `make dev` startup first hit sandbox
  loopback EPERM, then correctly refused occupied ports outside the sandbox.
  A concurrently started existing API/console was preserved; `/health/live`
  returned `{"status":"ok","version":"0.1.0"}` and console HTTP200. A separate
  complete launcher restart was not executed or claimed.
- Evidence: base revision `ff6ea1fe086ead89318972ac2b147727aa47d4ce` with unrelated
  working changes preserved; launcher SHA256
  `ed33fe70fa4723cb1082b0f888a28938c7cb92189a611db2eb17cd2b34dc16cd`.
  `/usr/local/go/bin/go build -buildvcs=false -o <root>/.cache/dev-enospc-check/noc-api
  ./cmd/noc-api` ran from `backend` with `GOCACHE=<root>/.cache/go-build`,
  `GOTMPDIR=<root>/.cache/go-tmp`, `GOTELEMETRY=off`; exit0, retained24MiB binary
  SHA256 `d6dee596b832791ef631fcdc5fcbd2899a81233e1ae654ce03d0fcf6a7fba80c`.
  No cleanup of shared `/tmp`, database/schema change or production operation.
- Next action: use ordinary `make dev` at the next intended development restart;
  existing local console remains available at `http://127.0.0.1:9258`.

### DEV-GIT-001 — damaged object recovery and branch reconciliation — 18 November 2026

- Implementation: IMPLEMENTED. Recovered40 empty loose objects (15 trees,
  23 blobs, two commits) from a separately verified GitHub mirror; quarantined
  the empty cached remote reference and repaired three NUL-padded reflog tails.
  Preserved valid objects, index, configuration and all three remote branches.
  Fast-forwarded clean `master` from `7cfc8e0d029cd22713dea1f65cd573156107db78`
  to `42713314f9a1a8f79d76a1c8849738b7fe4b8139` by five commits.
- Verification: PASSED for Git integrity/recovery only. Original `git fsck
  --full` exited3; isolated trial, applied repair and post-restart checks exit0.
  Three dangling blobs remain preserved. Both `origin/arena/92a3cb79-noc`
  (`80140a4`) and `origin/arena/fc5e9133-noc` (`2c89b49`) are ancestors of
  `master`; no branch deletion is needed. Working tree was clean before this
  session record. Application suites were not run for Git metadata recovery.
- Qualification: NOT_APPLICABLE — local repository maintenance.
- Blocker: NONE for recovery. The underlying cause of the empty files and
  damaged reflogs is undiagnosed; no storage or infrastructure repair is claimed.
- Evidence: private `/tmp/noc-git-recovery-20261118-_ilct6d3/` retains the
  SHA256-verified3361-file original Git metadata and1358-path working snapshot,
  original fsck output, mirror, trial checks, quarantined metadata, manifests and
  `applied-commands.jsonl`. The reviewed repair script SHA256 is
  `4f56250a233a9ad10203ddc3d04f6ae7b4ce5fca8711c7905a72724a2a881551`.
  Network and protected `.git` writes used approved escalation. No production
  deployment, database migration or remote branch mutation was performed.
- Next action: resume normal Git operations on `master`; retain the recovery
  backup until satisfied with the checkout. Investigate storage/write interruption
  if corruption recurs. This record is the only new local tracked modification.

19 November 2026 local update follow-up: Implementation `IMPLEMENTED`;
Verification `PASSED` for `git pull --ff-only --no-rebase --autostash origin
master` (exit0), exact restoration of the prior local recovery record,
`HEAD...origin/master` counts0/0, `git fsck --full` and diff whitespace checks.
Advanced18 commits from4271331 to `d2dd9d800c11782673f6def0d5592c1791281c33`.
Qualification `NOT_APPLICABLE`; blocker `NONE`. Backup and verification:
`/tmp/noc-local-update-20261119-51jkj4wu/`. Application suites were not run;
new migration files were fetched without execution or service restart.
Next action: resume development on synchronized `master`; `task.md` remains
the only uncommitted change, including this follow-up record.

### DEV-GIT-002 — OpenCode artifact history purge — 19 November 2026

- Implementation: `IMPLEMENTED` for local history and all nine writable GitHub
  branches. Removed `.opencode/` throughout history and published the standalone
  ignore-rule commit `45326918b18b82c93dc2ef6bb68aaac0cce8f13d`. Local `master`
  matches GitHub and includes the latest original remote snapshot `47104f9`.
  The screenshot remains an ignored local file; earlier uncommitted recovery
  records are preserved exactly. Original histories/backups are private and ignored.
- Verification: `PASSED` for all84 rewritten original commits: every other file
  entry/blob, mapped parent relationship, author and committer preserved; artifact
  path/blob absent from cleaned history/object database; explicit atomic push
  with nine exact old-ID leases succeeded; all nine final remote/local refs match;
  `git fsck --full`, ignore behavior, local preservation and whitespace checks pass.
  `PARTIAL` for complete GitHub removal: subsequent `git ls-remote` confirms all15
  GitHub-owned `refs/pull/1/head` through `refs/pull/15/head` still point to original
  snapshots containing the screenshot. Application suites were not run for this
  Git maintenance task; fetched migrations were not executed and services were
  not restarted. Historical revision evidence was retained with a commit map.
- Qualification: `NOT_APPLICABLE` — repository maintenance.
- Blocker: GitHub-owned pull-request refs/cached views cannot be rewritten through
  Git. Account-owner/GitHub Support action is required for complete server removal.
- Evidence: [plan](docs/plans/GIT-OPENCODE-PURGE.md); private ignored
  `.local/git-opencode-purge-20261119-pc9pds7l/` retains original Git metadata,
  remote mirror, local snapshots/screenshot, retired live Git directory,
  `cleaned.git/filter-repo/commit-map`, `history-verification.json`,
  `publication-commands.jsonl`, `publication-verification.json` and
  `github-pull-ref-limitations.json`. Pinned git-filter-repo v2.47.0 script SHA256
  `67447413e273fc76809289111748870b6f6072f08b17efe94863a92d810b7d94`.
  Local/GitHub rewriting was explicitly user-authorized; protected Git/network
  mutations used approved escalation. No unrestricted mirror push or branch
  deletion occurred; other repository content was preserved.
- Next action: account owner submits the prepared private GitHub Support request
  for retained PR refs/caches, if eligible; other clones resynchronize to rewritten
  branches before pushing. Review the uncommitted task/plan documentation and keep
  recovery backups private. No unrelated artifact cleanup or roadmap is started.

20 November 2026 repository sync: Implementation `IMPLEMENTED`; Verification
`PASSED` for fast-forward/autostash pull (exit0), HEAD/upstream counts0/0,
exact preservation of previous local task entries and the untracked purge plan,
Git integrity/whitespace checks and continued absence of `.opencode/` history.
Advanced7 commits from4532691 to `7dd4aa6134e89010a5fa1f34e71aa8a1a4f76cd6`.
Qualification `NOT_APPLICABLE`; sync blocker `NONE`. Backup/check evidence:
`.local/git-pull-20261120-rngnds62/`. Application suites were not executed;
no migrations or service restarts. Next: resume work on synchronized `master`;
existing purge-support follow-up remains separate and uncommitted notes remain.

20 November 2026 subsequent repository pull: Implementation `IMPLEMENTED`;
Verification `PASSED` for `git pull --ff-only --no-rebase --autostash origin
master` (exit0), HEAD/upstream counts0/0, exact restoration of prior local task
notes and unchanged untracked purge-plan SHA256, `git fsck --full` (exit0;
dangling objects retained) and diff whitespace checks. Advanced12 commits from
`ad8466ffb92dcb137015394a30a14ef6a54d603b` to
`73adc0176e9850eb171c304eb193f2a74ce76612`. Qualification `NOT_APPLICABLE`;
blocker `NONE`. Backup and preservation evidence:
`/tmp/noc-git-pull-20261120-r_i7x7vu/`. Protected Git writes/network required
approved sandbox escalation. Application suites were not run; fetched migrations
037–040 were not executed and services were not restarted. Next action: resume
work on synchronized `master`; local documentation remains uncommitted.


### UI-COMMAND-008 / UI-COLOR-009 — Command Center V2 and Obsidian Intelligence — 20 November 2026

- Implementation: `IMPLEMENTED` for the supported command console and global color
  system. Existing React/Go architecture, queues, saved/shared views, response
  actions and SSE remain. ADR-046 adds bounded scoped estate/approved-check
  aggregates; missing metrics and >2,000-record estate scans stay unavailable.
  Incoming table/inspector extraction is preserved, with evidence/context pivots,
  readable occurrence clocks, real bulk controls and explicit unknown states.
- Verification: `PASSED` for Node 24 types/build, 288 component tests, 184 contrast
  checks, 21 font integrity checks, 80 frozen production-browser scenarios,
  Go 1.26.10 full backend (3,001 passes/90 external skips), vet/command builds,
  Python447 (311 passes/136 external skips) and conflict/whitespace checks.
  Source/fixture/standalone SQL/browser scopes do not certify installed operation.
- Qualification: `UNQUALIFIED` for installed/production estate and human acceptance.
- Blocker: `NONE` for supported implementation; measured service availability,
  aggregate service coverage, full blast radius, ingestion latency/jobs/drift and
  large-estate capacity lack qualified sources in this projection.
- Evidence: [report](docs/reports/COMMAND-CENTER-V2.md),
  [plan](docs/plans/COMMAND-CENTER-V2.md),
  [color plan](docs/plans/OBSIDIAN-COLOR-SYSTEM.md),
  [manifest](artifacts/command-center-v2/evidence/manifest.json).
  No dependency, runtime authentication change, deployment or migration execution.
- Next action: representative permitted installed operator acceptance; separately
  commissioned queue work continues under its own task record after merge handoff.

### DEV-REPO-010 — concurrent merge and validation repair — 20 November 2026

- Implementation: `IMPLEMENTED`; resolved App/design-system/styles conflict texts,
  retained incoming ResourceTable/InvestigationDetail/metric-style extraction and
  local command behavior. The shared workspace subsequently finalized the merge;
  current Git has no unmerged paths. Unrelated local work is preserved.
- Verification: `PASSED` for the merged suites above. Stale collector unit fixtures
  adapt only synthetic database declarations to schema42 while historical JSON
  remains unchanged. Signed transport OpenAPI now documents Ed25519/TLS1.3 and
  strict body schemas; session mutations still require CSRF. All prior failed
  attempts remain retained, including merge/source-reload interruptions.
- Qualification: `NOT_APPLICABLE` for Git/fixture/metadata repair.
- Blocker: `NONE`; no reset/clean/force push or qualification weakening.
- Evidence: [report](docs/reports/COMMAND-CENTER-V2.md), private conflict-stage
  backups `/tmp/noc-command-merge-backup/`, and retained verification logs.
- Next action: review the local metadata/report changes alongside preserved
  concurrent work; no production release is implied.

## Repository merge recovery — 20 November 2026

- Implementation: `IMPLEMENTED` — resolved the sole `task.md` conflict by retaining the local pull record and both incoming NOC-05/NOC-06 records. Local migration/startup fixes from `d34abec` and incoming changes from `251360b` are preserved.
- Verification: `PASSED` for conflict-marker and whitespace inspection; application tests `NOT_RUN` for this documentation conflict resolution.
- Qualification: `NOT_APPLICABLE`. Blocker: `NONE` for the resolved conflict.
- Evidence: original three index stages retained in `/tmp/noc-merge-resolution-bfk0jhox`; no reset, discard or replacement of either parent’s records.
- Next action: continue the user-authorized log anomaly completion after merge/fetch reconciliation.

## Repository pull — 20 November 2026

- Implementation: `IMPLEMENTED` — fast-forwarded `master` from `37d6358` to `8c4bdcb` using `git pull --ff-only --autostash`; existing local edits restored.
- Verification: `PASSED` — HEAD equals `origin/master`; all six locally edited/untracked script files match their pre-pull SHA-256 hashes, and the existing `task.md` additions are unchanged. Application tests `NOT_RUN` for this synchronization.
- Qualification: `NOT_APPLICABLE`. Blocker: `NONE`.
- Evidence: pull exit0 and successful autostash restoration; original files, hashes and local patch retained in `/tmp/noc-git-pull-71vaooxj`. Initial sandbox read-only refusal and overlapping `task.md` refusal resolved.
- Next action: resume existing local work; no migration or deployment executed.

## DET-013 — anomaly correctness and linked-dataset review — 20 November 2026

- Implementation: `IMPLEMENTED` for the requested review; remediation `NOT_STARTED`.
- Verification: `PASSED` for current-source inspection and eight synthetic defect/limit probes in a Go overlay. Full logintel package:121 top-level passes, zero failures, two explicit opt-in VictoriaLogs skips. Initial five sandbox socket failures retained; permitted retry exit0. Product fixes and new linked-dataset benchmark `NOT_RUN`.
- Qualification: `NOT_APPLICABLE` for the review; DET-013 product remains `UNQUALIFIED`. Existing BGL adverse accuracy measurements remain historical evidence.
- Blocker: `NONE` for safe corrective development; representative reviewed estate cohorts absent for estate accuracy.
- Evidence: [correctness/dataset report](docs/reports/LOG-ANOMALY-REVIEW.md), [source identities/results](artifacts/verification/log-anomaly-review-20261120/attempt002/summary.json), revision `5b58f574b742e295fbc28c386e1b1c1b0a1c047a`. Confirmed history/cooldown/occurrence/sequence/controls/budget gaps recorded under the existing DET-013 backlog. Loghub2.0/AIT pages, source samples and license/metadata inspected; neither external archive downloaded nor new benchmark executed. Application source and concurrent frontend work preserved; no migration/deployment/live configuration change.
- Next action: when implementation is authorized, repair incremental numeric/behavioral history, stable occurrences/cooldown and sequence bounds with current-authority/store/restart evidence, then independently evaluate parser annotations and chronological labeled sequence cohorts.


### UI-SYSTEM-012 — unified enterprise visual system — 20 November 2026

- Implementation: `IN_PROGRESS` — exact shared color/typography/spacing/radius
  tokens, dark default/light theme, 232/64px navigation, compact shell and controls,
  three local table densities, separate operational statuses, copyable technical
  fields, neutral chart palette and mobile/reduced-motion presentation.
- Verification: `PARTIAL` — 330 component assertions pass; baseline source/captures
  retained; dark/light route, responsive and full browser regressions are being
  reconciled against changed styling and existing fixture expectations.
- Qualification: `UNQUALIFIED` for installed/production data, workload and human
  accessibility acceptance; all current browser records are labeled fixtures.
- Blocker: `NONE`; no new backend/API/schema/dependency or production operation.
- Evidence: [phase audit/specification](docs/reports/ENTERPRISE-UI-SYSTEM.md),
  [route inventory](docs/reports/ENTERPRISE-UI-ROUTES.md),
  [plan](docs/plans/ENTERPRISE-UI-SYSTEM.md),
  [retained results/captures](artifacts/enterprise-ui-20261120/).
- Next action: finish the isolated production-build browser regressions, visual
  review and performance/source manifest, then record exact acceptance limits.

## SEN-REVIEW-20261120 — Sentinel gaps, duplicate instance and alert channels

- Implementation: `IMPLEMENTED` for the requested review and read-only diagnosis;
  corrective product work `NOT_STARTED` by this review.
- Verification: `PASSED` for current-source inspection, native starter-YAML
  rejection/private valid-example comparison,269 Go top-level tests/929 passing
  test events,40 named Sentinel frontend cases, scoped vet and native CLI build.
  Native/API retries have34 explicit installed/kernel/store/host skips. Initial
  sandbox TLS-listener failures retained; permitted retries exit0. Initial Node
  result reports seven file wrappers; explicit isolation follow-up reports40
  named cases. No race, new installed/browser/provider or full-suite acceptance.
- Qualification: `NOT_APPLICABLE` for review; full Sentinel remains `UNQUALIFIED`.
- Blocker: `NONE` for assessment. Channel implementation needs the selected mail/
  Microsoft365 authentication and Telegram/SMS gateway/destination contracts;
  sustained/estate qualification needs representative disposable environments.
- Evidence: [current-source review](docs/reports/SENTINEL-REVIEW-20261120.md),
  [195 source identities](artifacts/verification/sentinel-review-20261120/source-identities.json),
  [commands/results/limits](artifacts/verification/sentinel-review-20261120/summary.json),
  revision `5b58f574b742e295fbc28c386e1b1c1b0a1c047a` plus preserved concurrent work.
  Host `ps` found PID3370926 already using the requested configuration; locks and
  existing daemon/import were preserved. Dashboard has revoke, no archive/delete;
  paging has HTTPS primary/fallback gateway routes, no direct requested adapters.
  Current80-record worker exists; SEN-INDEX-037/standalone005 completion remains
  independently pending. Review/backlog/history navigation updated only.
- Next action: bounded invalid starter/exact-revision and duplicate-instance
  guidance fixes, then scoped audited agent-removal and existing PAG-010/011/013
  channel onboarding design when implementation is authorized. Preserve retention,
  receipts, credentials and current authority; do not silently start the roadmap.

## DET-013 — live anomaly activation check — 20 November 2026

- Implementation: `IMPLEMENTED` for the requested assessment; no product or live
  detector changes. Both local workspaces have six disabled detectors, no
  baselines and no anomalies despite available VictoriaLogs and 311,586 retained
  shared-journal events. Live anomaly detection is inactive by configuration.
- Verification: `PASSED` for authenticated local state reads, 48 focused Go
  top-level passes/71 passing test events, one separately executed disposable
  PostgreSQL/VictoriaLogs/HTTPS lifecycle pass, one frontend control test and
  three isolated Chromium fixture workflows. The initial two opt-in skips are
  explicit; the anomaly lifecycle was rerun with zero skips. Go 1.26.10 and
  Node26.13.0 used; README Node 24, full-suite/race/production/accuracy checks not run.
- Qualification: `NOT_APPLICABLE` for assessment; anomaly operational accuracy
  and capacity remain `UNQUALIFIED`.
- Blocker: `NONE` for assessment; live operation needs reviewed detector
  enablement and subsequent applicable baseline learning.
- Evidence: [activation check](docs/reports/LOG-ANOMALY-REVIEW.md#live-activation-check--20-november-2026),
  [live/source/test manifest](artifacts/verification/log-anomaly-healthcheck-20261120/summary.json),
  revision `6e2306464eda7dc20673e228a772ca7a98b93fb4` plus preserved concurrent work.
  Current v2 history/cooldown/sequence source supersedes the older review's source
  snapshot; this check does not claim a complete correctness re-audit. No shared
  service restart, deployment, schema, credentials or log injection changes.
- Next action: when commissioned, review and enable the selected detector through
  the existing console, observe baseline progress and verify an authorized signal;
  retain representative accuracy and sustained/multi-replica qualification gates.

## Log Intelligence — local catalogue draft installation — 20 November 2026

- Implementation: `IMPLEMENTED` — all 33 reference catalogue rules are configured
  in the existing local-development Core network workspace. Created 32 missing
  drafts and preserved the existing `LIN-AUTH-001` testing rule/version2 exactly.
  Workspace-wide site scope follows the existing rule; Research network remains
  unchanged. No product-code change or rule enablement.
- Verification: `PASSED` — normal authenticated configuration API validated and
  persisted all 32 drafts; each ID was read back and its authored definition,
  scope and draft state compared. Final paginated read has33 unique catalogue
  IDs/no missing or duplicate entries. Existing rule, Research rules and six
  anomaly-detector configurations match their snapshots; API health `ok`.
  No new unit/browser suite or historical/live detection test was run.
- Qualification: `UNQUALIFIED` for operational coverage, accuracy and production.
- Blocker: `NONE` for adding drafts; per-rule source capabilities, threshold/site
  review, historical testing and independent activation approval remain required.
- Evidence: [installation record](docs/log-intelligence/DETECTION-RULES.md#local-catalogue-installation--20-november-2026),
  [configuration/source/readback manifest](artifacts/verification/log-rule-catalogue-add-20261120/attempt001/summary.json),
  revision `6e2306464eda7dc20673e228a772ca7a98b93fb4` plus preserved concurrent
  changes. Pre-operation snapshots, stable request keys, create/readback pairs
  and after-state retained privately; no production deployment, schema migration,
  credentials, services or originals changed.
- Next action: review actual telemetry and historical results for each eligible
  rule, then obtain the existing independent activation approval.

## Log Intelligence — Enable/Disable and MITRE ATT&CK references — 20 November 2026

- Implementation: `IMPLEMENTED` — explicit rule Enable/Disable controls,
  actionable historical-test/exact-hash/independent-review prerequisites and
  tested disabled-rule re-enablement. Added offline Enterprise ATT&CK20.1
  reference metadata for all33 catalogue IDs:19 conditionally mapped/14 unmapped,
  using14 active techniques. New worker findings freeze mapping provenance;
  authored rule definitions, hashes, approvals and old findings stay intact.
- Verification: `PASSED` for17 focused Go top-level tests/87 passing test events,
  repeated with race detection;16 frontend component cases;25 API-contract
  checks; typecheck/production build/scoped vet/API compilation. All five new
  production-browser workflows pass. Actual authenticated local UI/API reads
  verify33 rules, separate buttons and19/14 mapping dispositions; rule records
  remain32 draft/one testing. Overall broader Chromium verification `PARTIAL`:
  27 passed/two explorer failures, both reproduced using the retained original
  component in a Vite overlay over current unrelated frontend sources. This is
  not a pristine-checkout baseline or operational mapping accuracy acceptance.
- Qualification: `UNQUALIFIED` for operational coverage/accuracy/fleet/production.
- Blocker: `NONE` for feature implementation; UI-014/DASH-UI-001 retains13px/14px
  typography and auto-refresh-wrapper assertion follow-up. Node26.13.0 used;
  README Node 24 not rerun. No new actual-store finding write qualification.
- Evidence: [operating/verification record](docs/log-intelligence/DETECTION-RULES.md#enabledisable-controls-and-attck-references--20-november-2026),
  [plan](docs/plans/LOG-RULE-CONTROLS-ATTACK.md), [ADR-049](docs/ARCHITECTURE_DECISIONS.md#adr-049--read-only-log-catalogue-attck-annotations),
  [source/results/primary extract/captures](artifacts/verification/log-rule-controls-attack-20261120/summary.json).
  Pin `f59b03ecf828579d5f9e93683ce25b7e2e5fd9d7`; initial local browser-helper
  import-path failure retained and corrected. No migration, new dependency,
  live rule activation, test-log injection, credential change, production
  deployment or shared-service restart executed by this task. Concurrent local
  operation/source work is preserved; running API exposes the new annotations.
- Next action: reconcile the two retained explorer assertions in their existing
  acceptance work, then independently review/test/activate eligible rules and
  qualify real source coverage and mapping accuracy in a commissioned environment.

## Log Intelligence — active Svelte rule-controls continuation — 21 November 2026

- Implementation: `IMPLEMENTED` for the original rule-control/ATT&CK feature on
  the actual served Svelte `detection_rules` route. Preserved the concurrent
  ADR-050 migration and archived console. Existing paginated API reads, canonical
  mapped/unmapped references, explicit Enable/Disable, bounded historical tests,
  exact revisions, CSRF/review reasons and independent activation remain intact.
  Scope changes abort/discard pending responses; mutation failures re-read state
  without automatic retries or false success; viewers have no mutation controls.
- Verification: `PASSED` —10 frontend checks, TypeScript helper check, production
  build, new component compilation with zero accessibility warnings,8 new rule
  browser workflows and all9 current production-build Chromium cases. Actual
  authenticated local read-only UI/API checks show33 rules/33 pairs of state
  controls,19 mapped/14 unmapped cards and unchanged32 draft/one testing records.
  Product input hashes and retained archive match during verification.
- Qualification: `UNQUALIFIED` for operational detection accuracy, complete
  frontend migration, fleet and production; browser writes are labeled fixtures.
- Blocker: `NONE` for this bounded continuation. The two archived React explorer
  failures are historical, not rerun/passed; full explorer parity remains in the
  migration scope. Node26.13.0 used; README Node 24, new Go/actual-store finding
  write acceptance and full repository checks were not run for frontend-only work.
- Evidence: [operating record](docs/log-intelligence/DETECTION-RULES.md#active-console-continuation--21-november-2026),
  [plan continuation](docs/plans/LOG-RULE-CONTROLS-ATTACK.md#21-november-continuation-preserve-the-active-console-migration),
  [source/results/capture](artifacts/verification/log-rule-svelte-continuation-20261121/summary.json).
  Two retained intermediate shell-fixture failures were corrected by precise
  navigation selection and a missing successful-empty API mock; unknown fixture
  reads abort. No operating rule changes, log injection, migration, dependency,
  credentials, service restart or production operation executed by this task.
- Next action: source-qualified historical review and independent activation of
  eligible rules; full explorer parity and replacement acceptance stay within
  the separately authorized migration work.

## NET-ANIE-001 — Network Intelligence Engine — 2 December 2026

- Scope: the complete user-supplied eight-phase ANIE specification and technology
  recommendations. Existing assets/interfaces/VLANs/discovery/SNMP/topology and
  Telegraf remain authoritative; no duplicate service/store/graph API. Single
  engineer, no delegation. Production and live-device operations not performed.
- Implementation: `IN_PROGRESS` overall. Phase 1 repository audit `IMPLEMENTED`;
  phases 2–8 remain open, including all device/interface/physical/logical/routing/
  telemetry/change/dependency/scheduling/worker and active Svelte requirements.
- Verification: `PARTIAL` overall. Audit baseline: 44 network-package plus30
  platform test/subtest pass events,20 installed SQL/recovery skips,0 Go failures.
  Initial Svelte check FAILED on pre-existing dashboard history shadowing;
  concurrent correction independently rechecked PASSED/0 errors/0 warnings. No
  race/full-suite/browser/non-owner SQL/vendor/capacity or production acceptance.
- Qualification: `UNQUALIFIED` for ANIE; audit documentation `NOT_APPLICABLE`.
- Blocker: `NONE` for safe implementation. Actual estate/device/production
  qualification will require its specific approved environment and targets.
- Evidence: [repository audit](docs/reports/NETWORK_ENGINE_AUDIT.md),
  [full phased plan and acceptance](docs/plans/NETWORK-INTELLIGENCE-ENGINE.md),
  [source hashes, commands, named skips and retained failure/follow-up](docs/reports/evidence/anie-audit-20261202.json).
  Concurrent HEAD2b4dc3f→dfc83e8 retained identical audited inputs; unrelated
  source/records preserved. No product code/schema/API/dependency change in Phase1.
- Next executable action: Phase2 controlled SNMP regressions and fixes for the
  whole-run deadline, current authority before outbound requests and exact
  target→observer attribution. Then continue the complete foundation/remaining
  phases; this first correction does not complete or narrow the full objective.

## LOG-SEARCH-001 — analytics window parameter rejection — 2 December 2026

- Implementation: `IMPLEMENTED` — the active Log Intelligence dashboard sends
  `window=24h` to volume/source analytics. Analytics now accepts bounded
  relative windows (`15m`, `1h`, `6h`, `24h`, `7d`, `31d`) through an
  endpoint-specific parser while retaining shared unknown/repeated parameter
  validation. Search/export/pattern endpoints keep their documented contract.
- Verification: `PASSED` — focused platform regression confirms relative and
  explicit-end `24h` requests become the expected backend ranges; duplicate,
  unsupported, mixed and unknown fields return400; event search rejects the
  analytics-only field. The current workspace has an unrelated concurrent
  Sentinel test compile error, so the final focused run used a temporary Go
  test overlay with that one test file at HEAD; no workspace file was changed.
  The broader `TestLog` scope passed before that concurrent edit landed.
- Qualification: `UNQUALIFIED` for installed stores and production.
- Blocker: `NONE`; next action is normal release verification for the active
  console/backend pair.
- Evidence: `backend/internal/platform/logs_analytics.go`,
  `backend/internal/platform/logs_analytics_test.go`,
  `docs/log-intelligence/SEARCH.md`, `api/openapi.json`; Go1.26.10 focused test
  passed. No migration, service operation or production change.

### NET-ANIE-001 Phase2 increment — bounded SNMP execution — 2 December 2026

- Implementation: `IMPLEMENTED` for whole-collection deadline propagation,
  cancellation-interrupted UDP reads, current authority before every datagram
  (including v3 discovery/retries), and rejecting unbound multi-target LLDP
  acquisition. Historical plans stay readable; endpoint-only multi-agent
  behavior remains. Full Phase2 and ANIE stay `IN_PROGRESS`.
- Verification: scoped `PASSED` with declared installed skips. Before correction,
  all3 new regressions FAILED:1s budget took1.804336477s/eight datagrams; revocation
  after first datagram still allowed eight; multi-target LLDP proposals/historical
  new runs were accepted. Final race scope:51 network-package+36 platform pass
  events,20 named installed SQL/recovery skips,0 failures. Scoped vet and backend
  build pass. Checked source identities unchanged. Earlier frontend baseline
  failure and concurrent-source follow-up remain separately retained.
- Qualification: `UNQUALIFIED`; controlled loopback/scripted v2/v3 agents and
  memory-backed API authority do not qualify non-owner SQL, real vendors,
  sustained polling, worker/scheduler recovery, estate or production.
- Blocker: `NONE` for continued implementation. No migration/dependency/new
  endpoint/service/device write/credential change/production operation.
- Evidence: [ADR-059](docs/decisions/NETWORK_DISCOVERY_EXECUTION_FENCES.md),
  [executed correction and compatibility](docs/reports/NETWORK_DISCOVERY_EXECUTION_FENCES.md),
  [commands, failures, source hashes and named skips](docs/reports/evidence/anie-execution-20261202.json).
  Existing OpenAPI helper regenerated only3 SnmpConfig description locations;
  current discovery guide now accurately identifies Svelte/API-only controls.
- Next executable action: inspect pinned SNMP library/license/security and v3
  engine-discovery validation; choose the single read-only transport extension
  and credential workspace/site/target plus stable asset/interface bindings.
  Continue durable jobs/schedules, system/interface acquisition and every later
  phase of the complete plan. The one-observer guard is temporary protection,
  not completion of multi-device identity or the foundation.

### NET-ANIE-001 Phase2 increment — bounded gosnmp runtime — 2 December 2026

- Implementation: `IMPLEMENTED` for ADR-060's single private gosnmp1.47.0
  runtime behind existing read-only Get/Walk, exact wire/identity/security/
  context/Get-OID/monotonic-walk/datagram bounds, owner/operation cancellation,
  exact Counter64, secret-free serialization/errors and owned-key cleanup.
  Existing authority/run budgets remain. Full Phase2/ANIE `IN_PROGRESS`.
- Verification: `PASSED` for declared final snapshots. Pre-change protocol
  controls19 fail/3 pass events; first adapter14 fail/41 pass retained and
  corrected (destructive decode on outgoing ciphertext and invalid lexical
  fixture OID order/discovery report). Final89 network-package+36 workflow
  race pass events/20 installed skips; full vet/build/module verification and
  license packaging pass. Initial full backend suite3209 pass/133 skip/2 fail
  events exposed a pre-existing raw-TLS fixture counting staged receipts before
  journal publication. Strengthened accepted-state barrier keeps300ms/two exact
  originals/all denials:6 focused race passes and final3211 pass/133 skip/0 fail
  full backend events. Only that test changed between full-suite snapshots;
  checked source inputs stayed stable during each final stage.
- Qualification: `UNQUALIFIED` for installed SQL/per-datagram capacity, actual
  vendor/estate and production; controlled independent loopback codec/crypto
  fixtures and memory workflow authority only. Skips are not installed passes.
- Blocker: `NONE` for continued development. No migration/new endpoint/store,
  service/device/credential operation, container build or production deployment.
- Evidence: [ADR-060](docs/decisions/ANIE_SNMP_TRANSPORT.md),
  [implementation/results/limits](docs/reports/ANIE_SNMP_TRANSPORT.md),
  [source/commands/failures/skips/module and notice pins](docs/reports/evidence/anie-snmp-transport-20261202.json),
  [current configuration](docs/operations/SNMP_CONFIGURATION.md). Actual pinned
  license matches module; bin notice copy verified and Dockerfile packages it.
  No frontend suite repeated for this backend-only increment. Concurrent
  aether-agent/frontend/source records preserved.
- Next executable action: implement scoped credential workspace/site/target
  grants, bounded private-file/duplicate-safe JSON loading, access audit and
  revision/rotation; define stable asset/interface bindings, then durable
  jobs/schedules/retention/large scopes and system/interface acquisition.
  Transport pinning is per acquisition, not persistent device identity.

### NET-ANIE-001 Phase2 increment — scoped credential grants and provisioning — 2 December 2026

- Implementation: `IMPLEMENTED` for ADR-061's exact workspace/site/target startup
  grants; safe64KiB private no-follow Linux file/duplicate-safe JSON loading;
  current scoped metadata listing; immutable credential revision checks at
  proposal/approval/start/every datagram/publication; transactional access audit,
  replay without re-acquisition and restart/new-revision/fresh-approval rotation.
  Active Svelte metadata/empty states and late-read fencing updated. Legacy
  profiles load disabled; historical unpinned plans stay readable/revocable.
  Full Phase2/ANIE remain `IN_PROGRESS`.
- Verification: scoped `PASSED`. Direct current-worktree parser21 passes.
  Isolated basecfccf3a/nine-file overlay:90 scoped race passes/22 named skips,
  vet/build pass, full backend3265 pass/135 skips/0 failures. Separate actual
  PG17.12/schema47 restricted runtime/HTTPS/loopback race1 pass/0 skips verifies
  audit failure rollback/no datagrams, safe replay and restart pin/fresh approval,
  current SQL site/workspace denials. API26 tests, Svelte check/build,87 frontend
  regressions and3 corrected production-build browser cases pass. Initial
  concurrent compile blocks, new fixture compile/audit/private-temp errors and
  browser selector failures are retained. Source pins stable; race-to-final
  source drift is proven two documentation comments only. Skips are not passes.
- Qualification: `UNQUALIFIED` for actual vendors/estate, root-only foreign-owner
  chown, persistent rotation journal/rolling replicas, sustained capacity and
  production. Actual controlled SQL/HTTPS/scripted UDP only; other installed
  network/recovery skips remain open. Full ANIE verification remains `PARTIAL`.
- Blocker: `NONE` for development. No migration/schema-version/dependency/new
  store/endpoint, operating service/device/credential/firewall or production
  operation. Owned cluster/preview processes stopped; zero helper SQL databases/
  runtime roles remain. Concurrent source/catalogue/frontend work preserved.
- Evidence: [ADR-061](docs/decisions/ANIE_SNMP_CREDENTIAL_GRANTS.md),
  [implementation/results/limits](docs/reports/ANIE_SNMP_CREDENTIALS.md),
  [source/commands/adverse attempts/skips/overlay and cleanup](docs/reports/evidence/anie-snmp-credentials-20261202.json),
  [configuration/rotation](docs/operations/SNMP_CONFIGURATION.md) and
  [security](docs/operations/NETWORK_DISCOVERY_SECURITY.md).
- Next executable action: define stable asset/interface and durable job/schema/
  recovery contracts against existing assets, inventory review, interface entities
  and schema47; then durable execution/progress/cancel/retention/schedules/large
  scopes and system/interface acquisition, followed by all later ANIE phases.
  Revision reuse by a trusted administrator cannot be detected; old startup
  processes must all stop/drain during rotation. No full-engine completion claim.

### NET-ANIE-001 executable bootstrap correction and durable contracts — 2 December 2026

- Implementation: `IMPLEMENTED` for removing SNMP from the generic executable
  file-to-environment loader so the dedicated bounded/private provider actually
  owns startup. Four bootstrap/provider cases and FIFO coverage added; actual
  SQL/HTTPS restart now uses private files and the real bootstrap helper.
  Required engine/topology architecture documents and ADR-062 written as accepted
  design; durable migration/worker/API and stable FK/alias extensions remain
  `NOT_STARTED`. Full Phase2/ANIE remain `IN_PROGRESS`.
- Verification: scoped `PASSED`. Before correction, four bootstrap cases/five
  fail events reproduce copying/second-source/generic8KiB/missing-file handling.
  Direct no-overlay70 SNMP race passes/2 named prerequisite skips; actual private-
  file PG17.12/schema47/HTTPS/scripted UDP race1 pass/0 skips; platform/entrypoint
  vet and all command builds pass. Direct full backend3274 passes/135 skips/0
  failures. All owned inputs stable; five unrelated metric/report sources drifted,
  so full-suite evidence is its compile/run snapshot, not every subsequent edit.
  Earlier provider-only startup scope and first trailing-padding attempt retained.
- Qualification: `UNQUALIFIED` for operating spawned binaries, root-only ownership,
  real vendor/IdP/estate/rolling rotation/production; actual controlled component
  SQL/TLS/UDP only. Other installed/recovery prerequisites remain skipped. Full
  ANIE verification stays `PARTIAL`; documents do not qualify durable execution.
- Blocker: `NONE` for continued development. Owned cluster stopped/no postmaster
  PID/zero helper databases and roles. No schema/migration/dependency/new store/
  endpoint or production/operating service/device/credential/firewall change.
- Evidence: [startup implementation and limits](docs/reports/ANIE_SNMP_BOOTSTRAP.md),
  [commands/source/drift/cleanup](docs/reports/evidence/anie-snmp-bootstrap-20261202.json),
  [engine ownership](docs/architecture/NETWORK_INTELLIGENCE_ENGINE.md),
  [identity model](docs/architecture/NETWORK_TOPOLOGY_MODEL.md) and
  [ADR-062](docs/decisions/ANIE_DURABLE_DISCOVERY.md). Concurrent work preserved;
  no frontend stage repeated for the backend-only bootstrap correction.
- Next executable action: implement ADR-062 against existing run tables with
  explicit queue/cancel/interrupted states, owner/generation/workspace pins,
  migration/readiness/recovery compatibility, shared worker runtime and actual
  crash/reclaim/cancel/ambiguity/shutdown/API verification. Then complete the full
  discovery foundation and every later ANIE phase; no objective narrowing.
