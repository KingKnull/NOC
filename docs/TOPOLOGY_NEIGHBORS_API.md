# Reported-neighbor topology API

Development contract for ADR-036,17 November2026. First normalized-neighbor
vertical slice IMPLEMENTED; scoped deterministic/API/race and actual restricted
PostgreSQL/TLS/browser checks PASSED. Native collection,ARP/FDB,physical cable
certification,estate/capacity qualification and complete automatic topology remain
open. [Native evidence](../artifacts/verification/topology-backend-20261117/summary.json)
and [actual API/browser evidence](../artifacts/verification/topology-neighbor-schema-20261117/installed011/http-normal-artifacts/summary.json)
retain their exact declared scope. Broad verification is separately recorded;
the uncanonical-scratch full-backend attempt remains FAILED in native evidence.

All console routes below are relative to `/api/v1/workspaces/{ws}/topology`.
They require current session/workspace/site authorization. Profile reads require
the profile's original site,current connector and current observer resource to
remain visible. Source moves/disablement do not erase history for an operator
authorized in both original and current sites; historical approval does not claim
present collection usability.
Generic connector responses omit `topology_profiles` entirely.

| Route | Contract |
| --- | --- |
| GET `/profiles` | `{items:Profile[],limit:50,total,next_cursor}`; ID-order pages, optional `connector_id`/`cursor`, current endpoint and original-site scope |
| POST `/profiles` | Engineer/lead/admin; exact `Idempotency-Key`; body below;201 |
| POST `/profiles/{id}/approve` | Independent lead/admin; `{reason}` and `If-Match` profile version;200 |
| POST `/profiles/{id}/revoke` | Lead/admin; `{reason}` and `If-Match`;200 |
| GET `/graph` | `site`, `relation_state`, `freshness`, `limit`1–100(default50), opaque `cursor` |
| GET `/links/{id}` | Opaque `generation_id` query required; current scoped link/nodes |
| GET `/batches` | Optional `connector_id`; most recent20 retained receipts |
| GET `/batches/{id}` | Scoped retained original batch and exact receipt; raw wire text not exposed |

Profile proposal fields: `connector_id`, `observer_asset_id`, `name`(128),
`reason`(4000), `local_chassis`(1–8 typed identities), `protocols`(LLDP/CDP),
`freshness_seconds` and `max_observation_age_seconds`(1–86400). Profile contains
these fields plus `id`, `schema_version:1`, `site`, `profile_hash`, `state`,
`version`, `requested_by`, `created_at`, `history` and applicable approval/
revocation actor/clock fields. Definitions stay immutable; approval and revocation
retain reviewed history. Profile hash binds the canonical typed definition.
Approval/revocation accept an optional exact `Idempotency-Key`. Retry with the
original body and `If-Match` returns the same current transition without another
audit/cohort write. Replayed transitions recheck actor,scope,profile version,
observer/source and credential hash. Changed intent conflicts409; source authority
drift conflicts412; removed current authority stays unavailable. Without a key,
a lost response requires inspecting current history before retrying the transition.

Typed identity is `{kind,value}`. Chassis kinds: `mac`, `network_address`,
`local`, `chassis_component`; ports also allow `interface_name`, `interface_alias`,
`port_component`. Values are bounded256 characters without control characters.
MACs use canonical lowercase colon notation. Other identity values compare
exactly; no IP proximity, names, chassis source IDs or port-to-ifIndex guesses.

POST `/api/v1/ingest/{connector}/neighbors` requires a current connector bearer
credential and an independently approved current observer profile. Body:

```json
{
  "schema_version":1,
  "batch_id":"00000000-0000-4000-8000-000000000001",
  "profile_hash":"<64 lowercase hex characters>",
  "observed_at":"2026-11-17T00:00:00Z",
  "complete":true,
  "observations":[{
    "source_row_id":"lldp:1:1",
    "protocol":"lldp",
    "local_chassis":{"kind":"local","value":"observer-a"},
    "local_port":{"kind":"interface_name","value":"Ethernet1"},
    "remote_chassis":{"kind":"local","value":"observer-b"},
    "remote_port":{"kind":"interface_name","value":"Ethernet2"},
    "ttl_seconds":120,
    "age_seconds":0
  }]
}
```

At most100 unique source rows/256KiB;TTL/age optional0–604800. Missing fields
stay missing; absent TTL/age implies unknown freshness unless poll already stale.
Admission refuses future clocks beyond30s and observations older than the profile
budget. Empty complete observations are valid and do not fabricate absence.
Exact wire retries return the original202 receipt; changed wire bytes conflict409.
Receipt fields: `batch_id`, `received_at`, `accepted_count`, `profile_hash`,
`payload_hash`. Retained original and all item projections commit atomically.

