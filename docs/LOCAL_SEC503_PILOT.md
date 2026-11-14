# Local SEC503 pilot: IPFIX and service diagnosis

The subsequently authorized [operator exploration refinements](reports/OPERATOR-EXPLORATION-REFINEMENTS.md)
are complete for bounded query-bound log fields/histograms, alert rule health and
filters, Linux Telegraf CPU/memory inventory and reviewed incident templates.
Their separate real-store/browser pilot and frozen regression evidence do not
replace the SEC503 sensor/source/human qualification described below.

Latest metadata qualification: [real-store follow-up](reports/SEC503-REAL-STORE.md)
passes original offline Zeek/Suricata metadata through actual VictoriaLogs and
the built React console. It adds capture-clock normalization and bounded
missing-index-copy repair on exact authorized replay. Earlier test-double and
mocked-browser records below retain their original scope. Human acceptance is
pending; the [fresh handoff](../artifacts/verification/sec503-real-store-operator/HANDOFF.md)
contains blank answers and a review template.

The exporter device is not known yet. This pilot uses original synthetic IPFIX
datagrams from localhost and disposable local DNS/HTTPS services. It starts no
persistent collector and changes no installed Telegraf configuration or
application database.

## Run the pilot

Prerequisites: PostgreSQL 17 executables, reviewed Telegraf 1.40.3, and the
project's supported Go toolchain. The runner defaults to the installed paths on
this workstation; override `NOC_PG_BIN` or `NOC_GO` for another installation.

From the repository root:

```bash
python3 scripts/run-ipfix-pilot.py --run \
  --evidence artifacts/verification/sec503-local-pilot-new.json
```

Choose a new evidence filename for every run. Local socket permission is
required. The runner creates a private temporary PostgreSQL cluster on a random
loopback port and a new database/runtime role within it. Separate test identities
propose and approve the collector through the actual API. The native collector
sends original flow records to authenticated TLS ingress, where the non-owner
PostgreSQL runtime retains them. The temporary API CA remains verified.

The only collector configuration substitutions are temporary listener/CA paths
and faster lab scheduling. Agent numeric storage is a test double in this flow
scenario. DNS/TCP/certificate/HTTPS scenarios use the existing native collector
contract test with localhost fixtures and file output. This does not qualify
the complete deployed service-monitoring loop.

The runner waits for collector/database cleanup and retains source hashes,
test outcomes, component details, exact totals and limitations in its JSON
evidence. Failed runs retain private diagnostic logs. `pilot_passed` requires
all named tests to pass and the backend source manifest to remain unchanged.
Concurrent backend edits invalidate that run's source proof.

The verified workstation run is [sec503-local-pilot-final.json](../artifacts/verification/sec503-local-pilot-final.json): both native scenarios passed, source hashes stayed unchanged, and cleanup completed. The [console browser checks](../artifacts/verification/flow-investigation-browser.json) passed desktop/mobile layout, exact counter display and keyboard receipt disclosure. The full backend regression suite and Go vet passed at the tested source snapshot; all 147 frontend tests, type check and production build passed. The schema suite ran 46 cases with 45 passing and one standalone-mode RLS skip; native pilot site authorization used actual PostgreSQL. All 25 API contract checks passed. These are local qualification results, not production acceptance.

## What is exercised

- A data record arriving before its template produces no accepted flow.
- Sending the template restores decoding.
- A counter of **9,007,199,254,740,993** remains exact through native JSON,
  PostgreSQL storage, aggregation and the operator boundary.
- Re-exporting the same record preserves its original receipt and counters.
- IPv6 records survive decoding and exact address/interface filtering.
- HTTP 503 during flow delivery preserves the collector's pending batch;
  restoring the API accepts it without multiplying totals.
- Restarting the collector loses its template cache. Data remains unavailable
  until the original exporter resends its template.
- A persisted site-membership restriction removes the operator's query access.
- Local service probes distinguish normal responses, SERVFAIL with HTTP 503,
  and certificate trust failure.

Native decoder restart and missing-template behavior are observed for these
fixtures. General template withdrawal/reuse, competing exporters, malformed
packets, device restart, realistic losses and sampling remain unqualified.

## Console use

Open **Integrations**, select a Telegraf collector, and enroll the
**IPFIX traffic · isolated pilot** template against an asset at the same site.
The template defaults to loopback listener/exporter, UDP 2055, declared domain
42/template 256, and unknown sampling. A separate reviewer approves it using
the existing collector workflow.

