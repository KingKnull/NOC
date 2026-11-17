# Reported-neighbor PostgreSQL integrity and migration

17 November 2026. Database owner: explicitly delegated database engineer under
AETHER-PRINCIPAL-001. Scope: migration031 and the reported-neighbor slice in
[ADR-036](../decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md) and
[the accepted implementation plan](../plans/TOPOLOGY-NEIGHBORS.md).
Implementation IMPLEMENTED; verification PASSED for the executed database
scenarios below; qualification UNQUALIFIED for device acquisition, installed
fleet operations and production release. Backend/API/frontend verification is
reported separately by their owners.

## Retained data and write authority

Migration031 adds three ordinary `public` tables to the existing PostgreSQL
operational store. It creates no schema, extension, broker, graph database or
telemetry collector. It preserves strict inventory-census contracts.

| Domain | Retained contract |
| --- | --- |
| `topology_neighbor_batches` | Immutable original schema1 envelope, exact raw UTF-8 request text/SHA256, observer/source/site/profile/version binding, source/server clocks, completeness and exact receipt. At most100 observations/256KiB per batch and500 batches per connector. |
| `topology_neighbor_links` | Immutable version1 projection per original item ordinal. Composite workspace/batch/observer/connector FKs and an exact SQL comparison of the retained observation merged with typed projection metadata. Admission-time remote UUID is optional context; its workspace FK does not authorize current graph disclosure. |
| `topology_graph_generations` | Mutation-only immutable cohort `{link_ids:[UUID]}`, at most1000 links/64KiB. Unique workspace/topology revision with a workspace UI-change FK. SQL validates every reference, duplicates, latest topology cursor and the exact latest observation per profile/source-row ordered by observed/received/id. At most10000 generations per workspace. |

Graph reads, refreshes and pagination create no retained generation. Actor,
current authority, query, fixed evaluation time and ten-minute expiry belong in
the backend signed page descriptor. Historical generations retain observations
from revoked sources; current-source/endpoint authorization must precede graph
disclosure. Unrelated UI changes do not become topology revisions.

All three tables use forced workspace RLS and runtime SELECT/INSERT grants;
normal UPDATE/DELETE is forbidden. SQL write fences reject quarantine and paused
workspaces, lock the workspace cursor for quota/projection publication, and bind
batch authority to the current observer/connector/site, independently approved
profile, current credential and current requester/approver role and site. Existing
`lock_response_member` supplies narrowly scoped identity row locks while keeping
users/memberships read-only to the runtime. No identity UPDATE privilege was added.
Original body/hash/receipt identity is checked independently of application
validation. Deferred constraints refuse committing an accepted batch before all
its exact ordinal projections exist.

Profile definitions and proposal/approval/revocation history are retained in
existing connector JSON, with at most50 profiles/connector and1000/workspace.
A connector trigger prevents generic edits from deleting history, rewriting
definitions, fabricating approval, reviving revoked profiles or bypassing the
current role/site reviewer. Proposal permits engineer/lead/admin; approval and
revocation require lead/admin, with independent approval. Generic source state
changes with unchanged profiles retain existing behavior and immediately affect
backend authority. Device measured health does not determine profile ownership.

History is append-only in this slice. Quota exhaustion raises an explicit
capacity failure and leaves existing originals intact. Quotas are local bounds,
not a measured fleet capacity envelope or retention SLA. There is no cleanup
command, inferred absence/outage, topology-specific hold type or deletion path.

## Additive deployment and recovery contract

The current exact migration ledger is1..31. Readiness, new backups, full physical
snapshot admission and quarantine/evidence application require the complete
current ledger; matching count/maximum cannot conceal a missing version.
Migration031 bridges both existing SQL recovery functions, is replay-safe and
does not rewrite existing assets/connectors or historical evidence.

