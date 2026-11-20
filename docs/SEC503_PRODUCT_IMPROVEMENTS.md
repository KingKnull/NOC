# SEC503 2021: improvements for AETHER ATLAS

Product-policy boundary: source-course references to machine learning describe the course, not an AETHER implementation requirement. Under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance), product improvements use deterministic rules, conventional statistics, graph calculations and reviewed evidence; AI/ML product features are excluded.

Assessment date: 14 November 2026. Source: [SEC503 2021.pdf](<../SEC503 2021.pdf>), 1,400 PDF pages, compared with the current product documentation and selected implementation paths. All page references below use the PDF viewer's page number; the individual course books restart their printed numbering.

**Recommendation:** use SEC503 to improve network diagnosis, traffic visibility, and evidence-backed investigations. Extend ATLAS's existing collection, response cockpit, policy review, and incident workflows. Introduce security monitoring as an optional integration with its own finding lifecycle.

The initial assessment below describes the source-based recommendations. After approval to proceed, the first increment was implemented: a fixed DNS/TCP/certificate/HTTPS profile, retained stage evidence in the existing response cockpit, reviewable numeric presets and optional external event signal kinds. See [Service diagnostics](SERVICE_DIAGNOSTICS.md) for setup, validation and limits. A bounded native IPFIX record path, scoped traffic investigation and isolated localhost pilot are now available; see [Local SEC503 pilot](LOCAL_SEC503_PILOT.md). The other ranked improvements remain proposed work; no production release qualification is implied.

## What the course contributes

| Material | PDF pages | Useful product lesson |
| --- | --- | --- |
| 503.1: Traffic analysis fundamentals | 1–170 | Link/IP behavior, packet interpretation, and examining evidence behind an alert. |
| 503.2: Filters, TCP, UDP, ICMP, IPv6 | 171–357 | Diagnose connection refusal, timeouts, retransmissions, path errors, and capture artifacts. |
| 503.3: Scapy, reconstruction, Snort/Suricata, HTTP/DNS | 358–527 | Build reproducible network scenarios and connect signature matches to protocol evidence. |
| 503.4: Sensor architecture, TLS, Zeek, correlations, evasion | 528–682 | Monitor at useful network locations, correlate related observations, and disclose visibility limits. |
| 503.5: NetFlow/SiLK, analytics, machine learning | 683–786 | Attribute traffic, investigate historical connections, forecast demand, and understand overfitting. |
| 503.6: Guided investigation challenge | 787–804 | Teach operators through progressive investigation and evidence-based answers. |

The remaining pages include the index, exercises, solutions, and setup material. The PDF references separate course VM/capture datasets; no `.pcap`, `.pcapng`, or `.ipynb` files were found in the repository file listing. Create original lab datasets for product acceptance and training.

## Current product fit

The [project gap audit](PROJECT_GAP_AUDIT.md), [feature register](ENTERPRISE_FEATURE_GAP_REGISTER.md), and [execution roadmap](EXECUTION_ROADMAP.md) already identify most of the relevant opportunities. Avoid creating duplicate projects with different names.

Existing foundations worth reusing are approved Telegraf collection, numeric detection and separate evidence-gap alarms, retained check history, immutable policy revisions, source-event deduplication, workspace/site scopes, incident links, paging evidence, and the response cockpit. [Numeric backtesting](NUMERIC_POLICY_BACKTEST.md) already demonstrates a useful pattern: bounded simulation that cannot publish operational effects. [Counter-rate code](METRIC_COUNTER_RATES.md) now exists, although the broader register's DET-008 row still describes a missing qualified evaluator; real vendor wrap/reset behavior remains open.

At the initial review, dedicated syslog/log ingestion, flow analysis, Zeek/Suricata adapters, packet investigation, and multi-resource correlation were not found in the reviewed application/deployment sources. Concurrent log-intelligence work is outside this increment and needs its own verification. Presence in planning documents does not establish implementation. Existing pilot, identity/isolation, paging, recovery, and capacity gates remain the first release priorities.

## Ranked improvements

The ordering below is a recommendation within this extension, not a reassignment of catalogue P0/P1/P2 priorities.

