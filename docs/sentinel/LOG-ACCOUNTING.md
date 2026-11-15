# Log pressure and source-gap accounting

SEN-STORAGE-005 extends the existing native log queue and heartbeat. It adds no
endpoint, database migration, broker, collector or credential. See the
[implementation plan](../plans/SENTINEL-LOG-ACCOUNTING.md),
[ADR-023 extension](../decisions/SENTINEL_CAPACITY_ACCOUNTING.md) and
[verification report](../reports/SENTINEL-LOG-ACCOUNTING.md).

## What the reports mean

The collector status exposes `buffer.accounting`; native heartbeats carry
`logs.accounting`, retained as `reported_logs.accounting` in agent/operator
responses. All counts and offsets are canonical decimal strings, preserving
uint64/int64 precision independently of JSON numeric conversion.

| Field | Meaning |
| --- | --- |
| `admission_blocks_lower_bound` | Durably recorded validated admission attempts refused for queue/free-byte reserve limits. Repeated attempts can count again. |
| `admission_bytes_lower_bound` | Original bytes attempted in those recorded blocks; these bytes remain unread/retryable. |
| `last_block` | Input ID, generation, kind, attempted checkpoint range and observation clock. |
| `source_gap_observations_lower_bound` / `last_gap` | Observed rewrite, inaccessible source/checkpoint or bounded rotation-scan failure. Repeated observations can count again. A retained-generation gap identifies that generation's checkpoint. |
| `oversized_observations_lower_bound` / `last_oversized` | Oversized file/journal reads that leave the source checkpoint unchanged. No quarantine or discard is implied. |
| `unclean_restarts` | Recorded sessions reopened without a successful accounting close. |
| `uncertain` / `since` | Sticky source/accounting uncertainty and accounting baseline; imported older observations can precede a recovery baseline. |

None of these fields measures exact source-event loss. A permission failure does
not prove loss. Copy-truncate, missing retained files and journal access/cursor
errors disclose uncertainty. Successful polls, delivery receipts and disabling
collection do not erase that history. Missing old-agent accounting means
unavailable. A retained report's observation clock identifies its age; contact
alone does not make the source current.

## Persistence and failure behavior

The private `.collector.lock` also holds two fixed 2048-byte authenticated slots,
using the existing queue key and namespace/source/agent binding. This is bounded
metadata with no paths, contents or journal cursors. Preserve this file together
with `state.json`, `buffer.key` and every unacknowledged `.event` original.

Preallocation occurs before collection. Alternate in-place write plus fsync
commits each recorded observation before ordinary capacity refusal returns.
Ordinary refusal does not advance file offsets or journal cursors. A publication,
checkpoint or accounting write of uncertain outcome poisons the writer, stops
capture/delivery and retains originals for inspection. Close failures propagate.
Existing metadata blocks can still fail under COW, quota, device and fsync errors;
preallocation is not a guarantee that reporting will remain writable.

Startup authenticates accounting before checkpoint repair or certificate-history
adoption writes. Missing key/state in an existing spool cannot silently create
replacement identity. Two invalid slots fail unchanged for inspection. One valid
slot permits an explicitly uncertain new baseline with surviving lower bounds.
Legacy zero-length metadata and unclean sessions disclose uncertainty. This does
not detect an attacker who possesses the endpoint key or a coherent rollback of
all endpoint files independently of server-side regression checks.

Queue `integrity_failure` takes precedence over ordinary capacity. Native
diagnostic writes already started can drain within one second on shutdown; no new
diagnostic write starts after cancellation. Failed/stalled output remains an
error. Telemetry collection, transport cancellation and receipt boundaries keep
their existing behavior.

## Receiving and compatibility

The existing authenticated contact transaction enforces identity/producer/config
authority, bounded canonical reports, same-baseline monotonic counters/clocks,
sticky uncertainty and a two-minute future-clock limit. A provided report cannot
erase established accounting. An explicit uncertain recovery baseline can carry
surviving older counts. Omitting the entire log-health report preserves the prior
report and its observation clock, allowing startup/older endpoints to contact
without inventing current log coverage. Input state assertions remain limited to
the applied approved collector configuration; historic accounting can refer to
retired input IDs.

Upgrade strict receivers first. Older writers do not preserve lock accounting and
are not an accounting-preserving rollback. Disabling logs retains the last report;
an agent restarted with disabled logs does not create a new source-health
observation merely from the stored report. Existing disabled-source/identity and
ingestion authorization fences continue to protect queued delivery.

## Reproducing the scoped checks

Use the Go toolchain specified in the repository and new evidence names. The
runner preserves earlier sources/artifacts and uses private workspace scratch.

```sh
python3 scripts/run-sentinel-storage-pressure.py --mode native --name NEW_NATIVE_CAPTURE --go /absolute/path/to/go
python3 scripts/run-sentinel-storage-pressure.py --mode kernel --disposable-tmpfs --name NEW_KERNEL_CAPTURE --go /absolute/path/to/go
python3 scripts/run-sentinel-log-accounting.py --mode platform --name NEW_API_CAPTURE --go /absolute/path/to/go
python3 scripts/run-sentinel-log-accounting.py --mode installed --disposable-lab \
  --admin-url 'postgres://LAB_ADMIN@127.0.0.1:LAB_PORT/noc_acceptance_lab?sslmode=disable&connect_timeout=5' \
  --password-file /absolute/private/lab-password \
  --vl-binary /absolute/path/to/victoria-logs-prod \
  --name NEW_INSTALLED_CAPTURE --go /absolute/path/to/go
```

Names must use lowercase letters/digits/hyphen/underscore; replace the uppercase
placeholders. Read each runner's prerequisites first. Installed mode requires a
dedicated disposable loopback PostgreSQL17 administrator, private password file
and actual VictoriaLogs executable. Kernel mode uses only its owned non-root
Docker32MiB/512-inode tmpfs. None of these commands deploys production services.

The installed scenario leaves log-route503 responses while control communication
continues, fills a two-record logical queue, observes rewrite uncertainty, kills
and reaps two native writers, then checks exact original receipts and actual index
visibility. It also applies independently reviewed disablement and checks retained
accounting. This is separate from enrolled kernel pressure, whole-network/fleet
outage, real journald distribution/retention, sustained resource, power/media/key
loss, signed release or coordinated actual store recovery qualification.
