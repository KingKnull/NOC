# Major incident command and commitments

Implementation 0.1.0 · schema 007/008 · F-019 and B-14. This module extends incident state, scoped roles, optimistic versions and durable mutation retries. See [BUILD_STATUS.md](BUILD_STATUS.md) for qualification limits.

## Declare and coordinate

A lead/admin covering the incident's site declares major coordination on an unresolved incident. Record declaration criteria, observed impact/uncertainty, restoration priorities, a lead/admin commander, a distinct communications owner, an approved local war-room reference and a locally approved update interval of 300–7200 seconds. A priority alone does not automatically declare a major incident. The application does not invent contractual response targets.

Assignments must be active, eligible members of the same workspace and incident site. Foreign, inactive, view-only and out-of-scope identities fail validation. The commander and communications owner cannot be the same user. The local reference format admits identifiers such as `noc/major/core`; arbitrary channel URLs are not accepted.

The console adds command, deadline, workstream, review and log controls to the incident investigation panel. It uses the existing graphite surfaces and mint/cyan emphasis, with explicit overdue/role-reassignment markers. No external component inspiration or runtime assets are used. API requests validate current role/assignment before replaying cached mutation responses, so a replaced communications owner cannot continue retrying an old update as an authorized participant.

## Communications and decisions

Declaration establishes `next_update_at = declaration time + approved interval`. Reassigning command roles or moving the war room preserves the promised update time. A command handoff must record its reason and previous role identities.

An authorized communications owner, commander or lead/admin can record an issued stakeholder update with body, audience, local channel reference, recipient-group reference and issuance evidence. The server records the previous deadline, issuance time, whether the update was late and the next commitment. Only a recorded issued update advances the cadence. Decisions and ordinary incident notes do not reset it. Idempotent retries preserve the first issuance record and next deadline.

Issuance is **operator-recorded evidence**, not verified gateway delivery. The application does not send mail/chat messages through this action or claim recipients received them. Commission gateway delivery, approved recipient directories, executive/vendor/carrier routing and acknowledgement separately. Keep genuinely independent P1 paging and the [watchdog](WATCHDOG.md).

Command decisions record a body, rationale and explicit audience. Restricted bodies/evidence appear only to leads/admins, including in paged history and handover/task projections. Ordinary communications owners and task leads can record operational evidence. Audit records contain action/version/state metadata rather than copying restricted bodies.

Overdue state is computed from the recorded timestamps. The incident pane updates its deadline display every 15 seconds using the returned server time and elapsed browser time. Its record/as-of timestamp remains a snapshot; this display is not an independently monitored alarm or proof of delivery.

## Workstreams, reviews and repeated cycles

Leads/admins create owned technical or corrective commitments with objective, validation criteria and an explicit future UTC deadline within 365 days. There are at most 200 total task records per incident, including completed/cancelled tasks and generated reviews. Active command reserves one slot for its mandatory review, so ordinary task creation cannot consume that slot. A renewed command cycle is refused if no review slot remains; use a separately linked incident for further recurrence rather than deleting evidence. Technical workstreams require active major command; corrective actions can remain after closure.

Current task leads and leads/admins can record validated completion, cancellation or reopening with evidence. Reassigning an active task validates the replacement member, records the previous owner/reason and preserves its deadline. Technical tasks cannot reopen while command is stood down. A generic task transition cannot complete or cancel a formal review.

An incident can record restoration while command remains active. Closure requires command to stand down first. Stand-down requires a resolved/closed incident, no active technical workstreams, recovery evidence and an accountable review owner/deadline. It creates a distinct formal-review task for that command cycle. Reserve a task slot before standing down; task budget exhaustion blocks the transition atomically.

Review ownership can be reassigned without moving its deadline. The assigned review owner or a lead/admin records the formal review with body, audience, validation evidence and root-cause confidence (`unknown`, `probable` or `confirmed`). Completing the review task records the cycle and evidence in the append-only log. Restricted validation evidence stays restricted when the completed task is projected into the console or handover.

Reopening a stood-down incident permits role reassignment and explicit `resume-major` with a reason. Resume validates current command roles and starts a new cadence/cycle. Earlier review tasks remain independently pending; a later stand-down creates another review task. `record-review` can select a prior `review_task_id`, and completing that prior review does not satisfy the latest cycle's obligation. Corrective work remains assigned with its own deadline and validation record.

## Handover, archival and evidence

Handover snapshots include current in-scope workstreams and reviews, preserving the state/owner/deadline/objective at handover. Later completion or reassignment does not rewrite that snapshot. The task snapshot has a 2,000-row synchronous budget; exceeding it fails rather than silently omitting commitments. The existing handover acceptance workflow remains responsible for incoming ownership acknowledgement.

Workspace archival now blocks active major command, active workstreams (including corrective/review tasks) and scheduled reviews. A database trigger enforces the additional coordination gate alongside the existing restricted transition function. Whole-workspace administrators can inspect blocker counts. Resume operations to finish or reconcile outstanding work before archival.

The canonical coordination ledger has forced workspace RLS, composite incident references, actor identity and a unique incident-version sequence. The runtime role can append/read entries and cannot update/delete them. Workstream lead and command/review-owner foreign keys cannot cross workspaces. Current records retain command metadata; detailed decision/update/review bodies live in the ledger.

## API and verification

Use `GET /api/v1/workspaces/{ws}/incidents/{id}/coordination` for current command, tasks, computed overdue flags and the newest 200 permitted log entries. Its `next_cursor` is a positive incident-version value supplied as `before_version` for older pages. Restricted entries are excluded before page sizing. Every read checks current workspace/site membership, including retained-evidence roles for inactive workspaces.

The existing versioned incident action endpoint accepts `declare-major`, `command`, `stakeholder-update`, `decision`, `create-workstream`, `workstream-owner`, `workstream-transition`, `stand-down`, `review-owner`, `record-review` and `resume-major`. Bodies use string fields; see [the generated API contract](../api/openapi.json). All actions require CSRF and `If-Match` and support durable idempotency keys.

Six domain/HTTP/race cases cover separate roles, local references, scope/foreign identities, current-authority retry checks, unchanged handoff deadlines, late updates, restricted history/projections, paged evidence, task/review/archive gates, frozen handover, independent repeated-cycle reviews and reserved review capacity. Real PostgreSQL standalone checks verify workspace foreign keys, append-only grants and archival obligations. Live pgx/RLS/concurrent sessions, browser flows, stakeholder delivery and real incident exercises remain unqualified. Incident linked-record authority, approved recipient directories, automatic overdue routing and fuller post-incident/problem-management workflows remain later work.


## Related investigations

Schema 015 provides retained incident/alert/problem/change/carrier references and owned problem investigations with independent cause/workaround review, corrective tasks and timed closure evidence. These links preserve each independent source and incident state. See [problem management](PROBLEM_MANAGEMENT.md) for scope and review rules. Native change execution, carrier communications and automatic recurrence analytics remain future work.
