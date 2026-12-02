# DB-AUD-005 — actual log-worker due-time plans

Date: 2 December 2026. Continue the full database mandate after the paging
increment. Preserve PostgreSQL operational authority and VictoriaLogs event
ownership; no operating service/database, retention or ingestion behavior change.

The current `Tx.logWork` receipt query splits an80-item batch between oldest
eligible due work and recent admission clocks; rule work takes one item. Both
cast JSON due/created values to timestamptz, while023 indexes due text. This is
a plan candidate, not yet a proved performance defect.

Extract the exact SQL from current source into a private PG17 lab with current
migrations/grants and an ordinary restricted runtime connection. Explain actual
parameter types/workspace scope at100/1000/10000 terminal and active rows, future
deadlines and fresh staged fences. Compare custom/generic prepared plans; retain
full JSON, returned rows, actual scans/sorts/buffers, source hashes and clean
owned shutdown. Synthetic EXPLAIN observations are not enterprise percentiles.

Do not add an immutable timestamptz expression by assumption, change oldest/
recent fairness, change30-second staged eligibility, reset receipt history or
introduce a second queue/store. Any later index/query/schema change needs measured
before/after equivalence, timestamp semantics, rollback/failure/tenant tests and
backup/WAL/lock planning. Save findings and the next justified action first.

## Measured design and implementation — ADR057

The retained native and expression prototypes compare actual runtime/RLS custom
and generic plans over identical canonical fixtures. Native stored columns reduce
active selection but rewrite the heap. Three expression indexes plus a one-row
indexed readiness probe retain identical ordered results in32 canonical cases,
with unchanged heap size. Unguarded expressions made future/staged cases slower;
those failed candidates remain evidence, not the chosen design.

ADR057 selects strict explicit-offset ISO clock classification with pinned SQL
precision/settings, expression due/recent/readiness keys and a sparse legacy
cohort. No table/column/payload rewrite is required. Unknown clocks keep original
SQL casts. Canonical/legacy oldest candidates merge before recent exclusion,
then recent candidates merge with original DESC/NULL ordering and remaining
limit. A resultless canonical readiness probe suppresses full future/staged scans.
All identifiers/fragments are fixed; values remain bound. No LEAKPROOF/RLS/
retention/current-authority relaxation.

047 refuses unrelated function/index names and any changed owned immutable body/
settings on full replay. Readiness checks the embedded body/flags/private EXECUTE
and required indexes. Freeze047 after qualification; semantic changes require new
functions/indexes and planned rebuild. Existing001–046 stay byte-unchanged.
Current source targets047; additive read-only checkpoint planning retains046,
while full backups remain schema-bound. No live migration/launcher restart.

Acceptance now includes exact schema046 SQL oracle comparison for mixed canonical
and legacy clocks, offsets/microsecond rounding/NULL/infinity/error/session
settings, staged30-second boundary, small/odd80-item fairness, tenant exclusion,
source/current-authority worker failures, function/index drift and043–046
upgrade/replay/custom-object preservation. Re-measure the full implemented SQL
(including the legacy path), index sizes and write/replay costs. Point plans are
not enterprise latency percentiles.

Ordinary CREATE INDEX still scans, builds and emits WAL under the existing single
migration transaction. Production requires a verified matching pre-change backup
plus originals/keys, sufficient index/WAL/disk/replica reserve, measured lock and
maintenance budgets and approved execution. Before commit failure rolls back.
After commit retain additive schema, use only a demonstrated compatible release,
or restore the verified pre-change installation into an isolated target; do not
drop history or relabel old full archives. No online index protocol or coordinated
047 restore is qualified by this development slice.

## Recorded qualification and next work

[Current report](../reports/DATABASE_LOG_WORK_PLANS.md) records146 distinct SQL/
race pass events across matched scopes,2340 cast comparisons,48 implemented-query
plans,043–046 upgrade/replay/collision preservation, private immutable readiness
and the separately corrected loopback prerequisite. Full backend vet/tests exit0
(3128 passes/112 skips); a later skipped-dashboard-test evidence-only change is
separately compiled/vetted. Legacy-only cost worsens and remains a capacity limit.
047 is now frozen;001–046 remain unchanged. All owned clusters stopped/removed;
no operating migration/service action. Next DB-AUD-003/004 workspace/pool wait/
hold/deadline instrumentation, preserving UI/recovery fences. The complete six-
phase mandate, native payload lifecycle, VM/VL and coordinated047 recovery stay
active/unqualified; this component does not close production readiness.
