# AETHER ATLAS response deadlines and recovery readiness

Implemented read model and console presentation · 4 November 2026 · schema 020.

The incident cockpit now surfaces what is due, who still owns it, what recovery evidence was recorded and what the existing workflow requires before its next transition. It retains React/TypeScript/Vite and graphite/mint styling. The signature is a compact next-deadline rail above recovery/closure requirements, with native links to the current coordination and validation sections. No external UI inspiration or remote assets were used.

## Current incident response API

`GET /api/v1/workspaces/{ws}/incidents/{id}/response` adds `incident_response`, containing `commitments`, `recovery` and `transition`. Alert response endpoints retain their existing shape. No database migration or new operational module is required.

Commitments combine an active major-command communications deadline with active technical, corrective and formal-review workstreams, including earlier command cycles. Done/cancelled tasks are excluded. The existing 200-workstream limit bounds the complete set to 201 commitments including communications. Counts cover the complete currently permitted set; the endpoint displays at most 20 metadata rows and reports overflow. The earliest known valid deadline comes from that complete set, independently of the displayed rows.

Invalid deadlines are ranked first because their urgency is unknown. Valid deadlines follow in chronological order; reaching the original deadline counts as overdue. Reading the cockpit does not restart a timer. Names, task kinds, due times and current owner eligibility are positively projected; objectives, validation narratives, secrets and arbitrary transport bodies are excluded. Repeated owner/site lookups are cached within the request. Live identity-revocation/commit races remain unqualified.

Original task sites remain authorized. An incomplete permitted task scope is explicit and does not produce an all-clear. Missing, name-only or revoked/ineligible owners require review. In an inactive retained workspace, ownership and deadlines remain historical. Recovered alerts and resolved/closed incident owners likewise retain historical response accountability; genuinely outstanding workstreams and reviews still have current owner eligibility in an active workspace.

## Recovery requirements

Recovery and closure metadata distinguish missing records, recorded operator validation, restricted validation and earlier response cycles. A reopened incident does not turn its previous restoration or closure record into current proof. Authorized canonical incident reads provide the actual evidence text in the validation section; restricted bodies remain withheld by existing audience controls.

The full signal-review state covers current primary/additional signal access and original link audiences/sites. A restricted or out-of-scope member makes full review unavailable. That result exports no fingerprint, grouped flag or hidden signal identity. Permitted related records remain useful context, but are not presented as the complete recovery cohort. The separate versioned link-review endpoint and mutation-time checks still govern grouped validation.

The transition presentation follows existing rules:

- Resolution, closure and reopening require new decision evidence.
- Grouped resolution/closure requires explicit validation against the current complete cohort.
- Major command must stand down and schedule a review before closure.
- Active technical workstreams must finish or be explicitly cancelled before command can stand down. They do not independently prevent recording restoration.
- Corrective work and prior-cycle formal reviews remain accountable after closure and reopening.

These are workflow requirements and records of operator assessments. The read model does not validate those assessments, establish service availability, infer discovered impact or authorize a mutation. The current session, role/site scope, CSRF, `If-Match`, group fingerprint, command authority and evidence rules continue to govern actions.

## Operator continuity

The dominant next response directs an eligible incident owner toward invalid ownership/deadlines, overdue work, command stand-down or recovery/closure validation. Native anchors lead to focusable coordination and validation destinations. Native disclosure controls expose the bounded commitment list; the next deadline includes seconds/timezone, and the original UTC timestamp remains in the time element.

Stale record contexts label their previous snapshot. Retained records keep historical language. The existing response fetch and canonical-record permission controls continue to hold mutations during stale/error states. Reopening now explicitly asks for new evidence and disables submission while that evidence is empty.

## Verification and limits

The full backend race baseline passed **256 top-level cases** with eight conditional skips. That run preceded the final terminal-owner labeling refinement; **nine final focused response cases** cover current source. The complete frontend suite passes **29 TSX/static-markup/callback/query/transfer/readiness regressions**. Strict frontend build, Go vet/API build and six API contract cases pass. See [verification evidence](../artifacts/verification/response-readiness-020.json).

The [offline fixture](../artifacts/verification/response-readiness-preview-020.html) renders the actual cockpit TSX with synthetic records and local CSS. Native Chromium [900-pixel](../artifacts/verification/response-readiness-900-020.png) and [320-pixel](../artifacts/verification/response-readiness-320-020.png) screenshots were inspected: critical content remains visible without apparent clipping. This is static visual evidence, not a connected installation or a full responsive/accessibility sign-off.

Browser protocol/DOM/keyboard automation failed on restricted socket operations. The reusable [browser smoke harness](../scripts/smoke-response-readiness-browser.mjs) remains unqualified here. Actual keyboard/screen-reader, anchor/routing/history, hydrated forms, reconnection/concurrent edits, live identity/pgx/RLS/gateway/collector, restore/HA/security/load and operator task-time acceptance remain open. Complete paging-attempt/callback history, discovered impact, bulk triage and measured recovery proof are still unfinished.

Generate the offline fixture on a permitted build host with `node scripts/preview-response-readiness.mjs`; run the smoke harness with `node scripts/smoke-response-readiness-browser.mjs` where native browser automation is supported. An unsuccessful harness records failure rather than reporting green acceptance.

See [response cockpit](RESPONSE_COCKPIT.md), [major incident rules](MAJOR_INCIDENTS.md), [response coordination](RESPONSE_COORDINATION.md) and [finished/open work](../task.md).
