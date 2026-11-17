# Operational stream frontend refresh and recovery

17 November 2026 · SEC-001 / SEC-005, AC-04 / AC-14 frontend boundary.
Owner: frontend engineering sub-agent, integrated by the principal engineer.

Continuous change events previously reset the console's 180 ms debounce timer,
so a sustained stream could indefinitely postpone its snapshot refresh. An
initial snapshot failure or permanently closed EventSource also left live
updates disconnected after the operator's Refresh successfully read a snapshot.
These are source-inspected defects, not independently executed baseline results.

```text
Implementation: IMPLEMENTED — bounded operational refresh/reconnect and read teardown
Verification: PASSED — captured frontend 237 tests/type/build and 15 browser fixtures
Qualification: UNQUALIFIED — installed identity, actual SSE/SQL/proxy and operational load remain independent
Blocker: NONE for this bounded correction; changing external frontend source has separate identities
Next action: integrate final source, then qualify actual identity/SSE/SQL/proxy and operator outage recovery
```

## Implementation and contract

[OperationalRefresh](../../frontend/src/operationalRefresh.ts) starts a refresh
180 ms after the first notification. Further notifications do not postpone it.
It permits one active event-driven snapshot read and retains one trailing read
when changes arrive during that operation. An explicit refresh can join the
current operation. Cancellation drops queued/trailing work; an explicit request
in a new generation requires a new read. Current errors use an explicit error
callback rather than disappearing inside an unhandled promise.

[App](../../frontend/src/App.tsx) uses this queue for operational change/error
notifications and header refresh. It reopens an absent or permanently CLOSED
EventSource after a fresh successful snapshot. Native CONNECTING instances are
preserved, including their existing Last-Event-ID retry behavior. Resync and
online recovery use a fresh snapshot cursor. Offline, workspace/authority
teardown and logout cancel queued work, close the stream, abort its snapshot and
parallel `/me` GETs, and invalidate obsolete read/stream generations. Old
callbacks cannot refresh a new workspace, resume an old cursor or populate a
new session. Existing investigation-focus and reviewed-inventory behavior is
preserved.

[API request](../../frontend/src/api.ts) already supported AbortSignal and needed
no change. Operational event bodies remain refresh hints: the console does not
parse them into operational records, totals or credentials. Every display read
still goes through its scoped API. Browser EventSource owns wire framing and
Last-Event-ID; no new cursor or API schema is introduced.

The [backend hardening](OPERATIONAL-STREAM-HARDENING.md) independently verifies
current originating-session/member checks, per-frame site filtering and bounded
query/write/flush behavior. This frontend increment inspected that final
[endpoint](../../backend/internal/platform/server.go),
[wrapper](../../backend/internal/platform/metrics.go) and
[tests](../../backend/internal/platform/operational_stream_test.go); it did not
execute or expand their backend qualification.

## Verification and source identities

Node `v24.16.0` / npm `11.13.0` were selected with
`PATH=/home/maverick/.nvm/versions/node/v24.16.0/bin:$PATH` and
`TMPDIR=/var/tmp`. Browser runs used
`NOC_CHROME_BIN=/usr/bin/google-chrome`, Chrome `157.0.8103.78`, and the installed
Playwright FFmpeg v1013 prerequisite. The
[configuration](../../frontend/playwright.operational-stream.config.ts) uses a
dedicated loopback Vite listener on port 9269 and refuses service reuse.

