# Numeric-policy historical preview and backtest

Implemented bounded simulation; operational qualification remains open. This completes the historical rule-preview implementation within the guided [numeric-policy editor](METRIC_CONDITIONS.md). It does not qualify the real monitoring loop, supported device/plugin versions, source authenticity, units, real counter semantics or enterprise release. Explicit [monotonic counter-rate rules](METRIC_COUNTER_RATES.md) now share live uint64/rational arithmetic and disclose null baselines, resets and stale intervals; supplied-value rules remain compatible.

The current detector already provides exact resource identity, inclusive thresholds, strict hysteresis, sampled firing/recovery windows and independent selected-value evidence-gap alarms. The implementation extracts sampled advancement and gap timing into shared engines, preserving live transactional alert/audit/paging effects while supplying private simulated effects for historical replay. No database migration or dependency is introduced by this endpoint.

## Source, dependencies and trust boundary

| Component | Responsibility |
| --- | --- |
| [Shared sampled engine](../backend/internal/platform/metric_condition_engine.go) | Original-point ordering, replay/rejection watermarks, future/unsupported/ambiguous evidence, sampled breach/clear windows |
| [Shared gap engine](../backend/internal/platform/metric_gap_engine.go) | Freshness expiry, independent grace/delay, firing watermark and genuinely new evidence recovery |
| [Live numeric wrapper](../backend/internal/platform/metric_conditions.go) and [coverage wrapper](../backend/internal/platform/metric_coverage.go) | Existing transaction, policy binding, alert identity/domain validation, maintenance/classification, audit, scheduling and paging effects |
| [Backtest endpoint](../backend/internal/platform/metric_condition_backtest.go) | Exact bounded history parser, current binding snapshots, private replay and final authority recheck |
| [Editor panel](../frontend/src/NumericBacktestPanel.tsx) and [response verifier](../frontend/src/numericBacktest.ts) | Raw history upload, hashes, charts, exact clocks/dispositions, full totals and stale-response fences |

Dependencies are the existing approved collector configuration/asset identity, exact numeric rule parser, Telegraf batch parser/normalizer and current membership/session/CSRF/version controls. Historical source must supply sample clocks and receipt/evaluation clocks. A store query with sample timestamps alone cannot establish when delivery occurred. Each metric retains its actual `noc_config_revision`; an old/mismatched configuration is disclosed as rejected rather than rewritten to make it pass.

The operator-supplied history is unverified. Numeric values and tags pass the same ingress normalization used by live evaluation at the supplied historical receipt clock. This is an ideal simulation of a continuously active workspace, starting without observations or an existing threshold/gap alert. It cannot reconstruct actual worker delays, transport, concurrent equal-clock scheduling, workspace pauses/resumes, maintenance, classification, delivery, existing alert history or source truth. Ingestion runs before gap scheduling when their clocks are equal; that is an explicit simulation assumption.

## Exact input and API

`POST /api/v1/workspaces/{ws}/connectors/{id}/condition-backtest` requires a current active engineer, session, CSRF and current connector `If-Match`. The body contains exactly three strings: `rules_json`, `collector_definition_hash` and `history_json`. Rules use the existing proposal parser. Query fields are rejected.

`history_json` contains exactly:

```json
{
  "format": "numeric-policy-history-v1",
  "initial_state": "unobserved",
  "starts_at": "2026-11-13T10:00:00Z",
  "ends_at": "2026-11-13T10:10:00Z",
  "frames": [
    {
      "evaluated_at": "2026-11-13T10:00:01Z",
      "batch": {
        "metrics": [
          {
            "name": "cpu",
            "tags": {"host": "example-only", "cpu": "cpu-total", "noc_config_revision": "REPLACE_WITH_ACTUAL_RETAINED_HASH"},
            "fields": {"usage_idle": 10},
            "timestamp": 1794564001000000000
          }
        ]
      }
    }
  ]
}
```

This is a format example, not commissioning evidence. Sample timestamps are **integer nanosecond JSON tokens**. Do not parse and reserialize history with JavaScript numbers. The console preserves raw UTF-8 text and the backend decodes timestamps as `int64`; response sample clocks retain RFC3339Nano strings. Date/time strings must be canonical UTC, with no redundant trailing fractional zeros or precision beyond nanoseconds. Receipt clocks are nondecreasing within the window. Samples may be pre-policy, delayed, out of order, replayed or slightly future: normalization and the shared detector disclose the actual disposition.

Bounds: 256 KiB UTF-8 history, 1–200 frames, at most 2,000 supplied numeric fields including semantically rejected frames, 1–30 rules, and a positive window of at most 31 days ending no later than the server snapshot. Only this exact route permits 2 MiB outer JSON to accommodate string escaping; other body limits remain unchanged. Existing normalization metric/field/tag/freshness/duplicate-series limits still apply to each frame. Durable rate/byte/cardinality admission is not attempted or simulated. A frame normalization pass does not establish that the batch would actually be admitted; the simulator creates no capacity reservations.

