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

Implementation: IMPLEMENTED for this bounded slice. Verification: PARTIAL PASS,
actual and reproducible. Frontend Node typecheck/production build/262 component
tests pass; all 28 topology E2Es pass (temporary Sparticuz Chromium 153 with
video disabled; pinned Playwright Chromium 156 was not obtainable in this
environment); UI assets/typography and all 80 dark/light contrast checks pass;
OpenAPI regeneration/check and JSON validation pass. Backend: real go1.26.11
bootstrapped from official golang/go sources (goproxy and release CDN are blocked
here); modules reconstructed from official GitHub tags as GOWORK directory
replacements (identical source, no go.sum bypass beyond replacement). gofmt and
go vet pass. Focused topology/history tests pass with `-race` against both the
memory store and a disposable restricted PostgreSQL 17.9 (official binaries; the
NOC_TEST_ADMIN_URL lab creates generated roles/databases and cleans them). Fixed
a comparison-page slice bug (continuations returned empty rows) and hardened two
tests outside this slice (duplicate test type in neighborcapture; mid-exit /proc
sampling race in the logcollector journal cancellation test). Full `go test -race
./...`: 23 of 25 packages pass, including every topology, history, recovery and
logcollector test; the two failing packages predate this slice and lie outside
its code (one signed fixture review drift case in internal/platform; three
internal/sentinel mutation cases needing finer stat timestamp resolution than
this sandbox kernel provides — same-tick mutations are invisible to stat
comparison here). Qualification: UNQUALIFIED; no production, native/physical or
estate claim. Blocker: NONE for this bounded slice.
