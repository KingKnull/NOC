# Passive neighbor intake and retained console evidence

17 November 2026. Owner: AETHER-PRINCIPAL-001 with explicitly delegated frontend
work for NET-TOPOLOGY-003/NET-004 under [ADR-038](../decisions/TOPOLOGY_NATIVE_CAPTURE.md)
and [the accepted plan](../plans/TOPOLOGY-NATIVE-CAPTURE.md).

Implementation: IMPLEMENTED for the bounded console changes below.
Verification: PASSED — scoped source-frozen unit/type/build/browser checks and
fresh actual restricted PostgreSQL/HTTPS/browser checks declared below.
Qualification: UNQUALIFIED for native devices, supported estates and production.
Blocker: NONE for this frontend increment. The principal owns integrated native
socket/delivery, device qualification and roadmap evidence.

## Operator behavior

Retained originals expose exact source-row text, original order/stored ordinal,
protocol and typed local/remote chassis/port values through keyboard disclosures.
Selecting source or corroborating evidence opens its actual stored ordinal.
Conflicting rows can share one batch; changing the inspected reference correctly
selects the other ordinal. Switching to a different original hides the previous
batch while the authorized read is pending, avoiding a cached row identity claim.

Absent TTL/age stays unknown; zero remains zero. Detail and original views explain
server freshness, the approved profile freshness budget and expiry independently
of device/link health. Incomplete or empty batches do not establish absent
neighbors. The console does not infer native origin from `complete:false`, source
row text or packet/payload digests. Authorized normalized rows remain source
assertions; protected raw native frame provenance must be reviewed separately.

The original parser validates bounded, unique, nonempty source IDs, supported
protocols, typed identity forms and optional numeric TTL/age before presenting row
claims. It preserves the authorized original JSON for escaped inspection rather
than reconstructing or rewriting its content. Invalid original rows produce an
explicit read error without publishing a source-row view.

Approved profiles provide read-only native intake guidance using actual retained
connector/observer/profile IDs, governance version, definition digest, site,
aliases, protocols and freshness/admission budgets. The guide requires explicit
host-interface/local-port binding and one approved exact local alias. It references
the installed `docs/TOPOLOGY_NATIVE_CAPTURE.md` runbook and the protected local
`noc-neighbor-capture capture`, `drain` and `status` workflow. Native batch time is
the collection-window end; age reflects local holding time, not a remote clock.
Historical approval grants no current credential or capture authority. No local
process, secret-entry, fake status or unsupported device control is added to the UI.

## Scope and verification

Changes are confined to existing TopologyPanel/TopologyOriginal, TopologySources,
the topology response helper and scoped unit/browser tests. The actual browser
helper now selects the source disclosure unambiguously and checks the exact
authorized original row, typed local port and source-assertion disclaimer.
React/Vite, navigation, shared App/styles, APIs, database schema and existing
operational response/authority fences are preserved.

Fresh evidence is under
[topology-native-ui-20261117](../../artifacts/verification/topology-native-ui-20261117/).
No completed physical/recovery or broad unrelated suites are rerun for this UI
increment. The frozen runner owns its temporary build/loopback preview; current
native backend/CLI work is tracked independently. Exact executed results and
input/artifact identities are retained with each run.

| Check | Current executed result |
| --- | --- |
| Scoped native/topology parser and component tests | PASSED: 19 tests, including five new source-row/lifetime/escaping/empty/malformed/intake cases |
| TypeScript and fresh Vite production build | PASSED; 44 generated build files, existing chunk-size advisory retained |
| Scoped topology browser fixtures | PASSED: 20 cases, including five new native-intake/original/corroboration cases; zero failures/skips/flakiness |
| Keyboard, mobile viewport and desktop/mobile axe scopes | PASSED in applicable browser cases; exact row disclosure and intake remain keyboard accessible |
| Independent fixture source/build/artifact verification | PASSED: attempt005, 855 inputs, 44 build files and 22 artifact hashes, zero source deltas at verification, owned cleanup |
| Fresh actual restricted PostgreSQL17.12/schema032 HTTPS and built React | PASSED: installed001 normal/race, one Go test and seven browser phases/22 actual API reads each; zero API/page/blocked/axe failures |
| Actual exact row context and current quarantine | PASSED: selected original source ID/ordinal/local port and source-assertion disclaimer; complete applied 1–32 ledger, signed payload2 capture and quarantine API denials |
| Independent actual source/build/artifact verification | PASSED: 1,462 frozen inputs, 44 generated build files and 33 artifact hashes; current frontend agreement zero deltas; owned cleanup |

