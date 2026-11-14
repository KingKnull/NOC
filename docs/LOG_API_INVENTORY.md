# Log intelligence API inventory

14 November 2026. Proposed inventory v1. Parent: [acceptance contract](LOG_INTELLIGENCE_ACCEPTANCE.md). `W` below means `/api/v1/workspaces/{ws}/logs`. Explicit literal routes take precedence over generic section/action routes. Inventory entries describe requirements; source registration does not establish complete execution, authorization or production qualification.

## Common API requirements

All operator routes use current active session/workspace/site authority and the required role/capability; platform administration does not implicitly authorize every workspace. Each mutation uses current CSRF validation, a bounded stable `Idempotency-Key`, exact version `If-Match` where it changes an existing resource, strict typed bounded input and transactional audit. Cached retries recheck authority before disclosure. Resource and job lookup return an indistinguishable absent/out-of-scope outcome. Derived counts, statuses and downloads cannot disclose inaccessible sites.

Collectors use source-specific credentials and server-derived scope. Collector receipt lookup is distinct from operator receipt reads. Source tokens cannot read arbitrary events or use administrative APIs. Long-running jobs retain their original request/approval evidence but recheck current authority and policy at execution, publication and download. Partial/expired/revoked outcomes remain explicit.

## Ingestion, sources and receipt reconciliation

| Operation | Route | Reviewed foundation / required completion |
| --- | --- | --- |
| Single/batch ingestion | `POST /api/v1/logs/ingest`, `POST /api/v1/logs/ingest/batch` | Registered; returns per-item deterministic receipts. Require exact acceptance/unconfirmed/error states and advertised retry window |
| Collector receipt lookup | `GET /api/v1/logs/receipts/{id}` | Required source-credential route; cannot require an operator session or disclose another source |
| Collector batch receipts | `POST /api/v1/logs/receipts/lookup` | Required bounded list of producer IDs or receipt IDs, with per-item outcomes and current collector authority |
| Operator receipt list/detail/history | `GET W/receipts`, `GET W/receipts/{id}`, `GET W/receipts/{id}/history` | Generic metadata registration exists; require indexed/visible distinction, integrity/recovery reason and authorized history |
| Reconciliation job request | `POST W/receipts/{id}/reconcile` | Required explicit audited bounded action; never manufactures missing durable content |
| Source list/detail/history | `GET W/sources`, `GET W/sources/{id}`, `GET W/sources/{id}/history` | Generic metadata foundation; tokens and protected settings never returned |
| Source configuration/status | `POST W/sources`, `PUT W/sources/{id}`, `POST W/sources/{id}/{action}` | Registered source configuration foundation; version immutable mapping/identity, enabled authority, parser/redaction policy and activation history |
| Credential/certificate lifecycle | `POST W/sources/{id}/credentials/rotate`, `POST W/sources/{id}/credentials/{credential}/revoke` | Required source-specific rotation/revocation decisions; certificate/trust references and effective time, no secret replay |
| Listener commissioning | `GET/POST W/listeners`, `GET/PUT W/listeners/{id}` | Required exact binding/mTLS/framing/limit status; configured profile is distinct from installed listener health |
| Parser configuration/history/reprocess | `GET/POST W/parsers`, `GET W/parsers/{id}/history`, `POST W/parsers/{id}/reprocess` | Required immutable parser versions, rollback activation and provenance-preserving nonpaging reprocessing job |
| Log health/coverage | `GET W/health`, `GET W/coverage` | Health registration exists; required separate ingestion/indexing/source/field/freshness coverage, explicit unknown/insufficient states |

## Search, detections, rules and investigation links

| Operation | Route | Reviewed foundation / required completion |
| --- | --- | --- |
| Search/event detail | `GET W/search`, `GET W/events/{id}` | Registered; require stable census or explicit bounded-live consistency, separate totals/index/backend/page completeness |
| Original retrieval | `GET W/events/{id}/original` | Registered; dedicated original/evidence authority, exact encoding/bytes/hash, reason and access audit before disclosure |
| Analytics | `GET W/analytics/{section}` | Registered; same current site/redaction/census policy as events; top-N/partial status explicit |
| Autocomplete/field discovery | `GET W/autocomplete`, `GET W/fields` | Required authorization-equivalent derivative routes; no protected/hidden values |
| Saved searches/history | `GET/POST W/saved-searches`, `GET/PUT/DELETE W/saved-searches/{id}`, `GET W/saved-searches/{id}/history`, `GET W/search-history` | Generic metadata registration exists; ownership/sharing and executing authority remain separate; history never grants source access |
| Rule catalogue/prerequisites | `GET W/catalogue`, `GET W/rules/{id}/coverage` | Catalogue registered; every rule requires actual fresh telemetry/field support, not only source declarations |
| Rule definitions/history | `GET/POST W/rules`, `GET W/rules/{id}`, `GET W/rules/{id}/history` | Registered foundation; edits append immutable numbered definitions, never overwrite history |
| Rule preview/approval/activation | `POST W/rules/{id}/{action}` | Generic action foundation; require exact-version preview/approval where current policy requires it, activation/disable/rollback decision history |
| Detection list/detail/history | `GET W/detections`, `GET W/detections/{id}`, `GET W/detections/{id}/history` | Registered metadata foundation; expose exact rule/parser/input/window/checkpoint references, coverage and suppression decisions |
| Historical evaluation | `POST W/rules/{id}/evaluate` | Required durable bounded job, `mode=backfill|preview`; no notification/incident effects unless separately authorized exact promotion |
| Detection disposition/suppression | `POST W/detections/{id}/disposition`, `GET W/detections/{id}/suppressions` | Required retained exact decision/reason/actor/version/expiry; preserve input evidence and budget deferrals |
| Investigation view | `GET W/investigations/{id}` | Registered; current event/rule/source/incident scope on every join, unknown asset mappings explicit |
| Investigation incident link | `POST W/investigations/{id}/link` | Registered; require stable idempotent immutable relationship and current authority on both sides |
| Link list/retirement | `GET W/investigations/{id}/links`, `POST W/investigations/{id}/links/{link}/retire` | Required relationship history and explicit retirement, no silent evidence deletion or closed-incident reopening |

