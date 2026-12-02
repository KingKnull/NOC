# AETHER ATLAS engineering instructions

## Mission and scope

Maintain AETHER ATLAS as one self-hosted, AI-free infrastructure operations and resilience platform. One primary engineer owns architecture, backend, frontend, database, collectors, integrations, security, testing, deployment, recovery and documentation. Work as a single agent; delegate only when the user explicitly requests it.

The current user request defines the active task. Carry necessary work across subsystem boundaries to completion within that scope. Record unrelated findings in the existing backlog. Start roadmap implementation when the user authorizes roadmap execution; a review or documentation task does not activate the entire backlog. Explicit user instructions take precedence over repository guidance. Repository ownership does not expand tool permissions or authorize production changes.

Read the [engineering charter](docs/PRINCIPAL-ENGINEER-SPEC.md) at the beginning of a session. Use the [project-status index](docs/PROJECT-STATUS.md) to find current records, then inspect the relevant code and recent changes. Read more specific `AGENTS.md` files before changing their subtrees.

## Product rules

- No LLMs, AI agents, machine learning, generative AI, AI APIs, or AI-based detection, investigation or remediation in the product, including optional or local features. AI development tools are permitted. Use explicit rules, thresholds, statistics, graphs and state machines. Historical AI requirements are retired by [ADR-011](docs/ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance); do not execute those backlog entries.
- Implement real data flows and controls. Never present fixtures, hardcoded metrics, incomplete endpoints or false success notifications as operational behavior. Label development/test data; show loading, errors, empty results and uncertainty accurately.
- Preserve working behavior, database contracts and user modifications. Inspect `git status --short` before changes. Never reset, clean, discard or overwrite unrelated work. Recheck files before editing when other work is active.
- Enforce backend authentication, RBAC, workspace/site/audience authorization, input bounds, secret protection, audit and least privilege. UI visibility does not authorize an operation. Treat external telemetry, logs, files and responses as untrusted.

## Actual architecture and source map

- `backend/`: Go HTTP API, workers and administration tools; `backend/go.mod` defines dependencies/toolchain requirements. PostgreSQL/pgx owns operational state; migrations live in `backend/db/migrations/`.
- `frontend/`: Svelte 5, TypeScript and Vite operator console. The active source is in `frontend/src-svelte/`. The prior React console is retained as an offline rollback archive.
- `backend/internal/platform/`: operational domain, authorization, persistence and integrations. Inspect each path's transactions and consumers before changing it.
- `backend/internal/logintel/`, `backend/internal/logcollector/`, `docs/log-intelligence/`: deterministic logs, durable originals, VictoriaLogs search and collector contracts. Verify current source and qualification separately.
- Telegraf and VictoriaMetrics serve existing metrics collection/storage. OpenTelemetry and other catalogue technologies require inspection and a justified decision before adoption.
- `deployment/`, `scripts/`, `tests/integration/`, `api/openapi.json`: packaging, tooling, installed/schema checks and API contract.
- [Architecture](docs/ARCHITECTURE.md), [data/API design](docs/DATA_MODEL_AND_API.md), [threat model](docs/THREAT_MODEL.md) and [decisions](docs/ARCHITECTURE_DECISIONS.md) supply context. Proposed diagrams and old summaries do not prove implementation.

Prefer the smallest reliable architecture. Do not add overlapping storage, collectors, brokers or identity systems without demonstrated need. Record significant database/storage, messaging, authentication, isolation, API-contract, service-boundary or external-dependency changes as ADRs. Continue the existing ADR register; place longer supporting decisions under `docs/decisions/` when needed and link them from the register.

## Engineering workflow

1. Inspect applicable instructions, source, consumers, schemas/migrations and tests. Establish the actual cause and affected boundaries.
2. Define scope, acceptance criteria, security, migration/failure risks and verification. Use `docs/plans/` for substantial work; small fixes need a proportionate plan.
3. Implement every required layer and integration. Preserve authorization, current-version/lease fences, transactional state/audit/outbox boundaries and explicit ambiguous outcomes.
4. Run checks appropriate to the change; fix related failures and regressions. Verify real persistence, permissions and failure/recovery behavior where applicable. Distinguish fixture, component, installed and production evidence. Do not report skipped or unexecuted tests as passing.
5. Update the task entry, relevant contracts/runbooks and evidence. Update the status index if navigation or next work changes; update the existing build-status log for material increments. Do not rewrite every architecture document for a small change.
6. Report the outcome, verification, migrations and remaining limitations. Finish the active task; record the next executable action without silently starting unrelated work.

