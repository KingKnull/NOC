# Source check of the pasted architectural review

14 November 2026. Read-only source inspection; no tests were executed for this review. This does not certify runtime behavior or production readiness.

The assessment identifies real unfinished enterprise capabilities but repeatedly treats an absent filename or library as proof that a workflow is absent. Several categorical claims contradict the source. The project remains an unfinished engineering foundation, not a qualified enterprise release.

| Claim | Assessment | Current source evidence |
| --- | --- | --- |
| A majority of the enterprise catalogue is incomplete | Supported | The audited catalogue contains substantial missing/partial scope. The task file records planned work rather than proving its origin or whether it was generated. |
| About 40% of implementation is collector edge cases | Unsubstantiated percentage | Collector repair/replay/recovery is substantial. No counting method was provided. Incident, service, problem, on-call, response and paging implementations also span many files. |
| No topology, geographic map or native active discovery | Supported | The gap audit explicitly records absent discovery/topology engines. Reviewed source inventory is a different capability. |
| Zero telemetry charts or sparklines | Incorrect | `frontend/src/CollectorPanel.tsx` renders scoped queried readings through `Trend`; `NumericBacktestPanel.tsx` draws simulated values and thresholds. Full metric dashboards/exploration remain incomplete. |
| No SSE/live updates | Incorrect | `frontend/src/App.tsx` creates an `EventSource`, handles ready/change/resync/error and now retires streams on browser offline events. Backend stream routes are implemented. A separate `sse.ts` is not required. |
| No login, session or permission UI | Incorrect as a blanket claim | `App.tsx` contains login and sign-out; `api.ts` carries sessions/CSRF; navigation and action controls use workspace roles. Production OIDC exchanges, profile depth, MFA and token management have separate open gaps. OIDC callbacks can be handled by the backend. |
| No runbook authoring/viewing | Incorrect | The console has runbook creation and viewing. Privileged SSH execution and remediation orchestration remain missing. |
| No maintenance UI | Incorrect | Response navigation contains Maintenance; console creation/approval and backend suppression exist. Native change management and a comprehensive scheduling calendar remain open. |
| No command palette | Incorrect | `App.tsx` implements Ctrl/Cmd+K navigation and a palette, with additional keyboard queue controls. It is not a full cross-domain indexed search engine. |
| No notification-route configuration UI | Incorrect as a blanket claim | Administration contains Paging routes; route and on-call configuration are implemented. Provider-native Slack/Teams/PagerDuty/SMTP/SMS/voice adapters remain absent or uncommissioned. |
| No audit viewer | Incorrect | Audit trail navigation, authorized retrieval and console presentation exist. A separately named AuditLog component is not required. |
| Monolithic eager application bundle | Supported | `App.tsx` centrally composes many panels with eager imports. Route-level lazy loading and more modular organization are useful improvements; flat directories alone do not prove poor runtime architecture. |
| Telegraf is the only ingestion contract | Overstated | Approved Telegraf collection is prominent, but source-neutral authenticated event ingestion also exists. Native traps/syslog/flow/OTLP receivers and routing-state packs remain missing. |
| No deduplication engine | Incorrect | `backend/internal/platform/events.go` matches immutable source-event identities and payload hashes, preserves duplicates and rejects conflicting content. Topological root-cause correlation and broader flapping models remain separate gaps. |
| Paging is fake | Misleading | The application implements real HTTPS gateway transport, delivery state, authenticated callbacks and human acknowledgement. Gateway acceptance is distinct from recipient delivery. Provider-native adapters and commissioned recipient evidence remain open. |
| Raw high-cardinality metrics are stored in PostgreSQL without VictoriaMetrics | Incorrect | `backend/internal/platform/telemetry_store.go` writes to VictoriaMetrics `/api/v1/import` and queries `/api/v1/query_range`. PostgreSQL holds operational/admission metadata. The intended scale is unproven; no collapse conclusion follows from this file tree. |
| Transient artifacts are tracked | Supported | Git tracks `frontend/test-results/.last-run.json` and an `.opencode/omnirush/inbox/chat-attachments` screenshot. These merit source-hygiene cleanup; their presence alone is not a security incident. |
| Root GPG key is a security red flag | Unsupported as a credential-leak claim | `influxdata-archive.key` begins with `PGP PUBLIC KEY BLOCK`; it is public vendor package trust, not a private signing key. Its placement/provisioning can be improved. |
| Bundled fonts are necessarily harmful bloat | Unsupported conclusion | The font directory is approximately 1.1 MiB and includes licenses. Local fonts avoid external requests in an on-premises installation and support Arabic. Unused subsets can be trimmed based on actual requirements. |
| No unified verification exists | Overstated | CI exists in `.github/workflows/verify.yml`, alongside language-native suites and disposable qualification runners. Script maintenance remains a valid concern. Their number does not establish that implementation is absent. |

