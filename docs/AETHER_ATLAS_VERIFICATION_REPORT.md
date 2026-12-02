# AETHER ATLAS verification report

**Verification date:** 2026-12-02  
**Scope:** Phase 0/1/2 history and current Phase 3 Command Center/Wallboard integration
**Qualification:** component-level frontend evidence only; installed/production qualification remains open

## Phase 3 Command Center and Wallboard verification

**Implementation:** IMPLEMENTED for the bounded nested projection frontend batch; full directive remains IN_PROGRESS. **Verification:** PARTIAL overall: frontend/compiler/unit/build/fixture-browser/visual PASSED, selected Go contracts FAILED before test execution on concurrent package-test compilation. **Qualification:** UNQUALIFIED for installed identity/RLS/stores, complete route features, streams/performance and production.

| Check | Actual result |
| --- | --- |
| Frontend check/build | 25 runes components, zero compiler warnings/compatibility syntax/Svelte diagnostics; Vite 156 modules, CSS 110.48 kB / 18.27 kB gzip and JS 351.22 kB / 111.69 kB gzip. |
| Unit | 68 passed, zero failed/skipped. Seven new cases cover true zero, exact totals above sample size, scope/clocks/bounds/duplicates/continuation, aggregate overflow, coherent estate totals, safe metadata and server-clock deadlines. Helpers are unchanged since that run. |
| Full production-preview Chromium | 146 passed, zero failed/skipped/flaky. Includes 17 new command cases and preserved shell/log/triage/duty/change/detail workflows. |
| Additional visual run | Eight existing populated viewport cases reran with capture-only extensions for estate/table views; all pass. Runtime source unchanged after the full suite. |
| Covered interaction/accessibility | Manual/30s polling, no default poll, offline/hidden/error pause, cleanup, late scope replies, viewer drawer, safe text, empty/error/overflow, real fullscreen/refusal, scale, mobile keyboard scrolling and automated WCAG 2.0/2.1/2.2 AA-tag checks pass. |
| Visual review | Eight top and eight estate desktop captures, four asset-evidence captures, mobile dark/light and real large fullscreen reviewed. A blank numeric/string refresh select was repaired and regression-tested; wallboard list density was adjusted. |
| Selected Go | First attempt failed at `collector_replay.go:110` (undefined `io`). After concurrent source added the import, retry failed at `aether_collectors_test.go:64` (`f.now` undefined). Zero command tests executed. Vet not run after that prerequisite failure. Both JSONL results retained; no unrelated source repair by this task. |

[Summary](../artifacts/verification/command-workspaces-20261202/summary.json), [81 frontend identities](../artifacts/verification/command-workspaces-20261202/source-identities.json), [backend contract/observed concurrent identities](../artifacts/verification/command-workspaces-20261202/backend-source-identities.json), [build log](../artifacts/verification/command-workspaces-20261202/build.log), [full browser JSON](../artifacts/verification/command-workspaces-20261202/browser-results.json), [extra visual JSON](../artifacts/verification/command-workspaces-20261202/visual-browser.json), [initial Go](../artifacts/verification/command-workspaces-20261202/go-contract-tests.jsonl) and [Go retry](../artifacts/verification/command-workspaces-20261202/go-contract-retry-tests.jsonl). `current/` holds full-suite captures and `visual/` the extra estate/table captures. Initial browser run 33/34 and the repaired 17-case run are retained. The mobile scroll fix adds a labeled focusable region with a narrowly documented compiler false-positive suppression; actual keyboard and axe checks pass.

Frontend commands use Node 24 as documented, `npm --prefix frontend run test` and `build`, then production-preview Chromium on isolated port 9361 with 2 workers and retained JSON/log/output paths. Go 1.26.10 uses `GOMAXPROCS=2 GOTOOLCHAIN=local GOPROXY=off GOCACHE=/tmp/aether-atlas-runes-go-cache`, `go test -p 2 ./internal/platform -run '^TestCommandCenter' -count=1 -json`. The existing standalone-PostgreSQL test prerequisites were read; no test executed or database started because compilation failed. Fixture API/auth paths are intercepted; no operating API, service, credential, dependency, migration or storage change by this task.

Next: rerun selected Go contracts after the concurrent test repair, and continue the authorized Dashboard Directory/Saved Dashboards source batch independently. Phase2 evidence above/below is a frozen earlier baseline; current source identities are this batch's manifest.

## Phase 2 verification

