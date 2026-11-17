# Signed topology profile recovery integration

17 November 2026; NET-TOPOLOGY-002, AETHER-PRINCIPAL-001 with user-authorized
backend/database/frontend ownership under [ADR-037](../decisions/TOPOLOGY_PROFILE_RECOVERY.md).

Implementation is IMPLEMENTED for the bounded current-profile recovery extension.
Verification is PASSED for the declared component/SQL/API/browser/physical scope;
qualification is UNQUALIFIED for commissioned recovery, native devices and production.
No production migration, deployment, source credential/device change, new store,
AI feature or normal-operation release occurred. Existing dirty work and031 remain.

Checkpoint payload2 records the complete bounded sorted connector/profile census,
including empty arrays, current source/site/state and full immutable definitions/
legal histories. Strict schema1 decoding and independently retained legacy
signatures preserve historical canonical bytes. Current actor identities and
observer bindings are checked; deactivated historical authors do not regain access.
Same-version differences, newer targets, omitted history/profiles/dependencies or
changed definitions fail closed. Migration032 merges only exact valid profile
extensions with predictable version/update-clock fields inside the existing
quarantined evidence/audit transaction. A later failure rolls that phase back.

The physical original comparator computes expected full connector rows and import
counts from actual pinned originals, including unknown columns/JSON. Sorting alone
does not mutate an original array. Complete raw topology tables retain exact hashes.
Current profile governance, original preservation and independently latest custody
remain distinct facts. Protected CLI flags and signature domains stay compatible;
there is no runtime recovery UI consumer. Existing React topology contracts remain
integrated with the current backend. OpenAPI now describes payload1/2 explicitly.

## Executed evidence

| Scope | Actual result and retained evidence |
| --- | --- |
| Backend owned formats/API/planner/current validation |126 component race events/14 explicit infrastructure skips,6 final capture race events/zero skips,scoped vet;[backend summary](../../artifacts/verification/topology-profile-recovery-backend-20261117/summary.json) |
| Restricted/owner SQL,rollback/concurrency/original overlay,upgrade/restore |162 actual race events/zero Go skips,8 encrypted logical-restore events,49 standalone checks/one RLS skip,36 fixture checks,vet and cleanup;[database report](TOPOLOGY-RECOVERY-DATABASE.md) |
| Actual frozen schema032 PostgreSQL/HTTPS/React normal and race |Each7 browser phases/22 API reads,zero page/blocked/API/axe errors;1,441 inputs/44 new build files/33 artifact hashes/zero deltas; signed capture and quarantine denial;[browser evidence](../../artifacts/verification/topology-profile-recovery-ui-20261117/REPORT.md) |
| Root full backend and Python |2664 Go pass events/90 declared skips,full vet;443 Python tests/134 explicit skips;[commands/source agreement](../../artifacts/verification/topology-profile-recovery-20261117/root-regressions001.json) |
| Generated API contract |Current generator and27 API/generator regressions pass;8 actual signed current payloads/one retained signed legacy satisfy schemas and3 malformed missing/null/legacy-field representations are refused;[commands](../../artifacts/verification/topology-profile-recovery-20261117/openapi-checks001.json),[payload validation](../../artifacts/verification/topology-profile-recovery-20261117/openapi-physical-payload-validation.json) |
| Encrypted physical/WAL four-target CLI and signed later-profile review |8 physical race pass events/zero skips,45 transaction events,943.53s,all80 tables/two workspaces on four target pairs;actual later revocation,stable retry,partial failure/resume,tamper denials,fresh original/reference review and cleanup pass;independent574 source/501 artifact/34 signature/16 prefix checks/zero deltas;[verified aggregate](../../artifacts/verification/topology-profile-recovery-20261117/physical001-independent-summary.json) |

Database failures sql001 (SQL_ASCII identity-escape helper),sql002 (fixture compile),
sql003 (root PostgreSQL output-alias ordering) remain retained. The helpers were
corrected without relaxing hash,signature,normal-state,permissions or original-row
requirements. Positive current32 fixtures were generated with the actual Go writer;
historical negatives were preserved. /tmp ENOSPC attempts remain failed; owned
private /var/tmp scratch avoids deleting unrelated files. No skipped test is passed.
The optional schema validator was initially absent;jsonschema4.23.0 was installed
only in owned private scratch for verification,then all9 signed payloads and3
negative representations passed. No repository or product dependency was added.

## Remaining work

Physical001 completed with runner0 and outer `setsid --wait` exit0, owned cleanup
and independently verified final sources. The physical fixture uses an explicitly
synthetic signed later revocation over actual retained originals; it tests the
algorithm and signatures, not latest external source custody. Complete newer
physical hold/ledger/multistore recovery, independent custody/host/key loss,
HA/fencing/capacity/RPO/RTO, native LLDP/CDP acquisition and estate/operator/security
qualification remain open. [Handoff](../../planning/CODEX_HANDOFF.md) retains the
next execution and owned handles. No whole catalogue capability or release gate
is completed by these bounded results.