Historical signed checkpoint **payload** schema30 remains supported by the
existing additive `CheckpointSupported`/`CheckpointCompatible` read-only proof
rules, alongside18..29. This is preservation of the prior checkpoint contract.
The actual application target still requires schema31. A full physical schema30
snapshot/archive is not admitted or qualified as schema31: restore it in
matching-release isolation, independently review any subsequent upgrade and
capture new current proofs. Existing schema030 reports remain immutable history.

Before an approved deployment, capture and independently verify a matching
schema30 backup, retain its exact release/migrations/keys/configuration and all
applicable external store originals, and prove recovery in isolation. Stop
normal writes, apply the repository migration tooling with the existing owner,
then execute exact-ledger/readiness/role/smoke checks before resuming traffic.
Ordinary migration development and disposable tests here are not production
deployment approval.

There is no destructive SQL downgrade. Reverting to a release that only supports
schema30 cannot safely operate a schema31 database. Recovery choices are an
isolated verified schema30 restore with its matching release, or a reviewed
release that retains schema31 compatibility while reverting affected consumers.
Keep topology originals/history in the schema31 installation. Do not discard
newly acknowledged records or overwrite the source merely to obtain rollback.

Current signed checkpoint credentials contain connector identity/active state;
they do not carry a current topology-profile governance vector. The tests prove
nonempty profile JSON, original batches, exact links and generations survive
restore/quarantine/current-control transformations. They do **not** prove that
a post-backup profile revocation can be reconciled from signed checkpoints.
Quarantine denies normal operations; latest-profile recovery authorization and
production release require separate proof/ADR work. No checkpoint format/domain
or physical-release security boundary was widened.

## Executed evidence and remaining checks

Evidence is retained under
`artifacts/verification/topology-neighbor-schema-20261117/`. The owned runner
freezes source identities, creates a separate ordinary-user loopback SCRAM
PostgreSQL17.12 cluster and generated non-owner roles/databases, retains all
attempts and cleans up its owned services. Go toolchain:1.26.10.

- `installed003`:48 actual `TestTopologySchemaLive` race pass events over three
  repetitions, zero skips, vet and owned cleanup passed.541 frozen source inputs.
- `installed005`: the aligned schema primitive tests pass again; the frozen
  standalone schema/030→031 upgrade tests report49 executions with one explicitly
  skipped standalone-RLS test. Actual pg_dump/pg_restore exported-snapshot,
  nonempty topology originals and tamper checks pass (seven named Go pass events).
  Its frozen vet and cleanup pass. The separate encrypted independent-key
  subtest was explicitly skipped because `NOC_TEST_GPG` was absent; these seven
  passes qualify the actual unencrypted database archive scope only.
- Final `installed011`:1407 frozen source/installed-dependency/build identities
  and35 artifact hashes independently checked.54 actual SQL race pass events
  (18 named tests, three repetitions), zero Go skips. Normal and race HTTPS/API
  runs each pass with the actual frozen React console/browser:24 and22 real API
  reads respectively, no failed reads, page errors or blocked requests, and no
  desktop/mobile axe violations. Seven browser phases cover schema/provenance,
  list/keyboard/detail, real site/relation/freshness filters and refresh, retained
  profiles/originals, mobile layout and actual asset navigation. Source agreement,
  vet and owned cleanup pass.
- The final logical recovery run executes eight passing tests, including actual
  GnuPG AES256 archive protection, independent key-copy recovery, decryption,
  pg_restore and exact nonempty topology/profile preservation. No Go subtest is
  skipped. The49 standalone schema/upgrade executions retain their one truthful
  standalone-RLS skip;36 current monitoring/Linux evidence-runner fixture tests
  also pass. Positive current fixtures were regenerated through the actual Go
  `TestMonitoringLoopEvidenceFixtureInteroperability` writer at schema31; old
  schema30 remains negative/historical input, and interpreters were not weakened.
