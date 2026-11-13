# Atomic on-call replacements

Implemented on 3 November 2026 for F-018/B-12. This extends [weekly calendars](ONCALL_CALENDARS.md) and [durable response coordination](RESPONSE_COORDINATION.md). It supports ordinary absolute shifts as well as recurring calendars. Schema remains 020. Live PostgreSQL/pgx, browser, gateway/operator and installation qualification remains open; this is not AC-13/AC-29 acceptance.

## Draft and independently review the handoff

1. Open the approved source duty and select **Plan reviewed replacement**. Keep its workspace/site; choose the incoming responders, an explicit future handoff time, the replacement hours/calendar and a reason. Existing responders and the rule are copied into the editor where they remain eligible.
2. Save the request. The source duty is unchanged while the new request is reviewed. The request binds the source's current version and both duty definitions; it retains the computed coverage change.
3. A different lead or administrator reviews the responders, source version, cutover and added/removed duty periods. If any source duty is removed, the approver must enter an explicit reason for accepting the lost coverage. Record actual alternate cover or the accepted gap; a whole-workspace fallback alone is not proof of a successful handoff.
4. Select **Approve atomic handoff** before its scheduled time. The source's effective end and incoming duty's effective start commit together with audit, UI cursors and mutation state. A stale source, conflicting third schedule, changed definition, ineligible recipient, expired cutover or missing review/acceptance rolls back the complete change.
5. Inspect the scoped **Coverage calendar** and exercise the real operator/gateway handoff. Approved incoming duty is shown as `scheduled` before activation. The source is shown as `replaced` once its cutover arrives. These are duty lifecycle states, not gateway-delivery or service-availability measurements.

An exact source version is required. Several drafts may target the same approved source, but only one can commit from that version. Another approval makes competing drafts stale. A source with a committed replacement cannot receive another competing handoff. Withdraw the planned handoff first if it must be changed, or deliberately plan a later replacement from the incoming approved record.

## Coverage comparison and clock boundaries

The replacement keeps the source workspace/site. It may change primary/secondary responders, hours, calendar or exceptions. New responders must have current, active, eligible membership when the request is created, independently approved and dispatched. Creation/approval retries recheck current authority before returning cached results. Source responders need not remain eligible merely to repair a broken rota; the coverage comparison describes the approved **source duty policy**, not proof that its old responders are currently available.

The review compares the source's remaining actual duty windows with the incoming actual windows after cutover. Weekly occurrences, skipped dates, changed hours, earlier/later clock decisions and overnight duties are included. Added or removed duty periods are exact UTC intervals. Interval totals round upward to whole seconds, so even a fractional loss cannot disappear from the required acceptance. Overlapping/touching windows are merged for the comparison only; frozen original calendar occurrences remain unchanged.

The comparison does not credit other schedules, whole-workspace fallback or gateway delivery as equivalent cover. If operations intentionally remove duty, the independent approver records that decision explicitly. Preserving source duty does not mean filling pre-existing calendar gaps or extending an expired source beyond its original committed horizon. Review the full scoped calendar and provision approved routes separately.

Duty is half-open: source coverage ends at cutover and incoming coverage can begin at that exact instant. Before the boundary the source remains effective; at/after it the source cannot be selected. Recurring incoming duty is still limited to its actual selected occurrences after activation. Both ordinary shifts and calendars must end within 366 days of submission/approval and span no more than one year.

The backend commits the time bounds during approval. Activation does not depend on a scheduler job firing at the boundary, a browser staying open or a subsequent write. The existing workspace transaction lock serializes competing domain commits; real concurrent pgx/failover and clock behavior still require qualification on the installed host.

## Attempted pages and withdrawal

Scheduling or withdrawing a future cutover changes the source record version but leaves its original approved routing identity frozen. A page already attempted by that source keeps its original schedule/recipient/occurrence and deduplication identity until the source's effective cutover. Ordinary definition changes, cancellation, member revocation and original occurrence expiry still stop retries. A future week never silently inherits an old attempted delivery.

At cutover, old attempted pages become held as `attempted_policy_unavailable`; they are not silently redirected to the new responders. Newly created/unattempted intents and escalation stages select current effective duty. Original acknowledgement/fallback deadlines are never extended by replacement, withdrawal or retries. Gateway acceptance, delivery and human engagement remain distinct evidence.

Cancelling an **approved incoming replacement before cutover** withdraws the planned handoff. The backend removes the matching source retirement metadata and cancels the incoming record in the same transaction, preserving the source's frozen routing identity. Restoration requires the unchanged approved source version/link/binding from the committed handoff. A changed/inconsistent approved source fails rather than being rewritten. An already explicitly cancelled source remains cancelled; withdrawal never revives it.

