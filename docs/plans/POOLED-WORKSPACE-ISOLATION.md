# Concurrent pooled workspace isolation

SEC-002 / AC-02 bounded verification unit, 17 November 2026. Owner:
user-authorized database subagent; primary engineer owns integration/global
records. Keep the previously frozen startup-admission implementation and test
identities unchanged. No production source, database grants, schema, service,
credential or operational infrastructure changes are selected.

Existing coverage includes single-connection raw transaction scope reset,
standalone/live psql RLS and relationship constraints, and domain-specific pgx
rollback tests. It does not exercise simultaneous generic `Store.With` callbacks,
actual same-workspace cursor blocking versus independent-workspace progress,
concurrent pool reuse with overlapping object identities, or post-cancellation
connection replacement/scope reset.

Add only a separate real PostgreSQL component test, using generated database/role
names, current schema030 migrations/grants and startup-admitted restricted roles.
The explicit dedicated lab creates a fresh loopback PostgreSQL17.12 cluster.
Every connection and database/role cleanup is owned. Synthetic membership context
is labeled test input; this does not qualify HTTP authentication/RBAC or every
background worker.

Acceptance:

- Hold a real first-workspace transaction after asset/audit/cursor writes. Observe
  a second same-workspace transaction blocked by its PostgreSQL backend PID.
  Commit another workspace while the first remains held; release and verify
  serial versions, counts, audit and cursor history.
- Run six concurrent workers over three workspaces through a bounded three-
  connection pool. Shared object UUID/name/IP values must retain workspace-
  specific data in both domain and raw RLS reads. Verify all72 increments and
  matching domain versions/audit/change/cursor counts, actual cross-workspace
  physical connection reuse and clean scope/zero scoped rows on all idle slots.
- Through a single-connection pool, write domain/audit/cursor state then return
  callback error, SQL error, stale-version conflict or cancellation. Verify exact
  persisted pre/post state, actual error identity and next-workspace success.
  Normal rollback must reuse the same physical connection; cancellation may
  discard it and must leave replacement scope clean.
- Invalid, absent or mismatched workspace contexts must never invoke the domain
  callback. Raw SQL without scope or bound to another workspace must hide reads/
  updates and reject inserts with42501. Foreign connector relationships must
  fail23503 and roll back preceding asset/audit/cursor writes.

Run frozen real PostgreSQL tests under `-race -count=3`, reject all skips/failures,
run frozen platform vet and independently verify source archives/artifacts/
executed names/cleanup. Keep failures and exact outcomes. Coordinate any discovered
production defect with the primary engineer before source edits. Report scoped
results separately; full SEC-002/AC-02/worker/production gates stay open.

No migration or data rollback is necessary. The change adds verification only;
removing its test does not change runtime behavior and loses coverage.

[Executed bounded evidence](../reports/POOLED-WORKSPACE-ISOLATION.md): frozen
installed001 passes27 race events/zero skips over three repetitions, platform
vet and owned cleanup. Independent verification checks534 sources/nine artifacts
and unchanged first startup-admission inputs. No production defect was found.