## Export, protected evidence, retention and asynchronous jobs

| Operation | Route | Reviewed foundation / required completion |
| --- | --- | --- |
| Bounded page export | `GET W/export` | Registered through search handler; clearly disclose page/cursor and completeness, apply derived CSV safety and redaction |
| Complete export creation/list/detail | `POST/GET W/exports`, `GET W/exports/{id}` | Required frozen census and durable job; complete claim blocked by unresolved indexing/partial results |
| Export artifact/cancellation | `GET W/exports/{id}/download`, `POST W/exports/{id}/cancel` | Required current-authority audited bounded download; cancellation/revocation invalidates access and retains outcome |
| Evidence acquisition/list/detail | `POST/GET W/evidence`, `GET W/evidence/{id}` | Acquisition/download routes are registered; require full durable acquisition/census/manifest state and exact original selection |
| Evidence download | `GET W/evidence/{id}/download` | Registered; unsigned local preservation and trusted sealed evidence labeled distinctly; every part/inventory hash retained |
| Evidence verification job | `POST W/evidence/{id}/verify`, `GET W/evidence/{id}/verifications` | Required independent trusted-key/manifest/census/order/part verification. Offline verifier remains independently runnable without API access |
| Evidence custody/history | `GET W/evidence/{id}/custody`, `POST W/evidence/{id}/transfers`, `POST W/evidence/{id}/transfers/{transfer}/receive` | Required evidence-specific ledger, separate search permission and recipient acknowledgment |
| Retention policy/history | `GET/POST W/retention`, `GET/PUT W/retention/{id}`, `GET W/retention/{id}/history` | Generic metadata foundation; immutable reviewed policy and capability validation, not an assertion of backend TTL enforcement |
| Retention execution/status | `POST W/retention/{id}/plan`, `POST W/retention/{id}/approve`, `POST W/retention/{id}/execute` | Required exact-scope census/hold barrier/current independent approval where policy requires it; durable async tier job and verified deletion ledger |
| Holds/release decisions | `GET/POST W/holds`, `GET W/holds/{id}`, `POST W/holds/{id}/release-propose`, `POST W/holds/{id}/release-approve` | Required log-tier-specific hold enforcement; existing inventory retention controls do not establish log hold support |
| Async job list/detail/history | `GET W/jobs`, `GET W/jobs/{id}`, `GET W/jobs/{id}/history` | Required durable status for reconcile, reprocess, evaluate, export, acquisition, verify, archive, retention and restore reconciliation |
| Job cancellation/retry | `POST W/jobs/{id}/cancel`, `POST W/jobs/{id}/retry` | Required current-authority action; retry never silently extends expired approvals or changes original frozen input |

Jobs return `202` only after the request/job intent is durably committed; this acknowledges the job, not the data result. Status includes job kind, owner/scope, exact input/configuration/census hash, state, phase, attempted/completed/expected counts, checkpoint, lease/fencing generation, UTC request/start/update/finish times, missing/partial reason, retryability, artifact references and expiry. Raw secrets, hidden-site progress and backend error bodies are excluded. Progress may be unknown; do not manufacture percentages.

Common durable states are `queued|running|waiting_input|waiting_backend|waiting_approval|completed|partial|failed|cancelled|expired|revoked`, with job-specific substates such as unsigned preservation or sealing. Terminal completion requires the job-specific verification contract. Original result identity remains stable across worker takeover and idempotent request retry. A stale worker cannot publish artifacts, update completion or create notification intents after losing its generation.

## OpenAPI synchronization and acceptance

Maintain runtime-supported operations in `scripts/generate-openapi.py` and generated `api/openapi.json` together; test routes, request bounds, per-item response/error semantics and current authority against the live API. Required future routes in this inventory must not be inserted as fully implemented operations before handlers/jobs exist. Include supported roles/capabilities, security scheme, schemas, `202/207`, `400/401/403/404/409/412/429/503`, `Retry-After`, version/idempotency behavior, job/location links, page versus export completeness and redaction tiers. See [release gates](LOG_RELEASE_GATES.md) for executable checks and missing-harness treatment.
