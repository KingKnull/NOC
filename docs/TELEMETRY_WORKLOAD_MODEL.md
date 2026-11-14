# Declared telemetry workload model

Updated 14 November 2026. This offline planning increment is implemented and locally tested; operational qualification is **unqualified**. It does not establish measured enterprise capacity, support for any infrastructure profile, enforcement of storage quotas, G1 acceptance or release approval.

## Existing foundation and gap

Schema 021 already provides [durable admission](TELEMETRY_ADMISSION.md), sample/byte bursts and rates, retained-series limits and no-refund attempted-write accounting. The [collector inspector](COLLECTOR_BUFFERING.md) and optional [managed storage guard](COLLECTOR_STORAGE_GUARD.md) observe actual local headroom. Neither computes a proposed fleet's live/retry costs, outage growth, shared-filesystem allowance and recovery while new observations continue. This increment supplies that calculation without changing those runtime controls.

Source map:

| Component | Responsibility |
| --- | --- |
| [Model](../backend/internal/platform/telemetry_workload.go) | Pure bounded parser, exact rational calculations and necessary constraints |
| [Admission policy](../backend/internal/platform/telemetry_capacity.go) | Existing complete policy parser and canonical policy identity |
| [CLI](../backend/cmd/nocctl/telemetry_workload.go), [dispatch](../backend/cmd/nocctl/main.go) | Offline input identity/stability checks and exclusive private publication |
| [Model tests](../backend/internal/platform/telemetry_workload_test.go) | Hand calculations, retry boundaries, shared storage, overflow, invalid input and admission interoperability |
| [CLI unit tests](../backend/cmd/nocctl/telemetry_workload_test.go), [process tests](../tests/integration/test_telemetry_workload_cli.py) | Safe input/output, actual exit semantics and secret-independent dispatch |
| [Example](../deployment/telemetry-workload.example.json) | Explicit declarations; no measurements or supported-host claim |

Dependencies are existing Go standard-library arithmetic and the existing admission/evidence helpers. No dependency, API route, database migration, service or runtime policy is added. PostgreSQL remains the operational authority; the Go modular monolith is preserved. TEL-005/TEL-020 remain partial and DEP-019 remains missing for its measured enterprise scope.

## Use

Build the current CLI with the repository's pinned Go toolchain:

```sh
cd backend
go build -buildvcs=false -trimpath -o ../bin/nocctl ./cmd/nocctl
cd ..
chmod 0755 bin/nocctl
bin/nocctl telemetry-workload \
  --input deployment/telemetry-workload.example.json \
  --output /tmp/noc-workload-analysis.json
```

Use a new output path for each execution. Optional `--expected-sha256` requires the exact lowercase SHA256 of the original input bytes. It checks identity; it supplies no approval or measurement provenance. `--help` documents the flags.

| Exit | Meaning for this command |
| --- | --- |
| 0 | Valid input and all modeled necessary constraints fit; qualification remains open |
| 2 | Valid analysis exported, with one or more modeled violations |
| 1 | Invalid/unavailable/changed input, hash mismatch, unsupported arguments or export error |

Inspect the JSON rather than treating exit zero as permission to deploy. Quantity objects include `exact` (integer or rational string), `decimal_6` (rounded display string) and `unit`; use `exact` for decisions. Recovery estimates are conditional fluid estimates even when the model fits. A non-draining profile has a null estimate and an explicit violation. Results always contain `qualification_state: unqualified`, `production_ready: false`, `full_g1_accepted: false`, and `enforces_quota: false`.

## Complete input contract

The example contains every required key. One UTF-8 JSON value, exact case-sensitive keys, no duplicates/unknown fields/nulls, integral JSON numbers, and bounded nesting are required. Fractions/exponents are rejected for integer fields. Input is limited to 512 KiB. There may be 1–512 storage domains, 1–64 workspaces, 1–128 profiles per workspace, at most 512 profiles overall and at most 1,000,000 collectors overall.

| Root field | Meaning and bound |
| --- | --- |
| `format` | Exactly `noc-telemetry-workload-v1` |
| `name` | Nonempty label, at most 256 UTF-8 bytes; no newline or NUL |
| `outage_seconds` | Whole-fleet affected interval, 1–604,800 seconds |
| `recovery_target_seconds` | Declared recovery target, 1–86,400 seconds |
| `admission_policy` | Complete current version-1 admission policy, including retention; parsed by the existing exact parser |
| `storage_domains` | Unique homogeneous filesystem groups; every group must be referenced |
| `workspaces` | Unique workspace UUIDs with explicit profiles |

