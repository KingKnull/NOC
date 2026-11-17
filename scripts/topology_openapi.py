"""Implemented governed normalized-neighbor API, not native acquisition."""


def add_topology_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    text = lambda n: {"type": "string", "minLength": 1, "maxLength": n}
    integer = lambda a, b: {"type": "integer", "minimum": a, "maximum": b}
    array = lambda item, n: {"type": "array", "maxItems": n, "items": item}
    obj = lambda p, required=None: {"type": "object", "additionalProperties": False, "properties": p, "required": list(p) if required is None else required}
    nullable = lambda schema: {"anyOf": [schema, {"type": "null"}]}
    chassis = ["mac", "network_address", "local", "chassis_component"]
    schemas["TopologyChassisIdentity"] = obj({"kind": {"enum": chassis}, "value": text(256)})
    schemas["TopologyPortIdentity"] = obj({"kind": {"enum": chassis + ["interface_name", "interface_alias", "port_component"]}, "value": text(256)})
    schemas["TopologyChassisIdentity"]["description"] = "Exact typed chassis alias. MAC is canonical lowercase colon-separated six octets; network_address is a valid IP. Other values compare exactly without guessing source IDs, names, IP proximity or port indexes. No control/whitespace-only values."
    observation = {"source_row_id": text(128), "protocol": {"enum": ["lldp", "cdp"]}, "local_chassis": ref("TopologyChassisIdentity"), "local_port": ref("TopologyPortIdentity"), "remote_chassis": ref("TopologyChassisIdentity"), "remote_port": ref("TopologyPortIdentity"), "ttl_seconds": integer(0, 604800), "age_seconds": integer(0, 604800)}
    schemas["TopologyObservation"] = obj(observation, [k for k in observation if k not in ["ttl_seconds", "age_seconds"]])
    schemas["TopologyBatch"] = {**obj({"schema_version": {"const": 1}, "batch_id": uuid, "profile_hash": digest, "observed_at": clock, "complete": {"type": "boolean"}, "observations": array(ref("TopologyObservation"), 100)}), "description": "At most256KiB strict UTF-8 exact-key JSON, no duplicate fields/rows/null optional age or TTL. Current approved protocol/local identity/profile hash and maximum observation age are required. Future source clock allowance30s. Empty complete observations never assert device/link absence."
    }
    proposal = {"connector_id": uuid, "observer_asset_id": uuid, "name": text(128), "reason": text(4000), "local_chassis": {**array(ref("TopologyChassisIdentity"), 8), "minItems": 1, "uniqueItems": True}, "protocols": {**array({"enum": ["lldp", "cdp"]}, 2), "minItems": 1, "uniqueItems": True}, "freshness_seconds": integer(1, 86400), "max_observation_age_seconds": integer(1, 86400)}
    schemas["TopologyProfileProposal"] = obj(proposal)
    history = obj({"action": {"enum": ["proposed", "approved", "revoked"]}, "actor_id": uuid, "at": clock, "reason": text(4000)})
    profile = {**proposal, "id": uuid, "schema_version": {"const": 1}, "site": text(128), "profile_hash": digest, "state": {"enum": ["proposed", "approved", "revoked"]}, "version": integer(1, 3), "requested_by": uuid, "created_at": clock, "history": {**array(history, 3), "minItems": 1}, "approved_by": uuid, "approved_at": clock, "revoked_by": uuid, "revoked_at": clock}
    schemas["TopologyProfile"] = {**obj(profile, [k for k in profile if k not in ["approved_by", "approved_at", "revoked_by", "revoked_at"]]), "description": "Immutable observer definition with independent lead/admin approval and retained review history. Historical approval state does not assert current collection usability. Current source/asset/site/credential/requester/reviewer authority fences graph and new ingestion. Generic connector responses omit topology_profiles.50 profiles/connector and1000/workspace; no automatic history deletion."
    }
    schemas["TopologyProfilePage"] = obj({"items": array(ref("TopologyProfile"), 50), "limit": {"const": 50}, "total": integer(0, 1000), "next_cursor": nullable(uuid)})
    schemas["TopologyReceipt"] = obj({"batch_id": uuid, "received_at": clock, "accepted_count": integer(0, 100), "profile_hash": digest, "payload_hash": digest})
    evidence = obj({"batch_id": uuid, "item_ordinal": integer(0, 99)})
    schemas["TopologyItemEvidence"] = evidence
    node = {"id": text(128), "kind": {"enum": ["asset", "unresolved"]}, "label": text(256), "asset_id": uuid, "site": text(128)}
    schemas["TopologyNode"] = obj(node, ["id", "kind", "label"])
    schemas["TopologyNode"]["description"] = "Unknown and forbidden remote assets return equivalent observation-derived opaque nodes, with no hidden UUID/name/site/open action."
    relation = {"enum": ["one_sided", "reciprocal", "conflict", "unresolved"]}
    freshness = {"enum": ["fresh", "stale", "unknown"]}
    link = {"id": uuid, "local_node_id": text(128), "remote_node_id": text(128), "protocol": {"enum": ["lldp", "cdp"]}, "local_port": ref("TopologyPortIdentity"), "remote_port": ref("TopologyPortIdentity"), "remote_chassis": ref("TopologyChassisIdentity"), "relation_state": relation, "freshness": freshness, "complete": {"type": "boolean"}, "observed_at": clock, "received_at": clock, "ttl_seconds": integer(0, 604800), "age_seconds": integer(0, 604800), "evidence": ref("TopologyItemEvidence"), "corroboration": ref("TopologyItemEvidence"), "resolution": {"enum": ["resolved", "unresolved", "ambiguous"]}}
    schemas["TopologyLink"] = {**obj(link, [k for k in link if k not in ["ttl_seconds", "age_seconds", "corroboration"]]), "description": "Reported neighbor relationship, protocol age/poll freshness and completeness are independent. Missing TTL/age stays unknown; expired polling may be stale. Stale conflicting reports stay conflicting; no cable/device health assertion. Projection identities/ordinal reference exactly retained originals."
    }
    token = {"type": "string", "maxLength": 4096, "description": "Opaque HMAC descriptor; actor/workspace/current role/sites/query/source authority/topology mutation revision/fixed as_of and10minute expiry. Restart invalidates descriptors."}
    graph = {"generation_id": token, "revision": integer(0, 9223372036854775807), "as_of": clock, "expires_at": clock, "nodes": array(ref("TopologyNode"), 200), "links": array(ref("TopologyLink"), 100), "next_cursor": nullable(token), "total": integer(0, 1000), "limitations": text(2000)}
    schemas["TopologyGraphPage"] = obj(graph)
    schemas["TopologyLinkDetail"] = obj({"generation_id": token, "as_of": clock, "nodes": array(ref("TopologyNode"), 2), "link": ref("TopologyLink")})
    retained = {"id": uuid, "connector_id": uuid, "observer_asset_id": uuid, "site": text(128), "profile_id": uuid, "profile_version": integer(1, 3), "profile_hash": digest, "payload_hash": digest, "observed_at": clock, "received_at": clock, "complete": {"type": "boolean"}, "item_count": integer(0, 100), "receipt": ref("TopologyReceipt")}
    schemas["TopologyBatchSummary"] = obj(retained)
    schemas["TopologyBatchDetail"] = obj({**retained, "original": ref("TopologyBatch")})
    schemas["TopologyBatchList"] = obj({"items": array(ref("TopologyBatchSummary"), 20), "limit": {"const": 20}})
    param = lambda n, where, schema, required=True: {"name": n, "in": where, "schema": schema, "required": required}
    workspace = [param("ws", "path", uuid)]
    def operation(name, description, result, parameters=None, request=None, code="200", bearer=False):
        op = {"operationId": name, "description": description, "security": [{"connectorBearer" if bearer else "session": []}], "parameters": parameters or [], "responses": {code: {"description": "Scoped successful operation", "content": {"application/json": {"schema": ref(result)}}}}}
        for status, meaning in {"400": "Invalid exact input/query/cursor", "401": "Authentication required", "403": "Current role/site/origin or independent-review refusal", "404": "Resource unavailable under current scope", "409": "Exact request bytes/key conflict or changed topology authority/revision", "410": "Fixed-time generation expired", "412": "Current profile/version/source authority changed", "413": "Bounded request exceeded", "422": "Retained write capacity reached; originals/history preserved", "500": "Dependency or transaction failed"}.items():
            op["responses"][status] = {"description": meaning, "content": {"application/json": {"schema": ref("Problem")}}}
        if request is not None:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": request}}}
        return op
    base = "/api/v1/workspaces/{ws}/topology"
    control = [param("X-CSRF-Token", "header", text(128)), param("Idempotency-Key", "header", text(128), False)]
    paths[base + "/profiles"] = {
        "get": operation("topologyProfileList", "Current resource scopes and original profile site independently authorize retained history, including disabled/moved sources for operators permitted in both sites.50-row ID-order pages; unknown/repeated queries rejected.", "TopologyProfilePage", workspace + [param("cursor", "query", uuid, False), param("connector_id", "query", uuid, False)]),
        "post": operation("topologyProfilePropose", "Engineer/lead/admin proposal. Required exact Idempotency-Key. Observer asset must match connector/site; definition stays immutable.32KiB strict request, current authority, audit and cohort publication are atomic.", "TopologyProfile", workspace + [control[0], param("Idempotency-Key", "header", text(128))], ref("TopologyProfileProposal"), "201")}
    for action in ["approve", "revoke"]:
        paths[base + "/profiles/{id}/" + action] = {"post": operation("topologyProfile" + action.title(), "Current lead/admin and exact If-Match version required; approval must be independent. Optional exact Idempotency-Key returns the original current transition without duplicate audit/cohort writes; key content includes original If-Match. Replay rechecks current actor/resource/profile/version/source/credential hash and never hides authority changes. Revocation preserves retained originals/history.", "TopologyProfile", workspace + [param("id", "path", uuid), *control, param("If-Match", "header", text(32))], obj({"reason": text(4000)}))}
    paths[base + "/graph"] = {"get": operation("topologyGraph", "Read-only reported LLDP/CDP projection; shared original-row cohorts publish only on topology writes. Ordinary GET/Refresh consumes zero history quota. Fixed evaluation clock and HMAC pagination reauthorize actor/query/sites/source/credential/profile and both endpoints on every page. Site query selects returned observers AFTER reconciling all current-principal-authorized witnesses; permitted witnesses in another view site preserve reciprocity/conflict. Principal site permissions exclude forbidden sources BEFORE reconciliation, and view filters grant no authority.1000 current cohort links,10000 retained mutation cohorts/workspace; no fake nodes/cables/health/native acquisition. Initial empty graph has empty descriptor and revision0.", "TopologyGraphPage", workspace + [param("site", "query", {"type": "string", "maxLength": 128}, False), param("relation_state", "query", relation, False), param("freshness", "query", freshness, False), param("limit", "query", {**integer(1, 100), "default": 50}, False), param("cursor", "query", token, False)])}
    paths[base + "/links/{id}"] = {"get": operation("topologyLinkDetail", "Current reauthorized fixed-time generation link/detail and scoped evidence references. Requires opaque generation_id; hidden endpoints and hidden corroborating sources remain opaque.", "TopologyLinkDetail", workspace + [param("id", "path", uuid), param("generation_id", "query", token)])}
    paths[base + "/batches"] = {"get": operation("topologyBatchList", "Most recent20 scoped immutable receipts; bounded metadata projection never scans full historical raw bodies.", "TopologyBatchList", workspace + [param("connector_id", "query", uuid, False)])}
    paths[base + "/batches/{id}"] = {"get": operation("topologyBatchDetail", "Indexed original/receipt read, current resource scope plus original site required; no raw wire text or hidden resolved asset metadata. Invalid UUID/any query returns400.", "TopologyBatchDetail", workspace + [param("id", "path", uuid)])}
    paths["/api/v1/ingest/{connector}/neighbors"] = {"post": operation("ingestNeighbors", "Current bearer credential is locked and hash-checked transactionally; immutable independently approved profile/requester/reviewer/asset/site/protocol bindings fence admission.256KiB/100rows,500 retained batches/connector. Exact wire retry returns original202 receipt; changed bytes409. Original and every validated ordinal projection plus mutation cohort/audit commit atomically. No native acquisition or exactly-once delivery claim.", "TopologyReceipt", [param("connector", "path", uuid)], ref("TopologyBatch"), "202", True)}
