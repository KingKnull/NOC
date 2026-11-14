# SEC503 network investigation implementation

Scope: user approved shared asset/time incident investigation, an isolated Zeek
connection/DNS/TLS pilot, Suricata findings with an owned security lifecycle,
coverage reporting, statistical baselines and original operator exercises.
Localhost/offline execution remains the deployment boundary.

1. Reuse bounded IPFIX records and the existing encrypted log journal. Do not
   add a new database or bulk packet engine. Incident queries re-evaluate
   workspace/site, linked-alert audience, source/profile and asset access.
2. Expose a bounded common time window and explicit reviewed observation
   mappings. Current mapping/revision changes invalidate old attribution.
3. Register independently enabled Zeek/Suricata log sources with immutable
   retained analysis-run identity binding, engine/ruleset provenance, observed assets/paths and
   explicit offline/passive mode. Normalize an allowlist of metadata locally.
   Scope Zeek UID joins by source/sensor/analysis run, tuple and time.
4. Derive retained Suricata point findings from admitted records. Provide
   acknowledge, assign, investigate, disposition/close and explicit incident
   linking; no timer recovery, auto pages, device-down effects or blocking.
5. Add sensor health metadata and freshness, reported drops and unknown loss.
   Coverage describes declared paths only, never proven visibility.
6. Provide transparent median/quantile comparisons from comparable records.
   Missing intervals, insufficient history and sampling remain unknown. No ML,
   silent learning or automatic operational effects.
7. Generate original PCAPs and run real offline Zeek/Suricata engines when
   available, then ingest normalized output over the actual authenticated API.
   Add scored deterministic exercises from these scenarios.
8. Verify malformed input/identity, exact counters, replay, namespace/tuple/time
   joins, access revocation, bounded queries/storage, lifecycle immutability,
   failure/recovery, meaningful native engine outcomes and responsive UI.

No new migration number is claimed by this increment: existing log receipts,
source configurations and detections supply the authoritative metadata. Native
discovery/recovery/SENTINEL work and migration025 remain separate. Production
sensor deployment, real packet loss, device support and capacity stay unqualified.

Design: existing graphite React/Vite console, tabular clocks/counters, compact
protocol evidence rows, amber unknown coverage and operator-owned findings.
No external component inspiration is required.

## Delivered localhost/offline scope

All seven implementation steps are delivered. The common alert/incident network
endpoint, reviewed IPFIX observation mapping, typed network sources, bounded
allowlist metadata, encrypted canonical originals/staged recovery, point finding
actions, source/run/tuple/time joins, truthful coverage, nearest-rank advisory
baselines, console controls and original 13-question scorer are present.
Native Zeek 9.0.1 and privately extracted Suricata 7.0.10 processed a generated
PCAP. The installed pilot accepted 33 metadata records over HTTPS into non-owner
PostgreSQL, preserved originals and replay identity, exercised the finding/incident
workflow and persisted reviewer revocation. Browser checks use a labelled mocked
API; installed transport/persistence evidence is separate.

Production/loss/capacity/release qualification is still outside this pilot scope.
See [runbook and exact evidence](../LOCAL_SEC503_PILOT.md).

