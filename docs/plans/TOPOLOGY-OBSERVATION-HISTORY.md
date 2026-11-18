# Retained observation comparison execution

17 November 2026; NET-TOPOLOGY-005 under ADR-040. Continue the authorized roadmap
after NET-TOPOLOGY-004. Preserve all prior source and frozen evidence.

1. Backend: dedicated history authorization/cursors, immutable-cohort validation,
   stable-key deterministic comparison and additive documented API routes.
   Preserve current live graph semantics and bounded exact original references.
2. Database: schema-neutral origin-gated same-workspace generation list/lookup,
   current historical source visibility, keyset bounds and actual SQL isolation,
   query-plan/immutability/quota/tamper verification. No new migration or deletes.
3. Frontend: lazy separate history view, actual snapshot choices and comparison
   paging, material/provenance states, readable typed facts/originals, truthful
   unknown/error/loading behavior, current-session/stale-response/expiry fences.
4. Principal: coordinate contracts/ADR, actual API/SQL/browser verification,
   regressions, source identities, evidence, task and tracker reconciliation.

Security acceptance: hidden-site-only publications are absent even when their
cohort contains an unchanged visible row; origin filters run before limit and
direct lookup; no hidden timestamps/counts/cursors. Current requester and history
authorization always apply; retained revoked/disabled evidence grants no live
ingest authority. Missing/corrupt references and stale/tampered tokens fail.

Behavior acceptance: compare by profile/source key, classify exact material or
provenance change, preserve raw originals, avoid invented link removal/health,
order by publication revision with recorded-time limits, paginate bounded data,
preserve previous API/SQL and recovery. Execute relevant checks with actual
outcomes and declared skips; no full capability or production claim.

Implementation: IN_PROGRESS. Verification: NOT_RUN. Qualification: UNQUALIFIED.
Blocker: NONE for the bounded local slice. Current navigation actual-browser
source is frozen; backend/database implementation can proceed independently.
