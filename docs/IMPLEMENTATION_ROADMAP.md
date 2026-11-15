# Implementation roadmap

15 November [physical backup/WAL qualification](reports/ROADMAP-PITR-RECOVERY.md)
passes the controlled PostgreSQL17.11/schema030 target drill: four complete
time/name targets, three unavailable-target negatives, timeline2 restart/RLS
and SQL quarantine. Actual encrypted base/WAL and recovered key-copy evidence,
race/compile/vet/source/artifact/cleanup checks pass. No product recovery
authority changes. Full DEP-012/G4/production remains UNQUALIFIED. Next:
physical artifact/isolation/current-authority/review ADR and integration
qualification, then HA/fencing/disconnected lifecycle and remaining gates.
Earlier physical-drill next steps below retain their historical ordering.

15 November [coordinated recovery qualification](reports/ROADMAP-MULTISTORE-RECOVERY.md)
now restores actual SQL/VM/VL/encrypted originals/evidence and recovered key
copies in a bounded two-workspace/site lab. Current authorization/holds and
quarantine verify with exact data comparisons; no product migration or recovery
authority changed. Full platform/native/independent custody/HA/PITR/offline
release/G0–G6 stays open. Next: physical PostgreSQL17 base-backup/WAL recovery,
then remaining release and deterministic capability requirements.

