# Retained check evidence

Implementation 0.1.0 · schema 013 · B-08/B-11 and F-014. Asset investigation now includes a paginated history of device-attributed check receipts. Use it alongside [current monitoring coverage](MONITORING_COVERAGE.md), [qualified templates](MONITORING_TEMPLATES.md) and [scheduled gap alarms](COVERAGE_ALARMS.md).

## What each entry means

New receipts retain the validated device identity, original site, original local admission time, source query/sample clocks, source status, accepted/stale/rejected disposition and rejection reason. They also freeze the profile revision/hash, whether the check was expected, its freshness budget and any applied template ID/revision. An observation admitted under profile 1 remains evidence for profile 1 after profile 2 activates.

Telegraf receipts also retain the internally validated accepting `collector_definition_hash`, exposed as metadata in history. Legacy/source-neutral entries return an empty hash and retain their original evidence. Configuration replacement and exact retries cannot rewrite that provenance. Rejected Telegraf operational transactions leave no new coverage receipts or history, even when raw samples were accepted by the external store. See [admission evidence and limits](../artifacts/verification/collector-admission-020.json).

Admission times use PostgreSQL's microsecond precision; original source query/sample strings retain full precision. Pages order by admission time descending, then receipt UUID descending for timestamp ties. A later page anchors to the last receipt on the preceding page. Newly admitted observations appear when refreshing the first page. A replay retains its original receipt and produces no additional historical entry; changed identity content remains an idempotency conflict.

Only validated current source/device/site bindings receive device attribution. Unmapped or site-conflicting receipts stay retained ingress evidence and are excluded from a device history. Unexpected checks and clock/order rejections with a valid device binding are included with their original disposition. A rejected observation never advances current check coverage.

Receipts from earlier builds have no trusted historical device attribution. Schema 013 leaves these immutable and excludes them instead of joining their source identity to today's asset configuration. An empty history does not establish an absence of earlier observations.

## Access and API

`GET /api/v1/workspaces/{ws}/assets/{id}/coverage-history` requires current workspace/device read access and the receipt's original recorded site scope. Both scopes are checked on every page. An unscoped authorized member can inspect retained evidence for the whole workspace; a site-scoped member sees only admissions recorded within their authorized sites. Suspended/archive reads retain the existing lifecycle role rules. Disabled sources do not erase device history.

| Query field | Behavior |
| --- | --- |
| `limit` | 1–100; default 25 |
| `check_key` | Optional exact concrete source check key; blank selects all retained keys, including earlier profile checks |
| `cursor` | Previous response's `next_cursor`, a receipt UUID bound to this workspace/device/check/current site scope |

Responses contain `asset_id`, `as_of`, `items`, `next_cursor` and the evidence definition. An unavailable cursor returns 400 without revealing another receipt. Change the filter or refresh newest evidence to begin again. PostgreSQL indexes bound chronological device queries and exact-check queries; the API does not load a workspace's entire receipt history.

The response uses an explicit metadata allowlist. It excludes source host identities, full receipt bodies, hashes of ingress payloads, metric values, profile reasons, qualification narratives and credentials. The console loads history when the operator opens it, provides exact-key filtering and next/previous pages, and shows exact source clocks/receipt identities on request. Changed operator role/site scope remounts investigation so previously rendered evidence is cleared.

## Limits and qualification

This is receipt evidence, not a detector-state transition timeline or availability report. Missing time intervals cannot be interpreted as healthy, failed or monitored time. Schema 016 now retains profile proposals/activation and evaluated detector baselines/transitions/retirement, including receipt-driven recovery and initial maintenance routing. See [monitoring timelines](MONITORING_TIMELINE.md). Complete maintenance/pause intervals, aggregation/downsampling and qualified availability denominators remain separate work. Receipt retention/deletion is not implemented; storage continues to grow and runtime credentials cannot update or delete receipts. Define retention/holds and measure storage/index growth before a large deployment.

Four Go/domain/HTTP/race cases cover original admission/profile preservation, dispositions, duplicate exclusion, chronological/tied pagination, exact-check filters, current/original-site authority, safe projection, legacy exclusion and invalid/foreign cursors. PostgreSQL checks execute the implemented keyset SQL and verify timestamp/UUID ordering, exact-check/site filtering, indexes, immutable runtime permissions and cross-workspace attribution foreign keys. These checks do not establish live pgx/pooling or production capacity.

Install schema 013 with matching binaries during controlled maintenance; creation of indexes on retained receipts needs a measured installation window. Qualify live pgx/RLS concurrency, source clocks, browser/accessibility, retained storage and recovery before pilot use. See [build status](BUILD_STATUS.md) for the full release gates.
