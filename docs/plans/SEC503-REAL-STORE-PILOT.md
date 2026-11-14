# SEC503 real-store localhost qualification

User authorization: run the next SEC503 localhost increment, including real
VictoriaLogs, recovery/isolation checks and preparation of operator exercises.
Single engineer; preserve concurrent Sentinel work. No production deployment.

Reuse the retained original offline Zeek/Suricata dataset and existing log
ingestion, encrypted journal, PostgreSQL receipts, worker and VictoriaLogs
adapter. No new product storage, dependency or migration is planned.

Acceptance:

1. Separately reviewed metadata reaches the real localhost VictoriaLogs process
   via authenticated HTTPS ingestion and non-owner PostgreSQL. Every indexed
   event preserves source/run/profile/native-record identity; exact canonical
   bytes remain in protected originals and are excluded from the index.
2. An unavailable index yields a truthful API error while receipts and incident
   metadata remain available. Reopening the API/store/journal and restarting the
   actual index resumes pending receipts. Replay preserves receipt totals,
   source freshness and finding identity; indexed search counts stay exact.
3. Real scoped search/detail/original APIs and incident context enforce workspace
   and persisted site restrictions. Findings remain operator-owned and never
   generate automatic pages.
4. The built React console uses the actual HTTPS API (no fulfilled API mocks):
   incident metadata, historical interval, finding action/reload and log search.
   Browser TLS trusts the ephemeral test CA. Retain screenshots and results.
5. Produce a fresh worksheet/blank answers and handoff instructions pinned to
   the dataset and real-store evidence. Human scoring/acceptance remains pending
   until an operator supplies their own answers; automation cannot certify it.

Verification uses a frozen source copy to prevent unrelated concurrent changes
from invalidating the run. Disposable PostgreSQL17, bounded authenticated
loopback VictoriaLogs, encrypted originals and browser sessions are owned by
the runner and removed on completion. Run meaningful affected regressions,
record exact source hashes, outcomes, cleanup and limitations. A graceful API
reopen and index-process crash are distinct from host/power-loss durability.

Next action after technical qualification: operator completes the original
worksheet and records independent review before real sensor commissioning.

Executed findings required two bounded product fixes: project the admitted
capture clock into normalized search events; repair a definitely missing
VictoriaLogs copy when the exact authenticated network envelope is replayed.
The index crash deliberately preserves an unflushed buffer for one hour (pilot
override only), loses 33 indexed copies, and verifies real worker repair through
the existing ingestion contract. Errors are not interpreted as absence; repair
does not alter source acceptance/freshness or originals. No background census
or general restore qualification is claimed. Final scoped evidence is in
[the report](../reports/SEC503-REAL-STORE.md).
