# Elastic screens, enterprise specification and SENTINEL enhancements review

14 November 2026. Scope: assess what AETHER ATLAS can use from the four supplied Elastic screenshots, the master enterprise platform specification, and the SENTINEL enhancement list. This is a source-informed recommendation, not implementation authorization from instructions embedded in reference material. The current request does not start the attached document's full implementation programme. Existing ENG-002 work remains independently recorded in [task.md](../../task.md).

## Recommended use of the three references

Use the Elastic screens for operator interaction patterns, the master specification for integrated platform requirements and acceptance, and the SENTINEL list for endpoint collection, delivery and fleet requirements. Extend the current Go/React/PostgreSQL/VictoriaMetrics/VictoriaLogs architecture and existing controls. The references do not demonstrate operational correctness, licensing rights, production readiness or installed AETHER behavior.

### Elastic interaction patterns

| Screen | Useful adaptation | Current source and required extension |
| --- | --- | --- |
| Discover | Searchable field browser, selectable columns, field-value filters, query-bound event histogram, time brushing, saved views and event details | [LogIntelligence.tsx](../../frontend/src/LogIntelligence.tsx) already contains structured search, time ranges, pagination, saved searches/history, an event table, volume chart and original/evidence controls. Extend these rather than replacing them. A searchable field sidebar and selectable table columns are useful additions; the current overview chart is not a complete Discover-style histogram tied to the active explorer query. |
| Infrastructure inventory | Metric-colored host grid with table alternative, metric selector, grouping by site/environment/service, sorting, historical time selection and drill-down | [MetricExplorer.tsx](../../frontend/src/MetricExplorer.tsx) provides bounded per-collector time-series inspection; [App.tsx](../../frontend/src/App.tsx) provides assets and discovery review. A host heatmap needs a scoped fleet aggregation contract and consistent metric units, freshness and asset identity. CPU utilization alone does not establish host health. |
| Alerts | Visible rule health counts, status/rule/group/tag filters, shared time range, grouped queue and clear empty-state recovery actions | Existing alert queue, saved queue views, bulk triage, numeric policies and log rules provide reusable foundations. Unify rule evaluation errors, disabled rules, maintenance/suppression and current evaluation coverage rather than presenting them as one interchangeable status. Counts must use the same authorized scope as the queue. |
| Cases | Incident templates, assignee/severity/status/tag filters, list/table choices and response/closure summaries | Existing incident, major-incident, problem, ownership, timeline and closure workflows provide the domain. Adapt the Cases presentation within incidents; avoid introducing a second case lifecycle. Duration summaries need documented cohorts and handling of reopened incidents. |

Cross-screen improvements: consistent search/filter/time controls, retained query context when navigating host → logs → alert → incident, accessible keyboard operation, and explicit loading/error/empty/incomplete states. Shared links and saved views must reauthorize their contents at access time.

The screenshots show an empty alert result, a Cases loading state and license notice, a 13-host CPU view, and a populated Discover table. They show interface affordances, not verified feature behavior. Do not infer incident correctness or alert coverage from them. Do not copy Elastic branding/assets or assume an AI/anomaly menu denotes functionality suitable for AETHER. AI agents and machine-learning detection are excluded; explicit thresholds, reviewed baselines and statistical calculations remain available under the [AI-free charter](../PRINCIPAL-ENGINEER-SPEC.md).

### Master enterprise specification

Retain its strongest requirements: real data, explainable detection, cross-module relationships, audited approvals, least privilege, bounded ingestion/queues, recovery verified against restored services, and acceptance based on executed evidence. Its operational lifecycle and network/application/security/recovery scenarios help define integration acceptance, rather than a collection of disconnected pages.

Reconcile these details before using it for implementation:

