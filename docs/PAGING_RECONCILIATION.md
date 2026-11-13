# Reviewed final-fallback resends

Implementation 0.1.0, schema 020 · 3 November 2026. This extends [response coordination](RESPONSE_COORDINATION.md) and [on-call replacements](ONCALL_REPLACEMENTS.md) under F-018/F-020/B-12. Domain/HTTP/race and frontend build evidence does not establish live gateway, SQL, browser or AC-13/AC-29 qualification.

## Operator workflow

1. Inspect the held final fallback in **Paging outbox** and review the earlier gateway/provider evidence. Repair and independently approve the effective duty schedule and paging route. A delivery may already have reached someone despite a failed or ambiguous local request.
2. An engineer, lead or administrator records the reason for resending and the commissioned gateway evidence. Confirm that the gateway supports a separate delivery reference, deduplicates using it, and echoes it in callbacks. Select **Request independent resend review**.
3. A different current lead or administrator reviews the earlier and proposed recipients, route, actual duty occurrence and unchanged original response deadline. Record an explicit reason for accepting a possible duplicate page, then select **Approve reviewed resend**. The source and target must still match the exact stored review, which expires after 30 minutes.
4. The existing final-stage intent receives a new delivery reference and a new bounded attempt budget. Its notification/root/alert identity, opening time and acknowledgement/fallback deadlines remain unchanged. The original delivery is retained as an exact immutable snapshot with its own later callback projection.
5. Inspect actual gateway delivery and human engagement. Old and current deliveries remain distinct. A currently authorized earlier recipient can still acknowledge the whole alert page group. Gateway acceptance and delivery remain separate from human acknowledgement.

A draft does not suspend, reset or retarget the source delivery. An engineer can withdraw the draft with a reason; withdrawal changes no original delivery state. If the original sends, is acknowledged, changes state, receives new delivery evidence, or its coverage changes during review, approval fails and the operator must review current evidence again. A current maintenance window, recovered/acknowledged fault, paused workspace, ambiguous target, revoked recipient, active/retained dispatch lease or corrupt proof also blocks approval.

This is for a final fallback whose group has an actual attempt and whose current delivery has exhausted retries or unavailable coverage. Earlier stages, wholly unattempted groups, suppressed/cancelled intents and ordinary current retries cannot use the action. An expired dispatch lease alone does not prove that a remote request finished. An independently approved but still unattempted resend can receive a fresh review if its frozen coverage later becomes unavailable; that unsent revision is retained and cannot accept callbacks.

## Identity, deadlines and callback boundaries

The database retains one notification intent per `(workspace, root, stage)`; this workflow does not create a second root or restart escalation. Each approved resend has a unique `delivery_id`. Its route, recipient and exact occurrence are frozen **before its first attempt**. Subsequent schedule repair cannot silently retarget an approved queued resend.

Approval resets the current delivery's attempts to zero and fences old generations. Retrying uses the same new delivery reference. Original group deadlines never reset, so a resent page can already be overdue. Current workspace, fault, route, occurrence and recipient authority still apply at dispatch. Human acknowledgement or recovery prevents future delivery without deleting history.

History retains at most **64 retired revisions**. Reaching that limit fails without truncating or silently discarding evidence. Use the installation's documented independent escalation procedure and retain the full review trail; creating a replacement alert or asserting acknowledgement to bypass the limit is not a supported workflow. Normal per-attempt external-provider history and enterprise capacity remain separate work.

Callback delivery versions are independent for each revision. A late historical `delivered` or `failed` callback updates only that revision's separate projection and immutable gateway receipt. It cannot prove current gateway acceptance, extend deadlines or change current retry/lease fields. The retired snapshot remains unchanged. Historical callback progression and raw review changes invalidate a still-pending source review.

Human acknowledgement requires the exact attempted recipient of the selected delivery and their **current** eligible membership/site scope. A new recipient cannot acknowledge an old recipient's delivery. A valid old recipient can stop the page group even after a new resend is approved. Timeliness uses local receipt time against the original deadline.

## Gateway protocol

Ordinary, unreconciled sends retain schema 1 and `Idempotency-Key=notification_id`. An approved resend uses schema 2:

