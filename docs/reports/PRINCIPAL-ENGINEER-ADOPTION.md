# Principal engineering guidance adoption

Date: 14 November 2026. Task: **ENG-001**. Baseline HEAD: `2858aeb`, with existing uncommitted application work. Scope: repository guidance, product-policy reconciliation and continuity documents. This is a bounded source/document review, not the comprehensive production audit described as a future task in the charter.

## Result and rationale

- Added root [AGENTS.md](../../AGENTS.md) with practical instructions, current-task scope, one primary agent, preservation of user work, actual architecture, verification commands, evidence fields and approval boundaries.
- Added the [Principal Engineer charter](../PRINCIPAL-ENGINEER-SPEC.md), retaining the supplied mission, 43-capability responsibility map, cross-module workflow, security, recovery, data integrity and evidence requirements. It uses the actual React frontend and proportionate planning/documentation.
- Added a [project-status index](../PROJECT-STATUS.md) pointing to existing authoritative records instead of parallel task/architecture files.
- Accepted [ADR-011](../ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance): the product is strictly AI-free, including local/optional features. F-030/B-39/AUT-011/AUT-012 are retired from implementation while their historical IDs/catalogue records remain. F-029/B-38 deterministic approved automation stays in scope; AC-44 keeps approval/isolation/evidence/rollback acceptance.
- Updated active requirements, roadmaps, stack, blueprint, threat model, acceptance and task records. Added supersession notes to historical audits/recommendations without rewriting their findings. Generated feature-register formats and contents are unchanged.

## Inspected evidence and open issues

`frontend/package.json` declares React 19.2/TypeScript/Vite; `backend/go.mod` declares Go/pgx/OIDC dependencies. `Makefile` and package scripts supply the documented check commands. Existing log documentation/source identifies the journal/VictoriaLogs path; Telegraf/VictoriaMetrics remain the metrics direction. No framework migration is justified by charter adoption.

The repository already has `task.md`, `MISSING_FEATURE_TASKS.md`, architecture/decision/security/API documentation, detailed log ledgers and a generated 309-feature inventory. Introducing competing authoritative files would worsen drift. New task entries separate implementation, verification, qualification and blockers while legacy catalogue/checkbox contracts retain their existing meanings.

Source inspection found migration files through 024. Older general summaries describe schema 021 and log documents describe 023; historical catalogue counts also differ across summaries. This review does not establish applied database schema or prove the older recovery blocker is still present. Next authorized audit work must inspect current migration/runtime/recovery contracts and reconcile affected feature rows against recent source increments.

Other work changed backend, frontend, tooling and OpenAPI files during adoption. Those changes were preserved and are outside this task's verification. This task introduced no application code, dependencies, migrations, runtime settings, deployed infrastructure or generated-catalogue schema changes.

## Verification record

Executed documentation checks passed:

| Check | Executed command and result |
| --- | --- |
| Scoped link/anchor, command and policy review | `python3 /tmp/aether-guidance-check.py` — exit 0; initial pass checked 21 documents, 94 added local links/anchors, 10 command declarations, independent task fields, AI retirement references and unchanged catalogue files |
| Feature catalogue generation | `python3 scripts/generate-feature-register.py --check` — exit 0; checked all 309 feature rows and preserved 45 requirement/44 acceptance references without writing generated files |
| Whitespace | The scoped checker executed `git diff --check --` with the 21 documentation paths — exit 0 |
| Diff/source review | Reviewed changed documentation, manifests, Makefile and existing records; root `AGENTS.md` remains below the default 32 KiB instruction limit |

The read-only scoped checker is a temporary validation script, not a committed application test. It checks added link targets/anchors rather than certifying every pre-existing link in the repository. Command declarations were checked against manifests/paths/targets; application commands were not executed. Final file identities and check results are retained at `artifacts/verification/principal-guidance-adoption.json`.

Application test suites, browser/installed loops, migrations, recovery, HA, load and production acceptance are not part of this documentation-only verification. No product/release gate closes. Historical test results retain their original scope.

## Next action

ENG-001 is complete within its documentation scope. A future user-authorized audit/roadmap run should compare current migration/runtime/recovery compatibility and recent log/flow increments with older status/audit/catalogue records, record proven mismatches and choose the highest-priority executable fix. Preserve ongoing uncommitted work throughout.