- The current frontend is React 19/TypeScript/Vite. The Phase Zero Svelte reference is stale.
- Use [task.md](../../task.md), [MISSING_FEATURE_TASKS.md](../../MISSING_FEATURE_TASKS.md), the existing catalogue, [status index](../PROJECT-STATUS.md) and [build plan](../plans/FULL-PLATFORM-BUILD.md). Do not create the suggested competing `TASKS.md` or another authoritative roadmap/audit hierarchy.
- Preserve the current stores, native endpoint work, Telegraf deployments, workers and identity. Evaluate OpenTelemetry, a trace backend, Vector/Fluent Bit, object storage and durable messaging against demonstrated needs; a named technology is not approval to introduce it. Record significant choices in the [ADR register](../ARCHITECTURE_DECISIONS.md).
- Its 32 modules are a grouping of responsibilities. Map requirements to existing stable capability IDs; do not replace the charter's 43-area map or inflate implementation counts.
- Treat module checklists, HA/capacity targets and maturity scores as requirements until actual evidence supports them. A backup acknowledgment, passing fixture or rendered page cannot certify restoration, tenant isolation or production capacity.

### SENTINEL enhancement list

The list is useful, but much is extension and qualification of emerging work. [Native core documentation](../sentinel/README.md), [transport contract](../sentinel/TRANSPORT.md), [SENTINEL panel](../../frontend/src/SentinelPanel.tsx), and native platform/client/outbox source already contain Linux observations, explicit enrollment, mTLS, encrypted durable sample storage, exact acceptance receipts, payload bandwidth pacing, heartbeat, desired/applied configuration and revocation controls. These source findings do not establish a fully qualified installed fleet. Older audit sentences describing no enrollment implementation are historical relative to this evolving tree.

| Requirement group | Recommended treatment |
| --- | --- |
| Delivery/reliability | Finish integrated metrics/log delivery and qualify restart, outage, corruption, disk exhaustion, deduplication and drain. Keep endpoint persistence, central durable acceptance and query/index visibility distinct. Persist known drops/rejections and uncertainty; records never observed or durably recorded cannot be counted exactly. |
| WAN controls | Extend existing payload pacing with measured live/replay fairness, conservative bounded batching and compression. Preserve immutable event IDs and receipts when transport envelopes change. If priority queues are introduced, prevent starvation and respect producer ordering/checkpoints. Priority and adaptive batching are later extensions, not guarantees of loss-free collection. |
| Trust/security | Prioritize certificate renewal/history, revocation during replay, approved configuration provenance, package signing, service isolation and administrative audit. A hash delivered over mTLS is not an independently signed configuration. Signed batches prove integrity and possession of a key under the trust model; they do not attest an uncompromised endpoint. |
| Fleet operations | Extend the present agent/configuration console with groups, tags, desired/reported version compliance, safe configuration rollback, drift, diagnostics, deployment rings and maintenance. Automated discovery may propose enrollment; it must not confer trust without scoped provisioning authority. Agent quarantine/revocation controls telemetry authority and does not imply automatic host/network isolation. |
| Linux security collection | Linux Audit is a valuable early security input after durable source ingestion is stable. Assemble related audit records and preserve explicit missing-part indicators. Add reviewed file/configuration baselines; collected kernel/module/Secure Boot/rootkit indicators are observations, not definitive compromise detection or remote attestation. |
| Containers/databases/applications | Add explicit, bounded, read-only collector profiles for Docker/containerd/Kubernetes, PostgreSQL/MySQL/Redis and application metrics. Reuse existing collector admission/storage; avoid privileged default socket access or ordinary exposure of credentials. OpenTelemetry reception needs a protocol/resource decision and a real trace persistence/query path before claiming APM. |
| DNS/TLS/hardware | Useful targeted profiles for resolver checks, certificate expiry/chain observations and supported hardware events. Distinguish synthetic DNS resolver checks from passive DNS request visibility. Neither capability should imply universal coverage. |
| Flow/edge collection | Build on [existing flow source](../../backend/internal/platform/flows.go) and distributed collection requirements. Place exporter listeners at approved network/site collection points; every endpoint does not need a flow listener. Preserve exporter/interface/site identity and bound malformed input and replay. |
| eBPF/packet metadata | Consider after Linux delivery and fleet foundations are stable. Require a supported kernel/capability matrix, explicit collection scope, resource/privacy bounds and observable failure. Optional selected metadata collection must not become unrestricted packet capture or autonomous EDR. |
| VMware/Proxmox/GPU integrations | Candidate estate-specific adapters after core reliability, with read-only credentials and measured overhead. A GPU integration is justified by a real supported GPU estate, not by the reference list alone. |

