# AETHER ATLAS — project task status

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
  [installed proof](artifacts/verification/network-metadata-installed-20261114-v5.json),
  [native manifest](artifacts/verification/network-native-pilot-20261114-v3/manifest.json),
  [browser checks](artifacts/verification/network-browser/evidence.json),
  [original worksheet](artifacts/verification/network-operator-exercises/worksheet.md).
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
- Discovered/resolved issues: NewObject replaced preallocated native certificate/source/event IDs; PostgreSQL shared trigger evaluated nonexistent table-specific NEW fields; receiver initially rejected enabled probe collectors; configuration UI now binds workspace/site/asset, not only agent UUID. /tmp tmpfs exhaustion blocked schema/sandbox startup; only the recovery agent's unused regenerable cache was cleared, and scratch moved to workspace.
- Blocker: NONE for continued safe implementation; full installed/release evidence remains unfinished.
- Next action: finish actual native TLS/enrollment/configuration/outbox/exact-original/PG-receipt/VM-query/RLS/retry verification, retain final source hashes, then execute the typed remaining-family/renewal plan and the full platform backlog.
