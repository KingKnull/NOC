# Local SEC503 pilot: IPFIX and service diagnosis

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

## Broader SEC503 work

Service diagnosis and this bounded flow pilot are implemented. The existing
service cockpit and exporter-asset pivot supply initial linked investigation
evidence; they do not supply automatic cross-resource correlation. Zeek,
Suricata/IDS adapters, packet retrieval, production sensor-loss measurement,
baseline/forecast lifecycles and scored training workflows remain separate
implementation increments. Existing `signal_kind` event semantics are the
IDS prerequisite, not an installed IDS integration.

Before using a real device, identify its model/firmware, actual export fields
and sampling settings; qualify its template/restart behavior and supported
failure/recovery cases. Choose observation points, retention/capacity and
independent operators/reviewers before estate commissioning.

See [source assessment](SEC503_PRODUCT_IMPROVEMENTS.md) and
[service diagnosis](SERVICE_DIAGNOSTICS.md) for the larger implementation
boundaries.

