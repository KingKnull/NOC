# Native paced transport correction — SEN-TRANSPORT-001

15 November 2026. Implementation **IMPLEMENTED**; verification **PASSED** within
this report's named scopes. Bounded installed pressure/restart regression
**PILOT_VALIDATED**; sustained low-bandwidth native/store replay and the full Linux
release remain **UNQUALIFIED**. Blocker **NONE** for further safe work.

The previous HTTP client counted deliberate local byte pacing against its fixed
request timeout. At a valid 1024 B/s rate and one-second timeout, queued samples
could repeatedly become unconfirmed. The source-frozen baseline002 exercise
fails when the concurrent heartbeat hits that timeout. The correction retains
all admitted payloads, keys, event IDs, sequence/producer values and matching
receipt requirements.

The client now uses a cumulative network-time budget and a separate finite
size/rate-derived wall deadline. Only intentional local chunk waits pause the
network timer. Slot acquisition, dialing/TLS, socket writes, response headers and
response reads remain bounded. Stopped timer generations cannot expire a resumed
budget; early responses/body close permanently resume the response budget. Caller
cancellation and certificate expiry cap the request. One telemetry slot is shared
by samples, logs and typed records, leaving one control slot on the same existing
two-connection transport. Global byte pacing, CA/hostname verification, TLS1.3,
redirect/header restrictions and strict receipts remain enforced.

[Plan](../plans/SENTINEL-PACED-TRANSPORT.md) and
[operating contract](../sentinel/TRANSPORT.md) explain bounds and compatibility.
This is an existing-client timeout correction: no new endpoint, API envelope,
database migration, queue format, service, dependency or production operation.

## Executed verification

| Capture | Actual result and limits |
| --- | --- |
| native002 | 349 passing library race test/subtest events; two explicitly excluded external tests; library vet and native build exit0. Real mTLS fixture forwards a restarted unchanged 2915-byte sample in 3.337 seconds at1024 B/s with a one-second network budget while heartbeat/configuration progress. This uses synthetic receipts, not installed stores. |
| platform002 | Three real socket/API/domain race tests, zero skips; platform vet/native/API builds exit0. In-memory operational fixtures and protected originals; no installed database qualification. |
| platform004 | Nine scoped socket/API/domain race tests, zero skips; native/platform vet and both builds exit0. Includes exact original/duplicate receipts, revocation, enrollment, renewal/lost replies, native logs and typed software. Uses the same frozen platform002 sources. |
| installed001 | Root plus byte/inode cases: three pass events, zero skips, Go/runner exit0, no timeout, owned containers absent after cleanup. Actual separate non-root native/private tmpfs/mTLS/PostgreSQL17 schema30 non-owner runtime/VictoriaMetrics pressure/restart/receipt/query regression. API/domain embedded in the test process; this uses the existing lab bandwidth and does not qualify the low-rate case. |

Meaningful transport negatives cover stalled response headers, stalled/incomplete
bodies, an early body before upload completes, a blocked real TLS socket write,
occupied telemetry slot/caller cancellation followed by exact retry, cumulative
network time across multiple waits, finite wall time even during continuous pause,
certificate-deadline/caller caps and timer-generation transitions. Certificate caps
here include component deadline tests; genuine installed expiry evidence retains
its separate [existing report](SENTINEL-CERTIFICATE-EXPIRY.md).

The two excluded library skips are `TestNativeQueueStoragePressure` (requires its
actual kernel tmpfs lab) and `TestSoftwareInventoryActualHostComparison` (requires
explicit actual dpkg qualification). Their prior independent reports are not
requalified by these skips. No full-backend race, frontend or production claim is
made. Existing failed/incomplete full-backend race records remain unchanged.

## Retained failures and source boundary

Initial development baseline001 used incomplete counter-state metadata and fails
validation; it is not the transport reproduction. Baseline002 uses schema-valid
uint64 counter strings and retains the real timeout failure. The first formatting
command also used the wrong working-directory path; the corrected formatting
command and later checks pass. Development001 and native001 are earlier passing
captures, superseded by native002's additional blocked-socket regression.