| Order | Improvement | Operator benefit | Existing backlog alignment | Course evidence |
| --- | --- | --- | --- | --- |
| 1 | DNS/TLS service diagnosis | Explain whether access failed during name resolution, connection establishment, TLS negotiation, or the application response. | MON-033, MON-018; extend existing HTTP/TCP profiles | 255–284, 475–491, 555–565 |
| 2 | Flow-backed traffic investigation | Identify which hosts, peers, ports, and directions consumed a congested link. | TEL-011, TEL-013/TEL-015; REP-025; TEL-014 when sampling is needed | 701–722 |
| 3 | Unified investigation evidence | Move from an alert to relevant checks, logs, flows, rule definitions, and service context in the existing cockpit. | TEL-009/TEL-010, TEL-016, INT-001; INTEG-010 for optional packet artifacts | 13, 576–579, 725–726 |
| 4 | Sensor coverage and uncertainty | Show when the system cannot observe a path or confidently interpret a capture. | TEL-007, INTEG-014, REP-012, GOV-002 | 265, 540–549, 617 |
| 5 | Zeek metadata and bounded correlations | Investigate related sessions and detect unusual activity with explicit supporting observations. | TEL-009/TEL-016, INT-001, INTEG-001–004; new Zeek-specific adapter scope | 568–579, 608–648 |
| 6 | Optional IDS findings | Bring Suricata/Snort findings into an owned investigation with signature and traffic context. | DET-001–003, INTEG-002–004; new IDS-specific adapter scope | 410–455, 533–538 |
| 7 | Baselines and demand forecasts | Recognize unusual traffic and plan link/storage upgrades before capacity is exhausted. | DET-012/DET-013, REP-016–019, REP-009 | 646, 741–761, 775–779 |
| 8 | Original investigation exercises | Train operators to distinguish network failure, collection failure, and suspicious behavior. | OPS-017, GOV-014/GOV-015, INTEG-004 | 363–384, 790–797 |

### 1. DNS/TLS service diagnosis

Add an approved DNS profile with the selected resolver, query name/type, expected answers or response policy, query latency, and explicit failure categories. Pair it with a TLS profile recording handshake outcome, hostname/chain validation, expiry, and probe location. The current five Telegraf templates do not provide supported DNS or dedicated certificate-expiry profiles; this requires collection and detector-contract work.

An operator should see a conclusion such as “The branch probe receives SERVFAIL from its configured resolver; the application endpoint remains reachable from the core probe,” followed by the observations that support it. Timeouts, TCP resets, and ICMP errors have different meanings. A timeout alone cannot establish which device or firewall caused the failure. Packet retransmissions can indicate network loss, reordering, or incomplete capture; report the observation and its limits.

Acceptance: independently induce resolver failure, a stopped listener, a silent firewall drop, certificate expiry/untrusted issuer, and application failure. Verify the distinction, probe provenance, missing-data state, incident context, and explicit recovery evidence. Use measured scheduling/freshness budgets rather than assuming immediate diagnosis.

### 2. Flow-backed traffic investigation

Start with one protocol actually exported by the pilot estate, preferably qualified NetFlow v9 or IPFIX. Use an established local collector and query backend; SiLK is taught in the PDF and is a candidate to evaluate. Add sFlow only when its sampling tradeoff matches a supported device and operator need.

The first useful screen is a time-bounded traffic breakdown by source, destination, protocol, port, direction, site, and exporter/interface, with a pivot into the existing asset/incident view. For a link-utilization alert, an operator can identify a backup transfer or a newly busy host without inferring identity from an aggregate counter.

Preserve exporter identity, observation domain, template revision, export sequence, sampling information, start/end/export/receipt times, and the collector's normalization version. NetFlow records may be directional, split across active-timeout intervals, sampled, or duplicated by overlapping observation points. A five-tuple alone is not a durable session identity across time, NAT, and exporters. Do not present stitched flows or estimated sampled bytes as exact measurements. Match flow attribution against interface counters only with aligned scopes, intervals, and byte definitions.