| Executed check | Actual outcome | Evidence |
| --- | --- | --- |
| Repository frontend tests/check/build | 237 tests passed, zero failures/skips; TypeScript and build exit 0 | [tests002](../../artifacts/verification/operational-stream-ui-20261117/frontend-tests002.log), [check002](../../artifacts/verification/operational-stream-ui-20261117/frontend-check002.log), [build001](../../artifacts/verification/operational-stream-ui-20261117/frontend-build001.log) |
| Repository browser003 | 15 passed, zero failures/skips/flaky, 9.397 s, exit 0 | [browser003](../../artifacts/verification/operational-stream-ui-20261117/browser003.json) |
| Captured frontend `npm run test` | 237 passed, zero failures/skips, exit 0 | [frozen-tests001](../../artifacts/verification/operational-stream-ui-20261117/frozen-tests001.log) |
| Captured frontend `npm run check` / `npm run build` | Both exit 0; established Vite bundle-size warning remains | [frozen-check001](../../artifacts/verification/operational-stream-ui-20261117/frozen-check001.log), [frozen-build001](../../artifacts/verification/operational-stream-ui-20261117/frozen-build001.log) |
| Captured browser run | 15 passed, zero failures/skips/flaky, 10.713 s, exit 0 | [frozen-browser001](../../artifacts/verification/operational-stream-ui-20261117/frozen-browser001.json) |

The [five deterministic tests](../../frontend/tests/operational-refresh.test.mjs)
cover a sustained burst without starvation, a held read with one trailing
refresh and no concurrent requests, explicit refresh/current-generation
behavior, queued/trailing cancellation, and surfaced failure with later retry.
[Six browser cases](../../frontend/e2e/operational-stream.spec.ts) cover continuous
changes with one active read, initial outage recovery, CLOSED versus CONNECTING
streams, resync with actual fetch cancellation/fresh cursor, workspace teardown
and logout during a held read. The final suite also reruns the
[nine inventory regressions](../../frontend/e2e/inventory-import.spec.ts), since
they use the changed header/session refresh flow.

Browser001 passed five cases and failed the workspace test because the new
fixture used an exact label match for the existing picker whose accessible
label includes option text. The selector now follows the established console
test convention; no product/test assertion was weakened.
[That failure](../../artifacts/verification/operational-stream-ui-20261117/browser001.json)
is retained. Browser002 separately passed six cases before the inventory
integration coverage was added.

The [165-input capture](../../artifacts/verification/operational-stream-ui-20261117/source001.json)
and [archive](../../artifacts/verification/operational-stream-ui-20261117/source001.zip)
pin the frontend/test/manifests and inspected backend/API inputs. External
MetricExplorer/styles/log-intelligence CSS changes and App's management-address
markup changed after capture; those edits were preserved. The current App load,
stream lifecycle and header refresh regions still match the verified frozen
source. A separate frontend under
`artifacts/verification/operational-stream-ui-20261117/frozen001/frontend`
was restored from the captured archive, with copied public assets and the
existing installed node_modules. Its
[201-input manifest](../../artifacts/verification/operational-stream-ui-20261117/frozen001-sources.json)
binds the executed frozen tests/build/browser scope. No operational service or
external source was stopped or overwritten.

Earlier [inventory evidence](INVENTORY-IMPORT-RESPONSE-SAFETY.md) and the external
typography/focus evidence retain their own frozen identities. This later App
increment does not silently extend those earlier runs to all current source.
The [verifier](../../artifacts/verification/operational-stream-ui-20261117/verify-evidence.py)
checks captured/frozen bytes, exact current App scope regions and helper/test
agreement, result/log/artifact
consistency and report links. [Summary](../../artifacts/verification/operational-stream-ui-20261117/summary.json)
lists current external source deltas separately. Frozen whole-frontend checks
do not certify later external management-address/MetricExplorer/CSS edits; the principal engineer's
current integration checks own that scope.

## Limits

All browser API, identity and EventSource responses are explicit fixtures.
Actual authenticated SSE, Last-Event-ID delivery through a real proxy, HTTP/2,
PostgreSQL/RLS, HA, outage duration, capacity and independent operator acceptance
remain unqualified. Stream notifications do not provide exactly-once snapshots
or immutable pagination. The 180 ms queue window is implementation behavior,
not a measured operational latency guarantee. Existing mutation-triggered
snapshot reads remain separate from this event-driven queue.

No migration, backend/API semantics, product dependency, production deployment
or operational infrastructure change was made for this frontend correction.