```json
{
  "schema_version": 2,
  "notification_id": "EXISTING_NOTIFICATION_UUID",
  "delivery_id": "NEW_REVIEWED_DELIVERY_UUID",
  "delivery_revision": 1,
  "workspace_id": "WORKSPACE_UUID",
  "root_id": "ORIGINAL_ROOT_UUID",
  "alert_id": "ORIGINAL_ALERT_UUID",
  "stage": 2,
  "recipient_id": "CURRENT_REVIEWED_RESPONDER_UUID",
  "route_ref": "noc.fallback",
  "ack_deadline_at": "ORIGINAL_DEADLINE",
  "callback_path": "/api/v1/callbacks/fallback"
}
```

The actual request also contains the bounded summary/site/severity/classification evidence. `Idempotency-Key` equals **delivery_id**. The notification UUID identifies the existing intent; it is not the deduplication identity for a schema-2 resend. A gateway that deduplicates every revision using only the notification UUID is incompatible.

Callbacks retain `notification_id` and add the exact `delivery_id` for the new revision. Omitted `delivery_id` always means the original legacy delivery, including after reconciliation. Unknown or unattempted revisions are rejected. Old callback credentials, workspace/channel enrollment, source-clock checks and durable callback identity/content deduplication remain mandatory. Schema-2 paging must be commissioned at the actual local gateway before a proposal attests compatibility.

## Local operator API

Use the existing authenticated action route with current `If-Match`, CSRF and stable mutation key:

```text
POST /api/v1/workspaces/{ws}/notifications/{id}/reconcile-propose
```

```json
{
  "reason": "Reviewed original gateway/provider evidence and repaired coverage",
  "gateway_review": "Recorded local delivery-reference and callback commissioning evidence",
  "gateway_contract": "delivery-id-v2"
}
```

The result retains `reconciliation_candidate`: the exact source hash, new delivery UUID, target hash/recipient/route/occurrence, proposer, expiry, gateway evidence and original deadlines. Approve with a different authorized reviewer:

```text
POST /api/v1/workspaces/{ws}/notifications/{id}/reconcile-approve
```

```json
{
  "review_sha256": "EXACT_STORED_REVIEW_SHA256",
  "duplicate_risk_acceptance": "Explicitly reviewed possible earlier delivery and accepted a separate resend"
}
```

Each narrative field is nonempty text of at most 4,000 characters. To withdraw a draft, use `reconcile-withdraw` with a bounded `reason`. Current record/site/role and reviewed-recipient authority is checked before cached mutation replay; a cached result is historical mutation evidence and does not certify current delivery or coverage.

Approval atomically updates the delivery history/current binding, review/audit, UI cursor and mutation state. Competing approvals create one new delivery generation. Raw review/history tamper fails closed. The [OpenAPI contract](../api/openapi.json) describes the proposal, approval, review, retained record and schema-2 gateway request.

## Persistence and qualification

No new migration/table is introduced. Bounded history, reviewed bindings and current delivery identity remain in existing notification JSON. The physical root/stage constraint and existing RLS/workspace transaction remain authoritative. Complete backup and [exact original-row preservation](ORIGINAL_ROW_PRESERVATION.md) retain both current and retired data. Database-backed current role/member/site checks remain separate from gateway delivery claims.

Deploy API, workers and console as a matched build; drain earlier workers before accepting this metadata. An older worker can misinterpret the attempt budget and delivery identity. Mixed builds/rollback and gateway v2 commissioning are not qualified.

Nine domain/HTTP cases cover independent approval and duplicate acceptance, original identity/deadlines, historical/current callback separation, old/new recipient boundaries, old delivery arriving during a failed new send, retry keys, stale source/raw review/target/expiry/acknowledgement/maintenance, rollback/concurrent approval, first-attempt fencing, current role/site/recipient replay authority, withdrawal/lease eligibility, history bounds/proof drift and an unsent resend needing fresh coverage review. A dedicated disposable-database/non-owner PostgreSQL case implements actual rollback, persistent history, callback during a send and original acknowledgement; it is explicitly skipped without `NOC_TEST_ADMIN_URL`. Its gateway is a labeled transport fixture, even when the database runs.

Strict React/TypeScript and production Vite builds verify the console compilation. Actual browser/keyboard/accessibility/responsive behavior, local gateway callbacks/provider deduplication, operator exercises, live pgx/interprocess/failover/clock behavior, upgrade compatibility and enterprise load remain required. See [testing and acceptance](TESTING_AND_ACCEPTANCE.md).
