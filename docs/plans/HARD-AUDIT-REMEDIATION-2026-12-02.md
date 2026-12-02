# Hard-audit remediation — 2 December 2026

Authorized by the user: “start now using the audit report”. Execute the open
findings in the [frozen audit](../reports/REPOSITORY-HARD-AUDIT-2026-12-02.md),
beginning with HA-001. Preserve historical evidence and concurrent work. This
authorization covers safe source fixes, tests and isolated verification, not
production deployment, destructive operations or unrelated roadmap execution.

## Execution order and acceptance

1. **COMPLETED — HA-001/008:** add exact backend-shaped telemetry regressions;
   repair envelope consumption and missing/count fallback semantics. Validate
   nonempty/empty/zero/malformed responses without weakening backend authority.
2. **COMPLETED — HA-003/004:** bounded parent inventory/source selection pagination
   and immutable query identity; verify records beyond the first page, changed
   selections, aborted/out-of-order reads, empty states and retained scope.
3. **COMPLETED — HA-002:** narrowly preserve the thirteen original agent fixtures
   and prove their baseline identities and source-copy completeness. Do not
   fabricate originals or broadly expose runtime logs.
4. **COMPLETED scoped correction / PARTIAL broader HA-006 — HA-005/006:** propagate inference dependency failures; inspect and
   measure transaction occupancy using documented disposable prerequisites before
   introducing domain-specific bounds. Preserve serialization/audit/commit fences.
5. **COMPLETED scoped correction / PARTIAL broader HA-007 — HA-007/009:** enforce lockfile-strict builds and reviewed release
   inputs where verifiable; correct active schema guidance by linking the current
   authority. Retain external release/qualification gates explicitly.
6. **COMPLETED — verification/continuity:** execute scoped and integration checks,
   retain actual failures, update the existing task/backlog/status records and
   append remediation evidence without rewriting the audit baseline.

## Controls

Run one agent. Inspect current Git/source state before each mutation. Do not
overwrite dirty files wholesale or re-run completed audit stages. New regression
tests must target observed behavior. Use native bounded API contracts and existing
components; no redesign, store replacement, dependency churn or weakened security
controls. Distinguish fixture/component/actual-store and production evidence.

Evidence root: `artifacts/verification/hard-audit-remediation-20261202/`.
Publish a portable summary and a remediation report once the executed scope is
reviewable. Keep implementation, verification and qualification independent.

## Continuation

The [first implementation report](../reports/HARD-AUDIT-REMEDIATION-2026-12-02.md)
records seven implemented findings and scoped passing evidence. Full remediation
remains IN_PROGRESS/PARTIAL for HA-006 retained-size/concurrency work and HA-007
immutable APT/package/actual-release acceptance. Qualification remains UNQUALIFIED.
Next: declare representative remaining hot-path cohorts and measure actual
PostgreSQL hold/wait behavior before choosing additional domain bounds. Original
audit failures, failed remediation attempts, source boundaries and immutable
fixture whitespace are retained; no production operation was performed.


## Completion acceptance ledger — continuation, 2 December 2026

The user authorized continued execution from the audit. Retain the earlier
scoped passes; this ledger adds missing acceptance without restarting them.

| Requirement | State at continuation start | Required new evidence |
| --- | --- | --- |
| HA-001/002/003/004/005/008/009 | Scoped implementation/verification completed | Recheck only changed dependencies or final integration |
| HA-006 retained-size transaction work | Five-second assessment context and actual cancellation pass | Actual restricted PG cohorts at 100/1000/10000 retained alerts; read/hold/wait/allocation observations; bounded complete-or-error assessment reads; same-workspace rollback/reuse and independent-workspace progress |
| HA-007 APT inputs | Unpinned moving distribution repository | Fixed snapshot, exact package closure and hashes; build must reject drift |
| HA-007 actual artifact | No controlled image built | Source-bound build, artifact identity, package/module/npm inventory, licenses/provenance and security assessment; isolated compatibility/smoke acceptance |
| Final integration | Earlier scoped source boundaries only | Appropriate current-source suites after new changes; retain explicit installed/estate/production prerequisites |

For HA-006, synthetic retained rows contain 1024 bytes of labelled fixture
padding. Measure warm samples separately from functional race checks. Record
allocation counters as process allocation deltas, not peak resident memory.
Proposed guardrails are defensive component limits, not supported estate sizing;
exceeding them must return an explicit unavailable assessment, never a successful
negative inference. Preserve authorization, cursor serialization and audit/commit
ordering. No migration or production deployment is authorized by this ledger.