Acceptance: missing templates, exporter restart, delayed/duplicate export, IPv6, long-lived flows, overlapping sensors, and sampled traffic must produce accurate totals or disclosed uncertainty. The PDF's statistics and timing examples are instructional, not ATLAS performance targets.

### 3. Unified investigation evidence

Extend the response cockpit with authorized pivots into related records. Keep a common time range and asset/service context. Display source and receipt clocks, observation point, rule/configuration revision, and whether the result is an observed fact, a hypothesis, or an operator assessment.

Useful questions include “What else did this host contact?”, “Did the DNS response precede this connection?”, and “What changed before latency increased?” Initially provide linked evidence and manually reviewed associations. Automated multi-resource correlation is additional engine work, not a feature supplied by displaying records together.

Use Zeek's UID to connect records within a particular analysis run. The PDF explicitly notes at page 578 that rerunning the same capture can produce a different UID. Namespace joins by deployment/sensor/analysis run, and design replay identity separately; a bare UID is unsuitable as a globally stable deduplication key. DNS relationships also require client/resolver context, TTL/time bounds, caches, and visibility assumptions, rather than an unrestricted IP/domain join.

Acceptance: every visible association names its source records and time bounds. Restricted sites/workspaces remain isolated, including query results, counts, artifact previews, and downloads. Partial, delayed, expired, or inaccessible evidence remains explicit.

### 4. Sensor coverage and uncertainty

An available sensor is not proof that it observed the required traffic. Record the approved interfaces/VLANs, TAP/SPAN or exporter arrangement, observation direction, expected paths, software/configuration version, capture/export drops, processing lag, and retention coverage. Where a device exposes no reliable loss counter, display that measurement as unavailable.

Prefer session-consistent distribution when using multiple packet workers. A perimeter observation cannot establish visibility of internal east-west traffic. Avoid calling traffic quiet merely because a sensor or SPAN feed is silent. Keep collection status, required-path coverage, observed traffic behavior, and service health as separate facts.

Capacity must be measured in traffic rate, packet rate/size, concurrent flows, protocol mix, and storage throughput, in addition to ATLAS's device/event counts. At a sustained 1 Gbit/s of captured traffic, raw packet bytes alone are approximately 10.8 TB per day before file overhead, compression, filtering, or redundancy. The course's suggested seven-day capture period at page 551 is not an appropriate universal default.

### 5. Zeek and behavioral correlation

Register rows: **TEL-024** (Zeek network session metadata, partial) and
**TEL-023** (osquery host endpoint inventory/posture telemetry, missing) were
added 17 November 2026 under [ADR-045](decisions/OSQUERY_ZEEK_SCOPE.md). Zeek
provides the network vantage point; osquery provides the host vantage point.
Neither sets availability, closes incidents or asserts absence, and both record
their own loss, staleness and definition revisions.

Pilot one passive sensor producing approved JSON representations of connection, DNS, TLS, notice, and operational-health records. Normalize locally and send bounded findings/metadata references into ATLAS. Keep bulk evidence in a separately qualified local store.

Run protocol/session correlation near the sensor where practical; reserve cross-device/site and service context for ATLAS. Define bounded windows, expiration, state recovery, replay rules, late-arrival handling, and immutable script revisions. The PDF's examples are teaching exercises, not complete production lifecycle contracts.

Initial candidate detections are unusually large outbound transfers, persistent connections, excessive unique peers, and an unexpected resolver path. Evaluate against asset roles and known backups, replication, management sessions, and approved scanners. “No observed prior DNS resolution” is weak evidence: caching, literal IPs, encrypted DNS, and incomplete observation are legitimate explanations. Long duration or high volume alone does not establish compromise.

For ongoing sessions, use explicit periodic observations rather than waiting for the final connection log. Each periodic record must distinguish incremental from cumulative values so retries and replay cannot multiply totals.

### 6. Optional IDS integration: fix event semantics first

The current [Event structure](../backend/internal/platform/model.go) represents `firing`/`recovered` condition transitions. In [generic event application](../backend/internal/platform/events.go), `apply` sets asset state to `down` for a firing event and keeps it down while another generic, non-metric/non-coverage firing alert exists (lines 385–397). That behavior cannot safely represent arbitrary security findings.