Cancelling an incoming replacement **at or after cutover** cancels that duty without restoring the retired source. Cancelling a draft does not touch its source. Explicitly cancelling the source itself can end current cover early; its separately approved incoming replacement still activates at the planned time. Review the outbox and scoped coverage after intentional cancellation. A previously retired or cancelled rota is never automatically made operational again.

[Reviewed final-stage resends](PAGING_RECONCILIATION.md) now implement the separate reconciliation workflow: a different reviewer explicitly accepts duplicate-page risk, preserves the original group/deadlines and authorizes a new delivery identity with exact current coverage. Atomic duty replacement alone does not authorize resending a possibly delivered page under its existing key. Live SQL/gateway/browser and matched-build qualification remain open.

## Local API contract

Use the existing authenticated collection endpoint:

```text
POST /api/v1/workspaces/{ws}/oncall_schedules
```

The ordinary absolute or recurring draft fields remain mandatory. Add these **three text fields together**:

```json
{
  "replaces_id": "SOURCE_SCHEDULE_UUID",
  "replaces_version": "CURRENT_SOURCE_VERSION",
  "cutover_at": "2026-11-09T09:00:00+02:00"
}
```

Use real current identifiers/versions rather than the placeholders above. Recurring requests retain their `recurrence_json` and `calendar_preview_sha256`; absolute requests retain their `starts_at`/`ends_at`. The source must be approved in the same workspace/site, with no committed competing replacement. Current/future bounds, exact member scope and preview rules apply. The created row contains `active_from` and `replacement_review` but remains `requested`, so it provides no operational cover.

Approve using its current `If-Match`, session CSRF and stable mutation key:

```text
POST /api/v1/workspaces/{ws}/oncall_schedules/{replacement_id}/approve
```

```json
{
  "replacement_review_sha256": "SHA256_FROM_STORED_REPLACEMENT_REVIEW",
  "gap_acceptance": "Explicitly reviewed alternate cover or accepted source-duty gap"
}
```

Omit `gap_acceptance` when no source duty is lost; any loss requires a nonempty explicit reason of at most 4,000 characters. A review hash from another draft, an altered raw review, a changed source or a changed compiled calendar is rejected. Approval revalidates current target responder authority and exact same-site conflicts, excluding only the validated source it replaces.

The source retains its original definition plus `active_until`, `replaced_by_id` and frozen routing binding metadata. The incoming record retains its declared definition plus `active_from`, source reference/version, immutable review and accepted-gap reason. Current reads expose `duty_status`; raw stored `state=approved` remains a retained approval fact even after source retirement. The [OpenAPI contract](../api/openapi.json) defines `DutyReplacementReview`, `DutyReplacementApproval`, `DutyReplacementRecord` and the extended `OncallScheduleDraft`.

## Persistence and qualification

No new table or migration is introduced. Both existing primary/secondary membership foreign keys continue to apply. The source reference, source version and same-workspace/site relationship are validated inside the existing serialized workspace transaction. Frozen rules, exact review periods, time bounds, source links and routing bindings remain in the existing schedule JSON, covered by complete-table backup and [exact original-row preservation](ORIGINAL_ROW_PRESERVATION.md). Audit records retain scheduling/withdrawal changes and explicit gap acceptance.

Deploy API, workers and console as the same matched build. Drain earlier workers before admitting replacement metadata: older binaries do not evaluate the new activation/routing-binding contract. Mixed builds, rolling upgrades and rollback with these rows are not qualified.

Go domain/HTTP/race cases exercise draft isolation, exact cutover, same-source coverage preservation, lost-duty review/acceptance, raw-review tamper, current recipient authority/retry, two-row rollback, competing reviews, withdrawal, non-revival, fractional loss and routing-definition drift. A dedicated disposable-database/non-owner-role pgx test implements actual rollback, source restoration and new/old intent selection at committed cutover. It is explicitly skipped without `NOC_TEST_ADMIN_URL`; compilation is not execution evidence.

The React draft, review/acceptance panel and lifecycle labels have strict TypeScript/production-build checks. Browser/accessibility/keyboard/responsive behavior, real operator/pager acknowledgement, process failure, live SQL concurrency, clock changes and capacity still require measured host evidence. Continue the full [acceptance register](TESTING_AND_ACCEPTANCE.md); this capability does not complete the enterprise NOC specification.
