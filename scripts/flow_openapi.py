"""Bounded normalized IPFIX API; explicit limits are part of the contract."""


def add_flow_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    string = {"type": "string"}
    decimal = {"type": "string", "pattern": "^(0|[1-9][0-9]{0,31})$", "description": "Exact decimal integer; never a JavaScript floating-point counter."}
    count = {"type": "integer", "minimum": 0, "maximum": 5000}
    clock = {"type": "string", "format": "date-time"}
    protocol = {"type": "string", "enum": ["tcp", "udp", "icmp", "ipv6-icmp"]}
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    param = lambda name, schema, location="query": {"name": name, "in": location, "required": location == "path", "schema": schema}
    response = lambda text, schema: {"description": text, "content": {"application/json": {"schema": schema}}}
    fields = {key: decimal for key in ["src_port", "dst_port", "in_bytes", "in_packets", "flow_start_ms", "flow_end_ms", "flow_id", "observation_domain_id", "template_id", "in_snmp", "out_snmp"]}
    fields.update(src=string, dst=string, protocol=protocol)
    record = {**fields, **{k: string for k in ["workspace_id", "connector_id", "asset_id", "site", "definition_hash", "exporter_ip", "record_key", "sample_sha256", "receipt_id"]},
              "observed_at": clock, "received_at": clock, "normalization_version": {"const": 1},
              "sampling_status": {"enum": ["unknown", "unsampled"]}}
    schemas["FlowRecord"] = {"type": "object", "additionalProperties": False, "required": list(record), "properties": record}
    filters = {k: string for k in ["src", "dst", "dst_port", "protocol", "interface"]}
    group = {"enum": ["source", "destination", "destination_port", "conversation"]}
    talker = {"key": string, "bytes": decimal, "packets": decimal, "records": count}
    props = {**{k: string for k in ["workspace_id", "connector_id", "asset_id", "site", "definition_hash", "measurement_note"]},
             **{k: clock for k in ["as_of", "from", "to"]}, "group": group,
             "filters": {"type": "object", "additionalProperties": False, "required": list(filters), "properties": filters},
             "bytes": decimal, "packets": decimal,
             **{k: count for k in ["records", "groups_total", "retained_records"]}, "record_limit": {"const": 5000},
             "more_available": {"type": "boolean"}, "visibility": {"enum": ["not_observed", "current_records", "stale_records"]},
             "sampling_status": {"enum": ["unknown", "unsampled"]},
             "items": {"type": "array", "maxItems": 50, "items": ref("FlowRecord")},
             "top_talkers": {"type": "array", "maxItems": 50, "items": {"type": "object", "additionalProperties": False, "required": list(talker), "properties": talker}}}
    schemas["FlowSnapshot"] = {"type": "object", "additionalProperties": False, "required": list(props), "properties": props}
    errors = {str(n): response(text, ref("Problem")) for n, text in [(400,"Invalid fields/query"),(401,"Authentication required"),(403,"Current authority denies operation"),(404,"Scoped collector unavailable"),(412,"Binding, immutable content or evidence conflict"),(500,"Dependency failure"),(503,"Temporarily unavailable; inspect current state before retrying")]}
    query = {"operationId": "flowInvestigation", "security": [{"session": []}],
             "description": "Read-only bounded IPFIX pilot query. Current approved collector/asset/site/workspace access required. Exact filters; one value per query field. Full delta counters for records ending in the selected window, with no prorating, sampling scaling, session stitching or utilization claim. Top groups and newest records capped at 50; totals include all matching retained records. Empty/stale records do not prove quiet traffic or outage. 5000 immutable retained records per collector across revisions; no automatic expiry. UDP loss, exporter authentication, actual header sequence/domain/template binding, export clocks and template-cache lifecycle remain unverified. Domain/template values are declarations in data records.",
             "parameters": [param("ws",string,"path"),param("id",string,"path"),param("window",{"enum":["15m","1h","6h","24h"],"default":"1h"}),param("group",group)] + [param(k,string) for k in filters],
             "responses": {"200": response("Scoped flow records and totals",ref("FlowSnapshot")), **errors}}
    paths["/api/v1/workspaces/{ws}/connectors/{id}/flows"] = {"get": query}
    wire_fields = {k: (v if k in ["src","dst","protocol"] else {"type":"integer","minimum":0,"maximum":(65535 if k in ["src_port","dst_port","template_id"] else 4294967295 if k in ["observation_domain_id","in_snmp","out_snmp"] else 18446744073709551615)}) for k,v in fields.items()}
    wire = {"type":"object","additionalProperties":False,"required":["name","tags","fields","timestamp"],"properties":{
        "name":{"const":"netflow"},"timestamp":{"type":"integer","minimum":1},
        "tags":{"type":"object","additionalProperties":False,"required":["source","version","noc_config_revision"],"properties":{"source":string,"version":{"const":"IPFIX"},"noc_config_revision":string}},
        "fields":{"type":"object","additionalProperties":False,"required":list(wire_fields),"properties":wire_fields}}}
    ingest = {"operationId":"ingestFlowRecords","security":[{"connectorBearer":[]}],
              "description":"Native Telegraf IPFIX JSON only; no query fields. Maximum 262144 bytes and 1–100 records. Approved exporter/record declarations/revision and canonical unsigned integer tokens required. Original record identity and fingerprint deduplicate retries; changed identity content conflicts and batches commit atomically with sample coverage. No per-conversation metric series. Full retained pilot budget returns 422 and preserves prior records.",
              "parameters":[param("connector",string,"path")],"requestBody":{"required":True,"content":{"application/json":{"schema":{"type":"object","additionalProperties":False,"required":["metrics"],"properties":{"metrics":{"type":"array","minItems":1,"maxItems":100,"items":wire}}}}}},
              "responses":{"204":{"description":"Accepted or original duplicate"},"422":response("Retained record budget full",ref("Problem")),**errors}}
    paths["/api/v1/ingest/{connector}/flows"] = {"post":ingest}
    generic = paths["/api/v1/workspaces/{ws}/{kind}/{id}/{action}"]["post"]
    generic["description"] += " flow_ipfix is a bounded pilot template: settings_json requires literal unicast listen_ip/exporter_ip, port=1024..65535, observation_domain_id=0..4294967295, template_id=256..65535, sampling_status=unknown|unsampled; numeric settings are canonical decimal strings. Independent approval and existing heartbeat/sample coverage apply."