15 November dashboard/code reconciliation: [DASH-UI-001 crosswalk](reports/DASHBOARD-UI-UX-AUDIT.md#roadmap-and-code-recheck--15-november-2026) records fixed views supporting B-09/B-25, eight primary modes, existing UI-007 shared-view lifecycle and partial UI-010 wallboard. UI-008/UI-009 custom definitions/widgets, INT-009–INT-013 service measurements and REP-019/REP-020 utilization/trends remain incomplete. This note supersedes older statements of absent shared-view code only; B-25/AC-34 and installed/release qualification remain open.

Current product policy: [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) retires all optional AI scope. F-030/B-39/AUT-011/AUT-012 retain historical IDs and are excluded from implementation. Approved automation stays deterministic. Reconcile older audit/schema/count snapshots through [PROJECT-STATUS.md](PROJECT-STATUS.md) and current source before choosing work within the user-authorized task.

14 November historical source audit: the [decision snapshot](PROJECT_GAP_AUDIT.md) recorded 309 catalogue rows (59 implemented foundations, 73 partial, 177 missing) and a schema-020 Go/schema-021 SQL recovery conflict. Subsequent [recovery compatibility work](RECOVERY_SCHEMA_COMPATIBILITY.md) supersedes that implementation blocker; current Go/SQL admission requires the complete schema030 migration set. The 15 November catalogue recheck counts 59 implemented, 78 partial and 172 missing; complete multi-store recovery and full-scope qualification remain open. The original audit ran no test suite or live qualification.

14 November telemetry workload increment: the offline `nocctl telemetry-workload` command now computes exact declared live/retry costs, retained series, synchronized first bursts, conservative outage WAL growth, shared-filesystem headroom and conditional recovery after ongoing arrivals. [Model and acceptance](TELEMETRY_WORKLOAD_MODEL.md), [verification](../artifacts/verification/telemetry-workload-021.json). Go race/admission interoperability and actual CLI denial/export/exit checks pass. This is a planning model, not measured capacity or quota enforcement; TEL-005/TEL-020 remain partial, DEP-019 remains missing, and G1/G4/release approval remain open. No dependency, migration or architecture change is introduced.

14 November managed storage guard increment: an explicit disk-policy enrollment now adds periodic headroom/unverified stop intents, durable restart blocking, guarded supervisor-death containment and current-event inspected resume. Original WAL and existing repair/release authority stay intact. [Runbook](COLLECTOR_STORAGE_GUARD.md), [verification](../artifacts/verification/collector-storage-guard-021.json). Current process/repair/CLI regressions and installed Telegraf with synthetic file input/failing sink pass. Periodic inspection is not an atomic quota; actual disk reserve/loss, service-user/systemd, device/HTTP/store/outage/drain, G1/G4 and release approval remain open. No dependency, migration or architecture change is introduced.

14 November monitoring-loop evidence increment: the existing controlled-component runner now rejects empty or disconnected stages, binds current run/source/executable identities, validates original accepted ingress and independently checks replay admission debits. Source/race, Python adversarial/process and standalone PostgreSQL profile checks pass; the live scenario remains unexecuted. [Acceptance contract](MONITORING_LOOP_ACCEPTANCE.md), [verification](../artifacts/verification/monitoring-loop-evidence-021.json). GOV-001/G1, real pgx/RLS/device/recipient/recovery and release approval remain open. No dependency, migration or architecture change is introduced.

13 November telemetry admission increment: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](TELEMETRY_ADMISSION.md), [verification](../artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

13 November historical numeric-policy increment: exact operator-supplied history now replays the shared live numeric and evidence-gap state machines with explicit receipt clocks, unobserved initial state and disclosed ideal scheduling. The scoped no-write endpoint and editor show rejected frames, exact clocks, complete totals and bounded chart/event projections; current authority is rechecked before export. [Runbook](NUMERIC_POLICY_BACKTEST.md), [verification](../artifacts/verification/numeric-backtest-021.json). Native browser, installed collector/store/identity/database, real units and G1/enterprise qualification remain open. No database migration is introduced by this increment.

Status: proposed v0.2 · 3 November 2026

13 November collector-backout console increment: the contextual repair workflow now supports exact original/current plan upload, independent restoration approval, inspected operator completion reports and independent expired-claim review. Old repair reset/release controls remain blocked after backout. Scope/provenance checks, exact plan disclosures, Go claim-hash compatibility and stale draft/submission fences are implemented. [Runbook](COLLECTOR_BACKOUT.md), [verification](../artifacts/verification/collector-backout-console-020.json). Native browser execution is blocked by sandbox EPERM; installed/live authority, postbackout restart, expired approval/source renewal, custody/holds and B-41 qualification remain open.

13 November numeric-policy editor increment: guided exact-series rule authoring now provides explicit inclusive thresholds, hysteresis, sampled delays, freshness, separate gap alarms and current-source structural validation. Canonical draft bytes/hashes, current membership/asset/version scope and independent approval remain separate; duplicate/case-aliased rule JSON is rejected. [Runbook](METRIC_CONDITIONS.md), [verification](../artifacts/verification/numeric-policy-editor-020.json). Sample preview/backtest, native browser execution (sandbox EPERM), real plugin/unit/identity commissioning and G1/B-41 qualification remain open.

The [execution roadmap](EXECUTION_ROADMAP.md) supplies the current gate/dependency ordering for this backlog; [the pilot matrix](PILOT_SUPPORT_MATRIX.md) defines exact support claims. Milestone numbering does not postpone a capability required by the chosen pilot.

The [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md) supplies stable capability IDs, implementation/qualification distinctions, relative complexity, feature prerequisites and complete JSON/CSV planning records. Existing B-tasks, F-requirements and AC-gates remain authoritative; register references do not mean their acceptance has passed.

## Delivery assumptions

The original staffing assumption was two backend/integration engineers, one frontend engineer and shared platform/security, test and NOC expertise. Actual staffing, implementation scope, hardware and independent testing access remain unconfirmed. Use exit criteria for delivery control and estimate dates only after those inputs are established; no pilot or production duration is committed.

Keep a complete working local workflow at every milestone. The foundation now has application code, local development commands and initial deployment/CLI tooling. Track current evidence in [BUILD_STATUS.md](BUILD_STATUS.md); planned milestones remain subject to their exit tests.

## Current delivery checkpoint

Collection direction is now **Telegraf first** for hosts, VMware, SNMP firewalls/devices and probes. B-40 implements centrally generated fixed templates, independent enrollment/config approval, authenticated JSON sample ingress into local VictoriaMetrics, scoped time-series queries and separate heartbeat/sample gap alarms. B-41 now includes [reviewed native disk buffering](COLLECTOR_BUFFERING.md): synchronized WAL, private collector/revision directories, inherited approved mode for older clients and installed Telegraf 1.40.3 crash/restart checks. Upstream WAL remains experimental. OpenTelemetry is deferred until application traces are needed. See [Telegraf collection](TELEGRAF_COLLECTION.md). Actual plugin/device/store/browser, disk exhaustion/power-loss/backlog budgets, rejected-backlog repair, staged rollout and raw-sample retention/backup qualification remain exit work.

B-08/B-11 now include independently approved per-asset expected checks, durable periodic sample/reconciliation evidence, and reviewed fleet discovery/import. Complete scoped inventory snapshots publish atomically, preserve operator fields, record drift/absence and provide repair/abandonment controls. B-16 reports expected-check denominators and gaps. Atomic reviewed batches of up to 50 devices and approved scheduled gap alarms are now implemented. Detector recovery commits with fresh evidence; timers, maintenance/local routing, pause/resume and worker lag measurements are covered. Immutable qualified template families now provide independently approved shared/site revisions and explicit per-device bindings, with current source checks, expiry/retirement and retained provenance. Retained device-attributed receipt history now preserves admission/profile provenance with current/original-site checks and indexed chronological/exact-check paging. Retained per-device profile/detector timelines now include commit sequences, transition baselines, pending/firing/receipt-driven recovery, configuration retirement, resume continuity and initial maintenance routing. Retention, complete interval reconstruction, rollout campaigns and live qualification remain. See [monitoring timelines](MONITORING_TIMELINE.md). B-30 includes redacted local doctor/support export; installer diagnostics and full archives remain. See [monitoring coverage](MONITORING_COVERAGE.md), [scheduled alarms](COVERAGE_ALARMS.md), [qualified templates](MONITORING_TEMPLATES.md), [retained check evidence](MONITORING_HISTORY.md), [inventory reconciliation](INVENTORY_RECONCILIATION.md) and [local diagnostics](LOCAL_DIAGNOSTICS.md).

B-11/F-013/F-015 now include selected business-owner catalogue approval, technical ownership/support-hours/timezone, immutable complete impact/urgency matrix revisions, reviewed component relationships and recorded incident priority assessments. Shared service knowledge remains scoped by workspace, while shared writes require whole-workspace authority. Source severity and service health are preserved; catalogue history, current owners/scopes, stale components and matrix retirement/expiry are covered. Qualified service signals, service-priority routing, inter-service dependencies/topology and live qualification remain. See [owned service context](SERVICE_CONTEXT.md).

B-12 now includes approved absolute primary/secondary shifts, route intervals, original acknowledgement deadlines, authenticated callback deduplication and independent fallback intents. Weekly calendars and [atomic replacements](ONCALL_REPLACEMENTS.md) now have implementation evidence; live handoff, reviewed final-stage resend qualification and real paging qualification remain. B-17 includes a separate-host SQLite watchdog and systemd template; live failure-domain, backup/PITR and SLI work remain. B-24 includes immutable classification revisions, bounded current-record preview/diff, distinct approval and interval activation/retirement; historical/background preview, atomic rollout and other policy types remain.

B-15 now includes suspended commissioning, controlled activation/suspension/archive, claim fencing, credential revocation and retained-evidence access. Schema 017 adds independently approved retention policies, immediate holds, reviewed terminal inventory compaction and a chained deletion ledger. Receipt/journal deletion, protected external copies, full removal and restore-time enforcement remain. See [retention controls](RETENTION_AND_HOLDS.md). B-16 now includes bounded scoped incident-cohort and observation reports, metadata-only CSV, formula protection and audited current-permission downloads; background enterprise reports, capacity usage and genuine service SLIs remain. See [workspace lifecycle](WORKSPACE_LIFECYCLE.md) and [reports/exports](REPORTS_AND_EXPORTS.md).

B-14 now includes major command with separate roles, communications cadence, a paged audience-aware decision log, owned workstreams/reviews, reassignment without deadline reset and frozen handover commitments. Incident relationships and owned problem investigations now include independent cause/workaround review, corrective/preventive commitments, current cohort fingerprints, timed verification, separate corrected/accepted-risk closure, retained history and archive/handover controls. Approved stakeholder directories, real communications delivery, native change/carrier workflows and recurrence analytics remain. See [problem investigations](PROBLEM_MANAGEMENT.md). B-17 now includes authenticated API metrics, original admission/lease age measurements, worker/pause/overdue backlog gauges and a preliminary local Prometheus profile. Qualified SLIs/burn rates, Alertmanager routing, redacted diagnostics and recovery evidence remain. See [major incidents](MAJOR_INCIDENTS.md) and [platform metrics](PLATFORM_METRICS.md).

Schemas 018–020 add complete bounded checkpoint capture, separate offline signing/expected-digest verification, persistent installation identity, read-only recovery inspection, durable quarantine, restrictive access reconciliation and exact original inventory/control/hold/ledger replay. Signed snapshot/current installation manifests and [encrypted backup storage/key recovery](ENCRYPTED_BACKUP_STORAGE.md) are implemented. Live database/GnuPG qualification, protected external custody, full held-content recovery, PITR and independent operational release remain. See [signed evidence](PROTECTED_EVIDENCE.md) and [backup proofs](BACKUP_AND_RESTORE_PROOFS.md).

[Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) adds checkpoint validation inside the actual exported raw backup snapshot, independently signed provenance and full pre-quarantine restored-data inspection. [Recovery review format 3](RECOVERY_REVIEW.md) requires both content origins and exact original-inspection equality before connection or offline sealing. Real held-content/captured-point qualification, exact original mutable-history preservation, custody, external/PITR recovery and operational release remain unfinished.

[Approved numeric conditions](METRIC_CONDITIONS.md) implement B-41 exact-series thresholds/hysteresis/sampled windows, independent approval, uncertainty/replay safeguards and retired-detector assessment. Optional [per-rule numeric evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md) now adds separately approved missing/untrusted-value alarms and shared worker scheduling, with independent fresh-evidence recovery. Guided policy configuration and current-collector structural validation are now implemented with [separate evidence](../artifacts/verification/numeric-policy-editor-020.json). [Exact monotonic counter rates](METRIC_COUNTER_RATES.md) and [operator-supplied historical preview/backtest](NUMERIC_POLICY_BACKTEST.md) now have implementation evidence. Compound/enum logic, native browser and live qualification remain open.

B-12/B-25 now also include [paging evidence in alert/incident investigations](PAGING_EVIDENCE.md): current/retired delivery projections, bounded retained claim/result/callback pages, original deadlines, both-endpoint authority and explicit legacy/interruption uncertainty. Current race/SQL/build/contract checks pass; live/browser/recipient/enterprise evidence and AC-13/AC-34 remain unfinished.

B-25 now includes [whole-query server sorting and personal browser views](QUEUE_VIEWS.md), query/authority-bound keyset paging, original deadline metadata and one validated saved-query restore. Governed shared/install-side definitions, complete bulk acknowledgement/assignment outcomes, browser/accessibility/concurrency and enterprise-performance acceptance remain unfinished; this does not close B-25 or AC-34.

The immediate collection work is commissioning B-40 on real hosts, vCenter, SNMP devices and probes, followed by B-41 for durable buffering, staged central rollout, per-resource mapping and value/condition alert policy. Continue extending retention controls to referenced monitoring evidence, protected manifests, complete removal and restore-ledger enforcement (B-08/B-11/B-15/B-28), qualified service signals and priority routing, and retention/removal/background report budgets. Frontend build/browser, live database/OIDC, gateway/collector commissioning and recovery exercises remain qualification work requiring a permitted local test host. None of these partial deliveries marks a milestone production-qualified.

## Planned repository

```text
backend/
  cmd/noc-api/ cmd/noc-worker/ cmd/nocctl/
  internal/identity/ workspaces/ inventory/ services/ connectors/
  internal/events/ alerts/ incidents/ maintenance/ notifications/
  internal/handover/ knowledge/ reports/ audit/ jobs/ platform/
  db/migrations/ db/queries/ api/openapi.yaml
frontend/
  src/app/ features/ components/ lib/ tests/
infra/
  compose/ images/ monitoring/ host-profiles/ offline-bundles/
tests/
  integration/ isolation/ offline/ failure/ load/ fixtures/
scripts/
docs/
Makefile
.env.example
```

Current commands include `make dev`, `make install`, `make check`, `make test`, `make schema-test`, `make build`, `make configure`, `make images`, `make migrate` and `make up`. Isolation/offline/HA/browser smoke and qualified release-bundle commands still need expansion. Publish one supported development environment and one production installation profile first.

## Milestones

| Milestone | Deliverable | Exit evidence |
| --- | --- | --- |
| M0 — local scope and proof | Device/site matrix, local identity/secrets, Telegraf host/vSphere/SNMP/probe and notification proof | Representative samples, approved enrollment, silent-agent alert/recovery and internal reachability |
| M1 — installable secure foundation | Local scaffold, initial images/CLI, HTTPS, identity, workspace RLS, roles, audit and CI | Isolated VM bootstrap, workspace negative tests and bundled UI assets |
| M2 — first operational path | Connector receipt/jobs, occurrence transitions, alert queue, SSE and incident creation | Duplicate delivery produces one occurrence; local sign-in-to-incident audit path |
| M3 — reliable estate | Approved collector templates/config revisions, time-series storage, heartbeat alarms, asset mapping/profiles, reconciliation and fenced workers | Store/agent failure and retry, silent-agent recovery, scope isolation, rollout and measured buffer budgets |
| M4 — coordinated response | Local schedule/paging/ack/fallback, maintenance, major incident, runbooks and handover | Failure-to-page-to-restore exercise and expiry/acknowledgement evidence |
| M5 — pilot evidence | Workspace lifecycle, reports/exports, platform monitoring, backup and offline functional checks | Pilot acceptance, named owners, real devices and redacted support bundle |
| M6 — production installation | Signed full/update bundles, host/node commissioning, offline upgrades and schema compatibility | Disconnected install/upgrade/rollback and artifact-verification tests |
| M7 — production service | Complete local HA/PITR, protected evidence, SLI alerts, enterprise load and failure tests | Measured failover/RPO/RTO, security review and operating coverage |
| M8 — v1 | NetBox/topology, config history, privileged diagnostics, telemetry and local ITSM/SLOs | Qualified connectors, safe sessions, explainable impact and validated reporting |
| M9 — v2 | Deterministic approved isolated remediation | Current approval, retained execution evidence, runner isolation and verified rollback |

Security, backup design, offline packaging and instrumentation start at M1; later milestones prove and extend them.

## Dependency-ordered build backlog

| Task | Deliverable | Dependencies | Requirements |
| --- | --- | --- | --- |
| B-01 | Local scope, device matrix, authorities, network/paging paths and host profile | None | F-004, F-010, F-035 |
| B-02 | Go/React/CLI scaffold, local images, CI and fixtures | B-01 | F-034, F-036 |
| B-03 | Workspace/membership schema, RLS and restricted runtime roles | B-02 | F-001 |
| B-04 | Local OIDC/AD federation, session, CSRF, roles/scopes and revocation | B-03 | F-003 |
| B-05 | Audit/visibility controls and real-database isolation harness | B-03, B-04 | F-001, F-031 |
| B-06 | OpenAPI, Telegraf fixtures and compatibility contracts | B-01, B-02 | F-006, F-010 |
| B-07 | Connector credentials, receipt/jobs, admission limits and quarantine | B-05, B-06 | F-007, F-008 |
| B-08 | Asset/occurrence mapping and source reconciliation | B-07 | F-011, F-012, F-016 |
| B-09 | Alert console, authorized SSE catch-up/resync and stale indicators | B-04, B-08 | F-005, F-009, F-014 |
| B-10 | Incident state/ownership/notes and optimistic concurrency | B-05, B-09 | F-017, F-019 |
| B-11 | Service catalogue, profiles, ownership/provenance and priority mapping | B-08 | F-012, F-013, F-014, F-015 |
| B-12 | Local schedules, notification outbox, gateway ack/deadlines and fallback | B-07, B-10 | F-018 |
| B-13 | Approved scoped maintenance, absolute expiry and re-evaluation | B-08, B-12 | F-020 |
| B-14 | Runbooks, handover, major-incident commitments and external local-system links | B-10, B-13 | F-021, F-022, F-023 |
| B-15 | Workspace activation/suspension/archive and retention-aware removal | B-04, B-11 | F-002 |
| B-16 | Scoped reports/exports, evidence audiences and capacity usage | B-10, B-11, B-15 | F-008, F-028 |
| B-17 | Local metrics, watchdog, backup/PITR and restore procedures | B-02 onward | F-032, F-033 |
| B-18 | Isolation/restart/load/paging and site-partition exercises | B-09 through B-17 | F-001, F-007, F-008, F-032 |
| B-19 | Pilot commissioning, operator training and readiness record | B-18 | F-035 |
| B-20 | Local HA, database fencing and recovery validation | B-17, B-18 | F-032 |
| B-21 | Signed offline full/update bundle, manifest, trust keys and notices | B-02 | F-034, F-036 |
| B-22 | Host/node/site-collector commissioning and diagnostic checks | B-01, B-17 | F-037 |
| B-23 | Job lease generations, stale-worker rejection and failure/property tests | B-07, B-08 | F-038 |
| B-24 | Versioned policy activation, approval diff and bounded preview | B-11, B-13 | F-039 |
| B-25 | Command center, keyboard palette and safe saved-view/bulk behavior | B-09, B-10 | F-040 |
| B-26 | Threat-model controls, abuse suite and artifact trust verification | B-04, B-07, B-21 | F-041 |
| B-27 | SLI definitions, burn-rate rules and release/error-budget policy | B-17, B-18 | F-042 |
| B-28 | Protected evidence manifests/holds and restore/deletion ledger | B-05, B-16, B-17 | F-044 |
| B-29 | Offline upgrade/config export, schema compatibility and rollback | B-20, B-21, B-22 | F-045 |
| B-30 | Redacted local support diagnostics and offline repair workflow | B-22, B-26 | F-045 |
| B-31 | Qualified topology/redundancy-aware impact | M7, B-11 | F-024 |
| B-32 | Local NetBox field ownership/conflicts | M7, B-08 | F-025 |
| B-33 | Protected configuration backup/diff/restore | M7, B-26 | F-026 |
| B-34 | Selected local log/trace/flow investigation | M7, B-26 | F-027 |
| B-35 | Validated SLI/availability/SLO reporting | B-27, B-31 | F-028 |
| B-36 | Local ITSM authority/sync/loop prevention | M7, B-10 | F-023 |
| B-37 | Approved diagnostic/session gateway | M7, B-26 | F-043 |
| B-38 | Isolated approved automation | M8, B-37 | F-029 |
| B-39 | RETIRED — former optional local AI evidence retrieval/evaluation; excluded under ADR-011, ID retained for history | Not executable | F-030 (retired) |
| B-40 | Telegraf host/vSphere/SNMPv3/probe templates, independent enrollment/config approval, local VictoriaMetrics sample store, scoped queries and heartbeat/sample alarms (implemented; live qualification pending) | B-07, B-08, B-11, B-17 | F-004, F-010, F-011, F-012, F-016, F-032 |
| B-41 | Reviewed optional native disk buffering implemented with installed crash/restart evidence; admission-fence/disposition/report/release and optional managed host lease/fence/capture controls now implemented; source-bound all/selected original-preserving exchange, exact unchanged-frame replay staging and interruption inspection now implemented; signed/current-claim and quarantine/replay qualification, journal-bound host release/rollback, actual source delivery, live storage/HTTP qualification, staged central config rollout/rollback, reviewed VM/interface asset mappings, value/probe alerts and telemetry retention/backup/capacity remain | B-40, B-18, B-28 | F-010, F-011, F-014, F-028, F-032, F-045 |

## Definition of done

A deliverable has a requirement ID, permission boundary, supported failure behavior, migration impact, operator-facing result and relevant acceptance evidence. Code builds from pinned dependencies; images/CLI ship with manifest and notices. No online asset/download is introduced into core runtime accidentally.

Review changes in small increments. Run domain, real-database isolation, connector and browser checks where relevant. Stage the same immutable artifact deployed on-site. Use expand/migrate/contract schemas with restartable backfills. Application rollback requires an explicitly compatible schema; destructive database `down` migration is not a default recovery plan.

M7 requires the complete production acceptance suite and operating sign-off. v1/v2 are separately accepted extensions; a pilot is not the full original enterprise specification.

## Decision log

| Topic | Current decision | Evidence/owner to establish |
| --- | --- | --- |
| Product | AETHER ATLAS Infrastructure Intelligence Platform; deployment-owned and on premises | User direction; product owner |
| Scale | Over 1,000 devices; verification target 10,000/20 sites/5 workspaces/100 operators | Load/network owners |
| Hosting | Supported local Linux VM/physical profiles | Platform owner; site power/storage/network design |
| Identity/secrets | Local OIDC and vault; optional internal directory federation | Identity/security owner |
| Monitoring | Telegraf for hosts, VMware, SNMP firewalls/devices and probes API/direct-agent compatibility | Monitoring owner; approved templates, real samples and silent-agent recovery |
| Samples | Local VictoriaMetrics; PostgreSQL retains enrollment, approvals and alarms | Platform/data owner; retention, backup, scope and measured capacity |
| Application traces | OpenTelemetry only when application tracing becomes necessary | Application owner; trace use case and local retention/access contract |
| Paging | Local schedule and approved gateways with independent fallback | NOC manager; real delivery/ack tests |
| Core operation | Internet-independent runtime, installation and updates | Offline acceptance evidence |
| Service objectives | Proposed 99.9% API, RPO 5 min, RTO 60 min | Failover/restore/staffing evidence |
| Retention/licensing | Local policy and approved distribution terms | Data/security/license owner |

[Architecture decisions](ARCHITECTURE_DECISIONS.md) records technical decisions. Replace role placeholders with named accountable owners before production.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is now mandatory in recovery review format 3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Standalone SQL and bounded metadata/CLI checks pass; actual pgx/restore/encryption/custody/PITR/external dependencies, release and measured recovery objectives remain unqualified. Earlier format-1/2 review artifacts require genuine recapture through this procedure. This increment introduced no migration; the current migration set ends at 021 and the [Go/SQL recovery compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) remains open.

Recurring on-call calendars now have implementation under F-018/F-020: explicit weekly rotation/timezone/DST rules, reviewed exceptions, scoped coverage and exact-occurrence paging fences. See [the calendar runbook](ONCALL_CALENDARS.md). Retain the actual pgx/browser/gateway, matched-build deployment, replacement qualification and load acceptance gates; implementation does not complete M0–M8 or AC-13/AC-29.

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. Installed Telegraf restores the selected record from an isolated copy; the source remains restart-fenced. Journal-bound local release/rollback, custody/holds, quotas, actual source delivery and full operating qualification remain open.
