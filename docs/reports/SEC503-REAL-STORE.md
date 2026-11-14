# SEC503 metadata: real VictoriaLogs and console pilot

14 November 2026. **The declared localhost/offline metadata, index replay and
console slice is PILOT_VALIDATED. Human exercise acceptance and production
sensor/platform qualification remain pending.** User authorization covered the
real-store pilot, recovery/isolation verification and operator packet preparation.
The four newly named Elastic screenshots were also inspected; their recommendations
are retained in [the existing assessment](ELASTIC-SENTINEL-REFERENCE-REVIEW.md).

## Product fixes found by real integration

The first real capture-window search returned zero events because canonical
metadata's `observed_at` was not recognized by generic log normalization. Dedicated
reviewed Zeek/Suricata envelopes now project that source clock into indexed event
time. Receipt/ingestion clocks remain separate; source/destination and protocol
metadata stay searchable; counters remain exact decimal strings. Pending older
journal entries can receive the projection without rewriting exact originals or
recreating redacted addresses. Already indexed older projections are preserved.

An immediate VictoriaLogs SIGKILL then lost recently acknowledged but unflushed
index rows. Visibility acknowledgment does not establish media durability. Exact
authenticated replay now checks a currently reviewed network receipt's indexed
copy with a two-second lookup. Only definite absence requeues the existing receipt;
unavailable/ambiguous results do not imply absence or revoke durable acceptance.
Repair transactionally rechecks source/profile, asset/reviewer/credential authority
and receipt version, retains audit and uses the existing worker. Counts, source
freshness, canonical originals, finding identity and lifecycle do not change.

