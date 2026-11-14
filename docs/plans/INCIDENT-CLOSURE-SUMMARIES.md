# Incident opening-to-closure summaries

15 November 2026. User-authorized continuation of the Elastic operator review.

## Scope and acceptance

Extend the existing audited `reports/incidents` opening cohort `[from,to)` with
an additive `summary.closure` object and per-row closure measurements. Preserve
all existing restoration fields and their numeric contract. Require current
`state=closed`; the latest closure must be valid, between opening and `as_of`,
and at or after a valid latest reopening when present. Count samples,
not-currently-closed, missing-closure, invalid-closure and invalid-reopening
separately; those categories partition the opening cohort. An absent mean is
null, never zero. Closure can occur after `to`. Exact integer nanoseconds,
decimal second strings and a reduced rational mean reuse existing arithmetic.
This measures recorded coordination time, not outage time or verified outcomes.

Reuse fixed metadata projections, current workspace/site authority, the 2,000
record all-or-nothing budget, audit-before-delivery and CSV neutralization.
No schema, migration, collector or dependency change. CSV appends columns.
The generator preserves the new contract on regeneration.

Add an explicitly loaded compact Incidents summary with UTC opening interval
and exact site controls; queue search/status/priority/owner filters do not define
its cohort. Bind returned evidence to requested workspace/site/interval and
authority, reject incomplete/malformed totals, and invalidate on context/stream
changes. Show loading, failure, unrequested, empty and missing-sample states.
Reuse the same closure display in Reports and expose per-row closure status.

## Design direction

- Operator console: dense, subordinate evidence panel above the incident queue.
- Retain React/Vite, existing graphite surfaces, teal accents and typography.
- Pair the duration with its sample denominator and cohort exclusions.
- Use tabular figures and a plain definition list; no decorative chart or motion.
- Put UTC interval/site controls behind native disclosure to preserve queue space.
- At narrow widths stack controls and wrap exact fractions/metadata.
- Preserve native labels, keyboard focus, live status and explicit empty states.

## Verification and risks

Run scoped Go report/transition tests for cohort boundaries, all exclusions,
reopening/reclosure, timezone normalization, nanosecond precision and long
durations; retain existing scope/audit/CSV/budget regressions. Run meaningful
frontend validation/rendering tests, typing/build and hydrated desktop/mobile
browser checks for request binding, stale/error/empty evidence and accessibility.
Run the closure report through disposable PostgreSQL with actual HTTP mutations,
an independent pool reload, site denial and audit persistence if prerequisites
are available. Distinguish those checks from real human/device/production use.

Existing report scans all scoped metadata before interval filtering; an interval
alone cannot avoid the budget. Legacy clock uncertainty and old/malformed data
remain explicit. A stale/failed refresh cannot continue displaying prior values.
No production operation is authorized. Existing independently reviewed outcome
reports and pending human SEC503 acceptance keep their own qualification.
