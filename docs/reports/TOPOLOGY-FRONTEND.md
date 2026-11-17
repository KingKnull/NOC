# Reported-neighbor topology console

17 November 2026. Principal owner AETHER-PRINCIPAL-001; explicitly delegated
frontend implementation under [ADR-036](../decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md)
and [the accepted plan](../plans/TOPOLOGY-NEIGHBORS.md). This report covers the
React console boundary of NET-TOPOLOGY-001. Backend/database and installed
evidence retain their independent scopes.

Implementation: **IMPLEMENTED** — the frontend vertical slice described below.
Verification: **PASSED** — 251 frontend unit/markup/schema/route tests, 15
Chromium fixture cases, the two original Topology audit/typography cases,
TypeScript/build and scoped desktop/mobile axe checks. Actual database011 normal/race HTTPS/browser verification of the
corrected geometry also passes below; broader release qualification remains independent.
Qualification: **UNQUALIFIED** — native collectors, device estates and complete
automatic topology have not been qualified by these tests.
Blocker: **NONE** for this frontend slice. Database011's independent schema/API/
race/encrypted-restore verification and cleanup pass; the principal owns broader
release reconciliation.
Next action: the principal integrates the corrected-source frontend/database
evidence with its broader regressions and roadmap record.

## Operational behavior

Infrastructure → Topology is a real application destination. It reads admitted
LLDP/CDP reported-neighbor evidence through the governed workspace APIs. Native
SVG, relationship list and retained evidence detail share selection; graph
buttons and the list support keyboard use. Asset-open actions use authorized
canonical asset IDs returned by the current detail API. Unknown and hidden remote
endpoints cannot acquire a canonical asset-open action from a malformed response.

Site, relationship and freshness controls issue actual API queries. Fixed
generation/as_of/expiry/source revision/full count bind next pages and detail.
The client rejects changed page identities and retires expired or denied current
evidence. Refresh begins a new authorized snapshot; it never fabricates nodes,
measurements, cables, availability or health. Observation completeness, typed
port/chassis identities and optional TTL/age remain independent, including absent
values. Opaque signed snapshot identities are available in an expandable control.

Generic snapshots deliberately omit governed observer identities. Operational
snapshot changes revalidate the current retained page through the existing
read-only graph endpoint with its signed cursor. Unrelated changes preserve the
page, generation and as_of; current source/authority/revision denial retires the
graph. An initially unpublished empty graph can read its first admitted source
publication after a change. Failed service reads disclose uncertainty. Scope,
request-generation and abort fences prevent obsolete query/detail/original
responses and previous sessions from restoring data or publishing success.

Source controls propose exact immutable observer profiles, require independent
current approval, retain reviewed mutation bodies/versions/idempotency identities
for uncertain retries, and perform versioned revocation with a recorded reason.
Only engineer/lead/admin proposal and lead/admin approval roles see those
controls; backend authority remains mandatory. MAC input must use the approved
canonical lowercase format. The observer must belong to the selected source and
site. Proposals are not shown as approved admission. Historical approval alone is
not presented as current source/credential usability.

Profile pages replace earlier results and reauthorize each actual 50-row read.
Profiles show retained requester/approval/revocation history. Source-specific
batch reads and selected/corroborating originals validate receipt, original
identity, profile and accepted-item bindings before presentation. Read failures
after a confirmed mutation stay distinct from the recorded operation. Same-turn
duplicate submissions are fenced synchronously.

## Implementation and design

- [TopologyPanel.tsx](../../frontend/src/TopologyPanel.tsx): graph, list, current
  generation paging, revalidation, detail, original and real asset navigation.
- [TopologySources.tsx](../../frontend/src/TopologySources.tsx): proposal,
  independent approval/revocation/history, source records, profile paging and
  retained batch inspection.
- [topology.ts](../../frontend/src/topology.ts): bounded response/binding
  validation, exact typed identities, real query parameters and deterministic
  visual placement of API entity IDs.
- [topology.css](../../frontend/src/topology.css): existing theme/semantic
  typography, responsive graph/list/detail and accessible focus/state indicators.
- Minimal [App](../../frontend/src/App.tsx),
  [navigation](../../frontend/src/navigation.ts),
  [location](../../frontend/src/consoleLocation.ts) and
  [stylesheet entry](../../frontend/src/main.tsx) integration.

