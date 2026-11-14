# Network discovery verification — 14 November 2026

Implementation: **IMPLEMENTED within the bounded central-probe/inventory-review
slice**. Verification: **PASSED for the executed component and installed
PostgreSQL 17 scope below**. Qualification: **UNQUALIFIED for production/complete
NET-001**. No production scan or deployment was performed.

The [contract](../NETWORK_DISCOVERY.md) explains APIs, approval, bounds, evidence,
failure handling and remaining capability scope. The root engineer maintains
the authoritative `task.md` and overall build records; this report supplies
source-bound evidence for that increment.

## Executed evidence

| Command/environment | Actual outcome |
| --- | --- |
| Native/API discovery regressions, Go 1.26.10, cached workspace scratch; disposable localhost sockets approved | Passed: discovery 0.264s/platform 0.360s, including bounds, real connect/refuse/cancel, independent approval, stale authority/expiry/site denial, reviewed adoption, silent carry-forward and explicit audit counts. These preceded the final probe-clock correction; the later installed test exercises that code. |
| `node frontend/tests/discovery.test.mjs`, Node 24.16.0, final response-validation changes | Four actual tests passed; no skips. Exact scope: malformed/foreign plan and evidence rejection, honest refusal/silence, positive/result-state counts, escaped names and started-versus-completed presentation. |
| `npm --prefix frontend run check` | Passed before final response validation; final repeated typecheck outcome is appended below. |
| `NOC_TEST_DISCOVERY=disposable-lab`, private `NOC_TEST_ADMIN_URL` on literal localhost port 55489/noc_acceptance_lab, `go test ./internal/platform -run '^TestDiscoveryInstalled' -count=1 -v` | **Passed with zero skips**, platform 0.206s. All current migrations through 025 applied to a new disposable database. PostgreSQL 17, schema 25 and non-owner/no-superuser/no-bypass-RLS were checked by the existing helper. |

The installed test verified actual ephemeral TLS with certificate validation,
SQL sessions/CSRF and separate requester/reviewer; a proposal with three excluded
addresses retaining only 127.0.0.1; unauthenticated/self-approval/unapproved denial;
real TCP success and refused response after listener shutdown; candidate review
and real asset adoption; original clocks/snapshots/assets under silence;
positive-zero/carried-one incomplete-census audit; retained exact-key retry
without rescanning and changed-body conflict; forced RLS and no unscoped/foreign
reads; denied scope/resolved-target/completed-evidence updates and DELETE;
unchanged original evidence after failed writes.

The first installed run **failed** on plan creation with PostgreSQL 42703:
the shared discovery trigger referenced run-only `NEW.plan_id` in a boolean
expression while invoked for a plan row. The corrected migration places that
expression inside a separate run-table branch. A fresh disposable migration and
the complete installed scenario then passed. This records a real failure/fix,
not a simulated acceptance trace.

The sandbox initially denied native listener creation; those test attempts
failed. Approved reruns used only disposable local sockets. The initial
frontend SSR harness could not bundle an imported CSS file; discovery's CSS
import moved into the application's existing global stylesheet entry point.
`node --test` in this environment reported one file-level case; the direct
invocation above executed all four named cases and provides the reported
component evidence.

## Source identities

Git HEAD: `2858aebde7891a7363618327628297792c544523`; the following are uncommitted
file identities captured immediately after the installed pass. Shared active
work may advance schema/migration/source afterward; these hashes identify this
schema 25 run and are not claims about subsequent revisions.

| File | SHA-256 |
| --- | --- |
| `backend/db/migrations/025_network_discovery.sql` | `6ea81fdb31033e164da40dea8b9671799156c954dd956d6957e350803e3181bb` |
| `backend/internal/dbschema/schema.go` | `e185527249b3816989e088fb6cd585f537a3ec671bae54eccdbb46dce462c77e` |
| `backend/internal/platform/discovery.go` | `32ce92d2c07d7bca757145e2007c21e81ce9727eb9dbafae580f7cdfa260ef0c` |
| `backend/internal/platform/discovery_test.go` | `406897114e7efa81749dfe766487e26bcefac0bb67081237483fc94393fc37ee` |
| `backend/internal/platform/discovery_live_test.go` | `8f32120cf03b3e37804569801b15a1bfca633b0e3af38d414be3e9e305fdd749` |
| `backend/internal/discovery/discovery.go` | `b871c9bdf476b35c51a4b494482ccd7c7d81e135dd927c0ba81bac5317237d39` |
| `backend/internal/discovery/discovery_test.go` | `63b42f0ee367d9050eb6bcfe5ff6102d03ee4ecefabe92595483dcadc16e3c2a` |
| `frontend/src/DiscoveryPanel.tsx` | `5b9b783a2c34c8157c7f457d91c2f73c6d55baed3009ca89a3215caf7a6bad8c` |
| `frontend/tests/discovery.test.mjs` | `356427d6b79d8f867777ded4d2bc7f94a98f11f628fc0e0e41df75d0d72a9106` |

