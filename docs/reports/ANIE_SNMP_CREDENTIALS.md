# ANIE Phase2 — scoped credentials, private provisioning and revision pins

Date: 2 December 2026. Task: NET-ANIE-001.
[ADR-061](../decisions/ANIE_SNMP_CREDENTIAL_GRANTS.md),
[configuration and rotation](../operations/SNMP_CONFIGURATION.md),
[security boundaries](../operations/NETWORK_DISCOVERY_SECURITY.md),
[source/commands/results](evidence/anie-snmp-credentials-20261202.json).

Implementation: `IMPLEMENTED` for this defined startup-grant, loader, access-audit,
restart-revision and scoped-console increment. Verification: `PASSED` for the
scopes below, including explicit isolated-backend views and named skips.
Qualification: `UNQUALIFIED` for actual vendors, operating estate, rolling
multi-replica rotation and production. Blocker: `NONE` for continued development.

Later [executable-bootstrap correction](ANIE_SNMP_BOOTSTRAP.md) reproduces and fixes
the generic `_FILE` bootstrap integration missed by this increment's direct
provider/handler tests. The results below retain their original declared scope.
The full Phase2 foundation and eight-phase ANIE objective remain
`IN_PROGRESS` / `PARTIAL` / `UNQUALIFIED`.

## Implemented behavior

Credential profiles remain deployment-owned startup provisioning; no second
secret store, API for secret values, datastore or service was introduced. Usable
profiles now require a public revision and bounded explicit workspace/site/
literal-IP:port grants. No wildcard, CIDR, DNS or implicit-port credential grant
is accepted. List only names/kinds/revisions with a currently readable granted
site in the requested workspace, using a fresh transactional membership check.
No private usernames, values or other grants are returned.

New proposals require `credential_revision`, hashed into the existing immutable
schema1 configuration. Old configs omit the optional field when serialized, so
their original hash shape/read/revoke semantics survive. Old revision-less plans
cannot be newly approved or executed; legacy profiles without both revision and
grants load disabled. Partial/malformed grant metadata fails startup. Kind,
revision and every target's grant are rechecked at proposal, approval, run start,
every datagram and publication, alongside existing user/site/source/lease fences.

The run/start transaction also commits `snmp.credential.accessed` with safe
actor/workspace/plan/run/reference/revision/kind/target provenance. Only after a
successful commit does the process acquire the independent working secret and
collect. Audit failure rolls everything back before network work. Idempotent
replay reuses retained state without another access audit or poll. Working
references are cleared on normal completion and deferred cleanup; immutable Go
strings/runtime copies are not guaranteed erased. Secret-profile JSON/debug
formatting is redacted.

The64KiB loader now checks bounds before reading/allocation and uses the existing
recursive duplicate-safe JSON decoder plus exact map-key/type validation. It
accepts normal indentation, CRLF and trailing newline while rejecting duplicate/
escaped-duplicate keys, extra documents, invalid UTF-8, unknown/case-aliased keys,
wrong types and over-limit whitespace. Existing16-profile and8–64-byte secret
bounds remain. Each granted profile has1–16 grants and1–64 targets per grant;
the total envelope cap remains independently binding.

Linux private-file loading walks a clean absolute path through pinned directory
descriptors with no-follow/nonblocking opens. Trusted/private ownership, modes,
regular-file/single-link/size requirements precede a bounded read, followed by
same-descriptor identity/mode/owner/link/size/time rechecks. Unsafe ancestors,
links, public/group-readable files, special objects and executable/special bits
are refused with fixed errors. Unsupported platforms fail file provisioning;
protected environment provisioning remains available. Trusted administrators,
service owners and the kernel remain outside these filesystem defenses.

The existing Svelte SNMP review screen displays granted revision metadata and an
accurate empty-scope message. Its asynchronous reads now discard older generations
and responses after workspace/site/role/tab changes or destruction, clearing
previous references during a new read. No graph/UI redesign or extra library.
The actual OpenAPI helper preserves historical config reads while requiring the
revision for new proposals; generated contract changes are limited to SNMP.

## Rotation and compatibility limits

Rotation is an explicit deployment-owned stop/drain/restart procedure with a new,
never-reused public revision and a fresh independently approved plan. Every old
process must stop holding old grants. A replacement process rejects stale pins;
removing a grant/reference disables subsequent starts after startup loading.
The application does not hot reload, detect an administrator reusing a revision
with changed material, or prevent host rollback. Do not describe this increment
as a persistent rotation journal or rolling-replica revocation protocol. No
unkeyed digest of low-entropy secret material is exposed as a fingerprint.

The existing JSONB config/hash immutability fence covers the additive optional
field; no migration, schema-version change, new table or dependency was needed.
No operating service, device, credential, firewall or production configuration
was changed. The actual SQL test used a fresh disposable cluster/database/role,
fixture credentials, local HTTPS and a scripted loopback SNMP agent only.

## Retained failures and verification isolation