Malformed JSON, duplicate/case-aliased/unknown/missing fields, invalid numeric tokens and invalid history clocks/bounds reject the whole request. Structurally valid frames that fail ingress semantics are retained in the report with the reason and `numeric_sample_count: null`. They do not advance numeric state. Unmatched rule series remain unobserved; missing values never become zero.

## Result and operator workflow

Open **Preview rules against historical samples** in the guided policy editor, upload/paste the exact history and run the simulation against the reviewed current collector. Structural validation and independent proposal/approval remain separate actions. A backtest is optional review evidence and cannot replace real commissioning or grant approval.

The result includes the current workspace/collector/version/asset/source/site/template binding; original rule/history byte counts and SHA256; exact canonical rule JSON/hash; every frame outcome; per-rule matching/disposition counts; separate threshold and evidence-gap firing/clear totals; final simulated evidence/condition state; and sampled events/values. Quiet intervals and trailing time independently evaluate gap alarms. Elapsed time alone cannot fire/clear threshold faults, and exact replay cannot refresh evidence or clear uncertainty.

The chart shows discrete supplied values and inclusive thresholds, with accepted and discarded markers. It does not interpolate unobserved values. Exact sample/receipt clocks and dispositions remain in the table. Display keeps the **first 100 events and first 200 matching points per rule**, with explicit truncation; totals and final state cover the complete supplied history. Zero matching points and rejected frames have visible warnings.

Every response states `evaluation_status: simulation_only`, `policy_status: not_proposed`, `source_evidence_status: operator_supplied_unverified` and `operational_changes: false`. No detector, policy, coverage, alert, audit, job, store, idempotency cache or paging records are changed. Replay runs outside the operational transaction; current session, active membership/site, connector version and exact definition/asset binding are rechecked before export. Obsolete results are rejected after rule/history/version/configuration/authority changes, including A→B→A. Actor changes discard the local history draft through the existing keyed editor boundary. Duplicate synchronous submissions are fenced.

## Acceptance and qualification

| Acceptance criterion | Current verification scope |
| --- | --- |
| Same fresh sampled breach/hysteresis/recovery and replay behavior as live ingress | [Backend comparison](../backend/internal/platform/metric_condition_backtest_test.go), actual handler/MemoryStore with fixture store transport |
| Independent gap firing/recovery and exact trailing freshness boundary | Shared-engine/live-domain comparison and one-nanosecond expiry tests |
| Malformed/duplicate/aliased/fractional-clock/unbounded inputs rejected | Parser and HTTP negative/budget cases |
| Semantically rejected ingress and unmatched series cannot imply health | Frame/disposition/nanosecond tests and actual TSX markup |
| Complete totals survive chart/event truncation | 400 matched points and 200 firing/clear cycles with bounded projections |
| Current CSRF/version/scope before snapshot and final export | Post-body and during-simulation authority/binding hooks with complete post-hook snapshots |
| Repeated simulation changes no operational records | Complete MemoryStore snapshot equality; response contains simulated effects only |
| Raw int64 history, canonical rule/hash and response consistency interoperate | Captured actual [httptest fixture](../frontend/tests/support/numeric-backtest-fixture.json), strict verifier and [frontend cases](../frontend/tests/numeric-backtest.test.mjs) |
| Hydrated duplicate/upload/stale-result/authority behavior | [Prepared fixture](../frontend/tests/support/browser-numeric-backtest.tsx); native browser execution remains subject to sandbox availability |

Run `node scripts/smoke-numeric-backtest.mjs --prepare` to prepare the local fixture, or omit `--prepare` on a browser-enabled host. Capture a fresh actual handler response by running the exact Go comparison case with `NOC_NUMERIC_BACKTEST_FIXTURE=/tmp/noc-numeric-backtest-fixture.json`.

The broad race baseline also exposed four pre-existing admission/replay assertions that expected attempted-write accounting never to change. A temporary overlay with the original detector reproduced all four. Updated regressions independently verify exact sample/byte debits and series scope at the store-write boundary, then require complete snapshot equality for every subsequent operational record. The shared no-write snapshot helper still includes quota state. No quota refund or production security control was added to make them pass. The ten-minute broad run timed out in fixture password hashing; the remaining test list was enumerated and all 49 remaining cases passed separately with a 15-minute limit.

The [verification record](../artifacts/verification/numeric-backtest-021.json) reports executed checks and their exact limits. Live PostgreSQL/pgx/RLS, collector/store/identity/transport, representative plugin/units, native browser/accessibility/mobile/operator acceptance and G1 remain open. Source tests and a simulation report cannot qualify real device/service recovery or enterprise readiness.