The approved collector's traffic investigation shows source/destination,
destination-port or conversation rankings. Select 15 minutes, 1 hour, 6 hours
or 24 hours, then apply exact source/destination IP, destination-port,
protocol and ingress-interface filters. Open the retained records to inspect
reported counters, flow interval, decode/receipt clocks, exporter declarations
and original receipt/fingerprint. The exporter asset button connects the
results to existing asset and incident context.

No arbitrary database/backend query or unscoped evidence URL is exposed.
Configuration, workspace, site, asset or filter changes invalidate the previous
view. The screen refreshes every 30 seconds and explicitly distinguishes
recent, stale, unavailable and empty records.

## Measurement and storage limits

Telegraf's native decoder exposes IPFIX information elements, but omits the
header sequence, header export clock, actual header observation domain and
data-set template identity from its JSON metrics. The synthetic template
repeats domain/template declarations as information elements 149/145.
The pilot validates those declarations against the approved profile; it does
not verify that they match the omitted header. Exporter IP filtering is not
cryptographic exporter authentication.

The accepted field contract requires source/destination addresses and ports,
TCP/UDP/ICMP protocol, `octetDeltaCount`/`packetDeltaCount`, millisecond
start/end clocks, flow ID, declared domain/template and ingress/egress indexes.
Exporters lacking those fields need a separately qualified adapter/contract.

Each ingress batch has at most 100 records and 256 KiB. Each collector retains
at most **5,000 immutable records across all configuration revisions**. New
records receive HTTP 422 once that budget is full; retained evidence is not
silently deleted. There is no automatic flow expiry, production retention/hold
workflow or high-volume storage backend in this increment.

Queries attribute the full reported delta counters to records ending in the
selected window. They do not prorate intervals, stitch sessions, scale sampled
traffic, combine observation points or establish link utilization/congestion.
Totals include all matching records; rankings and raw evidence each show up to
50 entries. Counters and totals are decimal strings to preserve exact values.

Current records establish recent accepted record evidence only. Empty/stale
records do not establish quiet traffic, a device outage, full path visibility
or loss-free export. Do not turn this record path into per-conversation metric
labels.

## Original operator exercises

1. Run the pilot and inspect its exact IPv4/IPv6 totals. Explain why a replay
   does not add another transfer.
2. Compare missing-template and collector-restart results. Explain why no
   records cannot prove that traffic stopped.
3. Inspect the API outage/retry evidence. Distinguish collector retry from UDP
   loss, which this lab does not measure.
4. Compare SERVFAIL, HTTP 503 and certificate trust failures. State which
   observations each probe supports and which root causes remain unknown.

All exercises run in temporary contexts, with no production pages or blocking.
Use the evidence and uncertainty explanations as the answer criteria.

## Shared incident window and protocol metadata

The alert/incident cockpit now has **Network investigation** with one 15m, 1h,
6h or 24h source-clock interval and an optional historical end timestamp.
It reads up to five currently permitted related assets, reviewed IPFIX
observation mappings, Zeek/Suricata metadata and retained service-stage receipts.
Related-alert audience, current site, source profile, asset and independent
reviewer authority are rechecked. Source/record limits and truncated service
history remain visible. An unavailable probe does not remove other evidence.

To relate an IPFIX exporter to a service asset, set optional
`observed_asset_ids` in its proposal: at most 16 comma-separated existing
same-site asset UUIDs. Both proposer and independent approver must currently
see those assets. Changing the approved definition invalidates old attribution.
This is an explicit observation declaration, not a discovered path or proof
that every record concerns the service.

In **Logs → Sources**, choose `zeek` or `suricata`. Supply the reviewed sensor,
analysis run, engine version, policy SHA-256, capture interval, declared assets
and paths, sampling declaration and freshness budget. Keep a dedicated source
for each offline run. The profile hash includes the canonical typed profile
and binds each admitted metadata envelope. Configuration changes invalidate
current attribution; original receipts remain retained. Editing a configuration
requires a fresh independent approval. The pilot bounds network sources at 20
and receipts at 5,000 per source across revisions, including staged receipts.
Collection stops accepting new records at that budget; no automatic expiry is
introduced. The encrypted journal has its separate configured storage limits.

