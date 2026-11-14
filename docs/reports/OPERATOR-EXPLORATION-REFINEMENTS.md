# Operator exploration refinements

Implemented14–15 November2026 under the user's “do them all” authorization. [Plan](../plans/OPERATOR-EXPLORATION-REFINEMENTS.md), [screen assessment](ELASTIC-SENTINEL-REFERENCE-REVIEW.md) and [ADR018](../ARCHITECTURE_DECISIONS.md#adr-018--operator-exploration-within-existing-authority-and-stores) retain scope and decisions.

The React19/Vite graphite console now has a searchable log field rail, up to10 selected columns and page-only value statistics; exact query/time/as-of-bound histogram metadata, explicit bucket duration, zero/partial boundary intervals and pointer/keyboard time selection. The histogram rejects malformed, mismatched or incomplete evidence. Query totals and returned-page statistics have separate meanings. Existing original/evidence access remains enforced.

Alerts expose scoped stored configuration and evaluation health for log/numeric/evidence-gap rules. Scans stop at1000 log records/1000 connectors and2000 output rows; incomplete counts are lower bounds. Enabled configuration, evaluation errors, stale/unobserved evidence, insufficient log coverage and maintenance routing suppression remain distinct. Rule/group queue filters use existing persisted log-rule IDs and exact connector/condition identities.

Infrastructure adds paged metric tiles and a table, with24 collectors/page and at most4 concurrent queries. Linux Telegraf total CPU busy is100 minus explicitly identified cpu-total idle; memory uses the declared used-percent field. Per-core values are not averaged. Unsupported collectors, ambiguous series, absent readings, stale/unverified source evidence and unavailable queries stay explicit. Values are percent; source sample, store evaluation and query clocks are separate. Sorting applies to the displayed page, and metric intensity conveys value only. Native Sentinel and other collector families remain unsupported by this initial grid contract.

Incident templates are durable typed runbooks, independently reviewed by a current lead/admin with90-day review expiry. Approved content is immutable; changes require a new draft. Application requires current version, same site, current reviewer eligibility and unexpired approval, and preserves template provenance in an ordinary incident. Draft/expired/retired/self-reviewed/cross-site templates cannot be applied. Status, priority and ownership filters work in SQL/memory paging and persist through URL/shared/personal views. Existing incident lifecycle, owner assignment, audit/change and idempotency boundaries remain authoritative.

No schema migration, store, collector, dependency or AI feature was added. Existing dirty Sentinel/schema/recovery work was preserved. There was no production deployment or production-data operation.

## Local operator use

Open the existing development console at `http://127.0.0.1:9258` and sign in with
the retained development account. Under Infrastructure, Asset inventory exposes
the CPU/memory grid and its table alternative; Log Intelligence → Log explorer
exposes fields, selected columns and the histogram after an executed search.
Alerts exposes rule health and rule/group filters. Incidents exposes
status/priority/ownership filters and the expandable incident-template library.
Create a draft, have a different eligible lead/admin review it, then select the
current approved template in Create incident. Retirement preserves existing
incident provenance. No test events or templates were seeded into this console
by the disposable qualification runner.

An additional authenticated read-only check of the existing console API passed
rule-health, runbook paging, incident-filter and collector paging requests;
[the result](../../artifacts/verification/operator-local-readonly.json) records
its scope. Rule health correctly returned zero configured rules in that
development workspace. This check did not restart services or qualify device
sampling, production identity or the binary's exact source revision.

## Verification and exact limits

The frozen source is `.local/operator-verification-source`, based on HEAD f832b43 plus the retained working files. [Source and built-console hashes](../../artifacts/verification/operator-source-manifest.json) bind executed code; installed dependencies use the pinned existing frontend manifests. The [installed supplement manifest](../../artifacts/verification/operator-installed-source-manifest.json) changes only the isolated runner/test diagnostics and identical-fixture retry. Product code and built frontend remain identical. Both [initial](../../artifacts/verification/operator-source.tar.gz) and [installed](../../artifacts/verification/operator-installed-source.tar.gz) archives contain1,121 declared files and pass exact archive/manifest/source hash comparison. Later concurrent edits do not inherit qualification.

The disposable pilot uses actual non-owner/non-superuser PostgreSQL17 with current migrations, actual VM1.154.0/VL1.54.0, an HTTPS in-process API and Chromium. A labeled Telegraf-format fixture enters authenticated approved ingress and numeric policy; log query input is normalized and written directly to the isolated index. This qualifies query/display integration, not native device sampling, log original ingestion/receipt recovery or source truth. Templates are created/reviewed/applied through real APIs and observed through an independent pgx pool and browser reload. Temporary lab identities are separate from production IdP qualification.

VictoriaMetrics query visibility can lag an accepted write; the pilot waits for actual readback before browser assertions. Initial missing data remains missing in the console and the manual refresh reads again. Early runner failures exposed wrong fixture acknowledgement/normalization assumptions and this visibility delay; they were corrected without weakening readback, authorization or evidence requirements. Browser review also fixed field checkbox sizing, dynamic column width and a StrictMode-aborted mutation controller.

Run from the repository root with documented Go/Node on PATH:

```sh
npm --prefix frontend run check
npm --prefix frontend run test
npm --prefix frontend run build
cd backend
go vet ./internal/platform ./internal/logintel
go test -race ./internal/platform ./internal/logintel -count=1 -timeout=30m
```

Browser fixtures use the dedicated9263 console port, separate from the local collector console:

