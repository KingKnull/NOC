# Log rule Enable/Disable controls and ATT&CK references

User-authorized scope, 20 November 2026: make rule state controls explicit and
add MITRE ATT&CK mappings to the existing catalogue and rule cards. Preserve
normal backend authentication, exact-version checks, historical testing and
independent activation. No automatic enabling of the 33 local rules.

1. Inspect current lifecycle, consumers and authoritative ATT&CK data; pin a
   reviewed offline subset and distinguish relevant security indicators from
   generic operational faults.
2. Add separate Enable/Disable actions with clear prerequisites, including
   re-enabling a previously tested disabled rule. Publish read-only reference
   metadata without rewriting authored definitions, hashes or old evidence.
   Freeze mapping provenance into newly generated rule detections.
3. Verify catalogue integrity, hash compatibility, approval/version denials,
   mapping propagation, UI failures/permissions and responsive browser controls.
   Update existing task/status/build records with outcomes and limitations.

Acceptance: all 33 catalogue IDs have explicit mapped/unmapped dispositions;
mapped technique IDs/names/tactics come from a pinned official Enterprise ATT&CK
snapshot, with conditional rationale. No revoked/deprecated mappings. Existing
rule definitions and history remain unchanged. An enabled rule can be disabled;
a valid tested disabled rule exposes Enable to an independent reviewer. Failed
mutations cannot appear successful. Viewers see mappings without mutation
controls. No online product dependency, migration or production operation.

Evidence: `artifacts/verification/log-rule-controls-attack-20261120/`.

Completed: separate controls, canonical offline references, immutable new-finding
annotations, contract/ADR and preservation checks. Feature verification passes;
broader browser scope is partial because two explorer assertions also fail with
the retained original component. See the existing detection-rules operating
record and evidence manifest for executed commands, limits and next action.

## 21 November continuation: preserve the active-console migration

Inspection found a concurrent, already-served Svelte migration (ADR-050) and the
prior React rule/explorer code and browser tests archived. Preserve that work;
do not restore the retired entrypoint or claim its two explorer tests now pass.
The bounded continuation restores this task's rule controls and ATT&CK references
on the active `detection_rules` route, rather than starting the full migration.

Acceptance: existing paginated rule reads, explicit mapped/unmapped references,
current-version/CSRF/review-reason lifecycle requests, complete bounded historical
testing and independent activation. Scope changes cancel/discard old responses;
failed or malformed requests cannot show success or a false empty inventory.
Read-only roles see no mutation controls. Verify the compiled Svelte component,
domain helpers, production browser workflows and actual local read-only 33-rule
display without changing operating rule states. Preserve the archive and existing
Go contracts. Evidence: `artifacts/verification/log-rule-svelte-continuation-20261121/`.

Continuation completed: active route/helper/component implementation,10 frontend
checks, production build and all9 current Chromium cases pass. Actual33-rule
read-only UI/API verification preserves32 draft/one testing,19 mapped/14 unmapped
and the legacy archive. Two intermediate shell-fixture failures were corrected
and retained. Retired React explorer assertions remain historical; no full
migration or operational detection qualification is claimed.

## 21 November detector-control continuation

The active `anomaly_detectors` route still renders a generic read-only table,
despite the existing backend's versioned activation contract. Restore explicit
Enable/Disable on this route for persisted statistical detector configurations,
separately from the 33 deterministic catalogue rules and their ATT&CK references.

1. Inspect list/overview/update authorization, stored definition shape, worker
   activation fences and the archived console's update allowlist.
2. Add a scoped detector component and typed response/state helpers. Read-only
   configuration review and an explicit confirmation precede state changes.
   Preserve authored settings; send only supported configuration fields, exact
   `If-Match`, CSRF and consistent state/enabled values. No creation or automatic
   activation, configuration editing, manual evaluation, retraining or live test
   injection is part of this increment.
3. Show the backend's engine/storage/baseline state independently from the bounded
   detector list. Failure, missing configuration, partial counts and unknown
   outcomes must remain explicit. Abort/discard stale-scope responses, re-read
   ambiguous mutation outcomes once, never replay writes automatically, and hide
   mutation controls after authorization refusal or for read-only roles.
4. Verify helpers/components, production browser and existing rule/explorer
   regressions, focused backend contract tests and actual read-only local UI/API
   state. Record source identities, outcomes, preserved configuration and limits
   in existing task/status/build records.

Acceptance: no state/definition mismatch, lost authored settings, unsafe revision,
false success, stale-scope response or invented engine/coverage claim. Statistical
deviation alone receives no blanket ATT&CK mapping; existing catalogue references
remain unchanged. No backend/schema/dependency/service/production change.
Evidence: `artifacts/verification/svelte-log-detectors-20261121/`.