The local adapter emits only connection, DNS, TLS, alert and sensor-counter
metadata. The authenticated existing log API receives at most 64 KiB per exact
canonical envelope; no packet/body field is accepted. Canonical originals are
encrypted in the existing log journal. The envelope also identifies the native
record's SHA-256; exact native engine output and PCAP remain separate pilot
artifacts. A producer-supplied hash alone is not proof that an engine ran.
Original publication, committed receipt and searchable index are separate
boundaries; indexing remains asynchronous.

Zeek associations require the same source, sensor, run, profile, UID, tuple
and bounded connection interval. UID or same-site coincidence is insufficient.
TLS metadata is not decrypted application content or certificate trust proof.
Coverage distinguishes offline analysis, stale records, absent records,
reported capture-drop counters and unknown loss. Zero in a reported counter
does not prove that every loss mechanism was measured.

Suricata matches become retained point findings under their source's network
evidence disclosure. Operators acknowledge, assign, investigate, explicitly
link an incident, record benign/false-positive/confirmed/inconclusive disposition
and close. Current versions and eligible owners are required; closed findings
are terminal. There is no source-silence recovery, automatic page, availability
state change or platform blocking. Reviewed network metadata is excluded from
the automatic operational log-rule evaluation path. Actions and links are
bounded, audited and subject to current source/asset/site authority; restricted
incident links require configuration authority.

Baselines compare exact observed record sizes using nearest-rank median/P95
with at least 20 strictly earlier comparable source/profile/protocol/port records.
For Zeek, the displayed cohort is selected from up to 50 observed cohorts by
the largest earlier history and compares origin bytes. IPFIX uses the latest
matching record's cohort. Sampling and missing intervals remain unknown;
these comparisons do not forecast, estimate link utilization or create alerts.

## Reproduce the original offline engine pilot

Use the pinned Zeek image digest in `scripts/network-metadata-pilot.py` and the
privately extracted Debian Suricata 7.0.10 binary and dependencies under
`.local/network-pilot-tools/suricata-root`. No system package installation,
live capture, firewall changes or engine service startup is needed. Docker
analysis uses no network, an ordinary UID, dropped capabilities, a read-only
root/capture mount and bounded resources. Suricata reads only the generated
capture and original benign marker rule.

```sh
python3 scripts/network-metadata-pilot.py --run --output artifacts/verification/my-network-native
python3 scripts/run-ipfix-pilot.py --run --scenario network-metadata \
  --records artifacts/verification/my-network-native/native-data.json \
  --evidence artifacts/verification/my-network-installed.json
python3 scripts/sec503-exercises.py \
  --dataset artifacts/verification/my-network-native/native-data.json \
  --worksheet artifacts/verification/my-network-exercises
# Fill a copy of answers-template.json, then score it:
python3 scripts/sec503-exercises.py \
  --dataset artifacts/verification/my-network-native/native-data.json \
  --answers my-answers.json --report my-score.json
```

The installed runner uses its own disposable PostgreSQL 17 cluster, TLS test
server, non-owner runtime and fixture requester/reviewer identities. It verifies
33 native metadata records, encrypted canonical originals, duplicate replay,
native DNS/TLS associations, shared incident attribution, owned finding actions,
explicit incident linkage, no automatic notifications and persisted reviewer-site
revocation. It cleans up its database/API processes. Indexing is a test double;
independent human acceptance and real VictoriaLogs are not claimed. Set
`TMPDIR`/`GOTMPDIR` to a private workspace scratch directory if `/tmp` lacks space.
Use a short temporary path for Chromium's Unix sockets.

Earlier pilot evidence: [native capture/output manifest](../artifacts/verification/network-native-pilot-final/manifest.json),
[source-bound verification summary](../artifacts/verification/sec503-network-final.json),
[installed pilot](../artifacts/verification/network-metadata-installed-final.json),
[hydrated browser checks](../artifacts/verification/network-browser/evidence.json),
[original worksheet](../artifacts/verification/network-operator-exercises-final/worksheet.md)
and [rubric self-check](../artifacts/verification/network-exercise-rubric-final.json).
The rubric self-check validates scoring; it is not an operator qualification.

## Actual VictoriaLogs and full-console follow-up

Use the same retained dataset and a reviewed absolute VictoriaLogs executable:

