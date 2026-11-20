# Reported-neighbor topology integration

17 November 2026. Owner: AETHER-PRINCIPAL-001 coordinating the explicitly
requested backend, database and frontend agents. This implements the bounded
reported-neighbor slice in [ADR-036](../decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md)
and [the accepted plan](../plans/TOPOLOGY-NEIGHBORS.md). It does not close the
full native discovery, physical mapping or automatic-topology requirements.

The Infrastructure → Topology destination now uses real governed workspace APIs
and PostgreSQL persistence. Typed LLDP/CDP observations produce immutable
original receipts, exact ordinal projections and retained graph generations.
The console provides graph/list selection, source and corroborating evidence,
site/relationship/freshness filters, generation paging, asset navigation and
independently approved source-profile controls. Unknown or inaccessible endpoints
remain opaque; freshness does not certify device health or physical cables.

Implementation is IMPLEMENTED for this normalized API/UI/database slice.
Verification is PASSED for the bounded executed scopes below. Qualification is
UNQUALIFIED for native collection, operational estates and production release.

## Executed verification

| Check | Actual result and scope |
| --- | --- |
| Full backend `go test ./... -count=1 -json` | PASSED:2625 test pass events,77 named external skips; canonical private0700 scratch and ordinary022 child umask.573 source/archive identities verified unchanged. |
| Full Python `python3 -m unittest discover -s tests/integration -v` | PASSED:443 tests,136 declared skips. Unavailable infrastructure is not passing evidence. |
| Full frontend browser suite | PASSED:183 cases,zero skips/flaky/failures,106.14s; frozen003 production build, isolated loopback preview, Node24.16.0/system Chrome. These broad route cases use labeled fixtures. |
| Frontend unit/type/build and focused checks | PASSED:251 unit tests,15 topology browser cases and2 original topology audit/typography cases.235 source inputs and914 artifact hashes independently verified. |
| Actual restricted PostgreSQL17.12/schema031 + HTTPS + React browser | Installed011 PASSED:normal/race runs,24/22 API reads,real graph/original/profile/detail/filter/navigation reads,desktop/mobile axe zero findings.99 frontend inputs and44 build files match the executed build. Browser operations are read-only; mutation persistence/permissions are separately exercised by actual HTTP/database tests. |
| SQL integrity/security/concurrency | Installed011 PASSED:54 race events across18 names/three repeats/zero skips,including forced RLS,current requester and reviewer role/site fences,exact provenance,deferred completeness,rollback and duplicate commit.49 standalone executions include one explicitly skipped standalone RLS case; the actual SQL cases independently exercise RLS. |
| Logical backup/restore and independent encrypted keys | Installed011 PASSED:8 Go events/zero skips,actual pg_dump/pg_restore,nonempty originals/profiles/links/generations,tamper checks and encrypted independent-key recovery. |
| API contract and affected backend races/vet | PASSED:27 contract/generator checks and33 scoped race events/zero skips. Existing dashboard API contracts are preserved through reproducible generator helpers. |
| Complete application build | `make GO=<Go1.26.10 executable> build` PASSED,including all existing Go binaries and the React production build. Existing large-JavaScript-bundle warning remains unsuppressed. |
| Current physical recovery | Physical003 PASSED:8 race events/zero skips,45 reconciliation transaction events,four target pairs/all80 tables/two workspaces,nonempty topology originals/links/generations/profile preservation,934.76s and cleanup. Independent566 source/501 artifact/34 signature/16 prefix checks pass with zero current-source deltas. |
| Master tracker consistency | PASSED:generated source crosswalk matches. Copied requirement links retain their authoritative document base. Complete semantic/requirement reconciliation remains in progress. |
| Full catalogue consistency | FAILED:missing historical `artifacts/verification/telemetry-capacity-021.json`; six additional historical evidence references are unavailable. This does not invalidate the separately retained current application checks,and it does not certify the catalogue. |

Root commands, source archive, results and retained failed attempts are under
`artifacts/verification/topology-integration-20261117/`; its
[integrated summary](../../artifacts/verification/topology-integration-20261117/summary.json)
retains exact skips and artifact identities. The independent
[database aggregate](../../artifacts/verification/topology-neighbor-schema-20261117/summary.json),
[frontend report](TOPOLOGY-FRONTEND.md),
[database/migration report](TOPOLOGY-DATABASE.md) and
[API contract](../TOPOLOGY_NEIGHBORS_API.md) retain detailed identities and limits.

## Defects corrected and retained evidence

