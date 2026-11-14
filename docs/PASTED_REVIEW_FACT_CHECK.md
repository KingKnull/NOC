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
