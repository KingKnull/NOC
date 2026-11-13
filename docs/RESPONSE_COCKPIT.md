# AETHER ATLAS response cockpit and ownership

Implemented foundation · 4 November 2026 · schema 020.

The investigation view now connects response ownership, source observations, paging engagement and incident relationships. It keeps React/TypeScript/Vite and the graphite/mint visual system. The signature is a state-dependent next response above separate source facts and paging evidence. No external component inspiration or remote assets were used.

The subsequent [response-readiness update](RESPONSE_READINESS.md) adds current workstream/communications deadlines, owner attention, historical/restricted recovery records and explicit transition/command-stand-down requirements. Its verification supersedes the initial counts below for current source while retaining the earlier evidence record.

## Operational flow

Opening an alert or incident fetches its canonical record and a current scoped response context. A firing, unacknowledged alert offers acknowledgement first. When a valid owner was independently assigned, acknowledgement preserves that owner and records the distinct acknowledger. Otherwise acknowledgement establishes the caller as owner.

After acknowledgement, an empty-owner record offers self-acceptance. Named but unverified or ineligible ownership requires reconciliation. A lead/admin can assign another eligible responder; an ordinary responder can transfer a record they currently own. Assignment records responsibility without fabricating engagement or sending a page.

An acknowledged, owned alert links directly to its active coordinated incident or offers incident creation. A recovered source links to the active incident for recovery review. Source recovery does not automatically resolve or close an incident. Existing incident restoration/group review, communication and closure requirements remain enforced.

The source section distinguishes recorded firing/recovery from missing or invalid observations and future clocks. Coverage-gap alarms explicitly mean missing evidence, not proven device outages. A recorded service name remains context rather than a discovered dependency graph or proven blast radius.

## Ownership contract

`POST /api/v1/workspaces/{ws}/alerts/{id}/assign-owner` and the corresponding incident action use:

```json
{
  "owner_id": "20000000-0000-4000-8000-000000000002",
  "reason": "Incoming shift accepts the circuit investigation"
}
```

Current session/role/site authority, CSRF and `If-Match` are required. The owner must be an active eligible member of the same workspace and site. A reason is required and limited to 4,000 Unicode characters. Structured record history and append-only audit retain the prior owner, new owner, assigning actor, reason and timestamp.

Only firing alerts and open/investigating/monitoring incidents accept assignments. Recovered, resolved and closed records retain historical accountability. Unchanged assignments conflict rather than creating a fictitious transfer.

Idempotent handoffs can return their original result after the handoff removed the caller's ownership, provided current target eligibility, record scope/state and applicable authority still permit replay. Target revocation/site loss rejects cached retries. Assignment never acknowledges the signal, alters original page deadlines, fabricates delivery or closes an incident.

Eligible member lookup uses the existing runtime SELECT privileges. The implementation does not add broad membership/user update grants or change database schema. Concurrent identity revocation at commit still needs live PostgreSQL qualification; current eligibility checks and fixture rejection tests do not prove all interleavings.

## Response context API

`GET /api/v1/workspaces/{ws}/alerts/{id}/response` and its incident counterpart accept no query parameters. They return record/version/time, owner eligibility, permitted assignment controls, a bounded eligible-member list and related-record groups. Reads are available for permitted retained workspaces with inactive assignment controls.

Alerts include their authorized paging intents and incidents where they are the primary or an active grouped signal. Incidents include their primary and active grouped signals. Source, target and link scopes are enforced; restricted links require the appropriate role. Direct and grouped references count a record once.

Totals cover all currently matching permitted records. Each related group returns at most 20 metadata rows, with active incidents/firing signals before historical records. Eligible responders are bounded to 200 and explicitly report more available records. The metadata projection excludes histories, evidence/note bodies, collector credentials and arbitrary provider/transport errors. Dependency failure returns an unavailable response, not partial healthy totals.

Paging cards keep three states separate:

- **Gateway acceptance:** the transport request was accepted or remains unconfirmed/in flight.
- **Delivery:** a callback confirms delivery/failure, or delivery remains unconfirmed/ambiguous.
- **Engagement:** a human acknowledgement was recorded or engagement remains pending.

Cards retain original acknowledgement/fallback deadlines, current recipient/channel/routing and attempt counters. The [paging-evidence increment](PAGING_EVIDENCE.md) now adds current/retired delivery projections and paginated retained claim/result/callback audit events below each card, with original snapshots and explicit legacy/interruption uncertainty. Incidents include intents from all permitted linked alerts. Counters and local audit records still do not establish a qualified complete remote transport ledger; independent recipient delivery and discovered topology remain unqualified. Incident workstream/communications deadlines are now included by [response readiness](RESPONSE_READINESS.md), with complete permitted totals and bounded metadata rows.

## Investigation continuity

The primary action delegates to the existing versioned API. Read-only, busy, stale-version and retained contexts cannot mutate the response. Related-record links load canonical records under current permissions. Mutation feedback names the confirmed alert acknowledgement, assigned owner or incident state.

Assignment drafts remain in the same record component across live observation/version changes. A changed record holds submission until the operator reviews current ownership and deliberately adopts the current version. The target must remain in the current eligible roster. A successful transfer clears the draft; failed attempts retain it. Transient context errors hold mutations and retain the component; authentication/access/not-found failures discard its cached context. These are implemented controls, with browser/race proof still open.

An accessible native range control adjusts investigation width from 300–760 pixels in 20-pixel steps. Available desktop space constrains the rendered width. The requested width is preserved in the URL and session view context; smaller layouts use a single column and hide the width control. Keyboard, zoom/reflow, touch and screen-reader usability still need real browser verification.

## Verification and open acceptance

The full backend race baseline passed **252 top-level cases** and skipped eight conditional cases. Seven concern live database/GnuPG qualification; one requires the optional installed native collector-buffer exercise. A final focused ownership/context run covers the Unicode reason adjustment, handoff retry authority, assignment/acknowledgement separation, original page deadlines, terminal/version/body checks, more than 200 paging records, restricted relationships and the exact generated queries in PostgreSQL 17 standalone mode.

The frontend suite passes **23 cases** covering TSX/markup, response-action delegation, stale/read-only/retained guards, original deadline and acceptance/delivery/engagement wording, uncertain source clocks, ownership history, transfer validation and linked width/query state. Strict TypeScript/Vite build, Go vet/API build, API route contracts and documentation links pass. See [verification](../artifacts/verification/response-cockpit-020.json).

Live pgx/RLS/identity concurrency, actual gateway/collector operation, browser draft/focus/reconnection/resize/history behavior, screen readers, mobile layouts, operator task-time trials and enterprise load/restore/HA/security gates remain open. The environment denies socket listeners, so this is not an installed-stack or browser acceptance claim. See [task status](../task.md), [operator requirements](OPERATOR_EXPERIENCE.md), [response coordination](RESPONSE_COORDINATION.md) and [command-center scope](COMMAND_CENTER.md).
