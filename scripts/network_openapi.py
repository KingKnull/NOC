"""Bounded network investigation contracts. No packet ingestion surface."""


def add_network_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    string = {"type": "string"}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    array = lambda schema, maximum: {"type": "array", "maxItems": maximum, "items": schema}
    ref = lambda name: {"$ref": "#/components/schemas/"+name}
    parameter = lambda name, location, schema, required=True: {"name": name, "in": location, "required": required, "schema": schema}
    count = {"type": "integer", "minimum": 0, "maximum": 5000}
    profile = {**{k: {"type": "string", "pattern": "^[A-Za-z0-9_.:-]{1,120}$"} for k in ["sensor_id", "run_id", "engine_version"]}, "policy_sha256": digest,
               "sampling_status": {"enum": ["", "unknown", "unsampled"]}, "mode": {"enum": ["offline", "passive"]},
               "observed_asset_ids": {**array(uuid, 16), "minItems": 1, "uniqueItems": True}, "declared_paths": {**array({"type": "string", "minLength": 1, "maxLength": 160}, 16), "minItems": 1, "uniqueItems": True},
               "capture_from": clock, "capture_to": clock, "freshness_seconds": {"type": "integer", "minimum": 60, "maximum": 86400}}
    schemas["NetworkProfile"] = {"type": "object", "additionalProperties": False, "required": [k for k in profile if k != "sampling_status"], "properties": profile, "description": "Independently reviewed sensor/run/version/policy and existing same-site asset/path declaration; capture interval is positive and at most 24 hours. Empty sampling means unknown. Profile hashing includes the canonical typed profile, including empty sampling_status."}
    record = {"schema_version": {"const": 1}, "native_sha256": digest, "profile_hash": digest, "kind": {"enum": ["conn", "dns", "tls", "alert", "stats"]}, "observed_at": clock,
              **{k: string for k in ["uid", "src", "dst", "src_port", "dst_port", "protocol"]}, "fields": {"type": "object", "additionalProperties": {"type": "string", "maxLength": 1024}, "maxProperties": 6}}
    schemas["NetworkMetadata"] = {"type": "object", "additionalProperties": False, "required": ["schema_version", "native_sha256", "profile_hash", "kind", "observed_at", "fields"], "properties": record,
        "description": "Allowlisted metadata only. Kind-specific fields: conn orig_bytes/resp_bytes/orig_packets/resp_packets/duration_ms/conn_state; dns query/qtype/rcode/answers; tls server_name/version/cipher/established; alert signature/signature_id/rev/severity/category/action; stats capture_packets/capture_drops/decoder_packets. Counters are canonical uint64 decimal strings. Non-stats require literal IPs, ports, protocol and bounded UID. Unknown/duplicate fields reject; clocks must fall in the approved capture interval and at most two minutes ahead. Native metadata hash identifies separately retained native output; journal stores the exact canonical envelope."}
    baseline = {"state": string, "history_records": count, "median_bytes": string, "p95_bytes": string, "latest_bytes": string, "above_p95": {"type": "boolean"}, "measurement_note": string}
    schemas["NetworkBaseline"] = {"type": "object", "properties": baseline, "description": "Previous comparable observed record sizes, at least 20 earlier records; nearest-rank median/P95. Sampling, missing intervals, loss and insufficient history remain explicit. No automatic operational effects."}
    flow_baseline = {"type": "object", "properties": {"cohort_protocol": string, "cohort_destination_port": string, "comparison": ref("NetworkBaseline")}}
    schemas["FlowSnapshot"]["properties"]["baseline"] = flow_baseline
    sensor = {**{k: string for k in ["source_id", "name", "site", "engine", "measurement_note"]}, "profile": ref("NetworkProfile"), "profile_hash": digest, "from": clock, "to": clock,
              "coverage": {"type": "object", "properties": {**{k: string for k in ["state", "mode", "loss_state", "reported_capture_drops", "latest_record_at", "health_record_at", "measurement_note"]}, "declared_paths": array(string, 16), "observed_asset_ids": array(uuid, 16)}},
              "items": array({"type": "object", "properties": {"receipt_id": uuid, "network_sha256": digest, "record": ref("NetworkMetadata")}}, 50),
              "joins": array({"type": "object", "properties": {k: string for k in ["connection_receipt", "metadata_receipt", "uid", "kind"]}}, 50),
              "findings": array(ref("NetworkFinding"), 50), "total": count, "retained_records": count, "record_limit": {"const": 5000}, "more_available": {"type": "boolean"}, "baseline": flow_baseline}
    schemas["SensorSnapshot"] = {"type": "object", "properties": sensor}
    finding = {**{k: string for k in ["id", "source_id", "receipt_id", "owner_id", "name", "disposition", "network_sha256", "network_profile_hash"]}, "version": {"type": "integer", "minimum": 1}, "state": {"enum": ["new", "acknowledged", "investigating", "disposed", "closed"]}, "incident_links": array({"type": "object"}, 20), "timeline": array({"type": "object"}, 100), "network_record": ref("NetworkMetadata")}
    schemas["NetworkFinding"] = {"type": "object", "properties": finding}
    response = lambda schema: {"description": "Current scoped evidence", "content": {"application/json": {"schema": schema}}}
    params = [parameter("ws", "path", uuid), parameter("id", "path", uuid)]
    query = [parameter("window", "query", {"enum": ["15m", "1h", "6h", "24h"], "default": "1h"}, False), parameter("to", "query", clock, False)]
    errors = {str(n): response(ref("Problem")) for n in [400, 401, 403, 404, 412, 500, 503]}
    network = {**{k: string for k in ["workspace_id", "record_id", "kind", "measurement_note"]}, "record_version": {"type": "integer"}, **{k: clock for k in ["as_of", "from", "to"]}, "assets": array({"type": "object"}, 5), "flows": array(ref("FlowSnapshot"), 20), "sensors": array(ref("SensorSnapshot"), 20), "service_history": array({"type": "object"}, 5), "more_available": {"type": "boolean"}}
    schemas["NetworkInvestigation"] = {"type": "object", "properties": network}
    for kind in ["alerts", "incidents"]:
        paths[f"/api/v1/workspaces/{{ws}}/{kind}/{{id}}/network"] = {"get": {"operationId": kind+"NetworkEvidence", "security": [{"sessionCookie": []}], "parameters": params+query, "description": "Read currently permitted related assets and reviewed observation mappings in one source-clock interval. Maximum 5 assets, 20 flow collectors, 20 metadata sources, 50 returned records/source and 100 retained service-stage receipts/asset. Rechecks source/profile/author/reviewer and linked-alert audience. Missing or truncated evidence is explicit; associations do not establish causality. No query field may be repeated; end timestamp cannot exceed now.", "responses": {"200": response(ref("NetworkInvestigation")), **errors}}}
    paths["/api/v1/workspaces/{ws}/network/sources/{id}"] = {"get": {"operationId": "sourceNetworkEvidence", "security": [{"sessionCookie": []}], "parameters": params+query, "description": "Current reviewed sensor/run/asset authority; at most 5000 retained metadata receipts/source across revisions and 20 sources/workspace. 50 returned records, joins and findings. Stale/offline coverage and unknown loss remain explicit. Canonical originals retain the existing encrypted log journal/recovery boundary.", "responses": {"200": response(ref("SensorSnapshot")), **errors}}}
    body = {"type": "object", "additionalProperties": False, "required": ["reason"], "properties": {"reason": {"type": "string", "minLength": 1, "maxLength": 1024}, "owner_id": uuid, "incident_id": uuid, "audience": {"enum": ["operational", "restricted"]}, "disposition": {"enum": ["benign", "false_positive", "confirmed", "inconclusive"]}}}
    paths["/api/v1/workspaces/{ws}/network/findings/{id}/{action}"] = {"post": {"operationId": "networkFindingAction", "security": [{"sessionCookie": []}], "parameters": params+[parameter("action", "path", {"enum": ["acknowledge", "assign", "investigate", "disposition", "close", "link-incident"]}), parameter("If-Match", "header", string), parameter("X-CSRF-Token", "header", string)], "requestBody": {"required": True, "content": {"application/json": {"schema": body}}}, "description": "Version-fenced audited operator point lifecycle. Acknowledge accepts ownership; owner/current configure authority can assign/investigate/dispose/close or explicitly link an authorized same-site incident. Restricted links require configure authority. No timer recovery, auto notifications, device-state change or blocking. Closed findings are terminal; 100 actions and 20 links maximum. Current source/profile/asset and reviewer authority required.", "responses": {"200": response(ref("NetworkFinding")), **errors}}}
    for method in ["post", "put"]:
        path = "/api/v1/workspaces/{ws}/logs/sources" + ("/{id}" if method == "put" else "")
        props = paths[path][method]["requestBody"]["content"]["application/json"]["schema"]["properties"]
        props["network_profile"] = ref("NetworkProfile")
        props["source_type"] = {"enum": ["syslog", "linux", "application", "firewall", "network", "journald", "zeek", "suricata"]}
    paths["/api/v1/workspaces/{ws}/{kind}/{id}/{action}"]["post"]["description"] += " flow_ipfix accepts optional observed_asset_ids: comma-separated up to 16 unique existing same-site asset UUIDs, validated at proposal, independent approval and network investigation. Mapping changes invalidate old attribution."
