# Hard-audit remediation — first implementation increment

Date: **2 December 2026**. Task: **AUD-REPO-20261202-FIX**.
Authorized by the user: “start now using the audit report”.

Seven of the nine audit findings now have implemented, scoped-verified
corrections. HA-006 and HA-007 have concrete mitigations and remain **IN_PROGRESS /
PARTIAL** for their broader acceptance. Full platform qualification remains
**UNQUALIFIED**. This is implemented source and local evidence, not a deployment.

The [original audit](REPOSITORY-HARD-AUDIT-2026-12-02.md) retains its frozen
findings and failed baselines. This continuation supersedes only its next-action
navigation and the finding statuses below. It does not relabel earlier failed
runs as passes or claim whole-current-tree acceptance while concurrent work
continues. [Portable results/source identities](evidence/hard-audit-remediation-20261202.json)
and the [execution plan](../plans/HARD-AUDIT-REMEDIATION-2026-12-02.md) retain scope.

## Finding status

| Finding | Implementation / verification | Delivered behavior and limit |
| --- | --- | --- |
| HA-001 | **IMPLEMENTED / PASSED** | Active metric/infrastructure screens consume the actual collector API matrix wrapper; zero series, measured zero, clocks and freshness remain distinct. Foreign/malformed collector, asset, workspace, metric and site evidence fail closed |
| HA-002 | **IMPLEMENTED / PASSED** | Thirteen exact original agent fixtures enter the Git-visible source set. A narrowly scoped additive Git attribute preserves the original CRLF XML fixture. Git-only export matches all 6,557 original baseline identities; six affected original packages pass |
| HA-003 | **IMPLEMENTED / PASSED** | Asset/incident parent inventories have server paging and server search. Collector/sensor selectors offer bounded next/previous pages, including eligible sources beyond100 unrelated records. Empty messages explicitly refer to the current page |
| HA-004 | **IMPLEMENTED / PASSED** | Changed controls invalidate visible results, abort prior reads and reject superseded telemetry/flow/sensor replies. Returned identities must match the request. A late failure/finalizer cannot overwrite the current read |
| HA-005 | **IMPLEMENTED / PASSED** | Neighbor read and unexpected authority errors propagate. A legitimate authority denial still produces explicit restricted evidence. Three previously swallowed failures are reproduced and corrected |
| HA-006 | **IN_PROGRESS / PARTIAL** | Five-second total request budgets cover root-cause, suppression and maintenance-impact assessments while respecting shorter callers. Actual private PostgreSQL cancellation rolls back write/audit/watermark and releases the same-workspace fence. Broader retained-size/concurrency hot-path work remains |
| HA-007 | **IN_PROGRESS / PARTIAL** | Docker uses npm ci; six build/default-service inputs have verified immutable manifest pins. A source/override check is wired into make/CI. APT package snapshots, actual image build/provenance/SBOM/scans and staged rollback remain open |
| HA-008 | **IMPLEMENTED / PASSED** | Null/blank/boolean point values no longer become measured zero. Severity-only totals sum all categories independently of order; explicit totals, including zero, retain authority |
| HA-009 | **IMPLEMENTED / PASSED** | Active deployment/security guidance points to the current backend schema authority and ordered migrations. Historical schema030 qualification is kept separate |

All PASSED statuses are limited to their declared scope. They do not qualify
real collector/store delivery, estate visibility, model accuracy or production.

## Source changes and boundary preservation

### Telemetry, pagination and result identity

[collectorTelemetry.ts](../../frontend/src-svelte/collectorTelemetry.ts) validates
the real response envelope and requested identity before its data enters the
active chart. It preserves the backend's response, source clocks and freshness;
it does not reconstruct observations or reinterpret a stale sample as healthy.
[charts.ts](../../frontend/src-svelte/charts.ts) accepts that canonical wrapper
and repairs the independently reproduced fallback numeric/count defects.

[P0Workspaces.svelte](../../frontend/src-svelte/P0Workspaces.svelte) now binds each
read to its query identity and AbortController. Changing source, metric, window
or flow filters clears old evidence. Completed empty matrices display an exact
zero series count; malformed replies show an error rather than an empty success.
Explicit select labels also give the controls stable accessible names.

[App.svelte](../../frontend/src-svelte/App.svelte) carries real collection
continuations and query parameters through parent asset/incident lists. Its page
reads guard actor, workspace, route and request generation. Local asset filtering
is labelled as filtering the loaded page. The small shared
[entity page parser](../../frontend/src-svelte/entityPages.ts) rejects malformed,
duplicate, oversized and non-advancing pages. Native buttons/forms preserve the
existing console style; no screen redesign or unbounded inventory preload was
introduced.

