# AETHER ATLAS — approved numeric condition alerting

Implementation version 0.1.0; current database migrations through 021. The original numeric-condition increment used schema 020. This adds deterministic numeric alerts to the existing Telegraf collection path. It does not qualify real devices, the installed store, paging or enterprise scale. See [collection](TELEGRAF_COLLECTION.md), [pilot scope](PILOT_SUPPORT_MATRIX.md), [execution gates](EXECUTION_ROADMAP.md) and [current status](../task.md).

## Policy and identity

An engineer proposes 1–30 explicit rules for an already approved collector. A different lead/admin approves the exact policy fingerprint. Rules bind to the current collector definition hash, monitored asset/source ID and site. Unknown fields, missing fields, invalid numeric values, unsupported measurement families and internal-agent metrics fail validation. Submitted and canonical JSON definitions are bounded to 16,000 bytes through the action API. Optional `gap_alarm` independently governs [selected numeric evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md); omission preserves legacy disabled behavior and fingerprints.

Each rule selects one measurement/field and the **complete** retained resource identity tags. A partial tag match cannot combine multiple hosts, VMs or interfaces. The volatile result/status_code tags are excluded from resource identity. Unknown incoming tags make an otherwise matching series uncertain because omitted identity could merge distinct resources. Multiple same-time matches with differing volatile tags are ambiguous; duplicate normalized series/timestamps are rejected before storage. New identity values do not silently update an approved rule. Commission exact tags against real samples before approval.

Units and threshold meanings are operator-reviewed facts. Without `counter_rate`, the detector compares supplied numeric/boolean values; strings/null are ignored and invalid/nonfinite fields reject the batch. Optional [monotonic counter rates](METRIC_COUNTER_RATES.md) derive exact rates from two fresh trusted unsigned integer samples. Latency percentiles and application availability are not calculated. Compound/range/enum comparisons are not implemented; a numeric probe rule must be chosen against its actual result-code semantics and may not cover every failure type. One collector still has one configured asset; per-resource discovered assets require additional mapping work.

Example definition for a specifically reviewed Linux host:

```json
[
  {
    "key": "cpu_idle",
    "name": "CPU saturation",
    "measurement": "cpu",
    "field": "usage_idle",
    "identity_tags": {"host": "approved-host", "cpu": "cpu-total"},
    "unit": "%",
    "direction": "below",
    "fire_threshold": 10,
    "clear_threshold": 20,
    "fire_seconds": 120,
    "recovery_seconds": 120,
    "max_age_seconds": 180,
    "severity": "critical"
  }
]
```

Use the real host tags, not the sample identity above. For `below`, fire is inclusive ≤ and clear is inclusive ≥; clear threshold must exceed fire threshold. For `above`, fire is inclusive ≥ and clear is inclusive ≤; clear threshold must be lower. Strict hysteresis prevents the middle band from clearing a firing condition. Delays are explicit integers from 0 to 86,400 seconds; freshness is 60–86,400 seconds. Severity is warning, major or critical. Zero delay means one fresh qualifying sample can transition immediately; approval must deliberately include zero.

## Evaluation and transactions

Only new, ordered samples at or after policy approval and within the rule freshness budget participate. Original nanosecond clocks order the detector, independently of millisecond time-series storage. Future-dated samples within ingress tolerance remain uncertain for detection; ingress rejects clocks beyond its existing tolerance. Older/out-of-order/pre-approval samples cannot refresh a rule or create an occurrence. An exact replay cannot complete a firing/recovery delay or erase uncertainty.

Sampled windows require repeated qualifying evidence separated by no more than the freshness budget. Wall-clock passage alone cannot prove a sustained breach or clear. A gap, an intervening nonqualifying sample, conflicting same-time values or identity uncertainty resets the relevant pending window. A rejected nonfuture timestamp fences older/equal evidence; only a later accepted sample can restart evaluation. Future uncertainty does not fence a valid current-time sample. A single delayed batch can contain a qualifying window only if its individual samples remain fresh when evaluated.

Telegraf batches are validated, then accepted by the local time-series store. Coverage commits separately using original source clocks. The final operational transaction revalidates the current collector configuration and atomically commits numeric detector state, alert transitions, audit and paging intents along with updated connector sample metadata. Store writes/coverage/PostgreSQL are not one distributed transaction: a failure can require replaying a stored batch. Detector state makes the domain transitions idempotent; storage duplicate/conflict behavior still needs live qualification.

A firing rule creates one occurrence and uses existing severity classification, maintenance suppression and paging configuration. An observed clear completes that same occurrence, with the sampled value/window and approved policy in recovery evidence. A later breach starts a new occurrence. Numeric faults do not set device/service availability, including when another source event updates that asset. Missing selected values remain unobserved/stale/uncertain; the existing heartbeat/whole-stream gaps do not prove that every configured field is present. Optional [per-rule evidence-gap alarms](NUMERIC_EVIDENCE_COVERAGE.md) now detect that absence/uncertainty independently; new trusted evidence can recover a gap while the threshold fault remains active.

