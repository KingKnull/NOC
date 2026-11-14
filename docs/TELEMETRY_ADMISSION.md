# Durable telemetry admission budgets

Implemented bounded admission and scoped visibility; operational qualification is open. This closes identified defects in the existing schema-021 admission prototype rather than replacing collection or the Go modular monolith.

## Source and dependencies

`backend/internal/platform/telemetry_capacity.go` owns deployment policy, integer token buckets and attempted-series reservations. `collectors.go` normalizes the approved collector batch, rechecks active workspace/credentials/configuration/profile, reserves in a separate durable transaction, then attempts external storage and the existing atomic operational evidence commit. `Store.With` serializes one workspace. Migration 021 and runtime grants retain quota metadata under forced workspace RLS and include it in matching raw recovery tooling. No dependency or migration is needed for this increment.

Actual gaps: policy files accept omitted/case-aliased fields and read before applying their bound; reservation accepts fewer samples than normalization; empty-registry NULL handling can mask SQL failures; retry rounding can overflow; cardinality retry uses the wrong scope; permanent batch costs can imply that waiting will help; operators have no scoped view of durable budgets.

## Minimal implementation and acceptance

1. Require complete, exact, duplicate-free UTF-8 policy JSON within 8 KiB; retain explicit defaults only when no file is supplied. Preserve valid canonical policy hashes.
2. Accept the existing 2,000-sample/256 KiB ingress envelope. Reject permanently impossible whole-batch burst/series costs separately, without debiting or dropping samples. Do not configure Telegraf to discard errors.
3. Propagate real SQL failures, validate retained metadata before expiry, handle NULL empty aggregates, and round waits without overflow. Clock rollback grants no new credits or earlier watermarks. Policy mismatch/corruption fails closed.
4. Keep both bucket scopes and attempted-series updates atomic; rejection commits no expiry cleanup. Repeated and failed/ambiguous external store attempts consume capacity with no refund. Normalized stored labels define series identity.
5. Add a current-engineer read-only capacity snapshot, bound to current collector version/configuration/asset/source/site. Project refill without debits, registry renewal, policy reset or operational changes. Hide workspace usage from site-scoped membership. Verify response semantics and discard stale UI requests, including A→B→A.
6. Execute focused unit/domain/HTTP/race, actual response interoperability, frontend, API contract and standalone PostgreSQL query/constraint/grant checks. Record native-browser and live pgx/RLS/concurrency/device/store/outage qualifications separately.

## Meaning and security boundary

These are configured attempted-write budgets, not measured installation capacity. A reservation is not proof of delivery or coverage. The attempted-series window is not metric retention, native WAL quota, disk headroom, queue emptiness, oldest queued age or source health. Replay attempts pay again. All API replicas/workers must load the same policy: a retained hash mismatch blocks admission and has no reset/bypass endpoint. Restrict configuration changes to the deployment process and preserve durable accounting during recovery.

Rate exhaustion returns 429 with Retry-After; cardinality Retry-After is an advisory earliest recheck for the limiting scope, not a guarantee the complete batch will fit. A batch that can never fit the declared bursts/series limit returns a separate 422: preserve the original batch and review batch sizing/deployment policy. Telegraf may retry this status; adding a discard/non-retryable setting is not a remedy. Any policy reconciliation, spool reconstruction, local disk quota or automatic backpressure redesign is outside this increment.

## Qualification

No declared enterprise scope or release gate is accepted by these source checks. Real multi-replica PostgreSQL locking/RLS, retained-state restore, VictoriaMetrics acceptance, Telegraf 1.40.3 retry/batching, sustained pressure/cardinality, browser/operator/accessibility and representative infrastructure outage/drain evidence remain required.

## Deployment and operator workflow

With no `NOC_TELEMETRY_CAPACITY_FILE`, API and worker startup use the explicit default profile in [the complete example](../deployment/telemetry-capacity.example.json). The example declares workspace 5,000 samples/s with a 20,000 burst, 8 MiB/s with a 16 MiB burst and 200,000 attempted series; collector 500 samples/s with a 5,000 burst, 1 MiB/s with a 2 MiB burst and 10,000 attempted series; a 30-day attempted-series window. These are starting configuration values, not a supported throughput envelope.