The frontend hashes above include the stricter completion/DNS/count validators.
Final browser-related changes and race/type results are appended after final
verification to preserve source identity.

## Limits and next action

The installed component lab is not an estate pilot. Local SQL fixture identities
are not OIDC qualification. IPv4 ICMP socket permission and actual echo success
were not installed qualified; IPv6 ICMP is explicitly unavailable. SNMP,
LLDP/CDP/ARP/MAC, vendor profiles, device identity, topology, scheduling/remote
collector transport, enterprise coverage and recovery/production acceptance
remain incomplete. The test has no claim of real browser/operator acceptance,
HA, capacity or retention/archive qualification. API-host termination and
uncertain final persistence remain explicit interrupted outcomes.

Next executable discovery action: implement separately approved SNMP/device
identity enrichment and its durable inventory/topology contracts, then run
supported-estate acceptance with explicit credentials and scope. Preserve this
slice's probe/approval/evidence and incomplete-census semantics.

## Final component/browser integration evidence

- Final discovery race command above passed: discovery **1.277s**, platform
  **4.757s**. The installed opt-in test is skipped in this component invocation;
  its separate schema25 run above has zero skips. An earlier platform race build
  failed temporarily while concurrently added SENTINEL route/runtime definitions
  were absent; the passing rerun followed their integration.
- `node frontend/tests/discovery.test.mjs` passed all **four** named cases again
  after the Site field received an explicit accessible label.
- `npm --prefix frontend run check` passed after the stricter discovery
  completion/DNS/count validators. A later check, after the Site label/browser
  work, failed on concurrently added `NetworkInvestigation.tsx:52`: unsupported
  `headers` request options (`TS2353`). The root engineer was notified; that
  failure is outside discovery source. It is not reported as a final complete
  frontend pass.
- `node scripts/smoke-discovery-browser.mjs` passed **13** hydrated Chromium
  **157.0.8103.78** fixture checks: loading/empty; real proposal form, exact
  exclusions/rate/request headers and keyboard disclosure; separate/self
  approval; duplicate run lock; honest refusal and inventory callback; read-only
  controls; 1100/420/320 responsive widths; expired/revoked authority; interrupted
  no-observation state; dependency error; malformed history; and suppression of
  a late response from the prior workspace.
- Browser evidence and source hashes are in
  [browser.json](../../artifacts/verification/discovery/browser.json), with
  [420px screenshot](../../artifacts/verification/discovery/discovery-420.png)
  and corresponding 1100/320 screenshots. All rows are visibly labeled fixtures;
  interception replaces fetch only inside the isolated page. This is actual
  hydrated React/component/browser evidence, not real backend/IdP/TLS/scan/
  persistence or estate qualification. The retained earlier browser failure
  (Site accessible-label timeout) is superseded by the 13-check pass after the
  explicit label fix. Chromium first failed under denied sandbox sockets;
  execution used the approved local browser environment.
- `scripts/discovery_openapi.py` composes **seven** methods/paths exactly matching
  the implemented Go registration; all schema references resolved. The helper
  contains no planned SNMP/topology routes. Shared generator/OpenAPI integration
  belongs to the primary engineer. Read-only composition succeeded; an initial
  Python brace syntax error was corrected before this verification.
- Discovery-owned `git diff --check` passed. Whole-repository diff checking later
  flags CRLF trailing whitespace in concurrently generated feature CSV output;
  the primary engineer was notified and discovery did not edit those outputs.

Final source identities for later changes:

| File | SHA-256 |
| --- | --- |
| `frontend/src/DiscoveryPanel.tsx` | `08b314d780a6aa24b54d9545266f837e2d47403f4f96cf308b027b04a81fae54` |
| `scripts/smoke-discovery-browser.mjs` | `08e0c3393b7113d3e32690f8eff292d3801b822116cb5021e2a7ab4153407519` |
| `scripts/discovery_openapi.py` | `3eb00d9fdf91c3b6c7000733fc5f2ccbb119eb73f76fe09ebc7e6a81f0c4fe94` |
| `backend/internal/platform/discovery_live_test.go` | `dda8602ca1f17a564d0819d3a321bcd449c10737b72cb4cb2b9c21d808837915` |

The installed test's last change only reports `dbschema.Current` instead of a
hardcoded schema number, so future migration runs cannot claim 25 incorrectly.
The earlier hash and actual schema25 installed evidence remain above; no newer
schema is silently qualified by that result.
