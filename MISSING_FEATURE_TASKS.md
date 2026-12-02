# AETHER ATLAS — missing feature tasks

Current product-policy exclusion: [ADR-011](docs/ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) makes the product strictly AI-free. AUT-011/AUT-012 and F-030/B-39 are retained historical records and must not be implemented. Older optional-AI queue entries below are superseded. Other automation requires deterministic behavior, existing authorization and approved execution/rollback. Use [task.md](task.md) for session/implementation records and [PROJECT-STATUS.md](docs/PROJECT-STATUS.md) for navigation; baseline counts are historical and do not include later source reconciliation.

Created: 14 November 2026. Requested scope: complete missing features; localhost is the selected development and pilot environment.

Source: [project gap audit](docs/PROJECT_GAP_AUDIT.md), [complete feature register](docs/feature-register/enterprise-feature-gap-register.v1.json), and [execution roadmap](docs/EXECUTION_ROADMAP.md). This file preserves every feature ID and acceptance criterion. The register is a planning baseline; check current source before rebuilding a capability added after its review.

## Backlog

### AUD-REPO-20261202 — hard-audit follow-ups (execution authorized)

[Audit findings and acceptance](docs/reports/REPOSITORY-HARD-AUDIT-2026-12-02.md)
were authorized for implementation by “start now using the audit report”.
Production operations and unrelated roadmap work remain outside this increment.
Existing feature IDs and catalogue classifications remain unchanged. Overall
implementation: `IN_PROGRESS`; verification: `PARTIAL`; qualification:
`UNQUALIFIED`. Seven findings have scoped-verified corrections; HA-006/007 remain
open beyond their delivered mitigations. See the [remediation report](docs/reports/HARD-AUDIT-REMEDIATION-2026-12-02.md)
and `task.md` for independent scopes, evidence and next action.

- [x] HA-001 / UI-015: consume the actual telemetry API envelope in active charts;
  preserve unknown/zero, freshness and current-authority boundaries.
- [x] HA-002 / AGENT-FORK-001: narrowly track the13 exact ignored upstream fixtures
  and verify the imported baseline from a Git-only export, preserving the original
  CRLF XML through additive scoped Git metadata.
- [x] HA-003/004 / UI-015: complete parent inventory/source-selector pagination and
  bind telemetry/flow/sensor results to immutable query identities.
- [x] HA-005 / NET-ANIE-001 and service-context integration: propagate or disclose
  neighbor dependency errors instead of consuming them as empty evidence.
- [ ] HA-006/007: measure and bound workspace callback occupancy without weakening
  commit/audit fences; establish reviewed immutable container/release inputs.
  Three interactive request budgets, actual SQL cancellation/rollback/fence
  recovery and six immutable source image pins/npm ci/CI guard are implemented.
  Next: remaining retained-size/concurrency cohorts and immutable APT/package
  inputs plus actual image/provenance/SBOM/scans/staged rollback acceptance.
- [x] HA-008/009: repair chart fallback unknown/count semantics and the obsolete
  active deployment-schema statement; retain dated historical evidence.

UI-015 verification observation, 2 December: selected command-center Go tests
are blocked by concurrent collector edits. First compile failed at
`collector_replay.go:110` (undefined `io`); after that source changed to include
`io`, retry failed at `aether_collectors_test.go:64` (`f.now` is undefined).
No command tests executed, and no collector file was edited by the UI task.
Implementation: `IN_PROGRESS` in the owning collector work; Verification:
`FAILED` at package test compilation for this observation; Qualification:
`UNQUALIFIED`; Blocker: finish the concurrent collector test repair. Evidence:
`artifacts/verification/command-workspaces-20261202/go-contract-tests.jsonl`
and `go-contract-retry-tests.jsonl`. Next: rerun the selected command-center
contracts after the affected source changes; preserve frontend-only evidence.

LOCAL-OPS-004 status follow-up, 21 November: the live check at00:26:23 UTC
reported UF connected, API ready and recent search, but acceptance age−0.097s
was labelled `clock_ahead`. The inspector captures its clock before API reads;
new acceptance during that read can therefore produce a false warning.
Implementation: `NOT_STARTED`; Verification: `NOT_RUN` for a fix (cause identified
from current source/live read); Qualification: `UNQUALIFIED`; Blocker: `NONE`.
Next: measure each observation against its response-completion clock, add a
regression for arrivals during inspection and preserve genuine future-clock
warnings. No service, source or queue change is needed for that fix.

