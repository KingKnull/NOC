# Current CLI and database recovery qualification — 15 November 2026

The authorized full roadmap remains active. This increment independently verifies
the concurrently implemented current-schema CLI fixtures and executes genuine
PostgreSQL17 archive/encryption/restore plus non-native SQL isolation checks.
It preserves the Sentinel owner, native source, operational processes and stores.
No migration, runtime endpoint, production deployment or credential change occurs.

Implementation: `IMPLEMENTED` for the pilot runner repairs below.
Verification: `PASSED` for four current CLI smokes, four helper tests and the
declared database-only lab; `PARTIAL` for the broader recovery objective because
the full platform attempt failed and the excluded workflows remain unexecuted.
Qualification: `PILOT_VALIDATED` for this disposable database boundary;
`UNQUALIFIED` for full installed recovery, identity, estate and G0–G6 acceptance.
Blocker: `NONE` for independent development. The shared platform test build at
capture failed on a concurrent native edit; no native code was repaired here.

## Source and implementation

ROADMAP-RECHECK-001 identified stale schema21 smoke fixtures. The original four
HEAD scripts fail against the isolated current `nocctl` binary with invalid
installation/backup-source errors. Exact originals and failures are retained in
[baseline003](../../artifacts/verification/roadmap-recovery-cli-20261115/baseline-003.json).
Two earlier diagnostic wrappers failed before establishing that baseline
(undefined wrapper variable, then missing import after concurrent fixture edits);
they remain harness failures, not schema reproductions.

The independent smoke repair now uses `smoke_support.py`, the declared current
schema030 and complete source migration set, plus `NOC_SMOKE_CLI` for an isolated
binary. Its historical/future-schema, separate signatures, origin bindings,
tampering, private keys, duplicate fields and publication denials all pass in
[the settled CLI run](../../artifacts/verification/roadmap-recovery-cli-20261115/current-002.json).
These synthetic signatures do not establish real archive contents or custody.

This increment updates [the existing pilot runner](../../scripts/qualify-pilot-components.py):

- `--suite recovery-database` executes recovery/dbschema tests and the real
  backup test, then non-native SQL isolation/recovery cases. Excluded Go
  workflows and SQL case IDs are explicit in evidence. Original `recovery`,
  `operations` and `all` scopes retain their complete selections.
- `--race` enables race checks for the chosen Go boundary. `GOCACHE` is honored;
  otherwise the runner uses an owned temporary cache. The lab listens only on
  literal loopback TCP, avoiding unnecessary long-path Unix sockets.
- Raw Go/SQL results and startup failures are retained privately at mode0600,
  with hashes and byte counts in the public summary. Existing evidence and
  diagnostic files cannot be overwritten.

## Executed checks and failures

The isolated CLI build used Go1.26.10/Linux amd64, the unchanged recovery source
and a separate `.cache/roadmap-recovery-nocctl`; the installed binaries were not
replaced. An initial build invocation used a nonexistent scratch directory and
failed before compilation; the corrected build exited0.

All four settled smokes exit0 with28 check groups, unchanged script identities
during each run and the same isolated CLI hash. The helper suite passes4 tests,
including incomplete/ambiguous declarations, missing/duplicate/future migrations
and unusable executable paths. Outputs and source identities are retained.

The original full lab attempt failed PostgreSQL startup with a deep workspace
scratch path; its log was not retained by the old runner, so the130-byte socket
path is supporting evidence rather than a captured server diagnostic. Retry in
`/var/tmp` executed genuine encrypted backup recovery successfully but the shared
platform test package failed compilation on a concurrent native edit. The generic
SQL suite passed47 cases and errored on one native-specific case whose supporting
fixture source was outside this frozen lab. Neither attempt qualifies its full
scope. [Attempt001](../../artifacts/verification/roadmap-recovery-cli-20261115/pilot-recovery-001.json)
and [attempt002](../../artifacts/verification/roadmap-recovery-cli-20261115/pilot-recovery-002.json)
remain failed; private diagnostics preserve actual output.

A declared database-only runner overlay then passed129 Go test/subtest race
events and47 actual SQL cases, zero skips/failures. The overlay and its limitations
are preserved in [attempt003](../../artifacts/verification/roadmap-recovery-cli-20261115/pilot-recovery-database-003.json).
After the canonical runner repair, the exact current runner was copied into the
same frozen source tree and independently rerun: [attempt004](../../artifacts/verification/roadmap-recovery-cli-20261115/pilot-recovery-database-004.json)
passes129 race events and47 SQL cases, zero skips/failures. No overlay applies to
this final run. It excludes three platform recovery workflows, five operator
workflows and one native SQL case; this does not turn attempt002 into a pass.

The final run covers actual exported-snapshot archive/restore, genuine GnuPG
encryption with an independently copied storage key, complete migration-ledger
rejection, restored-content tampering, admission/series/log-source integrity,
SQL quarantine/rollback, retained-row evidence, forced workspace policies and
RLS default-deny/reopen behavior. Its current-schema backup includes existing
database history; native process/endpoint/identity behavior is not qualified.

The final frozen source remains stable during execution. All65 exercised
recovery/dbschema/evidence/database/module/SQL-test/runner identities match the
current worktree at validation. Fourteen other captured backend inputs changed
independently; no full final-tree qualification is claimed.
[Source and cleanup validation](../../artifacts/verification/roadmap-recovery-cli-20261115/database-final-validation.json)
confirms diagnostic hashes/mode0600, clean runner exits and no remaining owned
pilot PostgreSQL process. Disposable databases and roles disappeared with their
stopped temporary clusters. Operational PostgreSQL and collector processes were
not changed.

## Reproduction and next work

Use an ordinary user with PostgreSQL17 tools, Go1.26, GnuPG and OpenSSL. Select
short disk-backed scratch (here `/var/tmp`; `/tmp` was full) and an explicit Go
cache. The command creates and stops its own cluster, never migrates an installed
database, and requires a fresh evidence path:

```bash
TMPDIR=/var/tmp GOCACHE="$PWD/.cache/go-build" \
  NOC_GO=/path/to/go1.26/bin/go NOC_PG_BIN=/usr/lib/postgresql/17/bin \
  python3 scripts/qualify-pilot-components.py --run \
  --suite recovery-database --race --evidence /path/to/new-evidence.json
```

The final evidence binds the retained frozen-source invocation, not an assertion
that every concurrent working-tree file was tested. The aggregate manifest links
the exact command, source versions, successes and failures.

Next: after the owner resolves the shared compile failure, run the unchanged
full platform recovery/installation/current-content scenarios and installed
session/OIDC/browser checks. Execute the repaired monitoring-loop lab with
explicit disposable VictoriaMetrics/Telegraf settings. Organizational estate,
recipients/operators, coordinated originals/keys/SQL/metric/log-store restore,
HA/PITR/offline release and every remaining capability gate remain required.
