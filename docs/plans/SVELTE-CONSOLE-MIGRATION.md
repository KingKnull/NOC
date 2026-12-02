# Svelte console migration

> **2 December 2026 authority update:** the newer complete master directive retained
> in `audit ui ux` authorizes the Phase 0–9 roadmap in
> [AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md](../AETHER_ATLAS_IMPLEMENTATION_ROADMAP.md).
> Its continued verified batches supersede this older plan's queued audit-only
> stop/phase numbering for the active goal. Phase 1 source migration is now
> implemented and verified for all19 active runes components; full route/action
> parity and installed/production acceptance remain open. Continue with the
> shared token/shell batch. Preserve the offline rollback archive and unrelated work.

## Objective

Move the production AETHER ATLAS operator console from React 19 to Svelte 5
and implement the dashboard audit as operational workflows rather than a set of
management forms. Preserve API contracts, authorization, audit/outbox behavior,
real-data semantics and the current CSS/token language.

## Boundaries

The user has queued the [enterprise transformation master brief](AETHER-ENTERPRISE-TRANSFORMATION.md)
**after migration completion**. Its audit/design-system/module phases do not
start merely because a Svelte entrypoint is served. Complete the authorized
migration/parity work first, then execute enterprise Phase 1 as audit/reporting
only and stop for explicit “Proceed to Phase 2” before enterprise frontend edits.

- Svelte owns the served Vite entrypoint and production bundle.
- The existing React tree is archived during the port and is not imported by
  production code.
- Existing Go APIs and response contracts remain authoritative.
- No fabricated metrics, incidents, trends, collection health or security
  detections are introduced.
- The product remains AI-free; anomaly and detection views use existing
  deterministic APIs only.

## Delivery stages

1. **Foundation:** Svelte/Vite setup, shared API client, session bootstrap,
   workspace/site scope, navigation, tokens, responsive shell, and truthful
   loading/error/empty states.
2. **P0 operational workflows:** command center, alert queue with investigation
   drawer, incident workspace, log intelligence/log explorer, asset inventory,
   infrastructure metrics, network security and flow analytics.
3. **P1 maturity:** response overview, collection health, collectors,
   Sentinel fleet, detection rules, anomalies, services/topology and event
   quarantine.
4. **P2 maturity:** dashboards, paging/on-call/handover, maintenance,
   discovery, templates, runbooks, problem management, reports, audit,
   classification, retention, lifecycle, platform, saved searches, baselines
   and wallboards.
5. **Removal:** port focused tests and browser fixtures, delete the archived
   React source/test helpers and React packages, remove React-specific build
   chunks, then run repository scans and the complete applicable checks.

## Acceptance

- `npm --prefix frontend run check`, `test`, and `build` pass for each stage.
- The active Vite graph contains no React import, dependency or React vendor
  chunk.
- Login, logout, session expiry, workspace/site scope and unauthorized reads
  preserve current behavior.
- Every route distinguishes loading, failed, successful-empty and unavailable
  data; displayed operational values come from permitted API responses.
- P0 workflows provide queue-first prioritization, evidence/context drawers,
  bounded filters and explicit response actions where the existing API permits.
- Responsive and keyboard checks cover the command center, queues, explorer,
  investigation drawer and wallboard.
- Evidence records identify fixture/browser scope separately from installed and
  production qualification.

## Completion and next action

The frontend migration implementation is complete for the served console. All
navigation destinations now resolve to specialized Svelte workflows or the
source-backed maturity workspace; no route falls through to the former generic
placeholder surface. The rebuilt bundle has passed TypeScript checking, 49
frontend tests, production build and 82 isolated Chromium cases with zero
failures or skips. Installed identity, persistence, collector, load and
production qualification are still separate evidence gates.

### Historical bounded continuations — 21 November 2026

Bounded implementation and declared verification are complete in the
[continuation report](../reports/SVELTE-HANDOVER-MAINTENANCE-20261121.md).
Installed qualification and full migration remain open.

- Restore served handover preparation/history/acceptance and maintenance
  proposal/review/approval/cancellation using existing generic collections and
  versioned actions. No backend/schema/deployment change or live configuration
  write is required for this port.
- Handover packets are backend-compiled, immutable capture evidence. Present
  saved alerts/incidents/windows/problems and commitments separately from a
  bounded live workspace context. The site label does not narrow the backend's
  membership-scoped capture. Missing historical groups remain not captured,
  and current audience/site filtering remains authoritative.
- Show maintenance ownership, target, exact UTC bounds and expiry prominently;
  requested/approved/scheduled/expired/cancelled are distinct states. Preserve
  fault evidence, security paging and independent approval. A cancellation
  review identifies the current target/version and its routing consequences.
- Use a paged authorized asset picker; clear selection on lookup/page/scope
  change. Never substitute a free-text or hidden asset identifier.
- Reuse existing scoped page/record and confirmation primitives. Bind writes
  to CSRF/current versions/stable retry identity, confirm stored state, keep
  ambiguous outcomes explicit, and abort late route/site/workspace reads.
- Acceptance: unit checks for intervals/scope/frozen packets/action authority;
  isolated Chromium workflows for creation, review, self-action denial,
  conflicts, lost responses, malformed data, scope races, pagination,
  keyboard and mobile accessibility; existing Go handler regressions for
  expiry/routing and audience-filtered immutable handover evidence.

### Paging/on-call continuation — 21 November 2026

- Replace CSS-hidden duplicate route views with exclusive, authority-keyed
  Svelte branches. Abort superseded shell reads and reject late replies.
- Port paging outbox, current/horizon duty coverage and paging-route review
  against the existing collections, calendar and paging-evidence contracts.
- Keep acceptance, gateway-reported delivery and human engagement distinct;
  render current and retired deliveries plus paged event evidence.
- Provide explicit site/UTC calendar bounds, current duty at the server's
  evaluation clock, coverage gaps, unavailable responders and weekly/monthly
  horizons. Do not infer gateway readiness from coverage.
- Restore ordinary absolute-duty/route proposal and independent approval or
  cancellation, using current versions, CSRF and stable retry identities.
  Replacement/recurrence editing and paging reconciliation remain separately
  identified parity work; never silently simplify their contracts.
- Verify malformed/foreign evidence, empty/failure states, cursor navigation,
  version conflicts, lost responses, role restrictions, route/workspace races,
  keyboard use and narrow layouts with unit and isolated Chromium fixtures.
  No live paging/configuration writes or production deployment.

Retain the prior-console archive as rollback evidence until representative
installed acceptance is recorded. It is not imported by the served bundle and
does not participate in the active build graph.
