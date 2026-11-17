# Topology recovery governance — database evidence

17 November 2026. Database owner: database subagent coordinated by the principal
engineer. Contract: [ADR-037](../decisions/TOPOLOGY_PROFILE_RECOVERY.md) and the
existing reported-neighbor architecture. Implementation: IMPLEMENTED. Verification:
PASSED for the SQL/upgrade/logical-restore scope below. Qualification: UNQUALIFIED.
No release from recovery quarantine or production qualification is provided.

Migration [032](../../backend/db/migrations/032_topology_recovery_governance.sql)
extends the existing owner-only evidence importer. It adds no storage system,
inventory reconstruction, identity enrollment, credential activation, topology
generation or UI cursor publication. Migration031 and historical evidence remain
unchanged. Current installation/readiness/backup/recovery now require the complete
ledger1–32. Historical additive checkpoint database schemas18–31 remain readable;
full backups still require their matching schema and release.

The schema2 checkpoint carries every connector, including explicit empty profile
arrays, in UUID order with source site/state and complete sorted profile records.
SQL rejects a missing connector/observer, a changed source/site/state, missing or
rebound retained actors, omitted profiles, newer/divergent originals, lost history,
definition changes, duplicate identities and invalid transition chains. A retained
author may now be inactive or have fewer permissions; importing past signed
history does not grant that person current access. Observer inventory and existing
same-workspace membership identities must already exist. The importer does not
reconstruct missing dependencies.

Only changed connector profile vectors increment the relational version and
JSON version, with JSON updated_at equal to the exact evidence receipt JSON
created_at clock. Every unspecified JSON field and physical column remains in the
original row. Logical no-ops preserve absent/null/empty fields and the original
profile array order. A signed newer valid chain may carry proposal1 directly to
approval2 or revocation3, retaining every old history entry exactly. The three
schema2 counters record changed connectors, changed profiles and new history
entries; schema1 receipt shape remains unchanged. A schema1 checkpoint cannot
reconcile a target containing retained topology profiles.

The normal031 profile fence still applies outside the exact recovery branch.
The branch checks the invoker's database-owner identity before examining any
caller-controlled GUC; runtime cannot invoke the importer or gain recovery
authority by forging context. SQL independently compares exact definitions,
history, dependencies and identity hashes. The narrow identity serializer matches
Go's JSON string-array hashing, including HTML, quotes, controls, Unicode and
U+2028/U+2029. Semantic profile definition hashes and signatures are validated by
the Go commissioning path. A trusted database owner can already alter database
state; SQL receipt fixtures do not independently authenticate the signing trust
root. These threat boundaries are explicit and unchanged.

The profile merge executes within apply_recovery_evidence after its validation
and before the retained receipt. A failure at final receipt insertion rolls back
the profile update and all preceding evidence mutations. Identical retries return
the original receipt, and concurrent retries serialize on the quarantine gate.
Credentials remain disabled, workspaces remain inactive, sessions remain revoked,
and original topology batches, links and graph generations remain unchanged.

## Executed verification

The owned disposable loopback PostgreSQL17.12 cluster and generated runtime
identities use Go1.26.10 and GnuPG. Labs freeze the Go/SQL sources before execution,
retain command outcomes/logs/hashes and remove only their owned temporary cluster.

- sql001: FAILED on an identity serializer's use of chr(8232) in a SQL_ASCII test
  database. The corrected UTF8-byte serializer preserves the existing encoding
  and passes actual SQL/Go identity hash parity checks. Cleanup passed.
- sql002: FAILED compilation of a new test's pgx connection-string lookup.
  Corrected Config().ConnString(); no executed tests were claimed. Cleanup passed.
- sql003: database acceptance passed; both independent original-overlay tests
  FAILED on PostgreSQL's output-alias/COLLATE rule. The principal engineer fixed
  its query wrapper. Cleanup passed; the failure remains retained.
- [sql004](../../artifacts/verification/topology-recovery-governance-20261117/sql004/lab.json):
  PASSED162 SQL race test events,8 actual encrypted logical backup/restore events,
  49 standalone schema tests with1 explicit standalone-RLS skip,36 synthetic
  runner interoperability checks, vet and owned cleanup. Its561 frozen source
  identities were preserved; one later backend aggregation-bound edit is
  explicitly listed by the [independent verifier](../../artifacts/verification/topology-recovery-governance-20261117/sql004-independent-summary.json).
  Database-owned source hashes still match; this attempt is not represented as
  exact current shared-source evidence.
- [sql005](../../artifacts/verification/topology-recovery-governance-20261117/sql005/lab.json):
  PASSED the same162 SQL races,8 encrypted logical restore events,49 standalone
  checks/1 explicit standalone-RLS skip,36 fixture checks, vet and cleanup after
  freezing final shared sources. The
  [independent current verifier](../../artifacts/verification/topology-recovery-governance-20261117/sql005-independent-summary.json)
  recomputed561 source identities and13 artifact hashes, parsed the actual
  execution/skip counts, and found zero owned or shared current-source deltas.

The SQL matrix covers newer revocation, complete older proposal/approval/revocation
chains, new governed profiles on existing dependencies,21 negative cohorts,
inactive retained actors, exact connector originals/version/clock, normal topology
fences, forged runtime context, actual concurrent retry, post-merge failure atomicity
and full migration replay. The principal engineer's independently pinned original
snapshots additionally prove unsorted no-op preservation, exact unknown JSON/column
retention and refusal of fabricated counts or unrelated content changes.

The standalone test executes030→031→032 and replays both migrations, retaining
preexisting connector/asset rows and rejecting ledger gaps hidden by count/max.
The positive current evidence fixture was regenerated by the actual
TestMonitoringLoopEvidenceFixtureInteroperability Go writer at schema32. Historical
and negative fixtures were preserved. Initial regeneration/default-/tmp checks
failed because /tmp was full; rerunning with the documented TMPDIR=/var/tmp passed
the writer and37 upgrade/runner tests. Those failures were not reported as passes.

Full independently signed newer-profile physical restore/CLI/fresh-review
qualification is separate principal-engineer integration evidence. SQL fixtures
and logical restores do not prove that operational signing custody, HA, installed
failure domains, RPO/RTO or a normal recovery release are qualified.

## Migration and continuation

Apply032 through the existing migration command with the trusted migration role;
reapply runtime grants with it. Existing operational rows are preserved. Prepare
a verified backup and its matching release/configuration before deploying an
upgrade. Do not downgrade a schema32 database to a schema31 application or drop
retained profiles/history to bypass recovery blockers. A rollback uses an isolated
verified pre-upgrade backup with the matching release, or a compatible reviewed
release retaining schema32. Production deployment and destructive execution were
not performed.

Next action: complete the principal engineer's actual signed newer-revocation
physical restore/CLI/review evidence,
then reconcile the existing tracker and handoff with those bounded results.
