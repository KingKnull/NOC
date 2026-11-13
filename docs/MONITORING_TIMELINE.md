# Retained monitoring profile and detector timeline

Implementation 0.1.0 · schema 016 · B-08/B-11 and F-014. Asset investigation includes a paginated, append-only history of approved monitoring context and detector state changes. It complements [check receipts](MONITORING_HISTORY.md), [qualified templates](MONITORING_TEMPLATES.md) and [scheduled coverage alarms](COVERAGE_ALARMS.md).

## Meaning of retained events

| Entry kind | What it records |
| --- | --- |
| `profile_proposed` | A reviewed proposal's expected checks, budgets, alarm settings, request actor/time and optional template provenance; it is not active approval |
| `profile_activated` | Independent approval and activation of the next device profile revision, with immutable checks/settings/hash and template mapping provenance |
| `detector_transition` | An evaluated change in check evidence, pending-gap continuity/timers or firing state, with before/after state and the applicable profile snapshot |
| `detector_baseline` | A first journal observation of existing detector state when no earlier transition journal exists |
| `detector_retired` | Configuration retirement of an old detector during approved profile replacement or detector removal, preserving old profile/timers/alert identity |

Detector states are `not_observed`, `clear`, `pending`, `firing`, `retired`. `clear` means the coverage detector has no current gap alarm/timer; it does not certify device or service health. Coverage states separately describe recent sample/query evidence, such as current, never observed, stale, missing, disabled or error. `gap_since` records when an evaluator first established continuity, not the beginning of a device outage.

Pending continuity, eligibility, firing, receipt-driven recovery and resume resets remain explicit. Fresh evidence that resets a pending timer or recovers an active alarm commits its observation receipt, detector change, alert recovery and journal entry together. The journal references the matching device's receipt and original sample/query timestamps. Duplicate/stale receipts do not replay these transitions. Repeated scans and additional good receipts that leave detector state unchanged do not generate a journal entry for every poll.

Initial alarm creation records the original routing decision and maintenance reference when applicable. Later routing changes and actual notification attempts retain their separate alert/paging evidence. The journal does not reconstruct all maintenance intervals or assert gateway delivery.

Approved profile replacement retires former detector state before recording the new activation. Retirement preserves the previous profile and timers and explicitly differs from recovery through recent check evidence. Pending proposals preserve current detection. A workspace pause creates no invented device-evaluation timestamps; the existing workspace lifecycle remains its authoritative pause record. The first resumed evaluation records a pending-continuity reset when applicable.

Schema 016 does not backfill old proposals, activations or deleted timer state. Existing detectors produce a baseline when first observed with unchanged state. Existing meaningful state changes are recorded from their retained before state. Historical `gap_since` and alarm references remain evidence from the old live state; their presence does not prove a complete earlier journal.

## Ordering, API and access

`GET /api/v1/workspaces/{ws}/assets/{id}/monitoring-timeline` requires current workspace/device read access and each entry's original recorded site scope. Suspended/archive reads follow existing lifecycle role rules. Disabled connectors do not erase retained monitoring evidence. Entries are excluded from generic collections and workspace/handover snapshots and loaded through the dedicated indexed API.

| Query field | Behavior |
| --- | --- |
| `limit` | 1–100, default 25 |
| `entry_kind` | Blank selects all; `profile` selects proposals/activation; `detector` selects detector events; exact entry kinds are also supported |
| `check_key` | Optional exact concrete source check; profile events have no single check key and are excluded by this filter |
| `cursor` | UUID from the preceding response's `next_cursor`, bound to this device, original-site authority, check and event-type scope |

A per-device transaction sequence orders retained entries descending. The sequence counter and journal append share the workspace transaction with the underlying operational change. Equal recorded timestamps retain a definite sequence, including retirement followed by activation. Failed mutations roll back records and counter allocation; stable successful mutation retries produce one journal effect. An unavailable or mismatched cursor returns 400 without disclosing another record. Changing a filter or refreshing newest history starts a new page chain.

Recorded local times use PostgreSQL microsecond precision. Source sample/query clocks retain their original precision. PostgreSQL indexes cover device/sequence, exact check/sequence and event kind/sequence. Queries retrieve only one bounded page, rather than loading the entire workspace history. These indexes and synchronous bounds do not establish a measured enterprise storage or throughput limit.

The API rebuilds positive nested metadata projections. Profile reasons, qualification narratives, full source bodies, source host/connector identities, credentials and arbitrary future fields are excluded. Expected check keys, freshness budgets, alarm settings, definition fingerprints, template IDs/revisions, approved/request actors and times remain available as monitoring context. Optional alert, receipt and maintenance references are evidence identifiers and are never fetched from an external service.

## Database and console behavior

`monitoring_entries` is append-only for runtime credentials. Forced workspace RLS and composite foreign keys protect asset/source, alert/device and receipt/device attribution. The recovery receipt relation is deferred until transaction commit because the journal and receipt can be inserted in either order within the same successful transaction. Missing or mismatched receipt evidence fails the transaction. `monitoring_entry_sequences` permits only monotonic increments while retaining immutable workspace/device identity; runtime deletion and boundary updates are denied.

In asset investigation, open **Inspect profile and detector timeline**. Select all history, profile history or detector history; optionally filter one exact check. Each event shows its meaning, actor/time, before/after detector state, gap eligibility and retained approved profile. Expanded evidence shows checks/budgets and local sequence/definition/template/alarm/recovery references. Newer/older controls preserve the page chain. The panel retains the existing graphite/cyan/mint console surfaces and evidence hierarchy. No external UI references or assets are required.

## Verification and remaining work

Six Go/domain/HTTP cases cover profile/detector cycles, source-receipt recovery, no amplification from fresh/retried observations, retirement/replacement provenance, tied-clock ordering, exact type/check and current/original-site paging, concurrent mutation retries, transaction rollback, baseline/resume semantics, template mappings, positive nested projection and frozen initial maintenance routing. PostgreSQL checks exercise per-device sequence ordering, FK constraints, runtime append-only/counter permissions and receipt/device transaction consistency. Full-suite results are recorded in [build status](BUILD_STATUS.md).

This is evaluated monitoring history, not an availability denominator. Unobserved periods, worker gaps, full paused/maintenance interval reconstruction, aggregation/downsampling and genuine service SLIs remain separate work. No retention/deletion policy is implemented for receipts or journal entries. Storage continues to grow; define retention tiers and legal holds, protect recovery references, measure index/storage growth and qualify recovery before enterprise rollout.

Install matching schema 016 binaries and runtime grants during measured maintenance. The composite receipt-identity constraint needs qualification against retained table size and ingress buffering. Live PostgreSQL/pgx/RLS concurrency, interprocess restart/rollback, browser/accessibility, source clocks and enterprise storage/load remain unverified.
