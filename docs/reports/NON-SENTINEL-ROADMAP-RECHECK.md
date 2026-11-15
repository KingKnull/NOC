# Non-Sentinel roadmap/code recheck — 15 November2026

This increment fixes log-session disclosure and stale schema qualification,
reconciles recovery status and retests the non-Sentinel platform. The user
explicitly reserved Sentinel for work on another computer and authorized
sub-agents. Dedicated native code, tests, runners and operational processes were
excluded. Other existing and concurrently changing files were preserved.

Implementation: `IMPLEMENTED` for the repairs and scoped reconciliation below.
Verification: `PARTIAL` overall; individual passing and failed scopes are separate.
Qualification: `UNQUALIFIED` for installed/production behavior; documentation
reconciliation is `NOT_APPLICABLE`. Blocker: `NONE` for safe development;
installed gates require their named services, organizational identities,
recipients, supported estate and independent acceptance.

## Scope and code/roadmap crosswalk

The editable catalogue retains309 IDs,45 F-requirements and44 AC-gates.
Current totals are59 implemented foundations,78 partial and172 missing;
all full-enterprise qualification remains open. Generated consistency proves
representation, not individual capability completion. The source audit retains
107 checked roadmap links and its selected source identities in
[the audit evidence](../../artifacts/verification/roadmap-retest-20261115/audit/source-reconciliation.json).
This is a targeted source reconciliation plus broad component retest, not a
line-by-line or production audit of every capability.

| Roadmap requirement | Current source/evidence | Conclusion and remaining work |
| --- | --- | --- |
| G0 supported installation | [Pilot matrix](../PILOT_SUPPORT_MATRIX.md), existing deployment/commissioning | Organizational owners, exact device/identity/gateway profile and acceptance remain open |
| G1 deterministic detection/response | Metric state machines and [monitoring-loop contract](../MONITORING_LOOP_ACCEPTANCE.md) | Three runnable qualification validators were stuck at schema21; current schema/ledger repair restores an executable path. Actual supported failure/page/incident/clear acceptance remains open |
| G2 current identity/isolation | `logs_api.go`, `logs_explorer.go`, `logs_analytics.go`, `logs_exports.go` and existing membership/tail checks | Slow queries and downloads now retain originating-session authority. Fixture races pass; installed PostgreSQL/OIDC/browser qualification remains open |
| G2/G4 recovery | [Shared schema contract](../../backend/internal/dbschema/schema.go), [recovery compatibility](../RECOVERY_SCHEMA_COMPATIBILITY.md), bounded retained database evidence | Earlier020/021 incompatibility is historical. Corrected SEC-014/DEP-010/011/013/014/021 descriptions retain partial status; coordinated SQL/metric/log/original/key recovery, PITR, custody and release acceptance remain open |
| G3 infrastructure depth | Existing discovery/inventory/service code and catalogue NET/MON/INT prerequisites | Protocol-derived topology, qualified device configuration backup/restore and selected supported estate remain open |
| UI workflow and fixed dashboards | [Dashboard crosswalk](DASHBOARD-UI-UX-AUDIT.md), existing shared views/wallboard | At audit capture, eight modes and partial UI-007/UI-010 were present; UI-008/UI-009 were missing. Independent governed-dashboard code appeared during retesting and is outside this qualification. Installed operator acceptance remains open |
| G4–G6 availability/scale/expansion | Existing backlog, workload tools and [execution roadmap](../EXECUTION_ROADMAP.md) | Model/component evidence does not qualify fleet fairness, HA, measured capacity, offline release, restore or new capability gates |

## Repairs and failure evidence

The log-query reproducer returned200 after logout, expiry or a replacement
session was created:18 adversarial failures, six valid controls passed.
Three durable-download reproductions continued all605357 bytes after first-chunk
session invalidation. These baseline failures are retained in
[API evidence](../../artifacts/verification/roadmap-retest-20261115/api/summary.json).

`logCurrent` now receives the originating request and authenticates its original
cookie before rechecking current membership. Search, patterns, analytics,
originals, evidence, incident context, rule health and backend health use that
fence. Durable exports recheck the original session before each authorized
chunk alongside existing owner/job/fingerprint/current-membership controls.
Already-sent bytes remain sent; an ended session stops continuation and preserves
the incomplete declared body. The last check and socket write are not atomic.
No public response schema, endpoint or migration changes.

The monitoring-loop validator rejected a synthetic valid schema30 record
because it hardcoded21. Linux/commit validators had the same defect.
[Baseline reproduction](../../artifacts/verification/roadmap-retest-20261115/backend/schema-baseline.json)
retains that result. All three now use the backend's current declaration and
require exact ordered source and applied migration sets. The actual Go lab
captures server/schema/ledger/role properties in one read-only repeatable-read
transaction. Maximum/count alone cannot conceal a missing version.

The original schema21 fixture is unchanged; the separately generated
[current fixture](../../tests/integration/fixtures/monitoring-loop-stage-current-v2.json)
uses actual Go encoding and MemoryStore accounting. Fixtures establish no
installed acceptance. Historical stage-v2 evidence without `schema_versions`
requires fresh qualification. Missing/duplicate/future/reordered/noninteger
ledgers and unavailable source contracts fail closed.

Palette/dashboard CSS moves the same existing typography declarations into
central roles; the checker is unchanged. Initial broader lint failures and
112 declarations were retained. Other CSS changed concurrently outside this
increment, so later tree state does not retroactively change the captured result.

## Executed verification

- Frontend type/build: passed.176 selected non-Sentinel component tests and76
  browser fixture tests passed, zero skips/flaky cases. A separate19258 Vite
  server preserved the existing9258 service and was cleaned up. An initial full
  component command also passed210 tests before the exclusion was narrowed;
  this read-only run changed no Sentinel code/process. The dedicated Sentinel
  fleet browser suite was excluded.
