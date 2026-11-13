# Owned services, relationships and business priority

Implementation 0.1.0 · schema 014 · B-11/B-24, F-013/F-015. Services now have independently approved catalogue revisions and reviewed component relationships. Incident priority can be assessed against a service's approved impact/urgency matrix. See [build status](BUILD_STATUS.md), [policy control](POLICY_CONTROL.md) and [major incident coordination](MAJOR_INCIDENTS.md).

## Service catalogue

Creating a service records its name, descriptive owner, site, criticality and description. Its health starts unknown. An empty site denotes a shared service within this installation's workspace; site-scoped members may read it, while shared creation and catalogue governance require whole-workspace authority. A site-specific service follows its site's permissions. A shared service can have reviewed components across multiple sites; a scoped reader sees only authorized relationships.

Engineering proposes a complete catalogue containing a current technical owner, business owner, support hours, IANA support timezone (host-dependent `Local` is rejected), business criticality, description, high/medium/low impact and urgency definitions, a complete nine-cell priority matrix, qualification review deadline and change reason. Technical ownership can be assigned to an eligible local responder. The business owner must be a current site-authorized lead or administrator, and that selected owner must approve the proposal independently of its proposer. A different unrelated lead cannot approve the business matrix.

Support hours are approved descriptive coverage, including any stated exceptions. They do not schedule responders or evaluate a recurring calendar; [on-call routes and duty intervals](RESPONSE_COORDINATION.md) remain separate. Business criticality accepts critical/high/medium/low. Qualification deadlines must be future and within 366 days. The matrix accepts exactly one P1–P4 priority for each high/medium/low impact × high/medium/low urgency pair. Greater impact or urgency cannot produce a less urgent priority. Duplicate fields/cells, incomplete definitions, extra fields and trailing JSON are rejected.

The console uses owner selectors, separate impact/urgency descriptions and a structured nine-cell matrix. Owners review the complete proposed definition before approval. The application stores immutable definition hashes and retained proposal/approval evidence. A new proposal preserves the active catalogue until approval; superseded proposals remain in history. Revision numbers advance per proposal, up to 5,000 retained proposals per service.

Qualification expiry prevents new priority assessments. Catalogue retirement also prevents new assessments under that revision while retaining ownership and prior incident evidence. A new independently approved catalogue can replace it. No existing incident is automatically reprioritized. Each proposal, approval and retirement appends a versioned history event; runtime credentials cannot alter or delete this history. SQL snapshot guards require matching retained governance evidence when changing the active catalogue or proposing a candidate.

## Reviewed component relationships

An asset's existing free-text `service` label is descriptive. Schema 014 does not convert names into approved dependencies. Engineering explicitly selects both records and records evidence/reason. A different lead or administrator approves the relationship. The asset and service must share a site, or the service must be shared within the same workspace. A site-scoped engineer can link an authorized component to a readable shared service without acquiring shared catalogue write authority.

One proposed/approved relationship per asset/service pair is enforced atomically. Each asset can have at most 32 live relationships. A lead/administrator can retire a relationship with a reason; its immutable pair, original site and proposal provenance remain retained. A new review can then propose the same pair again. Current record authority is checked before cached retries. Cross-workspace references are rejected by composite foreign keys.

The component and asset investigation views page through proposed, approved and retired relationships. They show current component state, evidence freshness, original proposal evidence and scope conflicts. Component evidence older than five minutes becomes unknown using the console's existing freshness rule. An approved link identifies potential service impact; it does not prove a service outage, redundancy state, topology or availability denominator. A site-scoped page is never presented as an estate-wide total.

## Incident impact and urgency

Operators may continue opening incidents with an explicit manually selected P1–P4 priority. The console no longer chooses business priority from technical alert severity. An operator can record an impact/urgency assessment using a currently approved and qualified service catalogue, with evidence for both factors. The server derives priority from that catalogue's matrix and records its service ID/name, revision, immutable hash, selected levels, assessor and time in the incident and its timeline/audit.