The ui-design skill was applied with a compact, calm technical direction for NOC
operators. The distinguishing interaction is synchronized graph/list selection
with exact retained provenance. Existing React19/TypeScript/Vite, Inter/Arabic/
JetBrains typography, theme tokens and asset workflows are preserved. No targeted
external inspiration, graph package or new framework was needed.

## Executed verification and evidence

Evidence directory:
[topology-ui-20261117](../../artifacts/verification/topology-ui-20261117/).
The final frozen003 copy captures **235 frontend source/test/public/manifest/
configuration files**. Its dependency boundary uses the captured package lock
and the installed dependency tree. The database011 capture independently freezes
the actual production build/browser script and dependency files for its own
integrated run. Earlier captures remain immutable and are not relabelled current.

| Check | Result and scope |
| --- | --- |
| `npm --prefix frontend run test` | 251 passes, zero failures/skips; frozen003 retained log |
| `npm --prefix frontend run build` | TypeScript and Vite pass; frozen003 retained log; existing >500kB chunk advisory remains |
| `npm --prefix frontend run e2e -- --config=playwright.topology.config.ts` | 15 Chromium fixture passes; isolated ports 9270/current and 9272/frozen003 |
| Scoped axe + responsive browser | Desktop/mobile topology and governance surfaces pass; real focus/selection/filter/paging/errors exercised |
| `node --check frontend/scripts/topology-live.mjs` | Syntax passes; actual API browser run separately declared below |
| Original audit/typography Topology tests | 2 passes against production preview 9273, including both themes and desktop/mobile error/empty states |
| Database008 actual normal/race HTTPS/browser | Historical PASSED — 20 actual API reads in each; matches earlier geometry, not the corrected source |
| Database011 actual corrected normal/race HTTPS/browser | PASSED — each 7 phases; normal 24/race 22 actual API reads, three links/two approved profiles/two batches; zero page/API/blocked failures and zero desktop/mobile axe violations |

Node 24.16.0/npm 11.13.0, Chrome 157.0.8103.78 and Playwright use the repository's
installed versions. Unit helpers use `TMPDIR=/var/tmp`. The browser runner owns
its isolated Vite listeners and does not reuse or stop operational services.

The 15 fixture cases cover graph/list keyboard selection, typed unknown data,
opaque stubs, authorized asset navigation, actual query parameters, retained page
drift, denied detail, obsolete responses, versioned profile approval/revocation,
uncertain retry identity and duplicate submission, read failure after commit,
own-proposal separation, read-only roles, 50-row profile paging, session changes,
expiry, responsive/axe, unrelated operational updates and first source admission
into an unpublished empty graph. New cases verify 12 parallel/12 self-report
SVG label rectangles with zero overlaps/clipping, keyboard selection, and error
contrast/severity in both themes. These are browser fixtures, not source/device
or persistence qualification.

Initial browser failures are retained: attempt001 exposed an SVG visible-label/
accessible-name mismatch and ambiguous wrapped-select labels; those controls were
corrected. Attempt003 exposed a test locator matching a newly added loading
status as well as the recorded operation; it now identifies the actual operation
status without removing loading feedback. Later source review replaced the
fixture-only generic profile observation with real signed-page revalidation;
earlier frozen001 (249 units/12 browsers) evidence remains specific to that earlier source.

The read-only [actual browser script](../../frontend/scripts/topology-live.mjs)
requires a disposable loopback Go httptest HTTPS server, an existing session and
an admitted observer. It validates actual graph/profile/batch/detail JSON, reads
provenance, changes real filters, refreshes, inspects governance/history/originals,
runs desktop/mobile axe and opens an actual asset. It blocks other origins and
all mutations, and never logs session/CSRF/credential material. Trusting the
explicit loopback httptest certificate in that disposable browser context does
not alter product TLS or transport validation.

