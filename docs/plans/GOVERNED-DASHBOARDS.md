# UI-009 / UI-008 — governed widgets and saved dashboards

Date: 15 November 2026. User authorized typography repair, real-data dashboard
acceptance, governed widgets and persisted custom dashboards in that order.

## Scope and acceptance

1. Move component font declarations into the existing centralized typography
   roles, normalize raw values to tokens, preserve selector/cascade order and
   enforce the 11px floor. Keep the asset checker and local font requirements.
2. Inspect existing local installation with authenticated read-only browser/API
   checks using its actual records. Do not change existing memberships to test
   revocation. Exercise negative/current-authority scenarios in a disposable
   PostgreSQL/API/browser environment and distinguish these scopes in evidence.
3. UI-009: authenticated versioned capabilities for `record_count` and
   `attention_list` widgets, with explicit server-approved sources, bounded
   metadata, timeouts and data/empty/error/freshness states. No arbitrary SQL,
   scripts, formulas, remote embeds, invented SLA or unsupported metric claims.
4. UI-008: persistent named workspace/site dashboards with ordered one/two-column
   widgets, refresh policy, owner/lead edit lifecycle, captured revision conflicts,
   retirement/restoration, ownership transfer, retained history and audited opens.
   Reuse shared-view current/history storage and authority functions with a
   separately versioned dashboard definition. Existing queue definitions remain
   version 1 and old queue routes never return dashboard definitions.

## Direction

Audience: infrastructure operators assembling a focused response workspace.
Tone: restrained, readable, evidence-centered. Layout: saved dashboard rail,
two-column observation grid and a labelled editor with ordering/width controls.
Typography: existing centralized Inter/Mono roles and local Arabic fallback.
Colors: existing light/dark tokens, accent for navigation, semantic evidence state.
Motion: state transitions only; reduced-motion preferences preserved.
Signature: each saved widget exposes its observation time, scope and next action.
No targeted external component inspiration needed; React19/TypeScript/Vite stays.

## Security and compatibility

Exact definition schema, at most 12 widgets, unique IDs, approved source names,
30/60/120-second refresh, max eight metadata rows per attention widget and bounded
whole-dashboard work. Current session rechecked after request bodies; membership
and sharing scope rechecked under transaction locks. Operational reads always
intersect the current user's scope with the dashboard site. A sharing site is
never permission to read another site's records. No stored telemetry/results.

Use the existing 100-definition/200-revision retained shared-view budgets and
16KiB row bound; no new storage, dependencies or migration. Older binaries refuse
version-2 dashboard definitions; preserve them during rollback. A future widget
family requires capability/version and measurement-contract review. The ADR
register records the additive API/definition compatibility decision.

## Verification and continuity

Typography lint/font integrity and packaged fonts, frontend check/test/build,
backend validation/authorization/lifecycle and concurrent revision tests,
disposable non-owner PostgreSQL persistence/RLS/history/audit verification,
browser edit/save/reload/conflict/failure/permissions/reflow/keyboard tests,
authenticated current local-data reads and explicit limitations. Update task,
catalogue, backlog, build/status, API contract and report using actual outcomes.

Implementation: IN_PROGRESS. Verification: NOT_RUN for new increment.
Qualification: UNQUALIFIED. Blocker: NONE for development. Next: centralize
typography declarations, then capture real local-data dashboard behavior.