For a custom profile, mount one reviewed complete JSON file read-only into every API/worker replica and set `NOC_TELEMETRY_CAPACITY_FILE` to its mounted path. Startup rejects omitted/null/unknown/aliased/duplicate fields, noninteger/out-of-range limits, trailing JSON, invalid UTF-8 and files over 8 KiB. Collector limits must fit workspace limits. Do not edit retained hashes, delete buckets, refund tokens or discard series to bypass a policy mismatch. Preserve the loaded profile alongside matching schema-021 backups and restore metadata. Policy changes that differ from retained state require a separately designed and approved reconciliation process; this increment supplies no such authority.

An active engineer opens the existing collector panel and selects **Inspect telemetry admission budgets**. `GET /api/v1/workspaces/{ws}/connectors/{id}/admission-capacity` requires the current connector `If-Match`, current approved collector/asset/source/site binding and no query parameters. The PostgreSQL snapshot clock is read after acquiring the existing workspace lock. Site-scoped membership receives `workspace: null` and `workspace_visibility: restricted`; only collector figures and shared blocking status are visible. Missing a bucket required by retained series/other current quota state is invalid, rather than a new full burst.

Known zero credits, never-reserved full burst, clock rollback, policy mismatch and corrupt retained metadata are distinct. Credits use integer millionths (`token_unit: 1000000`), projected at the exact UTC snapshot. Registry counts include only attempts newer than `series_window_starts_at`; reading never renews/deletes entries or changes clocks. Earliest expiry can move forward after another reservation. Invalid series metadata exports null usage, not zero. A real query/scan error returns 503 without a guessed projection. Reservations and snapshots use explicit workspace predicates in addition to forced RLS.

The React/TypeScript panel keeps the existing graphite/mint surfaces, centralized typography and disclosure layout. Plain credit rows and exact UTC clocks distinguish configured allowance from operational evidence; no progress gauge implies health or qualification. Keyboard disclosure/refresh, nullable/error states, technical-value wrapping and RTL isolation reuse existing styles. A separate request lane rejects superseded refresh/version/configuration/authority and A→B→A results before and after asynchronous policy-hash verification. No external visual inspiration, dependency or framework change is used.

## Workload and capacity boundary

For `n` normalized numeric samples and `b` actual raw request bytes, each attempted external write costs `n` sample units and `b` byte units in both scopes. Distinct series are SHA256 identities of normalized stored labels; values, timestamps and discarded raw tags do not inflate series count. Repeat attempts still pay write cost and extend their last-attempt watermark monotonically. The complete envelope remains at most 2,000 samples and 256 KiB. Configured bursts can be smaller than a particular batch; permanent 422 and temporary 429 remain distinct.

The existing workspace lock, cardinality aggregation and MemoryStore cloning are deliberately preserved. No throughput, lock-latency, active-registry/database-size, disk reserve or multi-replica scaling claim follows from the declared default numbers. Measure sustained/burst/replay load, payload distribution, churn/expiry, PostgreSQL lock/scan time, external store outcomes, Telegraf batching/retry and outage/drain behavior before declaring a supported profile. Native WAL disk enforcement and metric retention/holds remain separate gaps.

## Verification evidence

[Machine-readable record](../artifacts/verification/telemetry-capacity-021.json) records source/hash identities, initial findings, final checks and unexecuted qualification. Unit/domain/HTTP tests cover exact parsing, integer refill/rollback, shared-scope concurrency, permanent costs, complete rejection snapshots, normalized identity/expiry, SQL failures, missing/corrupt state, no refunds, scoped visibility and current authority. Captured actual Go handler output supplies frontend parser/hash/markup interoperability. Standalone PostgreSQL runs the actual aggregate and real constraints/grants/rollback/recovery-schema checks; standalone does not qualify live pgx, concurrent-session locking or RLS row filtering.

Prepare the hydrated fixture with `node scripts/smoke-admission-capacity.mjs --prepare`; omit `--prepare` on a browser-enabled host. It exercises StrictMode lifecycle, refresh ordering, authority/A→B→A, version headers/rejection, restricted views and failed reads using a deliberately unordered fixture transport. Native execution remains unqualified here because the established sandbox cannot launch Chromium. No release-gate approval or enterprise acceptance is asserted.