The real SQL approval test caught a connector projection without its version;
mutations now fetch the complete authoritative connector before updating it.
Exact transition retries recheck current authority and preserve a single audit
and generation. Observer-site queries now filter after permitted-witness
reconciliation, preserving known reciprocal evidence while excluding forbidden
witnesses. SQL admission now checks the current requester and independent
reviewer. Generic connector responses still omit governed observer identities;
the console revalidates signed pages without exposing those definitions.

Actual screenshots exposed overlapping parallel relationship labels. Stable
parallel/self-loop lanes now have bounded geometry and collision/keyboard tests.
The full route suite caught low-contrast light-theme errors; error text and the
severity border now remain readable in both themes. Current positive synthetic
runner fixtures were regenerated from the Go interoperability producer for
schema31; historical schema30 rejection and old evidence remain intact.

All failed attempts remain retained. Root broad browser001 passed180 cases and
failed topology error contrast. Root backend001 failed an intentionally public
key fixture because forced umask077 made that file private; the corrected ordinary
umask rerun preserved production security checks. Root Python001 failed six
current positive schema30 fixtures. Installed006 exposed the SQL approval defect;
009 exposed filter assumptions/site semantics;010 lacked a runner YAML prerequisite
before API execution. Encrypted runner configuration mistakes remain retained.

Physical001 independently passed all80-table/original/signature checks for its
frozen pre-requester-guard DDL; its current DDL delta is explicit. Physical002
ended with KeyboardInterrupt/incomplete results and successful owned cleanup;
the interruption origin is unrecorded. It is not passing evidence.

## Remaining requirements and compatibility

Native LLDP/CDP acquisition,ARP/MAC discovery,physical cable/circuit/interface
inventory,full graph history/change comparison,redundancy/impact and operational
estate/load qualification remain open. Signed checkpoints do not contain a
current topology-profile governance vector: preserving old profiles/originals
does not reconcile a post-backup profile revocation. Recovery remains quarantined;
no normal-operation release or production qualification is claimed.

Migration031 is additive development in the existing PostgreSQL store. Deploy it
only through the matching-release backup/migration/recovery procedures in the
database report; there is no destructive automatic downgrade. Existing schema030
evidence is retained for its matching release. No production migration,deployment,
credential/device change,new store/broker or AI functionality was introduced.

## Parallel links regression — 20 November 2026

The NET-004 acceptance criterion distinguishes reciprocal, one-sided and conflicting reports. Previously `Reconcile` treated disjoint reverse port pairs on the same two assets as contradictory. The new four-report test failed against the pre-fix source (`conflict` instead of `reciprocal`). Against the correction it verifies the exact corroborating evidence for both port pairs in both directions; without their matching reports the disjoint pair stays one-sided with no corroboration. The existing shared-port contradiction test still passes.

| Check | Executed result |
| --- | --- |
| `go test -count=1 ./internal/topology` (from `backend`, Go 1.26.0) | Passed; six package tests. |
| `go vet ./internal/topology` (from `backend`) | Passed. |
| `node --test tests/topology*.mjs` (from `frontend`) | 25 passed, zero skipped. Frontend regression coverage, not live graph evidence. |

Next acceptance check: ingest two approved observers' parallel-link reports through the API on a disposable installation. Verify that graph detail returns each matching batch and ordinal to an authorized reader and does not disclose an endpoint outside the reader's site scope. This scenario was not run here; the historical installed results above are not qualification of this change.

**Follow-up execution (20 November 2026, `0d449308`): VERIFIED on disposable PostgreSQL 17.12 over HTTPS.** The test `TestTopologyLiveRestrictedHTTPProfilesOriginalsGraphAndCurrentAuthority` passed once without `-race` and three times with `-race -count=3` (2.18s, 2.53s, 2.52s; no skips). Each execution created a database and restricted runtime role, ingested synthetic neighbor reports from independently approved observers, verified both directions and the original batch/ordinal for each port pair, and checked that a site-limited reader could not obtain the remote asset or corroboration. The PostgreSQL server was stopped after testing.

Reproduction: from `backend`, with `NOC_TEST_TOPOLOGY=disposable-lab` and `NOC_TEST_ADMIN_URL` set to the dedicated loopback lab as required by the test, run `go test -race ./internal/platform -run '^TestTopologyLiveRestrictedHTTPProfilesOriginalsGraphAndCurrentAuthority$' -count=3 -v`. This execution used Go 1.26.0 and an external temporary `-modfile` mapping the declared dependency versions to local GitHub source snapshots; no repository dependencies were changed. No browser, native switch, full CI suite or production deployment was exercised. Both jobs in [PR 39 CI](https://github.com/KingKnull/NOC/actions/runs/44740981253) were denied runner admission for billing/spending-limit reasons; neither executed tests.