**Implementation:** IMPLEMENTED for the global design-system/shell batch. **Verification:** PASSED for declared frontend/compiler/unit/build/fixture-browser/visual scope. **Qualification:** UNQUALIFIED for installed identity/stores, complete 43-route functionality, whole-product WCAG/performance and production. **Blocker:** NONE for the next authorized source batch.

| Check | Actual result |
| --- | --- |
| Frontend check/build | 24 runes components; zero compatibility syntax/compiler warnings/Svelte errors or warnings; production build passes (153 modules). CSS 103.04kB / 17.24kB gzip; JS 332.10kB / 105.69kB gzip. |
| Unit cases | 61 passed, zero failed/skipped, including preference bounds, all route identities/icons, page matching, honest environment/snapshot state and safe counts. |
| Production-preview Chromium | 129 passed, zero failed/skipped/flaky; all 43 navigation destinations plus the forwarder alias exercised. |
| Accessibility/interaction | Covered shell/dialog states pass automated WCAG 2.0/2.1/2.2 AA-tag checks; keyboard page search, group/rail preferences, storage failures, mobile focus/close/route focus, themes, local fonts and reduced motion pass. |
| Visual | Eight dark/light desktop captures at the four specified sizes; mobile dark/light/navigation and finder reviewed. Brand/context overlap found visually, repaired in scoped mobile CSS, and verified by a geometric regression assertion. |
| Backend/installed | No new Go/schema/storage/service change; no new backend/installed/production test claim for this frontend-only batch. Prior Phase 1 scoped Go evidence remains historical. |

[Summary](../artifacts/verification/svelte-shell-20261202/summary.json), [source identities](../artifacts/verification/svelte-shell-20261202/source-identities.json), [compiler check](../artifacts/verification/svelte-shell-20261202/check.log), [unit log](../artifacts/verification/svelte-shell-20261202/unit-tests.log) and [current browser JSON](../artifacts/verification/svelte-shell-20261202/browser-results.json) retain actual outcomes. `current/` holds the final captures. Initial six browser failures (accessible shortcut/count names and hidden session details matching an older text query) were corrected and retained in `integration-browser.json`; the intermediate repaired run and visual mobile repair are also retained. No requirement was weakened. All fixture API/auth reads are intercepted; no operating installation was commissioned.

Commands: Node 24 PATH, `npm --prefix frontend run check`, `test`, `build`, then `NOC_CHROME_BIN=/usr/bin/google-chrome NOC_UI_VIDEO=off NOC_UI_PRODUCTION=1 NOC_UI_PORT=9360 npm --prefix frontend run e2e -- --workers=2 --reporter=line,json`, with explicit evidence/output paths. No sandbox escalation was needed in this continuation. The full directive stays active; next is the purpose-built Command Center/wallboard batch.

## Phase 1 verification

**Implementation:** IMPLEMENTED for the source migration and bounded asset/incident/detail repairs. **Verification:** PASSED for the declared frontend/compiler/unit/build/fixture-browser scope; backend evidence is scoped below. **Qualification:** UNQUALIFIED for installed/production behavior. **Blocker:** NONE for the next Phase 2 source batch; live pgx needs `NOC_TEST_ADMIN_URL`.

| Check | Executed result |
| --- | --- |
| Normal frontend check/build | PASS — compiler gate reports 19 active runes components with zero compatibility syntax/warnings; `svelte-check` reports 0 errors and 0 warnings; Vite production build succeeds, 145 modules. |
| Unit regressions | PASS — all 8 current test files, 0 failed/skipped. Four new contract cases also ran directly with the TAP reporter and passed. |
| Production-preview Chromium | PASS — all 114 cases, 0 skipped, 0 unexpected, 0 flaky; final duration 25.8s. |
| Selected Go contracts | PASS — 17 memory/HTTP tests; 1 explicit live-pgx skip, 0 failures. The skip reports `NOC_TEST_ADMIN_URL absent; actual pgx bulk triage/rollback/authority remains unqualified`. |
| Go vet | PASS — `./internal/platform` with Go 1.26.10. This is not a whole-backend test/vet claim. |
| Visual review | Eight final asset/incident captures inspected at 1280×800, 1440×900, 1600×1000 and 1920×1080. Tested document width does not overflow; detail headers wrap. Global shell/design findings remain Phase 2 work. |