Each domain has a `domain_id` matching `[a-z][a-z0-9_-]{0,63}`, `instances` (1–1,000,000), `available_bytes_per_instance` and `reserve_bytes_per_instance` (each 1–2^50). Availability is **current free space**, already excluding current WAL and other allocated files. A reserve larger than available space is a valid declaration that produces a violation.

Every instance in a domain has the same listed collector mix. All profiles referencing that domain share its filesystem, including profiles in different workspaces. Use distinct domains for independent filesystems or different configurations; never duplicate one physical filesystem to allocate its free space twice. Profile IDs are unique within a workspace and use the domain-ID syntax. Every storage reference must resolve.

| Profile field | Meaning and bound |
| --- | --- |
| `profile_id`, `storage_domain_id` | Profile name and filesystem reference |
| `collectors_per_instance` | Collectors of this profile on **each** domain instance, 1–1,000,000 |
| `batch_interval_milliseconds` | New complete batch interval, 1–86,400,000 ms |
| `metrics_per_batch` | Original metric records, 1–1,000,000 |
| `normalized_samples_per_batch` | Attempted numeric samples, 1–1,000,000 |
| `wire_bytes_per_batch` | Complete ingress body cost, 1–64 MiB; include serialization/labels |
| `distinct_series_per_batch` | 1 through normalized sample count |
| `retained_series_per_collector` | At least distinct batch series, at most 1,000,000,000; union across the policy's retention interval |
| `initial_backlog_batches_per_collector` | Already queued complete batches, 0–10^12 |
| `initial_wal_bytes_per_collector` | Current WAL usage, 0–2^50; must be positive when initial backlog is positive |
| `wal_bytes_per_batch` | Declared future allocation envelope including metadata/overhead, 1–2^40 |
| `storage_budget_bytes_per_collector` | Declared usage ceiling, 1–2^50 bytes |
| `stop_headroom_bytes_per_collector` | Stop margin, at least 1 byte and strictly smaller than the usage ceiling |
| `live_attempts_per_delivery_ppm` | Long-run attempts per successful live delivery times 10^6, 1,000,000–100,000,000 |
| `recovery_attempts_per_delivery_ppm` | Long-run recovery attempt multiplier, same scale/bound |
| `recovery_delivery_batches_per_second_ppm` | Total successful service including new live arrivals, times 10^6, 0–10^12 |
| `outage_attempt_batches_per_second_ppm` | Separately declared attempted batches/s during outage, times 10^6, 0–10^12 |

The broad declared-cost bounds allow permanent protocol incompatibility to be reported explicitly. The current ingestion envelope remains 100 metrics, 2,000 numeric samples, 256 KiB and at most 128 numeric fields per metric. The model does not change it or convert invalid input into a smaller batch. Initial WAL is an independent current measurement/declaration; historic backlog may have different sizes from the future batch envelope.

## Calculations and limits

Let `I` be the interval in milliseconds, `T` outage seconds, `B` initial backlog, `W` future WAL bytes per batch and `R` total successful recovery service in batches/s. All arithmetic uses exact rationals and arbitrary-size integers.

| Quantity | Calculation |
| --- | --- |
| Live generation | `1000 / I` complete batches/s |
| New outage batches | `ceil(T * 1000 / I)` per collector; includes worst interval phase |
| Backlog | `B + new outage batches` |
| WAL growth | `new outage batches * W` |
| WAL after outage | `initial WAL + WAL growth` |
| Net clearance | `R - 1000 / I` |
| Conditional ideal recovery | `ceil(backlog / net clearance)` seconds if net clearance is positive; otherwise null |
| Live attempted cost | `live generation * live multiplier * batch sample/byte cost` |
| Recovery attempted cost | `R * recovery multiplier * batch sample/byte cost` |
| Outage attempted cost | `outage attempt rate * batch sample/byte cost` |
| Workspace/fleet costs | Sum per-collector cost times collectors per instance times instances |
| Synchronized first attempts | One full batch per collector, initially full token buckets |
| Retained series | Per-collector union times collector count; scopes include collector identity |

Recovery service is **total successful throughput**, so new arrivals are subtracted before estimating clearance. Do not declare backlog-only throughput as `R`. The calculation assumes collection continues throughout the outage; a failed storage condition invalidates that loss-free assumption rather than reducing the workload to fit.

