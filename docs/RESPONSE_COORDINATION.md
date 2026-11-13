# Local on-call and escalation implementation

Implementation 0.1.0 · 3 November 2026. Requirements F-018 and F-020 have code and fixture evidence; AC-13 and AC-29 still require real gateway, timezone and failure exercises. [Build status](BUILD_STATUS.md) records release limits.

## Configure coverage in the console

Enroll at least two active responders in the workspace. Operators, engineers, leads and administrators can respond when their current site scope includes the affected site. Viewers cannot receive on-call assignments. Use the commissioning CLI described in [DEVELOPMENT.md](DEVELOPMENT.md).

In **On-call coverage**, request a shift with primary and secondary responders, site, reason and absolute start/end times. A different lead or administrator approves it. The form displays local time and sends UTC timestamps; the backend evaluates the interval as `[start,end)`. The same-site approved intervals cannot overlap. Whole-workspace coverage is available to members without a site restriction. An exact site schedule takes precedence over whole-workspace coverage.

In **Paging routes**, request the corresponding effective interval, primary/fallback gateway-owned route references and acknowledgement timeout. Another authorized person approves it. Route references are names such as `noc.primary`, not gateway URLs. The timeout is 30–3600 seconds and is submitted as text by the create API. The configured destinations and credentials belong to the installation; the browser cannot supply arbitrary network endpoints.

Each assignment is bounded to one year. [Recurring calendars](ONCALL_CALENDARS.md) now add weekly rotations, IANA timezone/DST decisions, reviewed skipped/hour exceptions, preview fingerprints and a scoped coverage projection. Different-responder holiday replacements use separately approved absolute shifts. [Atomic replacements](ONCALL_REPLACEMENTS.md) add independently reviewed effective handoffs without cancelling current duty during drafting. Automatic holiday catalogues, route test mode and actual host/browser/gateway qualification remain unfinished. Review actual occurrences and exercise handoffs before a pilot.

## Durable escalation contract

| Stage | Trigger | Recipient/channel |
| --- | --- | --- |
| 0 | Active actionable fault, outside approved maintenance | Current primary / primary gateway |
| 1 | Original acknowledgement deadline reached without engagement | Current secondary / primary gateway |
| 2 | Fallback deadline, or primary/secondary failed or ambiguous delivery | Current secondary / independent fallback gateway |

The root intent establishes its deadline at creation. Initial ceilings are five minutes to primary acknowledgement and ten minutes to fallback. An approved route can shorten these times to `created_at + timeout` and `deadline + timeout`; subsequent configuration cannot extend them. A route timeout above five minutes therefore does not raise the initial ceiling. Every later stage retains the root deadline and fallback time. Retrying, maintenance, coverage repair or shift turnover does not restart them.

There is one durable intent per `(workspace,root,stage)` and a same-workspace root foreign key. A new fallback cancels earlier unsent stages. A firing alert acknowledged in the console, or any notification acknowledged by an authorized operator or authenticated recipient callback, acknowledges the page group and cancels pending escalation. Console alert acknowledgement now preserves an independently assigned eligible owner, or establishes caller ownership when none is eligible; it records the acknowledger separately. [Controlled owner assignment and response cockpit](RESPONSE_COCKPIT.md) add explicit reason/version/member-validated transfers; a gateway engagement callback records page engagement and does not fabricate incident ownership.

Each stage selects the effective approved route and duty schedule before its first attempt. Those IDs, versions, destinations and recipient are retained for gateway deduplication across retries. Every subsequent attempt rechecks that the captured route/shift remains effective and unchanged, and that the recipient still has active membership and eligible site scope. Recurring intents also retain the exact duty occurrence; a later week cannot reuse an earlier occurrence's attempted delivery identity. Expiry, cancellation or revocation holds the intent visibly; it never silently changes a previously attempted destination under the same idempotency key. Newly created stages use currently effective coverage.

The [incident readiness view](RESPONSE_READINESS.md) now joins current communications and workstream/review commitments with recorded recovery/closure evidence states. It retains original deadlines and separates historical response ownership from current outstanding-task eligibility. This is a scoped read model of existing rules, not a transport-attempt ledger or proof that an operator's recovery assessment is correct.