The final fixture source census contains 149 frontend source/test/config/public
inputs, 701 installed dependency files and five runner/decision inputs. Its
[independent summary](../../artifacts/verification/topology-native-ui-20261117/attempt005/independent-summary.json)
and [source manifest](../../artifacts/verification/topology-native-ui-20261117/attempt005/source-manifest.json)
retain exact identities. This is scoped fixture evidence, not installed identity,
database, native acquisition or production qualification.

The fresh actual API/browser run builds React inside its frozen tree and uses a
separately owned disposable PostgreSQL17.12 cluster, restricted runtime role,
Go HTTPS server and existing fixture session. It exercises normalized synthetic
LLDP/CDP originals through the real API and PostgreSQL. These observations are
not native socket or device evidence. Exact row ID, selected ordinal and typed
local port are asserted against the authorized original returned by that API.

The actual [independent summary](../../artifacts/verification/topology-native-ui-20261117/installed001/independent-summary.json)
and [source manifest](../../artifacts/verification/topology-native-ui-20261117/installed001/source-manifest.json)
retain the executed inputs. Later native capture/delivery test, spool and plan
edits are recorded in
[current frontend agreement](../../artifacts/verification/topology-native-ui-20261117/installed001/current-frontend-agreement.json):
854 frontend/dependency inputs, including 143 inputs outside node_modules, still
agree exactly. Four unrelated current deltas are explicit: capture_linux_test.go,
delivery_test.go, spool.go and the native capture plan. No whole-repository current
source agreement or qualification of those later edits is claimed by this run;
the principal's separate native integration evidence supplies its own scope.

Executed commands from the repository root:

```sh
python3 artifacts/verification/topology-native-ui-20261117/run-ui-lab.py --run --evidence artifacts/verification/topology-native-ui-20261117/attempt005
python3 artifacts/verification/topology-native-ui-20261117/verify-ui-evidence.py --run attempt005
python3 artifacts/verification/topology-native-ui-20261117/run-api-lab.py --run --finalized-schema 32 --evidence artifacts/verification/topology-native-ui-20261117/installed001
python3 artifacts/verification/topology-native-ui-20261117/verify-browser-evidence.py --run installed001
```

Actual source archive SHA-256:
`acd07471e07a4b62b3782618b86b9db643e3c992e351cfa016c8db2e627ea9ba`.
Fresh actual build archive SHA-256:
`3ef5dcb1fbccb31e9d3469db812f7015ae1cde11e7975a6d66dc75c630a361d3`.

Retained early fixture attempts: attempt001 passed 19 units/type/build and 17 of
18 browser cases, including all three then-new native cases; the existing contrast
case sampled a transient mixed theme color. Attempt002 retained a timeout while
waiting on browser transition promises. The corrected case polls the completed
theme's actual token colors before running unchanged axe assertions. No product
styles, transitions, security control or accessibility rule was disabled.
Attempt003 and attempt004 passed their then-current 19 browser cases. Later
original-switching regression and actual-script assertions require their current
source evidence; earlier passing attempts are not relabelled as final.
Attempt005 passes the final 20-case scope, including a delayed corroborating
original read that cannot relabel cached source rows.

Next action: the principal integrates these scoped console results with the
separate native capture/delivery/actual API evidence. Device estates, passive
network-loss measurement, production deployment and screen-reader qualification
remain open. This increment makes no schema, migration or production change.
