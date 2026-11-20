# DET-013 — anomaly correctness implementation

Authorized by the user's "start implementation", 20 November 2026. One agent;
existing Go/PostgreSQL/VictoriaLogs/React architecture and current security fences.

Scope: the confirmed [review findings](../reports/LOG-ANOMALY-REVIEW.md): retained
numeric/behavioral history and frozen cohort evaluation, stable occurrences and
atomic paging cooldown, whole-sequence bounds and explicit identity bindings,
detector-specific controls and consistent event/configuration bounds. Improve
noise control through reviewed rarity/exclusion settings; no accuracy claim or
automatic threshold tuning. External dataset benchmark expansion, seasonality,
full cursor paging and sustained fleet capacity are separate follow-ups.

Retain bounded event observations in existing baseline JSON under a new
algorithm namespace; retain old baseline/anomaly rows unchanged. Existing
transaction/snapshot/site fences own commits. Derive occurrence identity from
evidence, not evaluation time. Reuse persisted anomaly/alert metadata for the
cooldown decision inside the workspace transaction; do not add another store.
Keep suppressed observations visible and audited. New sequence/configuration
fields are additive and documented in ADR-047/OpenAPI; old host-wide sequences
remain explicit host-scoped configuration while built-in authentication
journeys require the same user when that identity is available.

Acceptance: sparse current evidence scores against retained prior history;
overlap/restart cannot double-train; retrain/expiry cannot resurrect history;
held-out cases cannot train later cases; replay cannot duplicate occurrences;
cooldown prevents repeat paging without hiding observations, including SQL
rollback/restart/competing cycles; sequence whole-chain duration, independent
identity/group counts and missing identity are tested; settings make actual
decisions and inputs fail bounded/authorized. Preserve no-data abstention.

Verification: meaningful Go regressions/races and scoped vet/build; existing
disposable PostgreSQL17/VictoriaLogs/HTTPS runner with added persistence/cooldown
cases; frontend type/tests/build and targeted browser request/failure checks;
OpenAPI/schema checks and affected documentation links. Record prerequisites,
all failures/skips and fixture/component/installed scope independently. No
production deployment, live detector activation, destructive migration or
operating collector/store change is authorized or needed.

Implementation: IN_PROGRESS. Verification: NOT_RUN for changed code.
Qualification: UNQUALIFIED. Blocker: NONE. Next action: implement bounded
history and independent occurrence/cooldown contracts and their regressions.
