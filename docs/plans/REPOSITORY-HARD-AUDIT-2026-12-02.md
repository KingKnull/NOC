# Repository hard audit — 2 December 2026

## Authorized objective

Audit the current AETHER ATLAS checkout across its major subsystems and create
a Markdown report. This is inspection and verification work, not authorization
to implement the roadmap, alter services, deploy, migrate, or change credentials.
Use one engineering agent and preserve existing working-tree changes.

## Scope and acceptance

1. Pin the revision, dirty source identities, tooling, and audit environment.
2. Inspect identity/RBAC/isolation, API contracts and bounds, domain workflows,
   SQL/migrations, metrics/logs/flows, collectors/agents/network discovery,
   evidence/recovery, the active Svelte console, deployment, CI, dependencies,
   documentation, and qualification records.
3. Execute non-disruptive local compiler, test, static, build, contract and
   consistency checks where prerequisites exist. Read test-runner prerequisites;
   do not attach tests to shared or production stores. Separate skipped,
   failed, unavailable, historical, fixture and installed evidence.
4. Investigate candidate findings against their callers and existing controls.
   Record impact, severity, source location, reproducible evidence, remediation
   and acceptance criteria. State coverage limits rather than claiming every
   file or production boundary was proved safe.
5. Create `docs/reports/REPOSITORY-HARD-AUDIT-2026-12-02.md`, retain machine-readable
   results, update existing continuity records and verify the documentation diff.

## Risk controls

- Do not edit application sources, security settings, dependencies or generated
  contracts/catalogues to make audit checks pass.
- Keep secret values and private runtime files out of the report and evidence.
- Run commands using installed Go 1.26 and Node 24 toolchains with private audit
  caches/output paths when possible; record exact prerequisites and failures.
- Record concurrent source drift and restrict verification claims accordingly.
- Inspect current recovery and installed evidence; this audit does not perform
  destructive or live recovery, device scans or load tests.

## Evidence and completion

Raw command logs and source manifests reside under
`artifacts/verification/repository-hard-audit-20261202/`; the committed evidence
summary resides under `docs/reports/evidence/`. The final report is complete when
its findings, check outcomes, exclusions and next executable priorities are
reviewable, links resolve and no unrelated source changes are attributed to it.

## Completion record

The [audit report](../reports/REPOSITORY-HARD-AUDIT-2026-12-02.md) and
[portable results](../reports/evidence/repository-hard-audit-20261202.json) complete
the requested review deliverable. Nine open findings and three separately
rechecked concurrent corrections are recorded. Whole-product verification remains
PARTIAL and qualification UNQUALIFIED; no application remediation, production
operation or unrelated roadmap implementation was started. Existing task,
backlog, build-status and project-status records link this result. Raw failed,
environment-limited and successful attempts remain retained with their scopes.
