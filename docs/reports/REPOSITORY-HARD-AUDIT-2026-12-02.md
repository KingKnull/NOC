# AETHER ATLAS — repository hard audit

Remediation continuation: [first implemented corrections and current finding statuses](HARD-AUDIT-REMEDIATION-2026-12-02.md).
The findings and failed baselines below remain the original audit snapshot;
seven findings now have scoped-verified corrections and two have partial mitigations.

**Date:** 2 December 2026 · **Audit:** AUD-REPO-20261202

**Outcome:** audit report completed; release assurance remains **PARTIAL / UNQUALIFIED**.

**Scope:** source, contracts, local verification, repository completeness and operational evidence across the major subsystems.

The platform has substantial implemented controls and test coverage, but this audit
**does not support an unrestricted production release**. The strongest open
integration defect is that the active infrastructure/metric chart does not consume
the actual API response shape. Fresh-checkout agent completeness, incomplete UI
pagination, result identity, dependency-error handling and release reproducibility
also need work. Nine open findings are recorded below: one P1, seven P2 and one P3.
These priorities express engineering urgency, not CVSS scores or catalogue changes.
No P0 vulnerability was established by these checks; that is not proof none exists.

Three additional baseline issues were corrected by concurrent commits and received
narrow successful rechecks. The full Go and browser baselines remain failed runs;
they have not been relabeled as passes after those corrections.

## 1. Evidence boundary and method

- Frozen source: `cfccf3a5ea636a7940deb88d847a08f3cbf13075`, captured at
  `2026-12-02T19:02:19Z`, including the then-visible dirty working tree.
