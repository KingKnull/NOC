# Explicit file-comparison investigation — 15 November 2026

Implementation **IMPLEMENTED**, verification **PASSED** in the scopes below,
qualification **PILOT_VALIDATED** only for the bounded native/mTLS/PostgreSQL30
investigation workflow. Full ENG-002, Linux release, production and coordinated
endpoint/original/store/key recovery remain **IN_PROGRESS / UNQUALIFIED**.
No migration, new store, external dependency or production operation occurred.

## Result and boundaries

[ADR022](../decisions/SENTINEL_FIM_INCIDENTS.md) and
[plan](../plans/SENTINEL-FIM-INCIDENTS.md) integrate an explicit operator decision
from a complete nonempty FIM comparison into existing ordinary incidents. The
server validates current workspace/site/asset/source/certificate authority,
actual approved capture/policy/configuration actors, both protected originals and
independently reviewed baseline. Incident, bounded source reference, audit/change
and two actor-scoped mutation references use the existing workspace transaction.

The React FIM panel supplies summary/priority/reason and the exact selected
snapshot version/basis. A lost reply freezes the exact key/body for retry. Retry
returns the current authorized incident even after the baseline advances; an
identical fresh-browser-key request also reconciles without duplication. Source
references appear in ordinary incident detail and navigation uses the existing
workspace/view/record URL contract. Incident records copy no file paths, per-file
entries or contents. There is no automatic alert/page, baseline advance, actor
attribution or evidence-acquisition claim. See the
[operating contract](../sentinel/FILE-INTEGRITY-INCIDENTS.md).

The prior software-summary bug also closes within its source/query scope:
memory parses timestamps; SQL orders whole seconds plus zero-padded fractions,
preserving nanoseconds rather than rounding through PostgreSQL microsecond
conversion. Latest16 bounds, agent/workspace filters and originals remain intact.
Its standalone exact-order evidence is a real PostgreSQL query over explicitly
synthetic temporary rows, not installed software-inventory qualification.

## Executed verification

| Check | Result and retained evidence |
| --- | --- |
| Actual separate native daemon/private file changes/mTLS/non-owner PostgreSQL30 | [Installed005](../../artifacts/verification/sentinel-fim-incident-installed-005.json): runner/native build/Go exit0, one required test, zero skips, unchanged800-file snapshot. |
| Scoped platform races | [Platform005](../../artifacts/verification/sentinel-fim-incident-platform-005.json): exit0,98 passing test/subtest events, ten external skips explicitly excluded; unchanged800-file snapshot. |
| Hydrated React incident controls and source | [Browser003](../../artifacts/verification/sentinel-fim-incident-browser-003/browser.json): eight passing checks, zero page errors; explicitly intercepted offline fixtures. |
| Frontend regressions | [Log](../../artifacts/verification/sentinel-fim-incident-frontend-001.log):191 tests passed, zero skips/failures, exit0. |
| Frontend typing/build | [Build log](../../artifacts/verification/sentinel-fim-incident-build-001.log): TypeScript and Vite exit0. Existing large-bundle warning remains. |
| API and regeneration regressions | [API](../../artifacts/verification/sentinel-fim-incident-api-002.log)23 and [generation](../../artifacts/verification/sentinel-fim-incident-api-generation-001.log)3 tests pass, zero skips, exit0. |
| Complete frozen backend static analysis/build | [Vet](../../artifacts/verification/sentinel-fim-incident-vet-002.log) and [build](../../artifacts/verification/sentinel-fim-incident-backend-build-001.log) exit0 against installed005 source. |

Installed005 exercises actual disposable content/mode/missing/replacement changes,
protected canonical originals, receipt failure/orphan/SIGKILL/restart, independent
baseline and FIM category/RLS fences. A deferred SQL mutation trigger deliberately
fails incident COMMIT after domain/cache writes: no incident, incident audit or
mutation references persist. The subsequent identical request creates one normal
owned incident, whose ordinary detail retains the exact reference. Both original
key and fresh-key retries after baseline advancement return that same incident;
the SQL incident count remains one. Actual baseline-reviewer site/role withdrawal,
configuration-approver role withdrawal, collector disable and revocation deny
the committed incident retry. Test-owned files/databases/roles and the native
child are cleaned up; the [read-only cleanup check](../../artifacts/verification/sentinel-fim-incident-cleanup-001.json)
finds zero outstanding `noc_loop_` databases/runtime roles.