- Primitive coverage includes exact originals/receipts/optional freshness,
  changed typed projection/source-row/missing or out-of-range ordinals, deferred
  rollback, forced RLS/grants, concurrent duplicate commit, current reviewer
  revocation, generic governance bypass, exact mutation cohorts/latest revision,
  requester revocation/role/site refusal, real500-batch quota exhaustion and
  actual quarantine retaining all three tables.
- `installed001` retained an unfinished concurrent backend compile failure;
  `installed002` exposed missing identity row-lock privileges and fixture type/
  quarantine-signature defects. Reusing the existing scoped identity-lock helper
  fixed the privilege issue without granting UPDATE.
- `installed004` correctly rejected a recovery fixture that bound JSONB and raw
  text to one implicitly JSONB-typed parameter. Casting original text explicitly
  before parsing fixed the fixture; the byte/hash guard was preserved.
- `installed006` actual HTTP approval caught a backend lookup that discarded the
  authoritative connector version/full data and attempted a fresh approved
  INSERT. The backend now loads the complete connector before mutation; the SQL
  independent-proposal/history fence was preserved.
- `installed008` normal/race browser evidence passed on its earlier exact source;
  its encrypted logical subtest was unexecuted. `installed009` retained a real
  site-filter regression: filtering before reconciliation dropped an authorized
  reciprocal witness. Backend now reconciles all currently authorized reports
  before observer-site filtering, while forbidden-site witnesses remain absent.
  The final actual SQL/HTTP/browser regressions verify this distinction.
- `encrypted001` exposed a runner configuration error (`NOC_GPG_BIN` takes a
  tool directory); `encrypted002` and final011 execute the real encrypted path
  using `/usr/bin`. `installed010` retained a runner-source snapshot omission of
  `deployment/monitoring-loop.lab.yaml`; final011 captures the prerequisite.
  Every failed attempt is preserved and excluded from passing evidence.
- New physical-recovery test seeds nonempty valid topology data and compares
  exact rows/profile history after each recovered target and after actual
  quarantine/access/evidence transformations. Fresh executed current31 physical
  evidence is separately owned by the principal. `physical001` passes independent
  signature/reference/custody/original verification at its frozen pre-requester-
  guard schema31 and reports the precise current migration-definition delta;
  it cannot qualify the newer SQL guard. `physical002` froze the current guard
  but ended incomplete during the inclusive target: runner exit1, no recorded
  process-timeout event, and successful owned cleanup. Its final lab record and
  missing test-completion events cannot establish a pass.
- Final `physical003` completes the current-guard physical run: eight physical
  race pass events, zero skips,934.76 seconds, plus45 actual reconciliation
  transaction pass events. The independent verifier checks566 frozen source
  identities,501 artifact hashes,34 signatures and16 exact log prefixes. All four
  target pairs preserve80 tables/two workspaces, with one nonempty original in
  each topology table and retained profile definition/history after actual
  restore/quarantine/access/evidence transformations. Current source/owned deltas
  are zero, all owned cleanup completes and release support remains false.
  This qualifies the bounded same-host SQL fixture scope, including the current
  requester guard; it does not add the absent signed topology-profile governance
  vector or establish native device/production recovery qualification.

Final combined aggregate:
[summary.json](../../artifacts/verification/topology-neighbor-schema-20261117/summary.json).
Independent validator:
[verify-evidence.py](../../artifacts/verification/topology-neighbor-schema-20261117/verify-evidence.py).
Runner:
[run-lab.py](../../artifacts/verification/topology-neighbor-schema-20261117/run-lab.py).
Current physical aggregate:
[physical003-independent-summary.json](../../artifacts/verification/topology-neighbor-schema-20261117/physical003-independent-summary.json).

Next action: the principal reconciles this bounded implemented/tested slice and
its evidence with the existing roadmap. Retain failed physical002 and historical
physical001/schema030 scope. Signed latest-profile recovery authority, native
acquisition, production capacity/retention, identity commissioning and
screen-reader qualification remain outside these fixture results.
