# Recorded incident closure summaries

15 November 2026 · OPS-UI-002 · [plan](../plans/INCIDENT-CLOSURE-SUMMARIES.md)
and [ADR024](../ARCHITECTURE_DECISIONS.md#adr-024--recorded-incident-opening-to-current-closure-summaries).

The existing audited incident opening report now measures original opening to
latest eligible current closure with an exact rational mean and explicit
sample/exclusion denominator. Reopening retains historical clocks, so current
closed state and latest-reopening consistency are mandatory. Restoration fields
retain their existing contracts. The fixed metadata projection adds only
`reopened_at`; CSV appends closure columns. No migration, dependency, collector,
second incident lifecycle or AI product feature is introduced.

The React19/Vite console retains its graphite/teal design. Incidents has an
explicit-load summary with UTC opening interval/site controls in a compact
native disclosure. Duration, sample count and exclusion counts share one view;
the Reports page reuses it and exposes per-row closure measurements separately
from restoration. No external design inspiration was used. The summary rejects
foreign/incomplete/inconsistent evidence and clears it after context changes or
failed refreshes. Queue filters remain separately scoped. Empty and unknown
results stay explicit. [Contract and interpretation](../REPORTS_AND_EXPORTS.md#recorded-closure-ops-ui-002).

## Verification

Executed commands, outcomes, source/build hashes and retained failures are pinned
by [the final evidence](../../artifacts/verification/incident-closure/final.json).
Source001 retains738 source/build files; supplement002 changes only the memory
budget fixture's map initialization. Final Go race/vet/installed checks use an
extracted, hash-checked snapshot and preserve it unchanged during execution.
Verification is scoped; concurrent
Sentinel/FIM/software changes do not gain qualification from these checks.

- Scoped Go race checks cover cohort boundaries, missing/future/malformed clocks,
  reopened/reclosed incidents, zero samples, timezones, long-history nanoseconds,
  reduced rational means, CSV precision, record-budget refusal and existing
  site/audit/grouped-restoration regressions.
- Frontend195 component/regression tests, typing/build and27 API contract/full
  generator/idempotency checks passed. Four hydrated Chrome fixture scenarios
  cover explicit UTC request scope, samples, queue-filter separation, stale
  controls, delayed replies, failure/foreign/empty results, Reports row previews,
  narrow-screen overflow and zero serious/critical scoped axe violations.
- Disposable PostgreSQL17 with a non-owner/non-superuser/RLS-bound pgx role and
  actual HTTPS exercises creation → resolve → close → reopen → resolve → close,
  original-opening eight-second reclosure, an independent pool reload,
  current site revocation and unauthenticated denial. An actual deferred audit
  COMMIT failure returns500 with no report and no committed access audit.
  The built React console reads that actual report and requires a fresh load
  after reload. Separate development identities and deliberately controlled
  clocks are labeled fixtures; no production IdP or human response is qualified.

Retained failures: the first long-duration expectation was one day short; the
first corrected rational expectation omitted fraction reduction. The first
installed run expected six audits after five authorized reports. The next run
timed out150s during compilation before executing tests. The final runner
separates compilation from installed execution. A browser invocation initially
used the root config path; its corrected run found a serious definition-list
structure error. Moving sample text inside its definition fixed that error.
Later final-link attempts failed when shared `/tmp` was full; private owned
temporary directories on the home filesystem completed the checks. The added
memory-budget regression initially accessed an uninitialized fixture map; its
explicit initialization is retained in the test-only supplement.
Responsive screenshots now wait for the existing sidebar transition; displayed
summary timestamps explicitly use UTC. None of those earlier failures is a pass.

## Reproduction and limits

Use the README toolchains on PATH; build the frontend before the installed run:

```sh
npm --prefix frontend run build
cd backend
go test -race ./internal/platform -run 'TestIncidentClosure(Cohort|Exact|API)|TestIncidentReport|TestScopedReports|TestReportRejects|TestIncidentGroupedRestoration|TestIncidentRestrictedGrouped' -count=1 -v
go vet ./internal/platform
cd ..
npm --prefix frontend run test
python3 -m unittest discover -s tests/integration -p 'test_*api*.py' -v
cd frontend
NOC_CHROME_BIN=/usr/bin/google-chrome npm exec -- playwright test --config=playwright.closure.config.ts --workers=2
cd ..
python3 scripts/run-incident-closure-pilot.py --run --output-dir artifacts/verification/incident-closure-new-run
```

The installed runner requires non-root execution, local PostgreSQL17, Go,
Node, Chrome and the built frontend. Optional `NOC_GO`, `NOC_NODE`,
`NOC_CHROME_BIN`, `NOC_PG_BIN` select documented executables. Evidence directories
are exclusive; prior results are preserved. It creates a new loopback cluster
and disposable database/role, stops its owned process and deletes only its
temporary files. Browser session material is private0600 temporary data.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the declared scoped
checks. Qualification: `PILOT_VALIDATED` only for disposable PG/API/built-console
recorded closure behavior. Blocker: `NONE` within this slice. Historical source
clocks, real human acceptance, installed enterprise identity, CSV browser-save
behavior, high-volume/background aggregation, fleet and production qualification
remain separate. All scoped metadata is scanned before interval filtering; a
narrow date interval alone cannot bypass the2,000-row limit. No production
deployment or database operation occurred. Next executable action: operator
acceptance of the recorded-closure interpretation alongside the pending SEC503
worksheet; general protected-original index census/rebuild requires its own plan.
