# DET-013 — log anomaly completion

Authorized: 20 November 2026. Existing deterministic Go/PostgreSQL/VictoriaLogs
and React implementation; no new storage, model, broker or production rollout.

Finish the operational implementation while keeping qualification separate:

1. Preserve the repaired populated-database migration replay and resolved merges.
2. Fence evaluation commits against detector edits/disable, baseline retraining,
   concurrent cycles and current workspace/site authority. Separate baselines by
   detector definition; preserve existing retained metadata.
3. Verify configuration, evaluation, evidence, feedback and retraining through
   the API and browser, including denial, stale versions and explicit failures.
4. Exercise real disposable PostgreSQL and VictoriaLogs persistence, replay and
   failure behavior. Record deterministic test cohorts and measured costs with
   their declared scope; operational accuracy requires reviewed labels.
5. Reconcile the task/backlog/catalogue, contracts and build evidence. Completion
   of implementation never implies production qualification or live enablement.

Acceptance: disabled/changed/retrained evaluations cannot publish stale results;
different definitions cannot reuse incompatible statistics; original events,
audit/alert/notification boundaries and RLS remain enforced; UI preserves
loading/error/empty and bounded-count uncertainty; executed evidence names its
environment and excludes skipped or unavailable operational qualification.

No destructive migration is needed. Retained schema 043 data remains intact;
old unbound baselines remain evidence and are not silently treated as statistics
for a new definition. The existing private development database backup is
`.local/log-migration-backup-f6j91ob4/database.dump`; it is not a multi-store
restore certification. Disposable labs own and clean up their own services.

Completion: implementation delivered; scoped verification passed. See the
[report](../reports/LOG-ANOMALY-COMPLETION.md) for executed source/store/browser/CLI
checks, failures and limits. Operational accuracy/capacity remains unqualified;
no reviewed dataset is available. Existing local services and unrelated work
remain intact. The next qualification action is a reviewed held-out cohort.