This is bounded repair through existing network ingestion, not an automatic index
census, general log-source rebuild, old-projection rewrite or multi-store restore.
The [ADR-015 refinement](../ARCHITECTURE_DECISIONS.md#adr-015--bounded-network-metadata-and-owned-point-findings)
records the contract. No SEC503 endpoint, storage service, dependency or migration
was added. The pilot applied existing captured schema28 from concurrent native
work; it does not qualify that work's complete certificate/recovery scope.

The runner also reconstructs Go output lines fragmented across JSON events and
fails closed on malformed evidence. Earlier parser/expectation failures are kept
as diagnostics; they are not silently reported as passing.

## Executed acceptance

Environment: original retained 268-packet offline PCAP processed by Zeek9.0.1
and Suricata7.0.10; Go1.26.10; disposable PostgreSQL17 with non-owner/non-superuser/
non-bypass-RLS runtime; protected encrypted journal; isolated authenticated
VictoriaLogs1.54.0; built React19/Vite console; Chromium157.0.8103.78. The API
uses an ephemeral HTTPS test server; Chromium pins its certificate public key
without a global TLS bypass. Operators are separate SQL fixture identities.

| Verification | Actual final outcome |
| --- | --- |
| Native metadata → HTTPS → receipts/originals → actual index | 31 Zeek and two Suricata records accepted, exact originals preserved, all33 indexed/searchable with native/profile identities |
| Initial index outage | Search returns503; incident evidence and accepted receipts remain; graceful API/pool/journal reopen and the actual worker resume indexing |
| Actual unflushed index failure | Two index SIGKILL/restarts; the second loses33 acknowledged copies under an explicit one-hour flush-delay fault injection; exact replay and the real worker restore all33 |
| Replay and workflow | Receipt/source totals and source freshness unchanged; one finding acknowledged in the browser, independently assigned/investigated/linked/disposed/closed through API; zero automatic notifications |
| Authorization | Actual index workspace/site negatives; persisted reviewer-site restriction returns exact zero search results and404 detail/original reads; current source evidence disappears; foreign workspace query returns404 |
| Full built console | Two real-API browser runs, seven recorded checks: historical metadata, keyboard receipt disclosure, CSRF/versioned action/reload, real log search, revocation/reload and same-origin/no-page-error checks; screenshots retained |
| Affected platform/log regressions | Focused race command below:50 passing test events, four installed-path skips, exit0 |
| Complete affected libraries | `go test -race -json -p=2 ./internal/logintel ./internal/networkintel -count=1`:242 passing test events, one standalone VictoriaLogs environment skip, exit0 |
| Static analysis | `go vet ./internal/logintel ./internal/networkintel ./internal/platform`, exit0 |
| Prior installed scenario compatibility | Existing `network-metadata --race` runner passes independently at final source with an explicit capture-clock window, exit0 and cleanup complete |
| Runner regression | Two Python tests pass: interleaved/fragmented Go evidence and malformed evidence alongside valid evidence, exit0 |
| Frontend assets | `npm --prefix frontend run build` passed in source001; unchanged compiled assets copied into final snapshot and hashed; existing large-bundle warning retained |

The four platform skips are the bearer Sentinel receipt pilot, enrolled Sentinel
real-store pilot and the two network installed scenarios. The two network scenarios
are executed independently here; the Sentinel pilots retain their separate prior
evidence. The library's standalone VictoriaLogs suite was not rerun; this pilot
directly executes its actual metadata/store/browser scope. Test-event counts include
subtests and overlap between commands; they are not unique platform acceptance
counts. No unexecuted full backend/frontend/schema suite is claimed by this increment.

Documentation verification passed45 local links, shell-block syntax using
`bash -n`, source/archive hash comparisons, Go formatting and the scoped
`git diff --check`, exit0. These checks are recorded in the summary.

Focused regression command, from the frozen source's backend:

```sh
go test -race -json -p=2 ./internal/logintel ./internal/platform \
  -run 'TestNetwork|TestLogWorker|TestLogIngestion|TestLogRetry|TestLogCollector|TestSentinel.*Log' -count=1
```

## Reproduce and retain

Read [the plan](../plans/SEC503-REAL-STORE-PILOT.md) and
[local runbook](../LOCAL_SEC503_PILOT.md). From the repository root, build console
assets, then use a reviewed absolute VictoriaLogs binary path and fresh output:

```sh
npm --prefix frontend run build
NOC_TEST_VICTORIALOGS_BINARY=/absolute/reviewed/victoria-logs-prod \
  python3 scripts/run-ipfix-pilot.py --run --scenario network-real-store --race \
  --records artifacts/verification/network-native-pilot-final/native-data.json \
  --evidence artifacts/verification/my-sec503-real-store.json
```

Use supported toolchains and documented PostgreSQL17 paths. Workspace scratch
directories may hold Go builds/caches; Chromium needs a short TMPDIR such as `/tmp`.
The successful runner leaves no API, database, index, browser or collector running.
It creates/removes only its own disposable services/data and preserves failures.
Native data remains labelled original training data; no live packet capture occurs.

Source was frozen in `.local/sec503-real-store-source-final` after shared HEAD
`f832b43` plus working changes. All11 declared changed Go/script files matched
the shared root at final summary capture. The complete source manifest, outputs,
source drift and limitations are in [the summary](../../artifacts/verification/sec503-real-store-summary.json).

| Artifact | SHA-256 / identity |
| --- | --- |
| [Final installed run](../../artifacts/verification/sec503-real-store-live-final.json) | Runner/Go exit0, race enabled, source/frontend/browser/index identities unchanged, cleanup complete |
| [Compiled console browser results](../../artifacts/verification/sec503-real-store-live-final/approved-browser.json) and [revocation](../../artifacts/verification/sec503-real-store-live-final/revoked-browser.json) | Actual API, seven checks over two runs; screenshots in the same directory |
| [Source archive](../../artifacts/verification/sec503-real-store-source-final.tar.gz) | `2d9ca3e75f7469e5b5efc57db61a635ffb87403549de856d557babb1d0b274dd` |
| [Native originals archive](../../artifacts/verification/sec503-real-store-native-originals.tar.gz) | `fcb9145357a7a30f9a916a3fafb2629029abb600df105cfa5fe37426eaf33845`; all15 manifest entries verified |
| Retained native dataset | `08b1c18770145b8e45d2cdd42d2c150bb731dd5c06a3aeb41186e486206b89c8` |
| Reviewed VictoriaLogs binary | `46aaf57c79c30c81dd047f150fcedff065f182369fb9e65a0de4032f91d40005` |

Locally gitignored artifacts and hashes do not constitute durable, signed or
organization-owned evidence custody. Retain source/native archives, pilot JSON,
browser results and completed operator packet together outside temporary/local
storage before handoff. Earlier live001–005 failures are retained. Live006 executed
browser checks but its runner failed to parse fragmented evidence; final source
fixes that parser and independently reruns acceptance. The final scoped run
supersedes those attempts only for this matching scope.

## Operator acceptance and remaining limits

The [fresh worksheet](../../artifacts/verification/sec503-real-store-operator/worksheet.md),
[blank answers](../../artifacts/verification/sec503-real-store-operator/answers-template.json),
[review template](../../artifacts/verification/sec503-real-store-operator/review-template.json)
and [handoff](../../artifacts/verification/sec503-real-store-operator/HANDOFF.md)
are ready. No operator answers, named independent reviewer or human acceptance
were supplied. The exercise rubric and automated browser actions do not certify
operator skill. Next action: an operator completes all13 answers, scores them with
the existing script, then retains a separately reviewed acceptance record.

This is localhost/offline qualification. Real sensor placement/exporter model,
continuous sensor packaging, measured loss/capacity/retention, production identity,
generic index rebuild, power/full-disk/host-loss/HA and complete platform restore
remain separate requirements. One-hour index flushing was intentional fault
injection and is not a recommended production setting.
