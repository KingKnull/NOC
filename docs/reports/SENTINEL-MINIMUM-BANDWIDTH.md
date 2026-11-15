# Minimum-bandwidth native/store replay — SEN-TRANSPORT-002

15 November 2026. Implementation **IMPLEMENTED** for the verification harness;
verification **PASSED** for the final declared workload; qualification
**PILOT_VALIDATED** for this bounded Linux native/store exercise. Full
ENG-002/Linux/platform remains **IN_PROGRESS / UNQUALIFIED**. Blocker **NONE**.

The [paced transport correction](SENTINEL-PACED-TRANSPORT.md) previously had a
2915-byte real-socket fixture and an independent installed pressure regression.
This follow-up executes the full configured Linux system-source profile at the
minimum1024B/s with a one-second cumulative network budget, actual native process
restart, managed configuration, durable receipts and actual VictoriaMetrics.
[Plan](../plans/SENTINEL-MINIMUM-BANDWIDTH.md) and
[transport contract](../sentinel/TRANSPORT.md) retain scope and deadlines.

## Actual workload and outcome

One actual in-process kernel observation is seeded into the normal encrypted
spool. An actual non-root daemon admits the next full observation. Known historical
ingestion is early-rejected with503 after a64-byte UUID prefix; the new long upload
is interrupted by a settled SIGKILL/reaped writer. A new daemon opens the same
identity/producer/key/originals. This is a controlled ingestion fault, not a total
network/control-plane outage or a four-hour backlog.

The operator proposes revision2 while a long payload is uploading; a separate
fixture reviewer approves it through the actual API. The native daemon retrieves,
validates, applies and acknowledges its exact approved hash. Revision2 keeps the
same full system-source scope and five-minute interval; it restarts the collector.
A new current-run receipt precedes historical completion. Releasing the early
historical fault delivers both original records through actual authenticated
API/SQL/protected originals, followed by local matching-receipt removal and a
real VM query. Originals retain config1 provenance after config2 application.

| Measurement | Captured result |
| --- | --- |
| Full initial configured source observations | 1063 measurements; all eight source capabilities available |
| Seeded canonical request | 178,123 bytes; one seeded plus one actual-daemon retained original |
| Native payload rate / network budget | 1024B/s / 1000ms; configured source interval300 seconds |
| First current-run durable receipt | 204.420 seconds after restart; historical originals still retained |
| Historical drain | 560.257 seconds after restart; both exact original/hash/SQL receipts and live-file removal verified |
| Accepted samples / remaining current files | 3 receipts / 2 unacknowledged current-run files retained and authenticated on local reopen |
| Heartbeat / configuration retrieval receipts | 18 / 2; approved revision2 application/hash receipt verified |
| Early historical fault | 10503 attempts; bounded64-byte prefix, connection closed; these are not capacity refusals or source-loss counts |
| Native CPU | 0.197208% average of one CPU, kernel wait4 user+system seconds divided by replay duration |
| Native RSS / OS threads | 19,079,168 bytes (18.195MiB) / 8 threads; GOMEMLIMIT64MiB and GOMAXPROCS2 |
| Peak queued ciphertext / files | 766,662 bytes / 4 files; excludes conservative metadata reserve; configured16MiB/128-record limits |

The actual native admission of a file after an in-flight upload begins verifies
collection progress during transmission. Runtime PID/executable identity is
checked, and sampled `/proc` resource observations are supplemented by the
monitor's kernel wait4 accounting. The Python monitor execs before forking to
avoid inheriting the large race-test parent's RSS. GOMEMLIMIT is a soft target;
there is no container/cgroup hard-memory or CPU quota in this host-process lab.
The measured CPU is active workload average, not an idle or fleet guarantee.

The profile reads the full configured system sources without reducing CPU/device/
interface bounds or trimming emitted observations to fit a short test. Available
raw source capabilities do not prove every required collector/derived metric.
In particular, the [existing audit](../AETHER_SENTINEL_AUDIT.md) still records native
CPU utilization percentages as missing: current collection emits raw CPU ticks.
The separately pinned inspection confirms that specific source gap; generic
operator-authored metric queries are not audited by it.

## Evidence and verification limits

Final installed002: one required test, zero skips, Go/runner exit0, no timeout,
unchanged818-input frozen source, native and API builds plus native/platform vet
exit0. Actual PostgreSQL17/current schema30 non-owner/non-superuser/non-bypass
runtime and forced RLS are checked by the disposable database helper. Separate
native processes use real CA-pinned TLS1.3/mTLS sockets; API/domain runs embedded
in the test process with separate fixture requester/reviewer identities. This
qualifies no production IdP, standalone daemon/proxy, supported distribution
matrix, log/typed/security collector workload, fleet or host/media/key recovery.

