# Retained topology navigation and graph viewport

17 November 2026. Owner: AETHER-PRINCIPAL-001 with explicitly delegated
frontend implementation for the bounded NET-004 topology navigation increment.

Implementation: IMPLEMENTED for the scope below.
Verification: PASSED — scoped frozen unit/type/build/browser checks and actual
restricted PostgreSQL/HTTPS/browser normal/race checks, with paging scope
distinguished below.
Qualification: UNQUALIFIED for supported estates, screen readers and production.
Blocker: NONE for this increment. Real multi-page estate qualification remains
open; the actual disposable API fixture contains three relationships.

## Operator behavior and authority

Previous and Next issue fresh authorized graph requests within the retained
generation. The client retains only previously issued signed cursors, never
cached response pages. Returning to the first page uses the server's
`generation_id`, its signed offset-zero cursor; omitting the cursor would create
a new generation. The parser binds generation identity, revision, as-of clock,
expiry and scoped total across both directions. Synchronous activation fencing
prevents duplicate requests; cursor cycles and bounded-history overflow retire
the displayed evidence explicitly.

Filters, refresh, workspace/session authority changes and expiry clear page
history and selected provenance. Permission denial, generation drift and expiry
leave recovery to explicit Refresh instead of silently starting a new snapshot.
Paging is disabled while current source authority is rechecked or the retained
snapshot cannot be reauthorized. Abort, scope and request-generation fences
reject obsolete back-page responses. Retirement invalidates the retained
graph-scope fence, preventing a late authority recheck from republishing expired
or retired evidence within the same request scope.

Fit, Zoom out/in and Reset perform actual viewport operations. Zoom is bounded
to 2–400%, uses unchanged graph geometry/viewBox and preserves the viewport
center when dimensions change. Fit considers both current container dimensions;
Reset restores 100% and scroll origin. Scope changes reset graph navigation.
The relationship list retains its font sizing and selection behavior regardless
of graph zoom; a Focus relationships control focuses its actual selected row.

The canvas supports arrow scrolling, +/− zoom, F fit and 0 reset without
intercepting browser Ctrl/Meta shortcuts. SVG reports expose one roving tab stop;
arrows, Home and End focus reports and bring their labels into the viewport.
Enter/Space selects retained provenance. List selection preserves keyboard focus.
Existing typed identities, source/corroborating ordinals, exact originals,
incomplete/unknown lifetime and nonphysical/source-assertion semantics remain.

## Design and implementation scope

The ui-design skill supplied a restrained operational direction: a compact
control strip attached to the existing graph, established token colors and
typography, responsive wrapping and 44px viewport controls. Coordinated graph
navigation and readable relationship selection are the signature interaction.
React19/TypeScript/Vite remains the framework; no targeted external inspiration
was needed. Desktop/mobile fixture and actual API screenshots were inspected.

Changed product files: `frontend/src/TopologyPanel.tsx`, `topology.ts` and
`topology.css`. Scoped tests are `frontend/tests/topology.test.mjs` and
`frontend/e2e/topology.spec.ts`. No API/schema/migration/dependency, global App,
shared styles, shared runner or production operation changed. Fresh evidence
runners and the read-only actual browser-script copy are artifact-owned.

## Executed evidence

Evidence base:
[topology-navigation-20261117](../../artifacts/verification/topology-navigation-20261117/).

| Check | Executed result and limits |
| --- | --- |
| Scoped parser/native component tests | PASSED: 21 tests; signed cursor history/cycles and viewport bounds included |
| TypeScript and fresh Vite build | PASSED: 44 generated build files; existing chunk-size advisory retained |
| Fresh production-preview topology browsers | PASSED: attempt004, 27 cases, zero failures/skips/flaky results |
| Previous/session/filter/drift/double activation | PASSED in explicit browser fixtures; no installed multi-page estate claim |
| Expiry during delayed current-authority read | PASSED in clock-controlled fixture, including DOM observation for forbidden republishing |
| Geometry, zoom limits, scroll, roving focus, list focus | PASSED in 50-report browser fixture; mobile wrapping/hit targets and axe included |
| Independent fixture evidence | PASSED: 855 input hashes, 44 build files, 24 artifact hashes, zero current deltas and owned cleanup |
| Actual restricted PostgreSQL17.12/schema032/HTTPS | PASSED: installed001 normal/race, one actual Go test per run, no failures/skips |
| Actual current React browser controls | PASSED: eight phases/22 actual API reads per run, zoom/fit/reset/keyboard/list focus, originals and source authorization |
| Actual desktop/mobile axe and API errors | PASSED: zero violations, page errors, blocked requests or failed API reads |
| Independent actual evidence | PASSED: 1,464 input hashes, 44 build files, 33 artifact hashes; zero frontend/all current deltas at verification; owned cleanup |

The actual lab uses an independently owned disposable PostgreSQL cluster,
restricted nonsuperuser/non-BYPASSRLS runtime, complete schema1–32 ledger, Go
HTTPS server, existing disposable session and freshly built frozen React. It
retains exact receipt, hidden endpoint, approver/credential revocation and signed
payload2/quarantine denials. Its normalized synthetic LLDP/CDP observations are
not native-device or production evidence. The artifact-owned browser copy
allows only GET/HEAD to the supplied loopback HTTPS origin; test-certificate
bypass is limited to that explicit disposable browser context.

Both fixture and actual build manifests/archive hashes agree exactly. Source,
build, commands, screenshots and independent hash verification are retained in
[attempt004](../../artifacts/verification/topology-navigation-20261117/attempt004/)
and [installed001](../../artifacts/verification/topology-navigation-20261117/installed001/).

```sh
python3 artifacts/verification/topology-navigation-20261117/run-ui-lab.py --run --evidence artifacts/verification/topology-navigation-20261117/attempt004
python3 artifacts/verification/topology-navigation-20261117/verify-ui-evidence.py --run attempt004
python3 artifacts/verification/topology-navigation-20261117/run-api-lab.py --run --finalized-schema 32 --evidence artifacts/verification/topology-navigation-20261117/installed001
python3 artifacts/verification/topology-navigation-20261117/verify-browser-evidence.py --run installed001
```

Fixture source archive SHA-256:
`7a39e9ea731c34c5704b84d3ed88be5fe2a703ea279467568c601e5739716e1a`.
Actual source archive SHA-256:
`ac2e21810210f504d4683a7d478e311310eddc4f2596cd10a95fbabb024a8363`.
Shared exact build archive SHA-256:
`001c7c26d80bae12a7319a6dc5c028a6ff892e3ce854e13181f678ff74ae9744`.

Earlier evidence is preserved: attempt001 passed 21 units/type/build and 24/25
browsers; its new 50-report fixture omitted the matching detail response.
Attempt002 passed its then-current 25 browsers. Attempt003 passed 26/27; the new
expiry test used an ambiguous status locator because Graph zoom also has an
implicit status role. The final fixture supplies the real detail shape, names
the recheck message precisely and waits for delayed response completion. No
product ARIA/security controls or existing assertions were weakened.

Next action: principal reconciliation of this increment with the broader
topology roadmap. Real multi-page estates, native source qualification, HA,
capacity and assistive-technology/operator acceptance remain separate work.
