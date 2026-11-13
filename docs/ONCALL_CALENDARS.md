# Recurring on-call calendars

Implemented in the Go API/paging engine and React console on 3 November 2026. This extends [response coordination](RESPONSE_COORDINATION.md) and F-018/F-020. Real pgx, browser, gateway, failure and enterprise-load qualification remains open; this is not acceptance of AC-13/AC-29.

## Operator workflow

1. Enroll two distinct, active responders whose current membership covers the selected workspace/site. Viewers cannot be assigned.
2. In **On-call coverage → Plan on-call shift**, choose **Recurring weekly duty**. Set the site, primary/secondary responders, timezone, dates, weekdays, local hours and change reason.
3. Review the generated duty shifts and every skipped date. Correct invalid hours or choose an explicit daylight-saving decision. A valid preview is required before saving.
4. A different lead/administrator reviews the stored calendar, responder assignments and exceptions, then approves it. Approval checks real occurrence overlaps, not merely the calendar's overall date range.
5. Use **Coverage calendar** to inspect a seven-day window for the selected site. Missing duty, overlapping duty and currently unavailable responders remain visible. Paging routes are provisioned and tested separately.

The start/end dates are local **start dates**, with the last date inclusive. Each actual UTC shift is half-open `[start,end)`: the incoming shift can start at the exact instant the outgoing shift ends. Overnight shifts use **Duty ends the next day**. A shift may span at most one local day; its actual duration may be 23, 24 or 25 hours during clock changes. Unusual resolved durations above 26 hours are rejected.

An approved exact-site shift takes precedence over whole-workspace duty. Outside that site's actual recurring occurrences, whole-workspace duty can provide coverage. A date range is not evidence of continuous coverage. Responders must still hold current eligible membership at dispatch time.

## Rotation and exceptions

Weekly rules repeat every 1–8 weeks. An explicit Monday anchor defines the rotation; `week_offset` selects its zero-based duty week and must be less than `interval_weeks`. For alternating responder pairs, create independently reviewed rules with the same anchor, repeat interval of two weeks and offsets 0 and 1. Their actual occurrences must not overlap within the same site.

Every exception selects a unique date actually scheduled by that rule and includes a reason. **Skip** removes that occurrence; **Change the hours** replaces the local hours for the same responder pair. The entire rule, exceptions and UTC expansion are approved together. Exception hours cannot overlap another occurrence.

For a holiday or emergency replacement with different responders, skip the date in the reviewed recurring rule and request an ordinary absolute shift for the replacement pair. That shift receives its own independent approval and existing membership foreign-key checks. These are explicit reviewed exceptions, not an automatic national holiday catalogue.

Definitions have at most 366 local start dates; resulting coverage must end within 366 days of submission. There must be at least one non-skipped occurrence and a future end. Renew coverage deliberately before expiry. Use [atomic replacements](ONCALL_REPLACEMENTS.md) to keep current duty in place while reviewing a changed rota, independently approve one scheduled cutover, and explicitly accept any lost duty periods. Approved definitions are retained. Provider-calendar synchronization remains future work.

## Timezone and clock changes

Use an IANA region such as `Africa/Tripoli`, `Europe/London` or `America/New_York`, or `UTC`. Host-local timezone aliases and filesystem paths are rejected. Go embeds its timezone database, so the compiler works without fetching timezone data or requiring a public-cloud service.

`ambiguous_time` is required: `reject` requires corrected hours when a wall time repeats, while `earlier` and `later` select the corresponding actual instant. `nonexistent_time` is required: `reject` requires corrected hours, while `skip` omits the entire occurrence and records the missing-time reason. The compiler never silently normalizes a missing wall time. Half-hour changes are supported as well as one-hour changes.

Preview returns the normalized rule, frozen UTC occurrences, skipped-date evidence and a SHA256. Submission binds that preview fingerprint. Approval recompiles against its current timezone database and rejects a changed expansion. Once approved, dispatch uses the stored UTC instants rather than recalculating them from later timezone data. A timezone-rule change requires deliberate new review.

## Local API

`POST /api/v1/workspaces/{ws}/oncall-calendar/preview` requires configure permission, current workspace/site access, JSON and the session CSRF token. Its body contains `site` and a `recurrence_json` **string** containing a rule such as:

```json
{
  "schema_version": 1,
  "frequency": "weekly",
  "timezone": "Africa/Tripoli",
  "starts_on": "2026-11-09",
  "ends_on": "2027-01-29",
  "anchor_date": "2026-11-09",
  "interval_weeks": 1,
  "week_offset": 0,
  "weekdays": [1, 2, 3, 4, 5],
  "start_time": "09:00",
  "end_time": "17:00",
  "ends_next_day": false,
  "ambiguous_time": "reject",
  "nonexistent_time": "reject",
  "exceptions": [
    {"date": "2026-12-25", "action": "skip", "reason": "Separately reviewed holiday duty"}
  ]
}
```

Serialize that object into `recurrence_json`; do not send it as an object field. Use the preview's `sha256` as `calendar_preview_sha256` when creating `oncall_schedules` through the existing create endpoint. Supply `name`, `reason`, `site`, `primary_id` and `secondary_id`. Omit absolute `starts_at`/`ends_at`; the backend derives them from the frozen occurrences. Absolute and recurring request modes cannot mix. Unknown/duplicate rule fields, malformed clocks, unscheduled/duplicate exceptions, mixed modes and stale preview hashes are rejected.

The existing `approve`/`cancel` actions retain CSRF, separate-reviewer, optimistic `If-Match`, audit and idempotency semantics. Creation retries recheck current responder authority before returning cached results. The [OpenAPI contract](../api/openapi.json) defines `WeeklyDutyRule`, `OncallScheduleDraft`, `CompiledDutyCalendar` and `OncallCalendarProjection`.

`GET /api/v1/workspaces/{ws}/oncall-calendar?site=Tripoli%20DC&from=2026-11-09T00:00:00Z&to=2026-11-16T00:00:00Z` projects approved duty in one transaction. Explicit timezone timestamps are required; a window spans at most 32 days and 2,048 intersecting occurrences. Unknown/repeated parameters are rejected. Oversized projections return 413 without partial results. Site-scoped callers must select an authorized site; an empty site selects whole-workspace duty only.

Segments return `covered`, `coverage_gap`, `ambiguous_coverage` or `recipient_unavailable`. Both tiers must have current eligible responder authority for a `covered` segment. Results reflect currently approved schedules and current membership at `as_of`, including when displaying earlier dates; they are not historical service availability or a promise that future memberships will stay active. Notification route validity and actual gateway delivery are not evaluated by this endpoint.

## Paging and installation compatibility

Before the first delivery attempt, every intent captures its route/schedule IDs and versions, recipient and exact duty occurrence start/end. Subsequent retries recheck that occurrence as well as policy/recipient authority. An expired occurrence remains held even when the same recurring schedule has another active week. A fresh escalation stage can select current coverage; an old delivery identity never silently moves to a later occurrence. Existing legacy absolute-shift intents retain their previous policy binding.

Schema remains 020: the normalized rule, evidence and expansion are retained inside the existing schedule JSON alongside the existing primary/secondary membership foreign keys. Existing full-table backup and exact original-row recovery checks therefore preserve the complete calendar content. No extra recovery table or migration is introduced.

Deploy API, workers and console from the same build. Drain and stop older workers before admitting recurring calendars. An older worker interprets schedule date envelopes as continuous absolute coverage; mixed builds and rollback to older binaries with recurring rows are unsupported. The disconnected/upgrade/rollback release gates remain open. Do not present syntax checks or metadata compatibility as commissioning evidence.

## Verification and remaining qualification

Go tests exercise local hours across DST, gap/fold choices, half-hour folds, overnight/local-day durations, alternating weeks, skipped/hour exceptions, strict JSON, normalized fingerprints and tamper rejection. Domain/HTTP/race cases exercise preview binding, independent/concurrent approval, real occurrence overlap, skipped-date replacement, exact handoff, later-week retry fencing, global/site precedence, current responder revocation, cache replay authority, invalid/foreign queries and projection budget rejection.

The React editor, stored-definition review and seven-day coverage panel passed strict TypeScript checking, the Vite production build and separate syntax checks. An actual Chrome probe fails on prohibited socket operations. Browser rendering, keyboard/accessibility and responsive interaction checks require a permitted test host. Run the full live PostgreSQL/pgx and gateway/operator exercises before acceptance. [Atomic replacements](ONCALL_REPLACEMENTS.md) now have implementation evidence; live handoff/withdrawal, capacity, reviewed final-stage resend qualification, external calendar delivery and holiday catalogues remain unqualified or unfinished.
