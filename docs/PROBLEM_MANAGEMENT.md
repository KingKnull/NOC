# Incident relationships and owned problem investigations

Implemented in schema 015. This is part of the on-premises NOC application: records, review evidence, identities and operation remain inside the installation. See [build status](BUILD_STATUS.md) for verification and [the API contract](../api/openapi.json) for callable routes.

## Independent signals and incident relationships

An incident can retain explicit references to additional source alerts, related incidents, problem investigations, changes and carrier cases. Alert references are `grouped-signal`; incident references are `related` or manually identified `recurrence`; problems are `investigation`. Changes and carrier cases use local `system_ref`/`record_ref` text identifiers with `change-reference`/`carrier-case` relations. They are never fetched or sent to another system. URL-like references and mixed internal/external reference shapes are rejected.

Grouping preserves each alert's occurrence, source state, acknowledgement, maintenance and paging behavior. It does not merge incidents, suppress notifications, infer a root cause or recover source faults. Operators can validate restored service while a source condition still fires, provided they record why the complete current group supports that conclusion.

| Operation | Behavior |
| --- | --- |
| `POST /incidents/{id}/link` | Record immutable type, target, relation, reason, actor, original site and audience |
| `POST /incidents/{id}/retire-link` | Retain the original relationship and add retirement evidence; repropose to reclassify |
| `GET /incidents/{id}/links` | Authorized outgoing and incoming relationships; 1–100 items, default 25, UUID cursor |
| `GET /incidents/{id}/link-review` | Current complete additional-alert cohort fingerprint for restoration review |
| `GET /problems/{id}/incidents` | Authorized incident backlinks to an investigation |

All routes begin with `/api/v1/workspaces/{ws}`. Mutations require CSRF and the current parent `If-Match`; stable `Idempotency-Key` retries preserve the original result while rechecking current authority. Related incident pairs are unique in either direction. A change/carrier record may be referenced by several incidents. Primary alerts cannot be added again. Firing alerts cannot be attached to a resolved/closed incident without explicitly reopening it. A live incident cannot be linked to a closed problem until the problem is reopened.

Every relationship read authorizes both current endpoints and the original relationship site/audience before paging. Hidden targets do not produce output rows, cursors or target metadata. Generic parent histories retain only opaque relationship IDs and types. Link tables stay outside generic collections, workspace snapshots and handover snapshots. A site-specific problem can contain only same-site incidents; a whole-workspace problem can investigate several sites and is readable only by whole-workspace members.

Resolution and closure of an incident with additional grouped alerts require `group_validation` and `group_review_hash`. The fingerprint covers current active alert-link versions, target-alert versions and the primary alert version when present. A changed source record or link requires another review. Partial authority yields no fingerprint and blocks grouped closure, including cached retries. If any active grouped-alert relationship is restricted, restoration/closure evidence and the corresponding timeline entry inherit that audience, including nested handovers. Incidents without additional grouped signals keep their original transition behavior.

## Accountable problem workflow

Create a `problems` record with summary, current engineer/lead/admin owner, observed impact, residual risk, action plan and future target deadline. Site and service are optional: an empty site denotes a whole-workspace investigation, and a selected service must be currently accessible and compatible with that site. Target commitments accept timezone timestamps up to 365 days ahead.

Stages are `open`, `investigating`, `mitigating`, `verification`, `closed`. Investigation owners and leads/admins control investigation actions. Scoped responders can add notes; selected task owners can complete their own engineering tasks. Current membership, role, site and audience apply before mutation replay. Reassignment preserves the existing deadline. Rescheduling and reopening require explicit reasons and deadlines.