Necessary constraints compare live/recovery/outage sample and byte rates, synchronized first attempts and retained series against both collector and workspace admission policies. Per-batch protocol constraints are separate. WAL after outage must fit `storage budget - stop headroom`.

Shared-filesystem growth is summed **per instance** across all referencing profiles. The allowance is `current available - domain reserve - largest referencing collector stop headroom`; reserve/free space are counted once. Fleet disk growth multiplies per-instance growth by the number of instances. This is a declared headroom check corresponding to the guard's stop boundary, not an atomic disk reservation. Existing WAL usage must not be subtracted from free space a second time.

These checks are necessary and deliberately limited. Fluid averages and an initially full first burst do not simulate whole-batch scheduling, integer refill, repeated retry peaks, fairness, database locking, store service capacity or API latency. Missing writers, changing allocation, compaction/retention, failures during drain and shared control volumes need their own envelopes. Retained-series input must be established for the policy retention interval; the model does not forecast label churn. Fleet totals have no invented global service-throughput limit.

The example declares ten independent instances, each with one collector producing 50 samples every 60 seconds. A one-hour outage creates 60 batches and 1,966,080 bytes of new WAL per collector. Including initial WAL gives 2,031,616 bytes. Total successful recovery of one batch/s leaves net clearance `59/60`; the conditional ceiling is 62 seconds. Fleet attempted sample rates are `25/3` live and `500` recovery. These are hand-checkable declarations, **not measured performance**.

## Security and evidence

The command is dispatched before deployment secret loading and never contacts a network/database or starts a collector. It opens only a bounded regular input, refuses a final-component symlink/FIFO, and checks descriptor identity/content metadata before and after reading. Parent directories and the host remain trusted; before/after metadata cannot defeat every privileged adversary. Original input and canonical policy hashes are distinct identities, neither a signature nor permission to change policy.

Output uses the existing private 0600, synchronized, exclusive evidence writer. Existing reports, symlinks and underlying target evidence are preserved. Choose a trusted private export directory and avoid entering credentials in workload labels. A local unsigned report does not prove observation truth, approval, custody, runtime enforcement or infrastructure performance.

## Increment acceptance and qualification

| Criterion | Required local verification |
| --- | --- |
| Conserved backlog/WAL and ongoing arrivals | Independent hand-calculated example, initial backlog and non-integral interval cases |
| Exact retry/rate boundaries and large totals | Rational boundary, huge-integer and concurrent determinism tests |
| Storage shared across workspaces | One filesystem allowance and summed growth, preserving independent collector ceilings |
| Consistency with existing admission | Actual MemoryStore whole-batch burst exhaustion and byte-credit depletion; no production control changes |
| Fail-closed bounded input | Missing/null/duplicate/case/unknown/trailing/over-depth/overflow/read-error/reference/population checks |
| Actual CLI contract | Exit 0/1/2, null non-drain, exact hash/private mode, no overwrite, safe FIFO/symlink refusal and help |
| Offline isolation | Deliberately unavailable secret files do not block the model; live `status` retains its original secret check |

Reproduce the focused checks from `backend` with `go test -race ./internal/platform ./cmd/nocctl -run '^TestTelemetry' -count=1`. After building current nocctl, run from the repository root:

```sh
NOC_TEST_TELEMETRY_WORKLOAD_CLI="$PWD/bin/nocctl" \
  python3 -m unittest discover -s tests/integration -p test_telemetry_workload_cli.py -v
```

The process suite requires a current explicit binary; a skipped suite supplies no evidence. [Verification record](../artifacts/verification/telemetry-workload-021.json) binds source/build, executed checks and declared CLI output identities. Historical earlier records retain their original scope and hashes.

Operational qualification requires representative installed collector versions/profiles, independent batch/WAL/cardinality/oldest-queue measurements, actual attempted/replayed write costs, API/pgx/RLS/store throughput under concurrent workspace load, storage pressure and shutdown/loss, outage/drain with ongoing live observations, response deadlines, and current source/configuration/build identities. Record hardware, distribution, duration, operator/query/worker workloads, failures, limits and a named executor/reviewer. Database/query/operator/HA/log/page capacity and the 10,000-device/100-operator enterprise envelope remain unmodeled here. G1/G4 and release approval remain open; modeling does not advance their qualification status.
