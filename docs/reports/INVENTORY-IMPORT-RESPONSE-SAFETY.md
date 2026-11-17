# Reviewed fleet import response and session safety

17 November 2026 · NET-022 / NET-002 · bounded frontend correction.

The discovery batch console now verifies every returned candidate/asset binding
before reporting success or discarding its retry identity. Previously, any
HTTP 200 was treated as a completed import, including an incomplete body, and
a second submit event could pass before React rendered its pending state.
The snapshot refresh also resolves without a value when it fails; that failure
was previously overlooked by this component.

Owner: frontend engineering sub-agent, integrated by the principal engineer.

```text
Implementation: IMPLEMENTED — existing atomic-import console boundary
Verification: PASSED — 232 frontend tests, TypeScript/build, nine hydrated fixture browser cases
Qualification: UNQUALIFIED — no actual inventory producer, SQL or installed operator qualification in this increment
Blocker: NONE for the bounded frontend work
Next action: qualify NET-022's actual pgx/source/operator import/retry/authority and estate-size path
```

## Contract and implementation

The inspected [backend endpoint](../../backend/internal/platform/inventory_bulk.go),
[transaction helper](../../backend/internal/platform/store.go),
[endpoint regressions](../../backend/internal/platform/inventory_bulk_test.go) and
[OpenAPI](../../api/openapi.json) specify an atomic import. Successful original
and cached replies contain the complete selected cohort, imported count,
candidate version incremented once, asset ID, site and completion clock.
Current source/candidate/asset permissions are checked before replay; the
endpoint has no partial-success response contract. Its Go tests were inspected,
not executed by this frontend increment.

[The parser](../../frontend/src/inventoryImportResult.ts) matches count, exact
unique candidate cohort, committed versions, unique valid asset IDs, reviewed
sites and a valid UTC clock with optional nanoseconds. It copies only returned
binding metadata. Extra record fields cannot become UI state. Reordering a
complete reply and original cached versions remain valid.

[The panel](../../frontend/src/InventoryBatchPanel.tsx) copies reviewed fields
and source-site context into an immutable attempt. Site metadata stays outside
the request body. UTF-8 bounds and positive safe versions follow the endpoint's
limits. A synchronous ref prevents two submits before the pending render.
Failed or malformed responses retain the same body, versions and idempotency
key. Only verified bindings clear them. Confirmed import and failed refresh are
reported separately, including both a callback that throws and App's empty
refresh result. Releasing an uncertain review warns that it may have committed.

[App wiring](../../frontend/src/App.tsx) now uses the existing identity/workspace/
role/site authority key and the refreshed principal's CSRF. Obsolete/unmounted
responses cannot populate a new review or invoke an old refresh. CSRF-only
changes suppress the old response but release the pending UI when that request
finishes; its retained review can be retried explicitly under the current
session. Tokens are kept out of rendered keys and messages.

No backend, migration, schema, API semantics or runtime dependency changes were
made. The established React application and existing dirty work were preserved.

## Executed verification

Commands run from the repository root with
`PATH=/home/maverick/.nvm/versions/node/v24.16.0/bin:$PATH`.
Node is `v24.16.0`, npm `11.13.0`. Node tests/browser helper compilation use
`TMPDIR=/var/tmp`; the browser uses
`NOC_CHROME_BIN=/usr/bin/google-chrome` (`157.0.8103.78`).

| Command | Current result | Evidence |
| --- | --- | --- |
| `npm --prefix frontend run test` | Exit 0; 232 passed, zero failed/skipped, including seven new tests | [tests002](../../artifacts/verification/inventory-import-20261117/frontend-tests002.log) |
| `npm --prefix frontend run check` | Exit 0 | [check002](../../artifacts/verification/inventory-import-20261117/frontend-check002.log) |
| `npm --prefix frontend run build` | Exit 0; established Vite bundle-size warning remains | [build002](../../artifacts/verification/inventory-import-20261117/frontend-build002.log) |
| `npm --prefix frontend run e2e -- --config=playwright.inventory.config.ts --reporter=json --output=<absolute-evidence-path>/playwright002` | Exit 0; nine passed, zero failed/skipped/flaky, 6.089 seconds | [browser002](../../artifacts/verification/inventory-import-20261117/browser002.json) |

[Unit/component tests](../../frontend/tests/inventory-import.test.mjs) cover
copied request fields, the 50-device boundary, UTF-8 limits, malformed and
foreign responses, exact original replay, metadata filtering and escaped source
text. [Browser tests](../../frontend/e2e/inventory-import.spec.ts) exercise full
App requests, two same-turn submit events, retained retry after HTTP failure and
incomplete success, real refresh requests, false/throwing refresh callbacks,
explicit uncertain release, old-site authority replacement, current principal
CSRF and an in-flight CSRF change. Axe reports zero violations for the selected
batch form. This is scoped automated accessibility evidence, not screen-reader
or full-console qualification.

[The isolated configuration](../../frontend/playwright.inventory.config.ts)
starts its own Vite listener on loopback port 9268 and refuses server reuse.
All API/identity responses and stream behavior are explicit browser fixtures.
Existing operator/frontend/backend services were not stopped or reused.

The initial browser001 exited 1: all eight original cases failed before page
creation because pinned Playwright FFmpeg v1013 was absent. The prerequisite
was installed with the existing Playwright CLI, exit 0; no video or security
checks were disabled. [Failure](../../artifacts/verification/inventory-import-20261117/browser001.json)
and [prerequisite log](../../artifacts/verification/inventory-import-20261117/playwright-prerequisites001.log)
are retained. Initial test/check/build001 results precede the CSRF busy-state
correction; current test/check/build002 results supersede them for that source.

The [source manifest](../../artifacts/verification/inventory-import-20261117/source002.json)
and [archive](../../artifacts/verification/inventory-import-20261117/source002.zip)
retain 162 frontend/test/manifest and inspected backend/API inputs. Browser002
finished before this capture; the command history contains no intervening source
edit. The current test/check/build002 run uses the captured source, and the
[verifier](../../artifacts/verification/inventory-import-20261117/verify-evidence.py)
checks all retained source/archive identities, current-source agreement and
result/log/artifact consistency. [Summary](../../artifacts/verification/inventory-import-20261117/summary.json)
records its actual outcome.

## Limits and remaining qualification

The browser API, identity, source and completion records are fixtures. This
increment does not qualify actual PostgreSQL/RLS transactions, a real source
snapshot, independent operator acceptance or enterprise capacity. Source-site
response checks supplement server authorization; they are not a security
boundary. Existing backend behavior is unchanged.

Attempts remain memory scoped. Reload, account/workspace/page/filter changes
discard the local review as before; a navigation or release does not cancel an
already submitted operation. Persistent draft/reload recovery is not added or
claimed. NET-022 / NET-002 and the full platform remain unqualified until their
remaining installed and operational acceptance evidence exists.