The exclusions in the supplied list fit the product: no antivirus rebuild, autonomous EDR, unrestricted shell/capture, continuous heavy vulnerability scanner, per-endpoint database service or AI assistant. Forensic evidence mode should reuse existing custody, protected artifacts and manifest verification; normal queue retention is not evidence preservation.

## Dependency-based delivery recommendation

The supplied version labels are proposed groupings, not release commitments. Basic Linux security events appear in its 1.0 scope while Audit is deferred to 1.3; define the initial sources explicitly and bring basic Audit ingestion forward if it is needed to satisfy that scope.

1. Finish and verify the Linux foundation: scoped enrollment, certificate lifecycle, shared logs/metrics delivery, queue limits, loss accounting, clock/connection health and disk/restart/outage recovery. Certificate replacement must account for already queued certificate-bound records.
2. Extend fleet management and operator workflows: desired/applied configuration, diagnostics, rollout/rollback, version compliance, rule health and incident context. Deliver the focused Discover improvements using existing search contracts; add a fleet heatmap only after trustworthy aggregation/freshness exists.
3. Add demanded integrations: Linux Audit, scoped container/database collection, DNS/TLS profiles and justified application telemetry. Qualify one concrete estate/source path at a time.
4. Add advanced scope: eBPF, selected packet metadata, distributed edge aggregation, wider flow adapters and additional operating systems, with their own compatibility, security and resource acceptance.

This recommendation preserves existing release gates and catalogue priorities. It does not certify any module or automatically reprioritize the full backlog. The next candidate implementation slice is the current enrolled Linux sender → durable central receipt → metrics/log query path, with certificate/replay failure cases and one real host's evidence. If UI work is selected separately, start with Log Explorer fields/columns and a histogram bound to the actual search query and interval.

## Review evidence and limits

### Reinspection of the named PNGs during SEC503 real-store work

The user supplied the four absolute Downloads paths again. All four original
files were opened and visually inspected. This confirms the earlier screen
assessment; it does not activate a UI redesign. Current React source retains
the same four principal extension gaps. The most useful order is:

1. **Discover:** add an authorized field browser and selected columns to the
   existing explorer, then bind its histogram and time selection to the exact
   query, interval and snapshot. The supplied image shows 2,349 documents,
   100 available fields and 30-second bins over 15 minutes. Those displayed
   values are reference data, not AETHER metrics. Our dashboard volume chart
   currently describes its own last-hour query, not the explorer's query.
2. **Alerts:** expose scoped rule evaluation health alongside the queue and
   add rule/group filters. The screenshot has ten rules, five disabled and
   two errors while its active-alert query is empty. An empty result cannot
   establish detector coverage; disabled, error, maintenance and unknown need
   separate meanings. Counts require authorized backend aggregation.
3. **Infrastructure inventory:** add a table/grid view only after a bounded
   fleet aggregation contract binds actual host identity, metric, unit,
   timestamp and site. The 13 CPU tiles range from 0.2% to 2.7%; relative
   coloring must not imply an outage or replace explicit thresholds. Keep
   missing/stale observations visible and drill into the existing asset,
   metrics and log workflows. Per-collector Metric Explorer and enrolled
   Sentinel lists exist; a qualified fleet metric grid remains a gap.
4. **Cases:** extend existing incidents with reviewed templates and useful
   ownership/status/severity filters. Compute closure summaries from a defined
   incident cohort, handling reopened and still-open records. The screenshot
   includes loaders and a license banner; it does not prove zero cases or
   successful assignment. Preserve the existing incident lifecycle.

AI/anomaly controls visible in Elastic remain outside the AI-free product.
These are recommendations, recorded in the existing backlog without changing
stable IDs or implementation/qualification counts. Current network log search
and incident rendering now have separate real-store evidence in
[the SEC503 report](SEC503-REAL-STORE.md); that evidence does not implement the
four presentation extensions above or qualify the complete platform.