- API session/health/export races:16 top-level tests/49 pass events, zero skips
  or failures, exit0; scoped formatting/diff passed. Captured14 relevant inputs
  stayed unchanged after capture; no full backend freeze is claimed.
- Current Go/Python schema serialization and independent negative validators:
  executed results and exact commands retained under the backend evidence directory.
- Initial broad non-Sentinel Go vet/library tests passed. Platform tests initially
  failed the new pre-fix download regressions. Broad races timed out after5m
  during repeated bcrypt fixture bootstrap; the captured stack was computing a
  password hash, not proof of deadlock. That run remains failed/incomplete;
  narrower passing races do not relabel it.
- Initial Python selection ran369 tests with one collector-host readiness failure,
  one driver/import error and121 skips. Dedicated lab opt-ins were absent. The
  fixture failure exposed a named-publication readiness race; product hardlink
  validation remained protective. Initial failures remain retained.

[Frontend evidence](../../artifacts/verification/roadmap-retest-20261115/frontend/run-001/summary.json),
[API evidence](../../artifacts/verification/roadmap-retest-20261115/api/summary.json),
[backend baseline](../../artifacts/verification/roadmap-retest-20261115/backend/backend-baseline-001.json)
and [Python baseline](../../artifacts/verification/roadmap-retest-20261115/backend/python-001.json)
retain commands, hashes, failures, exclusions and limits. Final backend/Python
results are appended below after execution. No skipped installed test is reported
as passing. `/tmp` was nearly full, so tests used the dedicated repository cache
temp directory without removing operational data or evidence.

## Remaining executable work

Run the repaired monitoring-loop/Linux/commit scenarios against documented
explicitly disposable PostgreSQL17/VM/Telegraf profiles, retaining actual current
schema/ledger, process, input/store and cleanup evidence. Organizational
identity/device/paging/human acceptance remains distinct from those labs.
Reconcile the current CLI smoke fixtures' remaining hardcoded schema21 backup/
installation records, then execute their independent negative cases with a
current isolated CLI binary. Continue actual identity/RLS and coordinated
multi-store recovery qualifications in roadmap order; Sentinel stays with its
separate owner. No G0–G6 gate or full roadmap completion is established here.

## Final recheck results

The [aggregate evidence](../../artifacts/verification/roadmap-retest-20261115/summary.json)
retains executed commands/output hashes, subordinate summaries and current
source identities. The final selected platform run passed833 test/subtest events
with21 installed exclusions; initial non-Sentinel library tests passed559 with
five exclusions. Log-library races passed250 with two installed exclusions;
current Go schema-fixture race passed one, zero skips. Scoped API races passed49,
zero skips. These are test-event counts, not module or release qualification.
Final non-Sentinel vet and six separate API/worker/admin/log/decoder builds exited0.

During the final platform run, `shared_views.go` and `server.go` changed
independently; the capture records both deltas. New governed-dashboard code is
outside this increment's qualification. The passing broad run cannot establish
full final-tree coverage. Later builds/vet passed their own captured scope.

Final collector fixture tests passed43 plus25 repeated disk-mode timeout cases,
zero skips/failures. A controlled publication observation showed visible
`running.json` at nlink2 under the publication lock, then nlink1 after settled
publication. Fixture readiness now acquires that exact owned lock before reading
state. The product's unsafe-hardlink rejection and originals remain unchanged.
Arbitrary killed named-publication recovery remains open. The test import fix
works independently of repository-root `sys.path`.

Final Python selection ran383 tests:261 passed,121 skipped, one API-contract
error. New concurrent `/dashboard-widgets` routes lacked their OpenAPI operation
at that capture; the existing complete-route test correctly rejected them.
This failure is separate from the repaired schema/collector/API-session checks;
it remains failed until the owning dashboard increment supplies and verifies
its complete route contracts. No test or API validator was relaxed.

The subsequent current-tree asset check exited0 with typography and29 bundled
font integrity/license checks passing after external stylesheet changes. Current
frontend typing also exited0. Earlier captured lint failures stay historical;
this additional check does not qualify the concurrent dashboard UI. Cairo remains
the bundled Arabic fallback; IBM Plex Sans Arabic availability is unchanged.

Actual repaired monitoring-loop preflight exited2, read current schema30 and
confirmed available loopback/tool checks, but retained missing disposable admin/
telemetry URL/password/opt-in settings and absent `--run`. No database, store,
gateway or live scenario was contacted. Catalogue consistency and CRLF-aware
whitespace/syntax checks passed; affected document links were checked separately.
Overall verification remains `PARTIAL`, with the Python route-contract failure,
failed/incomplete broad race attempt, concurrent source drift and unexecuted
installed/full-roadmap gates explicitly retained.

The final path-existence check inspected813 local links and found one missing
concurrent LOG-UI-001 target, `artifacts/verification/log-operator-workspace.json`.
Its separately named real-browser/read-only artifacts exist, but were not
substituted for the claimed aggregate manifest. The owner must retain that
actual manifest or correct its evidence claim. This discrepancy and successful
generator/whitespace checks are in
[final documentation validation](../../artifacts/verification/roadmap-retest-20261115/final-validation.json).

Subsequent [settled path recheck](../../artifacts/verification/roadmap-retest-20261115/final-validation-003.json)
found the LOG-UI-001 manifest had been published by its owner:816 paths resolve
with zero missing targets. The earlier missing-target observation remains
historical. The independent complete-route API recheck still exits1 for the
concurrent dashboard operations; catalogue and whitespace checks exit0.