Two initial direct attempts could not compile concurrently unfinished service,
maintenance and reporting work. Their build diagnostics remain retained; no new
regression case executed in those attempts. Verification then used a Go overlay
at base `cfccf3a5ea636a7940deb88d847a08f3cbf13075`, keeping nine unrelated files at
that committed state or absent if newly created. The real worktree was never
reset or overwritten. The evidence lists every overlay file/hash. A later direct
current-worktree parser suite compiled and passed21 events without the overlay;
this is not a claim that the full current concurrent backend suite ran directly.

The first overlay compile exposed a new fixture's incorrect `Auth.mem` field;
that fixture now uses the actual membership map. Its first executing suite then
recorded46 pass/5 fail/1 skip events: four failure events came from an audit
assertion using the generic entity reader instead of the actual audit collection;
the private-file positive case lived under Go's group-writable checkout temp path.
Correct only the fixtures: query the actual audit collection and create an owned
private OS-temp directory. The production file policy was not loosened. The
corrected initial SNMP scope passed56 events/one root prerequisite skip.

The first three browser tests failed exact-text selectors aimed at text nodes
adjacent to the existing strong heading. Their accessibility snapshots already
showed the required metadata and empty message. Targeted container assertions
correct the test selectors; no product/build change was needed. All three then
passed, retaining the delayed-response assertion. Failed logs/traces/screenshots
remain separate from final evidence.

## Executed verification

Go1.26.10 linux/amd64; Node24.16.0; PostgreSQL17.12 disposable cluster; current
Svelte5/TypeScript/Vite and system Chrome. Go counts are test/subtest events.

| Scope | Actual result |
| --- | --- |
| Current-worktree `go test ./internal/platform -run '^TestSNMPCredentialJSONBoundaries$' -count=1 -json` | Exit0;21 pass events,0 failures/skips; no overlay. |
| Overlay `go test -race ./internal/platform -run '^Test(SNMP\|Topology\|Discovery\|InterfaceEntity\|VlanEntity\|LinkGraph\|LinkClaim\|BuildLinkGraph)' -count=1 -timeout 3m -json` | Exit0;90 pass/22 named skip events,0 failures. |
| Explicitly opted-in overlay `TestSNMPCredentialLiveAuditRollbackRotationAndIsolation`, race | Exit0;1 actual PostgreSQL/HTTPS/loopback case passed,0 failures/skips. |
| Overlay `go vet ./...` / `go build ./...` | Both exit0. |
| Overlay `go test ./... -count=1 -timeout 5m -json` | Exit0;3265 pass/135 named skip events,0 failures. |
| Python `unittest discover -s tests/integration -p test_api_contract.py -v` | Exit0;26 tests,0 failures/skips. Scoped SNMP regeneration also matches current contract exactly. |
| `npm --prefix frontend run build -- --outDir <private artifact directory>` | Exit0; Svelte runes gate and type check0 errors/0 warnings,179 modules built. Existing configured output directory remains untouched. |
| `npm --prefix frontend run test` | Exit0;87 tests,0 failures/skips. |
| Private-production-build Chromium credential browser cases | First3 selector failures retained; corrected follow-up3 passes/0 skips. No product rebuild/rerun of passing frontend regressions. |

The SQL case verifies non-owner/non-superuser/non-bypass runtime, actual schema47
migrations, independent approval, real TLS/session/CSRF, audit-trigger failure
rollback with zero datagrams/run/start/access rows, successful actual bounded UDP,
retained replay with one audit/no extra datagrams, restart revision rejection,
fresh reviewed revision collection and current SQL site/workspace denials.
It does not rotate a real vendor's device credentials or qualify an IdP.

The default skips still include20 existing installed network/recovery cases plus
the explicitly opted-in SQL case and actual foreign-owner chown. This run is UID1000
and cannot chown to an unrelated UID; synthetic owner-predicate checks execute,
but the root-only actual ownership test stays skipped. Do not count skipped
installed/recovery/ownership gates as passes. The separate SQL case does not
silently qualify the other skipped suites.

All769 hashed effective Go/SQL/module inputs stayed stable through the full-suite
snapshot. Two documentation comments changed after the earlier race source pin;
reversing exactly those comments reproduces its recorded source hash. No behavior
changed between that race and the final vet/build/full-suite inputs. Own source,
public contract, frontend/build and diagnostic identities are in the evidence.
The owned SQL cluster is stopped with no postmaster PID; zero helper databases/
runtime roles remain. Both private preview processes stopped. No shared services
were restarted, and concurrent backend/frontend/catalogue work was preserved.

## Next executable work

Do not repeat the completed audit, transport/library selection or this credential
slice without changed inputs or a new failure. Define stable asset/interface and
durable execution/schema/recovery contracts against existing `assets`, inventory
review, `interface_entities` and current schema47. Labels/ifIndex/management IP and
a per-client SNMP engine pin are not persistent hardware identity. Then implement
durable jobs/claims/restarts/progress/cancel, retention/schedules and large approved
ranges, system/interface acquisition and every later phase in the
[full plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md). Persistent rotation journal,
rolling-replica authority, actual foreign-owner qualification and vendor/estate/
capacity/production gates remain explicit open work.