- Inventory: **8,241 visible files / 54,957,884 bytes**; **8,231 tracked files**
  at initial inspection, including **6,618 tracked files under aether-agent/**.
  The frozen copy had **zero changes detected during copying**.
- Targeted correction rechecks: `7f1074765342a175046a99588cfc57d828a0f8a4` plus
  the live working-tree changes identified in the evidence. Concurrent activity
  changed 38 frozen-file identities by the recorded recheck capture. Original
  whole-suite results apply to the frozen copy, not all later source.
- Read the root engineering instructions, charter, project-status index, task and
  build ledgers, threat model, current code/contracts and relevant prior audits.
  Reconciled older findings against current implementation instead of copying
  their historical status.
- Used one engineering agent. No application, migration, dependency, credential,
  operating service or generated catalogue/contract was changed by this audit.
  Audit-only diagnostics use isolated source copies or Go overlays under artifacts/.
- Removed inherited `NOC_*`, `PG*` and `DATABASE_URL` configuration from test
  environments. No shared database was selected. Network-dependent unit fixtures
  used controlled loopback servers after the sandbox initially denied sockets.
- Go **1.26.10**, agent Go **1.27.4**, Node **24.16.0**. Existing module caches and
  installed dependencies were used; Go module fetching was disabled.

The [machine-readable evidence](evidence/repository-hard-audit-20261202.json)
contains commands, exits, durations, hashes, source identities, failing cases,
probe results and exclusions. [Raw evidence and the frozen source](../../artifacts/verification/repository-hard-audit-20261202/)
are local, gitignored artifacts, not a promise of availability in a fresh clone.
The portable JSON summary preserves the essential results independently of them.
The [audit plan](../plans/REPOSITORY-HARD-AUDIT-2026-12-02.md) defines the authorized
scope. No claim is made that every line of the imported plugin tree was manually
reviewed or that production was penetration-tested.

## 2. Executed verification

| Check | Actual result | Interpretation |
| --- | --- | --- |
| Svelte compiler/runes check | **PASSED**: 35 active components, zero errors/warnings | Frozen active console only |
| Frontend regression command | **PASSED**: 13 top-level test-file pass events, zero failures/skips | Preserve the runner's actual reporting granularity; do not substitute older assertion counts |
| Frontend production build | **PASSED** | JS 481.70 kB / gzip 152.59 kB; CSS 133.91 kB. Build bytes are not a latency benchmark |
| Local UI asset integrity | **PASSED**: 21 WOFF2 integrity/license checks | The suspected retired-console asset-path problem was not reproduced |
| UI color checks | **PASSED**: 184 dark/light checks | Automated coverage is narrower than full accessibility acceptance |
| Frontend dependency tree | **PASSED**: `npm --prefix frontend ls --all --json` | Installed dependency consistency, not CVE clearance |
| Backend `go vet ./...` | **PASSED** with writable audit cache | Initial default-cache permission failure retained separately |
| Backend `go build ./...` | **PASSED** with writable audit cache | Compilation is not installed behavior |
| Backend full non-race suite | **FAILED**: 3,239 pass events, 1 failed test, 133 skips | Root-cause ranking fixture failed; all pass/subtest counts retain their actual scope |
| Backend module integrity | **PASSED**: `go mod verify` | Cache/content integrity, not a vulnerability assessment |
| Python integration/schema suite | **FAILED**: 493 tests, 135 skips, 1 failure and 1 error | Missing API route in frozen contract; one source-copy-specific listener fixture failure, analyzed below |
| Feature catalogue check | **PASSED WITH WARNING**: 311 rows; 45 requirement and 44 acceptance references retained | Seven historical verification artifacts absent; a successful render does not restore missing evidence |
| Agent additive foundation | **PASSED**: 70 Go test/subtest events across state, supervisor, Telegraf adapter and transport; zero fail/skip | `go test ./internal/aether/...`; not all plugins, the CLI, all OSes or fleet qualification |
| Agent original-source integrity | **FAILED**: 13 expected fixtures absent from Git-visible source copy | All 13 exist locally, match baseline bytes, are ignored and are untracked: HA-002 |
| Pinned Chromium | **NOT_RUN**: expected executable absent | `/home/maverick/.cache/ms-playwright/chromium-1248/chrome-linux64/chrome` |
| Browser suite, system Chrome fallback | **FAILED**: 177 passed, 3 failed, zero skipped/flaky | Actual Chrome 157.0.8103.78, frozen production bundle and fulfilled API fixtures; not installed authentication/RLS/store proof |
| Current correction recheck | **PASSED**: 2 selected Go tests and 26 API-contract tests | Concurrent SNMP loader, root-cause fixture and OpenAPI corrections only; no whole-current-tree pass inferred |
| New diagnostic probes | Actual API wrapper yields zero chart series; helper unknown/count defects reproduced; baseline SNMP entrypoint conflict reproduced | Synthetic, non-production inputs; details below |

The initial Go attempts failed on the read-only default build cache; subsequent
sandboxed tests also failed because loopback sockets were denied. Those are
**environment failures**, not application vulnerabilities. They are retained,
and the meaningful full run used a writable cache and permitted fixture sockets.

The Python listener-recovery test failed only in the frozen copy because its
ownership/path comparison resolves the deliberately symlinked node_modules back
to the original checkout. The exact mocked test passes in the original checkout.
It is not filed as a product process-termination defect.

The first system-Chrome attempt could not launch any of its 180 cases because the
long audit TMPDIR exceeded the Unix socket pathname limit. A short private /tmp
resolved that environment problem. The meaningful 177/3 result is the subsequent
run, not a claim of 180 application regressions.

Remaining frozen-browser failures:

1. `svelte-console.spec.ts`: maturity destinations use the Svelte workspaces and
   retain scoped empty state — timeout.
2. `svelte-migration.spec.ts`: login preserves deep links and logout sends CSRF,
   retaining identity on rejection — expected runbook heading absent.
3. `svelte-migration.spec.ts`: retention status and paged holds retain independent
   response shapes — expected hold row absent.

Relevant UI/test files changed concurrently. These failures require a consistent
current-source fixture rerun; they are not independently proven production bugs.
No passing full stage was rerun solely to improve the audit's headline result.

## 3. Open findings

### HA-001 — P1: real metric responses produce an empty active chart

**Evidence: reproduced integration defect; still present in the rechecked source.**
[collectors.go](../../backend/internal/platform/collectors.go), `collectorTelemetry`
(approximately lines 774–833), returns a validated Prometheus envelope under
`result["series"]`. The actual shape is:

```json
{"connector_id":"…","series":{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"__name__":"telegraf_cpu_usage_idle"},"values":[[1796238000,"91.5"]]}]}}}
```

[P0Workspaces.svelte](../../frontend/src-svelte/P0Workspaces.svelte), around line
38, passes the entire response to `extractTelemetrySeries(telemetry)`.
[charts.ts](../../frontend/src-svelte/charts.ts), around lines 109–151, accepts
`root.data.result`, an array at `root.series`, or `root.values`; it does not
consume the actual object at `root.series.data.result`.

**Observed:** the same two-point matrix yields **one series** when passed
unwrapped and **zero series** through the actual API wrapper. Raw authorized
readings can exist while the operational chart shows none. Passing tests use
other shapes and do not close this boundary.

**Correction / acceptance:** adapt the active caller/parser to the canonical API
shape and test the exact backend JSON envelope. Verify nonempty data, legitimate
zero, empty results, rejected malformed/foreign data and freshness metadata in
the actual metric and infrastructure screens. Retain backend scope/revocation
rechecks; no alternate store or collector is needed.

### HA-002 — P2: fresh-checkout agent source is incomplete

**Evidence: reproduced repository completeness defect.**
The root [.gitignore](../../.gitignore) ignores `*.log`. Thirteen original
upstream test fixtures are present and byte-identical to
[SOURCE_BASELINE.json](../../aether-agent/docs/aether/SOURCE_BASELINE.json), but
`git ls-files` does not contain them and `git check-ignore` confirms exclusion.
The Git-visible source copy consequently fails
`python3 scripts/aether/source_inventory.py` against its 6,557-file baseline.

Affected groups: globpath (3), file input examples (2), filestat (2), Intel
baseband (2), tail multiline (1), and grok parser (3). Exact paths and hashes are
in the evidence summary. This is not evidence that their local contents were
changed; it is a reproducibility/retention defect in the repository boundary.

**Correction / acceptance:** include only these exact original fixtures through
narrow ignore exceptions or explicit tracked-file additions. Preserve upstream
bytes and the baseline. Prove source integrity and affected tests from a fresh
Git-only checkout. Do not broadly commit runtime logs or generate substitute
fixtures to satisfy the manifest.

### HA-003 — P2: first-page-only inventories hide permitted records

**Evidence: source-verified visibility defect.**
[App.svelte](../../frontend/src-svelte/App.svelte), lines 116–120, reads only
`?limit=100` for assets/incidents and retains `items` without a collection
continuation. [AssetWorkspace.svelte](../../frontend/src-svelte/AssetWorkspace.svelte)
and [IncidentWorkspace.svelte](../../frontend/src-svelte/IncidentWorkspace.svelte)
filter those supplied rows. Their relationship/coordination pagination does not
paginate the parent inventory.

[P0Workspaces.svelte](../../frontend/src-svelte/P0Workspaces.svelte), lines 59–76,
reads only the first 100 connectors/sources and filters collector/sensor kinds
**after** that limit. Eligible sources later in the inventory cannot be selected;
a first page containing only other kinds can display an empty eligible set even
when a permitted collector exists later.

**Correction / acceptance:** carry the real bounded continuation/search contract
through parent lists and selectors. Exercise 101+ assets/incidents and eligible
collectors placed beyond 100 unrelated records. Preserve site/workspace filters,
actual empty states, stable scope and bounded request budgets.

### HA-004 — P2: query results can outlive their selected identity

**Evidence: source-verified UI result-identity defect; no cross-workspace leak claimed.**
[P0Workspaces.svelte](../../frontend/src-svelte/P0Workspaces.svelte), lines 80–103,
uses one lifetime AbortController and assigns telemetry/flow/sensor replies without
checking the selected connector/source, metric or query generation. The controls
remain editable while reads run, and changing them does not clear already loaded
results. App remounting protects workspace changes, but not these changes inside
one screen.

**Reproduction sequence:** start a metric read for collector A/metric X, change
the controls to B/Y while it is in flight, then let A/X complete. A/X data remains
in the view alongside the current controls and metric-derived title. This is a
source-derived scenario, not a completed browser timing reproduction.

**Correction / acceptance:** bind replies and displayed titles to an immutable
query identity; cancel/invalidate changed reads and reject late replies. Test
out-of-order responses and edits during/after successful reads for all three
P0 query types. Preserve the source labels and actual request identity.

### HA-005 — P2: neighbor inference discards dependency errors

**Evidence: source defect; runtime impact is conditional and not fault-injected here.**
[maintenance_impact.go](../../backend/internal/platform/maintenance_impact.go),
`discoverTopologyNeighbors`, around lines 36–39, discards both errors from
`discoveryRows("link_claims")` and `topologyLatestLinks`. The caller then builds a
neighbor set with `topologyRestricted=false` after successful authority admission.
The helper feeds maintenance impact and
[incident correlation](../../backend/internal/platform/correlation.go).

Failures that leave a transaction valid can therefore be consumed as empty or
partial topology. Some SQL failures already abort the transaction and fail commit;
this audit does **not** claim that every database failure returns HTTP 200.

**Correction / acceptance:** propagate dependency failures or explicitly return
unavailable/partial evidence. Add independent source-error cases and verify that
missing topology cannot appear as a complete negative maintenance/correlation
assessment. Preserve current authority and site visibility.

### HA-006 — P2: callback duration and workspace serialization share an availability boundary

**Evidence: source-verified risk; throughput and outage impact remain unmeasured.**
[store_postgres.go](../../backend/internal/platform/store_postgres.go), around
lines 90–121, holds `ui_cursors ... FOR UPDATE` through the domain callback and
commit. [database_policy.go](../../backend/internal/platform/database_policy.go)
bounds connection acquisition and admission (five seconds by default), then the
admission context is canceled before the callback. The callback uses its caller's
context; those setup limits are not a universal query/transaction deadline.
[Tx.All](../../backend/internal/platform/store.go) can materialize an entire
workspace collection. Some reporting/availability/correlation paths consume it.
The main HTTP server does not impose a general application-handler deadline.

A long callback can occupy the same workspace's commit/serialization fence and
cause otherwise unrelated requests to hit admission limits. Existing metrics
expose important waits, but they do not establish an accepted occupancy budget.
Deployment-specific PostgreSQL statement timeouts were not inspected here.

**Correction / acceptance:** measure retained-size, callback hold and pool-wait
behavior with real disposable non-owner PostgreSQL, then apply domain-appropriate
bounds/paged projections. Retain the existing commit-watermark, authorization,
rollback and audit ordering. Deleting the fence is not an accepted optimization.

### HA-007 — P2: container release inputs are not fully immutable

**Evidence: source-verified release reproducibility risk; no image/CVE claim.**
[Dockerfile](../../Dockerfile) runs `npm install` rather than the lockfile-strict
`npm ci`, uses mutable base-image tags, and installs unpinned distribution
packages. [compose.yaml](../../deployment/compose.yaml) also defaults to tagged
images. `npm install` can reconcile an inconsistent manifest/lockfile instead of
rejecting it. A named tag alone does not identify immutable release bytes.

**Correction / acceptance:** use a reviewed immutable build input set and
lockfile-strict installation, retain image digests/SBOM/license/security-scan
results, and verify a clean controlled build plus rollback compatibility. No
container image was built, fetched, published or deployed during this audit.

### HA-008 — P3: chart fallback normalizers invent or miscount values

**Evidence: reproduced helper defects; production reachability is limited.**
[charts.ts](../../frontend/src-svelte/charts.ts), around lines 80–99, applies
`Number(...)` before rejecting missing values. A supplied `null` sample becomes
**0**, producing `latest=0`, `min=0`, `pointCount=1`. In `normalizeTimelineBuckets`,
a severity-only bucket with critical=3 and warning=5 produces **total=3**, while
its severity map sums to **8**: the fallback sum runs only while total is zero.

The current backend's `collectorQueryEvidence` rejects null metric values, so the
null probe is **not** evidence that actual VictoriaMetrics nulls reach operators
through that validated path. It demonstrates a broken supported helper boundary
for other/future callers. The severity-only input similarly exercises its fallback
contract; an installed malformed analytics response was not demonstrated.

**Correction / acceptance:** retain missingness before numeric conversion, reject
booleans/blank numeric text, and calculate fallback totals after all severity
counts are collected. Test legitimate zero separately from unknown and use
canonical API fixtures where these helpers are called.

### HA-009 — P2: active deployment guidance states an obsolete current schema

**Evidence: source-verified operational documentation defect.**
[DEPLOYMENT_AND_SECURITY.md](../DEPLOYMENT_AND_SECURITY.md), around line 111,
still states “Current source declares schema030”. The audited migration set is
**001–047**, with strict current-version admission in the backend. Historic
schema030 recovery pilots are valid only at their recorded scope.

**Correction / acceptance:** update the active operating guidance to point to the
current schema authority and distinguish current admission from historical restore
qualification. Preserve dated historical reports. Check release, backup and
restore navigation for contradictory “current” statements before commissioning.

## 4. Baseline issues corrected concurrently

These corrections were made outside this audit; they are not attributed to an
audit-authored application change.

| ID | Frozen behavior | Current evidence and remaining limit |
| --- | --- | --- |
| C-001 / P1 | `LoadSecretEnv` loaded `NOC_SNMP_CREDENTIALS_FILE` into the raw environment variable; the dedicated SNMP loader then rejected the two simultaneous sources. An audit overlay reproduced rejection after the real entrypoint loader | Commit `7f10747` removes SNMP from the generic expansion list. Targeted current test passes, proving the file source stays exclusive. A full positive secure-file startup was not qualified on this filesystem, whose root ancestry is mapped to uid 65534 |
| C-002 / P2 | Four new routes absent from frozen OpenAPI: service burn evaluation, maintenance impact simulation, suppressions, incident root cause. Python route contract raised KeyError | Concurrent contract update present; all 26 current API-contract tests pass. No generated file was edited by this audit |
| C-003 / P2 | Full Go suite failed `TestIncidentRootCauseDeterministicRankingAndSuppressions`; expected upstream-first score ≥100, got the primary symptom at 70 | Concurrent fixture now commissions its monitoring asset and checks link-create/approve responses rather than ignoring failures. That exact current test passes. This was not established as a production ranking vulnerability; the complete current suite was not rerun |

## 5. Coverage and subsystem assessment

This matrix records what was examined and what remains unproved. Source presence,
fixture success, installed pilot evidence and production qualification are distinct.

| Area | Current controls/source examined | Assessment and acceptance still needed |
| --- | --- | --- |
| Architecture / ownership | Go API/workers, PostgreSQL, VM, VL, encrypted originals and evidence boundaries; charter/ADRs | Preserve the existing single-platform architecture; no new store/broker justified by this audit |
| Identity / OIDC | `auth.go`, `server.go`, `oidc_transport.go`, identity acceptance records | Issuer+subject, PKCE/state/nonce, secure cookies and per-request local membership controls exist. IdP disable does not revoke existing eight-hour app sessions; commission the documented local revocation procedure/back-channel decision |
| RBAC / sites / audiences | `scope`, `allowed`, `visible`, transaction-local authorization, audience/report and discovery authority paths | No new cross-workspace HTTP disclosure was demonstrated. Actual-store/current-authority negatives remain skipped in this run; role/site coverage is not certified by memory tests |
| API / validation | Bounded request bodies, unknown-field/extra-JSON rejection, CSRF/origin checks, allowlisted collection names, OpenAPI route tests | Core controls present; frozen new-route drift corrected separately. General handler budgets remain HA-006 |
| PostgreSQL / migrations | 47 migration files, runtime grants, current-schema guards, transaction-local GUC, pool/admission policy and metrics | Old 13-table RLS/grant gap is addressed by migration044 and readiness checks. Do not report it as an open current vulnerability. Fresh/upgrade/live checks were not rerun here |
| Alerts / incidents / paging | State transitions, versions/idempotency, acknowledgement/engagement boundaries, SMTP/webhook allowlists, durable dispatch candidates | Current bounded paging selection supersedes the older whole-notification-loading finding. Real recipients, failure/fallback and integrated estate acceptance remain required |
| Services / SLO / changes | Current SLO, maintenance, root-cause and report additions and their tests | New features remain under concurrent integration; corrected setup/contract failures do not establish installed service-availability accuracy |
| Metrics | Ingestion/definition binding, store acknowledgement completion, response scope validation and query reauthorization | Strong backend evidence checks; active chart integration broken (HA-001). CPU/metric source truth and sustained delivery are not established by UI fixtures |
| Logs / search | Listener configuration, mTLS peer pins, durable receipts/originals, request concurrency and worker claims, VL adapter | Raw TLS has no indexer ACK/exactly-once/source-offset guarantee; documentation discloses it. Existing independent no-input Splunk diagnosis is historical evidence, not a new live inspection |
| Deterministic detections | Rules, anomaly configuration/baselines, bounded cycles, namespace/version controls and prior benchmark limits | Inspected product path uses deterministic rules/statistics, not ML/LLM services. No general detection-accuracy claim follows; representative labelled estate and false-positive budgets remain open |
| Flows / network security | Fixed IPFIX mapping, exact integer handling, governed source/asset context and explicit loss/coverage limitations | Bounded 5,000-record flow admission and inference are not fleet capacity. UDP loss/exporter identity/template lifecycle and representative devices need installed acceptance |
| SNMP / discovery / topology | Read-only transport, deadlines/current authority, new credential grants, receipts/history and graph assembly | Do not repeat the older installation-wide-profile finding as if new scoped grants did not exist. Vendor/model compatibility, stable identity, durable jobs/schedules and full engine plan remain unqualified |
| Sentinel | Native mTLS paths, durable original/projection distinction, lease/cancellation boundaries, systemd profile and recovery records | Current cancellation can leave a projection claim to lease expiry and preserve ambiguous duplicates. Real in-flight revocation/cancellation and coordinated native recovery remain separate gates |
| Aether fork | Imported provenance/baseline, additive state/supervisor/adapter/transport, independent Go1.27 toolchain | 70 additive tests pass. Fresh-checkout source incomplete (HA-002); no all-plugin/all-OS/fleet or complete signed/offline lifecycle claim |
| osquery / Zeek | Restricted table/run transport contracts, signing identity and hardened systemd units | Existing fixed commands/evidence paths were inspected; no new installed sensor or host qualification performed |
| Evidence / retention / recovery | Quarantine and current-authority review fences, exact originals, signed captures, retention/hold contracts, schema030 pilot versus current047 | Current-schema multi-store restore, off-host custody, accepted RPO/RTO, HA and independent sign-off remain open; no destructive drill performed |
| Active Svelte console | 43 route definitions; active runes components, scope keys, parsers, abort handling, native dialogs, local fonts and charts | Successful compiler/build checks coexist with HA-001/003/004/008 and 3 frozen fixture-browser failures. Archived React tests do not qualify active screens |
| Security hardening | Destination/redirect restrictions, fixed executable argument paths, request limits, token checks and high-signal secret scan | No real secret was established by the limited scan: 13 matches are agent test paths, one is a private-key header validation literal. No broad dependency or penetration-test clearance |
| Deployment / operations | Compose secret files, internal network, non-root/read-only API containers, capability drops and host service restrictions | Useful defaults exist; HA topology, independent watchdog failure domains, immutable media and actual resource envelopes remain unqualified |
| CI / supply chain | Verify/native-capture workflows, frontend lockfile, backend module cache integrity and separate agent module/Makefile | Parent backend checks do not automatically cover the separate agent module, all plugins, package lifecycle or current vulnerability intelligence. HA-007 applies |
| Capacity / resilience | Pool/callback/worker metrics, retained-size limits and existing workload/recovery evidence | No invented EPS, host count, p95/p99 or uptime grade. Production-like sustained/backlog/outage/freshness/failover/restore measurements still required |
| Documentation / backlog | Existing task/build/index/catalogue and dated audit records | Catalogue baseline: 64 implemented, 94 partial, 153 missing; all are unqualified by that catalogue contract. Counts are planning/source classifications, not an audited 20.6% readiness score |

### Candidate findings not promoted

- The legacy UI asset-check suspicion was cleared by the actual passing command.
- A 130-edge/260-node diagnostic retained its selected focal edge in the global
  graph despite the 200-node display limit. No “200 nodes always loses the
  neighbor” defect is claimed. The separate 500-edge cap's downstream inference
  completeness remains a source-review question requiring its own targeted case.
- Test/demo private keys were not classified as leaked production secrets merely
  because a scanner found a PEM marker. The release script's marker match is a
  validation constant.
- Sandbox cache/socket restrictions, source-copy path effects and Chrome socket
  pathname exhaustion were not classified as product vulnerabilities.

## 6. Release and qualification gates

| Gate | State / required evidence |
| --- | --- |
| Stable integrated revision | **OPEN**. Finish or explicitly scope concurrent changes; pin actual files before qualifying the complete current tree |
| Regression / browser acceptance | **PARTIAL**. Baseline Go/Python/browser failures are retained; selected corrections pass. Resolve/reconcile the three browser cases, run pinned Chromium on one consistent source revision and execute the required current full checks |
| Current-schema actual-store isolation / restore | **NOT_RUN by this audit**. Run non-owner PG/current047, real VM/VL/original/key restoration, quarantine/current access/hold checks and independent evidence; schema030 pilots are not sufficient |
| Identity / paging / device commissioning | **UNQUALIFIED at full scope**. Exact estate/versions/owners, real revocation/MFA/recipient behavior, supported devices and independent review |
| Sustained operation / failure domains | **UNQUALIFIED**. Measured backlog, freshness, fairness, disk/headroom, capacity, dependency cancellation, host loss and recovery objectives; no production stress experiment authorized here |
| Release media / supply chain | **OPEN**. Immutable input/digest records, current advisories/scans, SBOM/notices, signed offline artifact verification, staged upgrade and rollback |
| Historical evidence completeness | **PARTIAL**. Catalogue rendering warns about seven missing ignored artifacts in GOV/PAG/TEL/UI. Recover trusted originals or retain the explicit evidence gap; never synthesize historical pass evidence |

No current online CVE feed or security scanner was run. `go mod verify`,
`npm ls`, pinned version strings and a successful compiler are not dependency
security clearance. No deployment, HA, restore, accessibility or detection
accuracy claim is upgraded by this audit.

## 7. Prioritized next work and acceptance

1. **Freeze a reviewable integrated source boundary**, preserving user work and
   the retained failures. Reconcile the scoped concurrent corrections without
   importing their unrelated changes into an audit-authored application patch.
2. **Fix HA-001 first:** actual telemetry envelope through the active chart, with
   precise backend-shaped regression/browser evidence, unknown/zero separation
   and preserved current-authority checks.
3. **Restore Git completeness (HA-002):** narrowly track the thirteen exact
   baseline fixtures and prove the result in a clean source checkout.
4. **Complete bounded list/query behavior:** parent pagination and eligible-source
   selection (HA-003), then query identity/cancellation (HA-004), and error/unknown
   handling (HA-005/008). Exercise records beyond first-page limits and stale replies.
5. **Measure and bound hot transaction paths (HA-006)** while retaining transaction,
   UI-watermark, authorization and evidence invariants. Do not replace the storage
   architecture on speculation.
6. **Reconcile operating instructions and reproducible release inputs
   (HA-007/009)**, then run the specific outstanding current-source and installed
   gates above in their documented disposable environments.

These are proposed follow-up actions. This audit does not start their
implementation, promote catalogue statuses, execute a migration, commission a
device, change live collection or authorize a production release.

## 8. Continuity and deliverables

- Main deliverable: this report.
- Portable check results/source identities: [evidence JSON](evidence/repository-hard-audit-20261202.json).
- Scope and controls: [audit plan](../plans/REPOSITORY-HARD-AUDIT-2026-12-02.md).
- Session/backlog navigation remains in [task.md](../../task.md),
  [missing-feature tasks](../../MISSING_FEATURE_TASKS.md),
  [project status](../PROJECT-STATUS.md) and [build status](../BUILD_STATUS.md).
- Audit implementation: **IMPLEMENTED**. Product verification: **PARTIAL**.
  Document-only qualification: **NOT_APPLICABLE**; platform remains **UNQUALIFIED**.
  Blocker for creating the report: **NONE**. Next executable engineering action:
  the HA-001 canonical-envelope regression and localized adapter correction.