Missing/ambiguous coverage is `coverage_gap`; revoked recipients and unavailable attempted policy are separate visible statuses. These conditions remain overdue until repaired. [Reviewed final-fallback resends](PAGING_RECONCILIATION.md) now let an engineer propose repaired coverage and a different lead/admin accept the explicit duplicate-page risk. A new delivery reference preserves the original page group/deadlines, freezes the reviewed target before sending and keeps old/current callbacks separate. Schema-2 gateway commissioning and matched API/worker/console builds are required; live SQL/gateway/browser qualification remains open. Maintain independent coverage and watch the paging outbox during commissioning.

Dispatch prioritizes the original acknowledgement deadline, then creation time and ID. This is bounded sequential dispatch, not qualified enterprise storm fairness. Database commits and leases fence competing dispatchers. A lease cannot cancel a network request already sent; gateway deduplication is required after an ambiguous response.

## Local gateway request

The worker sends JSON over allowlisted HTTPS with a bearer credential and `Idempotency-Key` equal to `notification_id`:

```json
{
  "schema_version": 1,
  "notification_id": "70000000-0000-4000-8000-000000000001",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "alert_id": "60000000-0000-4000-8000-000000000001",
  "root_id": "70000000-0000-4000-8000-000000000001",
  "stage": 0,
  "recipient_id": "20000000-0000-4000-8000-000000000001",
  "route_ref": "noc.primary",
  "summary": "Core router unreachable",
  "site": "Tripoli DC",
  "ack_deadline_at": "2026-11-03T12:05:00Z",
  "callback_path": "/api/v1/callbacks/primary"
}
```

Enforce route reference/recipient authorization at the gateway too. Its idempotency record must survive process restart and retain enough history for retries/restoration. The adapter must distinguish new pages from repeats and document its actual provider delivery guarantees.

A 2xx response records gateway acceptance, not delivery or human engagement. Failed requests keep bounded retry attempts/backoff; after five attempts they dead-letter. Primary/secondary ambiguity queues the independent fallback. Gateway callbacks arriving during a send retain their evidence and acknowledgement independently of lease completion. Outgoing failures never log or persist provider bodies/tokens.

## Authenticated gateway callbacks

`POST /api/v1/callbacks/primary` uses `NOC_PAGING_CALLBACK_TOKEN`; `/fallback` uses `NOC_FALLBACK_PAGING_CALLBACK_TOKEN`. These differ from outgoing credentials. Production also requires `NOC_PAGING_CALLBACK_WORKSPACES` to explicitly include the workspace UUID. Use `_FILE` secret loading on the API process.

```json
{
  "callback_id": "gateway-event-1",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "notification_id": "70000000-0000-4000-8000-000000000001",
  "recipient_id": "20000000-0000-4000-8000-000000000001",
  "state": "acknowledged",
  "state_version": 3,
  "occurred_at": "2026-11-03T12:04:00Z"
}
```

Use `delivered`, `failed` or `acknowledged`. Callback identity/content are durably deduplicated; identical retry returns the saved result, changed content conflicts. Delivery versions cannot regress. A human acknowledgement must match the attempted recipient and their current membership. Timeliness is measured at local receipt time, so an earlier source timestamp cannot turn a late acknowledgement into an on-time one. Source timestamps outside the admitted interval require reconciliation. Delivery callbacks cannot alter worker leases or claim human engagement.

The gateway must durably retry callbacks when the API is unavailable. A compromised callback credential can falsify evidence for its enrolled channel/workspace, so custody and gateway audit remain part of the installation trust boundary.

## Qualification sequence

On an isolated local installation, prove primary delivery and acknowledgement, deadline-driven secondary engagement, fallback on ambiguous delivery, fallback retry identity, callback replay/conflict, recipient/route revocation, exact shift end, maintenance expiry, callback arrival during a send and process restart. Repeat with another workspace/site and verify rejected foreign callbacks. Run the [independent watchdog](WATCHDOG.md) from a separate host while the NOC API/database and primary gateway are stopped. Record actual gateway/device/human evidence before accepting AC-13.