Use [PROJECT_GAP_AUDIT.md](PROJECT_GAP_AUDIT.md) and [MISSING_FEATURE_TASKS.md](../MISSING_FEATURE_TASKS.md) for work planning. Prioritize absent operator capabilities and measured capacity; do not rebuild existing workflows based on filename guesses or remove local assets without checking deployment requirements.

## Pasted “172 missing features” checklist — 17 November 2026

The summary matches the editable catalogue's recorded `missing` states, but the
pasted checklist does not match those rows. This is a metadata comparison and
sampled source inspection, not a fresh whole-repository implementation audit.
The catalogue's `last_updated` is 15 November 2026; later task/evidence records
can supersede a row's implementation description without closing its full gate.

| Priority | Catalogue rows marked missing | Actual pasted checklist entries |
| --- | ---: | ---: |
| P0 | 11 | 11 |
| P1 | 103 | 148 |
| P2 | 51 | 48 |
| P3 | 7 | 7 |
| Total | 172 | 214 |

All 214 pasted IDs are distinct. Of those, 140 are catalogued as missing,
36 as partial, 33 as implemented foundations and five are absent from the
catalogue: `PROB-001`–`PROB-004` and `DET-018`. The checklist omits 32 actual
missing catalogue IDs and assigns 68 known IDs a different priority. Several
names also replace the meaning of existing stable IDs; examples follow.

| ID | Pasted description | Actual catalogue feature | Catalogue state / priority |
| --- | --- | --- | --- |
| OPS-001 | Runbook and playbook library | Incident lifecycle and timeline | implemented / P0 |
| PAG-001 | Multi-channel paging gateway | On-call schedules and eligible duty selection | implemented / P0 |
| DET-008 | Correlation rule engine | Counter-rate calculations | missing / P1 |
| NET-004 | Layer-3 topology and routing discovery | LLDP and CDP neighbor discovery | missing / P1 |
| SEC-001 | Role-based access control matrix | Workspace membership, RBAC and site scoping | implemented / P0 |
| UI-001 | Dense command-center layout | Priority command center | implemented / P0 |

Existing source supports the finding that these are not uniformly absent
workflows: [command center](../frontend/src/CommandCenter.tsx),
[SQL summary counts](../backend/internal/platform/summary.go),
[identity and current membership](../backend/internal/platform/auth.go) and
[on-call operations](../backend/internal/platform/oncall.go) contain real
implementations. This review does not newly verify their runtime or security
behavior. The catalogue totals are 309 rows: 59 implemented, 78 partial and
172 missing; these states do not establish production qualification.

[ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance)
excludes `AUT-011` and `AUT-012` from implementation while retaining historical
IDs. Removing just those two from the catalogue's missing count gives 170
(P3 becomes five), subject to remaining scope/applicability review. AI/model-based
`AUT-013` is also forbidden; conventional deterministic statistics remain allowed
within approved scope. `DEP-008` is conditional on an actual justified Redis
role and does not authorize introducing Redis HA merely to close a checklist.

The [current recovery report](reports/ROADMAP-PHYSICAL-PROOFS.md) already records
bounded installed physical quarantine/current-authority implementation and
qualification while full physical recovery/`DEP-012` remains unfinished. Thus
the legacy `DEP-012` missing label does not mean no PITR implementation exists.

Evidence: [dated comparison artifact](../artifacts/verification/pasted-missing-review-20261117.json)
retains the transcribed IDs by priority, catalogue SHA-256, actual counts,
unknown/omitted IDs and every priority discrepancy. Python JSON counting passed.
`python3 scripts/generate-feature-register.py --check` was executed and FAILED
(exit 1): missing historical `artifacts/verification/telemetry-capacity-021.json`.
The independent count is valid for the inspected catalogue bytes; generated
evidence consistency is not certified. No application tests were run for this
review, and no product code, catalogue statuses or release gates were changed.

Engineering planning must use the exact catalogue ID/name/priority/milestone,
current task/evidence records and policy exclusions. The pasted checklist cannot
serve as the complete missing-feature implementation tracker or planning export.