Graph response: `generation_id`, `revision`, `as_of`, `expires_at`, `nodes`,
`links`, `next_cursor`, `total`, `limitations`. A generation descriptor is signed
and opaque; its internal cohort is published only by topology mutations. Ordinary
GET/Refresh consumes no history quota. Descriptor binds actor/workspace/current
role/sites/query/source authority and a fixed evaluation time for10minutes;
restart invalidates outstanding descriptors. Empty initial graph has empty
`generation_id`, zero revision/total and empty nodes/links.

Node: `id`, `kind`(`asset`/`unresolved`), `label`, optional `asset_id`/`site`.
The `site` query selects returned observer links after reconciling all witnesses
that the current principal is authorized to read. A permitted reciprocal witness
in another displayed site keeps its original relationship/corroboration; the
principal's actual site permissions always exclude forbidden witnesses before
reconciliation. A view filter never grants additional source or endpoint access.
The [site-filter regression evidence](../artifacts/verification/topology-backend-20261117/site-filter-summary.json)
retains the failed baseline and scoped correction; actual011 also executes the
permitted-corroboration and forbidden-witness API assertions.
Link: `id`, `local_node_id`, `remote_node_id`, `protocol`, `local_port`,
`remote_port`, `remote_chassis`, `relation_state`(`one_sided`/`reciprocal`/
`conflict`/`unresolved`), `freshness`(`fresh`/`stale`/`unknown`), `complete`,
`observed_at`, `received_at`, optional TTL/age, `evidence:{batch_id,item_ordinal}`,
optional `corroboration` with the same shape, and `resolution`(`resolved`/
`unresolved`/`ambiguous`). Stale conflicts stay conflicts. Unknown and forbidden
remote assets have equivalent observation-derived opaque stubs and no hidden
UUID/name/site/open action. Detail returns `generation_id`, `as_of`, `link`,`nodes`.

Errors use existing problem envelopes. Invalid input400; authentication401;
independent review403; unavailable404; exact wire/idempotency conflict409;
current-authority/revision drift409 `topology_changed`; generation expiry410
`topology_expired`; optimistic transition conflict412; oversized ingress413;
retained capacity422. Invalid HMAC/query400 `invalid_topology_cursor`.

Initial append-only bounds:50 profiles/connector,1000 profiles/workspace,
500 batches/connector,1000
latest cohort links,10000 mutation cohorts/workspace. Capacity blocks new writes
atomically and preserves originals/history. Reads remain available. There is no
automatic destructive retention/downgrade. Migration031 is additive development;
production upgrade still requires separately authorized backup/recovery preparation.

Normal reads use indexed exact IDs,summary-only batch pages and bounded selected
cohort links; they do not load retained raw batch histories. Graph/profile result
decoding refuses scopes beyond1000 rows/16MiB rather than silently truncating.
Delayed admitted observations remain original evidence and cannot overwrite a
newer source-row projection. Latest ordering is observation clock,receipt clock,
then ID. Current schema032 [signed recovery contract](decisions/TOPOLOGY_PROFILE_RECOVERY.md)
adds payload schema2 with the complete connector/profile governance census.
The existing authenticated `POST /api/v1/workspaces/{ws}/retention/checkpoints`
capture returns Source schema1 with payload schema2; it requires a current
whole-workspace administrator and preserves complete-capture/idempotency/audit
bounds. Profiles include full immutable definition and legal governance history.
Recovery imports only exact valid extensions under quarantine and existing owner/
signed-checkpoint fences. Schema1 cannot prove current profiles, and original-row
preservation alone cannot prove a later revocation. Missing source/observer/identity
or conflicting newer state fails closed. Operator topology APIs remain unchanged;
commissioning is CLI-only. Quarantine and matching-release archive boundaries remain.

The [native Linux producer](TOPOLOGY_NATIVE_CAPTURE.md) reuses this exact schema1
ingress and receipt without adding a route, permission or database migration.
Its passive batches are incomplete. `source_row_id` is observer-asset-scoped
and derives from the exact typed protocol/chassis/port tuple; TTL and optional
packet TLVs do not create duplicate current neighbors. Protocol lifetime zero
is retained; reported age is measured local hold delay to batch time. Frame
bytes/digests stay in the protected local original, while this API retains the
admitted normalized original. Neither ID text nor digest authenticates a device.
Credential/profile revocation fences exact retries. Source configuration, private
spool publication and server receipt remain independent authority boundaries.