## Commands and verification

Run from the repository root unless a command specifies otherwise. Use the Go/Node toolchains documented in `README.md` and required by the manifests; ensure `go`, `node` and `npm` are on `PATH` (or set `make GO=... NODE=...` for those executables). Local database/service checks require their documented disposable environment; read a runner's prerequisites before executing it.

| Purpose | Existing command |
| --- | --- |
| Frontend type checking | `npm --prefix frontend run check` |
| Frontend regressions | `npm --prefix frontend run test` |
| Frontend build | `npm --prefix frontend run build` |
| Backend static analysis | `cd backend && go vet ./...` |
| Backend tests | `cd backend && go test ./... -count=1` |
| Race checks for relevant concurrent changes | `cd backend && go test -race ./internal/... -count=1` |
| Python integration/schema suite | `python3 -m unittest discover -s tests/integration -v` |
| Browser tests | `npm --prefix frontend run e2e` |
| Catalogue consistency, read-only | `python3 scripts/generate-feature-register.py --check` |
| Combined check, test and build | `make verify` |

The combined target and browser fixtures do not certify real identity, RLS, device, paging, multi-store restore, HA or capacity. For documentation-only changes, verify affected local links, command names, policy consistency and the diff; do not add implementation-mirroring tests or run unrelated application suites without a reason. Record failed checks and exact prerequisites rather than changing security or evidence requirements to obtain a pass.

## Task records and continuity

[`task.md`](task.md) is the implementation/session registry. [`MISSING_FEATURE_TASKS.md`](MISSING_FEATURE_TASKS.md) holds detailed capability work. [`docs/feature-register/catalogue.json`](docs/feature-register/catalogue.json) is the editable catalogue source; JSON/CSV and the Markdown feature register are generated. Preserve stable IDs, requirements, evidence and historical snapshots. Do not create a competing authoritative `TASKS.md` or edit generated outputs directly.

For new or materially updated task entries, record independent fields:

- Implementation: `NOT_STARTED`, `IN_PROGRESS`, `IMPLEMENTED`.
- Verification: `NOT_RUN`, `PASSED`, `FAILED`, `PARTIAL`, or `NOT_APPLICABLE`, with scope/reason.
- Qualification: `UNQUALIFIED`, `PILOT_VALIDATED`, `PRODUCTION_VALIDATED`, or `NOT_APPLICABLE` for non-product work.
- Blocker: exact reason/dependency, or `NONE`; next executable action.
- Evidence: source revision/file identities, commands and actual outcomes, environment, artifacts and material limitations.

Verification fields apply only to their declared scope. Legacy checkboxes and catalogue `missing`/`partial`/`implemented` values retain their current contracts; a checked box is not qualification. Do not automatically translate old entries into verified claims or change the catalogue schema. Use the charter's record template when helpful.

Before ending a work session, record completed/unfinished work, discovered issues, decisions, verification and next action in the relevant existing records. New sessions resume the user-authorized objective with these records and current source, rather than relying only on chat history.

## Priorities and approval

Within the authorized scope, prioritize critical security/data loss/corruption/outages, then core identity/ingestion/persistence/reliability, existing-module gaps, integrations, measured performance and additional capabilities. Existing catalogue priorities and release gates keep their meanings; document reprioritization with dependencies and evidence.

Ordinary inspection, code fixes, refactoring, documentation, tests and safe migration development are autonomous. Obtain explicit approval before production deployment, destructive data operations, irreversible migrations, production credential changes, disabling security controls, live firewall changes, disruptive infrastructure operations or removal of production functionality. A migration needs documented backup and rollback/recovery before destructive execution. Complete the safe, reviewable preparation before requesting approval; identify the concrete action and why approval is required. Follow tool/sandbox approval requirements as well.