The component migration ran in six batches of three, retaining the existing runes topology component. Returned datasets and reviewed snapshots use raw immutable state; form drafts remain reactive. A detector review initially deep-proxied settings and failed before writes at `structuredClone`. Eight corresponding browser failures were retained, fixed with raw reviewed state, then passed on rerun. Three baseline browser failures were locator ambiguities: navigation was scoped to its landmark, and the actual Report/Protocol combobox roles were used. Product controls and backend requirements were not weakened to obtain a pass.

Evidence: [summary](../artifacts/verification/svelte-runes-20261202/summary.json), [55 frontend source identities](../artifacts/verification/svelte-runes-20261202/source-identities.json), [compiler inventory](../artifacts/verification/svelte-runes-20261202/component-inventory.json), [final browser JSON](../artifacts/verification/svelte-runes-20261202/browser-results.json), [Go JSONL](../artifacts/verification/svelte-runes-20261202/go-contract-tests.jsonl), [vet log](../artifacts/verification/svelte-runes-20261202/go-vet.log), [retained detector failure run](../artifacts/verification/svelte-runes-20261202/browser-batch4-initial-results.json). The `current/` evidence directory holds the final screenshots; `browser-batch1-results.json` through `browser-batch5-results.json` retain accepted intermediate browser runs. Runtime source files were not newer than the accepted production bundle; all 55 current frontend source/test/config identities are retained separately.

Commands used from the repository root (frontend uses `/home/maverick/.nvm/versions/node/v24.16.0/bin` on PATH):

```sh
npm --prefix frontend run check
npm --prefix frontend run test
npm --prefix frontend run build
NOC_CHROME_BIN=/usr/bin/google-chrome NOC_UI_VIDEO=off NOC_UI_PRODUCTION=1 NOC_UI_PORT=9359 NOC_UI_OUTPUT_DIR=../artifacts/verification/svelte-runes-20261202/current npm --prefix frontend run e2e -- --workers=2 --reporter=line,json
```

Browser JSON was retained using `PLAYWRIGHT_JSON_OUTPUT_FILE` in the evidence directory. The local preview listener required the approved sandbox exception; every fixture API/auth route was intercepted, and no operating installation was commissioned. Go commands ran from `backend/` with `GOMAXPROCS=2 GOTOOLCHAIN=local GOPROXY=off GOCACHE=/tmp/aether-atlas-runes-go-cache` and the discovered `/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go` binary:

```sh
go test -p 2 ./internal/platform -run '^(TestMajor|TestServiceRelationships|TestAlertBatch|TestResponseContext)' -count=1 -json
go vet -p 2 ./internal/platform
```

This resolves the earlier missing-PATH/browser prerequisite for the declared scope. No full `go test ./...`, whole-repository vet, new database migration validation, live OIDC/RLS, PostgreSQL/VictoriaMetrics/VictoriaLogs loop, sustained load, stream reconnect or production evidence is claimed. Concurrent database/collector changes are preserved and excluded from this frontend delivery claim. No backend, dependency, schema, storage or operating-service change was made by this migration increment.

Next: the authorized Phase 2 token/shell consolidation, followed by the remaining purpose-built route and installed acceptance phases. The complete 43-route directive remains active.

## Earlier Phase 0 checks — historical

| Check | Command | Result |
| --- | --- | --- |
| Svelte diagnostics | `PATH=/home/maverick/.nvm/versions/node/v24.16.0/bin:$PATH npm --prefix frontend run check` | PASS — `svelte-check found 0 errors and 0 warnings` |
| Frontend regression tests | `PATH=/home/maverick/.nvm/versions/node/v24.16.0/bin:$PATH npm --prefix frontend run test` | PASS — 7 tests, 7 passed, 0 skipped |
| Production build | `PATH=/home/maverick/.nvm/versions/node/v24.16.0/bin:$PATH npm --prefix frontend run build` | PASS — Vite build, 145 modules transformed |
| Diff whitespace | `git diff --check` | PASS |
| Go static analysis/tests | `go vet ./...`, `go test ./...` | NOT RUN — `go` is unavailable on `PATH` |
| Browser/E2E | `npm --prefix frontend run e2e` | NOT RUN in this batch; no live installed service was commissioned |

## Topology batch evidence

The active operations workspace now mounts `TopologyGraph.svelte` for the `topology` route. The component reads `GET {workspace}/topology/graph` with server-supported filters, follows the returned opaque cursor up to the server's bounded 1,000-link cohort, and displays revision/as-of/expiry/limitations. Nodes and links are rendered from the response only; unresolved nodes remain opaque. Link detail exposes relationship state, freshness, ports, timestamps, completeness and retained evidence references.