Historical database008 normal/race browser result: **PASSED** in
[the retained report](../../artifacts/verification/topology-neighbor-schema-20261117/installed008/http-normal-artifacts/browser-report.json),
with actual desktop/mobile screenshots alongside it. Seven real phases cover
existing-session authentication, parsed API bindings, keyboard graph/list/
provenance, actual filters/refresh, governed source/original reading, desktop/
mobile accessibility and asset navigation. **99** captured frontend source/
public/script/manifest inputs and **44** production build files independently
matched the then-current/frozen002 source and database008 capture;
[source agreement](../../artifacts/verification/topology-ui-20261117/actual008-normal-source-agreement.json).
These actual reads do not consume topology history quota, as separately tested
by the backend. Database009 exposed the permitted reciprocal-witness/site-filter defect; the
backend now reconciles current authorized witnesses before selecting observer-
site results. Final database011 normal/race/API/schema/encrypted-restore/vet/cleanup and its
independent combined verifier pass. Principal recovery/full-route regressions
remain separate release evidence. Database010 failed before API/browser because
the capture omitted its actual monitoring lab YAML prerequisite; that runner
defect was corrected and the failed capture is preserved. Earlier008/009 geometry evidence
does not qualify corrected source. No passing result is inferred from
syntax, fixtures, unrelated schema030 archives or a build alone.

Current corrected database011 normal/race browser result: **PASSED** in
[the normal report](../../artifacts/verification/topology-neighbor-schema-20261117/installed011/http-normal-artifacts/browser-report.json).
The [race report](../../artifacts/verification/topology-neighbor-schema-20261117/installed011/http-race-artifacts/browser-report.json)
independently passes the same 7 phases. Normal performed 24 actual API reads and
race 22, each with three graph links, two approved profiles and two admitted
batches. Desktop/mobile axe found zero violations;
there were no page errors, blocked requests or failed API reads. The same 99
frontend source/public/script/manifest inputs and 44 production build files match
frozen003/current source and this new capture, independently checked in
[source agreement](../../artifacts/verification/topology-ui-20261117/actual011-normal-source-agreement.json).
The frontend owner visually inspected the retained actual desktop/mobile images:
reciprocal labels occupy separate lanes, original provenance is usable, and the
mobile graph has a bounded scroll region and equivalent keyboard list. The independent database aggregate additionally passes 54 schema
race events,
8 encrypted logical-restore events, zero Go skips, vet and owned cleanup with
1407 captured inputs/35 artifacts and zero current-source deltas.
[Database aggregate](../../artifacts/verification/topology-neighbor-schema-20261117/summary.json).
Broader-route and production qualification remain independently scoped.

## Geometry, contrast and live-filter corrections

The principal's actual008 screenshot review found overlapping paired reciprocal
labels and recycled lanes for larger groups. The corrected helper groups actual
reported links by their unordered endpoint IDs, sorts their retained link IDs,
allocates unique lanes from the actual SVG label dimensions, retains distinct
self loops, and bounds the canvas using curve extrema and label rectangles.
Two new unit cases verify 50 parallel reports across horizontal/vertical/diagonal
layouts and 50 self reports with stable reordering, no repeated geometry or
same-group label overlaps/clipping. The browser verifies real rendered rectangles
and keyboard selection for 12 parallel and 12 self reports. API/state behavior
was preserved by this geometry correction.

The principal's full browser001 retained 180 passes/one light-theme Topology
contrast failure. Local paragraph color overrode the inherited error foreground
on a dark fixed background. Topology errors now use theme text/surface tokens
with a critical severity border and alert role. Dark/light scoped axe and the
original Topology typography/audit tests pass. The broad failed result remains
in the principal's integration artifacts; a fresh full rerun is independent.

The actual live script now chooses an existing graph link whose local node is
the supplied observer and waits for each real filter response before selecting
the next filter. It still asserts that permitted reciprocal witnesses survive
observer-site filtering, rather than accepting an incorrect empty result. A
failure retains a bounded redacted assertion and screenshot. This keeps backend
relationship defects distinguishable from random link ordering or cancelled
client reads. Database011 captures these exact script/source/build changes.

## Limits and continuity

This slice does not implement native LLDP/CDP acquisition, ARP/MAC/FDB discovery,
physical cables/circuits, certified interface identities, estate health, full
NET-008 automatic topology, or complete NET-003/NET-005 qualification. No AI,
new store, broker, dependency or production migration/deployment is introduced
by this frontend work. Migration031 and its rollback/recovery responsibilities
belong to the associated backend/database records.

Existing command, service, collection, response, infrastructure and saved
dashboard routes predate this slice. **Comprehensive qualification of all
dashboards is outside this report.** Existing local tests/build passing cannot
certify every dashboard, external integration, screen reader, production estate,
human operator workflow or enterprise capacity gate.

The principal owns global task/status/tracker/handoff updates. Resume the exact
actual API/browser and cross-subsystem reconciliation from those records; do not
restart implementation or overwrite concurrent frontend changes.
