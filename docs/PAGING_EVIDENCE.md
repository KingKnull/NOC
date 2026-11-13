# Paging evidence in the response cockpit

Implemented foundation · 13 November 2026 · schema 020.

Alert and incident investigations now offer **Inspect delivery and callback evidence** beneath each paging card. The disclosure fetches current authorized delivery metadata and retained events when opened. The existing React/TypeScript/Vite console keeps its graphite surfaces, mint current-delivery rail, centralized type roles and native disclosure controls. No external component inspiration or assets were used.

This increment advances B-12/B-25 and the response evidence portion of G1. It does not complete those tasks, GOV-001, AC-13/AC-34 or production acceptance. See [current verification](../artifacts/verification/paging-evidence-020.json).

## Operator behavior

Current delivery and earlier reviewed-resend deliveries stay separate. Each shows its recorded recipient/channel, attempt counter, original acknowledgement deadline, gateway acceptance, reported delivery and acknowledgement. Late delivery callbacks appear in the earlier delivery's separate projection; its exact retirement snapshot remains unchanged. Earlier engagement reflects that retirement snapshot; late acknowledgements remain visible in the event list and current group state.

The event rail orders retained records by application receipt timestamp, newest first, with a stable UUID tie-break for equal timestamps. **Older events** and **Newer events** traverse bounded pages. **Refresh evidence** restarts the current history. The UI keeps event source time distinct from application receipt time and labels stale/duplicate/historical callback dispositions explicitly.

Gateway acceptance, callback-reported delivery, responder acknowledgement and validated service recovery are separate facts. A dispatch claim records local ownership before transport begins. A process interruption or expired lease can leave a claim without a committed result. A lost request response can coexist with a delivered callback; the new worker no longer fabricates `gateway_accepted_at` in that case. Existing timestamps/audit records are preserved, so earlier recorded acceptance fields are historical assertions, not independently established transport facts.

Legacy events without a delivery ID remain unbound. Older callback records can lack source clocks; they show that absence rather than deriving it from receipt time. Console acknowledgements apply to the page group and can also lack a delivery reference. Attempts counted in a legacy row do not fabricate missing claim events. Idempotent callback retries retain one accepted callback identity; this is not a ledger of every HTTP request.

Changed account/authority, record, refresh or page keys prevent obsolete fetches from replacing current evidence. Identity-mismatched or malformed results become unavailable. Access denial discards cached evidence. Loading, empty, unavailable and retry states remain explicit. A fresh response-context update resets pagination to the newest page.

Incidents now include paging intents for their primary and all permitted active grouped alerts. Totals cover the full authorized set even when the displayed alert group is bounded to 20. Restricted relationships and mismatched alert/notification sites cannot grant paging access.

## API and permission boundary

`GET /api/v1/workspaces/{ws}/notifications/{id}/paging-evidence` accepts only one optional `cursor` parameter. Current read membership, workspace access, notification site and source alert site are checked on every request. The two records must retain the same site. An unauthorized source returns unavailable even when the notification itself is visible. Retained-workspace read rules still apply; this endpoint performs no response mutation.

The result contains:

- Current notification version, source alert identity and read time.
- One current delivery plus at most 64 verified retained delivery revisions.
- Up to 50 named audit events, the complete matching retained total, a continuation cursor and explicit more-available state.

Cursors bind workspace, notification, alert, actor, role, workspace state and allowed sites. Changed bindings or malformed/unknown/repeated query parameters return 400. Pages read current authorized state; they do not promise an immutable snapshot across requests.

The SQL event query projects a fixed field list before export. It excludes arbitrary audit data, provider bodies, credentials, reasons for accepting duplicate risk and review narratives. Retired delivery snapshots are validated before projection; invalid history fails the read rather than returning a partial reassuring result. The existing general audit endpoint retains its stronger role/scope requirements.

No migration or expanded runtime grants are introduced. New API, worker and console builds should be deployed together. Older workers do not emit the new dispatch-claim record or expanded result metadata. New callback writes retain source time and reported recipient ID in their safe audit summaries; prior audit rows are not rewritten.

## Verification and remaining work

The retained paging/response race baseline passes 33 focused top-level paging/response/operational-loop cases, with two explicitly skipped live cases and no failures. Eight final evidence/context cases include the exact production queries against PostgreSQL 17 standalone mode. Tests exercise history beyond the old display limit, equal-clock continuation without duplication, changed-authority denial, both-endpoint site access, unchanged retired originals, late callback provenance, interrupted claims and failed-response acceptance separation.

All 89 frontend regressions, strict TypeScript/Vite production build, fixture typing, 19 API contracts and Go vet/API/worker/CLI builds pass. Local typography and bundled font integrity/license checks pass. Six hydrated browser scenarios are prepared in the [component fixture](../frontend/tests/support/browser-paging-evidence.tsx) and [runner](../scripts/smoke-paging-evidence.mjs); current browser execution is blocked by `EPERM`/prohibited socket operations. Prepared scenarios do not constitute browser acceptance.

Live pgx/RLS/revocation interleavings, installed gateway/recipient evidence, operator keyboard/screen-reader/mobile trials, full-console reconnection, audit-query/index/capacity budgets and enterprise qualification remain open. The endpoint's bounded output and five-second request deadline do not prove enterprise query capacity. The [monitoring-loop preflight](../artifacts/verification/monitoring-loop-preflight-response-history-020.json) confirms unavailable TCP sockets and absent disposable services; the live G1 loop remains unqualified.

Continue with permitted-host browser/identity/gateway qualification and explicit operator task-time measurements. Complete retained remote transport provenance and independent recipient verification before treating this local event rail as a qualified delivery ledger.
