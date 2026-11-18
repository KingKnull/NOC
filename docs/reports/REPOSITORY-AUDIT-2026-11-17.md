# Repository audit — 17 November 2026

## Scope and limits

This is a repository-wide automated baseline and targeted follow-up, not a claim
that every source file, deployment profile, live device, identity provider,
production environment or historical artifact has been independently reviewed.
The checkout contains 1,349 tracked files (1,004 under backend/frontend/scripts/
tests). Existing source, migration, task and evidence records were inspected to
select checks; no pre-existing working-tree changes were present.

At the initial audit baseline, the next roadmap task was NET-TOPOLOGY-003 follow-up:
measured Linux AF_PACKET receive/kernel-drop accounting. This audit does not
silently mark the broader roadmap or any external qualification gate complete.

## Checks and findings

| Check | Result |
| --- | --- |
| Frontend TypeScript check | PASS using the declared Node 24 toolchain (v24.22.3) |
| Frontend component tests | PASS: 256 passed, zero failures/skips |
| Frontend production build | PASS; Vite reports a 961.62 kB minified JS chunk (264.46 kB gzip), retained as a performance follow-up rather than suppressed |
| Typography and local font integrity | Initially FAIL: topology component CSS kept 22 semantic `font` declarations outside the centralized typography stylesheet. Moved these token-based declarations into `typography.css`; `check:ui-assets` now passes with all 29 local font integrity/license checks |
| Production font packaging check | PASS: `check:ui-assets --dist` verifies production CSS and byte-identical font/license assets |
| Python integration/schema suite | PASS: 443 tests, 184 explicit prerequisite skips |
| Catalogue consistency | BLOCKED/FAIL at its first missing historical artifact, `artifacts/verification/telemetry-capacity-021.json`. No artifact or pass claim was fabricated. The project status ledger already records seven missing historical references. |
| Go tests, vet and builds | NOT RUN: this environment has no Go executable/toolchain. No Go validation is inferred from frontend/Python checks. |
| Browser E2E (initial baseline) | NOT RUN at the initial baseline because no browser executable was available. A later 188-test run is recorded in the continuation addendum; it used a non-pinned Chromium 153 package and is not installed/production qualification. |

The initial Node 22.22.3 test invocation did not support the repository's Node 24
`--test-isolation=none` option. Re-running with Node 24.22.3 produced the passing
256-test result; no project compatibility workaround was introduced. The Node 24
runtime was obtained transiently from the npm registry and is not a repository
dependency or tracked artifact.

## Change made

Moved 22 existing semantic typography declarations from `frontend/src/topology.css`
to the centralized `frontend/src/typography.css`. The declarations retain the
same selectors and design tokens; layout/color rules remain with topology. The
existing lint now enforces the established typography boundary instead of
exempting component styles or weakening the rule.

## Remaining audit / roadmap blockers

- Complete isolated saturation and failure acceptance for measured AF_PACKET
  receive/drop accounting; source implementation and scoped Go verification are
  complete, but the hosted runner denied required namespaces. Preserve passive
  capture, original, receipt and current-authority boundaries.
- Run full Go test/vet/build and rerun browser acceptance against the repository's
  pinned Playwright browser in CI; the local Go toolchain is absent and the local
  Chromium package used for E2E did not match Playwright's pinned browser version.
- Recover and verify the seven exact missing historical catalogue evidence files
  from trusted retained copies before expecting the catalogue check to pass.
- Continue the extensive P0–P3 roadmap in dependency order. Installed estate,
  independent human acceptance, custody, production, capacity, HA and recovery
  gates require their stated external evidence and cannot be declared complete
  by a code-only audit.

No database migration, dependency change, production operation or qualification
claim was made by this audit.

## Continuation addendum — AF_PACKET scoped verification

After the baseline above, the per-socket accounting implementation and a dedicated
GitHub Actions workflow were added. Run [44160161672](https://github.com/KingKnull/NOC/actions/runs/44160161672)
passed Go 1.26.10 race tests for neighbor capture/delivery/CLI, platform integration
test compilation, `go vet` for the affected packages and CLI build. The same run's
preflight showed that the hosted runner denies unprivileged user/network namespaces;
its isolated packet saturation and PostgreSQL/API/cleanup step was skipped and is
`NOT_RUN`. An earlier isolated attempt failed with `/proc/self/uid_map: Operation
not permitted`. Thus this is scoped source verification, not successful native
packet acceptance or qualification. A new full `Verify` run [44160931187](https://github.com/KingKnull/NOC/actions/runs/44160931187)
failed at “Check source and generated assets”. The step groups several commands;
its hosted log download returned EOF. Local reproduction established that TypeScript
and UI asset checks pass, while `python3 scripts/generate-feature-register.py --check`
blocks at the missing ignored historical input
`artifacts/verification/telemetry-capacity-021.json`. This matches the seven absent
historical evidence references already recorded in the repository. Do not fabricate
a replacement: recover the trusted original or keep the consistency gate blocked.
The older run [44158144636](https://github.com/KingKnull/NOC/actions/runs/44158144636)
also failed at the combined step, with its specific command undetermined. Full Verify
has not passed on latest source.

Next audit/roadmap blockers remain: rerun isolated acceptance on a runner with the
required namespace capability; resolve the seven missing historical catalogue
evidence references from trusted originals; run browser E2E in a browser-capable
environment; and continue the large dependency-ordered roadmap and external
installed/production gates. Overall roadmap and whole-
project audit status remains `IN_PROGRESS` / `PARTIAL`.

## Continuation addendum — frontend performance, browser checks, and CI diagnostics

To address the recorded 961.62 kB entry bundle, substantial workspaces and detail
panels are now loaded on demand with React `lazy`/`Suspense` while the navigation
shell remains mounted. The Node 24.22.3 production build now emits a 352.54 kB
entry chunk (106.64 kB gzip); the largest deferred chunk is 79.91 kB. Vite no
longer emits the >500 kB chunk warning; the warning threshold was not raised.

The complete frontend component suite passes 256/256, TypeScript passes, font and
typography checks pass (29 local font/license checks), and the production build
passes. The Python integration/schema suite passes 443 tests with 184 explicit
prerequisite skips. The full browser suite passes 188/188 in 5.8 minutes using a
temporary Chromium 153 package and bundled ffmpeg from npm; this is broad browser
verification, but not the pinned Playwright Chromium 156 run, and does not qualify
installed/production behavior. Two test corrections were made: accept valid HTTP
304 font-cache responses and use actual keyboard traversal for `:focus-visible`.

The full `Verify` workflow was adjusted to keep the catalogue integrity gate strict
but execute it last, after independent build, Go, Python, and browser checks. Its
next CI run must establish those results. Catalogue consistency remains blocked
by seven missing historical evidence files; no replacement is synthesized. The
local environment still lacks Go and PostgreSQL 17, so full Go suite and isolated
AF_PACKET/PostgreSQL acceptance remain incomplete. The broader roadmap remains
`IN_PROGRESS`; this addendum is not a completion or release claim.