No backend authentication, workspace/site authorization, telemetry query
validation, post-query authority recheck, mutation version or CSRF control was
removed or weakened. No telemetry store, collector or dependency was replaced.

### Git-only agent completeness

All thirteen original log fixtures were hash-checked against SOURCE_BASELINE.json
before staging. Narrow .gitignore exceptions expose those exact paths only;
runtime logs remain ignored. No fixture was fabricated or edited to pass.

The first Git-only export revealed an additional packaging issue: upstream
`* text=auto eol=lf` normalized the original CRLF
`plugins/parsers/xpath/testcases/openweathermap_5d.xml`. An Aether-owned
`.gitattributes` in that fixture directory disables conversion for that exact
file. The Aether source-inventory script explicitly classifies this additive
metadata; the original baseline is unchanged. Renormalizing only that one index
entry preserves the original bytes rather than changing the fixture.

The resulting Git-index export reports **6,557 original files, zero changed or
missing originals, zero unclassified additions**. The fixture/metadata changes
were staged so this Git-only verification includes them; this task created no
commit or push and did not stage the whole working tree. A future commit must
retain these changes together.

The staged original data intentionally retains one trailing-space log line and
CRLF XML. `git diff --cached --check` therefore reports whitespace in those
original fixtures. This was recorded, not hidden by changing their bytes or
relaxing global whitespace checks. The scoped application/configuration diff
passes its whitespace check.

### Dependency errors and bounded assessments

[maintenance_impact.go](../../backend/internal/platform/maintenance_impact.go)
propagates claim/observed-neighbor errors and separates an unavailable authority
read from a legitimate authorization denial. Component tests exercise actual
pgx interface error boundaries, including errors returned after row iteration;
these are not installed source-store outage tests.

[assessment_budget.go](../../backend/internal/platform/assessment_budget.go)
adds a domain-owned five-second request budget to three interactive assessments.
It leaves Store.With, setup/admission budgets, worker leases and commit/audit/UI
watermark serialization intact. Existing service availability already has its
own five-second bound. This change does not impose a generic timeout on durable
workers, backup/recovery or all transactions.

An actual non-owner PostgreSQL fixture writes an asset, audit and watermark
inside a transaction, then blocks on SQL under a shorter 200ms caller budget.
Cancellation rolls all three back. A second same-workspace request recovers in
the recorded **204.392ms** wait; subsequent reads and all pooled connections are
clean. This is one controlled observation, **not** a p95/p99, throughput result,
fleet SLO or proof that every unbounded collection path is repaired.

### Build inputs and schema guidance

[release-images.lock.json](../../deployment/release-images.lock.json) retains
immutable manifests for the existing named Node, Go, Debian, PostgreSQL,
Keycloak and Caddy versions. Authenticated registry transport was used and each
manifest body digest matched its response identity. No application image was
built, fetched for deployment or started. Existing development image overrides
remain available; the explicit release-env check rejects mutable overrides.

[check-release-inputs.py](../../scripts/check-release-inputs.py) runs in make/CI,
requires the reviewed source pins and lockfile-strict npm installation, and can
check an explicitly supplied bounded environment file without exposing values.
See [release input operations](../operations/RELEASE_INPUTS.md). A pinned base does
not pin a subsequent apt-get update; package/repository snapshots and actual
release artifacts remain required before closing HA-007.

The schema correction links live source authority rather than hard-coding048
into another operating document. The private backend verification exercised the
captured schema048 source; no migration was authored or applied to an operating
installation by this increment.

## Executed checks

| Check | Actual result / limit |
| --- | --- |
| Initial chart regressions | Three reproduced failures: missing canonical-wrapper series, false-zero coercion and incomplete severity-only totals. Corrected chart set7/7 passes |
| Svelte check |37 active components; zero compiler/type errors or warnings |
| Frontend regression cases |95 individual cases pass; zero fail/skip using Node24 test-isolation=none |
| Production bundle |Passes. Final recorded build retains a >500kB chunk warning; no threshold was raised. Concurrent wider console changes remain part of the checked input |
| New browser cases |17 distinct cases have passing evidence:11 initial passes, then6 passes after correcting implicit select accessible names. This is two declared source variants, not a fabricated single17-case final run. Zero skips/flakes in the recheck |
| Browser environment |System Chrome157.0.8103.78 against an isolated production bundle with fulfilled API fixtures; pinned Chromium and installed identity/RLS/store behavior remain unqualified |
| Backend scoped race |10 pass events, zero failures/skips: neighbor read/authority failures, caller budget, actual SQL cancellation, existing maintenance impact and root-cause ranking |
| Backend vet/API build |Pass on the captured backend snapshot; all six remediation-owned backend files match those checked identities |
| Actual PostgreSQL |Private PG17.12/schema048, generated disposable databases/roles and restricted runtime. Child database/role census0/0; owned server stop exits0; private socket removed |
| Agent Git source |All6,557 original identities match after the exact metadata correction. Earlier missing-fixture/CRLF export attempts retained |
| Original agent packages |All six selected packages pass: globpath, file, filestat, tail, intel_baseband and grok. This is not an all-plugin/OS run |
| Release/deployment checks |Three new release-input tests and two existing commissioning-configuration tests pass; synthetic-env Compose rendering exits0; source image check passes |
| Whitespace |Scoped tracked application/config diff passes. Original staged fixture whitespace fails for preserved upstream bytes as explained above; no full repository whitespace pass claimed |