The helper's successful cleanup closes the runtime pool, drops only its random
owned database/role, and reports failure through the Go test if cleanup fails.
Normal native SIGTERM/monitor wait and earlier SIGKILL/reap are exercised. This
run does not qualify external launcher termination/timeout cleanup: the existing
runner uses group kill for its observation timeout; arbitrary external supervisor
termination remains a separate harness limit. No production operation occurred.

Initial installed001 remains **FAILED**: it delivered the large current record
and recorded seven heartbeat contacts, then failed an incorrect expectation of a
configuration GET on both startups. The retained valid applied configuration
correctly avoids that redundant fetch. The revised test exercises an actual new
approved configuration during an upload. It does not reduce payloads, remove
old failures or weaken security/deadline assertions.

Local observation snapshots retain queue ciphertext hashes, resource/PID and
reported revision/health transitions. They are supporting observations, not
independent proof of sender assertions. The passing test checks exact server
original bytes and receipt metadata for these historical originals:

| Event ID | Canonical SHA-256 |
| --- | --- |
| `07530552-1653-4b65-8088-10a05193a146` | `52f9be57c283a0b822e18fc657c0ecda9f1f4060a78734fb04f4d39df0d3a9a8` |
| `cc57bab8-eb59-442f-ac67-38a91e4c47ee` | `3ad447081beb4b9affd2aaeefb3f162b9935564150d606e18a4afb286950d67d` |

The final capture's code/runner inputs match the current tree. The plan changed
only to clarify that the fault is historical ingestion rejection, not a total
control-plane/network outage. Other independently active replay/operator work
retains its own evidence; no unrestricted current-tree qualification follows.
The aggregate pins19 companions; checksums establish integrity when the
local artifacts are obtained, not external availability or a release signature.

| Artifact | SHA-256 |
| --- | --- |
| [sentinel-minimum-bandwidth-final-001.json](../../artifacts/verification/sentinel-minimum-bandwidth-final-001.json) | `e0d91663e5121be1ca9beaa0914d2d2ee767175b0713b051e436d38a552bcfd8` |
| [sentinel-minimum-bandwidth-installed-002.json](../../artifacts/verification/sentinel-minimum-bandwidth-installed-002.json) | `9bf8d8f39e9ac8e19b42f14f2fffcda835bfe37920f34992c74bc225d3b57e0c` |
| [sentinel-minimum-bandwidth-installed-002-source.json](../../artifacts/verification/sentinel-minimum-bandwidth-installed-002-source.json) | `7044aa8893d258523d3602df88387f6cf991cd5e2f223abb4bf3cdc224ca9131` |
| [sentinel-minimum-bandwidth-installed-002-source.tar.gz](../../artifacts/verification/sentinel-minimum-bandwidth-installed-002-source.tar.gz) | `8b105984b578d8f480bb6833afe4963382e7e59e40b86dabdc5687397035c447` |
| [sentinel-minimum-bandwidth-installed-001.json](../../artifacts/verification/sentinel-minimum-bandwidth-installed-001.json) | `2ee8c33616d7b43fc7c37cae15fefbbd93232d2868c073f96a62137ec07b4338` |
| [sentinel-minimum-bandwidth-observer-002.jsonl](../../artifacts/verification/sentinel-minimum-bandwidth-observer-002.jsonl) | `bcb90b90234564cbbed0bb9554f945b4fa919d9df49bcfc7be33b95cb86027ba` |
| [sentinel-native-cpu-gap-inspection-001.json](../../artifacts/verification/sentinel-native-cpu-gap-inspection-001.json) | `3a538d8dae53831a9941cc88353ca6e27037600b0e9ab653933fb359c496e1fc` |

## Changes and remaining work

Created the actual installed minimum-bandwidth test in
`backend/internal/platform/sentinel_minimum_bandwidth_live_test.go`, repeatable
`scripts/run-sentinel-minimum-bandwidth.py`, plan and this report. Updated existing
transport/task/status/build records. Existing enrollment, configuration, heartbeat,
sample receipt, journal and VM projection contracts are reused. No product
collector/transport behavior, dependency, API envelope, schema or migration changed.

The two current-run files left at shutdown are retained unacknowledged data; this
is not a complete queue drain. Source observations and config application remain
endpoint assertions. Exact originals keep uint64 values and nanosecond source
metadata; VM projection uses float64 values and millisecond timestamps, and this
memory query does not certify exact64-bit counters or nanosecond VM resolution.

Next: checkpoint-aware log/typed admission/gap accounting under the existing
reliability work, then the remaining native CPU utilization/core collector and
supported-estate gates. Sustained/fleet/all-family throughput, independent
API/proxy, signed packaging/update/rollback and actual coordinated original/
store/key/media recovery remain required before production qualification.