Platform001 fails compilation of independently active replay test work, with
undefined temporary names/methods. Platform003 fails compilation because the
shared default `/tmp` filesystem was full. Both remain failed artifacts; no test
pass is inferred. The corrected platform004 runner uses private scratch on the
workspace volume and passes without changing product security or bounds.

Final native002, platform002 and installed001 archives each contain815 inputs,
matching their manifests. Captured source remains unchanged through each run;
all seven transport-owned Go files match the current tree at handoff. The handoff checker verifies22 scoped links, seven initial direct pins,47 companions,
2445 archived input identities and owned-source/formatting checks. Its only captured
current-source drift is independently active `sentinel_replay_live_test.go`. Other
concurrent scheduler, freshness, incident and operator changes keep independent
qualification. Archive equality is scoped to recorded inputs and does not turn
historical evidence into an unrestricted current-tree release claim.

The aggregate below pins47 companion artifacts, source manifests/archives,
logs and runner scripts. Artifact files are local verification material; hashes
establish integrity when obtained, not availability or an external signature.

| Artifact | SHA-256 |
| --- | --- |
| [sentinel-paced-transport-handoff-001.json](../../artifacts/verification/sentinel-paced-transport-handoff-001.json) | `e10661ec7a6c98d662d06a656550c557ce0d4bd580a7149b7a275276c50d8196` |
| [sentinel-paced-transport-final-001.json](../../artifacts/verification/sentinel-paced-transport-final-001.json) | `400b099bcfc368ab23115732cb431d154cbb226ecee02fcd93565bd0610d7666` |
| [sentinel-paced-transport-native-002.json](../../artifacts/verification/sentinel-paced-transport-native-002.json) | `2f6997029b0048458c1743e916e7535f37e11d1f6246352ac30d4305ea7f38f2` |
| [sentinel-paced-transport-platform-004.json](../../artifacts/verification/sentinel-paced-transport-platform-004.json) | `215cef61fd0e3616e52884325533fe813901ec798696b8bf2a1bb52082658a19` |
| [sentinel-paced-transport-installed-001.json](../../artifacts/verification/sentinel-paced-transport-installed-001.json) | `ad74c97a1fe3acfacc71a49ce92cb915ed164004b2489c4241e8197177385d03` |
| [sentinel-paced-transport-baseline-002.json](../../artifacts/verification/sentinel-paced-transport-baseline-002.json) | `5a1a0c938eb19b67f312e279d87587fb111e21e59d721c4fedde8ca46792bf2a` |
| [sentinel-paced-transport-platform-001.json](../../artifacts/verification/sentinel-paced-transport-platform-001.json) | `5ddca5ea4543fd7e2a6e8eab2ecf32dcee6fb58deef57e9b96de0cb151e115cf` |
| [sentinel-paced-transport-platform-003.json](../../artifacts/verification/sentinel-paced-transport-platform-003.json) | `d1a257999492e6030b6b3a90f70a3f7cbc246505d220696581f06159022190e5` |

## Files and next action

Created: `backend/internal/sentinel/request_budget.go`,
`request_budget_test.go`, `paced_transport_test.go`, the plan and this report.
Modified: `client.go`, `client_test.go` (reusable TLS fixture handler), `logs.go`,
`records_client.go`, transport runbook and existing task/status/build records.
Existing sample, log and typed receipt endpoints/contracts are reused.

The network budget still cannot manufacture bandwidth. A maximum sample at the
minimum rate may occupy the telemetry slot for many minutes. Live arrival must
fit service/capacity; renewal or maintenance can wait for an in-flight request's
bounded completion. Fair service between log/typed/metric families, checkpoint-aware
loss accounting, long/fleet resources, supported distributions, standalone
API/proxy, signed packaging/update/rollback and coordinated actual store/key
recovery remain open.

Next executable action: extend the
[existing metric replay pilot](../plans/SENTINEL-METRIC-REPLAY.md) to an actual
low-bandwidth native/store workload with concurrent collection/control traffic,
measured arrival/service/fresh-receipt latency and resource bounds. Preserve its
independently active work; a short seeded backlog does not qualify hours or fleets.