The regression suite asserts the graph component mount, endpoint, cursor, limitations and relationship filter contract in [frontend/tests/svelte-console.test.mjs](../frontend/tests/svelte-console.test.mjs:53-66). The backend's existing live topology tests cover authorization, fixed-generation paging, site filtering and read-only refresh behavior ([backend/internal/platform/topology_live_test.go](../backend/internal/platform/topology_live_test.go:140-250)); they were not executed in this environment because Go is unavailable.

## Earlier Phase 0 limitations — historical

The following describes the earlier batch only. Current scoped Go/browser/visual evidence above supersedes its environment limitation; installed and full-product qualification remains open.

- No populated operational workspace or authorized browser session was available for visual acceptance.
- No Go test/vet, PostgreSQL/RLS, VictoriaMetrics/VictoriaLogs, SSE reconnect or installed deployment evidence was produced.
- The graph currently uses bounded SVG and deterministic radial placement. A larger graph renderer should be introduced only after measuring the actual graph limits and bundle/runtime impact.
- The full 43-route directive remains active. This report must not be read as production qualification or complete-product acceptance.

## Phase 3 — Dashboard Directory and Saved Dashboards

**Implementation:** IMPLEMENTED for the `dashboards` and `custom_dashboards` frontend batch. **Verification:** PARTIAL overall; frontend/compiler/unit/build/fixture-browser/visual scope PASSED. **Qualification:** UNQUALIFIED for installed identity/RLS/database persistence and production. **Blocker:** no frontend blocker; the selected Go contract command cannot compile the current modified platform test package because `backend/internal/platform/sentinel_live_test.go:359` refers to undefined `sentinelVMWriteBoundary`. This unrelated test file was not changed by this batch.

| Check | Executed result |
| --- | --- |
| Type/Svelte diagnostics | PASS — Node24, runes gate reports28 active components, `svelte-check` reports0 errors/0 warnings. |
| Unit regressions | PASS — all79 tests, 0 failed/skipped. |
| Production build | PASS — Vite transformed163 modules. |
| Focused production-preview Chromium | PASS — all31 dashboard cases, 0 failed/skipped/flaky. Covers directory and saved management routes, permissions, create/edit/duplicate/rename/retire/restore, exact read-back, ambiguous outcomes, bounded history, scope, reload, refresh cleanup and local preference failures. Every API/auth request was intercepted by fixture handlers. |
| Accessibility / visual | Covered WCAG2.2-tag checks pass. Directory/management/data/editor captures were reviewed at1280×800,1440×900,1600×1000,1920×1080; mobile light-mode directory reviewed at390px. Table clipping at narrow widths is horizontally contained by the shared table scroller; no document-width overflow is reported by the browser case. |
| Go dashboard contract | NOT EXECUTED — compilation fails before test selection due to the concurrent Sentinel test symbol above. A current Go regression now compares the backend capability registry with both OpenAPI source enums; the generated OpenAPI source and existing document include the current 20 supported sources. |
| Installed PostgreSQL/RLS/browser runner | NOT EXECUTED — the existing opt-in runner has been adapted to the active Svelte controls and emits the actual installed migration/PostgreSQL version, but running it requires its explicit disposable PostgreSQL environment and a compilable Go test package. |

The dashboard capability, complete-list, exact definition, revision-bound data, sharing scope and history parsers live in `frontend/src-svelte/dashboards.ts`; the page uses `DashboardsWorkspace.svelte`, `DashboardEditor.svelte` and `DashboardPreview.svelte`. A Vite parser failure caused by a browser `history` name shadow was found, corrected with `window.history` and a build-compatible default parameter, then the compiler/build and all31 browser tests passed. No API, schema, database, dependency, service or operating installation change was made by this batch.

Evidence and captured results: [Playwright JSON and images](../artifacts/verification/saved-dashboards-20261202/). The current worktree also contains the adapted isolated runner (`frontend/scripts/installed-dashboards.mjs` and `backend/internal/platform/dashboards_live_test.go`); neither test-owned PostgreSQL nor a production system was started here. Selected Go contract execution should be retried after the concurrent test compilation repair. The next feature batch is server-paged/filterable alert triage; the rest of Phase 3–9 remains active.