## Retirement and validation

Replacing a numeric policy, approving a new collector revision, or disabling the collector retires the prior detector. Its latest firing fault remains firing with `condition_evaluation_state=retired` and `routing=condition_retired`. Retirement records no numeric recovery. New paging claims/escalations are blocked; routing sweeps retain the fence and cancel undispatched pending/retry/suppressed intents. Already admitted/in-flight gateway requests cannot be recalled and retain delivery history.

A lead/admin can explicitly reconcile a **retired firing** condition with supporting operator validation. The alert becomes recovered with `condition_evaluation_state=operator_validated` and `recovery_reason=operator_validation_after_detector_retirement`. Its original source `observed_at` remains unchanged. Actor/time/assessment are separately recorded. This is distinct from `approved_numeric_clear`; the response cockpit labels it as operator assessment, not source recovery. Incident restoration and closure still require their existing independent evidence/review controls.

Policy replacement keeps old alert/timeline/audit evidence; current detector states start afresh. Old retirement/approval cache replays cannot authorize changes after another policy replaces them. Normal action role, site, optimistic version, CSRF and idempotency checks apply.

## API and operator controls

Actions use the current connector/alert version in `If-Match`, session CSRF and optional stable `Idempotency-Key`:

| Action | Permission and request fields |
| --- | --- |
| `connectors/{id}/condition-backtest` | Engineer: exact `rules_json`, `collector_definition_hash`, `history_json`; current `If-Match`; [bounded historical simulation](NUMERIC_POLICY_BACKTEST.md), no operational writes |
| `connectors/{id}/condition-validate` | Engineer: `rules_json`, `collector_definition_hash`; current `If-Match`; validates the draft without operational writes |
| `connectors/{id}/condition-propose` | Engineer: `rules_json`, `collector_definition_hash`, `reason`, `qualification_evidence` strings |
| `connectors/{id}/condition-approve` | Different lead/admin: exact `definition_hash` |
| `connectors/{id}/condition-retire` | Lead/admin: exact `definition_hash`, `reason` |
| `alerts/{id}/condition-reconcile` | Lead/admin: `evidence`; retired firing numeric threshold or evidence-gap fault only |
| `GET connectors/{id}/conditions` | Current read scope; no query parameters; bounded rule state/value/source clock/freshness, policy metadata and current alert IDs |

Prefixes are `/api/v1/workspaces/{ws}/`. Candidate rules/reason/qualification evidence appear only to engineering-capable readers. Retained workspaces expose evidence without active controls. Current connector and original policy/site/alert scopes apply; active evaluation also validates asset identity. Changed configuration/version/authority invalidates the UI context and requires deliberately reviewing/rebinding retained drafts.

The existing collector panel displays rule phase separately from evidence confidence, exact series identity, sampled firing/clear windows, refresh and canonical alert navigation. Proposal/review/retirement remain contextual controls; no new primary module is added. Retired faults expose a separately labeled validation control in alert investigation. A guided rule editor and server draft validation are now implemented. [Bounded historical preview/backtest](NUMERIC_POLICY_BACKTEST.md) is now implemented using the shared live state machines and exact operator-supplied samples/receipt clocks. Full browser interaction, real plugin samples/units and operator commissioning remain required qualification work.

## Guided draft authoring and validation

Expand **Propose numeric condition policy** in the collector panel. Each rule has explicit key/name, measurement/field, exact retained resource tags, reviewed unit, inclusive breach direction, separate fire/clear thresholds, sampled delays, freshness and severity. Thresholds and delays start blank; zero requires an explicit entry. The editor explains strict hysteresis and the requirement for repeated fresh samples. Optional missing/untrusted-value alarms have their own delay, commissioning grace and severity. Omitted legacy gap settings remain omitted; explicitly disabled settings remain compact `{ "enabled": false }`.

Rules may be imported or copied from the currently approved policy. Import rejects missing/unknown/case-aliased fields, decoded duplicate keys at every JSON depth, invalid template families/tags, duplicate rule keys, nonfinite thresholds, invalid hysteresis/delays and UTF-8 size violations. Import does not infer identities or units. Measurement suggestions are examples within supported families, not evidence that a selected plugin emits a field. The complete source identity and counter/result-code meaning still need real commissioning.

**Validate draft against current collector** calls the dedicated scoped `condition-validate` endpoint using the current connector version, session and CSRF. The server rechecks the session after reading the exact bounded body and current active membership/site/asset/definition inside the transaction. It uses the proposal parser and returns exact canonical rule bytes and SHA256, the submitted text SHA256/byte count and collector/version/asset/source/site/template binding. Validation rejects duplicate or case-aliased threshold/tag definitions rather than silently replacing a value. Input and canonical definitions are each bounded to 16,000 UTF-8 bytes.

