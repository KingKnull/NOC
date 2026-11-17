# Enterprise operational typography — UI-TYPE-002

Date: 16 November 2026. Scope: React 19/Vite console typography and presentation only.

## Direction and acceptance

- Audience: operators comparing faults, evidence, identifiers and measurements during sustained workstation use.
- Tone: precise, restrained, authoritative; preserve the existing charcoal/teal identity.
- Layout: retain working panels and routing; use a compact heading hierarchy and predictable table leading without shrinking targets.
- Typography: self-hosted Inter for interface/prose, JetBrains Mono for technical values; tabular numerals and no code ligatures.
- Surfaces: existing dark/light semantic palettes, with measured corrections for text contrast.
- Motion: existing interaction transitions only; no new decorative animation.
- Distinctive treatment: a clear visual separation between operational prose and aligned, isolated technical evidence.

Audit all source modules, CSS imports, reusable tables/forms/dialogs, navigation destinations, fonts, formatting and themes before implementation. Extend `tokens.css`/`typography.css`; do not create a competing system. Heading targets: page24, section18, subsection15, card14; body13, secondary12, supporting11, table13/header11, navigation13, button12, technical12, metric24/KPI30 (rem units). Essential evidence stays at least12; preserve expanded Arabic leading/Cairo fallback.

Centralize remaining typography/tracking. Keep ordinary prose sans, logs/code mono, numeric columns aligned, identifiers intact in scrollable tables, and long unbounded content accessible through wrapping outside tables. Use shared presentation formatting with documented precision; retain exact originals/raw metric readings and integer flow contracts. No backend/API/state changes, dependency, migration or production deployment.

## Verification and failure risks

Risks: CSS specificity, reset shorthands losing numeric features, longer UTC timestamps, long IPv6 identifiers, chart scaling, mixed-language shaping, high-density tables and light-theme hardcoded colors. Capture baseline first; measure actual rendered roles, contrast, font requests, console errors and reflow. Cover all 30 destinations at 1366×768,1920×1080,2560×1440 in both themes, plus existing mobile/RTL/dialog/log/metric tests. Browser data is explicitly fixture evidence; it cannot certify production data or identity.

Run frontend type/test/build, existing CSS/font integrity and production packaging gates, browser regressions and meaningful formatting tests. Record skipped/failed attempts, source identities, before/after artifacts and accessibility limits in the report and existing registries. Preserve concurrent backend/recovery and documentation work.

## Authorized live review — 17 November 2026

Review the existing console through authenticated reads only: no fixtures, seeding,
collector startup, acknowledgement, incident creation, configuration changes or
original downloads. Local login and normal server read/query bookkeeping retain
their existing audit semantics. An existing session is required for remote review.
The guarded `frontend/scripts/live-typography.mjs` visits current authorized
destinations in both themes at all three workstation sizes and 100/200% root
text scaling; evidence is private and each run uses an exclusive output directory.
Preserve earlier screenshots by running fixture regressions on a hash-matched
frontend copy with its own production preview at port9269.

Treat empty workspaces and unavailable telemetry honestly. Busy queues, device
details, populated logs and measured charts require actual permitted records.
Fix the observed scaled-brand/sidebar overlap and overly narrow counter labels
with rem-sized sidebar geometry and fluid metric columns. Check rendered brand
containment, navigation space and unbroken acknowledgement labels in LTR/RTL.
Trace startup layout-shift sources separately from typography/reflow measurements;
cached-font timing alone does not establish font attribution or full startup quality.

## Full acceptance continuation — 17 November 2026

The user subsequently authorized all four follow-ups: loading-geometry repair,
real-data commissioning/validation, populated UI review, and independent operator/
screen-reader review. The user explicitly authorized sub-agents for this phase.
The earlier read-only restriction describes the completed review phase; the new
scope includes safe commissioning in an isolated local acceptance environment.
Production/shared infrastructure operations remain outside the selected execution.

Keep the command-center categories mounted with explicit unavailable/loading
values while its summary arrives, preserving current authority/cleared-error
semantics and existing navigation. Verify delayed populated/empty/error reads,
both themes, RTL and 200% scaling; measure actual initial/repeat startup against
the prior0.257907 displacement. Add no fake summary/counts or decorative skeletons.

Commission one observed host in an owned disposable PG17/VM/VL/API environment,
using a separate unprivileged Telegraf process and genuine retained owned service
logs. Do not restart the existing console/system collector, import artificial
metrics as observations, invent hosts or present exercise thresholds as production
faults. Freeze the source/build inputs, retain authenticated ingestion/index/sample
readback, and stop only owned PID/container/cluster identities after review.
Browser auditing remains read-only and uses an exact certificate pin/trusted CA
for the owned HTTPS endpoint. Additional matrices cover device/log details and
CPU/memory grid/table measurements, numeric alignment and exact readings.

A sub-agent conducts a separate engineering accessibility review. Inspect actual
Orca/AT-SPI availability and execute feasible assistive-technology checks without
changing the user's desktop preferences. Produce a concrete operator/screen-reader
worksheet with artifacts and exact steps. Agent peer review and automated
accessibility-tree evidence cannot be represented as independent human acceptance;
record the human dependency explicitly if no operator participates. Dense fleet/
incident records also retain their actual evidence limits; do not fabricate them
to close qualification. Update existing task/status/report/build records with
independent implementation, verification, qualification and blocker fields.


## Acceptance decisions and evidence boundaries — 17 November 2026

The user deferred independent human operator/screen-reader participation (“later
will do that”). Keep all12 human worksheet tasks NOT_RUN and do not repeat that
participant question. Native Orca/AT-SPI and agent keyboard/contrast review are
executed engineering evidence with their separate scope.

The actual-host environment uses an ephemeral literal-loopback HTTP API, owned
PostgreSQL17, pinned VictoriaMetrics/VictoriaLogs and a separate unprivileged
installed Telegraf process. No shared console/API/system collector lifecycle or
production infrastructure change is authorized by this execution. Existing
session/CSRF/RLS/approval/application ingestion paths stay enforced. Two scripted
development identities exercise approval separation; they are not human approval.
The real112-line Telegraf probe is explicitly command-output data with unknown/
unparsed log severity, not host authentication/syslog monitoring qualification.

Detail and enlarged-text visual review is required in addition to document-width
checks. Address wrapping, selected option truncation, narrow drawer actions and
scrolling without keyboard focus must be corrected through semantic technical
spans, rem-scaled columns, wrapping and named scroll regions. Preserve the
existing512-character log preview and complete authorized event detail. Constant
series should show one ordinate value rather than three duplicate axis labels.

The real VM cache/evaluation-clock boundary503 is recorded in the existing
backlog. Do not relax the API timestamp fence or alter backend/store settings to
obtain a typography pass. Review the existing supported24h metric window and
retain the15m grid error states as partial operational acceptance. Freeze source
and built assets for repeatable checks; preserve concurrent inventory and stream
refresh changes, distinguishing their source/verification from typography work.
All stages, failed reviewer/harness attempts and prior screenshots remain dated
and separately identified. Owned lab cleanup follows final engineering review;
human qualification and representative fleet/busy-queue acceptance remain later.