| Actions on `/problems/{id}/{action}` | Required operational evidence |
| --- | --- |
| `assign`, `reschedule`, `transition`, `note` | Explicit accountable owner, deadline/reason, stage evidence or audience-aware note |
| `analysis` | Method, hypothesis, suspected/probable confidence, evidence and audience |
| `confirm-cause` | Current hypothesis hash, independent lead/admin and validation evidence in the hypothesis audience |
| `withdraw-cause` | Explicit reason in the existing cause audience |
| `workaround`, `approve-workaround`, `retire-workaround` | Proposed procedure/evidence/review deadline; independent lead/admin validates the current proposal hash; explicit retirement |
| `create-task`, `task-owner`, `task-transition` | Corrective/preventive objective, validation criteria, current accountable owner, due time and audience; completion evidence or cancellation reason |
| `verify` | Confirmed cause, completed corrective work, restored linked incidents, current cohort hash, baseline evidence and 24–2160 hour window |
| `request-close`, `close` | Explicit closure basis and evidence, followed by a separate lead/admin review of the request hash and current cohort |
| `reopen` | Reason and new target deadline; prior closure and investigation evidence retained |

Five Whys, fishbone, fault tree, timeline and other methods are recorded evidence classifications. Analytical diagram editors are not implemented. Hypotheses carry immutable revision/hash and actor/time provenance. A pending replacement hypothesis preserves the previous confirmed evidence. Confirmation requires a different authorized person; confidence is never automatically promoted to confirmed. Explicit withdrawal preserves history.

Workarounds retain proposals separately from independently reviewed procedures. The known-error library is a filtered problem projection (`GET /problems?known_error=true`), with ordinary scoped metadata search and paging. `known_error` means a confirmed cause and reviewed workaround are retained; `known_error_usable` additionally requires the workaround review deadline to remain current and its evidence to be readable. An expired procedure remains historical evidence. Restricted analysis, cause, workaround, closure and task bodies are removed from unauthorized responses, histories and nested handovers.

## Verification and closure

Corrected closure requires at least one completed corrective task, no active corrective/preventive commitments, a confirmed cause, at least one linked restored incident, an elapsed verification window and independent review. The cohort fingerprint includes every active incident relationship, linked incident revision and retained task revision. Changing any linked incident or task invalidates the previous verification. Investigation changes clear pending verification/closure requests; notes remain append-only evidence.

Accepted-risk closure requires explicit residual-risk acceptance, reviewed evidence, no active tasks or open linked incidents and a separate reviewer. It can close an investigation with an unknown cause; it does not manufacture corrective completion or confirmed root cause. The accountable owner and closure requester cannot approve their own closure. Corrected closure also requires a reviewer different from the verification initiator.

Verification evaluates the manually linked investigation cohort. It does not search the entire estate for recurrence, detect unlinked failures or prove future recurrence prevention. Operators must include relevant incidents and record validation evidence. Retiring an incident relationship changes the cohort and requires renewed review.

## Evidence, console and budgets

`GET /problems/{id}/investigation` returns authorized tasks and newest append-only history, with `before_version`/`next_cursor` paging (default 25, maximum 100). A full authorized cohort fingerprint is included for engineering reviewers; partial scope yields `review_available=false` without hidden IDs or counts. PostgreSQL history privileges deny update/delete. Forced workspace RLS and composite foreign keys protect problem ownership, internal links and tasks. Link provenance cannot be rewritten or resurrected after retirement.

The console provides Problems & known errors, investigation-stage filters, enrolled owner selection, hypothesis/workaround review, corrective work and verification/closure controls. Incident detail includes paged relationship search and complete group-restoration validation. Handover snapshots retain scoped problems and authorized tasks; workspace archival blocks open investigations and active problem commitments.

Budgets are 100 active/500 retained relationships per incident and per problem backlink cohort, 200 retained tasks per problem, and 2,000 problem tasks per handover. Reviews reject oversized cohorts without partial conclusions. These bounds are synchronous engineering limits, not qualified enterprise capacity. No retention/removal policy for this evidence is implemented.

Backend HTTP/domain/race and PostgreSQL schema tests are tracked in the verification record. Real pgx/RLS, browser accessibility, local-system references, operator exercises, retention/storage behavior and enterprise capacity remain qualification work. Native change approval/execution, carrier communications, automatic recurrence analytics and structured analytical diagram editors remain future work.