This is structural and current-binding validation. It runs no samples and creates no policy, detector, coverage, alert, audit, job, idempotency-cache or paging records. The response says `policy_status=not_proposed` and `evaluation_status=not_evaluated`. A human-readable review explains both inclusive boundaries, explicit zero delays, resource identity and independent gap alarms; exact canonical definitions remain inspectable. The operator must supply policy and commissioning evidence and explicitly review the validated rules before submitting. Independent approval remains a separate action and rechecks current authority/binding.

Rule edits invalidate validation. Collector version/configuration changes retain drafts but require explicit rebind and fresh validation; actor/authority changes discard private drafts. Old validation responses, including A→B→A context changes, cannot revive a previous review. Duplicate validation/proposal submissions are held synchronously. An unverified proposal result retains the draft and requires fresh validation before retry. Candidate reviewers see the same boundary/gap explanations alongside exact proposed JSON. This editor increment introduced no database schema change; its original verification snapshot used schema 020.

[Editor verification](../artifacts/verification/numeric-policy-editor-020.json) covers focused backend race/authority/no-write/parser checks, API contracts, strict build, frontend state/markup/Go-canonical interoperability and local font/typography checks. The hydrated editor fixture is prepared and strictly typechecked; native Chromium cannot launch in this sandbox (`EPERM`), so no browser interaction cases are counted as passing. Run `node scripts/smoke-numeric-policy-editor.mjs` on a permitted browser host. The later [historical simulation increment](NUMERIC_POLICY_BACKTEST.md) supplies real-sample input replay with explicit provenance/uncertainty and no operational effects. Live plugin/store/identity/database, keyboard/accessibility/mobile and operator qualification remain open.

## Qualification limits

Domain/HTTP/race and frontend markup/callback/state checks cover sample ordering, thresholds, delays, recovery, conflicts, rollback, retirement, site/cache/role boundaries and operator wording. Offline native Chromium screenshots provide only static fixture layout evidence. None substitutes for live pgx/RLS, actual collector/store/device/recipient/browser failure-to-recovery exercises, power-loss/disk/backpressure tests or enterprise load. Per-rule evidence-gap detection is now separately implemented; dynamic thresholds, discovered dependencies and anomaly/root-cause intelligence remain unfinished. Optional [monotonic counter-rate implementation](METRIC_COUNTER_RATES.md) now has separate evidence; real source semantics remain unqualified.

Final [verification evidence](../artifacts/verification/metric-conditions-020.json): 267 top-level backend race cases passed/eight conditional skips, 11 focused numeric cases, 35 frontend cases, seven API contracts and strict builds/vet. Native actual-TSX fixture screenshots were inspected at 900/320 pixels. These results preserve the live qualification limits above.

### TEL-021: what replay evidence establishes

An ingestion `204`, a point in a store export, and a sample accepted by the detector answer three different questions. A late clear-valued sample may be stored as history while being rejected for the current alert. Use the source sample clock and `condition.evidence_rejected` reason, not the audit record time, to explain that decision.

| Boundary | Evidence | Limit |
| --- | --- | --- |
| Producer → HTTPS API → store | The [15 November installed loop](reports/ROADMAP-INSTALLED-LOOP.md#executed-evidence) records Telegraf 1.40.3 WAL retry after PostgreSQL COMMIT rejection and API process loss following store acceptance. | Historical, frozen schema 030 run. Not a rerun of today's detector or a store restart. |
| Detector → occurrence | The [detector tests](../backend/internal/platform/metric_condition_replay_test.go) check that a delayed clear cannot recover a firing alert and that a replacement server over the same memory store records duplicate and out-of-order refusals. | Separate cases; the server rebuild is not a PostgreSQL process restart. |
| Store → logical export | The [store restart test](../tests/integration/test_telemetry_store_replay_live.py) checks exact millisecond timestamps, values and multiplicity after a delayed write, duplicate and graceful restarts. | Synthetic normalized points sent directly to one VictoriaMetrics node with 1 ms deduplication. No collector, detector or alert. |

**Remaining integrated check:** On the current disposable stack, fire a numeric occurrence and retain its alert ID, accepted watermark and source sample hash. Across a collector/API restart, submit the original accepted sample and an older clear-valued sample through the approved ingest path. Check all three outcomes on that run: the expected logical points in the authenticated store export, the same firing occurrence and unchanged accepted watermark/hash in PostgreSQL, and authorized audit records distinguishing `exact_replay` from `out_of_order` at their original clocks. Preserve original batch/receipt references and before/after results. A successful component test or the historical pilot alone cannot close this check.

**20 November follow-up:** [The live API replacement test](../backend/internal/platform/metric_condition_replay_live_test.go) now verifies the export, persisted firing state and audit verdicts together on the current API with synthetic collector requests. Two race-enabled runs passed with actual PostgreSQL and VictoriaMetrics. The remaining producer check is to drive that same firing/late-clear scenario via a restarted Telegraf disk WAL, rather than replaying serialized requests from the test client.