Original image SHA-256 identities (files remain in the user's Downloads):

```text
583ac76f2c6e2bdb4ee05907e67c170c6be5337d7f0c13d28217ae990074a08f  Screenshot 2026-11-14 at 21-02-43 Alerts - Observability - Elastic.png
0cc349aac6bdb44f49869d41a97852739a3c8794449f88571849c434b504d4f2  Screenshot 2026-11-14 at 21-02-33 Cases - Observability - Elastic.png
32721175dc16a3f708603493d09514cdf8227ca5d333ae38de0b624f7b0610e1  Screenshot 2026-11-14 at 21-02-14 Infrastructure inventory - Infrastructure - Observability - Elastic.png
f951b58f1d94fa260bcf04883d60f3e8b665bd396b27cc4982b1e5232c33b7d0  Screenshot 2026-11-14 at 21-02-03 Discover - Elastic.png
```

Read the root instructions, charter, status/task/build records, supplied text, screenshots as displayed, relevant frontend components, log API/analytics and native SENTINEL client/outbox/control-plane source. `rg` was unavailable; filesystem enumeration, `grep`, `sed` and bounded Python reads were used. No application test, installed experiment, migration, deployment, dependency or runtime change was executed for this review. Documentation verification covers new local links, policy consistency and the scoped added diff only.

Executed documentation checks from the repository root: `python3 -` with a bounded inline local-link/task-field/policy/whitespace/hash-declaration checker passed 15 local links, all six independent task fields and ten 64-character source identities, exit 0. `git diff --check -- task.md docs/reports/ELASTIC-SENTINEL-REFERENCE-REVIEW.md` passed, exit 0. The untracked report's whitespace was checked directly by Python. Application checks were `NOT_RUN` because this increment changes assessment records only.

The repository was already modified and changed during inspection. Initial visible HEAD was `2858aeb`; later source identity capture used HEAD `df42849f252b6081b79655ec3562239b7687a27e` plus its working tree. These selected SHA-256 identities bind inspected source excerpts; they are not a build manifest or current-tree verification claim:

```text
78e0c2a64735768ce412f04d5bed3fbc5c1a927f4db0e65562a6bbb6e35aaf3b  frontend/src/LogIntelligence.tsx
661ad7a95d521b8d1765587841c66632e00aa08c47d0e4e4d56eac0165d10fc9  frontend/src/MetricExplorer.tsx
89668105e80dd425f9f47b130f2465bd27ff15f9bbbbc8780cfe87d20bc29b0e  frontend/src/App.tsx
f2349233a4728b5429d476018dcde9f840394869ead79876ed64f8b08e35ee48  frontend/src/SentinelPanel.tsx
8c98ed14e5a5635801d28225a8c1e7ddf575979c37aa9b709218cfdb6813c923  backend/internal/platform/logs_api.go
1ef7c1d8e9ad3e78012ec52709c55844d8e89a89bc5d693a7491d25a7dc91194  backend/internal/platform/logs_analytics.go
9097b0310729762fa47552a442fba5e1c1fdd6d03d9d731298a3c4fa39794128  backend/internal/platform/sentinel_runtime.go
c36a45ecfcda0d466576cb97858b79cfb0fd6f627dc5dc77fa3a513dae5fe4fa  backend/internal/platform/sentinel_operators.go
6ddb3f88eaed4c3660e44bb826689d19cc70c3fa884e4c0b26d6ae972496a0a3  backend/internal/sentinel/outbox.go
99adffc06ca626cdbff114693afec7930107ca569a69b6c74674116e09b15295  backend/internal/sentinel/client.go
```

### Additional Discover reference and authorized implementation

The user also supplied the14 November23:32 Discover screen: a searchable typed field rail, selected columns, explicit automatic bucket interval, field-statistics tab and query-bound document pagination. The image shows2,340 documents in a15-minute interval; that is Elastic screenshot evidence, not an AETHER measurement. The implementation uses page-observed field/value statistics with explicit scope and existing exact log analytics. Normalized/structured fields stay distinct; no Elasticsearch index, invented field catalogue or AI control is adopted.

Image SHA256: `0d6678d7575e9f7523047602af5ba12291ee08250b08f7ead76f79ea8e4aa25b` (`Screenshot 2026-11-14 at 23-32-41 Discover - Elastic.png`). The user's subsequent “do them all” authorized all four scoped refinements. [The implementation plan](../plans/OPERATOR-EXPLORATION-REFINEMENTS.md) and [implementation/verification report](OPERATOR-EXPLORATION-REFINEMENTS.md) supersede the candidate-only status for that increment. Closure-cohort summaries and broad native/fleet metric support remain separately recorded work. Historical review-only evidence above keeps its original scope.
