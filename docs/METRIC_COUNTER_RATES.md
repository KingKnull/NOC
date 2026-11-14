# Approved monotonic counter rates

Numeric condition rules now support an explicitly approved `counter_rate` mode in the existing collector policy, guided editor, live detector and historical backtest. No dependency or database migration is introduced. This is implementation evidence; real collector units, device counter behavior, transport, PostgreSQL and production acceptance remain unqualified.

## Policy and arithmetic

Add this optional object to an otherwise complete [numeric rule](METRIC_CONDITIONS.md):

```json
"counter_rate": { "scale_numerator": 8, "scale_denominator": 1 }
```

The rate is `(current counter − previous counter) × scale_numerator / scale_denominator / elapsed source seconds`. Each scale is an explicit integer from 1 to 1,000,000,000; fire and clear thresholds must be nonnegative and retain strict hysteresis. For a byte counter, 8/1 expresses bits per second. Select the real measurement, field and complete interface/host/resource tags; the scale does not establish the field's unit or meaning. Omission preserves existing supplied-value rules, canonical bytes and policy fingerprints.

Counter samples must be unquoted unsigned decimal integer tokens in the uint64 range, 0 through 18,446,744,073,709,551,615. Negative values, decimal fractions, exponent notation, strings, booleans, null and overflow are untrusted counter evidence. Counter baselines, deltas and nanosecond source intervals remain exact decimal strings. The detector calculates a reduced rational rate and compares it to the canonical approved decimal thresholds using exact arithmetic. A floating point value is provided for display only; rounding cannot cause a threshold fire or clear.

## First samples, resets and loss of evidence

Two fresh, ordered, trusted samples of the same approved series are required. The first sample establishes a baseline with a null display value. An unchanged counter over a valid interval establishes an observed zero rate. A decreasing counter establishes a new baseline with `counter_reset`; wraps are treated identically because the implementation does not infer a rollover width or missed increments. An interval exceeding the rule's freshness budget establishes a baseline with `counter_gap`. Neither condition fabricates a zero rate or clears an existing fault.

Reset, stale interval and identity/value/clock uncertainty reset pending breach and recovery windows. A later comparable interval starts a new sampled window. An exact replay, old sample or rejected watermark cannot refresh the baseline or complete a delay. Conflicting same-time or otherwise untrusted evidence invalidates the baseline; two later trusted samples are required again. A malformed persisted baseline fails the operational transaction rather than silently repairing detector state.

Optional [numeric evidence-gap alarms](NUMERIC_EVIDENCE_COVERAGE.md) remain independent. A baseline is insufficient rate evidence and cannot recover a firing gap. A newly derived rate may recover that gap while its threshold fault remains firing. Heartbeats and other numeric fields also cannot substitute for the selected rate evidence.

## Operator and API evidence

The guided editor offers supplied-value and monotonic-counter modes, explicit scale fields and the same structural validation and independent approval controls. The conditions panel displays an awaiting-interval message and an unobserved value for baselines, resets and gaps. Firing and recovery evidence retain both original counters, their source clocks, exact delta, interval and rational rate.

Historical simulation uses the same live engine. Counter points, sampled events and final state carry `counter_rate` evidence with `status`, `counter`, `previous_counter`, `from`, `to`, `interval_nanoseconds`, `delta` and `rate_exact`. Non-derived points have null values and are omitted from numeric chart marks. The console verifies exact integer arithmetic, clocks, scale, reduced rational rate and its display projection before showing the report. Gauge reports retain their existing shape. Historical input is operator supplied and does not establish source authenticity or actual receipt/admission behavior.

## Verification and remaining acceptance

Consolidated verification is pending (`../artifacts/verification/counter-rates-021.json`); [scoped browser evidence](../artifacts/verification/counter-rates-browser-021.json). Focused checks cover uint64 limits, strict policy parsing, live/backtest agreement without operational writes, retained exact fire/clear evidence, reset/stale/invalid evidence and replay, precision-sensitive threshold decisions, corrupt-baseline transaction rollback, sampled-window restart, JSON evidence restoration and independent evidence-gap recovery. Frontend checks cover exact scale import/canonicalization, Go report interoperability, forged arithmetic rejection and unknown-value/chart presentation.

These tests use synthetic values with the actual API/domain path and fixture transport. Supported collector/plugin/device versions, real rollover/reset behavior, units, PostgreSQL persistence/concurrency, browser interaction, store/network/restart and measured estate qualification still require the [pilot matrix](PILOT_SUPPORT_MATRIX.md) and [acceptance suite](TESTING_AND_ACCEPTANCE.md). Compound/enum conditions, discovered resource mapping, dynamic thresholds and anomaly detection remain open.