**Prerequisite:** separate availability conditions, security findings, performance conditions, and evidence gaps. Only declared availability observations should drive an availability state. A Suricata match must not make a reachable firewall appear down, and closing the investigation must not establish device or service recovery.

Generic event application also applies asset maintenance suppression at lines 371–381. Security notification handling needs an explicit reviewed policy; ordinary device maintenance must not automatically silence a security finding. IDS matches are often point observations with no natural source `recovered` event. Define acknowledgement, investigation, disposition, and closure separately instead of inventing recovery after a timer.

Suricata EVE JSON is a practical adapter candidate. Preserve signature ID/revision, engine/ruleset version, flow context, observed engine action, source confidence, and evidence references. Distinguish an alert from verified blocking and from verified compromise. Reuse owned incidents and paging only after those semantics and routing decisions are defined.

### 7. Baselines and forecasts

Begin with transparent traffic summaries, time-of-week comparisons, quantiles, and simple forecast candidates. Build on trusted counter-rate history and approved collection definitions. Keep current numeric policies authoritative until a separately reviewed baseline lifecycle exists.

Segment by site, asset role, and workload; disclose missing history, maintenance, resets, and baseline age. Validate on later chronological intervals and different devices/sites. Compare against a simple baseline and record false-positive rate, missed known scenarios, warning lead time, and uncertainty. A better fit to training data is not evidence of useful forecasting; the course demonstrates this at pages 758–761.

Use independent scenario ground truth and reviewed operator outcomes. Investigations triggered by existing rules are a biased dataset. A rule revision, backup schedule change, or new workload should not silently become trusted “normal” behavior. Forecasts remain advisory until measured on representative installations.

### 8. Learning and original lab scenarios

| Learning block | Skills/tools | Original exercise | Product evidence produced |
| --- | --- | --- | --- |
| TCP/IP and filters | Wireshark, tcpdump/tshark; ARP, IPv4/IPv6, TCP/UDP/ICMP | Contrast listener refusal, silent drop, path error, and incomplete capture. | Failure categories and diagnosis runbooks. |
| Flow analysis | NetFlow/IPFIX semantics; SiLK filtering/statistics | Attribute a scheduled backup during congestion; replay duplicate and delayed exports. | Traffic-query requirements and correctness fixtures. |
| Sensor placement and Zeek | TAP/SPAN limits; connection/DNS/TLS logs; scripting | Observe one path, deliberately hide another, and correlate with explicit time bounds. | Coverage contract and evidence-link acceptance cases. |
| Signature validation | Suricata/Snort; Scapy packet construction | Reproduce an authorized benign test match and an evasion/parser-boundary case. | Adapter identity, finding lifecycle, and versioned rule evidence. |
| Statistics | Python/data analysis; chronological validation and overfitting | Forecast a growing link and test it against later data and a schedule change. | Candidate forecast accuracy and limitation reports. |
| Operator practice | Investigation, ownership, escalation, and recovery review | Work through an original outage or suspicious-transfer scenario with progressive clues. | Measured task time, mistakes, evidence quality, and training completion. |

Training and replay must use an isolated execution context without real pages, incidents in operational queues, blocking, or privileged actions. Score evidence quality and correct treatment of unknowns, as well as finding the intended answer. The existing numeric simulation establishes a useful pattern but does not implement a generic network-training system.

## Proposed implementation sequence

1. **Keep release foundations first.** Commission the existing operational loop and resolve the documented current-schema recovery mismatch. Define the pilot devices, operators, and supported failure contracts. Research and lab work can proceed alongside this.
2. **Ship one diagnostic improvement.** Implement DNS/TLS evidence for a named service path and expose it through the existing incident workflow. Add authorized links to existing local logs when available; native log ingestion remains separate work.
3. **Ship one traffic integration.** Qualify one local NetFlow/IPFIX collector/backend against one exporter. Deliver scoped time-bounded top-talker queries, visibility status, and replay/outage evidence.
4. **Add a passive Zeek pilot.** Deliver metadata joins and a small set of reviewed correlations. Measure operator usefulness and sensor loss/lag before expanding coverage.
5. **Introduce optional IDS/packet investigation.** First complete separate finding and availability semantics. Prefer bounded capture retrieval from a selected backend over developing a new packet engine. An evaluated packet system such as Arkime is an architectural candidate, not a PDF-derived or installed product capability.
6. **Add forecasts and training.** Proceed when historical evidence and operator feedback support meaningful validation. Adopt one justified model/scenario at a time.

