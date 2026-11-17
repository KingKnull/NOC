# Concurrent pooled workspace isolation — 17 November 2026

SEC-002 / AC-02 bounded verification unit owned by the user-authorized database
subagent. Implementation: `IMPLEMENTED` for new coverage; runtime behavior is
unchanged. Verification: `PASSED` for frozen PG17.12/schema030 concurrent
`Store.With`, pooled reuse, rollback/reset and RLS component. Qualification:
`PILOT_VALIDATED` for this bounded same-host component; full SEC-002/AC-02,
all workers, installed estate and production stay `UNQUALIFIED`. Blocker: `NONE`.

The source review found single-connection raw transaction scope-reset coverage,
standalone/live psql RLS and relationship checks, and several domain-specific pgx
rollback cases. It did not find generic simultaneous `Store.With` callbacks,
actual cursor-lock independence between workspaces, concurrent multi-connection
scope reuse, or canceled callback rollback followed by clean replacement access.

[`pooled_workspace_isolation_live_test.go`](../../backend/internal/platform/pooled_workspace_isolation_live_test.go)
adds separate current-schema database/role fixtures and exercises real production
`Store.With`, `Tx.Get`, `Tx.Put`, audit and change methods. All workspaces contain
the same asset UUID/name/IP with different workspace-specific data. Every runtime
pool uses the existing grants and passes existing startup admission. Membership
context is explicitly synthetic component input; this does not qualify HTTP
authentication/RBAC or claim a runtime role cannot manually change its GUC.

## Executed behavior

| Case | Actual assertions |
| --- | --- |
| Held cursor and independent scope | Hold first workspace after asset/audit/cursor writes; observe second same-workspace transaction blocked via `pg_blocking_pids`; another workspace commits on a different physical connection before release; queued transaction then commits the next correct version. |
| Concurrent reuse | Six workers perform72 successful increments over three workspaces through three physical connections. Raw RLS reads without explicit workspace predicates see only the intended row. Each workspace ends with value24/version25 and24 audit/change records/cursor increments. All three physical connections serve multiple workspace scopes. |
| Rollback and next scope | After actual asset/audit/cursor writes, callback error, PostgreSQL22012, stale-version conflict and context cancellation retain the exact original persisted state and return the correct error. Another workspace commits after each failure. Ordinary rollback reuses the same physical connection; canceled rollback may discard it and its replacement must be clean. |
| Denials and relationships | Invalid, absent or mismatched workspace contexts never invoke the callback. Unbound/foreign raw SQL reads/updates expose/change zero rows; inserts fail42501. A foreign-workspace connector FK fails23503 and rolls back preceding asset/audit/cursor writes. |
| All idle pool slots | Acquire every configured connection and verify absent workspace GUC and zero asset/audit/change rows after successful and failed transactions. |

No leak or production correctness defect was reproduced; no production code fix
was required. The already qualified startup-admission files and `store.go` retain
their original identities.

## Commands and retained evidence

```bash
python3 artifacts/verification/pooled-workspace-isolation-20261117/run-lab.py --run --evidence artifacts/verification/pooled-workspace-isolation-20261117/installed001
python3 artifacts/verification/pooled-workspace-isolation-20261117/verify-evidence.py
git diff --check -- backend/internal/platform/pooled_workspace_isolation_live_test.go docs/plans/POOLED-WORKSPACE-ISOLATION.md
```

Frozen `go test -race ./internal/platform -run '^TestPooledWorkspaceIsolationLive$'
-count=3 -json -timeout=3m` exits0: nine required named tests/subtests repeated
three times,27 pass events, zero failures/skips. Every repetition reports three
physical connections and three connections reused across workspace scopes;
216 workload increments commit in total. The separate barrier and rollback cases
add their own verified writes;216 is the concurrent workload count only.
Frozen `go vet ./internal/platform` exits0. Runner exit0, SCRAM PostgreSQL17.12
startup, owned process shutdown, generated database/role cleanup and private
temporary cluster removal all succeed. No operational database/service is used.

The independent verifier exits0, validating534 archived source identities, nine
retained artifact hashes/lengths,27 executed pass events, exact test-name
repetition counts, workload observations, command exits and cleanup. Current
source matches all frozen inputs at verification. It separately confirms the
first startup-admission source identities remain unchanged:

| Source | SHA-256 |
| --- | --- |
| `database.go` | `ccad54d1bbafd15f7bebc9bd1cdb42539a4bca1828131d459d21c3976790881a` |
| `runtime_database_admission_test.go` | `648cdac77a32c6c2a688736c5b1d63e220be73c2e4135bfc84835f221867d483` |
| `pooled_workspace_isolation_live_test.go` | `f164ee7999d72cc1aad1cfa0982b1b6769ed2c34477aed1f817205aa368b1cff` |
| `store.go` | `6b3565bc08c50a337655da647f40f45305bf18a372beed58e160adc65961250d` |

[`summary.json`](../../artifacts/verification/pooled-workspace-isolation-20261117/summary.json)
and installed001 retain frozen sources, exact command outcomes and runtime/test
logs. The preliminary unconfigured Go invocation compiled successfully but
skipped the actual test; it is not counted as database verification. All qualified
results above come from the configured real PostgreSQL run. The diff and local
documentation link checks pass. First startup-admission installed001–004 remain
separate, retained evidence.

## Compatibility, limits and next action

No production source, migration, schema/grant, credential, API/frontend,
dependency or operational process change. This adds tests and evidence only.
No data rollback is necessary. Full identity/RBAC, every worker/lease, pooled
failover, network ambiguity during COMMIT, crash recovery, capacity and production
estate qualification are not exercised by these cases.

Next executable action: primary engineer integrates this separate verification
with the completed frontend/backend/startup-admission work and current recovery
fixes, records actual combined checks, and continues the existing acceptance
register without closing full SEC-002/AC-02 or production gates.