21 November local collector continuity: [LOCAL-OPS-004](task.md#local-ops-004--replace-local-sentinel-with-splunk-universal-forwarder--21-november-2026)
completes the authorized local UF replacement, not fleet/recovery qualification.
The retained native10,000-event receipt recovery remains separate and requires
reviewed source reapproval before any native replay. UI-015 follow-up: the real
cutover browser screenshots show tall sidebar-driven pages/excess upper content
spacing; retain this in existing console parity acceptance, not collector logic.
No new roadmap execution is activated by these observations.

The register contains 311 capabilities: 170 missing, 82 partial and 59 implemented foundations (TEL-023 osquery and TEL-024 Zeek added 17 November 2026; both are queue tasks, not foundations). The implementation queue below contains 252 tasks. The final queue contains 59 foundations that still need their declared acceptance evidence. No task is marked complete merely because related code or a fixture exists.

| Priority | Implementation tasks | Foundation qualification tasks |
| --- | ---: | ---: |
| P0 | 65 | 56 |
| P1 | 128 | 3 |
| P2 | 52 | 0 |
| P3 | 7 | 0 |

## Execution order

1. Preserve existing work and verify the current localhost monitoring, response, isolation, console and recovery paths. Resolve software failures before treating them as installed acceptance.
2. Finish P0 functional gaps in collection, detection, authority, paging and recovery. Hardware, external recipients, independent review, HA, PITR and measured capacity require their own evidence.
3. Add P1 features whose prerequisites are already present. Start with REP-006 acknowledgement reporting, then separate restoration/resolution reporting and governed shared views. Implement each through its data contract, current-authority API, console, documentation and meaningful failure tests.
4. Build discovery/topology, native change management, configuration history, vendor packs and integrations in the dependency order recorded below. Localhost fixtures develop these contracts; supported device and integration claims require actual endpoints.
5. Complete P2/P3 product depth and qualify the full supported release.

## Completion rule

A functional task is complete when its stated behavior works through the application, current workspace/site authority is enforced, stale/retry/failure cases pass, relevant checks pass, and the implementation plus limits are documented. Record the changed files and reproducible evidence alongside the task. Production qualification remains separate when it requires real equipment, humans, infrastructure or independent assurance.

## Current work

Historical preference for the earlier reporting/shared-view increment deferred test writing/execution. The current master-roadmap directive supersedes that preference and requires relevant verification; current scoped results are in task.md. Earlier verification never qualifies later source changes.

- [x] Create this task file before new feature implementation; retain all 309 register IDs (311 since TEL-023/TEL-024 were added on 17 November 2026; no original ID was removed).
- [x] REP-006 implementation: acknowledgement cohort API, exact intervals/durations, scoped metadata exports and console presentation are present. Full verification and installed qualification remain open.
- [x] REP-007 implementation: independent outcome proposals/approvals, response-episode and grouped-signal binding, separate exact KPI denominators, metadata exports and incident/report console workflows. Verification is deferred.
- [x] UI-014/local console recovery implementation: immediate browser offline status, stale-stream retirement and authorized snapshot refresh on reconnection. Full accessibility/installed qualification remains open.
- [x] UI-007 implementation: versioned workspace shared-view storage, owner/lead lifecycle controls, current-authority read/apply, exact supported query/layout restoration, conflict handling and scoped history.
- [ ] TEL-002/operator metrics: bounded exact-metric queries over 15m/1h/6h/24h or explicit historical windows; snapshot-bound units and step; scoped collector picker; timestamp-axis charts, raw readings, missing-data gaps and bounded foreground refresh. No availability inference.
- [ ] Verification deferred by user: complete the localhost qualification rerun later. Existing failure evidence is retained; no further tests are scheduled in this work session.

Shared-view source: `backend/internal/platform/shared_views.go`, migration `022_shared_views.sql`, `frontend/src/SharedQueueViews.tsx`, API/types/navigation restoration and runtime grants. [Contract and rollout](docs/SHARED_VIEWS.md). Frontend/backend builds pass; no tests or migration executed.

Implemented source for reporting increment: `backend/internal/platform/acknowledgement_reports.go`, `incident_outcomes.go`, `incident_outcome_reports.go`, firing paths, scoped `reports.go`, `frontend/src/IncidentOutcomePanel.tsx`, `OperationalPanels.tsx`, and `App.tsx`. Contracts: `api/openapi.json`; semantics: [REPORTS_AND_EXPORTS.md](docs/REPORTS_AND_EXPORTS.md). No migration is needed; outcome metadata lives in existing workspace-scoped incident records.

Deferred verification: outcome proposal/approval separation, revoked author/site authority, episode/group changes, exact two-denominator aggregation, restricted evidence exports, and console forms. Earlier report checks do not verify the new outcome workflow. The prior acknowledgement SQL fixture also needs a real secondary workspace for its foreign-workspace check; a nonexistent UUID violates the cursor foreign key before report reads.

Existing increments to verify before implementation: counter rates (DET-008) already have a monotonic uint64 foundation; reset/rollover/device semantics remain open. CI now exists in `.github/workflows/verify.yml`; accepted assurance and full security qualification remain open. The original recovery schema mismatch has source repairs; complete current-source restore evidence still needs verification.

## Functional implementation queue

### P0 — 65 tasks

#### B/C. Infrastructure, host and protocol monitoring packs

- [ ] **MON-001 — Linux host monitoring** · partial · Pilot · effort M

  Build: Telegraf host templates lack full installed profile/failure qualification.

  Acceptance: On the declared Linux version detect selected host breaches and missing values; clear only from fresh matching evidence.

  Data/API: Versioned host checks, selected series/units, freshness and recovery receipts.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-002 — SNMPv3 interface monitoring** · partial · Pilot · effort L

  Build: Generic templates are not model/firmware-qualified interface packs.

  Acceptance: Verify supported OIDs, interface identity, wrap/reset behavior and disconnect/recovery on a named device.

  Data/API: Device profile/version/OID/units and stable interface mappings.

  Prerequisites: TEL-001, MON-044

#### D. Collectors, telemetry and data reliability

- [ ] **TEL-002 — Metric ingestion and local VictoriaMetrics** · partial · Pilot · effort L

  Build: Bounded returned-series and final export authority/binding validation are implemented; full installed acceptance and store outage qualification remain open.

  Acceptance: Validate returned scope/finite ordered matrix evidence, reject partial or malformed queries, recheck export session/site/bindings and preserve zero versus absent values.

  Data/API: Sample/receipt contracts, scoped label bindings, bounded query evidence and actual store acceptance evidence.

  Prerequisites: TEL-001, MON-045

- [ ] **TEL-003 — Collector disk buffering** · partial · Pilot · effort L

  Build: Capture, alarms, signed repair/release/backout controls and reviewed retries exist. Optional immutable local storage policy now stops/fences managed writers on pressure/unverified inspection, contains supervisor death and requires fresh explicit resume without altering WAL. Installed Telegraf synthetic native-restart evidence exists. Hard quotas/reserve, postbackout reconciliation, real authority/custody, API/store delivery and outage/loss/drain qualification remain incomplete.

  Native follow-up: [SEN-STORAGE-001](docs/reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) fixes only current-writer known-unpublished staging and passes six actual isolated tmpfs byte/inode ENOSPC plus SIGKILL/restart queue cases. Admitted metric/log/software originals/keys/checkpoints stay unchanged; local receipts are synthetic. Implementation `IMPLEMENTED`, verification `PASSED` for the declared frozen scope, qualification `PILOT_VALIDATED` only for kernel/process queues. Full TEL-003 remains partial/unqualified: enrolled daemon/store pressure/replay, durable rejected/loss accounting, long/fleet fairness, media/power/host/key loss and signed releases still require acceptance. Blocker `NONE` for safe lab continuation; next: enrolled bounded-pressure and prolonged replay with actual stores/live-data fairness.

  Enrolled native follow-up: [SEN-STORAGE-002](docs/reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md) passes two actual separate-daemon/private-tmpfs byte/inode ENOSPC/restart cases through mTLS, non-owner PostgreSQL30 durable receipts/protected originals and VictoriaMetrics historical queries. Final installed004 runner/test exit0, zero skips/no timeout/complete cleanup;318 scoped race events/two excluded skips, six independent kernel cases and two parser tests pass. Implementation `IMPLEMENTED`, verification `PASSED`, qualification `PILOT_VALIDATED` for three admitted metric samples through an embedded API. This supersedes the enrolled bounded metric portion above only; full TEL-003 remains partial/unqualified. Durable capacity/rejection/loss accounting, installed logs/typed pressure, extended/fleet replay fairness/resources, media/power/host/key/coordinated recovery and signed distribution remain open. Blocker `NONE`; next: implement durable rejection accounting with explicit disk-full failure semantics before extended replay qualification. Source archives and failed runner history are hash-pinned; concurrent source changes inherit no qualification.

  Native replay follow-up: [SEN-REPLAY-001](docs/reports/SENTINEL-METRIC-REPLAY.md) passes two bounded32-original actual native/restart/mTLS/non-owner PostgreSQL30/VM cases. Historical/current-run lanes retain failed originals and exact receipts, with independent60s capped waits and16/s attempt pacing; fresh receipts precede drain and newest source reporting cannot regress. Frozen library349/API76 races pass with two/11 named exclusions; installed004 three events/zero skips/clean exits/unchanged source/reaped writers. IMPLEMENTED/PASSED/PILOT_VALIDATED for this scope only; full TEL-003 remains partial/unqualified. Full-backend001 ENOSPC failure is retained; backend002 finished FAILED with configuration fixtures subsequently passing in separate scoped verification; hours/fleets/estate/production and coordinated actual recovery remain open. Later shared changes retain independent verification.

  Non-Sentinel retest follow-up: [ROADMAP-RECHECK-001](docs/reports/NON-SENTINEL-ROADMAP-RECHECK.md) reproduces an unsettled collector-host running record at nlink2 while its publisher holds the coordination lock, then safe nlink1 after completion. Fixture readiness now waits under the exact owned lock; disk originals/configuration survive broker death and refused restart.43 harness tests and25 timeout repetitions pass, with no product/security relaxation. Arbitrary interruption of that named publication remains a separate original-preserving recovery gap; do not unlink unknown staging or remove hardlink validation to obtain restart success.

  Acceptance: Restart during a bounded outage, retain accepted samples and expose exact loss/backlog limits.

  Native metric accounting follow-up: [SEN-STORAGE-003](docs/reports/SENTINEL-CAPACITY-ACCOUNTING.md) implements authenticated preallocated lock metadata, durable admission-refusal lower bounds and recovery gaps through existing heartbeat/SQL/operator reporting. Final installed004 passes two actual byte/inode ENOSPC/restart/mTLS/PostgreSQL30/VM cases (three pass events, zero skips, exit0/no timeout/cleanup),332 library race events/two excluded external tests, three platform races, six kernel cases, eight frontend and23 API/two parser tests plus typing/vet/build/regeneration. Known failed startup inspection is reproduced in an isolated baseline and corrected. Implementation `IMPLEMENTED`, scoped verification `PASSED`, bounded qualification `PILOT_VALIDATED`; full TEL-003 remains partial/unqualified. This supersedes absent metric-refusal accounting above only; counters are lower bounds, not total source loss. Log/typed accounting, prolonged/fleet replay fairness/resources, media/power/host/key/coordinated recovery and signed distribution remain open. Blocker `NONE`; next: bounded extended offline replay with actual stores and live-data/resource fairness.

  Data/API: Buffer configuration approvals, backlog/loss measurements and durable replay cursors.

  Prerequisites: TEL-001, TEL-004, TEL-005

- [ ] **TEL-004 — Backpressure and sustained rate budgets** · partial · Pilot · effort L

  Build: Durable telemetry workspace/collector integer sample/byte reservations now precede external writes, with exact policy parsing, no refunds, explicit temporary/permanent errors and scoped read-only usage. General producer/event quotas, measured multi-replica retry/backpressure and installed outage/drain qualification remain open.

  Acceptance: Apply measured rate/burst budgets and communicate retry/backpressure without silent loss.

  Data/API: Admission budgets, quota state, throttling receipts and retry hints.

  Prerequisites: TEL-001

- [ ] **TEL-005 — Storage capacity and cardinality controls** · partial · Production · effort L

  Build: Attempted-series budgets/expiry/reservations and scoped visibility, storage alarms and opt-in supervised stop/resume are implemented. An offline exact declared model now computes retry/rate/series/burst costs and outage WAL/shared-disk budgets. Neither modeling nor periodic observation enforces disk quotas. Native WAL/disk reserve, measured allocation/loss and actual label-explosion/pressure/service-user/gateway qualification remain incomplete.

  Acceptance: Exercise label explosions and storage pressure; reject before unsafe acceptance and preserve operational queues.

  Data/API: Cardinality budgets, store capacity/reserve measurements and admission decisions.

  Prerequisites: TEL-001

- [ ] **TEL-006 — Telemetry retention, deletion and legal holds** · partial · Production · effort L

  Build: PostgreSQL retention does not enforce complete external sample-store holds/deletion.

  Acceptance: Prove scoped expiry and held-data preservation in the actual external store and restored copy.

  Data/API: External data-class manifests, hold mappings and verified deletion receipts.

  Prerequisites: SEC-012

- [ ] **TEL-018 — Multi-site collectors and proxies** · partial · Production · effort XL

  Build: Site-scoped collectors exist; distributed partition/buffering and repair are unqualified.

  Acceptance: Partition a supported site, bound buffering and resume without cross-site leakage or false health.

  Data/API: Site transport identities, queue quotas, replay cursors and health evidence.

  Prerequisites: TEL-003, TEL-007

- [ ] **TEL-020 — Telemetry backlog recovery throughput** · partial · Production · effort L

  Build: Accepted-source freshness, native replay/repair/backout and opt-in storage resume remain distinct from measured oldest queued age. An offline declared model now subtracts ongoing arrivals from successful recovery service and exports conditional drain estimates or explicit non-drain constraints. Postbackout reconciliation/source renewal, custody/holds, duplicate/rejected handling and measured live outage/drain/recovery remain incomplete.

  Native replay follow-up: [SEN-REPLAY-001](docs/reports/SENTINEL-METRIC-REPLAY.md) passes two bounded32-original actual native/restart/mTLS/non-owner PostgreSQL30/VM cases. Historical/current-run lanes retain failed originals and exact receipts, with independent60s capped waits and16/s attempt pacing; fresh receipts precede drain and newest source reporting cannot regress. Frozen library349/API76 races pass with two/11 named exclusions; installed004 three events/zero skips/clean exits/unchanged source/reaped writers. IMPLEMENTED/PASSED/PILOT_VALIDATED for this scope only; full TEL-020 remains partial/unqualified. Full-backend001 ENOSPC failure is retained; backend002 finished FAILED with configuration fixtures subsequently passing in separate scoped verification; hours/fleets/estate/production and coordinated actual recovery remain open. Later shared changes retain independent verification.

  Acceptance: Drain the declared outage backlog while preserving live ingestion and response deadlines; distinguish newest accepted-source age from independently measured oldest queued age.

  Data/API: Separate per-source queued age/bytes, accepted-source freshness, drain rates and capacity qualification evidence.

  Prerequisites: TEL-003, TEL-004

- [ ] **TEL-021 — Duplicate, delayed and out-of-order telemetry** · partial · Pilot · effort M

  Build: The live detector records delayed, duplicate and already-refused samples as `condition.evidence_rejected` rather than discarding the reason, without disturbing sampled state, accepted watermark, sustained-evidence timers or counter baselines; refusals persist across a server rebuild. A historical frozen run exercised actual Telegraf/API/store retry, and a separate single-node test verifies logical exports across graceful store restarts. The current integrated stale-clear scenario remains open; see the [replay evidence boundaries and acceptance check](docs/METRIC_CONDITIONS.md#tel-021-what-replay-evidence-establishes).

  Acceptance: Replay duplicates and stale samples across restart; stale evidence cannot clear a current occurrence.

  Data/API: Sample identity/time/sequence contracts and accepted/rejected replay evidence.

  Prerequisites: TEL-002, DET-002

#### E1. Deterministic detection and alert policy

- [ ] **DET-010 — Alert storm control** · partial · Production · effort L

  Build: Bounded worker/dedup controls do not prove storm fairness and operational throughput.

  Acceptance: Apply a declared storm workload without losing critical response deadlines; disclose throttled/coalesced events.

  Data/API: Admission/fairness policies, storm measurements and retained suppression counters.

  Prerequisites: DET-002, TEL-004

- [ ] **DET-015 — Replay-safe detection through worker restart** · partial · Pilot · effort L

  Build: Domain checks exist; live transaction/lease/restart proof remains open.

  Acceptance: Crash during event processing and preserve occurrence identity, state and response deadlines.

  Data/API: Durable processed receipts/state versions and live restart traces.

  Prerequisites: DET-002, OPS-014

#### E2/F. Correlation, service intelligence and SLOs

- [ ] **INT-015 — Independent operational truth model** · partial · Pilot · effort L

  Build: Several workflows distinguish observations/assessment; uniform API/timeline truth labels remain incomplete.

  Acceptance: Trace one incident through observed, inferred, operator-confirmed, external-confirmed and unknown states; inferred recovery cannot display as verified.

  Data/API: Evidence provenance/confidence and verification state across incident/service APIs.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

#### I. Paging, on-call and stakeholder delivery

- [ ] **PAG-010 — SMTP delivery through local gateway** · partial · Pilot · effort L

  Build: HTTPS transport exists; no native SMTP adapter or commissioned mail delivery.

  Acceptance: Commission the selected local gateway and confirm recipient delivery versus accepted/unknown mail outcome.

  Data/API: Gateway channel capability/version, dispatch references and recipient receipts.

  Prerequisites: PAG-005, PAG-008

- [ ] **PAG-011 — SMS delivery through local gateway** · partial · Pilot · effort L

  Build: No native SMS adapter or commissioned SMS recipient path.

  Acceptance: Verify selected SMS gateway delivery receipts and unavailable/ambiguous fallback behavior.

  Data/API: SMS gateway capability, dispatch/delivery evidence and redacted recipient mapping.

  Prerequisites: PAG-005, PAG-008

- [ ] **PAG-012 — Voice calling through local gateway** · partial · Pilot · effort L

  Build: No native voice adapter or qualified responder engagement.

  Acceptance: Verify call acceptance, connection and human acknowledgment separately on the selected gateway.

  Data/API: Voice transport/engagement event mappings and authenticated receipts.

  Prerequisites: PAG-005, PAG-008

- [ ] **PAG-020 — Gateway readiness freshness commissioning** · partial · Pilot · effort M

  Build: challenge-v1 code exists; matching real API/gateway TLS and separate-host commissioning remain open.

  Acceptance: Reject replayed/status-only/late readiness replies; only fresh verified readiness may clear the watchdog outage.

  Data/API: Existing challenge-v1 contract and probe evidence; gateway deployment/version records.

  Prerequisites: DEP-016

#### J. Operator console and portals

- [ ] **UI-002 — Alert investigation and response cockpit** · partial · Pilot · effort L

  Build: Context panels include provenance/freshness and request-bound telemetry evidence; full linked investigation/recovery browser workflow remains unqualified.

  Acceptance: Complete triage-to-verified-recovery with evidence, owner, delivery outcome and next action visible.

  Data/API: Existing response/detail APIs plus remaining contextual investigation contracts.

  Prerequisites: OPS-001, INT-015, UI-022

- [ ] **UI-012 — Keyboard navigation qualification** · partial · Production · effort M

  Build: Focused fixture checks exist; all installed console workflows lack keyboard acceptance.

  Acceptance: Complete critical workflows without pointer input with stable focus, dialogs and reconnect behavior.

  Data/API: Focus/navigation contracts and browser/operator evidence.

  Prerequisites: UI-002

- [ ] **UI-013 — Screen-reader qualification** · missing · Production · effort M

  Build: No complete screen-reader acceptance evidence.

  Acceptance: Complete critical workflow using selected screen reader/browser and verify meaningful status announcements.

  Data/API: Accessible labels/live regions and supported assistive-technology evidence.

  Prerequisites: UI-012

- [ ] **UI-014 — Accessibility acceptance** · partial · Production · effort L

  Build: Semantic foundations exist; installed WCAG/operator acceptance remains open.

  Acceptance: Qualify declared accessibility criteria across keyboard, contrast, zoom, dialogs and live updates.

  Data/API: Accessibility acceptance matrix, defect records and verified component behavior.

  Prerequisites: UI-012, UI-013

#### K. Reports, operational KPIs and capacity analytics

- [ ] **REP-012 — Coverage completeness and collector-health KPIs** · partial · Pilot · effort M

  Build: Scoped coverage/backlog metrics exist; estate eligibility and complete KPI reporting remain incomplete.

  Acceptance: Measure expected versus monitored assets plus freshness/backlog/lag without treating unknown inventory as covered.

  Data/API: Expected asset/check cohorts, coverage history and collector measurements.

  Prerequisites: TEL-007, NET-002

- [ ] **REP-024 — Platform SLIs and backlog metrics** · partial · Production · effort M

  Build: Authenticated gauges exist; release SLIs and sustained envelopes are unproven.

  Acceptance: Measure receipt/query latency, original backlog age and failures on the declared workload.

  Data/API: Existing Prometheus metrics plus SLI definitions and qualification measurements.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

#### L. Identity, isolation, evidence and security governance

- [ ] **SEC-003 — Local OIDC and MFA federation** · partial · Pilot · effort L

  Build: Token validation exists; actual local IdP/MFA/session lifecycle is unqualified.

  Acceptance: Commission the selected local IdP and verify issuer/audience/key rotation/MFA and revoked access.

  Data/API: Existing OIDC/session bindings plus IdP version/policy and authentication evidence.

  Prerequisites: SEC-001, SEC-005

- [ ] **SEC-006 — Credential and secret lifecycle** · partial · Production · effort L

  Build: Connector rotation/revocation and in-flight collector hash/generation rechecks exist; production key/secret lifecycle, custody and installed concurrent rotation qualification remain open.

  Acceptance: Rotate and revoke declared credentials without leaking them or silently retaining obsolete access.

  Data/API: Secret reference/version/custody policy, rotation records and revocation receipts.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **SEC-007 — Certificate and PKI lifecycle** · partial · Production · effort L

  Build: TLS trust configuration exists; managed issuing/rotation/revocation lifecycle is incomplete.

  Acceptance: Rotate approved service certificates and trust roots with documented failure and revocation behavior.

  Data/API: Certificate/trust version manifests, custody and commissioning records.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **SEC-011 — Audit export and cryptographic verification** · partial · Production · effort L

  Build: Bounded proofs exist; complete archive export/custody/omission model is incomplete.

  Acceptance: Verify exact archive bytes against trusted checkpoints and disclose undetectable source omission limits.

  Data/API: Archive manifests, signed references, authorized export and verification receipts.

  Prerequisites: SEC-010, SEC-013

- [ ] **SEC-012 — Retention tiers, holds and deletion ledger** · partial · Production · effort L

  Build: Governed inventory/control-plane retention exists; all data classes/external copies remain incomplete.

  Acceptance: Preserve held content and audit exact eligible deletions across active/archive/restore states.

  Data/API: Existing policy/hold/ledger plus complete data-class/external-copy manifests.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **SEC-014 — Recovery evidence reconciliation and quarantine** · partial · Production · effort XL

  Build: Current-schema Go/SQL recovery uses common exact migration-set admission; inventory/access reconciliation and quarantine foundations exist with scoped PostgreSQL restore evidence. Complete held/deleted-content reconciliation across all stores and independently reviewed operational release remain unqualified.

  Local evidence, 20 November 2026: [LOCAL-OPS-002](docs/reports/LOCAL-COLLECTOR-DASHBOARD-20261120.md) found eight native queue heads blocked by central receipts quarantined as `protected_original_missing`. Queue originals and their approved configuration/provenance survive; ordinary replay correctly does not clear quarantine. Implementation: `NOT_STARTED` for the missing governed repair action. Verification: `PASSED` for bounded diagnosis only. Qualification: `UNQUALIFIED`. Blocker: no supported authorized hash/provenance-validated receipt/original recovery operation. Next: prepare that audited recovery path and prove mismatches, revocation, concurrent authority changes and genuine replay without erasing existing quarantine/audit history. No automatic unquarantine or direct SQL reset was performed.

  Acceptance: Restore isolated data, revoke obsolete access, reconcile held/deleted content and retain fence until review.

  Data/API: Existing recovery receipts/plans plus all-data-class release evidence.

  Prerequisites: SEC-005, SEC-012, SEC-013

- [ ] **SEC-015 — Production key custody and rotation** · partial · Production · effort L

  Build: Signing/encryption tooling exists; named custodians, recovery and rotation remain unqualified.

  Acceptance: Recover and rotate separately held keys on a qualification installation and reject old unauthorized signatures.

  Data/API: Key identities, custodians, rotation/recovery ceremony and trusted key versions.

  Prerequisites: SEC-013

- [ ] **SEC-016 — SSRF and DNS rebinding resistance** · partial · Production · effort L

  Build: Approved destinations/TLS bounds exist; adversarial DNS/network qualification remains open.

  Acceptance: Attempt redirects/rebinding/private destination escapes and reject unauthorized network paths.

  Data/API: Destination/trust policies and resolver/connection authorization evidence.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **SEC-017 — Supply-chain scanning and dependency controls** · partial · Production · effort M

  Build: Dependency/bundle checks exist; continuous vulnerability handling and operating review remain incomplete.

  Acceptance: Scan exact shipped artifacts, reconcile findings and retain approved mitigation/expiry decisions.

  Data/API: Dependency manifests, vulnerability findings and release risk decisions.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **SEC-018 — SBOM and artifact provenance** · partial · Production · effort L

  Build: Signed bundle foundation exists; complete offline SBOM/provenance qualification remains open.

  Acceptance: Verify shipped BOM/provenance against exact binaries/images and reject tampered or unsupported artifacts.

  Data/API: Release SBOM, build provenance, signature/trust and compatibility manifests.

  Prerequisites: DEP-003

- [ ] **SEC-019 — Independent penetration testing** · missing · Production · effort L

  Build: No independent installed assessment and findings acceptance evidence.

  Acceptance: Assess declared attack surfaces and resolve critical findings or retain formal residual-risk acceptance.

  Data/API: Assessment scope/build identities, findings, retests and named risk approvals.

  Prerequisites: SEC-016, DEP-001

- [ ] **SEC-023 — Workspace removal and complete purge controls** · partial · Production · effort L

  Build: Archive and bounded inventory compaction exist; complete removal across all stores is absent.

  Acceptance: Execute approved removal only after retention/hold checks and verify all declared replicas/backups handling.

  Data/API: Removal plans, data-class manifests, hold checks and verified purge receipts.

  Prerequisites: SEC-012, SEC-022

- [ ] **SEC-024 — Evidence integrity versus source truth** · partial · Production · effort M

  Build: Cryptographic foundations exist; complete declared omission/provenance assurance argument remains open.

  Acceptance: Demonstrate detectable alteration/omission within the stated trust model and disclose unobservable source loss.

  Data/API: Trust-model version, expected manifests and evidence verification results.

  Prerequisites: SEC-013

#### M. Installation, upgrades, HA and recovery

- [ ] **DEP-001 — Linux deployment and release bill of materials** · partial · Pilot · effort L

  Build: Compose/CLI exist; supported installed OS/topology/BOM remain unqualified.

  Acceptance: Install the exact release on the declared Linux candidate and retain actual binaries/services/configuration identities.

  Data/API: Release BOM/topology/version manifests and installation commissioning record.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **DEP-002 — Disconnected offline installation** · partial · Production · effort L

  Build: Bundle tooling exists; clean genuinely disconnected installation is unqualified.

  Acceptance: Install from signed media without external network/package access and complete declared readiness checks.

  Data/API: Offline artifact/dependency manifest, trust roots and installation evidence.

  Prerequisites: DEP-001, SEC-018

- [ ] **DEP-004 — Upgrade management** · partial · Production · effort L

  Build: Migration/bundle foundations lack qualified mixed-version and failure lifecycle.

  Acceptance: Upgrade supported versions with preserved data/authority and explicit interruption outcomes.

  Data/API: Compatibility matrix, upgrade plans/checkpoints and migration receipts.

  Prerequisites: DEP-002, DEP-005

- [ ] **DEP-005 — Application and database rollback** · partial · Production · effort L

  Build: No complete qualified binary/schema/data rollback path.

  Acceptance: Interrupt a declared upgrade and restore a compatible state without releasing stale authority or losing accepted obligations.

  Data/API: Rollback artifacts, schema compatibility and verified data/state reconciliation.

  Prerequisites: DEP-013

- [ ] **DEP-006 — Multi-node deployment and API/worker failover** · partial · Production · effort XL

  Build: Target HA architecture exists; complete supported deployment/failure qualification is absent.

  Acceptance: Fail supported nodes during work and preserve authority, occurrence identity and original obligations.

  Data/API: Node/topology identities, leader/lease state and failover traces.

  Prerequisites: DEP-007, DEP-008

- [ ] **DEP-007 — PostgreSQL HA and fencing** · missing · Production · effort XL

  Build: No qualified shipped Patroni/etcd failover topology or stale-writer fencing.

  Acceptance: Partition primary/replica during transactions and prevent dual authorized writers while measuring recovery.

  Data/API: Supported DB HA topology/config, fencing and failover/transaction evidence.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **DEP-008 — Redis HA and dependency behavior** · missing · Production · effort L

  Build: Planned Sentinel/HA dependencies are not qualified deployed services.

  Acceptance: For any claimed Redis role, fail/partition it and prove preserved PostgreSQL authority and stated degraded behavior.

  Data/API: Actual Redis role/topology/BOM, failover and cache-loss evidence.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **DEP-010 — Backup encryption and key recovery** · partial · Production · effort L

  Build: Genuine PostgreSQL archive/GnuPG encryption and recovery with an independently retained test-key copy have scoped installed evidence. Production key custody/rotation, endpoint/original keys and coordinated external-store recovery remain unqualified.

  Acceptance: Encrypt, independently recover keys and restore on isolated infrastructure with exact integrity verification.

  Data/API: Encrypted artifact/key identities, custody/recovery receipts and restore proof.

  Prerequisites: DEP-009, SEC-015

- [ ] **DEP-011 — Independent backup verification** · partial · Production · effort L

  Build: Current-schema logical archive/restore, complete table/schema fingerprints and declared tamper rejection have scoped PostgreSQL evidence. Independently operated complete restoration/reference review across every declared data class remains unqualified.

  Acceptance: Verify a separately restored complete backup against trusted original and detect declared corruption/omission.

  Data/API: Independent restore/reference manifests, verifier identity and authenticated review.

  Prerequisites: DEP-010, SEC-013

- [ ] **DEP-012 — Point-in-time recovery** · missing · Production · effort XL

  Build: [ROADMAP-PITR-006](docs/reports/ROADMAP-PITR-RECOVERY.md) passes a private PostgreSQL17.11/schema030 physical basebackup/encrypted WAL drill: four exact time/name targets, three unreached-target negatives, full fingerprints and timeline2 restart/RLS/SQL quarantine. [ROADMAP-PHYSICAL-007](docs/reports/ROADMAP-PHYSICAL-PROOFS.md) implements separate signed physical reference/inspection and actual local process/log/directory checks; four separate targets/manual-pause denial pass. Full product physical CLI/archive/current-authority/content/holds/review integration, commissioned archive/custody/topology and accepted RPO/RTO remain unfinished; the production catalogue status stays missing.

  Acceptance: Restore to declared target times around committed operations and measure actual RPO/RTO.

  Data/API: WAL/archive identities, target timeline, restore plan and reconciled verification receipts.

  Prerequisites: DEP-007, DEP-011

- [ ] **DEP-013 — Complete isolated disaster restoration** · partial · Production · effort XL

  Build: Common current-schema Go/SQL admission and scoped PostgreSQL logical archive/restore are implemented. Coordinated restoration of metric/log stores, protected originals, evidence, configuration and independently held keys with verified service recovery remains incomplete and unqualified.

  Acceptance: Restore all declared stores/config/keys in quarantine and verify service and evidence before release.

  Data/API: Full dependency/backup manifest, isolated restore plan and independent service proof.

  Prerequisites: DEP-011, TEL-006

- [ ] **DEP-014 — Recovery quarantine and reviewed release** · partial · Production · effort XL

  Build: Current-schema exact migration-set admission, durable quarantine, access/data reconciliation and recovery-review tooling exist with scoped PostgreSQL fence evidence. All-workspace complete data/service reconciliation and independent operational release remain unqualified.

  Acceptance: Reject readiness/pages/actions until access/data/service reconciliation and independent review succeed.

  Data/API: Existing quarantine/review receipts plus complete release requirements and signed decisions.

  Prerequisites: DEP-013, SEC-014

- [ ] **DEP-015 — Measured RPO and RTO** · missing · Production · effort L

  Build: Targets exist; real loss/recovery timing evidence is absent.

  Acceptance: Measure data loss and restoration time for the declared simultaneous-failure and recovery scope.

  Data/API: Failure/commit/restore timestamps, lost-data inventory and qualification measurements.

  Prerequisites: DEP-012, DEP-014

- [ ] **DEP-017 — Independent external watchdog** · partial · Pilot · effort L

  Build: Freshness-bound endpoint watchdog and optional local capacity alarms exist; actual separate-host/systemd/gateway/power-loss qualification remains open.

  Acceptance: Remove primary API/DB/network/gateway and still notify through the independent path; detect watchdog failure.

  Data/API: Independent host/topology/trust identities, probe intervals and recipient/self-health evidence.

  Prerequisites: DEP-016, PAG-020

- [ ] **DEP-018 — Supported deployment compatibility matrix** · partial · Pilot · effort M

  Build: Pilot matrix documents exist; declared device/OS/IdP/gateway configurations lack accepted evidence.

  Acceptance: List exact qualified versions and reject universal support claims from generic templates.

  Data/API: Support configuration/version/evidence records and incompatibility/upgrade policy.

  Prerequisites: DEP-001

- [ ] **DEP-019 — Measured enterprise capacity envelope** · missing · Production · effort XL

  Build: 10,000-device/100-operator/event-rate targets remain unproven. A bounded offline declared telemetry model exists; it does not measure combined database/query/operator/page/log/service or failure/recovery capacity.

  Acceptance: Measure combined samples/logs/alerts/pages/queries/backlog workload with stated latency/failure limits.

  Data/API: Hardware/data/cardinality/workload manifests and measured qualification results.

  Prerequisites: TEL-005, DET-010, REP-024

- [ ] **DEP-020 — Degraded-mode correctness** · partial · Pilot · effort L

  Build: Individual fail-closed paths exist; full component/site/identity degraded contract remains unqualified.

  Acceptance: Fail DB/store/gateway/IdP/site and document what continues, stops or queues without false success.

  Data/API: Versioned degraded-mode matrix, state transitions and failure/recovery evidence.

  Prerequisites: DEP-016, PAG-007

- [ ] **DEP-021 — Recovery evidence preservation requirements** · partial · Production · effort L

  Build: Common exact schema admission, protected recovery readers and original-row preservation have bounded regression and PostgreSQL archive/restore evidence. Complete integrity, retention/holds, audit, custody and recovery guarantees across all declared stores remain unqualified.

  Acceptance: Retain integrity, key recovery, quarantine, retention and audit guarantees through simplified restore design.

  Data/API: Threat/guarantee mapping, retained artifacts and design-review/recovery evidence.

  Prerequisites: DEP-011, SEC-024

#### Additional integrations, connector ecosystem and product extensions

- [ ] **INTEG-013 — Connector credential isolation** · partial · Pilot · effort L

  Build: Local reference/scoping foundations lack general per-adapter credential isolation qualification.

  Acceptance: A compromised test connector cannot read another connector's credentials or expand destination scope.

  Data/API: Per-connector credential/trust policies, execution identity and access receipts.

  Prerequisites: SEC-006

- [ ] **INTEG-014 — Connector health and failure/recovery contracts** · partial · Pilot · effort L

  Build: Heartbeat/freshness exists; complete general adapter failure/capacity contracts remain open.

  Acceptance: Declare loss/buffering/freshness and recovery semantics; disconnected connectors cannot imply healthy assets.

  Data/API: Connector health/capacity contract versions, backlog/loss and recovery observations.

  Prerequisites: TEL-007

#### Operating assurance and release acceptance

- [ ] **GOV-001 — Live operational-loop pilot qualification** · missing · Pilot · effort XL

  Build: Controlled component lab and v2 runner now require current source/executable/run bindings, connected stage evidence, original accepted ingress and independent replay debit checks. Source/fixture checks only; no completed live execution or real supported collect/detect/page/ack/recover/verify trace.

  Acceptance: Pass a supported collector-to-store-to-alert-to-page-to-incident-to-independent-recovery scenario with exact versions.

  Data/API: Qualification run manifest, timestamps, recipient/verification evidence and named review.

  Prerequisites: TEL-002, DET-004, PAG-010, OPS-001, INT-015, DEP-018

- [ ] **GOV-002 — Failure semantics and allowed conclusions** · partial · Pilot · effort L

  Build: Controlled lab assertions now distinguish replay, acceptance/delivery/engagement and numeric clear/assessment; live and comprehensive multi-failure outcome qualification remain incomplete.

  Acceptance: Define duplicate/reorder/disconnect/ambiguous delivery/partial recovery/dependency failure outcomes and pass them.

  Data/API: Failure contract/scenario versions, allowed-state assertions and evidence.

  Prerequisites: INT-015

- [ ] **GOV-003 — Deterministic CI fault and race tests** · partial · Pilot · effort L

  Build: Substantial tests exist; full simultaneous-failure/installed-path coverage remains incomplete.

  Acceptance: Inject deterministic component/worker failures and assert preserved authority, obligations and explicit uncertainty.

  Data/API: Scenario seeds, source/build identities, results and coverage/skip limits.

  Prerequisites: GOV-002

- [ ] **GOV-004 — Multi-node qualification chaos** · missing · Production · effort XL

  Build: No realistic multi-node partition/storage/simultaneous-failure qualification.

  Acceptance: Fail DB while dispatch runs and exercise network/storage/failover faults within isolated limits.

  Data/API: Qualification topology, fault timeline, workload and invariant evidence.

  Prerequisites: GOV-003, DEP-006

- [ ] **GOV-012 — Independent security assurance argument** · missing · Production · effort L

  Build: Threat model exists; independent mission/threat/assurance review remains open.

  Acceptance: Review declared claims against evidence and independent assessment without certification-style labels.

  Data/API: Mission/threat/claim-evidence argument, reviewer identity and findings decisions.

  Prerequisites: SEC-019, GOV-013

- [ ] **GOV-013 — Residual-risk register and release acceptance** · partial · Production · effort M

  Build: Templates exist; named acceptance/expiry and release decisions are absent.

  Acceptance: List outstanding risks with accountable acceptance, expiry and retest triggers for exact release scope.

  Data/API: Risk IDs, evidence, accountable decisions and release approval records.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **GOV-014 — Operator cognitive load and task acceptance** · missing · Production · effort L

  Build: No measured real-operator triage/response/recovery study.

  Acceptance: Measure task time/errors for declared workflows, conflicts/reconnects and uncertainty comprehension.

  Data/API: Task protocols, operator cohort, consent, measurements and acceptance review.

  Prerequisites: UI-014, GOV-001

- [ ] **GOV-015 — Operational staffing, training and ownership** · partial · Pilot · effort L

  Build: Workflow roles/templates exist; actual organizational coverage and accepted ownership remain unproven.

  Acceptance: Assign accountable owners, exercise handover/escalation and retain completed operator training evidence.

  Data/API: Named role acceptance, coverage/training records and operating procedure versions.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **GOV-016 — Exit-based roadmap and supported release control** · partial · Pilot · effort M

  Build: Roadmap/gates exist; accepted scope/owner/evidence transitions remain open.

  Acceptance: Tie release claims to passed exit criteria and exact BOM; retain unqualified scope and retest triggers.

  Data/API: Feature/gate statuses, scope/version manifests, evidence and accountable reviews.

  Prerequisites: GOV-013, DEP-018

### P1 — 126 tasks

#### A. Discovery, topology and asset intelligence

- [ ] **NET-001 — Active network discovery engine** · partial · v1 · effort XL

  Build: Independently approved bounded literal-IP/CIDR TCP and IPv4 ICMP scanning, explicit exclusions/rate limits, retained observations and reviewed inventory staging now exist. Disposable schema25 HTTPS/PostgreSQL checks cover TCP, approval/retry/adoption/RLS and preserved silence. Supported-estate ICMP, broader protocol/identity reconciliation and production acceptance remain open; see docs/reports/NETWORK-DISCOVERY-VERIFICATION.md.

  Acceptance: Scan an approved subnet, respect exclusions/rate limits and stage deduplicated candidates without automatic adoption.

  Data/API: Scan plans/jobs, destination scope, observed identity and review receipts.

  Prerequisites: NET-002, INTEG-013

- [ ] **NET-003 — ARP and MAC discovery** · partial · v1 · effort L

  Build: No protocol-derived ARP/MAC acquisition or endpoint reconciliation.

  Acceptance: Join approved ARP/FDB observations with aging and multi-interface ambiguity; stale entries cannot establish live presence.

  Data/API: Timestamped ARP/FDB observations, interface binding and identity candidates.

  Build note (19 November 2026): bounded acquisition IMPLEMENTED as NET-SNMP-001/002/003 (ADR-043; schema 34 `snmp_endpoint_observations`; per-table walks; `GET /snmp/runs/{id}/endpoints`; commits `4037743`, `7fd6bc8`). The reconciliation join (per-agent binding scope, aging, preserved multi-interface ambiguity; `backend/internal/endpoint` + `GET /snmp/endpoint-candidates` with `fresh_seconds` presence classification) and the identity-candidate routing into governed inventory review are IMPLEMENTED (commits `ec9f4f0`, `3fef3e5`, `ce01c93`, `9274cc6`; PRs #11-#13): stale entries cannot establish live presence and cannot import as positively observed; the explicit operator adoption contracts are untouched. Grouped endpoint views, estate qualification and device/production claims remain open.

  Prerequisites: NET-002, MON-002

- [ ] **NET-004 — LLDP and CDP neighbor discovery** · partial · v1 · effort L

  Screenshot observation (20 November 2026): the actual local Core network console returned HTTP 400 for `GET /topology/profiles` on Collectors & integrations, with “Supply bounded, exact typed neighbor evidence and a governed observer profile.” Captured in [the screenshot manifest](artifacts/dashboard-screenshots-20261120/manifest.json), not diagnosed or repaired. Follow-up implementation `NOT_STARTED`; verification `NOT_RUN` for cause/remediation; qualification `UNQUALIFIED`; blocker `NONE`. Next: inspect the read handler and frontend request contract, then reproduce with a bounded API regression before choosing a fix. Screenshot collection does not change NET-004 acceptance or prior implementation evidence.

  Build: Governed normalized neighbors and bounded Linux passive LLDP/CDP acquisition with stable observer-scoped rows, protected durable exact HTTPS delivery and current-authority denials are implemented. NET-TOPOLOGY-004 adds measured unsigned32 socket samples with explicit unknown/failure states and validated retained summaries. NET-SNMP-001/002 add bounded read-only SNMP/MIB remote LLDP neighbor acquisition (GET/GETNEXT/GETBULK only) and the approved plan/approve/run workflow with protected credential transport, admitting rows only through the governed topology pipeline. ARP/FDB/interface/cable/circuit/VLAN/dependency discovery, exhaustive network-loss/fleet operations, actual vendor/device estates and production qualification remain open. [Executed bounded evidence](docs/reports/TOPOLOGY-KERNEL-INTEGRATION.md).

  Acceptance: Reconcile reciprocal and one-sided neighbor evidence; preserve age and conflicts without inventing links.

  Data/API: Neighbor observations with protocol, chassis/port identities and freshness.

  Prerequisites: NET-002, MON-002

- [ ] **NET-005 — Physical and logical link mapping** · partial · v1 · effort L

  Build: Ports, circuits, VLANs and logical links lack native graph representation.

  Acceptance: Represent distinct physical/logical relationships with endpoints, provenance and conflicts.

  Data/API: Versioned interface/link/circuit entities and scoped graph queries.

  Build note (19 November 2026): M1 IMPLEMENTED (ADR-044; schema 35 `link_claims`): versioned cable/circuit claims with exactly two interface endpoints, mandatory provenance and verbatim clocks, with conflicts represented - disagreeing active claims surface each other on every read and only explicit retraction resolves a disagreement. Governed create/list/retract routes plus the LinkClaim contract. M2 IMPLEMENTED (scoped link graph, `GET /link-graph`): bounded traversal over active claims and retained observed neighbor rows with the two origins never merged. M2b IMPLEMENTED (schema 36 `interface_entities`): versioned governed interface inventory with rename under exact If-Match, mandatory provenance, and the same represented-conflicts semantics. M3 IMPLEMENTED (schema 37 `vlan_entities`): versioned VLAN membership entities - one row governs one logical relationship "VLAN <vlan_id> (1-4094, governed name) carried on one interface endpoint" without reusing cable/circuit kinds; rename/retract under exact If-Match; conflicts are active entities with the same vlan_id under a different governed name, always represented and never silently resolved. The scoped link graph now carries the third origin `vlan` with `vlan_membership` edges to native `vlan:<id>` representation nodes, keeping claims, observations and memberships unmerged. This closes the family's v1 scope; estate/production/device qualification remains open.

  Prerequisites: NET-004, NET-017

- [ ] **NET-008 — Automatic network topology** · partial · v1 · effort XL

  Build: Approved reported-neighbor graph generations, filters/list/detail/keyboard views, retained source/governance evidence and bounded passive producer integration are implemented. NET-TOPOLOGY-004 adds fresh-authorized Previous paging and bounded zoom/fit/reset with graph/list keyboard access. Complete ARP/FDB/interface/cable/circuit/VLAN/dependency discovery and commissioned automatic-topology acceptance remain open. [Current scope](docs/reports/TOPOLOGY-KERNEL-INTEGRATION.md).

  Acceptance: Build a reproducible graph from approved evidence; unknown links remain unknown and cycles are supported.

  Data/API: Topology reconciliation jobs, graph versions and node/edge evidence.

  Prerequisites: NET-003, NET-004, NET-005

- [ ] **NET-009 — Redundancy-aware topology and impact** · missing · v1 · effort XL

  Build: No path/redundancy evaluation for alternate links or HA members.

  Acceptance: Exercise alternate-path loss and total-path loss; single-link failure must not imply unavailable redundant service.

  Data/API: Path groups, failure domains and versioned reachability evaluation.

  Prerequisites: NET-008

- [ ] **NET-010 — VMware inventory and migrations** · partial · v1 · effort L

  Build: Generic inventory and vSphere metrics lack datastore/snapshot/HA/vMotion discovery.

  Acceptance: Track supported VM identity across host migration and retain datastore/cluster relationships and absent-source uncertainty.

  Data/API: vCenter resource bindings, lifecycle events and migration relationship history.

  Prerequisites: NET-011, MON-024

- [ ] **NET-011 — Native hypervisor resource discovery** · missing · v1 · effort XL

  Build: No resource-specific VM/host/cluster discovery producer.

  Acceptance: Discover a declared hypervisor estate and reconcile appearance, migration and disappearance with review.

  Data/API: Connector-specific resource snapshots mapped to stable source-neutral candidates.

  Prerequisites: NET-002, INTEG-001

- [ ] **NET-016 — NetBox and IPAM synchronization** · missing · v1 · effort L

  Build: No field-authority/conflict-aware NetBox adapter.

  Acceptance: Import and reconcile approved NetBox fields; retain conflicts and prevent bidirectional update loops.

  Data/API: External object/version mappings, field ownership and reviewed sync receipts.

  Prerequisites: NET-002, INTEG-003

- [ ] **NET-017 — Resource relationship and migration mapping** · partial · v1 · effort L

  Build: Reviewed service links exist; automatic resource relationship/migration inference is absent.

  Acceptance: Retain observed versus operator-confirmed relationships through resource migration.

  Data/API: Typed relationship provenance, validity intervals and reconciliation proposals.

  Prerequisites: NET-002

- [ ] **NET-019 — Network path analysis** · missing · v1 · effort L

  Build: No bounded diagnostic path model or route evidence.

  Acceptance: Compare approved route/path observations, alternate paths and unreachable/unknown hops.

  Data/API: Diagnostic plan/receipt and time-bound path evidence linked to topology.

  Prerequisites: NET-008, AUT-001

- [ ] **NET-021 — IP address management and conflict detection** · missing · v1 · effort L

  Build: No native prefix/address allocation, utilization or conflict engine.

  Acceptance: Reconcile declared allocation authority with observations and flag conflicting addresses without automatic reassignment.

  Data/API: Prefixes, addresses, allocation ownership, utilization and conflict evidence.

  Prerequisites: NET-002, NET-003

#### B/C. Infrastructure, host and protocol monitoring packs

- [ ] **MON-003 — SNMP traps and informs** · missing · v1 · effort L

  Build: No native trap/inform receiver, authentication or durable acknowledgment.

  Acceptance: Authenticate supported traps, persist before inform acknowledgment and deduplicate retransmissions.

  Data/API: Trap receiver identities, receipts, OID normalization and bounded replay state.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-004 — BGP monitoring** · missing · v1 · effort L

  Build: No peer/session/route profile and freshness semantics.

  Acceptance: Detect supported peer state changes and separate absent collection from confirmed session loss.

  Data/API: Peer identities, state observations, route counts and versioned rules.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-006 — VPN tunnel monitoring** · missing · v1 · effort L

  Build: No supported tunnel identity/state/traffic profiles.

  Acceptance: Distinguish administratively disabled, failed and unobserved tunnels on a declared platform.

  Data/API: Tunnel inventory, peer bindings and state/counter definitions.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-008 — ISP and circuit monitoring** · missing · v1 · effort L

  Build: No circuit/provider dependency and signal pack.

  Acceptance: Correlate declared circuit tests with carrier ownership; preserve unknown and redundant path states.

  Data/API: Circuit/provider/service bindings, checks and escalation contacts.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-011 — Load balancer and ADC monitoring** · missing · v1 · effort L

  Build: No virtual-service/pool/member/HA profiles.

  Acceptance: Detect member and pool failure with redundancy and independently probe service behavior.

  Data/API: Virtual service/pool/member links and state/probe evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-012 — Firewall HA monitoring** · missing · v1 · effort L

  Build: No supported firewall cluster/failover profile.

  Acceptance: Detect member failure and split/unknown HA state without inferring service recovery.

  Data/API: HA member roles, failover events and independent service probes.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-014 — SAN and storage monitoring** · missing · v1 · effort L

  Build: No array/volume/path/replication profiles.

  Acceptance: Exercise capacity, degraded paths and replication failures with retained unknown evidence.

  Data/API: Array/volume/path identities, units and redundancy mappings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-015 — Backup-job monitoring** · missing · v1 · effort L

  Build: No external backup job/last-success/restore-test adapter.

  Acceptance: Detect failed and missed backups; job success cannot substitute for restore verification.

  Data/API: Job schedules, completion receipts, freshness and independent restore evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-018 — Certificate expiry monitoring** · missing · v1 · effort M

  Build: Application TLS diagnostics do not provide estate-wide certificate inventory.

  Acceptance: Track supported certificate endpoints/chains and alert on approved expiry windows without bypassing TLS validation.

  Data/API: Certificate fingerprint, endpoint ownership, validity and renewal obligations.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-020 — Windows Server monitoring** · missing · v1 · effort L

  Build: No approved Windows service/hardware/counter profile.

  Acceptance: Qualify least-privilege collection and selected failure/recovery states on declared Windows versions.

  Data/API: Windows capability/permission profile, counters and service identities.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-021 — Hardware health and sensors** · missing · v1 · effort L

  Build: No qualified BMC/Redfish/IPMI hardware profile.

  Acceptance: Verify supported component/sensor failures and stale BMC data with secure transport.

  Data/API: Hardware component IDs, sensor units, BMC permissions and check mappings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-022 — Service and process monitoring** · partial · v1 · effort M

  Build: Generic checks lack supported process/service identities and restart semantics.

  Acceptance: Detect selected service/process failures and verify independent functional recovery.

  Data/API: Service/process identity, expected state, freshness and synthetic probe binding.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-024 — VMware metric monitoring** · partial · v1 · effort L

  Build: Basic vSphere templates lack full health, datastore and HA qualification.

  Acceptance: Qualify declared vCenter/ESXi permissions, resource mappings and fresh recovery evidence.

  Data/API: vSphere profile versions, selected counters and resource bindings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-029 — Database service monitoring** · missing · v1 · effort L

  Build: NOC PostgreSQL readiness does not monitor external database services.

  Acceptance: Qualify supported database connection, query, replication and capacity checks with scoped credentials.

  Data/API: Database/service profile, query allowlist, permissions and state checks.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-032 — Synthetic monitoring locations** · partial · v1 · effort L

  Build: HTTP/TCP templates lack qualified distributed locations and functional service assertions.

  Acceptance: Probe a declared service from approved locations; retain failed versus unavailable probes and independent recovery.

  Data/API: Probe/location identity, expected assertions and freshness/deadline evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-033 — DNS monitoring and analytics** · missing · v1 · effort M

  Build: No supported recursive/authoritative DNS health profile.

  Acceptance: Verify declared records/resolvers, latency and failure modes while distinguishing DNS from probe failure.

  Data/API: Resolver/zone/record checks and answer/time/failure evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-034 — DHCP monitoring** · missing · v1 · effort L

  Build: No scope/pool/lease allocation health profile.

  Acceptance: Detect exhausted pools and allocation failures on supported servers with privacy-safe lease evidence.

  Data/API: DHCP server/scope/pool identity, utilization and allocation checks.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-035 — NTP and clock synchronization monitoring** · missing · v1 · effort M

  Build: Local time configuration does not provide estate clock-drift monitoring.

  Acceptance: Detect drift/source loss with bounded uncertainty and trusted measurement references.

  Data/API: Clock/source identities, offset/jitter units and evidence confidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-036 — Disaster recovery site monitoring** · missing · v1 · effort L

  Build: No independent secondary-site readiness and dependency pack.

  Acceptance: Verify secondary services, replication and independent reachability without relying solely on the primary site.

  Data/API: DR site/dependency checks, replicated-data age and independent probe receipts.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-037 — Cisco vendor monitoring pack** · missing · v1 · effort L

  Build: No published tested Cisco model/firmware/OID/permission matrix.

  Acceptance: Qualify the selected Cisco device with breach, collection loss and recovery cases.

  Data/API: Immutable Cisco capabilities, supported versions and profile evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-038 — MikroTik vendor monitoring pack** · missing · v1 · effort L

  Build: No tested RouterOS/model monitoring pack.

  Acceptance: Qualify selected RouterOS interface/tunnel/resource checks and identity behavior.

  Data/API: MikroTik model/version/units/permission profile and test receipts.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-039 — Fortinet vendor monitoring pack** · missing · v1 · effort L

  Build: No tested FortiOS/model health/HA pack.

  Acceptance: Verify selected Fortinet HA/tunnel/resource failures and independently checked recovery.

  Data/API: Fortinet version/OID/API profile and HA/service bindings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-040 — Huawei vendor monitoring pack** · missing · v1 · effort L

  Build: No tested Huawei model/firmware pack.

  Acceptance: Verify selected Huawei interfaces/peers/resources and stale evidence semantics.

  Data/API: Huawei version/profile manifests and supported check evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-041 — Juniper vendor monitoring pack** · missing · v1 · effort L

  Build: No tested Junos/model pack.

  Acceptance: Qualify selected Juniper interfaces/routing/HA with failure and recovery traces.

  Data/API: Junos profile/version/permissions and check mappings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-042 — HPE hardware monitoring pack** · missing · v1 · effort L

  Build: No qualified HPE platform/sensor pack.

  Acceptance: Verify selected HPE management interfaces, sensor failures and recovery.

  Data/API: HPE model/firmware/sensor/permission manifest.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-043 — Dell hardware monitoring pack** · missing · v1 · effort L

  Build: No qualified Dell platform/sensor pack.

  Acceptance: Verify selected Dell management interfaces, sensor failures and recovery.

  Data/API: Dell model/firmware/sensor/permission manifest.

  Prerequisites: TEL-001, MON-044

#### D. Collectors, telemetry and data reliability

- [ ] **TEL-008 — Collector configuration canary and rollback** · missing · v1 · effort L

  Build: No central staged rollout/health gate/automatic bounded rollback.

  Acceptance: Deploy exact config to a canary, stop on defined failures and restore the prior approved config.

  Data/API: Rollout cohorts, immutable config artifacts, health gates and rollback receipts.

  Prerequisites: TEL-001, TEL-007

- [ ] **TEL-009 — Log ingestion and search** · missing · v1 · effort XL

  Build: No dedicated durable log pipeline, store or investigation API.

  Acceptance: Persist approved logs with bounded retention/search, scope isolation and explicit ingestion loss.

  Data/API: Log schemas/receipts, selected store, index budgets and authorized search APIs.

  Prerequisites: TEL-004, TEL-005, TEL-006, INTEG-013

- [ ] **TEL-010 — Syslog ingestion** · missing · v1 · effort L

  Build: No syslog listener/parser/durable receipt path.

  Acceptance: Normalize supported syslog transport formats and declare UDP loss or durable TLS acknowledgment limits.

  Data/API: Sender/transport identity, parser versions and durable log receipts.

  Prerequisites: TEL-009

- [ ] **TEL-011 — Network flow ingestion and analysis** · missing · v1 · effort XL

  Build: No exporter/template/flow pipeline or top-talker investigation.

  Acceptance: Ingest declared flow protocols with sampling/template-loss semantics and bounded query budgets.

  Data/API: Exporter/template state, flow records, sampling metadata and retention/query contracts.

  Prerequisites: TEL-004, TEL-005, TEL-006

- [ ] **TEL-013 — NetFlow adapter** · missing · v1 · effort L

  Build: No version-qualified NetFlow parser/exporter lifecycle.

  Acceptance: Replay supported NetFlow versions, missing templates and exporter resets without fabricated traffic totals.

  Data/API: NetFlow exporter/version/template/sequence state and ingestion receipts.

  Prerequisites: TEL-011

- [ ] **TEL-014 — sFlow adapter** · missing · v1 · effort L

  Build: No sampled counter/packet ingestion or scaling semantics.

  Acceptance: Decode declared sFlow versions and report sampling uncertainty and sequence gaps.

  Data/API: sFlow agent identity, sample rates, sequence state and normalized records.

  Prerequisites: TEL-011

- [ ] **TEL-015 — IPFIX adapter** · missing · v1 · effort L

  Build: No IPFIX template/enterprise-field handling.

  Acceptance: Handle template expiry, unknown fields and restarts with explicit undecodable/lost evidence.

  Data/API: Observation domains, template versions and field mappings.

  Prerequisites: TEL-011

- [ ] **TEL-019 — Collector upgrade lifecycle** · missing · v1 · effort L

  Build: No staged binary/plugin compatibility upgrade controller.

  Acceptance: Upgrade a declared canary and roll back on health loss with exact artifact identity.

  Data/API: Collector artifact/version compatibility, rollout cohorts and rollback receipts.

  Prerequisites: TEL-008, SEC-018

- [ ] **TEL-023 — osquery endpoint inventory and posture telemetry** · partial · v1 · effort L

  Build: The evidence contract, host-state projection, signed agent transport, agent binary and interval scheduling are implemented (schema 41 `osquery_packs`/`osquery_hosts`/`osquery_runs`/`osquery_agent_keys`/`osquery_agent_receipts`, fourteen governed routes, a differential projection over the verbatim source clock, Ed25519-signed host submissions with contiguous-sequence and single-use-nonce replay protection, and `cmd/noc-osquery-agent` which executes the declared revision, honours per-query intervals and signs each capture). A release/packaging path (`make agent`, `deployment/noc-osquery-agent.service`, `generate-key`) is in place; installed evidence from a real host running real osqueryi remains open.

  Build note (17 November 2026): M1 IMPLEMENTED - immutable reviewed pack revisions (1-32 read-only statements with declared columns, intervals and freshness windows; a new revision must name its predecessor and keep the query ids, and definitions are immutable at the SQL fence), deliberate exact host enrollments (unique `host_key`, immutable identity, revocation terminal, never deleted), and append-only runs bound to the exact revision and definition hash. Four states stay distinct and are served by `GET /osquery/hosts/{id}/posture`: `value` (rows with schema-clean columns, the only "answered" observation), `missing` (the query ran and matched nothing), `error` (the query failed) and `absent` (the revision asked but the host did not report) - none of which establishes that a host lacks a fact. Freshness and expiry derive from the verbatim finish clock and the declared window; a future clock is never fresh. Column drift names `missing:<column>`/`undeclared:<column>` and is never silently reshaped. A host that never reported is `never_reported`, never healthy. Remaining: installed evidence from a real host. Both binaries expose `selftest` (digest-sealed, fixed-scope local-path record) and `docs/INSTALLED_EVIDENCE.md` is the runbook that pairs it with the server's own answers to produce real installed evidence.

  Build note (17 November 2026): M3 agent IMPLEMENTED - `cmd/noc-osquery-agent` executes the declared revision against the reviewed `osqueryi`, honours each query's declared interval, and signs every capture. The submission route now authenticates the agent rather than an operator: a headless agent has no session or CSRF token, and giving it an operator credential would be worse than the problem, so the route resolves its own authority from TLS 1.3 plus the signed envelope (the same shape the Sentinel agent uses) and refuses plain HTTP before evaluating any proof. The agent is deliberately dumb - it never decides what is fresh, true or absent. Three failure modes stay distinct: an unrunnable binary reports `error` for every declared query (never `missing`, which would claim the host was examined and had nothing), no rows reports `missing`, and an undeliverable capture exits non-zero and writes nothing so a supervisor sees it rather than it becoming an unexplained gap. Every declared query appears in every capture, so a query the agent did not run is `error` with a reason rather than absent. The agent validates against the platform's own revision validator, refuses group/world-readable config or key files, and stops on a failed submission instead of skipping a sequence (a skip is exactly the gap the server refuses). Verified end to end through a real TLS 1.3 listener with no session and no CSRF token, including projection read-back and replay refusal.

  Build note (17 November 2026): M3 IMPLEMENTED (transport half) - Ed25519-signed agent submissions. The signature covers every field the server acts on (host, key id, pack id/revision/hash, sequence, nonce, both clocks, payload digest), encoded as a length-prefixed field list rather than JSON, so a captured submission can be re-targeted at neither another host nor another revision. Sequence must be exactly the next one and the nonce unused installation-wide: a gap is refused rather than skipped, because accepting 3 after 1 would erase the collection gap. Expiry is a hard bound and a future-dated envelope is refused. Schema 41 adds `osquery_agent_keys` (public half and fingerprint only, identity immutable, retirement terminal, one key id never rebound to different bytes) and `osquery_agent_receipts` (append-only, unique `(host,key,sequence)` and unique nonce), so replay protection is a database guarantee rather than per-process memory. Four routes (`POST /osquery/agent/keys`, retire, `GET`/`POST /osquery/agent/submissions`); a key never creates a host, one public key authorizes exactly one host, a retired key refuses in-flight submissions, rotation starts a new sequence at 1, and a revoked host cannot submit through a key that outlived it. Every refusal returns the same error, because distinguishing them hands an attacker an oracle. A real defect was found by the tests: the endpoint checked only `sequence > last`, so 3 was accepted after 1 and the gap vanished - contiguity is now enforced before the run is stored. agentproof 6/6, platform agent workflow 1/1, migration chain live through 41, eleven fence behaviours confirmed, contract 282 schemas/233 paths/268 operations.

  Build note (17 November 2026): M2 IMPLEMENTED - differential/removal semantics and the host-state projection. A query may declare a `key` (one of its own columns); results carry `key`/`key_ready`. Two snapshots are compared only when both are comparable - state `value`, no column drift, not truncated, declared key present and unique - otherwise the pair is `unknown` with an explicit reason (`no_comparable_earlier_snapshot`, `incomparable_state`, `column_drift`, `truncated_snapshot`, `no_declared_key`, `duplicate_key`) and zero adds or removals. A differential therefore states `added`, `removed`, `changed` (with before/after) and `unchanged` between two clocks, and its own limitation text says a removal is when a key stopped appearing, not when it disappeared. `GET /osquery/hosts/{id}/state?pack_id=<revision>&fresh_seconds=60..86400` projects one host for an exact pack revision: history is ordered by the verbatim source `finished_at` and never by arrival, so a late-delivered older run can never overwrite a newer one; the newest observation wins even when it is an error, with no fallback to an older clean answer. Each query keeps its own `state`, `answered`, `observed_at`, `expires_at`, `fresh`, `stale`, `row_count` and `drift`, absent queries are listed in `absent_queries` and never dropped, and a host that never reported has every declared question absent with no observation clock. Every differential carries the same refusal: it is a difference between snapshots, never evidence that a host lacks or acquires a fact, and never an incident or availability verdict.

  Acceptance: Collect declared osquery queries from enrolled hosts into scope-isolated, provenance-carrying records with explicit result freshness, schema/column drift and collection-loss evidence; never treat a missing row as proof that a host lacks a fact.

  Data/API: Query packs with immutable revisions, host enrollment identity, per-run receipts, result schemas and per-query freshness/absence state.

  Prerequisites: INTEG-013, TEL-004, SEC-018

- [ ] **TEL-024 — Zeek network session metadata integration** · partial · v1 · effort L

  Build: A pinned offline Zeek 9.0.1 pilot extracts allowlisted connection/DNS/TLS/notice metadata and the application accepts `zeek` sources with validated profiles, bounded metadata projection and network source/finding routes. Sensor governance and periodic in-progress observation exist (schema 40 `zeek_sensors`/`zeek_runs`/`zeek_observations`, eleven governed routes, namespaced session keys, measured-or-unknown loss, epoch-ordered incremental observations with a fold that counts a re-reported open session once and refuses to read omission as closure); enrollment transport and signed capture submission exist (schema 42 `zeek_sensor_keys`/`zeek_sensor_receipts`, five governed routes); cross-sensor correlation exists (`GET /zeek/correlation` over retained evidence, five-tuple grouping, no bare UID, exclusions named); a sensor-side capture agent (`cmd/noc-zeek-sensor`) reads the reviewed deployment's own records, enforces its declared visibility and reports every exclusion; installed evidence from a real deployment remains open (the sensor exposes `selftest` and `docs/INSTALLED_EVIDENCE.md` documents the pairing).

  Build note (17 November 2026): M1 IMPLEMENTED - deliberately enrolled sensors with an immutable reviewed script set (name/version/digest only, never bodies) and declared visibility paths, retired explicitly and never deleted; immutable per-analysis-run receipts bound to the sensor's deployment, engine version and script-set hash with the exact capture window. Loss is either measured (exact counters, integer per-mille and capture lag) or explicitly unknown with no counters at all - a run with unmeasurable loss is `unknown_loss`, never complete - and coverage reports measured versus unknown runs, worst measured loss/lag, the visible window and staleness. A receipt cannot run a different script set or widen its own visibility, and one run key per sensor keeps a replayed capture from colliding with the original analysis. Sessions are named only through `GET /zeek/session-keys` (deployment, sensor, run and UID together); a bare UID is refused because a Zeek UID is unique only inside one run. Remaining: live sensor capture, cross-sensor correlation and installed evidence.

  Build note (17 November 2026): M2 IMPLEMENTED - periodic incremental in-progress observations. Schema 40 adds append-only `zeek_observations`: one `live` or `final` epoch per sensor and run, ordered by a sensor-assigned epoch and never by a wall clock, immutable and undeletable, with fences that refuse a duplicate epoch, a live epoch after the final one, a second final epoch, and a final epoch at or below an existing one. `POST`/`GET /zeek/runs/{id}/observations` retain and list the stream; an epoch must match its receipt's sensor key, run key and exact capture window, and the sensor must still be enrolled, so retirement is terminal for the whole evidence stream. `GET /zeek/runs/{id}/projection` folds the stream: counters inside an observation are cumulative for the session since it was first seen, so a re-sighted open session contributes a delta and is counted once (a three-epoch window summing every report would show 1150/12 bytes/packets where the honest total is 750/10). A decreasing counter, a repeated `first`, a `terminal` with no prior sighting and a closed session that reappears are continuity breaks - named per key, excluded from the fold, never summed across. A session missing from a later observation is `unreported`, never closed: only a terminal sighting inside the observed window ends a session, and unreported sessions and unreported sightings are counted separately. A truncated observation is retained but excluded from every fold. An `in_progress` run reports no observed window end, a final epoch closes it exactly once, and a run with no observation is `unobserved` with a null session count - never an idle window with zero sessions. One real defect was found by probing the migration against PostgreSQL 17.11: a `STORED` generated column is still NULL inside a `BEFORE INSERT` trigger, so a fence reading `NEW.epoch` compared against NULL and silently allowed an out-of-order final epoch; the fence now reads `NEW.data->>'epoch'`. Package 11/11, platform workflow 2/2, migration chain live through 40, eight fence behaviours confirmed.

  Build note (17 November 2026): M3 IMPLEMENTED - signed sensor transport. Schema 42 adds `zeek_sensor_keys` (one Ed25519 public key per enrolled sensor, public half and fingerprint only so no database read can forge a capture, immutable identity, terminal retirement, unique per sensor) and `zeek_sensor_receipts` (append-only, unique per sensor/key/sequence and unique per nonce workspace-wide). The submission route authenticates the sensor rather than an operator: an unattended sensor has no cookie and must never be handed an engineer credential, so the route resolves its own authority from TLS 1.3 at the edge plus the envelope's signature, and refuses plain HTTP before evaluating any proof. `agentproof` now carries a signed `Domain` and a per-domain wire format, so an osquery envelope can never be read as a sensor capture even when one host legitimately holds both keys, and an unknown domain is refused rather than defaulted. The envelope's signed "pack" fields carry the sensor's deployment and its script-set revision and hash (the revision derived from the digest), which is exactly what a sensor must not be able to change about itself mid-run. A run and its opening observation are retained in one transaction: a receipt for a run whose sessions were never stored would be evidence of nothing, and a later epoch arriving in the same envelope would claim history the platform never received, so both are refused. Sequence and nonce governance is unchanged - contiguous per key, a gap refused rather than skipped, one nonce workspace-wide, retirement terminal, revocation not outlived by a key, and every proof failure returned as the same error so the route is not an oracle for enrolled identities. A sensor gains no operator authority by holding a key: the signed route can only submit evidence, never enroll, retire or read. The run and observation storage was extracted into shared `zeekStoreRun`/`zeekStoreObservationRow` functions so the operator and signed routes cannot drift in what they retain. Verified end to end over a real TLS 1.3 listener with no session and no CSRF token, including replay, sequence-gap, cross-domain and plain-HTTP refusals. Two genuine defects were found and fixed: migration 42 initially shipped without the ledger insert and migration-set guard bridge (which broke runtime admission on a fresh database), and `CheckpointSupported` did not list the newly non-current version 41.

  Build note (17 November 2026): M4 IMPLEMENTED - cross-sensor correlation. `zeekintel.Correlate` and `GET /zeek/correlation` answer what the platform actually observed, across the sensors that reported, optionally narrowed by deployment and an overlapping capture window; schema is unchanged because correlation reads retained evidence and stores nothing new, so it cannot become a second source of truth. Flows are grouped by five-tuple and never by Zeek UID: a UID is unique only inside one analysis run and changes on replay, so sightings are named by their namespaced keys and a bare UID never identifies a flow. Each flow states how many distinct sensors saw it and how many sightings there were, so a one-sensor sighting stays visible as one sighting, is not promoted to a correlation and is never suppressed; an empty window is an empty answer, never coverage of zero traffic. A disagreement about closure is reported as conflicted with an open count rather than resolved, because one sensor ending a session does not close it as another sensor saw it. Truncated observations are excluded - a known-incomplete session list would understate how many sensors saw a flow - and every exclusion is named with a reason rather than silently dropped. Cross-deployment answers are flagged, because two segments are not guaranteed to share a clock or a vantage point, and a half-specified or backwards window is refused rather than guessed. Two defects were found and fixed while probing: Correlate accepted sensor identities no enrollment could produce (it relied on the permissive SessionKey instead of the enrollment-shape check), and the route read deployment from the observation row instead of the run, which silently excluded every sighting.

  Build note (17 November 2026): M5 IMPLEMENTED - the sensor agent. `cmd/noc-zeek-sensor` reads the connection records a Zeek deployment already wrote and submits one signed observation; it never runs Zeek, decodes packets or interprets records, because the reviewed script set produced them and the platform decides what they mean (an agent able to run Zeek could change what the script set produced, and an agent able to sniff could see more than its enrollment declared). The unit runs unprivileged with an empty capability set and the log directory read-only. Capture rules mirror the osquery agent's: only in-window records are evidence, a repeated UID inside one window is one session with cumulative counters and a decreasing counter is a continuity break excluded rather than summed, Zeek's "-" is unavailable and never read as zero, every exclusion is counted by reason with the observation marked truncated (and the platform then excludes a truncated observation from correlation), loss is always unknown because a file-reading sensor did not see the interface, and a missing log is an error rather than an empty observation. Key handling was extracted into agentproof.WriteNewKey/LoadKeyFile so the two agent binaries cannot disagree about what an acceptable key file is.

  Acceptance: Enroll one declared passive sensor through the approved source/profile contract and carry its session metadata end to end with explicit visibility limits, per-run UID namespacing, incremental-versus-cumulative periodic observations, bounded query budgets and declared loss/lag; correlate only with visible evidence and never infer coverage from silence.

  Data/API: Sensor/discovery identity with script-set revisions and digests, per-run session keys, periodic incremental observations, loss/lag receipts, correlation windows and visibility/coverage declarations.

  Prerequisites: TEL-009, INTEG-001, INTEG-013

#### E1. Deterministic detection and alert policy

- [ ] **DET-007 — Rate-of-change detection** · missing · v1 · effort M

  Build: No approved rate-of-change rule semantics.

  Acceptance: Evaluate slope using declared sampling/timestamp rules; gaps and resets remain unknown.

  Data/API: Versioned derivative rule, units/time horizon and contributing samples.

  Prerequisites: TEL-002, DET-004

- [ ] **DET-008 — Counter-rate calculations** · missing · v1 · effort M

  Build: No qualified wrap/reset/discontinuity rate evaluator.

  Acceptance: Handle declared widths, resets and missed intervals without false traffic spikes.

  Data/API: Counter width/reset metadata, discontinuity marker and rate evidence.

  Prerequisites: TEL-002, MON-002

- [ ] **DET-009 — Compound and enum conditions** · missing · v1 · effort L

  Build: No versioned multi-signal Boolean/enum condition evaluator.

  Acceptance: Evaluate approved compounds with explicit three-valued unknown semantics and timing windows.

  Data/API: Expression schema, operand provenance and deterministic evaluation history.

  Prerequisites: DET-004, DET-006

- [ ] **DET-011 — Explainable suppression and maintenance** · partial · v1 · effort L

  Build: Maintenance/source policy foundations lack complete explainable event suppression.

  Acceptance: Show exact scope/reason/expiry and retained evidence for each suppression; unknown dependencies cannot hide faults.

  Data/API: Suppression decisions, policy/version/window and operator review.

  Prerequisites: OPS-006, DET-003

#### E2/F. Correlation, service intelligence and SLOs

- [ ] **INT-001 — Cross-device event correlation** · missing · v1 · effort XL

  Build: No bounded multi-resource correlation engine.

  Acceptance: Group declared related faults with retained members, reasons and uncertainty; unrelated critical faults remain visible.

  Data/API: Correlation policies/groups, member occurrence IDs and explainable decisions.

  Prerequisites: DET-002, NET-017

- [ ] **INT-003 — Dependency-based correlation** · missing · v1 · effort XL

  Build: No qualified dependency evaluator for grouping/suppression.

  Acceptance: Use a versioned verified dependency graph; stale or unverified edges cannot justify hiding failures.

  Data/API: Dependency graph versions, propagation rules and evidence-bound correlation decisions.

  Prerequisites: INT-001, INT-005

- [ ] **INT-004 — Root-cause analysis** · missing · v1 · effort XL

  Build: No evidence-based causal hypothesis evaluation.

  Acceptance: Evaluate declared fault cases and distinguish candidate cause from independently confirmed cause.

  Data/API: Causal hypotheses, supporting/contradicting evidence and confidence/review records.

  Prerequisites: INT-003, INT-015

- [ ] **INT-005 — Service dependency intelligence** · partial · v1 · effort XL

  Build: Manual links exist; functional dependencies, redundancy and automatic service state evaluation are absent.

  Acceptance: Evaluate supported AND/OR dependencies, cycles and unknown inputs without false service restoration.

  Data/API: Typed dependency rules, graph versions and service evaluation evidence.

  Prerequisites: INT-002, NET-009

- [ ] **INT-008 — Service impact assessment** · partial · v1 · effort L

  Build: Recorded operator impact exists; automated validated dependency impact is absent.

  Acceptance: Show separate observed, inferred and operator-confirmed impact with graph/version provenance.

  Data/API: Existing incident assessment plus computed impact snapshots and provenance.

  Prerequisites: INT-005, INT-015

- [ ] **INT-009 — Service availability interval engine** · missing · v1 · effort XL

  Build: No authoritative service interval/unknown/exclusion calculation.

  Acceptance: Rebuild availability from immutable evidence and represent no-data, degraded and unverified intervals explicitly.

  Data/API: Service interval ledger, evaluation policy and exclusion/provenance records.

  Prerequisites: INT-005, TEL-007, INT-015

- [ ] **INT-010 — SLI and SLO definitions** · missing · v1 · effort L

  Build: No governed service objective, denominator or window entities.

  Acceptance: Version approved objectives and compute SLIs with documented missing-data/exclusion rules.

  Data/API: SLI formulas, SLO versions, windows and eligible interval references.

  Prerequisites: INT-009

- [ ] **INT-011 — Error-budget calculation** · missing · v1 · effort L

  Build: No trusted budget consumption calculation.

  Acceptance: Recompute a declared objective's budget from exact eligible intervals and retain policy changes.

  Data/API: Budget periods, consumption entries, exclusions and calculation versions.

  Prerequisites: INT-010

- [ ] **INT-012 — Error-budget burn-rate alerts** · missing · v1 · effort L

  Build: No multi-window burn-rate detection or response contract.

  Acceptance: Trigger declared multi-window burn alerts with deterministic restart and unknown-input behavior.

  Data/API: Burn-rule versions, window evidence and linked alert occurrences.

  Prerequisites: INT-011, DET-005

- [ ] **INT-013 — Historical SLA and service-level intelligence** · partial · v1 · effort XL

  Build: Incident metadata reports do not establish contractual availability or SLA compliance.

  Acceptance: Calculate an approved service contract using qualified intervals and explicitly report unverifiable periods.

  Data/API: SLA contract versions, eligibility/exclusions, interval references and compliance results.

  Prerequisites: INT-009, INT-010

- [ ] **INT-014 — Maintenance impact simulation** · missing · v1 · effort L

  Build: No governed dependency simulation of proposed maintenance.

  Acceptance: Simulate exact graph/version and outage scope without side effects; disclose unsupported/unknown dependencies.

  Data/API: Simulation plans, input graph snapshots and impact result artifacts.

  Prerequisites: INT-005, OPS-007

#### F. Incident, problem, change and NOC workflows

- [ ] **OPS-007 — Native change-management lifecycle** · missing · v1 · effort L

  Build: Maintenance records are not governed native changes.

  Acceptance: Track proposed, approved, executed, validated and reviewed changes with exact implementation/backout artifacts.

  Data/API: Change entities, artifact versions, lifecycle transitions and review receipts.

  Prerequisites: OPS-001, OPS-006

- [ ] **OPS-008 — Change approval workflow** · missing · v1 · effort M

  Build: No independent approval tied to exact change scope/artifacts.

  Acceptance: Reject self/stale/unauthorized approval and invalidate approval when scoped content changes.

  Data/API: Change approval versions, separation-of-duty and expiry state.

  Prerequisites: OPS-007, SEC-025

- [ ] **OPS-009 — Change scheduling** · missing · v1 · effort M

  Build: No governed change calendar and execution windows.

  Acceptance: Schedule exact approved changes with timezone and maintenance coordination; execution outside authority is rejected.

  Data/API: Change schedule occurrences, windows and maintenance bindings.

  Prerequisites: OPS-008

- [ ] **OPS-010 — Change risk assessment** · missing · v1 · effort L

  Build: No evidence-backed risk assessment or review policy.

  Acceptance: Assess approved scope against dependencies and backout evidence while exposing unknowns.

  Data/API: Versioned risk assessments, evidence, policy and review decisions.

  Prerequisites: OPS-008, INT-005

#### G. Network configuration management

- [ ] **CFG-001 — Network configuration acquisition engine** · missing · v1 · effort XL

  Build: No supported device configuration collector or protected repository.

  Acceptance: Acquire an approved device configuration with exact target/artifact identity and protected secret handling.

  Data/API: Device acquisition jobs, protected artifact references and provenance manifests.

  Prerequisites: INTEG-013, SEC-006

- [ ] **CFG-002 — Versioned configuration repository and snapshots** · missing · v1 · effort L

  Build: No immutable device configuration versions or snapshot retention.

  Acceptance: Retain exact immutable snapshots with source/time/hash and scoped encrypted access.

  Data/API: Configuration versions, encrypted objects, manifests and retention/hold mappings.

  Prerequisites: CFG-001, SEC-012

- [ ] **CFG-003 — Configuration comparison and diff** · missing · v1 · effort M

  Build: No structured or redacted configuration comparison.

  Acceptance: Compare exact device versions and redact secrets before display/export while retaining protected originals.

  Data/API: Redacted diff artifacts, parser versions and source configuration references.

  Prerequisites: CFG-002, CFG-011

- [ ] **CFG-004 — Configuration drift detection** · missing · v1 · effort L

  Build: Inventory drift does not compare device configuration against approved baseline.

  Acceptance: Detect semantic drift against exact approved baseline and retain unknown acquisition outcomes.

  Data/API: Baseline versions, normalized configuration evidence and drift occurrences.

  Prerequisites: CFG-003

- [ ] **CFG-005 — Change attribution and history** · missing · v1 · effort M

  Build: No device change provenance/actor linkage.

  Acceptance: Distinguish observed change from confirmed actor attribution and link authorized change receipts.

  Data/API: Change history, device/artifact versions and actor/evidence provenance.

  Prerequisites: CFG-002, OPS-007

- [ ] **CFG-006 — Approved configuration deployment** · missing · v1 · effort XL

  Build: No governed device write adapter or execution gateway.

  Acceptance: Execute only exact approved device/artifact under current authority and fencing; retain partial/unknown outcomes.

  Data/API: Deployment approvals, execution receipts, fencing and pre/post artifact hashes.

  Prerequisites: AUT-001, AUT-002, AUT-005, CFG-010

- [ ] **CFG-008 — Configuration backup scheduling** · missing · v1 · effort M

  Build: No scheduled device collection with missed-backup alarms.

  Acceptance: Run bounded backups for declared devices and track missed/failed/unknown acquisition separately.

  Data/API: Device backup schedules, due obligations and acquisition receipts.

  Prerequisites: CFG-001, OPS-014

- [ ] **CFG-009 — Configuration restoration** · missing · v1 · effort XL

  Build: No reviewed device restore or independently checked functional outcome.

  Acceptance: Restore an exact protected backup on a qualification device and verify service behavior before claiming recovery.

  Data/API: Restore plan/approval/artifact/fencing and independent verification receipts.

  Prerequisites: CFG-002, AUT-001, CFG-010, CFG-012

- [ ] **CFG-010 — Pre-change and post-change validation** · missing · v1 · effort L

  Build: No declared device/service pre/post validation contract.

  Acceptance: Preserve baseline tests, execute approved change and keep success unverified if health checks fail.

  Data/API: Versioned validation plans, observations and approval-bound result records.

  Prerequisites: MON-032, OPS-008

- [ ] **CFG-011 — Configuration secret redaction** · missing · v1 · effort M

  Build: No protected configuration parser/redaction policy.

  Acceptance: Verify declared secret patterns cannot appear in diffs, logs or exports while authorized restore retains originals.

  Data/API: Redaction policy/parser versions and protected/unprotected artifact separation.

  Prerequisites: CFG-001, SEC-006

- [ ] **CFG-012 — Rollback verification** · missing · v1 · effort L

  Build: No exact prior-state rollback execution and independent service validation.

  Acceptance: Force a partial deployment, roll back approved prior configuration and verify dependencies before release.

  Data/API: Backout artifacts, execution/unknown receipts and independent validation evidence.

  Prerequisites: CFG-002, AUT-001, CFG-010

#### H. Diagnostics, automation and local AI

- [ ] **AUT-001 — Privileged execution gateway** · missing · v1 · effort XL

  Build: No isolated remote execution service with enforceable target/action authority.

  Acceptance: Reject arbitrary destinations/actions, stale approvals and expired fencing; preserve partial or unknown side effects.

  Data/API: Gateway action/target approvals, stable execution IDs, leases and receipts.

  Prerequisites: SEC-001, SEC-006

- [ ] **AUT-002 — Vault-backed credential retrieval** · missing · v1 · effort L

  Build: Environment/local secret references do not provide governed per-action vault retrieval.

  Acceptance: Retrieve least-privilege credentials only for an authorized action and revoke access after expiry.

  Data/API: Credential references, vault policy/lease bindings and redacted access receipts.

  Prerequisites: SEC-006, AUT-001

- [ ] **AUT-003 — SSH device diagnostics** · missing · v1 · effort L

  Build: No approved device SSH command adapter.

  Acceptance: Run only approved read-only commands against pinned target identity with bounded output/time.

  Data/API: Command allowlists, host-key bindings, session plans and redacted results.

  Prerequisites: AUT-001, AUT-002

- [ ] **AUT-004 — Audited device sessions** · missing · v1 · effort L

  Build: No device session transcript/custody lifecycle.

  Acceptance: Record authorized command/output provenance and protect secrets with retained session audit.

  Data/API: Session IDs, target/actor authority, transcript artifacts and retention controls.

  Prerequisites: AUT-003, SEC-012

- [ ] **AUT-005 — Approved remote commands** · missing · v1 · effort L

  Build: No immutable approved remote action definition.

  Acceptance: Bind approval to exact command/artifact/target and reject replay under revoked authority.

  Data/API: Action definitions, approval versions, execution IDs and idempotency receipts.

  Prerequisites: AUT-001, SEC-025

- [ ] **AUT-006 — Execution isolation and containment** · missing · v1 · effort XL

  Build: No remote execution sandbox, resource bounds or containment.

  Acceptance: Contain a runaway action with defined CPU/output/network limits and verified cancellation semantics.

  Data/API: Execution policies, resource limits, cancellation/fencing and containment receipts.

  Prerequisites: AUT-001

- [ ] **AUT-007 — Execution timeout and stale-holder fencing** · missing · v1 · effort L

  Build: No downstream device operation authority/fencing enforcement.

  Acceptance: Expire a lease mid-action; the stale executor cannot initiate another authorized effect.

  Data/API: Monotonic deadlines, fencing tokens and gateway-enforced operation receipts.

  Prerequisites: AUT-001, GOV-008

#### I. Paging, on-call and stakeholder delivery

- [ ] **PAG-013 — Telegram integration** · missing · v1 · effort M

  Build: No declared native or gateway-owned Telegram connector qualification.

  Acceptance: Verify scoped chat destinations, receipt limits and fallback when Telegram is unavailable.

  Data/API: Channel capability/config approvals and destination/delivery mappings.

  Prerequisites: INTEG-001, PAG-007

- [ ] **PAG-014 — Microsoft Teams integration** · missing · v1 · effort M

  Build: No declared native or gateway-owned Teams connector qualification.

  Acceptance: Verify approved Teams destinations, authenticated acknowledgment and uncertain delivery behavior.

  Data/API: Teams adapter capability, secret references and authenticated receipt mappings.

  Prerequisites: INTEG-001, PAG-007

- [ ] **PAG-015 — Slack integration** · missing · v1 · effort M

  Build: No declared native or gateway-owned Slack connector qualification.

  Acceptance: Verify approved Slack destinations and acknowledgment identity without equating HTTP acceptance with engagement.

  Data/API: Slack adapter capability/destination scopes and delivery/engagement receipts.

  Prerequisites: INTEG-001, PAG-007

- [ ] **PAG-018 — Actual stakeholder communication delivery** · missing · v1 · effort L

  Build: Internal issued-update records do not deliver to stakeholder recipients.

  Acceptance: Send an exact reviewed update to authorized recipients and retain delivery uncertainty and retry history.

  Data/API: Stakeholder directory, reviewed publication/delivery jobs and receipts.

  Prerequisites: OPS-004, INTEG-005

#### J. Operator console and portals

- [ ] **UI-006 — Personal browser-local saved views** · partial · v1 · effort M

  Build: Local views exist; governed account-side synchronization is absent.

  Acceptance: Restore exact supported query/layout state without granting access across accounts/workspaces.

  Data/API: Existing browser view schema plus versioned account-side preference APIs.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **UI-007 — Shared saved views** · missing · v1 · effort M

  Build: No governed workspace view sharing and version lifecycle.

  Acceptance: Share exact view definitions with current authority and handle stale/conflicting edits.

  Data/API: Workspace view/version/owner/access records and reauthorized read/write APIs.

  Prerequisites: UI-006, SEC-001

- [ ] **UI-008 — Custom dashboards** · missing · v1 · effort L

  Build: No approved dashboard definitions or bounded cross-panel queries.

  Acceptance: Create scoped dashboards with independently bounded queries and explicit stale/no-data states.

  Data/API: Dashboard/layout definitions, widget query bindings and access policy.

  Prerequisites: UI-009, UI-007

- [ ] **UI-009 — Dashboard widget framework** · missing · v1 · effort L

  Build: No supported custom widget schema/capability lifecycle.

  Acceptance: Render approved widgets with bounded inputs and accessible unknown/error presentation.

  Data/API: Widget capability/schema versions, bindings and query budgets.

  Prerequisites: INTEG-007

- [ ] **UI-010 — Wallboard mode** · partial · v1 · effort M

  Build: Fixed scoped operations wallboard now handles freshness, access/session failures, fullscreen and focus restoration. Governed dashboard definitions and dedicated scoped display sessions remain missing; installed wall-display acceptance is unqualified. See [DASH-UI-001](docs/reports/DASHBOARD-UI-UX-AUDIT.md).

  Acceptance: Show approved service/queue state on a wall display and visibly signal stale or revoked sessions.

  Data/API: Wallboard definition, refresh policy and scoped display session controls.

  Prerequisites: UI-008, SEC-005

- [ ] **UI-011 — Responsive mobile operator experience** · partial · v1 · effort L

  Build: Responsive foundations exist; dedicated poor-link/touch workflow remains unqualified.

  Acceptance: Complete mobile triage and acknowledgment with visible pending/unknown outcomes and safe replay.

  Data/API: Responsive state/interaction contracts and durable attempt retrieval.

  Prerequisites: UI-018, SEC-005

- [ ] **UI-015 — Arabic localization** · missing · v1 · effort L

  Build: English text has no complete Arabic resource/translation lifecycle.

  Acceptance: Review Arabic operational terminology and local dates/numbers across critical workflows.

  Data/API: Locale dictionaries, formatting policy, translation review and language preference.

  Prerequisites: UI-016

- [ ] **UI-016 — RTL layout and bidirectional content** · partial · v1 · effort L

  Build: Basic direction preference exists; complete Arabic/bidirectional qualification is absent.

  Acceptance: Verify RTL layout while preserving readable IPs/IDs/code and correct keyboard/focus behavior.

  Data/API: Direction preference plus component-level bidirectional layout contracts.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

#### K. Reports, operational KPIs and capacity analytics

- [ ] **REP-002 — Historical SLA reports** · missing · v1 · effort L

  Build: No contractual historical interval-based SLA reporting.

  Acceptance: Reproduce an approved SLA window with explicit unknown periods and exclusions.

  Data/API: SLA versions, eligible interval references and report calculation artifacts.

  Prerequisites: INT-013

- [ ] **REP-003 — SLO compliance and error-budget reports** · missing · v1 · effort L

  Build: No trusted objective/window/budget reporting.

  Acceptance: Report exact SLO/budget versions with denominators, missing data and consumption evidence.

  Data/API: SLO/budget calculation records and scoped report queries.

  Prerequisites: INT-011

- [ ] **REP-004 — Historical availability reports** · missing · v1 · effort L

  Build: Incident lists do not yield qualified uptime intervals.

  Acceptance: Recompute service uptime/degraded/unknown periods from qualified interval evidence.

  Data/API: Availability interval/report schema and policy/exclusion references.

  Prerequisites: INT-009

- [ ] **REP-005 — Mean time to detect (MTTD)** · missing · v1 · effort M

  Build: No operational failure-start/detection measurement cohort.

  Acceptance: Calculate MTTD only where failure start is known and disclose unknown/censored cohorts.

  Data/API: Fault-start provenance, detection timestamps and cohort formula versions.

  Prerequisites: DET-002, INT-015

- [ ] **REP-006 — Mean time to acknowledge (MTTA)** · missing · v1 · effort M

  Build: First-class acknowledgement reporting is implemented with retained first-detection clocks, earliest exact-site human evidence, exact duration aggregation and scoped console/CSV. Installed acceptance, scale and final verification remain open.

  Acceptance: Measure eligible detection-to-human-ack intervals preserving escalation and unresolved cohorts.

  Data/API: Detection/ack timestamps, eligible cohorts and aggregate definitions.

  Prerequisites: PAG-006

- [ ] **REP-007 — Mean time to restore or resolve (MTTR)** · missing · v1 · effort M

  Build: Independently reviewed restoration/resolution outcomes and separate exact KPI cohorts are implemented. Full truth-model consistency, installed acceptance and new-workflow verification remain open.

  Acceptance: Report separately approved restore/resolve intervals and retain unverified/open incidents.

  Data/API: Verified recovery/resolution timestamps and versioned KPI formulas.

  Prerequisites: OPS-001, INT-015

- [ ] **REP-009 — Alert noise and false-positive analytics** · missing · v1 · effort L

  Build: No reviewed actionable/incorrect detection cohorts and denominators.

  Acceptance: Compute noise and false-positive rates from adjudicated eligible outcomes and disclose unevaluated alerts.

  Data/API: Operator outcome labels, evaluation cohorts and formula/provenance records.

  Prerequisites: OPS-001

- [ ] **REP-010 — Deduplication effectiveness analytics** · missing · v1 · effort M

  Build: No operational duplicate/received-event ratio reporting.

  Acceptance: Reconcile receipt counts and duplicates over exact source windows without double counting retries.

  Data/API: Received/dedup event counters, source windows and cohort records.

  Prerequisites: DET-002

- [ ] **REP-011 — Paging delivery and engagement analytics** · missing · v1 · effort L

  Build: No confirmed-delivery/eligible-attempt reporting distinct from engagement.

  Acceptance: Report confirmed delivery, unknown outcomes and responder acknowledgment separately with exact denominators.

  Data/API: Delivery/engagement receipts, eligible attempts and aggregate definitions.

  Prerequisites: PAG-008

- [ ] **REP-013 — Recovery verification rate** · missing · v1 · effort M

  Build: No independently verified recovery cohort reporting.

  Acceptance: Count only incidents with required independent validation; show open/unverified outcomes.

  Data/API: Incident verification provenance, eligibility and aggregate formula versions.

  Prerequisites: INT-015, OPS-001

- [ ] **REP-015 — Operator workload analytics** · missing · v1 · effort M

  Build: No eligible queue/action/task-time workload model.

  Acceptance: Measure workload and task times with declared interpretation and privacy controls.

  Data/API: Task/action/shift cohorts, measurement consent and aggregate definitions.

  Prerequisites: OPS-005

- [ ] **REP-020 — Infrastructure utilization reports** · missing · v1 · effort M

  Build: No qualified multi-resource utilization aggregation.

  Acceptance: Report supported units/limits/periods and retain unknown or incompatible resource samples.

  Data/API: Resource profile/limit mappings, interval aggregates and report formulas.

  Prerequisites: TEL-002

#### L. Identity, isolation, evidence and security governance

- [ ] **SEC-004 — AD and LDAP identity integration** · missing · v1 · effort L

  Build: No direct LDAP adapter; local OIDC federation to AD/LDAP is unqualified.

  Acceptance: Qualify declared AD/LDAP federation through the chosen IdP or reviewed direct adapter with outage/revocation behavior.

  Data/API: Federation/group mappings, source versions and session/membership reconciliation.

  Prerequisites: SEC-003

- [ ] **SEC-008 — Privileged access management** · missing · v1 · effort L

  Build: No governed elevation/session lifecycle beyond current roles.

  Acceptance: Authorize exact bounded privilege with independent review and revoke it at expiry.

  Data/API: Privileged grant/request/session records and enforcement receipts.

  Prerequisites: SEC-001, SEC-025

- [ ] **SEC-009 — Just-in-time administrative access** · missing · v1 · effort L

  Build: No time-bound reviewed elevation mechanism.

  Acceptance: Expire a reviewed grant and reject stale/replayed administrative operations.

  Data/API: Grant scope/version/expiry, reviewer identity and audit evidence.

  Prerequisites: SEC-008, SEC-005

#### Additional integrations, connector ecosystem and product extensions

- [ ] **INTEG-001 — Connector SDK and extension architecture** · missing · v1 · effort XL

  Build: Documented contracts lack a shipped versioned SDK and governed extension lifecycle.

  Acceptance: Implement a reference local adapter using validated capability/schema/failure contracts and isolated credentials.

  Data/API: SDK contract versions, capability registry and approved connector artifacts.

  Prerequisites: INTEG-003, INTEG-004

- [ ] **INTEG-002 — Connector lifecycle and compatibility** · partial · v1 · effort L

  Build: Collector approvals exist; general connector compatibility/upgrade/retirement lifecycle is absent.

  Acceptance: Commission, upgrade, revoke and retire a supported adapter with preserved source identities.

  Data/API: Connector/version/capability/compatibility records and lifecycle receipts.

  Prerequisites: TEL-001, INTEG-003

- [ ] **INTEG-003 — Connector schema and capability declarations** · partial · v1 · effort M

  Build: Fixed template schemas exist; general validated capability registry is absent.

  Acceptance: Reject unsupported schemas/capabilities and bind accepted data to exact connector versions.

  Data/API: Capability manifests, schema versions and validation/admission receipts.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

- [ ] **INTEG-004 — Connector test harness** · partial · v1 · effort L

  Build: Fixed collector fixtures exist; general vendor adapter qualification harness is absent.

  Acceptance: Replay malformed, duplicate, delayed and unavailable-source cases for a declared connector contract.

  Data/API: Harness scenario/version/result artifacts and supported capability matrix.

  Prerequisites: INTEG-003

- [ ] **INTEG-005 — General outbound webhooks** · missing · v1 · effort L

  Build: Paging/callback transport does not provide managed event subscriptions.

  Acceptance: Dispatch authorized versioned events with durable identity, bounded retry and explicit ambiguous receipt state.

  Data/API: Subscription/secret/destination versions, outbox receipts and retry/expiry state.

  Prerequisites: SEC-001, INTEG-013

- [ ] **INTEG-006 — Local ITSM synchronization** · missing · v1 · effort XL

  Build: No supported conflict-aware local incident/change/CMDB adapter.

  Acceptance: Reconcile approved fields and remote failures without duplicate tickets or authority overwrite.

  Data/API: External record/version bindings, field authority and durable sync/conflict receipts.

  Prerequisites: INTEG-005, INTEG-009

- [ ] **INTEG-008 — Integration service accounts** · partial · v1 · effort M

  Build: Collector credentials exist; general narrowly scoped integration identity lifecycle is absent.

  Acceptance: Grant only approved API capabilities and revoke credentials without stale request access.

  Data/API: Service account/capability/token versions, expiry and audit records.

  Prerequisites: SEC-001, SEC-005

- [ ] **INTEG-009 — CMDB synchronization** · missing · v1 · effort L

  Build: No general field-authority/lifecycle CMDB adapter.

  Acceptance: Reconcile declared asset relationships and conflicts while preserving source and operator ownership.

  Data/API: External asset/version mapping, relationship authority and sync review receipts.

  Prerequisites: NET-002, INTEG-003

- [ ] **INTEG-015 — Connector configuration approval** · partial · v1 · effort M

  Build: Telegraf independent approval exists; generic adapter change governance is absent.

  Acceptance: Bind approval to exact schema/config/destination and revoke it after material changes.

  Data/API: Connector proposals/config hashes, independent approvals and lifecycle versions.

  Prerequisites: TEL-001, INTEG-003

#### Operating assurance and release acceptance

- [ ] **GOV-006 — Formal alert occurrence model** · missing · v1 · effort L

  Build: No checked formal occurrence state-machine model.

  Acceptance: Model duplicate/reorder/restart and prove one logical occurrence cannot fork response lifecycles.

  Data/API: Versioned model, assumptions, invariant checks and implementation conformance scenarios.

  Prerequisites: GOV-002

- [ ] **GOV-007 — Formal notification obligation model** · missing · v1 · effort L

  Build: No checked deadline/ambiguity/escalation model.

  Acceptance: Check retries and ambiguous outcomes cannot erase original escalation obligations.

  Data/API: Notification model, liveness assumptions and counterexample/conformance evidence.

  Prerequisites: GOV-002

- [ ] **GOV-008 — Formal lease and fencing model** · missing · v1 · effort L

  Build: No checked stale-holder authority model.

  Acceptance: Model lease expiry/partition and prove stale holders cannot perform authorized effects under declared enforcement.

  Data/API: Lease/gateway model, enforcement assumptions and conformance tests.

  Prerequisites: GOV-002

- [ ] **GOV-009 — Formal workspace isolation model** · missing · v1 · effort L

  Build: No bounded checked request/job/worker authority model.

  Acceptance: Model scope changes/replay/concurrency and show no cross-workspace authorized operation.

  Data/API: Authority model, threat assumptions and adversarial implementation traces.

  Prerequisites: GOV-002

- [ ] **GOV-010 — Formal recovery and quarantine model** · missing · v1 · effort L

  Build: No checked reconciliation/release state machine.

  Acceptance: Prove unverified restored data/access cannot transition into trusted operational state.

  Data/API: Recovery model, release predicates and implementation conformance evidence.

  Prerequisites: GOV-002

- [ ] **GOV-011 — Formal evidence verification model** · missing · v1 · effort L

  Build: No checked integrity/omission/provenance model with explicit trusted references.

  Acceptance: Check declared alteration/omission detection and document source truth/completeness assumptions.

  Data/API: Evidence model, trusted-reference assumptions and adversarial conformance artifacts.

  Prerequisites: SEC-024

- [ ] **GOV-017 — Supplier and local dependency governance** · partial · v1 · effort M

  Build: Procedure templates exist; real support/ownership/failure obligations remain unproven.

  Acceptance: Assign local system/vendor owners and execute escalation/restore obligations for supported dependencies.

  Data/API: Dependency contracts, accepted owners, support windows and exercise evidence.

  Prerequisites: No feature-ID prerequisites; apply the domain prerequisites in the source register.

### P2 — 52 tasks

#### A. Discovery, topology and asset intelligence

- [ ] **NET-007 — Topology history and change tracking** · missing · v2 · effort L

  Build: No graph history or topology change comparison.

  Acceptance: Compare topology at two times and attribute changes to source observations without rewriting history.

  Data/API: Temporal graph snapshots, edge validity intervals and scoped diff API.

  Prerequisites: NET-008

- [ ] **NET-012 — Hyper-V discovery** · missing · v2 · effort L

  Build: No supported Hyper-V host/VM/cluster acquisition.

  Acceptance: Discover a supported Hyper-V version with least-privilege access and stable migrated VM identities.

  Data/API: Hyper-V capability/version profile and host/VM/cluster resource bindings.

  Prerequisites: NET-011

- [ ] **NET-013 — Proxmox and KVM discovery** · missing · v2 · effort L

  Build: No Proxmox/libvirt resource discovery or lifecycle adapter.

  Acceptance: Reconcile supported nodes, guests and migration events without duplicate asset adoption.

  Data/API: Cluster/node/guest identities, API permissions and lifecycle snapshots.

  Prerequisites: NET-011

- [ ] **NET-014 — Docker discovery** · missing · v2 · effort L

  Build: No container inventory producer.

  Acceptance: Track short-lived containers by stable runtime identities and distinguish replacement from restart.

  Data/API: Runtime scopes, image/container identities and lifecycle retention rules.

  Prerequisites: NET-002, INTEG-001

- [ ] **NET-015 — Kubernetes discovery** · missing · v2 · effort XL

  Build: No cluster/node/workload/service relationship discovery.

  Acceptance: Reconcile a declared cluster using scoped credentials and bounded watch recovery after disconnection.

  Data/API: Cluster UIDs, resource versions, workload relationships and replay cursors.

  Prerequisites: NET-002, INTEG-001

- [ ] **NET-018 — Hardware lifecycle and warranty intelligence** · missing · v2 · effort M

  Build: No warranty/EOL/EOS source and lifecycle warning workflow.

  Acceptance: Display versioned vendor lifecycle evidence with ownership and unknown dates.

  Data/API: Asset lifecycle metadata, source validity and renewal obligations.

  Prerequisites: NET-002

#### B/C. Infrastructure, host and protocol monitoring packs

- [ ] **MON-005 — OSPF monitoring** · missing · v2 · effort L

  Build: No adjacency/area/route profiles.

  Acceptance: Verify adjacency failures and recovery on declared versions with stale data retained as unknown.

  Data/API: Area/neighbor identities and adjacency evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-007 — SD-WAN monitoring** · missing · v2 · effort L

  Build: No overlay/underlay/link-quality or controller profiles.

  Acceptance: Evaluate supported path/overlay failures and redundant-path behavior with fresh evidence.

  Data/API: Controller/site/path identities, SLA probes and state profiles.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-009 — Wireless controller monitoring** · missing · v2 · effort L

  Build: No supported controller health/capacity/HA profile.

  Acceptance: Exercise declared controller failures, failover and stale collection.

  Data/API: Controller profiles, resource identities and HA/check evidence.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-010 — Wireless access point detail** · missing · v2 · effort L

  Build: No AP/radio/client detail or replacement reconciliation.

  Acceptance: Track supported AP/radio health and distinguish client absence from collection loss.

  Data/API: AP/radio identities, bounded client metrics and source permissions.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-013 — Firewall sessions and licences** · missing · v2 · effort M

  Build: No supported session utilization or licence-state pack.

  Acceptance: Verify thresholds, units, licence expiry and missing API values on a declared version.

  Data/API: Session/limit/licence identities and versioned conditions.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-016 — UPS and generator monitoring** · missing · v2 · effort L

  Build: No qualified power-system profile.

  Acceptance: Verify mains/battery/runtime/transfer failures on supported hardware with safe qualification scenarios.

  Data/API: Power topology, sensor units and vendor/state mappings.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-019 — Licence expiry monitoring** · missing · v2 · effort M

  Build: No inventory-wide entitlement source or expiry workflow.

  Acceptance: Record entitlement provenance and alert named owners at declared warning windows.

  Data/API: Entitlement IDs, validity intervals and source/owner metadata.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-023 — Patch compliance monitoring** · missing · v2 · effort L

  Build: No approved patch baseline and package inventory comparison.

  Acceptance: Evaluate selected OS baseline with evidence age and explicit exceptions.

  Data/API: Package/patch inventory, approved baseline versions and exception records.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-025 — Hyper-V monitoring** · missing · v2 · effort L

  Build: No supported Hyper-V resource/health pack.

  Acceptance: Detect supported host/guest failures with collection-loss uncertainty.

  Data/API: Hyper-V counter/state profiles and stable resource check identities.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-026 — Proxmox and KVM monitoring** · missing · v2 · effort L

  Build: No supported node/guest/cluster health pack.

  Acceptance: Exercise supported node/guest faults and migration without false clears.

  Data/API: Node/guest profile versions, counter definitions and lifecycle checks.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-027 — Kubernetes monitoring** · missing · v2 · effort XL

  Build: No qualified cluster/node/workload signal and health model.

  Acceptance: Detect declared workload/control-plane faults without equating readiness with service recovery.

  Data/API: Cluster/workload check mappings, freshness and independent service probes.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-028 — Container resource monitoring** · missing · v2 · effort L

  Build: No approved runtime/cgroup resource pack.

  Acceptance: Evaluate supported resource limits and replacement identities; reset counters remain explicit.

  Data/API: Runtime/container IDs, cgroup units/limits and counter semantics.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-030 — Application performance monitoring** · missing · v2 · effort XL

  Build: No application request/latency/error instrumentation and investigation pipeline.

  Acceptance: Evaluate a declared application profile with bounded ingestion, privacy and service linkage.

  Data/API: Request measurements, application identities, retention and query contracts.

  Prerequisites: TEL-001, MON-044

- [ ] **MON-031 — Real-user monitoring** · missing · v2 · effort XL

  Build: No browser instrumentation or privacy-governed experience model.

  Acceptance: Collect approved experience signals with consent/privacy controls and separate sampling gaps.

  Data/API: Session/page aggregates, sampling policy and scoped retention/search APIs.

  Prerequisites: TEL-001, MON-044

#### D. Collectors, telemetry and data reliability

- [ ] **TEL-012 — Distributed tracing pipeline** · missing · v2 · effort XL

  Build: No span ingestion/store/query or trace-service mapping.

  Acceptance: Retain authorized sampled traces; partial traces remain explicit and sensitive attributes are redacted.

  Data/API: Trace/span schemas, sampler/retention policy and scoped query APIs.

  Prerequisites: TEL-004, TEL-005, TEL-006

- [ ] **TEL-016 — Log, metric and trace correlation** · missing · v2 · effort XL

  Build: No qualified cross-signal investigation joins.

  Acceptance: Link signals by declared resource/time identities and display uncertain or partial joins.

  Data/API: Cross-signal identity/time mappings and scoped investigation queries.

  Prerequisites: TEL-009, TEL-012, TEL-002

- [ ] **TEL-017 — gNMI streaming telemetry** · missing · v2 · effort L

  Build: No supported subscription/encoding/path adapter.

  Acceptance: Reconnect declared subscriptions, preserve gaps and validate paths/units on supported devices.

  Data/API: Subscription versions, path schemas, sequence/freshness and reconnect state.

  Prerequisites: INTEG-001, TEL-004

#### E1. Deterministic detection and alert policy

- [ ] **DET-012 — Dynamic thresholds** · missing · v2 · effort L

  Build: No governed baseline training/threshold revision.

  Acceptance: Evaluate baseline quality with missing-data treatment and reversible operator approval.

  Data/API: Baseline cohorts, candidate thresholds, evaluation metrics and approval versions.

  Prerequisites: DET-004, REP-009

- [ ] **DET-013 — Anomaly detection qualification** · implemented foundation · v2 · effort XL

  Build: Six deterministic log detectors, scoped/version-fenced baselines and
  configuration, alerts, feedback, investigations, console controls and offline
  labeled-cohort validation are implemented. Source/store/browser checks pass;
  see [the completion report](docs/reports/LOG-ANOMALY-COMPLETION.md). The original
  missing/absent-feedback description was the 14 November planning baseline.

  Acceptance: Measure false positives and misses on held-out operational data and expose confidence/limitations.

  Data/API: Algorithm/data versions, retained anomaly evidence, feedback and
  hash-bound normalized-event cohorts/reports. No machine learning artifacts.

  Qualification: UNQUALIFIED. No reviewed operational dataset is available;
  synthetic component and cohort evidence do not close the acceptance checkbox.

  20 November correctness review: [DET-013 review](docs/reports/LOG-ANOMALY-REVIEW.md)
  confirms ignored persisted numeric/behavioral history, unenforced cooldown,
  changing novelty occurrence IDs, unenforced sequence duration, host-only
  cross-user chains, ineffective novelty threshold sensitivity and a missing
  direct numeric event cap. Review IMPLEMENTED/PASSED (eight synthetic probes;
  full logintel package121 passes/two live-store skips); review qualification
  NOT_APPLICABLE, remediation NOT_STARTED/NOT_RUN/UNQUALIFIED. Source-only
  health/coverage/baseline/paging findings and Loghub2.0/AIT suitability are in
  the report. Blocker NONE for fixes; estate data absent for accuracy. Next:
  repair incremental history, occurrence/cooldown and sequence contracts when
  authorized, then independently held-out parser/sequence evaluation. No new
  external dataset benchmark or production operation ran.

  21 November active-console follow-up: [bounded Svelte detector controls](docs/log-intelligence/ANOMALY_DETECTION.md#14-active-svelte-detector-controls--21-november-2026)
  restore separate Enable/Disable and explicit revision/settings review. Exact
  version/CSRF, unchanged authored settings and fresh stored confirmation precede
  success; no automatic write replay. Implementation `IMPLEMENTED`; verification
  `PASSED` for 29 frontend checks, production build, 34 Chromium cases and four
  existing platform contracts. Actual local read: six configured/one already
  enabled, learning, no baselines/anomalies, all detector/33 rule records unchanged.
  Qualification `UNQUALIFIED` for operational accuracy/full migration/production;
  blocker `NONE` for the controls. Earlier algorithm review findings remain
  pinned historical evidence, not a new algorithm audit. Next candidate: read-only
  source/worker/baseline review of learning. Configuration editing, manual
  evaluation, retrain/feedback/investigation parity and accuracy acceptance remain
  open; no live configuration write or manual evaluation occurred.

  21 November learning investigation: [bounded cold-start repair](docs/log-intelligence/ANOMALY_DETECTION.md#15-oversized-cold-start-window-repair--21-november-2026)
  rejects an exact oversized history total before cursor walking, so existing
  smaller-window fallback can persist actual non-ready samples. Rule 100,000 and
  anomaly 50,000 budgets, scope/cutoff/version/atomic commit and minimum-sample
  requirements remain. Implementation `IMPLEMENTED`/staged; verification `PASSED`
  for 5 new regressions,30 platform tests normally/with race,118 logintel tests,
  vet/build and 1 separately run actual disposable lifecycle; explicit live skips
  retained. Qualification `UNQUALIFIED`; blocker shared-stack reload approval for
  installed acceptance. Read-only observation found a concurrent behavioral
  activation: later Core state 2/6 enabled, still learning/zero baselines/anomalies;
  current settings were preserved. No operating mutation/evaluation/restart.
  Next: approved coordinated reload and read-only progress observation.

  Remaining observability/source work: expose scoped per-detector last attempted
  and successful evaluation, budget/failure reason and progress. Baseline-derived
  overview learning and aggregate failure counters cannot distinguish a stalled
  worker from learning progress. Inspect authoritative store/audit/lease consumers
  before designing that contract. One-row probes lacked hostname; qualify actual
  source host/user fields before claiming per-host/behavioral coverage. These
  gaps are recorded, not implemented or production-qualified by the reader fix.

  21 November approved runtime follow-up: [actual observations](docs/log-intelligence/ANOMALY_DETECTION.md#16-approved-runtime-follow-up--21-november-2026)
  show three volume baselines 11/10/7→13/12/8 samples, with API ready, fresh real
  intake/search and actual browser reads passing. A concurrent reload was already
  present at preflight; no additional restart was made. Current detector/33 rule
  records were preserved. Implementation `IMPLEMENTED`; scoped local verification
  `PASSED`; qualification remains `UNQUALIFIED` for accuracy/behavioral/full
  release/production. Blocker `NONE` for bounded baseline progress. The external
  Go 1.26.0 image is not the staged/tested Go 1.26.10 image; source/path and actual
  runtime evidence do not imply whole-image test equivalence. Next:20 complete
  samples, source/user/host qualification and supported-toolchain release review.

  21 November natural readiness: [current observation/input record](docs/log-intelligence/ANOMALY_DETECTION.md#17-natural-readiness-and-behavioral-input-requirements--21-november-2026)
  records engine detecting at 03:45:21 local, then ready volume 21/20 and learning
  15/1/1 at 03:52:05, with two overview anomalies. The first detailed anomaly has
  a matching persisted firing alert; no accuracy/attack/notification claim.
  Behavioral has no baseline: complete recent-hour/day searches found 0/12
  eligible auth/IAM events, below 20 prior observations per user. Existing method
  copy now explains identity/category/per-user prerequisites. Implementation
  `IMPLEMENTED`; verification `PASSED` for typecheck, 48 frontend tests, build,
  34 selected Chromium cases and actual bounded readbacks; qualification
  `UNQUALIFIED`; blocker `NONE` for this increment. Detector settings and the UI
  check's 34 authored rule definitions/states preserved (33 catalogue rules).
  [Manifest](artifacts/verification/log-behavioral-readiness-20261121/summary.json)
  retains source identities, external-image limitation and unrelated concurrent
  Change-file drift. No live mutation/restart, manual evaluation or injected log.
  Next: commission genuine auth/IAM coverage with required fields and observe
  retained per-user readiness, then independently adjudicate representative
  deviations. Whole-image release and worker diagnostics remain separately open.

  Prerequisites: DET-012

#### E2/F. Correlation, service intelligence and SLOs

- [ ] **INT-006 — Probable-cause ranking** · missing · v2 · effort L

  Build: No measured ranking and operator feedback loop.

  Acceptance: Rank candidate causes against labelled incidents and expose evidence, confidence and omissions.

  Data/API: Ranking policy/model versions, cohorts, scores and confirmed outcomes.

  Prerequisites: INT-004, REP-014

- [ ] **INT-007 — Automatic incident recurrence detection** · missing · v2 · effort L

  Build: Problem cohorts exist; automatic recurrence matching is absent.

  Acceptance: Identify repeated supported fault signatures with explainable matching and reviewed grouping.

  Data/API: Recurrence signatures/cohorts, evaluation metrics and operator decisions.

  Prerequisites: OPS-002, DET-002

#### F. Incident, problem, change and NOC workflows

- [ ] **OPS-011 — Change collision detection** · missing · v2 · effort L

  Build: No shared-resource/dependency collision evaluation.

  Acceptance: Detect overlapping supported changes on shared resources and preserve explainable conflict evidence.

  Data/API: Change resource/dependency bindings and collision evaluation records.

  Prerequisites: OPS-009, INT-005

- [ ] **OPS-012 — Supplier and carrier tickets** · missing · v2 · effort L

  Build: External links exist; supplier ticket ownership/sync/deadlines are absent.

  Acceptance: Create and reconcile a declared carrier ticket without duplicate side effects or lost deadlines.

  Data/API: Supplier identity, external ticket/version mapping and durable sync receipts.

  Prerequisites: OPS-001, INTEG-005

- [ ] **OPS-017 — Training and simulation lifecycle** · partial · v2 · effort L

  Build: Labelled development training exists; production-safe scenarios/scoring/replay are absent.

  Acceptance: Run isolated training scenarios without real pages or privileged actions and retain scored replay.

  Data/API: Training scenario/version/session/score entities and execution isolation.

  Prerequisites: OPS-001, AUT-006

#### G. Network configuration management

- [ ] **CFG-007 — Configuration compliance policies** · missing · v2 · effort L

  Build: No governed device baseline/compliance evaluator.

  Acceptance: Evaluate exact policy/config versions and disclose unsupported syntax or unknown acquisition.

  Data/API: Compliance policies, versioned findings, exceptions and evidence.

  Prerequisites: CFG-003

#### H. Diagnostics, automation and local AI

- [ ] **AUT-008 — Automated remediation** · missing · v2 · effort XL

  Build: No approved bounded automation using qualified recovery actions.

  Acceptance: Run one declared remediation only after gateway/approval/credential prerequisites pass; ambiguous results remain unverified.

  Data/API: Remediation policies, trigger evidence, action approvals and verified outcomes.

  Prerequisites: AUT-002, AUT-005, AUT-006, AUT-007, AUT-009

- [ ] **AUT-009 — Remediation rollback** · missing · v2 · effort XL

  Build: No approved backout orchestration or service verification.

  Acceptance: Force partial remediation and validate exact approved backout with independent health checks.

  Data/API: Backout plans/artifacts, execution receipts and service verification evidence.

  Prerequisites: AUT-005, CFG-010

#### I. Paging, on-call and stakeholder delivery

- [ ] **PAG-016 — Mobile push notifications** · missing · v2 · effort L

  Build: No device registration/revocation or push delivery workflow.

  Acceptance: Register authorized devices, revoke lost devices and retain ambiguous push outcomes.

  Data/API: Account/device registration, push token references and delivery receipts.

  Prerequisites: SEC-005, PAG-007

- [ ] **PAG-017 — Native mobile on-call application** · missing · v2 · effort XL

  Build: No dedicated mobile app or offline/poor-link interaction lifecycle.

  Acceptance: Acknowledge under poor connectivity with stable request identity, reauthorization and clear pending outcome.

  Data/API: Mobile session/device lifecycle, attempt retrieval and notification bindings.

  Prerequisites: PAG-016, UI-011, UI-018

- [ ] **PAG-019 — Public status page publication** · missing · Optional · effort L

  Build: No approved public publication boundary or status service.

  Acceptance: Publish only reviewed public fields and distinguish inferred from verified service recovery.

  Data/API: Publication approvals, public service mappings and isolated status snapshots.

  Prerequisites: PAG-018, INT-009

#### J. Operator console and portals

- [ ] **UI-019 — Multi-tenant customer portal** · missing · Optional · effort XL

  Build: No delegated customer portal or customer lifecycle model.

  Acceptance: Restrict customer views/actions to approved installation/workspace scope with adversarial isolation.

  Data/API: Customer delegations, portal sessions and separate scoped projections.

  Prerequisites: SEC-001, SEC-002

- [ ] **UI-020 — Executive service-health portal** · missing · Optional · effort L

  Build: No business-facing governed service-health portal.

  Acceptance: Expose approved qualified service state and unknown intervals without restricted incident data.

  Data/API: Executive audience/visibility policy and service snapshot APIs.

  Prerequisites: INT-009, SEC-001

#### K. Reports, operational KPIs and capacity analytics

- [ ] **REP-008 — Mean time between failures (MTBF)** · missing · v2 · effort M

  Build: No qualified operating-time and failure recurrence model.

  Acceptance: Compute only from declared service operating intervals and confirmed failure episodes.

  Data/API: Operating interval/failure episode ledger and eligible cohort definitions.

  Prerequisites: INT-009

- [ ] **REP-014 — Incident recurrence analytics** · missing · v2 · effort L

  Build: Manual problem cohorts lack automatic trend/recurrence reporting.

  Acceptance: Report reviewed recurrence cohorts and matching uncertainty without claiming causal identity.

  Data/API: Recurrence grouping/evaluation records and trend query APIs.

  Prerequisites: INT-007

- [ ] **REP-016 — Capacity forecasting** · missing · v2 · effort L

  Build: No validated historical workload/capacity forecast.

  Acceptance: Backtest forecast against measured workloads and disclose uncertainty and unsupported extrapolation.

  Data/API: History/cohort/model versions, capacity limits and confidence intervals.

  Prerequisites: DEP-019, REP-024

- [ ] **REP-017 — Network bandwidth forecasting** · missing · v2 · effort L

  Build: No qualified counter-rate history and forecast.

  Acceptance: Backtest per-link forecast using reset-aware rates and explicit missing periods.

  Data/API: Interface-rate history, forecast versions and confidence/evaluation records.

  Prerequisites: DET-008, REP-016

- [ ] **REP-018 — Storage growth forecasting** · missing · v2 · effort L

  Build: No verified storage/retention growth model.

  Acceptance: Predict declared storage horizon using measured ingest/retention and evaluate against actual growth.

  Data/API: Storage usage/retention history and versioned forecast artifacts.

  Prerequisites: TEL-005, REP-016

- [ ] **REP-019 — CPU and memory trend forecasting** · missing · v2 · effort L

  Build: No approved host resource trend/forecast model.

  Acceptance: Evaluate declared resource trends with gaps, workload changes and prediction limits.

  Data/API: Resource history, forecast cohorts and validation metrics.

  Prerequisites: MON-001, REP-016

- [ ] **REP-021 — Scheduled PDF and executive reports** · missing · v2 · effort L

  Build: No background rendering, scheduling or governed report delivery.

  Acceptance: Generate authorized immutable reports on schedule with current access and retained delivery uncertainty.

  Data/API: Report schedule/job/artifact/delivery records and reauthorized downloads.

  Prerequisites: REP-001, PAG-018

- [ ] **REP-022 — Cross-site comparison** · missing · v2 · effort M

  Build: No comparable per-site metric/cohort normalization.

  Acceptance: Compare eligible sites using identical formulas/windows and disclose coverage differences.

  Data/API: Site cohort/formula mappings and scoped comparison queries.

  Prerequisites: REP-012, REP-020

- [ ] **REP-023 — Custom report builder** · missing · v2 · effort L

  Build: No governed custom formula/query definition builder.

  Acceptance: Execute approved bounded report definitions without arbitrary SQL or authority expansion.

  Data/API: Versioned report schemas, field allowlists, budgets and access policy.

  Prerequisites: REP-001, SEC-001

- [ ] **REP-025 — Network traffic and top-talker analytics** · missing · v2 · effort L

  Build: No flow-backed traffic attribution/search reports.

  Acceptance: Report sampled traffic by declared scopes with template-loss/sampling uncertainty and privacy controls.

  Data/API: Normalized flow aggregates, sampling metadata and authorized report queries.

  Prerequisites: TEL-011

#### L. Identity, isolation, evidence and security governance

- [ ] **SEC-020 — Security policy and compliance reporting** · missing · v2 · effort L

  Build: No governed control mapping and evidence-based compliance reports.

  Acceptance: Map declared controls to actual evidence and show untested/failed controls explicitly.

  Data/API: Control/policy versions, evidence references and compliance review records.

  Prerequisites: SEC-010, SEC-019

- [ ] **SEC-021 — Vulnerability exposure integration** · missing · v2 · effort L

  Build: No authorized scanner/feed asset exposure adapter.

  Acceptance: Map supported exposure evidence to exact assets/versions and retain matching uncertainty.

  Data/API: Scanner/feed capability, asset matching provenance and finding lifecycle.

  Prerequisites: NET-002, INTEG-001

#### Additional integrations, connector ecosystem and product extensions

- [ ] **INTEG-010 — Packet capture integration** · missing · Optional · effort L

  Build: No approved bounded packet acquisition/artifact investigation workflow.

  Acceptance: Capture only approved destinations/time/size with privacy controls and immutable evidence provenance.

  Data/API: Capture approvals/plans, protected artifacts, budgets and access/retention receipts.

  Prerequisites: AUT-001, SEC-012

#### Operating assurance and release acceptance

- [ ] **GOV-005 — Controlled production resilience experiments** · missing · v2 · effort L

  Build: No approved bounded experiment/abort/rollback operating programme.

  Acceptance: Run only declared experiments with explicit blast radius, stop criteria and verified rollback.

  Data/API: Experiment approval, scope, rollback/abort policy and actual outcome records.

  Prerequisites: GOV-004, GOV-013

### P3 — 7 tasks

#### A. Discovery, topology and asset intelligence

- [ ] **NET-020 — Public-cloud discovery** · missing · Optional · effort XL

  Build: No optional approved-account cloud resource adapter.

  Acceptance: Discover only approved accounts/regions and remain functional with cloud connectors disabled.

  Data/API: Account scopes, cloud resource IDs and reviewed lifecycle snapshots.

  Prerequisites: NET-002, INTEG-013

#### B/C. Infrastructure, host and protocol monitoring packs

- [ ] **MON-017 — Environmental and door sensors** · missing · Optional · effort M

  Build: No qualified facility sensor profiles.

  Acceptance: Verify sensor thresholds and disconnected-sensor uncertainty with approved physical simulations.

  Data/API: Sensor type/unit/location and source freshness definitions.

  Prerequisites: TEL-001, MON-044

#### H. Diagnostics, automation and local AI

- [ ] **AUT-011 — Local AI investigation assistant** · missing · Optional · effort XL

  Build: No optional authorized retrieval/model/evaluation workflow.

  Acceptance: Evaluate recommendations with source authorization, citations and uncertainty; operate fully with AI disabled.

  Data/API: Model/retrieval/data versions, scoped evidence citations and evaluation results.

  Prerequisites: INT-015, SEC-025

- [ ] **AUT-012 — AI-assisted remediation with approval** · missing · Optional · effort XL

  Build: No evaluated AI proposal path bound to governed execution.

  Acceptance: Treat AI output as a proposal and require exact current human approval and gateway controls.

  Data/API: Proposal/evidence/model versions linked to immutable approved actions.

  Prerequisites: AUT-011, AUT-008

- [ ] **AUT-013 — Predictive operational analytics** · missing · Optional · effort XL

  Build: No validated predictive model and uncertainty reporting.

  Acceptance: Evaluate held-out forecasts against operational outcomes with known limits and missing-data handling.

  Data/API: Model/cohort versions, confidence intervals and feedback evidence.

  Prerequisites: REP-016, INT-015

#### Additional integrations, connector ecosystem and product extensions

- [ ] **INTEG-011 — Multi-site federation** · missing · Optional · effort XL

  Build: Multi-site collectors do not provide independent-installation federation.

  Acceptance: Federate approved summaries across isolated installations with explicit authority and partition semantics.

  Data/API: Installation trust/delegation versions, summary replication and conflict/revocation state.

  Prerequisites: INTEG-008, SEC-002

- [ ] **INTEG-012 — API integration marketplace** · missing · Optional · effort XL

  Build: No governed reusable connector distribution/catalogue.

  Acceptance: Distribute exact reviewed signed connector artifacts with capability/compatibility declarations and offline install support.

  Data/API: Connector package/catalogue/provenance/trust and installation receipts.

  Prerequisites: INTEG-001, SEC-018

## Implemented foundation qualification queue

These tasks qualify existing foundations. Do not replace working modules solely because their release evidence is incomplete.

- [ ] **AUT-010 — Local platform diagnostics and support export** · P0

  Remaining: Installed permission/redaction and actual deployment checks remain unqualified.

  Acceptance: Run bounded read-only diagnostics and export authorized redacted support evidence.

- [ ] **DEP-003 — Signed artifact verification** · P0

  Remaining: Installed trust/custody and tamper/downgrade rejection remain unqualified.

  Acceptance: Reject modified/untrusted artifacts and verify exact accepted release identity offline.

- [ ] **DEP-009 — Database backup integrity** · P0

  Remaining: Backup tooling exists; genuine installed backup/reference qualification remains open.

  Acceptance: Capture exact declared backup scope and verify integrity against independent original reference.

- [ ] **DEP-016 — Monitoring the NOC and authenticated readiness** · P0

  Remaining: Readiness/metrics fixtures exist; installed dependency health/freshness remain unqualified.

  Acceptance: Fail declared dependencies and retain explicit not-ready/unknown state; validate challenge-v1 when requested.

- [ ] **DET-001 — Event normalization** · P0

  Remaining: Installed producer schema/version and malformed-input acceptance remain unqualified.

  Acceptance: Normalize approved source events with stable resource/severity/provenance; reject invalid envelopes before receipt.

- [ ] **DET-002 — Event deduplication and occurrence identity** · P0

  Remaining: Concurrent live ingress/restart qualification remains open.

  Acceptance: Duplicate and reordered events must retain one logical response occurrence and original obligations.

- [ ] **DET-003 — Severity and alert policy governance** · P0

  Remaining: Real policy approval/change and source-version qualification remain open.

  Acceptance: Apply the exact independently approved policy and retain assessed versus reported severity.

- [ ] **DET-004 — Numeric threshold detection** · P0

  Remaining: Selected real series/units and store failure qualification remain open.

  Acceptance: Breach and clear exact approved series with fresh valid values; missing samples cannot become zero.

- [ ] **DET-005 — Hysteresis and sampled windows** · P0

  Remaining: Live timing/jitter/restart and threshold-profile qualification remain open.

  Acceptance: Test oscillation, delayed samples and restart; clear only after the declared fresh window.

- [ ] **DET-006 — Missing and untrusted evidence alarms** · P0

  Remaining: Live disconnect and per-rule retirement qualification remain open.

  Acceptance: Raise evidence-loss concern when selected values disappear despite heartbeat; retain breach independently.

- [ ] **DET-014 — Condition proposal, preview and retirement** · P0

  Remaining: Guided authoring, exact validation and bounded historical numeric/gap simulation now exist; native browser, real plugin/units, installed authority/lifecycle and G1 qualification remain open.

  Acceptance: Preview without side effects; retire exact versions and prevent historical samples reviving them.

- [ ] **DET-016 — Monitoring change and detector journal** · P0

  Remaining: Append-only transitions exist; full interval reconstruction and live sequencing remain unqualified.

  Acceptance: Retain exact profile/baseline/transition/retirement order with receipt-driven recovery and monotonic commit sequence.

- [ ] **DET-017 — Ingress mapping quarantine and reviewed replay** · P0

  Remaining: Repair/replay exists; actual upstream reconciliation and concurrent authority remain unqualified.

  Acceptance: Quarantine invalid identities/order/clocks and replay only after authorized repair without a duplicate occurrence.

- [ ] **INT-002 — Manual service catalogue and component links** · P0

  Remaining: Installed ownership/link review and source reconciliation remain unqualified.

  Acceptance: Review current owned components and record incident impact without claiming discovered topology.

- [ ] **INTEG-007 — Authenticated documented local API** · P0

  Remaining: OpenAPI/local source/operator paths exist; installed integration acceptance remains open.

  Acceptance: Run declared authenticated workflows against current schema and enforce workspace/site boundaries.

- [ ] **MON-044 — Monitoring template governance** · P0

  Remaining: Immutable shared/site definitions exist; actual vendor/profile and browser qualification remain open.

  Acceptance: Independently approve exact templates and reject expired/retired/stale definitions without losing historical provenance.

- [ ] **MON-045 — Expected-check profiles and explicit source bindings** · P0

  Remaining: Profile bindings exist; real resource mapping, units and completeness qualification remain open.

  Acceptance: Bind logical checks to exact source identities and retain unprofiled/missing/disabled/error states.

- [ ] **NET-002 — Reviewed source-neutral inventory import** · P0

  Remaining: Installed source ingestion, absence semantics and operator review remain unqualified.

  Acceptance: Replay a complete source snapshot; retain appearance/drift/absence evidence and require current-authority review.

- [ ] **NET-006 — Inventory source drift review** · P0

  Remaining: Live source conflict/authority and lifecycle qualification remain open.

  Acceptance: Review owned-field drift, reject stale versions and retain competing-source evidence.

- [ ] **NET-022 — Atomic reviewed fleet import batches** · P0

  Remaining: Bounded import/repair exists; installed concurrency/browser/large-estate qualification remains open.

  Acceptance: Import up to 50 reviewed candidates atomically with stable replay, owner fields and explicit abandonment.

- [ ] **OPS-001 — Incident lifecycle and timeline** · P0

  Remaining: Live source-to-incident and independently validated closure remain unqualified.

  Acceptance: Create, assign, hand over and close a scoped incident using current versions and retained recovery evidence.

- [ ] **OPS-002 — Problem investigations** · P0

  Remaining: Installed review, linked-incident integration and corrective outcome qualification remain open.

  Acceptance: Review cause/workaround independently and close only with required corrective evidence.

- [ ] **OPS-004 — Major incident command** · P0

  Remaining: Actual command staffing, communication delivery and live handover remain unqualified.

  Acceptance: Exercise command roles, cadence, workstreams, recovery validation and reviewed stand-down.

- [ ] **OPS-005 — Owner assignment and response handover** · P0

  Remaining: Real eligibility/commit races and operator handover remain unqualified.

  Acceptance: Assign eligible current owners; preserve original obligations and reject stale/unauthorized handoff.

- [ ] **OPS-006 — Maintenance windows** · P0

  Remaining: Installed overlap/expiry and suppression qualification remain open.

  Acceptance: Apply exact scoped windows and retain observations; expired maintenance cannot suppress new faults.

- [ ] **OPS-013 — Runbook guidance and reviewed completion** · P0

  Remaining: Installed procedure quality, operator completion and recovery linkage remain unqualified.

  Acceptance: Present the exact scoped runbook and retain evidence-backed step completion without assuming remote execution.

- [ ] **OPS-014 — Scheduled workers and response commitments** · P0

  Remaining: Real concurrent transaction/fencing and restart qualification remain open.

  Acceptance: Crash a worker and preserve due commitments with current authority and bounded retries.

- [ ] **OPS-015 — Bulk triage and safe replay** · P0

  Remaining: Focused browser checks exist; installed full-console and cross-device attempt recovery remain open.

  Acceptance: Repeat reviewed acknowledgments/assignments after ambiguous response and recover only verified per-record outcomes.

- [ ] **OPS-016 — Incident link and evidence governance** · P0

  Remaining: Installed restricted-evidence and stale-reference qualification remain open.

  Acceptance: Link only currently authorized records; preserve historical evidence without granting source access.

- [ ] **OPS-018 — Incident response-readiness projection** · P0

  Remaining: Permitted totals/deadlines exist; installed workflow and complete recovery validation remain unqualified.

  Acceptance: Show all permitted active obligations and current recovery/stand-down requirements, with restricted/history labels.

- [ ] **PAG-001 — On-call schedules and eligible duty selection** · P0

  Remaining: Real identity/availability and installed route selection remain unqualified.

  Acceptance: Select currently eligible scoped primary/secondary/fallback duty and reject revoked or ended duties.

- [ ] **PAG-002 — Weekly and alternating rotations** · P0

  Remaining: Installed calendar/browser and mixed-version qualification remain open.

  Acceptance: Project exact rotation occurrences and preserve stable duty identity through replay.

- [ ] **PAG-003 — Timezone and DST decisions** · P0

  Remaining: Live operator/timezone data compatibility remains unqualified.

  Acceptance: Exercise skipped/repeated hours with approved explicit decisions and correct UTC duty boundaries.

- [ ] **PAG-004 — Exceptions and atomic replacement shifts** · P0

  Remaining: Real commit races/cutover and coverage-loss qualification remain open.

  Acceptance: Cut over or withdraw exact replacement duties atomically; preserve attempted-page identity.

- [ ] **PAG-005 — Primary, secondary and fallback paging** · P0

  Remaining: Actual recipient delivery/engagement and independent fallback remain unqualified.

  Acceptance: Dispatch to declared recipients and demonstrate fallback when the primary gateway is unavailable.

- [ ] **PAG-006 — Acknowledgment deadlines and escalation** · P0

  Remaining: Live acknowledgment/escalation races and restart qualification remain open.

  Acceptance: Race acknowledgment with escalation; preserve original deadlines and exactly recorded outcomes.

- [ ] **PAG-007 — Retry, lease and ambiguous outcome handling** · P0

  Remaining: Real accepted-but-response-lost and stale-worker gateway tests remain unqualified.

  Acceptance: Lose a gateway response after acceptance; retain delivery uncertainty and original obligations.

- [ ] **PAG-008 — Authenticated gateway callbacks** · P0

  Remaining: Actual gateway authentication/replay and ordering qualification remain open.

  Acceptance: Reject forged/stale/mismatched callbacks and distinguish transport, delivery and human acknowledgment.

- [ ] **PAG-009 — Reviewed final-fallback resend** · P0

  Remaining: Real duplicate-risk review and recipient evidence remain unqualified.

  Acceptance: Independently approve a resend with new delivery identity while retaining historical deadlines/callback boundaries.

- [ ] **REP-001 — Scoped metadata reports and CSV export** · P0

  Remaining: Installed query budgets, authorization and spreadsheet handling remain unqualified.

  Acceptance: Reproduce declared metadata formulas with current scope and bounded escaped CSV output.

- [ ] **SEC-001 — Workspace membership, RBAC and site scoping** · P0

  Remaining: Live API/worker/concurrent authority qualification remains open.

  Acceptance: Attempt cross-workspace/site reads, mutations and jobs under current/revoked authority; all are denied.

- [ ] **SEC-002 — Forced PostgreSQL RLS and runtime roles** · P0

  Remaining: Standalone SQL exists; live pgx/pool/concurrent worker qualification remains open.

  Acceptance: Exercise non-owner runtime roles and pooled concurrent transactions without scope leakage or bypass.

- [ ] **SEC-005 — Session revocation and recovery access fencing** · P0

  Remaining: Installed identity/cache/worker revocation races remain unqualified.

  Acceptance: Revoke sessions/credentials and reject in-flight/replayed privileged actions across restart and recovery.

- [ ] **SEC-010 — Audit trail and scoped evidence** · P0

  Remaining: Installed protected storage/export and completeness qualification remain open.

  Acceptance: Retain authorized mutation provenance and detect declared alteration relative to trusted reference.

- [ ] **SEC-013 — Signed source and access checkpoints** · P0

  Remaining: Separate-key evidence exists; live custody/publication/restore acceptance remains unqualified.

  Acceptance: Verify source/access bindings under independent keys and reject mismatched installation/checkpoint identities.

- [ ] **SEC-022 — Workspace activation, pause and archive** · P0

  Remaining: Installed lifecycle/current-authority and full removal acceptance remain unqualified.

  Acceptance: Pause/archive a workspace and fence new jobs/pages while preserving authorized evidence.

- [ ] **SEC-025 — Restricted operational notes and independent reviews** · P0

  Remaining: Audience/approval foundations exist; installed export/revocation and separation-of-duty remain unqualified.

  Acceptance: Restrict note/history access by current authority and reject self-review where independent approval is required.

- [ ] **TEL-001 — Approved Telegraf enrollment and configuration** · P0

  Remaining: Real identity, plugin and operator commissioning remain unqualified.

  Acceptance: Enroll and independently approve a scoped collector; reject changed or revoked configuration at use.

- [ ] **TEL-007 — Collector freshness and selected-value coverage** · P0

  Remaining: Accepted-source/configuration-bound check freshness and atomic operational admission exist; oldest queued age and installed disconnect/replacement/credential/failure qualification remain open.

  Acceptance: A healthy heartbeat cannot substitute for missing selected samples; old/unbound clocks cannot become current under a bound collector profile, and failed admission cannot commit partial coverage/recovery.

- [ ] **TEL-022 — Retained device check evidence history** · P0

  Remaining: Retained accepting-definition history exists; installed provenance/retention/browser/storage qualification remains open.

  Acceptance: Read chronological/exact-check evidence with original admission/profile provenance and current site authorization.

- [ ] **UI-001 — Priority command center** · P0

  Remaining: Installed operators, live update and response prioritization remain unqualified.

  Acceptance: Show server-ranked permitted work with original deadlines, ownership and evidence uncertainty.

- [ ] **UI-004 — URL state and deep-link restoration** · P0

  Remaining: Full browser reconnect/authorization and link restoration remain unqualified.

  Acceptance: Reload/deep-link scoped search/filter/page/selection and reject unavailable unauthorized selections.

- [ ] **UI-005 — Server-side whole-query queue sorting** · P0

  Remaining: Live pagination/concurrency and operator acceptance remain unqualified.

  Acceptance: Sort the full eligible queue with query/authority-bound pages, deterministic ties and no misleading stale results.

- [ ] **UI-018 — Pending-batch recovery and verified results** · P0

  Remaining: Same-tab fixture evidence exists; full installed/cross-device attempt recovery remains open.

  Acceptance: Reload or reauthenticate after ambiguous batch submission and release pending state only after complete valid outcomes.

- [ ] **UI-021 — Scoped live streams and reconnect continuity** · P0

  Remaining: SSE/cursor and collector request/context guards exist; installed reconnect, revocation, failed-refresh and stale-result browser qualification remain open.

  Acceptance: Reconnect using scoped cursors, reject foreign streams and superseded replies, clear failed-refresh samples and refresh safely after revocation or missed history.

- [ ] **UI-022 — Monitoring evidence and change-history investigation** · P0

  Remaining: Lazy history panels exist; complete browser paging/focus/permission acceptance remains open.

  Acceptance: Inspect scoped device receipts and detector changes with retained provenance and explicit missing history.

- [ ] **OPS-003 — Known-error database** · P1

  Remaining: Real recurrence linking/search and access qualification remain open.

  Acceptance: Publish reviewed known errors and link scoped incidents without exposing restricted evidence.

- [ ] **UI-003 — Navigation palette and dashboard navigation** · P1

  Remaining: Installed keyboard/focus and operator usability remain unqualified.

  Acceptance: Navigate supported modes through keyboard and palette with preserved scoped selection.

- [ ] **UI-017 — Theme and density preferences** · P1

  Remaining: Installed contrast/viewport/identity persistence remain unqualified.

  Acceptance: Restore selected theme/density and maintain accessible critical status at supported sizes.

## Documentation and licensing follow-ups

20 November anomaly continuation: `scripts/generate-openapi.py` currently writes
the contract even when passed `--check`; it has no read-only check mode.
Implementation: `NOT_STARTED` for that tooling follow-up. Verification: `PASSED`
for source/command inspection only. Qualification: `NOT_APPLICABLE`.
Blocker: `NONE`. Next action: implement an explicit read-only comparison mode
in a separately authorized tooling task; existing contract tests remain distinct
from generation. Anomaly work generated the contract and ran its tests accurately.

14 November 2026, found during [ENG-004](task.md#eng-004--professional-readme). These are documentation/release follow-ups outside the README rewrite; they do not change catalogue IDs, baseline counts or product qualification.

- [x] Repair log subsystem deployment guidance. The missing [deployment guide](docs/log-intelligence/DEPLOYMENT.md) now documents local development provisioning/startup, protected spool/key/password permissions, quotas, retained-secret recovery and the existing isolated Compose/syslog profiles. Implementation: `IMPLEMENTED`. Verification: `PASSED` for affected links/commands and the local configuration/service checks in [LOG-LOCAL-001](task.md#log-local-001--local-log-store-and-protected-spool--14-november-2026); Compose commands are source-reconciled, not deployed in this increment. Qualification: `NOT_APPLICABLE` for documentation. Blocker: `NONE`. Evidence: guide, development navigation and actual local-service report; the earlier absent-file inspection remains historical. Next action: documentation repair complete; installed source/recovery/production gates remain separate.
- [ ] Declare repository-wide licensing before distribution. No root project license is present; retained third-party code includes its own license. Implementation: `NOT_STARTED`. Verification: `PASSED` for root/tracked-notice inspection only. Qualification: `NOT_APPLICABLE`. Blocker: project owner's licensing decision. Evidence: root file inspection and `git ls-files '*LICENSE*' '*License*' '*NOTICE*' '*COPYING*'` show the retained Telegraf WAL license without a project-wide declaration. Next action: obtain the owner's license/distribution decision and reconcile it with dependency notices; do not infer terms from private package metadata or third-party notices.

## Operator refinements from the supplied Elastic screens

14–15 November 2026. The user's subsequent “do them all” authorized four bounded
extensions of existing log/alert/inventory/incident work. No catalogue IDs were
added. [Screen assessment](docs/reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md)
retains original image hashes; the [implementation report](docs/reports/OPERATOR-EXPLORATION-REFINEMENTS.md)
and OPS-UI-001 in [task.md](task.md) retain source-bound verification and limits.

- [x] Extend Log Explorer with an authorized searchable field catalogue,
  selected columns and a histogram tied to its exact query/time/snapshot.
  Implementation: `IMPLEMENTED` for normalized/page-observed fields, selected
  columns, page statistics and exact query/time/as-of histogram brushing.
  Verification: `PASSED` for component/browser and actual localhost indexed
  query scope in the report. Qualification: `PILOT_VALIDATED` for that scope.
  Blocker: `NONE`. Next action: complete human operator acceptance; fleet-wide
  field discovery/aggregation is outside this bounded page contract.
- [x] Add scoped rule-health counts and rule/group filters to Alerts;
  distinguish disabled, errors, suppression and unknown coverage.
  Implementation: `IMPLEMENTED` for bounded authorized log/numeric/evidence-gap
  configuration/evaluation counts and persisted rule/group queue identities.
  Verification: `PASSED` for scope/unknown/error tests, browser filters and actual
  localhost configured-rule queries. Qualification: `PILOT_VALIDATED` within
  that declared scope. Blocker: `NONE`. Next action: operator acceptance;
  enabled configuration does not certify monitoring coverage.
- [x] Add a metric grid/table for infrastructure using actual per-host values,
  units, site authorization and freshness; preserve absent/stale states.
  Implementation: `IMPLEMENTED` for paged approved Linux Telegraf total-CPU
  busy/memory-percent queries, with four concurrent reads and table alternative.
  Verification: `PASSED` for identity/unit/ambiguity/zero checks and actual VM
  query/display scope. Qualification: `PILOT_VALIDATED` for labeled localhost
  telemetry fixtures, not real sampling/fleet capacity. Blocker: `NONE` within
  this contract. Next action: separately define native/fleet metric support.
- [x] Extend incidents with reviewed templates and ownership/status/priority
  filters. Implementation: `IMPLEMENTED` using existing versioned runbooks,
  independent current review, expiry/retirement and retained incident provenance.
  Verification: `PASSED` for stale/self-review/cross-site/revoked/expiry negatives,
  SQL/memory paging and actual PG/browser persistence/reload/retirement scope.
  Qualification: `PILOT_VALIDATED` for that localhost scope. Blocker: `NONE`.
  Next action: independently reviewed human response-workflow acceptance.
- [x] Add cohort-defined incident closure summaries. Implementation:
  `IMPLEMENTED` — additive audited current-closure report, exact duration/mean,
  reopening fences, sample/exclusion counts, appended CSV and UTC/site console
  summary. Verification: `PASSED` for scoped race/vet/component/build/API/browser
  and disposable PG/actual HTTPS/built-console checks. Qualification:
  `PILOT_VALIDATED` only for that labeled recorded-closure workflow. Blocker:
  `NONE`. Next action: human acceptance of the cohort/coordination-time semantics;
  production identity, source clocks and high-volume reporting remain separate.
  Evidence: [OPS-UI-002 report](docs/reports/INCIDENT-CLOSURE-SUMMARIES.md).
- [ ] Qualify a general protected-original-to-index rebuild/census. This
  SEC503 increment repairs definitely missing network copies on authorized
  exact replay; it does not discover every lost copy, rebuild all log sources,
  rewrite existing older projections or certify multi-store restore.
  Implementation: `NOT_STARTED` for general rebuild. Verification: `PARTIAL`
  — real VictoriaLogs crash/replay evidence establishes the bounded network
  repair path only. Qualification: `UNQUALIFIED`. Blocker: reviewed restore,
  retention, source scope and complete census contract. Next action: design a
  bounded audited rebuild from existing originals and receipts without adding
  a second authoritative store. Evidence: [SEC503 report](docs/reports/SEC503-REAL-STORE.md).

## Work log

### UI-014 / DASH-UI-001 — shared-style acceptance follow-up, 20 November 2026

The UI-LOG-012 broader fixture run has two unresolved cases in
`artifacts/verification/investigation-workflow-20261120/browser-03.log`:
`log-intelligence.spec.ts` expects a 13px message font while current shared
typography renders 14px; `investigation-keyboard.spec.ts` at enlarged text cannot
open navigation because the wallboard button overlaps/intercepts its target.
These are outside the bounded investigation handoff; concurrent visual edits
and existing assertions were preserved. No baseline reproduction against an
unchanged checkout was run, so this record does not attribute their origin.

Implementation: `NOT_STARTED` for these two remediation items. Verification:
`FAILED` for that broader acceptance scope (32 passed/two failed); the new
workflow's separate results are in [its report](docs/reports/ENTERPRISE-INVESTIGATION-WORKFLOW.md).
Qualification: `UNQUALIFIED`. Blocker: `NONE`. Next executable action: repair
enlarged-text navigation overlap, reconcile the font assertion with the approved
centralized typography role, then re-run both named cases without forcing clicks,
weakening accessibility checks or overwriting concurrent design work.

Log-rule controls follow-up (20 November): the scoped Enable/Disable/ATT&CK
workflows pass, but the broader production-browser selection has27 passes/two
explorer failures. The message-font assertion again expects13px while rendering
14px; the refined-explorer test also expects `Auto refresh · 10 seconds` inside
`.log-operator-status`, although the current toolbar places it elsewhere. Both
failures reproduce with the retained pre-change LogIntelligence component via a
Vite source overlay over the preserved current frontend; this does not prove
their origin in a pristine checkout. Preserve the current functional controls
and reconcile approved typography/toolbar accessibility with the assertions.
[Evidence](artifacts/verification/log-rule-controls-attack-20261120/summary.json).

21 November active-console continuation: ADR-050's concurrent Svelte migration
archived the React explorer and these two tests. Their old failures remain
historical; this is not a passing rerun or closure of full explorer acceptance.
The bounded rule-control/ATT&CK route is now present in the active console,
with10 frontend checks and9 production-browser cases passing. Full explorer
feature parity and equivalent typography/refresh acceptance remain in the
separately authorized migration work; do not restore archived code just to rerun
old selectors. [Current evidence](artifacts/verification/log-rule-svelte-continuation-20261121/summary.json).

21 November bounded explorer continuation: active Svelte messages now use the
shared technical-font tokens and `Auto refresh · 10 seconds` has an accessible
native checkbox label. New independent browser cases verify sizing, keyboard
mobile scrolling, an explorer Axe scan, refresh pauses, scoped paging and
original clearing; they do not rerun or convert the archived failures. The
final 20-case Chromium selection and 20 frontend checks pass after restoring a
neighboring P 0 branch found during integration review. Actual local masked
search and Next/Previous also pass with all 33 rule records unchanged.
Implementation: `IMPLEMENTED` for the bounded explorer replacement. Verification:
`PASSED` for its declared helper/browser/local-search scope. Qualification:
`UNQUALIFIED` for full migration, global/enlarged-text accessibility, independent
operator acceptance and production. Blocker: `NONE` for the increment. The old
navigation-overlap failure remains historical and is not closed by this work.
Next candidate: scope remaining histogram/export/save/streaming/incident-evidence
parity and representative installed accessibility acceptance.
[Report](docs/reports/LOG-EXPLORER-REFINEMENT.md#active-svelte-explorer-continuation--21-november-2026),
[source/results](artifacts/verification/svelte-log-explorer-20261121/summary.json).

### DASH-UI-001 — dashboard audit execution and remaining dashboard contracts

The [all-destination audit](docs/reports/DASHBOARD-UI-UX-AUDIT.md) records existing
dashboards and missing topology/network/IPAM, SLA/SLO/error-budget, capacity,
application/trace/synthetic, database/container/virtualization, backup/recovery,
security/certificate/hardware/environment and executive/customer dashboards with
their real backend prerequisites. Implementation `IMPLEMENTED` for the fixed
directory, three recorded-context overviews, dedicated existing metric-grid entry
and audited responsive/accessibility/freshness/unknown-state fixes. Verification
`PASSED` for210 component/77 fixture browser tests, typing/build/catalogue/link/
diff scope; qualification `UNQUALIFIED` for installed/production; blocker `NONE`
for this increment. [Task](task.md#dash-ui-001--dashboard-audit-and-available-data-execution--15-november-2026)
retains exact evidence and earlier failures. Existing work preserved.

UI-008/UI-009 remain missing governed dashboard/widget definitions, bound queries,
persistence and audience lifecycle. Fixed UI-010 wallboard exists and is now
classified partial; display-session/full installed acceptance remains open.
Next: installed current-site/revocation acceptance, then UI-009 contracts before
UI-008 implementation. Record-only follow-up: the current871.88kB JS bundle needs
measured loading/code-splitting work; this audit did not suppress the build warning
or expand into unrelated performance implementation.

Roadmap/code recheck IMPLEMENTED: eight primary modes, all29 destinations retained,
fixed dashboards under Command center. Current typing/build,210 component and78
browser fixture tests pass; added-check verification PARTIAL because existing
centralized-typography lint fails; installed/product qualification UNQUALIFIED.
Original evidence retained; the report crosswalk and separate recheck manifest
identify current code, remaining UI-007/UI-010 acceptance, UI-008/UI-009 contracts,
INT/REP measurement gaps and open G0–G6 gates. No broader roadmap execution.

### DASH-UI-001 / typography lint reconciliation follow-up

Historical state at the dashboard recheck: `npm run check:ui-assets` FAILED
before reaching font-integrity/license checks because token-based `font:
var(--type-body)` was in `command-palette.css`. The then-next action was to
reconcile component typography with centralized roles. That follow-up has since
been completed as part of REPO-AUDIT-001; the current lint and all29 font
integrity/license/package checks pass. See [the repository audit](docs/reports/REPOSITORY-AUDIT-2026-11-17.md).
The original failure evidence remains retained; the typography policy was not
weakened.


| Date | Task | State | Files / evidence |
| --- | --- | --- | --- |
| 2026-11-14 | Backlog creation | Complete | This file; all 309 IDs retained and 250 implementation tasks listed |
| 2026-11-14 | REP-006 | Next | First new feature selected because acknowledgement, scope and reporting foundations already exist |
| 2026-11-15 | ENG-002 / SEN-FIM-INCIDENT-030 | IMPLEMENTED; scoped verification PASSED; bounded PILOT_VALIDATED | [Actual-process incident/retry/rollback report](docs/reports/SENTINEL-FIM-INCIDENTS.md); full Linux/platform remains unqualified |

### Recorded incident follow-up

ENG-002 / INC-PRIORITY-VALIDATION: implementation `NOT_STARTED`, verification
`NOT_RUN`, qualification `UNQUALIFIED`, blocker `NONE`. The existing generic
incident creation branch in `backend/internal/platform/actions.go` uses substring
priority matching and can accept a multi-value string. The FIM incident endpoint
now enforces one exact enum value. Next action: tighten generic incident validation
and verify a bounded ordinary-create API regression. This source-inspected gap is
separate from the completed FIM incident slice and active storage qualification.

### SEN-TRANSPORT-001 — bounded native paced uploads (ENG-002/TEL-003/TEL-020)

Implementation `IMPLEMENTED`; verification `PASSED` within
[the source-bound transport report](docs/reports/SENTINEL-PACED-TRANSPORT.md).
Qualification `PILOT_VALIDATED` for the existing-bandwidth native/mTLS/PostgreSQL30/
VM pressure/restart regression; sustained low-rate native/store and full Linux
remain `UNQUALIFIED`. Blocker `NONE`. Native349 library race events/two excluded
kernel/dpkg skips, platform3+9/zero skips, installed3/zero skips, scoped vet/builds
pass. Old timeout, invalid fixture, concurrent compile and default /tmp ENOSPC
failures are retained. Finite wall/certificate/caller deadlines and one telemetry/
one control slot keep network stalls bounded while intentional pacing no longer
exhausts the network timeout. No migration/new endpoint/service/production action.

Next: qualify actual low-rate native/store drain and live/control progress with
measured workload/resources; retain the existing metric replay work. Separate
log/typed fairness and checkpoint-aware rejection/loss accounting remain absent.
Very slow maximum-size in-flight payloads can delay other telemetry and renewal/
maintenance until bounded completion; this is a workload/release limit, not a
loss-free live/fleet guarantee.

### SEN-TRANSPORT-002 — actual minimum-rate system-source replay (ENG-002/TEL-003/TEL-020)

Implementation `IMPLEMENTED` for the installed harness; verification `PASSED` for
[installed002](docs/reports/SENTINEL-MINIMUM-BANDWIDTH.md); bounded qualification
`PILOT_VALIDATED`, full Linux/platform `UNQUALIFIED`; blocker `NONE`. Actual full
configured1063-measurement system profile,1024B/s/one-second network budget, two
retained original records through SIGKILL/reaped/new native process, current receipt
before history, approved config2,18 heartbeats, exact SQL/protected originals and
actual VM query pass. Historical drain560.257s; native CPU0.197208% average/19.08MB
peak RSS/eight threads, bounded queue; two current files stay unacknowledged and
authenticated. One required test/zero skips, clean Go/runner exits, vet/builds and
818 archived inputs. Failed first cached-config assumption is retained. No product
behavior/API/schema/dependency or production change. Next: checkpoint-aware log/
typed admission/gap accounting, existing full/core/estate/release/recovery gates.

### Existing native CPU utilization requirement — historical source reconfirmation

Implementation `NOT_STARTED` for explicit native utilization gauges; verification
`NOT_RUN` for behavior (source inspected only); qualification `UNQUALIFIED`;
blocker `NONE`. [Inspection identities](artifacts/verification/sentinel-native-cpu-gap-inspection-001.json)
confirm `SystemCollector` emits `cpu.time` ticks and exact transition metadata;
Runner/outbox preserve those fields and VM projection uses raw float64 values at
millisecond timestamps. The existing AETHER Sentinel audit already marks CPU
utilization percentages missing. Generic operator-authored query support is not
assessed here; source availability is not percentage coverage. Next collector
step: implement deterministic aggregate/per-core utilization using valid complete
counter intervals, exclude already-included guest ticks, preserve raw exact values,
withhold percentages on baseline/boot/reset/unordered/gap cases and test actual
kernel→native→receipt/store consumers. Do not mark this gap closed from the raw
1063-measurement profile or the transport resource benchmark.


### SEN-STORAGE-004 — typed snapshot refusal accounting (ENG-002/TEL-003/TEL-020)

Implementation `IMPLEMENTED`; verification `PASSED` for final source-bound native358/API89 race events, six kernel cases, one actual daemon/PostgreSQL30 pilot,196 frontend/29 Python checks and vet/builds; two native/13 platform external skips are explicitly excluded. Bounded logical-capacity loop `PILOT_VALIDATED`; full Linux/platform `IN_PROGRESS / UNQUALIFIED`; blocker `NONE`. [Report](docs/reports/SENTINEL-TYPED-CAPACITY.md) pins73 companions and failure history. Independent typed software/FIM refusal lower bounds survive SIGKILL, exact original replay and both collectors' disablement; current ingestion scope still applies. No migration/production operation. This closes absent typed snapshot refusal reporting only, not exact source loss, enrolled typed kernel ENOSPC, log checkpoints or estate/fleet/release qualification. Next: implement checkpoint-aware log backpressure/gap accounting; unread bytes remain retryable and are not automatically counted as dropped events.


### SEN-STORAGE-005 — checkpoint-aware log pressure/gap reporting (ENG-002/TEL-003/TEL-020)

Implementation `IMPLEMENTED`; scoped verification `PASSED`; bounded native/logical-pressure/mTLS/non-owner PostgreSQL30/VictoriaLogs qualification `PILOT_VALIDATED`; full Linux/platform `IN_PROGRESS / UNQUALIFIED`; blocker `NONE`. [Report](docs/reports/SENTINEL-LOG-ACCOUNTING.md) pins the final829-input source, eight primary/77 companion hashes and retained failures. Separate blocked attempts/attempted bytes, source-gap and oversized reads survive restart; no source checkpoint advances on ordinary capacity and successful polls/disablement do not erase observations. Integrity/write uncertainty stops capture/delivery; failed close propagates.372 native/106 API/nine CLI race events, six separate actual kernel cases, one installed test/zero skips,197 frontend/31 Python checks and vet/builds pass in named scopes. Two native/14 API installed tests are explicitly excluded, not passing qualification. Earlier full-backend failure records stay failed/incomplete.

This closes absent checkpoint-aware log reporting only. Attempts are lower bounds and repeated reads can count again; no exact distinct event-loss claim. Next: enrolled log/typed kernel pressure through actual receipt stores; real journald retention/distributions, whole-network/fleet/resources, explicit CPU/core utilization, supported estate, signed releases and coordinated actual recovery remain open. No migration/new endpoint/production operation.


### SEN-STORAGE-006 — enrolled log/typed kernel pressure (ENG-002/TEL-003/TEL-020)

Implementation `IMPLEMENTED` for harness/runner; scoped verification `PASSED`;
bounded six-case recovery `PILOT_VALIDATED`; full Linux/platform `IN_PROGRESS /
UNQUALIFIED`; blocker `NONE`. [Report](docs/reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md)
pins829 final frozen inputs/nine primary/57 companions and failed history. Actual
byte/inode ENOSPC for file logs, image dpkg inventory and explicit-file FIM passes
native crash/restart, exact original/receipt and identity/checkpoint/accounting,
lost committed reply and fresh ACKs; actual VictoriaLogs query/isolation for logs.
Final installed003seven pass events/zero skips/clean exits/cleanup; native372/API106
races/two and15 itemized exclusions plus five parser checks/formatting pass.
No product/API/schema/migration/dependency or production action. This supersedes
pending bounded enrolled log/typed ENOSPC above only. Previous full-backend races
stay FAILED/incomplete. tmpfs does not prove media/power/host/key survival; file
log fixture content does not qualify security events. Next: existing native
aggregate/per-core CPU utilization with complete exact intervals, guest/reset/gap/
boot/time semantics and actual kernel→native→receipt/store qualification. Remaining
security/systemd/estate, whole-network/fleet/resources, signed packages/update/
rollback and coordinated actual originals/keys/stores recovery remain open.

Seven additional frozen pressure/log-accounting parser/API compatibility checks
pass in parser-compatibility002; missing OpenAPI prerequisite failure001 is
retained. Aggregate002 pins57 companions, including the earlier handoff check.


### Native CPU utilization and interrupted-write follow-up

SEN-CPU-001 implementation **IMPLEMENTED**, scoped verification **PASSED**,
qualification **PILOT_VALIDATED**, blocker **NONE** for the increment.
[Report](docs/reports/SENTINEL-CPU-UTILIZATION.md) and
[contract](docs/sentinel/CPU-UTILIZATION.md) supersede absent explicit CPU
percentages in the historical source confirmation above. Exact aggregate/core
counter ratios, valid-interval omission and receiver consistency checks are now
implemented. Native395/API127 race events with named two/16 exclusions and actual
installed003one pass/zero skips prove33 CPU rows, exact published-original replay,
three fresh receipts and lost-reply identity. Eight parser/23 API checks, frozen
vet/build/regeneration/formatting and complete owned cleanup pass;63 companion
pins retain failed002 and all source captures. VM projection remains float64/ms.
Full Linux/platform remains IN_PROGRESS/UNQUALIFIED; full-backend races FAILED/
incomplete, supported estate/security/systemd/fleet/resources/signed packaging/
update/rollback/uninstall/coordinated actual recovery remain open.

SEN-STORAGE-007 implementation **NOT_STARTED**, verification **NOT_RUN**,
qualification **UNQUALIFIED**, blocker **NONE** for investigation/development.
[Plan](docs/plans/SENTINEL-INTERRUPTED-PUBLICATION.md) prioritizes unknown staging
that prevents restart after an interrupted private write. Failed CPU002 has no
retained exact spool state; staging causation is unproven. Source independently
confirms startup preserves/refuses unknown staging. Final CPU acceptance uses a
settled publication barrier and cannot close arbitrary-write recovery. Next:
controlled write/fsync/link/rename/checkpoint interruption with preserved evidence,
then compatible authenticated reconciliation without deleting ambiguous originals.


### SEN-STORAGE-007 — interrupted publication, current progress

15 November approved-configuration increment: implementation `IMPLEMENTED`,
verification `PASSED` for790 native/128 API race events (nine/16 named exclusions),
36 controlled SIGKILL cases and14 actual byte/inode ENOSPC cases (zero skips),
scoped vet/builds and27 API/evidence checks; qualification `UNQUALIFIED` for
installed/production operation; blocker `NONE`. [Report](docs/reports/SENTINEL-APPROVED-CONFIGURATION.md)
and [aggregate](artifacts/verification/sentinel-configuration-final-001.json) pin
signed desired/legacy configuration, exact-prior local recovery and renewed-cache
continuity without lowering fresh-selection or replacement fences. Historical
full-backend replay002 is terminal `FAILED`, with corrected configuration tests
passing separately. Full parent remains `IN_PROGRESS / PARTIAL / UNQUALIFIED`.
Next: installed non-owner SQL/native-process configuration/legacy/renewal-before-
apply acceptance, then existing filesystem/estate/release/recovery gates.

Implementation **IN_PROGRESS**, verification **PARTIAL**, qualification
**UNQUALIFIED**, blocker **NONE** for development. [Report](docs/reports/SENTINEL-INTERRUPTED-PUBLICATION.md)
supersedes the NOT_STARTED follow-up above.51 preserved component baseline cases
reproduce33 staging refusals. Anonymous metric/typed record publication now passes
all16 candidate record boundaries;10 metadata stages remain refused.397 library/
three API races, six kernel cases, two enrolled metric/six enrolled log/software/
FIM regressions, three parser negatives and scoped vet/builds pass with explicit
exclusions/failed attempts/307 companion pins and owned cleanup. Actual-store
pressure compatibility is bounded evidence; component syscall overlays do not
qualify arbitrary installed process interruption. Full Linux/platform stays
IN_PROGRESS/UNQUALIFIED, full-backend races FAILED/incomplete.

Metric/typed complete authenticated checkpoint candidates now validate prior
state/key/identity/content, owner originals/receipt/sequence/history/marker and
accounting before promotion.124 preserved controlled crash/recovery cases,10 actual
byte/inode ENOSPC recovery cases,443 native race events/three itemized exclusions
and15 frozen parser checks pass. Actual enrolled regression status/pins and
retained failed setup/parser attempts are in the report.

Next: integrate log publication/checkpoint recovery with exact original/cursor/
occurrence/accounting validation and controlled recovery interruption tests. Log/bootstrap/identity/configuration/renewal and filesystem/proc/estate/
actual-store qualification remain incomplete. Preserve unknown legacy staging and
private retained queues; no destructive cleanup or production operation.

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


### DEV-START-001 — local standalone Sentinel conflicts with development launcher

Observed15 November2026 during [DEV-COMPILE-001](task.md#dev-compile-001--sentinel-unused-import-startup-repair--15-november-2026):
loopback ports can be free while a previously started standalone Sentinel still
holds the retained local identity lock. `make dev` then compiles/starts API but
its new Sentinel exits with `sentinel_instance_active`, shutting down the launcher.
Implementation: `NOT_STARTED` for improved launcher diagnostics/preflight.
Verification: `NOT_RUN` for a proposed change; actual conflict observed with
pre-existing PID3866187 and `make dev` exit2. Qualification: `UNQUALIFIED`.
Blocker: `NONE` for future investigation; ownership approval required before
stopping a pre-existing collector. Next action: inspect safe identity-lock
preflight/diagnostics without deleting lock files, bypassing exclusivity or
silently terminating unrelated collectors. Existing process and data preserved.

### LOG-UI-001 — log operator workspace completion and independent gates

Implementation `IMPLEMENTED` for the [workspace/startup/aggregate increment](docs/reports/LOG-OPERATOR-WORKSPACE.md);
scoped verification `PASSED`, read-only local API/store/default-browser qualification
`PILOT_VALIDATED`, blocker `NONE`. Compact queries/facets, deterministic bounded
patterns, stacked severity brushing, forensic context and bounded stream/freeze
reuse existing identities, originals and investigation custody. The configurable
startup allowance preserves original/quota validation. One aggregate owns matching
volume/total/severity during asynchronous index catch-up; separate reads do not
establish immutable external-index snapshots. Evidence and dated actual counts
are in [the manifest](artifacts/verification/log-operator-workspace.json).

Final host profile loaded the fixed backend and authenticated reads passed. Next:
installed stream/current-session/reconnection
and original-custody acceptance. Native HTTPS per-agent tokens with optional mTLS
remain `IN_PROGRESS / PARTIAL / UNQUALIFIED` within the authorized Sentinel task;
existing native certificate requirements remain enforced until the complete token
identity/issuance/revocation/queue compatibility design and negatives are implemented.
Supported parser packs, source timestamps for unparsed formats, sustained budgets,
host-loss/store/key recovery and production qualification remain open. Preserve
historical failure counters and unavailable original-key generations. Governed
widget/custom dashboard and domain measurement prerequisites remain in the existing
dashboard audit; this increment does not execute those independent backlogs.

### ROADMAP-RECOVERY-002 — database qualification and remaining recovery gates

Implementation `IMPLEMENTED` for the [pilot runner improvements](docs/reports/ROADMAP-RECOVERY-CLI.md);
verification `PASSED` for four current CLI smokes/four helper tests and explicit
129-event race/47-case real SQL database scope, `PARTIAL` for full recovery.
Qualification `PILOT_VALIDATED` only for the disposable PostgreSQL17 archive/
GnuPG/restored-data/isolation boundary; full platform remains `UNQUALIFIED`.
Blocker `NONE` for independent development; full shared platform compilation
failed on a concurrent native edit, which is preserved for its owner.

The earlier full attempt also encountered one native-specific SQL fixture case;
its failure is retained. Final database-only scope explicitly excludes that case
and three platform/five operator workflows; no broad gate is closed. Existing
SEC-014/DEP-010/011/013/014/021 statuses remain partial. Next: full installed
quarantine/installation/current-content platform qualification after the compile
repair, then current-session/OIDC/browser, actual monitoring-loop and coordinated
SQL/metric/log-original/key/store restoration, PITR/HA/offline release and
independent acceptance. Do not change native source or operating processes to
obtain a pass. The [aggregate](artifacts/verification/roadmap-recovery-cli-20261115/summary.json)
retains actual successes/failures, frozen/current-source comparisons and cleanup.

### ROADMAP-INSTALLED-003 — technical installed scopes and remaining gates

[Five installed component scopes](docs/reports/ROADMAP-INSTALLED-LOOP.md) now
pass: real monitoring/paging/incident/clear loop, Debian13 Linux API/store outage/
Telegraf WAL replay, deferred COMMIT/API SIGKILL recovery, full selected platform
database recovery and real-API keyboard/reload/reconnect/axe browser workflow.
Implementation `IMPLEMENTED` for pilot-runner native exclusion/evidence; scoped
verification `PASSED` (9/6/5 stages;4+5 required platform tests;47 SQL cases per
pilot;17 browser checks), scoped qualification `PILOT_VALIDATED`, blocker `NONE`
for independent development. Source and build archives/cleanup are retained.

GOV-001/G1 and full SEC/TEL/UI/DEP acceptance remain open: controlled probe/test
gateway/SQL identities, scripted browser and accelerated cadence do not establish
organizational devices/IdP/human recipients, screen-reader use, real source/store
key recovery, HA/PITR/scale or signed offline release. User names Sanad as
installation/operator/reviewer; actual estate/IdP/gateway details and separate
independent reviewer remain open. Next: installed local OIDC/current-session
revocation/browser qualification and coordinated real originals/keys/SQL/VM/VL
restore, then remaining deterministic capabilities and enterprise gates.
Preserve Sentinel owner/code/processes and the explicit native SQL exclusion.


### SEN-TRANSPORT-032 / SEN-INSTALLED-001 — installed transport and service continuity

Implementation `IMPLEMENTED` for exclusive approved HTTPS-token transport,
new-key proof, explicit current-user journal scopes and shared bounded trusted
helpers. Verification `PASSED` for native/API/UI/component and declared actual
non-owner PostgreSQL/native/hardened-user-service/journal scopes in the
[report](docs/reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md); bounded qualification
`PILOT_VALIDATED`. Full Linux/full Sentinel remains `IN_PROGRESS / PARTIAL /
UNQUALIFIED`; blocker `NONE` for safe development. No schema/store/dependency or
production operation, and the existing local mTLS agent remains unchanged.

The previous zero-ACK development observation is superseded only by actual delivery
progress:388 ACKs/390 captures in30s, near-capacity9997→9999/10000 retained events
and two unavailable inputs. Next: measure/resolve source gaps and durable capture/
ACK/drain costs without clearing queues or broadening permissions, then finish
ADR-029 signed Debian build/verify/install/update/compatible rollback/uninstall
in disposable roots. Prepared system account/unit provisioning, full estate/
resources/fleet/families/Windows/macOS/coordinated actual originals/keys/SQL/VM/VL
recovery and production publisher/approval gates stay open. The full API-contract
check's unrelated dashboard route error and static missing-package diagnostic
remain retained; neither is relabelled passing by scoped native qualification.


### ROADMAP-IDENTITY-004 — installed identity and remaining access gates

[Report](docs/reports/OIDC-INSTALLED-ACCEPTANCE.md) and
[aggregate](artifacts/verification/roadmap-identity-20261115/summary.json):
Implementation `IMPLEMENTED` for strict production issuer/discovered endpoint/
redirect transport with15-second bounds and truthful persisted logout. Scoped
Verification `PASSED`:25 race events, one required installed008 test/11 groups,
seven actual browser flows/24 check occurrences, frozen build/vet/syntax/source/
private artifact/owned cleanup; no final skips/failures. Qualification
`PILOT_VALIDATED` for controlled Keycloak26.4.7/production-mode API/non-owner
PostgreSQL17.11/schema030/browser only. Seven failed setup/driver/product attempts
retain their original outcomes;785 source inputs/44 built files are archived.

Remaining identity scope: automatic IdP account/session revocation, provider MFA
policy enforcement, AD/LDAP/group provisioning, emergency-access/recovery, site
CA/production IdP, separate API-process/multi-replica and independent Sanad
acceptance remain `UNQUALIFIED`. IdP disable blocks new login but does not revoke
existing eight-hour app sessions; per-request local authority, expiry and persisted
logout define the implemented boundary. No new migration/API/dependency or
operating service change. Blocker `NONE` for independent roadmap development.
Next: coordinated actual encrypted originals/separately provisioned keys/SQL/VM/
VL restore and current access/hold reconciliation, then HA/PITR/signed offline
lifecycle, supported estate and remaining deterministic capabilities. Sentinel
source/processes and shared operating services remain untouched.

Discovered recovery documentation follow-up: `docs/BACKUP_AND_RESTORE_PROOFS.md`
still leads with the historical schema020/021 blocker despite executed current
schema030 database compatibility. Implementation `NOT_STARTED`, Verification
`NOT_RUN` for the documentation correction, Qualification `NOT_APPLICABLE`,
Blocker `NONE`. Next: reconcile command/source references under the coordinated
recovery task while preserving the original historical boundary and SQL-only
qualification.


### SEN-RELEASE-001 — signed Debian lifecycle and remaining release gates

[Report](docs/reports/SENTINEL-SIGNED-RELEASES.md) and
[runbook](docs/sentinel/RELEASES.md): Implementation `IMPLEMENTED` for ADR-029
inert signed package build/verify/install/update/retained compatible rollback/
uninstall and explicit pending-operation resume. Verification `PASSED` for
two actual signed builds/standalone verifications, final frozen15-test native/
dpkg suite/zero skips, seven owned SIGKILL boundaries, real dpkg lock refusal/
resume, canonical signed/installed bytes/control/database/lock/cache/version
fences and opaque mutable-byte/mode/inode preservation.570 scoped Go race
pass events/nine explicit exclusions and vet pass; original failures remain.
Qualification `PILOT_VALIDATED` only for Debian13/amd64 private dpkg roots and
opaque state/native inspection. Full Sentinel/Linux/platform remain
`IN_PROGRESS / PARTIAL / UNQUALIFIED`; blocker `NONE` for safe development.

This closes the executable signed-package development item in the preceding
SEN-INSTALLED-001 follow-up, within the stated lab boundary. Commissioned system
account/manager/enrollment after package update, publisher key custody, SBOM/
provenance, arbitrary dpkg/filesystem/power interruption, broad collector families/
estate/fleet/long resources/Windows/macOS and coordinated actual originals/keys/
SQL/VM/VL recovery remain open. No migration or production/local state operation.

Next executable reliability action — native log-health reason distinction:
Implementation `NOT_STARTED`, Verification `NOT_RUN`, Qualification `UNQUALIFIED`,
Blocker `NONE`. Source `backend/internal/sentinel/daemon.go` maps all collector
InputErrors, including ErrCapacity, to input_unavailable. Read-only live740 ACKs/
736 captures in60s retain a near10000-event queue with−4 change; the labelled
ClickHouse file is readable. Historical journal gaps are independent evidence.
Define bounded native/backend/OpenAPI/console reasons and rolling compatibility,
verify real admission versus source errors and original/receipt preservation,
then measure ACK/capture/drain/fairness costs in a disposable actual-store lab.
Preserve the running revision5 mTLS process and durability; do not clear queues,
reset keys, broaden approved sources or speculate about fsync relaxation.


### ROADMAP-MULTISTORE-005 — coordinated platform recovery qualification

Implementation `IMPLEMENTED`; verification `PASSED`; qualification
`PILOT_VALIDATED` for the controlled two-workspace/site same-host combination;
blocker `NONE` for continued independent roadmap work. [Report](docs/reports/ROADMAP-MULTISTORE-RECOVERY.md)
and [aggregate](artifacts/verification/roadmap-multistore-20261115/summary.json)
retain actual PostgreSQL17.11/schema030, VM/tools1.154.0, VL1.54.0, encrypted
original/evidence and recovered-key restore.77 SQL tables,76 metric series/
samples, two daily partitions, eight exact originals/four evidence bundles and
current access/holds/quarantine verify. Frozen installed008 one required race
pass/five phases/zero skips, compile/vet,583 source identities,80 hashes/eight
signatures/53 vendor-backup files and cleanup pass. Seven failed predecessors
remain failed. Local-auth/manual-quiescence/temporary same-host custody does not
close full F-031/F-032/F-044, DEP recovery/HA/offline or G0–G6 requirements;
native originals/identity, independent custody, hardware/host/key loss, PITR,
capacity and Sanad acceptance remain open. No production/native change.
Next executable action: PostgreSQL17 physical base-backup/WAL replay and explicit
target boundaries in new private targets, then HA/fencing/disconnected signed
lifecycle and remaining deterministic capability work.

Discovered external-tool issue — ROADMAP-VMTOOLS-SHUTDOWN: implementation
`NOT_STARTED` for an upstream/general fix; verification `FAILED` for default
vmbackup1.154.0 exporter shutdown in installed006, `PASSED` for the bounded
empty-listener workaround in installed008; qualification `UNQUALIFIED` for the
default exporter profile; blocker `NONE` for independent tooling work. Exact
pinned vendor source/logs show asynchronous metrics-server startup racing Stop
("there is no server at :8420") after copied bytes. The lab uses the existing
`-httpListenAddr=` setting for vmbackup/vmrestore. Next: reproduce/fix or qualify
an upstream version before claiming default exporter lifecycle reliability;
retain actual backup/restore/integrity checks, and never accept exit2 as success.

### ROADMAP-PITR-006 — physical PostgreSQL/WAL target qualification

Implementation `IMPLEMENTED`; verification `PASSED`; qualification
`PILOT_VALIDATED` for the bounded private PostgreSQL17.11/schema030 C/SQL_ASCII
SQL-fixture drill; blocker `NONE` for safe continued development.
[Report](docs/reports/ROADMAP-PITR-RECOVERY.md) and
[aggregate](artifacts/verification/roadmap-pitr-20261115/summary.json) retain
actual checksummed basebackup/encrypted archive/recovered key-copy restoration:
1979 base files/17 archive files,77 full table fingerprints, four exact targets
and three incomplete-target refusals. Timeline2 promotion/restart, non-owner
RLS and unsigned-fixture SQL quarantine/session/credential fences pass. One
required race test/seven subtests/eight pass events, zero skips/failures,
compile/vet,82 artifact hashes/66 source identities and owned cleanup pass.
Four prior failed runs and helper-publication failure remain recorded. No
product migration/API/dependency/recovery authority or production change.
Full DEP-012/G4/F-044/native/Sanad acceptance remains `UNQUALIFIED`; production
DEP-012 catalogue stays missing. Physical clone identities remain unchanged;
logical distinct-target admission is not bypassed. Independent custody, actual
archive/topology, fresh authority/review, HA/fencing/host loss and accepted
RPO/RTO remain open. Next: physical artifact/isolation/current-authority/review
ADR and acceptance, then isolated integration qualification and remaining gates.

### ROADMAP-PHYSICAL-007 — physical archive and authority integration

Implementation `IN_PROGRESS`, verification `PARTIAL`, qualification `UNQUALIFIED`
for the complete physical archive/operator/current-authority/content/holds/
quarantine/reference/review end state; blocker `NONE`. The proof-library/local
inspector/operator-CLI component is `IMPLEMENTED / PASSED / PILOT_VALIDATED` for the
controlled same-host PostgreSQL17.11/schema030 C/SQL_ASCII SQL-fixture scope.
[ADR-034](docs/decisions/PHYSICAL_RECOVERY_PROOFS.md),
[report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md) and
[aggregate](artifacts/verification/physical-proofs-20261116/summary.json) retain
final frozen installed009 four separate signed target comparisons, real manual
early-pause refusal and existing WAL/RLS/promotion/quarantine behavior. Eight
installed pass events/zero skips or failures,194 frozen regression events/three
declared live skips, compile/vet,264 hashes/515 inputs/16 signatures/16
log-prefix hashes and cleanup pass. Six failed predecessors (001–005,007) stay failed.
Logical admission remains strict; physical IDs stay unchanged. Temporary signers/
private copies/source declarations/instantaneous refusal do not establish
independent custody/fencing/production acceptance. No migration/dependency/new
service/store/runtime permission/production or operational Sentinel change.
Next: product physical archive/
encryption publication and fresh all-workspace current authority/content/holds/
reference review through existing quarantine, then full topology/custody/
monitoring/RPO/RTO/HA/fencing and remaining deterministic capability gates.


Six physical proof CLI commands now pass41 actual outcomes (24 positives/17
denials), three frozen CLI races/vet/build and retained-byte checks. Protected
inputs/exclusive outputs/reference authentication precede target credentials.
[Operator runbook](docs/PHYSICAL_RECOVERY_OPERATOR.md). Passing008/193 events stays historical.

### SEN-HEALTH-033 — per-input observations and finite drain — 15–16 November2026

This supersedes the earlier SEN-RELEASE-001 next-action `NOT_STARTED` health
entry for this declared observation/finite-lab scope. Continuous qualification
is still open.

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

ROADMAP-PHYSICAL-007 base increment: Implementation IMPLEMENTED for local PG17
product base capture/seal/admission and three base commands; full archive/review
IN_PROGRESS. Scoped verification PASSED for installed013 eight required race
events/zero skips,2023 base entries, actual concurrent migration-lock refusal,
four recovery targets/47 CLI outcomes,225 frozen Go passes/three live skips and
owned cleanup. Full integration PARTIAL. Source wrapper exits1 on unrelated
concurrent Sentinel test drift; owned recovery/CLI inputs match. Initial fixture/
vendor-normalization/verifier failures are retained. Bounded SQL-fixture base
PILOT_VALIDATED; full DEP-012/G4/production/Sanad UNQUALIFIED; blocker NONE.
[Report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#physical-base-capture-and-migration-admission--installed013),
[source-bound summary](artifacts/verification/physical-proofs-20261116/summary013.json),
[plan](docs/plans/ROADMAP-PHYSICAL-ARCHIVE.md). No migration/store/dependency/
production or operational Sentinel change. Next: retained-WAL integrity,
encrypted archive publication/sealing/extraction and publication-bound physical
current-authority/content/holds review. Production catalogue status remains missing.

ROADMAP-PHYSICAL-007 retained-WAL increment: bounded library IMPLEMENTED/PASSED/
PILOT_VALIDATED for installed014's12 complete segments and actual stopped-source
foreign-header/CRC/missing/unknown-member denials. Four target restores/47 CLI
outcomes,20 new component races/245 frozen Go passes/three named live skips,
eight installed events/zero skips and cleanup pass;525 inputs match/283 artifacts
verify. Full physical integration IN_PROGRESS/PARTIAL/UNQUALIFIED, blocker NONE.
Unsigned observations do not prove requested targets or archive custody; no new
WAL CLI exists. [Report](docs/reports/ROADMAP-PHYSICAL-PROOFS.md#retained-wal-selection-and-record-integrity--installed014),
[summary](artifacts/verification/physical-proofs-20261116/summary014.json).
No migration/store/dependency/runtime permission/production or operational
Sentinel change. Next: encrypted physical publication/sealing/extraction and
publication-bound current-authority/content/holds review. DEP-012 remains missing
for its full commissioned scope; earlier013 failures stay retained.

### SEN-DRAIN-035 — fair log attempts and full-queue measurement — 16 November2026

Historical baseline; see the current-mount indexing increment below and
[current report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md) for superseding
denial/observer evidence and next action. Earlier results retain their scope.

Implementation: IMPLEMENTED — bounded input attempts and full/retained/standalone
labs; ordered recovery/per-item durable receipt authority unchanged.
Verification: PARTIAL —689 earlier scoped races/two skips/13 exclusions, vet/
components and actual retained-dataset case pass. Three earlier native envelopes
remain FAILED. Actual non-race standalone API/native/SQL/VL full finite case
PASSED/zero skips in1042.81s:15,640 byte-exact originals/receipts/current authority/
index IDs,680/input, tenant denials/restricted runtime; builds/vet/cleanup pass.
Separate direct-denial scope FAILED for missing-workspace500 and syscall observer
FAILED for zero selected calls after drain. Qualification: bounded PILOT_VALIDATED
retained/finite synthetic data pipeline only; full Sentinel remains UNQUALIFIED.
Blocker: NONE. Evidence: [fair report](docs/reports/SENTINEL-FAIR-DRAIN.md),
[standalone report](docs/reports/SENTINEL-STANDALONE-INGEST.md),
[source/results](artifacts/verification/sentinel-standalone-20261116/summary.json).
Capture/drain429.732s;1852 eight-item requests median0.150333401s. Owned children/
clusters/containers stopped; actual SQL dump/originals/keys/VL/source/failures
retained. No migration/product dependency/operating endpoint change. Next:
SEN-AUTH-036, then bounded indexing scheduling above its current nominal20/s
workspace ceiling versus23/s producer, preserving all authority/claim/rule/
durability budgets. Active-ingestion publication attribution and estate/fleet/
family/release/coordinated recovery remain open. Goal stays active.

### SEN-AUTH-036 — nonexistent native workspace returns500 — 16 November2026

Implementation: IMPLEMENTED — only PostgreSQL23503/public/ui_cursors/
ui_cursors_workspace_id_fkey maps to not-found; unrelated FK errors propagate.
Verification: PASSED for current-mount004 actual restricted PostgreSQL race
preflight and six direct non-race API denials: missing404, existing foreign/
anonymous/forged-header/foreign-source401 and operator native-route404. No denial
accepts a receipt or commits a foreign cursor; missing callback/cursor absent,
current cursor preserved, unrelated asset FK and real foreign asset RLS checked.
Qualification: bounded PILOT_VALIDATED disposable SQL/API denial scope; full
Sentinel/installed IdP/proxy/estate UNQUALIFIED. Blocker: NONE.
Evidence: [report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md),004 workspace
preflight log/frozen sources/private direct-denial JSON. Earlier001 failure stays
historical;001–003 artifacts/private datasets are unavailable after runtime
replacement and not independently rechecked on this mount. No migration or
operating endpoint/configuration/key/queue change. Final004 pipeline/cleanup
evidence retained and verified. Next: SEN-INDEX-037 — 80-item SQL transaction/rule review and justified bounded
implementation with unchanged authority/claim/durability fences; backend
comparison001 passed separately.
Full Sentinel IN_PROGRESS/PARTIAL/UNQUALIFIED.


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


### SEN-DRAIN-035 — current-mount indexing increment — 16 November 2026

Implementation: IMPLEMENTED — four fresh20-item/8MiB batches/shared7s index and independent7s due-rule time; current authority/claims/durability/global bounds unchanged. Verification: PASSED for frozen004 full finite actual API/native/PG17/VL case1018.10s/zero skips, all15640 originals/receipts/current authority/index IDs/680 per23 inputs,10000 backlog/180 ticks/outage/lost reply/SIGKILL/rejection/tenant/non-owner checks.24 scoped races, SQL/six API denials, three builds/vet and active syscall observer pass. Overall drain/capacity PARTIAL; finite pipeline only PILOT_VALIDATED, full Sentinel UNQUALIFIED. Blocker: NONE. [Report](docs/reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md), [verified retained evidence](artifacts/verification/sentinel-standalone-ingest-004-verified.json):547 frozen sources/16160 private data files, dump/originals/keys/VL/source and owned cleanup verified. Earlier001–003 datasets/artifacts unavailable after runtime replacement; preserve historical claims without rechecking them. No migration/product dependency/operating endpoint/configuration/key/queue change. Capture/drain380.917s followed by446.144s index wait; four sequential batches did not remove visibility waiting. Later WITH-query observer SELECT/compile verified separately. Next: SEN-INDEX-037 actual20/80-item comparison; remaining estate/families/admission/sustained/fleet/release/coordinated recovery open.

### SEN-INDEX-037 — bounded index visibility batching — 16 November 2026

Implementation: IN_PROGRESS — frozen backend comparison implemented/run, product batching change NOT_STARTED. Verification: PARTIAL — actual isolated VictoriaLogs experiment001 PASSED/one test/zero skips: three writes per20/80-item size, medians1.005376/1.009788s;380 masked identities, foreign workspace/site denials and lost-reply/stable retry. Source/service/password cleanup verified. SQL occupancy/rule fairness/changed-worker/full pipeline NOT_RUN. Qualification: UNQUALIFIED. Blocker: NONE. [Plan](docs/plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md#measured-follow-up-sen-index-037), [experiment](artifacts/verification/sentinel-index-visibility-001.json). Backend-only19.82/79.25 events/s is not native/SQL/fleet capacity. Next: review80-item SQL transactions/rule fairness and implement justified one80-item/8MiB batch with total80/shared7s index/independent7s rule/30s claims/global/original/authority/retry/audit/exact-ID fences, then worker races/SQL/full unchanged23-input acceptance. No forced flush/visibility shortcut/production change. Full Sentinel IN_PROGRESS/PARTIAL/UNQUALIFIED.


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


### DASH-UI-001 typography follow-up / UI-TYPE-002 — 16 November2026

The historical failed lint record above is retained. The current starting source
already passed the unchanged typography/29-font gate. UI-TYPE-002 now implements
the requested enterprise typography across all30 destinations and passes build,
223 frontend tests/zero skips, source/dist font/license checks and115 production-
build browser tests/zero skips.180 workstation/theme observations,36 before/50
after screenshots and140 unchanged inputs retain scope. Implementation
`IMPLEMENTED`; verification `PASSED` in these scopes; qualification `UNQUALIFIED`
for installed/production; blocker `NONE` for implementation. [Report](docs/reports/ENTERPRISE-TYPOGRAPHY.md)
and [manifest](artifacts/typography-20261116/manifest.json) record failed attempts,
contrast/reflow/ARIA corrections, legacy Arabic fallback and bundle warning.
Next: independent installed operator/manual screen-reader review. This does not
close missing topology/SLA/user-management capabilities or authorize deployment.


### ENG-EVIDENCE-001 — unavailable historical catalogue evidence —17 November 2026

Owner: AETHER-PRINCIPAL-001. Implementation: `NOT_STARTED` for recovering original
artifact custody. Verification: `FAILED` — read-only
`python3 scripts/generate-feature-register.py --check` exits1 because
`artifacts/verification/telemetry-capacity-021.json` is absent on this mount.
Qualification: `NOT_APPLICABLE` for evidence retrieval; no product gate changes.
Blocker: original retained evidence/custody copy unavailable in repository
`artifacts/`/`.local/`; later missing references have not yet been enumerated.
Preserve source requirements and historical claims; do not create replacement
bytes or weaken reference validation. Next executable action: recover the original
artifact from actual custody and rerun the check; if unavailable, record that loss
and qualify a new dated current-source capacity run with its own evidence.
The master tracker's independent source census passes and does not substitute
for the failed catalogue evidence check. Full roadmap aggregate remains open.

### UI-TYPE-002 live acceptance prerequisites — 17 November2026

Implementation: `IMPLEMENTED` for the shared typography and screenshot-discovered
200% sidebar/counter reflow correction. Verification: `PASSED` for post-fix
build/223 component/29 font checks/115 production-browser fixture tests and the
real30-route/360 theme-size-scale/60 WCAG/48 focus empty/error observations;
`PARTIAL` for populated operational-data acceptance. Qualification: `UNQUALIFIED`.
Blocker: both authorized local workspaces have zero assets/collectors/alerts/
incidents; the log store is unconfigured and returns503. No invented records or
normal launcher restart was used to obtain a pass. Evidence: [live report](docs/reports/ENTERPRISE-TYPOGRAPHY.md#live-console-follow-up--17-november-2026)
and [current source/commands/captures](artifacts/typography-live-20261117-manifest.json).
Next: run the guarded review on already commissioned permitted records, then
independent operator/screen-reader acceptance. Separate layout finding: the
asynchronous command summary pushes the queue during startup (0.257907 on initial
and cached-font repeat navigation; dominant0.246825 grid displacement). Stable
loading geometry is `NOT_STARTED`/`NOT_RUN`/`UNQUALIFIED`, blocker `NONE`; resolve
in a proportionate frontend loading-state follow-up without fabricating counts
or changing authorization/data semantics. These records do not start roadmaps.


### ROADMAP-PHYSICAL-009 — physical original/reference review continuation

Separate physical capture/signature/fresh-check and exact original transformations
are implemented; current source and component tests are in the
[task registry](task.md#roadmap-physical-009--fresh-physical-original-row-review--17-november-2026).
Frozen physical installed008 passed its bounded original/reference scope; final
installed010 with exact phase clocks and distinct fresh-check output is pending.
Combined actual newer physical control/hold/ledger qualification remains required. No parent DEP-012/G4 flag is
completed from source presence, component clones, signatures or a partial run.
Follow the [plan](docs/plans/ROADMAP-PHYSICAL-RECONCILIATION.md#fresh-original-row-review--roadmap-physical-009)
and [handoff](planning/CODEX_HANDOFF.md). User authorized separate frontend,
backend SSE and database runtime-admission agents; their scopes/evidence remain
independent and are integrated by the primary engineer.


### UI-TYPE-002 dependency — cached telemetry range boundaries — 17 November 2026

Implementation: `NOT_STARTED` for a query-contract correction. Verification:
`PASSED` for diagnosis in the owned actual-host typography lab; `NOT_RUN` for a
fix. Qualification: `UNQUALIFIED`. Blocker: `NONE` for development; backend
changes are outside the current typography brief.

VictoriaMetrics cached range responses can begin before the exact requested
interval. An observed 15-second evaluation grid returned 23:58:45 UTC for a
requested start of 23:58:59.975 UTC,14.975 seconds outside the lower bound.
The existing API timestamp fence correctly rejects the response as
`telemetry_unavailable`/HTTP503. Authenticated metadata reads are current/200,
and the real store contains33 CPU/one memory series; this is neither missing
collection nor a site/identity or unsupported-collector fault. An identical
read-only diagnostic with request-local `nocache=1` returned the exact requested
bounds. No backend, store setting, validation criterion or sample was changed.

Evidence: [diagnosis](artifacts/typography-acceptance-20261117-environment/telemetry-503-diagnosis-api.json),
[raw summary](artifacts/typography-acceptance-20261117-environment/telemetry-503-diagnosis-raw-summary.json),
[request-local cache diagnostic](artifacts/typography-acceptance-20261117-environment/telemetry-503-nocache-readonly-diagnosis.json).
Next: within separately authorized telemetry query work, qualify cache/evaluation
boundary semantics against the supported VictoriaMetrics version and retain
strict workspace/asset/collector/time-window fences. Include populated histories,
CPU/memory ranges, cache hits/misses and exact interval edge regressions. Current
actual UI evidence retains503 states; no zero-resource-error or complete populated
metric-grid acceptance is claimed. This finding does not start that backlog work.


### Coordinated correctness and topology continuation — 17 November 2026

User-authorized frontend/backend/database increments and independent evidence are
recorded in [ROADMAP-TEAM-002](task.md#roadmap-team-002--scoped-subsystem-implementation-evidence).
Import responses/retries/authority, current-session SSE transport, runtime role
admission, pooled workspace isolation, original JSON pre-mutation refusal and
phase-clock comparisons are implemented with their declared scoped verification.
Frontend stream refresh recovery has current unit/browser evidence. None closes
whole catalogue capabilities or installed/production gates.

Latest dashboard inquiry was answered from source: command center/operational
views, metrics and custom-dashboard UI exist; automatic topology remains missing.
NET-003/004/005/008 retain their authoritative ARP/MAC, LLDP/CDP, link mapping and
automatic topology meanings. The backend/database agents are inspecting the real
observation-to-link prerequisite contract read-only while current frozen physical
qualification finishes. No fabricated graph, IP-proximity inference or decorative
topology page is accepted. Continue real acquisition/provenance/age/conflict/DB/
RLS/API/graph integration in dependency order after the current safe unit.


### UI-TYPE-002 full engineering continuation — 17 November 2026

This supersedes the earlier open loading-geometry/empty-console prerequisites for
frontend engineering. Implementation: `IMPLEMENTED`. Verification: `PASSED` for
final227 frozen inputs/build/237 component/166 production-browser fixture tests/
29 font checks,420 actual UI observations/70 scans/48 focus checks and peer11
keyboard flows/32 scans/native005. Full operational acceptance remains `PARTIAL`:
eight main/four peer telemetry503 responses are disclosed. Qualification:
`UNQUALIFIED` for production and independent human acceptance.

One actual host,112 real Telegraf output lines/all receipts indexed,100 returned
logs and one labeled CPU threshold exercise support the local read-only UI review.
No fleet/incident/service data were invented. Loading displacement falls to
0.083096 first/0.095355 repeat; this is total guarded navigation displacement,
not font or cache-isolated qualification. Source and final working dist match the
frozen build. Scoped control/detail/IP/log-table/message/metric focus and contrast
fixes close the screenshot/accessibility findings. Existing512-character previews
retain full authorized event detail. Prior captures, sources and failures remain.

Blocker: `NONE` for frontend implementation. Cached metric evaluation-boundary
503 is the separately recorded dependency above; dense actual fleet/busy queue
qualification remains unsupplied. Human operator/screen-reader worksheet12 tasks
remain NOT_RUN because the user explicitly deferred participation. Next: preserve
the [audit](docs/reports/ENTERPRISE-TYPOGRAPHY.md), [worksheet](docs/reports/ENTERPRISE-TYPOGRAPHY-ACCESSIBILITY.md)
and [aggregate](artifacts/typography-acceptance-20261117-manifest.json), qualify
telemetry query semantics within separately authorized work, then perform the
human review later with representative permitted data. Owned lab cleanup is
recorded; no backend product/schema/security/production change by this task.


### Reported-neighbor topology implementation — 17 November 2026

[NET-TOPOLOGY-001](task.md#net-topology-001--reported-neighbor-topology-vertical-slice)
now implements the normalized approved-neighbor API/SQL/React slice. The graph,
filters,paging,profile governance and original evidence controls use real
workspace APIs and persistence; this supersedes earlier blanket graph/API absence
statements for that bounded slice only.

[Integrated results](docs/reports/TOPOLOGY-INTEGRATION.md) pass actual restricted
PostgreSQL/HTTPS/browser,54 SQL races,8 encrypted logical-restore events,full
backend/Python/frontend/browser regressions and build. Current physical003 independently passes
all80-table/nonempty topology preservation,8 physical races/45 transaction events,
current source/signatures and cleanup. Old/interrupted runs retain their limits.
No full NET-004/005/008 checkbox is completed. Native LLDP/CDP acquisition,ARP/FDB,
physical cables/circuits,complete history/impact and estates remain unfinished.
Current signed profile authority/recovery is a local prerequisite before future
operational recovery release. AI requirements remain retired under ADR-011.

### Native acquisition reconciliation — NET-TOPOLOGY-003

The preceding NET-TOPOLOGY-001 next-acquisition/profile-vector statements are
historical. NET-TOPOLOGY-002 implements bounded signed schema032 profile governance
recovery; NET-TOPOLOGY-003 implements finite read-only Linux packet acquisition,
durable exact current-authority HTTPS delivery and truthful console originals.
[Task/evidence](task.md#net-topology-003--native-passive-neighbor-acquisition)
records implementation/verification/qualification independently. Actual isolated
packet/API/PG/console acceptance and current check/test/build pass; no full
NET-004/005/008 checkbox or release gate is completed. Editable catalogue source
NET-004/NET-008 are partial; generated catalogue output remains blocked by missing
historical evidence rather than invented replacements. NET-SNMP-001/002
implemented approved read-only SNMP/MIB remote neighbor acquisition and its
governed plan/approve/run workflow; further topology dependencies
(ARP/FDB/interface/cable/circuit/VLAN), actual estates and production remain
unqualified.

### REPO-AUDIT-001 — automated repository baseline — 17 November 2026

Implementation: `IMPLEMENTED` for the targeted frontend lint correction;
`IN_PROGRESS` for the requested whole-project roadmap/audit program. Verification:
`PASSED` for Node24 frontend typecheck, 256 frontend component tests, production
build, typography lint and 29 local font/license/package checks; Python integration
suite passes443 tests with184 explicit prerequisite skips. Verification is
`PARTIAL` overall: Go checks and browser E2E were not run because this environment
has no Go toolchain or browser executable. Catalogue consistency still fails at the
first absent historical artifact (`telemetry-capacity-021.json`); existing records
identify seven missing originals. Qualification: `UNQUALIFIED` for product,
installed or production readiness.

The audit found and fixed a centralized-typography violation: 22 semantic font
rules had been left in `frontend/src/topology.css`; the rules now live in
`typography.css` without changing selectors or token choices. The complete scoped
record and exact findings are in [the audit report](docs/reports/REPOSITORY-AUDIT-2026-11-17.md).
The 961.62 kB minified JS chunk remains an unsuppressed performance follow-up.
No database migration, dependency change, live operation or generated historical
evidence was introduced.

Next action remains the authorized NET-TOPOLOGY-003 measured AF_PACKET receive/
kernel-drop accounting and isolated saturation/failure tests, followed by the
remaining dependency-ordered roadmap. Full Go/browser validation and exact
historical artifact recovery require their missing environment/input prerequisites.

### NET-TOPOLOGY-003 follow-up — AF_PACKET receive/drop accounting — 17 November 2026

Implementation `IN_PROGRESS`; verification `NOT_RUN` for Go in the current
checkout; qualification `UNQUALIFIED`. The finite Linux receiver now reads the
bound socket's `PACKET_STATISTICS` once before close and exposes measured,
unsupported and unknown states without converting unavailable data to zero.
Legacy retained captures without this metadata remain readable. Component tests
cover measured-zero and failure states; the dedicated owned-network-namespace
suite adds a small receive-queue saturation case. No Go test/race/vet/build or
live saturation result is claimed yet because the local Go toolchain is absent.
See [plan](docs/plans/TOPOLOGY-CAPTURE-LOSS-ACCOUNTING.md) and [operator guide](docs/TOPOLOGY_NATIVE_CAPTURE.md).
Next: run remote Go checks, then the owned isolated lab when its required host
capabilities are available. This measures one AF_PACKET socket only, not network-
wide loss or a lossless capture SLA.

### NET-TOPOLOGY-003 — AF_PACKET accounting verification update — 17 November 2026

Implementation is complete for the bounded per-socket counter query. GitHub Actions
run [44160161672](https://github.com/KingKnull/NOC/actions/runs/44160161672) passed
Go 1.26.10 race tests for capture/delivery/CLI, platform integration compilation,
`go vet`, and CLI build. Its explicit user/network namespace preflight found the
hosted runner denied `unshare`; native packet saturation and PostgreSQL/API/cleanup
acceptance were `NOT_RUN`. The previous lab run [44159699393](https://github.com/KingKnull/NOC/actions/runs/44159699393)
confirmed `/proc/self/uid_map: Operation not permitted`. Qualification remains
`UNQUALIFIED`; obtain a permitted isolated runner before claiming native acceptance.
The contemporaneous full `Verify` run [44160931187](https://github.com/KingKnull/NOC/actions/runs/44160931187)
failed in its grouped source/generated-assets step. Local reproduction isolates the
known blocker as missing ignored historical evidence
`artifacts/verification/telemetry-capacity-021.json`; the other six recorded missing
references remain. No replacements were invented. This scoped increment does not
complete the full roadmap/audit program.


### REPO-AUDIT-001 — frontend bundle and E2E correction follow-up — 17 November 2026

Implementation: `IMPLEMENTED` for loading large operator panels on demand and for
clarifying browser test expectations. Verification: `PASSED` for Node24 typecheck,
256 frontend tests, production build, 29 font/license checks, 443 Python tests with
184 explicit skips, and 188 browser E2E tests using temporary Chromium153. The
built entry is352.54kB/106.64kB gzip, reduced from961.62kB/264.46kB; largest
deferred chunk79.91kB. The browser binary differs from pinned Chromium156.
Qualification: `UNQUALIFIED`. Full Go and native capture acceptance remain pending;
Verify's generated evidence gate stays strict and is moved after other checks so
missing historical artifacts do not prevent them from running. Full roadmap remains
active and incomplete. See [audit report](docs/reports/REPOSITORY-AUDIT-2026-11-17.md).


### UI-MODULE-010 — non-command inventory KPI semantics follow-up

- Implementation: `NOT_STARTED`; scope is the existing alerts/assets/services/
  collectors summary cards outside Command Center V2. Source inspection in
  `frontend/src/App.tsx` found labels using bounded snapshot arrays and recorded
  states as if they were full inventory or confirmed monitoring/health totals.
- Verification: `NOT_RUN` for a corrective implementation; source-inspection
  finding only. Qualification: `UNQUALIFIED`. Blocker: `NONE`.
- Next executable action: audit each existing card against its backend count/
  observation contract, then replace misleading labels or reuse qualified scoped
  summaries under explicit follow-up authorization. Preserve all current routes.
- Evidence: [Command Center report](docs/reports/COMMAND-CENTER-V2.md). No catalogue
  schema or generated feature register was changed for this finding.

### SEN-REVIEW-20261120 — current Sentinel gaps and operator workflow

20 November 2026. [Source review and priority detail](docs/reports/SENTINEL-REVIEW-20261120.md)
reconciles archived absence claims with delivered scheduled renewal, signed
configuration/Debian lifecycle, FIM incidents and the current80-record index batch.
The review is IMPLEMENTED/PASSED/NOT_APPLICABLE; the work below is NOT_STARTED /
NOT_RUN / UNQUALIFIED by this review. Blocker: NONE for safe corrective design.

- Reliability: remaining-budget reporting and governed retention/reclamation for
  retained100 agents/enrollments,32 revisions/64 certificates per agent and
  sample/typed quotas; reviewed immutable typed-head disposition; expose actual
  renewal CA/history blockers. Hiding or revoking records cannot reclaim capacity.
- Operator lifecycle: backend-authorized audited archive/remove from the ordinary
  fleet with intake revocation and retained originals/audit/history. The present
  dashboard has only revoke and retains inactive rows; irreversible erasure needs
  a separate approved retention/recovery procedure.
- Configuration: current dashboard starter/fallback uses rejected legacy fields;
  native CLI reproduction exit1, private documented example exit0. Exact uint64
  next revisions must avoid Number precision loss. Duplicate-instance CLI guidance
  should explain the existing owner and preserve lock/accounting state.
- Alert channels: extend existing PAG-010 SMTP and PAG-011 SMS, PAG-013 Telegram.
  Outlook/Microsoft365 needs an explicit approved SMTP relay or Graph contract.
  Current Operations paging forms configure primary/fallback gateway references,
  not provider credentials; HTTPS gateway acceptance is not recipient delivery.
- Existing release gates: SEN-INDEX-037 changed-worker finite qualification,
  sustained/fleet admission/outage/resources, broader collectors/distro/system
  account and coordinated actual identity/key/original/SQL/VM/VL recovery remain.

Evidence: [retained checks/source identities](artifacts/verification/sentinel-review-20261120/summary.json).
269 Go top-level passes/34 declared skips,40 named frontend cases and scoped vet/
build pass; initial sandbox failures retained. Existing native PID3370926 and
live import were preserved. No provider message, source fix, migration or service
change. Next executable candidate: bounded starter/exact-revision/lock-guidance
correction, followed by scoped removal/channel design under implementation scope.


### ANIE audit continuity — 2 December 2026

NET-ANIE-001 remains IN_PROGRESS/PARTIAL/UNQUALIFIED for the full eight-phase
[engine plan](docs/plans/NETWORK-INTELLIGENCE-ENGINE.md). Existing NET-001/003/004/
005/007 and NET-SNMP/NET-TOPOLOGY records retain their bounded historical scope.
The [audit](docs/reports/NETWORK_ENGINE_AUDIT.md) lists remaining discovery,
identity/interface, canonical physical/logical, L2/L3/routing, telemetry,
change/dependency, durable scheduling/worker and active Svelte work; none is
closed by source presence or the 74 scoped baseline passes/20 installed skips.

Independent finding: baseline Svelte check FAILED because dashboard-local
`history` shadowed browser history at `DashboardsWorkspace.svelte:41`. Concurrent
work corrected the call to `window.history.replaceState`; source-pinned recheck
PASSED/0 errors/0 warnings. Initial failure and changed-input follow-up are in
[the evidence](docs/reports/evidence/anie-audit-20261202.json). This task did not
edit that application source. No remaining compile blocker from that finding;
full frontend/installed acceptance remains separate.


2 December ANIE continuation: the [SNMP execution correction](docs/reports/NETWORK_DISCOVERY_EXECUTION_FENCES.md)
closes only its reproduced shared-budget/current-authority/observer-attribution
regressions (87 scoped race pass events/20 installed skips; vet/build pass).
Full NET-ANIE-001 remains IN_PROGRESS/PARTIAL/UNQUALIFIED. A multi-target LLDP
plan now fails new acquisition until explicit per-target observer identity
exists; historical evidence remains readable and endpoint-only multi-agent
plans remain. Transport/security/license, credential target/workspace policy,
stable identity/interface, durable jobs/schedules/retention and all later ANIE
requirements stay open under the [same full plan](docs/plans/NETWORK-INTELLIGENCE-ENGINE.md).


2 December ANIE transport continuation: [ADR-060/report](docs/reports/ANIE_SNMP_TRANSPORT.md)
implements the pinned single read-only gosnmp runtime with source-bound125
scoped race passes/20 installed skips, vet/build/module/notice checks. Full
Phase2/ANIE remains IN_PROGRESS/PARTIAL/UNQUALIFIED; credential workspace/site/
target grants, safe private-file/JSON loading, audit/rotation and stable device/
interface identity remain next, followed by durable discovery execution and
the complete plan. Do not repeat the completed transport selection audit.

Verification finding resolved in fixture only: initial full backend suite
FAILED the raw-TLS accepted case because it counted staged receipts before
journal original publication. The test now waits/asserts accepted state under
the same300ms deadline, preserving exact originals and all binding denials.
Six focused races and final3211 full-backend pass events/133 skips/0 failures
pass; initial2 fail events remain recorded. No log ingestion production code
changed. [Evidence](docs/reports/evidence/anie-snmp-transport-20261202.json).