```sh
npm --prefix frontend run build
NOC_TEST_VICTORIALOGS_BINARY=/absolute/reviewed/victoria-logs-prod \
  python3 scripts/run-ipfix-pilot.py --run --scenario network-real-store --race \
  --records artifacts/verification/network-native-pilot-final/native-data.json \
  --evidence artifacts/verification/my-sec503-real-store.json
```

The runner owns disposable PostgreSQL17, protected originals, actual authenticated
loopback VictoriaLogs and the full built console. Browser sessions are real SQL
fixtures; Chromium pins the ephemeral HTTPS server key. Native source approval,
all33 originals/index identities, shared capture-clock interval, browser finding
acknowledgment/reload, complete API lifecycle, real console log search and
persisted workspace/site restrictions are checked. It leaves no persistent server.

The actual worker resumes receipts after an index outage and graceful API/pool/
journal reopen. A one-hour index flush interval is deliberately used only as
fault injection: a SIGKILL loses33 acknowledged copies, and authenticated exact
replay requeues/restores them without changing receipt identity, source totals or
freshness. An unavailable index is not evidence that a copy is missing. Repair
rechecks source/profile/asset/reviewer/credential and receipt-version authority
and is audited. This does not run an automatic index census or general restore.
Existing indexed old clock projections are preserved; pending older originals
can receive source-clock projections while preserving bytes and redactions.

Final [actual run](../artifacts/verification/sec503-real-store-live-final.json),
[summary/source identities](../artifacts/verification/sec503-real-store-summary.json)
and [report](reports/SEC503-REAL-STORE.md) declare exact checks/skips, archived
source/native originals, retained failures and limitations. No SEC503 migration
is added; captured existing schema28 comes from concurrent native work. Go build
scratch can use workspace directories; give Chromium a short TMPDIR. Transfer
gitignored evidence and completed operator review to retained storage together.

## Guided operator entry

The retained localhost worksheet can be completed without editing answer JSON:

```sh
python3 scripts/sec503-exercises.py --interactive
```

Run this yourself in a terminal from the repository root. It uses the existing
native dataset and pending review template under `artifacts/verification`.
Enter your name and all13 answers; Enter records an unknown answer. Boolean
answers accept true/false or yes/no, lists use commas, and exact byte counters
remain decimal strings. No answer is filled automatically. The score appears
only after the complete answer set has been entered.

The command creates private new `answers.json`, `operator-score.json` and
`review.json` in `artifacts/verification/sec503-real-store-operator`. Existing
files are never overwritten. The pending review draft includes the entered
operator name/completion clock and exact answer/score hashes; reviewer name,
review date and acceptance remain pending. A different reviewer must inspect
the answers, mistakes and unsafe assumptions and complete the existing review
record. The entered identity is self-reported; this CLI does not authenticate a
human, confer product authority or establish production qualification.

To use another retained dataset or output location, supply `--dataset`,
`--answers` and `--report` together with `--interactive`; optional
`--review-template` and `--review-draft` must be supplied together and the template
must be pending/unreviewed and match the selected dataset hash. Ordinary
`--answers FILE --report NEW_FILE` scoring remains available for retained answer
files. If interrupted before all answers are entered, no output is written.
An output-write failure exits unsuccessfully and preserves any files already
created; inspect them and rescore retained answers rather than overwrite them.

[Guided-entry verification](../artifacts/verification/sec503-guided-entry.json)
records seven actual CLI regressions and retained-native/blank-template
compatibility. These are fixture/tooling checks, with human acceptance still
pending; original pilot/answer/review templates are unchanged.

## Production boundaries

Shared investigation, metadata adapters, point lifecycle, coverage disclosures,
advisory baselines and scored original exercises are implemented for this bounded
localhost/offline pilot. Live packet retrieval, production sensor-loss measurement,
continuous sensor service packaging, measured capacity/retention and forecasting
remain separate requirements. This increment adds no database migration or new
storage service; it reuses the existing log metadata/journal and flow stores.

Before using a real device, identify its model/firmware, actual export fields
and sampling settings; qualify its template/restart behavior and supported
failure/recovery cases. Choose observation points, retention/capacity and
independent operators/reviewers before estate commissioning.

See [source assessment](SEC503_PRODUCT_IMPROVEMENTS.md) and
[service diagnosis](SERVICE_DIAGNOSTICS.md) for the larger implementation
boundaries.