Completed: the dedicated active route and state helpers preserve configuration,
current revision, CSRF and explicit review. Fresh stored readback is required
before a success announcement. Final TypeScript, 29 frontend tests, production
build, 34 production-Chromium cases and 4 existing backend contract tests pass.
Actual local reads verified six detector configurations, one already enabled,
engine learning and zero baselines/anomalies, with all detector/33 rule records
unchanged. The scroll-preview accessibility failure and seeded empty embedded-ID
validation failure were corrected and retained. See the
[operating/verification record](../log-intelligence/ANOMALY_DETECTION.md#14-active-svelte-detector-controls--21-november-2026).
Implementation `IMPLEMENTED`; scoped verification `PASSED`; operational/full
migration/production qualification `UNQUALIFIED`; blocker `NONE`. No live
activation, configuration edit or manual evaluation was executed. Next candidate:
read-only source/worker/baseline investigation of the already-enabled detector's
learning state; broader parity remains separately bounded work.

## 21 November enabled-detector learning investigation

Continue the original anomaly-working check with read-only evidence from the
already-enabled local volume detector. It has five-minute buckets, 20 minimum
samples, a 24-hour configured history and no persisted baseline. At 00:29 UTC,
the actual day contained 339,177 indexed events; four 200-row day pages consumed
2.59 seconds, while a complete one-hour read of 16,101 events took 3.56 seconds.
The worker gives anomaly evaluation seven seconds. Existing code reads up to the
100,000-event rule budget before returning the error that selects a narrower
learning window, even though each anomaly detector accepts at most 50,000 events.
A deadline can therefore prevent cold-start fallback from ever being reached.

1. Reproduce this failure with a bounded backend fixture that exposes an exact
   oversized count and fails if the reader attempts a second full-window page.
2. Add an internally bounded window reader. Use the existing exact count to
   reject a window known to exceed its unchanged caller event budget after
   validating returned evidence. Rules retain 100,000; anomalies use their
   existing 50,000 limit. Unknown counts still use hard event/byte/page bounds;
   there is no partial result, sampling, cap increase or snapshot relaxation.
3. Preserve the existing cold-start fallback, shrinking only on evidence-budget
   errors, not arbitrary transport/cancellation failures. Verify persisted
   baseline progress, unchanged authority/configuration/snapshot/commit fences,
   unknown counts, malformed/foreign evidence and exact-limit boundaries.
4. Run scoped tests/races/vet/build and the existing owned-disposable actual
   PostgreSQL/VictoriaLogs lifecycle. Retain current local read-only metadata,
   configuration hashes and qualification limits in existing records.

No operating detector/rule edits, manual evaluation, log injection, existing
service restart or production deployment. A source fix does not establish that
the already-running backend has loaded it. Worker per-attempt failure/progress
telemetry remains a separate observed gap; aggregate failures are not proof of
the exact current worker error. Missing host metadata also remains source
qualification work. Evidence: `artifacts/verification/log-anomaly-learning-20261121/`.

Source repair completed and staged: exact oversized counts now stop the bounded
reader before cursor walking; anomaly 50,000/rule 100,000 limits remain unchanged.
Five new top-level regressions pass; scoped platform 30 and logintel 118 top-level
passes, scoped races 30, vet/build and the separate actual disposable lifecycle 1
pass. Explicit opt-in skips are retained. No shared runtime reload occurred.
Later read found two enabled detectors due to an observed concurrent behavioral
activation; preserve that newer state. Installed acceptance remains `UNQUALIFIED`
until an approved coordinated reload and read-only baseline observations.
[Current record](../log-intelligence/ANOMALY_DETECTION.md#15-oversized-cold-start-window-repair--21-november-2026).

21 November approved follow-up: preflight already found a concurrent API reload
containing the bounded-reader path, so no redundant restart was performed.
Actual saved volume samples progressed 11/10/7→13/12/8; readiness, fresh UF intake/
search and actual browser reads pass, with current detector/33 rule records
preserved. Local progress verification `PASSED`; full release/accuracy remains
`UNQUALIFIED`. The external Go 1.26.0 image differs from the staged/tested Go 1.26.10
candidate; no whole-image identity or test equivalence is claimed. See the
[runtime follow-up](../log-intelligence/ANOMALY_DETECTION.md#16-approved-runtime-follow-up--21-november-2026).

## 21 November behavioral input qualification

Continue actual read-only baseline and source-field checks with current detector
settings preserved. Explicit one-hour and24-hour authentication/IAM searches
retain only counts/presence metadata, never usernames, event bodies or originals.
Distinguish absent eligible evidence from a broken or ready detector. Make the
existing behavioral input/per-user sample prerequisites explicit in its current
method description without adding counters, inferred coverage or an API change.
Verify current helper/component/browser behavior and bounded actual state reads;
retain configuration hashes, applied intervals, completeness and limits.
No enablement, lowered thresholds/sample requirements, manual evaluation, live
test event, service operation or unrelated migration work is authorized by this
increment. Evidence: `artifacts/verification/log-behavioral-readiness-20261121/`.

Completed: the existing behavioral description now states both required identity
fields, eligible categories and the per-user minimum. Typecheck, 48 frontend
tests, production build and 34 selected Chromium cases pass with zero failures/
skips; actual browser read and clipped-card inspection confirm the copy. Complete
source checks found zero eligible records in the recent hour and 12 in the day,
below 20 prior observations for any user. With no settings changed, the natural
volume observation reached 20/19/14 samples and engine detecting at 01:45:21 UTC.
At 01:52:05 UTC, two volume baselines are ready (21/20), three learning (15/1/1),
and the overview counts two anomalies. The first inspected anomaly has a matching
persisted firing alert; no notification or accuracy/attack claim follows.

Implementation `IMPLEMENTED`; scoped verification `PASSED`; qualification
`UNQUALIFIED`; blocker `NONE` for this increment. Detector hashes and the actual
UI check's 34 authored rule definitions/states remain preserved (33 catalogue
rules plus one concurrent workspace record). Unrelated Change-workflow source
drift and external Go image non-equivalence are recorded, not certified by these
checks. No runtime operation, migration or live configuration/evaluation write.
Next: genuine auth/IAM source commissioning and retained per-user observation,
then representative independent adjudication. See the
[operating record](../log-intelligence/ANOMALY_DETECTION.md#17-natural-readiness-and-behavioral-input-requirements--21-november-2026).