For an alert-linked incident, the alert's component must have an approved current relationship to the selected service. A source label or unapproved proposal is insufficient. The service must share the incident site or be a readable shared service. Manually opened incidents can record a manually verified service assessment without an alert association. The selected owners must still be current eligible members. Changed catalogue revisions/hashes, expired/retired qualification, revoked owners and resolved/closed incidents block new assessments atomically.

The assessment changes the incident's business priority and assessed service context. Source alert severity and observed component/service health are preserved. Catalogue changes and retirement leave prior assessments intact. A fresh assessment creates new evidence; it does not rewrite the previous assessment's timeline entry. Stable idempotency keys preserve the original result after a lost response, with current record scopes checked before replay. An assessed P1 does not automatically declare a major incident or page a new route; those workflows remain explicitly controlled.

## Implemented API

Use authenticated same-origin requests. POST requires CSRF; actions also require the current target's resource `If-Match` version. Keep a stable `Idempotency-Key` for unchanged retries. The [generated contract](../api/openapi.json) contains the request fields and schemas.

| Endpoint | Behavior |
| --- | --- |
| `GET /api/v1/workspaces/{ws}/catalog-members?site=...` | Current eligible ownership directory; engineer access, 1,000-member budget |
| `POST /api/v1/workspaces/{ws}/services/{id}/catalog-propose` | Complete `ServiceCatalogueProposal` text fields; independently reviewed candidate |
| `POST /api/v1/workspaces/{ws}/services/{id}/catalog-approve` | Empty object; selected independent business owner only |
| `POST /api/v1/workspaces/{ws}/services/{id}/catalog-retire` | Required `reason`; stop new matrix assessments |
| `GET /api/v1/workspaces/{ws}/services/{id}/catalog-history` | Newest 50 retained events; `before_version` / `next_before_version` pagination |
| `POST /api/v1/workspaces/{ws}/asset_service_links` | `asset_id`, `service_id`, `reason` text fields |
| `POST /api/v1/workspaces/{ws}/asset_service_links/{id}/approve` | Empty object; distinct lead/admin |
| `POST /api/v1/workspaces/{ws}/asset_service_links/{id}/retire` | Required reason; retain relationship provenance |
| `GET /api/v1/workspaces/{ws}/assets/{id}/services` | Scoped relationship page; `limit` 1–100, UUID `cursor` |
| `GET /api/v1/workspaces/{ws}/services/{id}/components` | Same paging plus potential-impact component evidence |
| `GET /api/v1/workspaces/{ws}/asset_service_links` | Standard scoped metadata page; optional exact `asset_id` / `service_id` filters |
| `POST /api/v1/workspaces/{ws}/incidents/{id}/assess-priority` | `service_id`, `catalog_revision`, `catalog_definition_hash`, `impact`, `urgency`, `evidence` strings |

`catalog_qualification_current` expresses the catalogue's approved state, retained hash and review deadline. It does not certify current operator authority or owner eligibility; mutation checks revalidate those. Related-record reads check the parent plus both linked records, and retain original site scope. The history uses a per-service version index; relationship queries use indexed asset/service UUID columns and the live-pair index.

## Verification and remaining work

Seven Go/domain/HTTP/race cases cover selected independent ownership, invalid dimensions/matrices/timezones/deadlines, qualification expiry, concurrent idempotent relationship creation, retirement/reproposal, shared read/write boundaries, current-scope retries, reviewed alert dependencies, matrix provenance, technical-state preservation, stale components, owner revocation, resolved/closed incidents, retained assessments and paginated catalogue history. PostgreSQL checks cover forced policy installation, matching retained activation evidence, snapshot protection, owner memberships, immutable/unique live pairs, append-only runtime grants and cross-workspace service assessments.

Commission schema 014 and matching binaries through controlled maintenance. It labels existing service records as shared-readable catalogue records where their site is empty and advances their resource version; it creates no catalogue approval or relationship. Review whole-workspace visibility for existing shared records before installation. Qualify real pgx/RLS concurrency, local owner commissioning, browser/accessibility, service/component scope and restoration exercises before pilot use.

Qualified service-level signals, redundancy/topology inference, service-to-service dependencies, service-priority routing policies, recurring support calendars, agreed response/restoration targets, automatic rollout, historical availability and retention/removal remain separate work. This implementation does not establish enterprise capacity or service SLAs.
