# Runtime database startup admission — 17 November 2026

SEC-002 bounded security correction owned by the user-authorized database
subagent, integrated by AETHER-PRINCIPAL-001. Implementation: `IMPLEMENTED`.
Verification: `PASSED` for frozen local PostgreSQL17.12/schema030 component
admission and physical pooled connection scope reset. Qualification:
`PILOT_VALIDATED` for that bounded same-host component; full SEC-002, concurrent
workers, installed estate and production remain `UNQUALIFIED`. Blocker: `NONE`.

The former startup check inspected superuser/BYPASSRLS membership and only the
`assets` table owner. It could admit a login with role administration, replication,
schema writes, another operational object's ownership or predefined host-file/
program/global-write grants. A privileged authenticated identity could also be
hidden behind startup `SET ROLE`. Developer runtime startup did not execute the
production role check.

[`database.go`](../../backend/internal/platform/database.go) now performs the same
read-only admission in ordinary and developer runtime startup before schema
readiness and closes refused pools. It checks both `session_user` and
`current_user`, recursively follows membership SET/ADMIN options, and evaluates
inherited object authority. It refuses SUPERUSER, BYPASSRLS, CREATEDB, CREATEROLE
and REPLICATION; current database/public-schema ownership or public-schema CREATE;
public relation, function, enum and domain ownership; and inherited or assumable
`pg_execute_server_program`, `pg_read_server_files`, `pg_write_server_files` and
`pg_write_all_data` authority. Inaccessible owner membership and inherited
noninherited role attributes remain permitted. Existing runtime application
grants remain supported.

[`runtime_database_admission_test.go`](../../backend/internal/platform/runtime_database_admission_test.go)
creates a separate database and generated roles on a dedicated test cluster. It
checks direct/multi-hop/SET/ADMIN attributes; inaccessible/inherited/SET ownership;
database/schema/function/type authority; schema CREATE; predefined roles;
startup-role masking; developer startup; pool closure; and two workspace scopes
followed by absent context on one reused physical PostgreSQL connection. The
developer test refuses to mutate an existing, non-test-owned `noc_runtime` role.

## Executed verification

```bash
python3 artifacts/verification/runtime-role-admission-20261117/run-lab.py --run --evidence artifacts/verification/runtime-role-admission-20261117/installed004
python3 artifacts/verification/runtime-role-admission-20261117/verify-evidence.py
git diff --check -- backend/internal/platform/database.go backend/internal/platform/runtime_database_admission_test.go docs/plans/RUNTIME-DATABASE-ADMISSION.md
```

The frozen runner uses Go1.26.10, SCRAM authentication, a new loopback-only
PostgreSQL17.12 cluster, current schema030 migrations and a restricted runtime
login. `go test -race ./internal/platform -run '^TestRuntime' -count=1 -json
-timeout=3m` passes27 test events:24 admission subtests, their parent, and two
existing schema-readiness tests. No failures or skips. Frozen
`go vet ./internal/platform` exits0. Owned PostgreSQL shutdown and temporary
cluster removal complete successfully; no operational application database or
process is selected. The diff check exits0.

The independent verifier exits0 and checks533 archived source identities, nine
retained artifact hashes/lengths, all required executed test names, runner command
exits and cleanup. The two owned source hashes match current files:

| Source | SHA-256 |
| --- | --- |
| `database.go` | `ccad54d1bbafd15f7bebc9bd1cdb42539a4bca1828131d459d21c3976790881a` |
| `runtime_database_admission_test.go` | `648cdac77a32c6c2a688736c5b1d63e220be73c2e4135bfc84835f221867d483` |

[`summary.json`](../../artifacts/verification/runtime-role-admission-20261117/summary.json)
retains exact identities, outcomes and later unowned source deltas. Backend
subagent changes to `server.go` and `operational_stream_test.go` after the frozen
snapshot require their own integration evidence; they do not change these owned
database inputs.

Installed001 remains `FAILED`: libpq startup options encoded a space as `+`,
which pgx preserved, producing PostgreSQL's `unrecognized configuration parameter
"+role"` instead of executing the intended admission test. The fixture now uses
percent-encoded spaces; production validation was not weakened. Installed002
passes20 events for the earlier scope. Installed003 passes27 events but predates
the guard against non-test-owned developer roles. Installed004 supersedes those
successful runs for current owned sources; all earlier evidence is retained.

## Compatibility, recovery and limits

No migration, runtime grant, database value, API, frontend, storage or dependency
change. Elevated runtime credentials are now refused; separately approved
operator role/grant correction is required rather than automatic privilege repair.
Code rollback restores former admission behavior and reopens the gap; keep
restricted runtime credentials. The check protects startup admission and does
not prevent trusted administrators changing roles after startup or compromise
of a running process. This does not qualify every PostgreSQL privilege, full
concurrent-worker/pool isolation, HA, capacity, full recovery or production.

Next executable action: integrate frontend/backend/database changes and run
combined relevant regressions. Continue broader runtime/pool/concurrent-worker
qualification from the existing SEC-002 acceptance contract; do not close the
feature or release gates based on this component.