## Engineering boundaries

- Retain Go, React, PostgreSQL, Telegraf, and VictoriaMetrics for their existing roles. Use established protocol/sensor tools. PostgreSQL should hold authoritative workflow state, authorization, configuration revisions, and evidence metadata; a selected local backend should hold high-volume flow/log/packet data. Decide that backend from scoped retention/query/isolation requirements and measured load.
- The generic event validator enforces a 16 KiB envelope, and its application path creates operational alerts. Do not push every raw flow, log, or packet through that path. Submit bounded derived findings and authorized artifact references. General event/producer budgets remain open; existing numeric sample budgets do not automatically protect a new pipeline.
- Reuse enrollment principles, immutable configuration review, retained receipts, and replay fences. Define a real capability/compatibility contract for each new adapter; the general connector SDK/harness is still incomplete.
- Bind evidence references to workspace/site/source and access policy. Broker backend queries through authorization; an unrestricted backend URL can bypass ATLAS isolation. Audit artifact access and apply separate retention/hold/deletion controls. Existing PostgreSQL policies do not automatically govern external packet or log storage.
- The current key-name scrubber in `events.go` is not payload redaction: credentials or sensitive content can occur inside arbitrary strings and captures. Declare allowed fields and bounded retrieval, and evaluate content handling for the selected artifact type.
- Measure improvements using operator diagnosis time/error, accurate traffic attribution, query completeness/latency, collection gaps, false-positive cohorts, and verified recovery. No capacity or security-effectiveness claim follows from installing a tool or passing a small fixture.

## What needs updating from the 2021 material

Retain the protocol reasoning and investigative methods; independently check current tool releases, syntax, analyzers, maintenance status, and supported exporter firmware before adoption. Some details are dated or inaccurate:

- TLS 1.3 does not require TCP Fast Open; its TLS resumption/0-RTT mechanisms and TCP Fast Open are distinct. Do not carry the coupling shown at page 557 into a detector contract.
- Passive encrypted-traffic visibility depends on the protocol and deployment. TLS 1.3 encrypts the server certificate, and ECH can conceal useful ClientHello fields. HTTP/3 uses QUIC. Obtain certificate-expiry evidence from active probes or managed endpoint telemetry; do not assume a passive TLS sensor can read every certificate or hostname.
- DNS over TLS and DNS over HTTPS are established protocol choices, not proof of malicious behavior. The 2021 discussion should not become a policy that interprets absent plaintext DNS as compromise.
- Juniper J-Flow and sFlow are distinct technologies; the equivalence implied at page 701 is unsuitable for adapter design. Qualify the exact exporter protocol.
- Do not assume present-day Snort/Suricata protocol support or rule syntax matches the course's examples. Evaluate the selected engine/version, reassembly, and protocol analyzer behavior directly.

Create original rules, fixtures, documentation, and training exercises from these lessons rather than packaging course slides, lab text, or datasets into the product.

**Best first deliverable:** an incident investigation that explains a DNS/TLS failure and, when a qualified flow source is available, shows the traffic associated with the affected service. This directly supports ATLAS's infrastructure-intelligence purpose and gives operators a measurable improvement in diagnosis.

**14 November 2026 localhost/offline increment:** shared asset/time investigation,
reviewed IPFIX observation mappings, actual offline Zeek 9.0.1/Suricata 7.0.10
metadata adapters, owned point findings, explicit coverage/loss disclosures,
advisory exact record-size median/P95 baselines and original scored exercises
are now implemented. The native engine → authenticated HTTPS → encrypted
canonical journal/non-owner PostgreSQL → incident workflow was exercised in a
disposable pilot. Live capture retrieval, production sensors, measured loss,
forecasting and capacity/release qualification remain separate work. See
[the runbook and retained evidence](LOCAL_SEC503_PILOT.md).
