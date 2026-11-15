# Exact incident priority validation

15 November 2026. ENG-002 / INC-PRIORITY-VALIDATION.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the declared frozen
source checks below. Qualification: `UNQUALIFIED` for installed/production use.
Blocker: `NONE` for this bounded correction. The complete platform remains
`IN_PROGRESS / UNQUALIFIED`.

## Behavior and acceptance

Manual incident creation, incident-template creation and incident queue/shared
view validation used substring matching against a space-separated priority list.
The retained baseline reproduces HTTP 201 for priority `P1 P2` on incident and
template creation and HTTP 200 on the corresponding queue filter.

All three paths now share exact membership validation for `P1`, `P2`, `P3`,
and `P4`. Creation rejects multi-value, unknown, whitespace-decorated, lowercase,
empty and non-string input with HTTP 400. Queue and shared-view validation reject
invalid priorities. Existing omitted-priority queue filters remain supported.

The regression verifies all four accepted creation values and verifies rejected
requests leave incident/template rows, audit records and UI changes unchanged.
Existing independently reviewed template application, idempotency, major incident
ownership/closure, response scope, optimistic versions and service priority
approval/expiry/revocation checks also pass.

The fix uses the existing authentication, workspace/site authorization and
transaction boundaries. No migration, dependency, API route or production
operation was introduced. Historical records remain retained; malformed legacy
priorities are not silently rewritten. The console already offers single
priority values, so this correction changes backend validation only.

## Executed verification

[Source-bound result](../../artifacts/verification/incident-priority-verification-001.json)
retains exact commands, exits and log hashes, a source manifest of 806 files and
archive, and the unchanged-source comparison. The frozen copy uses Go 1.26.10
and the existing repository Go cache with private workspace scratch storage.
Every captured backend/source file still matched the shared worktree at run end.

From the frozen `backend/` directory:

```bash
go test -race ./internal/platform -run '^Test(IncidentPriority|OperatorIncidentTemplate|OperatorQueueRefinements|HTTPFailureToIncident|OptimisticVersion|ServicePriority|MajorIncident|Mutation|SharedView|IncidentTasks|ResponseContext)' -count=1 -timeout=120s -json
go vet ./internal/platform
go build -o <owned-snapshot>/noc-api ./cmd/noc-api
```

All three commands exit 0. Race execution contains 22 passing test/subtest events,
zero failures and zero skips. New HTTP checks use authenticated in-memory
fixtures. The response-context SQL regression uses actual isolated PostgreSQL 17
standalone execution with fixture tables; it does not qualify the live pgx/RLS
incident mutation path. No browser, installed incident pilot or full-backend
suite was executed for this correction. Earlier full-suite failure records keep
their existing status.

The first retained baseline failed because the new test used the SQL table name
`audit_records` with the generic memory table API. The corrected baseline then
reproduced all three product failures. Both logs and their hashes remain in the
result record; neither failure is represented as passing verification.

## Continuation

This closes the bounded INC-PRIORITY-VALIDATION follow-up recorded after the FIM
incident work. Continue [SEN-STORAGE-003](../plans/SENTINEL-CAPACITY-ACCOUNTING.md)
recovery/enrolled qualification and the [full platform plan](../plans/FULL-PLATFORM-BUILD.md).
Signed releases, representative fleet/resources, deterministic event coverage,
coordinated actual store/key recovery and production acceptance remain open.
