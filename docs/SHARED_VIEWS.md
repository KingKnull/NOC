# Workspace shared views

14 November 2026 source increment, UI-007. Implementation builds; tests and installed acceptance are deferred by user instruction.

The queue toolbar offers personal browser views and governed workspace views. An active writer creates a named definition from the current destination, search, filter, sort, investigation width and density. Each view has one owner and one sharing scope: entire workspace or one site. Sharing controls who can read the definition. Opening the definition always fetches records under the operator's current access.

Owners and current leads/admins can revise, retire or restore definitions. Workspace-wide definitions require whole-workspace editing access. Lead/admin ownership transfers validate and lock the new owner's active membership. Changing the sharing site requires the current owner to remain eligible for the new scope; transfer first if necessary. Every mutation stores a reason and immutable revision and emits audit/stream entries. Retired views retain their name and history. The workspace permits 100 retained views and 200 revisions per view.

Opening a view sends an authorized, CSRF-protected `apply` request with the current `If-Match` revision. The server reloads membership and the current definition, rejects retired or stale definitions, checks access to the destination and audits the revision opened. It returns lookup preferences only. Record selection, pagination cursors, trail, record bodies and cached query results never enter the definition. The console clears selection and pagination when restoring it.

Concurrent edits retain the operator's draft against its captured revision. The console requires an explicit **Load current revision and discard draft** before another mutation. History is newest-first, 20 entries per page. Both the current definition and each original revision are checked against current site visibility, including after audience changes. Retained-workspace reads require admin/lead/auditor access; operations stay paused.

See [OpenAPI](../api/openapi.json) for `/shared-views`, per-view reads/updates, `apply`, `retire`, `restore`, `transfer-owner` and `history`. Exact version-1 definitions require all seven fields, with bounded UTF-8 strings, supported destination/filter/sort combinations, 300–760px panel width in 20px steps and compact/comfortable density. Mutation bodies accept exact string keys with duplicate/unknown fields rejected and a 64 KiB limit.

## Rollout and deferred verification

Migration [022](../backend/db/migrations/022_shared_views.sql) adds workspace-RLS current/history tables, ownership constraints, retained history write fences and a locked membership function. Reapply [runtime grants](../backend/db/runtime_grants.sql) after migrating, then deploy matching API/workers and frontend. This work session has not migrated or restarted the localhost installation.

The shared-view increment introduced schema 22. Use the current `dbschema.Current` value for the full checkout (subsequent additive features can advance it). Migration 022 bridges SQL quarantine/evidence-import maximum and count gates; current Go backup/census/review/proof consumers use that same constant. Complete raw backup and schema fingerprints enumerate public tables and therefore include both shared-view tables. Historical checkpoints 18–22 remain readable under the additive checkpoint contract. Old full backups and signed authority sources are not promoted to the current schema.

Verification remains open for SQL constraints/RLS/grants, disabled/revoked users, site audience changes, transfer eligibility, concurrent edits, stale/retired apply, revision paging and accessible console interactions. Current-schema qualification/smoke fixtures still pin 21 in places and must be aligned before running current-schema qualification. Existing schema-21 evidence is historical. PITR, independent recovery release and installed production qualification remain open.
