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