Component cases additionally cover invalid multi-value priorities, source
detachment, both original-summary mismatches, substituted eligible configuration
actors, asset/incident site changes, current engineer withdrawal, stale first
comparison basis, partial/parent drift, CSRF and exact-key/body conflict. Denied
retries preserve incident/audit/change/mutation state. The SQL nanosecond regression
includes second rollover and deliberately opposing IDs. Browser fixtures cover
keyboard submission, duplicate clicks, exact ambiguous retry, invalid references,
backend denial, late authority/selection replies and320/420/1100px layouts.

The ten platform exclusions are: durable-log PostgreSQL receipt, two ordinary
expiry/recovery cases, this installed FIM case, installed native discovery/metric
projection, enrolled VictoriaLogs, renewal VM/VL, storage pressure, approved
lost-issuance recovery, and installed typed software. Their exact test names are
in the platform result and aggregate. FIM passes independently in installed005;
the other exclusions gain no new qualification. No full-backend-race or complete
application acceptance pass is claimed. The earlier broad race timeout remains
FAILED/incomplete in its original ledger.

## Sources and retained failures

[Aggregate](../../artifacts/verification/sentinel-fim-incident-final-030-001.json)
pins58 artifacts, final installed/platform800-file manifests and134 frontend,
test, API, runner and contract source identities. The base revision is
`f832b43dd8852a23be13c3d32d7fe3883ead5b8f`; the manifests identify the uncommitted
source actually tested. Complete
[installed](../../artifacts/verification/sentinel-fim-incident-installed-005-source.tar.gz),
[platform](../../artifacts/verification/sentinel-fim-incident-platform-005-source.tar.gz)
and [frontend/contract](../../artifacts/verification/sentinel-fim-incident-ui-source-001.tar.gz)
archives are retained. Later shared-tree changes inherit no qualification.

Initial scratch absence, frontend typing and reply-field-order test failures remain
in their logs; scratch/typing/semantic comparison corrections were verified.
[Installed002](../../artifacts/verification/sentinel-fim-incident-installed-002.json)
and [platform002](../../artifacts/verification/sentinel-fim-incident-platform-002.json)
fail because this continuation used nonexistent `lab_admin`. Inspection identified
the existing `noc_build_admin` lab role and existing private password file; no
credential/security setting was changed. Installed003/004 and platform003/004 pass
their earlier source scopes;005 qualifies the final actor/provenance checks.
Browser001/002 retain failures from a filled-textarea label selector and waiting
for an intentionally empty unauthorized wrapper to be visible. Browser003 corrects
only those harness selectors and passes without relaxing product assertions.

Remaining work includes reviewed deterministic rules/correlation/security facts,
forensic acquisition, durable capacity/loss accounting, extended typed/log replay
fairness, fleet/resources, signed packages/updates and coordinated actual recovery.
Generic incident creation separately retains a multi-value priority-validation gap;
it is recorded for a bounded follow-up. This FIM endpoint accepts exactly one
documented priority. Preserve independently active capacity/operator/log work.

Final [handoff check](../../artifacts/verification/sentinel-fim-incident-doc-check-003.json)
passes31 local links,58 artifact hashes, both800-file backend archives,134 archived
UI/contract identities, owned-source equality, FIM API regeneration and affected
whitespace. Initial handoff001/002 failures are retained: their whole-current-source
and whole-API assertions encountered concurrent work. The final check itemizes eight
subsequently changed shared files, including incident-report and capacity console
integration, and a report-route/three-schema regeneration difference. FIM paths and
schemas still match the archive, published contract and generator. It does not
qualify those newer shared files or resolve the independently active report contract.