Failed initial attempts remain in
`artifacts/verification/hard-audit-remediation-20261202/`. Existing completed audit
stages were not re-run to improve a headline. New checks target the changed
behavior; the failed browser cases alone were retried after the label correction.
Full-current-tree Go/browser/Python suites and production tests were not claimed.

## Remaining work and next executable action

1. **HA-006:** declare representative retained-size/concurrency cohorts for the
   remaining hot Tx.All/transaction paths. Measure actual hold/wait/memory behavior
   in disposable PostgreSQL, then select bounded domain projections/limits while
   retaining authorization, audit/commit ordering and truthful partial outcomes.
2. **HA-007:** choose a reviewed immutable APT repository/package set, produce the
   actual application image and its provenance/SBOM/security/license evidence,
   then verify staged upgrade/rollback under separate release acceptance.
3. Retain the audit's pinned-browser, real identity/device/recipient, sustained
   fleet, independent custody, current-schema multi-store restore and production
   qualification gates. A local fixture pass does not close them.

Overall implementation remains **IN_PROGRESS** for complete audit remediation;
verification **PARTIAL**, qualification **UNQUALIFIED**. There is no blocker to
the next safe source/measurement action. No production deployment, live credential
change, device scan, service cutover, destructive operation or migration execution
against an operating installation was performed.


## Retained-size and artifact continuation — 2 December 2026 (in progress)

User-directed execution continues from the first increment. Raw evidence is
`artifacts/verification/hard-audit-continuation-20261202/`. Earlier successful
scopes remain retained; this section adds new measurements and integration.

- HA-006: actual restricted PG17.12/schema048 cohorts at 100/1000/10000 synthetic
  alerts, seven warm samples each, show baseline median cursor holds
  1.457620/9.095857/73.112020 ms and allocated bytes 341888/3338160/33438992.
  These are component observations, not fleet latency or peak RSS.
- ADR-063 bounds the three read-only inference handlers: complete tables only,
  5000 rows/table, 16000 decoded rows/transaction, 16 MiB total JSON and 256 KiB
  per row. Repeated SLO reads share complete transaction evidence. Overflow is
  HTTP503 `assessment_capacity`, never a successful truncated inference.
  General workers and Store.With serialization/authorization/audit fences stay.
- New actual SQL/race cases pass exact/overflow/oversized/aggregate boundaries,
  rollback, real same-workspace blocking/recovery and independent-workspace
  progress. Cancellation tests from the first increment remain independent.
- Frozen current-source backend vet and full Go tests pass: 3298 test pass events,
  140 declared skips. Python integration passes 497 cases with 135 declared skips.
  This boundary precedes the newly justified security dependency correction;
  its subsequent verification is still being recorded.
- A controlled linux/amd64 image was built successfully with frozen inputs,
  provenance metadata, verified runtime package closure and built-console copy.
  Its first failed attempt exposed the missing shared ATT&CK JSON in the console
  stage; the Dockerfile now copies that source. Non-root/read-only/no-capability
  smoke and Syft SBOM generation pass. This is an isolated candidate, not a
  deployed release. Exact source and image identities are retained.
- Pinned Playwright Chromium156/revision1248 ran 200 fixture cases:198 initial
  passes, two old-contract failures. Corrected server-search and canonical flow
  fixtures subsequently pass individually; setup failures are retained. This is
  not a single final200-case run or installed identity qualification.
- Actual Trivy0.77.0 artifact scanning found actionable go-jose/libzstd issues
  alongside unresolved OS advisories. ADR-064 records the corrections, signed
  snapshot/package/hash lock and attribution collection. Security clearance,
  further toolchain/package corrections, final artifact rescan and real-API
  console acceptance remain in progress; no clean-security claim is made.

No production operation or migration was performed. Disposable PG runners stop
owned clusters and retain zero generated database/role censuses for their scopes.
The first real-console attempt refused a Unix-socket administrator URI; the next
reached actual local login and exposed stale navigation selectors in its test
script. Those attempts are failed evidence, not passing installed acceptance.
Full platform qualification remains UNQUALIFIED; retained-size and release work
remain PARTIAL pending the final evidence and declared deployment/estate gates.