The30-minute limit above is for a future monolithic rerun. This session retained
the default10-minute timeout and then ran only the unfinished tests in two
15-minute batches; exact executed commands are in the aggregate's continuation
artifact. No assertion, security rule or external-test prerequisite was relaxed.

```sh
NOC_CHROME_BIN=/usr/bin/google-chrome TMPDIR=/tmp npm --prefix frontend run e2e -- --config=playwright.operator.config.ts --workers=1
```

For installed query/persistence checks, build the console first. The runner requires a non-root user, PostgreSQL17 binaries, Docker with locally present VM1.154.0/VL1.54.0 images, Node, Go and Chromium. It creates a new literal-loopback cluster and uniquely named containers, uses ephemeral protected password/session files, then stops only its own services and removes the disposable cluster. It does not reuse a production database or alter an existing collector.

```sh
NOC_GO=/path/to/go NOC_NODE=/path/to/node TMPDIR=/tmp python3 scripts/run-operator-pilot.py --run
```

Qualification applies only to these declared localhost operations. Production identity, broad fleet coverage/capacity, native metric-grid support, general index rebuild, closure-cohort summaries and human SEC503 worksheet/reviewer acceptance remain open.

## Final results — 15 November2026

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the declared component,
split regression, browser and localhost query/persistence scopes. Qualification:
`PILOT_VALIDATED` for that bounded installed path only. Blocker: `NONE` within
this implementation scope. No migration or production operation occurred.

| Check | Actual outcome and scope |
| --- | --- |
| Frontend regression and build |177 tests passed/zero skipped; typing passed within `tsc --noEmit && vite build`. The existing main console bundle triggers Vite's500kB warning. |
| Hydrated browser fixtures |Six checks passed, including desktop/narrow layout, exact histogram context, alert filters, verified percentages, template current version/StrictMode retirement and scoped accessibility. API interception is explicit fixture evidence. |
| Backend race regression |Initial platform run timed out at600.051s; logintel passed. Two unchanged-source continuation batches passed in230.177s/90.556s. Combined inventory has438 platform top-level passes/28 explicit skips and71 logintel top-level passes/one explicit skip;1,053 unique passing test/subtest outcomes. All466 listed platform tests have a pass or declared skip outcome. The initial run remains `FAILED`; continuation does not convert it into a passing monolithic run. |
| Backend static/API contracts |`go vet ./internal/platform ./internal/logintel` exited0 on the frozen source. The API contract suite passed23 tests/zero skipped. |
| Actual localhost pilot |`TestOperatorInstalledStoresAndConsole` passed in36.35s; Go and outer runner exit0, zero live skips and cleanup complete. Actual CPU busy2%, memory used42%, exact matching log query/field column, filter reload, independent-pool template provenance and retirement are verified. Separate temporary accounts supply development review authority. |
| Retained evidence |Both source archives and built artifacts match their manifests;28 result/source artifacts are SHA256-pinned in the aggregate. Existing localhost API read-only checks passed separately. |

[The final aggregate](../../artifacts/verification/operator-final-summary.json)
retains exact per-run results, all29 skipped external test names/reasons, source
deltas, artifact hashes and qualification limits. [The installed result](../../artifacts/verification/operator-installed/summary.json)
and [Go/browser output](../../artifacts/verification/operator-installed/go.txt)
retain the actual store/display/persistence assertions. Skipped real identity,
RLS, recovery, device and other installed paths are excluded; the separate
operator pilot qualifies only the declared path above.

Next executable action: complete the existing SEC503 operator worksheet and
retain independently reviewed answers. Native/fleet grid support, incident
closure cohorts and general protected-original index rebuild remain separate
backlog work; the four authorized refinements are complete.

Final handoff checks cover435 local file links,28 artifact pins, exact source
archives and affected diff whitespace. The first documentation checker treated
an existing two-space Markdown hard line break in task.md as invalid; the
corrected checker preserves that valid unchanged formatting. [Documentation evidence](../../artifacts/verification/operator-doc-check-final.json)
retains final document identities and outcomes; the earlier checker result is
also retained. No application suite was repeated for these documentation edits.

## API generator continuity correction — 15 November2026

Later shared API regeneration omitted the operator contracts because they had
only been written into the generated JSON. The existing API suite reproduced
the missing `alertRuleHealth` path:23 tests, one error. The same regeneration
also removed owner/priority/rule/group query parameters, incident-template
creation/review/application documentation and log histogram query metadata.
The earlier archived runtime/pilot results retain their original scope.

[operator_openapi.py](../../scripts/operator_openapi.py), called by the existing
[generator](../../scripts/generate-openapi.py), now owns those contracts. The
helper copies the legacy shared log response schema before adding overview-only
metadata, preserves unrelated API families and is idempotent. It adds no
runtime endpoint, dependency, migration, permission change or new product
functionality. ADR018 remains the existing contract decision.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for generator/contract
tooling. Qualification: `NOT_APPLICABLE` for this tooling-only correction.
Blocker: `NONE`. All23 existing API checks pass, and three additional tests run
the actual generator in a disposable directory to verify contract retention,
exact second-generation output and response-schema isolation. Shared generation
matches the isolated expected operator delta; unrelated contracts are preserved.
[Final evidence](../../artifacts/verification/operator-generator-final.json)
retains the initial failure, executed commands, source/API hashes and a verified
source archive. Go/browser/installed tests were not repeated because runtime
sources did not change; concurrent source receives no new qualification.

Next executable action remains the independently reviewed SEC503 worksheet.
Future `python3 scripts/generate-openapi.py` runs preserve these operator
contracts; the existing API checks and `test_operator_api_generation.py` verify
that continuity.
