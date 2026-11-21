"""Implemented Log Intelligence routes; imported by the central API generator."""

def add_log_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    string = {"type": "string"}
    uuid = {"type": "string", "format": "uuid"}
    date = {"type": "string", "format": "date-time"}
    obj = {"type": "object", "additionalProperties": True}
    def ref(name): return {"$ref": "#/components/schemas/" + name}
    def parameter(name, where="path", schema=None, required=True):
        return {"name": name, "in": where, "required": required, "schema": schema or string}
    def response(schema): return {"description": "Successful operation", "content": {"application/json": {"schema": schema}}}
    def operation(identity, description, params, result=None, request=None, status="200", collector=False):
        op = {"operationId": identity, "summary": description, "parameters": params,
              "security": [{"connectorBearer" if collector else "sessionCookie": []}],
              "responses": {status: response(result or obj)}}
        for code, detail in [("400", "Invalid bounded input"), ("401", "Authentication failed"), ("403", "Current permission or CSRF denied"), ("404", "Unavailable in current scope"), ("409", "Identity or integrity conflict"), ("412", "Current resource version changed"), ("503", "Module or dependency unavailable")]:
            op["responses"][code] = {"description": detail, "content": {"application/json": {"schema": ref("Problem")}}}
        if request:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": request}}}
        return op
    contract["components"]["securitySchemes"].setdefault("connectorBearer", {"type": "http", "scheme": "bearer", "description": "Current existing connector credential; source identity determines workspace/site."})
    event_props = {name: string for name in ["event_id", "workspace_id", "site", "source_id", "source_name", "source_type", "asset_id", "hostname", "source_ip", "destination_ip", "transport_peer_ip", "severity", "application", "service", "process_name", "process_id", "user_name", "event_category", "event_action", "event_outcome", "event_code", "message", "raw_message", "raw_sha256", "parser_name", "parser_version", "parse_status"]}
    event_props.update({name: date for name in ["timestamp", "observed_timestamp", "received_timestamp"]})
    event_props.update({name: {"type": "integer"} for name in ["schema_version", "facility", "severity_code", "priority"]})
    event_props.update({"structured_fields": obj, "ingestion_metadata": obj})
    schemas["NormalizedLogEvent"] = {"type": "object", "properties": event_props, "description": "Masked normalized search projection. Original byte payload is excluded; restricted original retrieval is separate."}
    schemas["LogSearchResult"] = {"type": "object", "properties": {"events": {"type": "array", "maxItems": 200, "items": ref("NormalizedLogEvent")}, "next_cursor": string, "count": {"type": "integer"}, "count_exact": {"type": "boolean"}, "complete": {"type": "boolean"}, "as_of": date, "duration_ms": {"type": "integer"}}}
    metadata_props = {
        "input_id": {"type": "string", "minLength": 1, "maxLength": 128},
        "input_generation": uuid,
        "observed_timestamp": date,
        "incomplete": {"type": "boolean"},
        "incomplete_reason": {"enum": ["", "unterminated_line", "multiline_deadline"]},
        "collection_mode": {"enum": ["live_recovery", "backfill"]},
        "start_offset": {"type": "integer", "format": "int64", "minimum": 0, "maximum": 9223372036854775807},
        "end_offset": {"type": "integer", "format": "int64", "minimum": 1, "maximum": 9223372036854775807},
        "journal_cursor": {"type": "string", "maxLength": 2048},
        "journal_boot_id": {"type": "string", "maxLength": 128}}
    schemas["LogCollectorMetadata"] = {"type": "object", "additionalProperties": False,
        "required": ["input_id", "input_generation", "observed_timestamp", "incomplete", "collection_mode", "start_offset", "end_offset"],
        "properties": {**metadata_props,"sentinel":ref("SentinelLogProvenance")},
        "description": "Optional producer provenance, at most 4 KiB. Native sentinel provenance is permitted only through the enrolled mTLS log route; legacy bearer ingestion rejects it. Unknown/duplicate/null fields reject. UTC-equivalent observation times canonicalize; observations more than two minutes ahead reject, older data remains replayable. File offsets span the exact decoded byte length; journald offsets span one record and require cursor/boot ID. Incomplete status requires an allowed reason. Does not grant workspace/site/asset authority. Full canonical metadata remains in the protected original; search exposes its hash and collection flags."}
    payload_fields = ["raw_message", "raw_base64", "event"]
    payload_choice = [{"required": [name], "not": {"anyOf": [{"required": [other]} for other in payload_fields if other != name]}} for name in payload_fields]
    item = {"type": "object", "additionalProperties": False, "required": ["event_id"],
        "properties": {"event_id": {"type": "string", "minLength": 1, "maxLength": 256},
            "raw_message": {"type": "string", "minLength": 1, "maxLength": 65536},
            "event": {},
            "raw_base64": {"type": "string", "format": "byte", "minLength": 4, "maxLength": 87384,
                "description": "Standard padded canonical base64; decoded original is 1–65,536 bytes. Preserves non-UTF-8 bytes."},
            "collector_metadata": ref("LogCollectorMetadata")}, "oneOf": payload_choice,
        "description": "Supply exactly one raw representation. Source JSON is preserved as source evidence, including parser-failed records. Distinct producer identities preserve identical legitimate messages. Receipt identity binds exact raw bytes and canonical collector provenance; conflicting reuse receives a permanent identity_conflict item."}
    ingest_body = {"type": "object", "additionalProperties": False, "required": ["source_id"], "properties": {"source_id": uuid, "events": {"type": "array", "minItems": 1, "maxItems": 256, "items": item}, **item["properties"]}, "description": "Use a single item or events array; do not mix. Maximum outer request 1 MiB, individual original 64 KiB."}
    for route in ["/api/v1/logs/ingest", "/api/v1/logs/ingest/batch"]:
        op = operation("ingestLog" + ("Batch" if route.endswith("batch") else "Event"), "Durable encrypted journal and committed receipt acceptance; search indexing is asynchronous.", [], request=ingest_body, status="202", collector=True)
        op["responses"]["207"] = response({"type": "object", "properties": {"items": {"type": "array", "items": obj}, "accepted": {"type": "integer"}, "rejected": {"type": "integer"}, "acceptance": string}})
        op["description"] = "Uncompressed application/json only; unsupported Content-Encoding returns 415. Maximum 1 MiB envelope, 256 items and 64 KiB decoded original per item. Inspect every item: accepted/indexed confirms receipt, unconfirmed retains retryable data, rejected marks permanent invalid_event/identity_conflict. HTTP 207 alone confirms no item. Accepted means protected original plus committed PostgreSQL receipt; VictoriaLogs indexing is asynchronous. Replays preserve identities, observations and admission balances."
        op["responses"]["415"] = {"description": "Unsupported log content encoding; gzip is not accepted", "content": {"application/json": {"schema": ref("Problem")}}}
        paths[route] = {"post": op}
    base = "/api/v1/workspaces/{ws}/logs"
    workspace = [parameter("ws", schema=uuid)]
    mutation = workspace + [parameter("X-CSRF-Token", "header")]
    versioned = mutation + [parameter("id", schema=uuid), parameter("If-Match", "header")]
    search_params = workspace + [parameter(name, "query", schema, False) for name, schema in [("q", {"type": "string", "maxLength": 4096}), ("from", date), ("to", date), ("as_of", date), ("limit", {"type": "integer", "minimum": 1, "maximum": 200}), ("cursor", string), ("case_sensitive", {"type": "boolean"}), ("ascending", {"type": "boolean"}), ("saved_search_id", uuid)]]
    paths[base + "/search"] = {"get": operation("searchLogs", "Authorized AETHER query; positive time window up to 31 days, default last hour. Cursor binds query, scope and receipt-time cutoff; backend replay is not a transactional snapshot.", search_params, ref("LogSearchResult"))}
    export = operation("exportLogs", "Current engineer permission and audit; bounded page export. A next cursor means more results exist.", search_params + [parameter("format", "query", {"enum": ["csv", "json"]}, True)], ref("LogSearchResult"))
    export["responses"]["200"]["content"]["text/csv"] = {"schema": {"type": "string"}}
    paths[base + "/export"] = {"get": export}
    paths[base + "/events/{id}"] = {"get": operation("logEvent", "Current workspace/site authorized normalized event inspection.", workspace + [parameter("id", schema=uuid)], ref("NormalizedLogEvent"))}
    paths[base + "/events/{id}/original"] = {"get": operation("logOriginal", "Current audit permission; exact protected original base64 plus checksum, audited and no-store.", workspace + [parameter("id", schema=uuid)])}
    schemas["LogAttackTechnique"] = {"type": "object", "readOnly": True, "required": ["id", "name", "url", "tactics"], "properties": {
        "id": {"type": "string", "pattern": r"^T[0-9]{4}(\.[0-9]{3})?$"}, "name": string,
        "url": {"type": "string", "format": "uri"}, "tactics": {"type": "array", "items": string}}}
    schemas["LogAttackMapping"] = {"type": "object", "readOnly": True,
        "description": "Pinned offline Enterprise ATT&CK reference metadata. Conditional relevance, not attack proof or measured coverage; independent of authored rule hashes. Newly published detections freeze this annotation and source revision; old records are not rewritten.",
        "required": ["framework", "version", "source_commit", "catalogue_id", "status", "note", "techniques"],
        "properties": {**{name: string for name in ["framework", "version", "source_commit", "catalogue_id", "note"]},
            "status": {"enum": ["mapped", "unmapped"]}, "techniques": {"type": "array", "items": ref("LogAttackTechnique")}}}
    schemas["LogMappedCatalogueRule"] = {"type": "object", "properties": {
        "id": string, "name": string, "mitre_attack": ref("LogAttackMapping")},
        "description": "Reference rule plus read-only mitre_attack annotation. Strip that annotation before sending the authored definition to rule configuration endpoints."}
    for section in ["health", "catalogue"]:
        paths[base + "/" + section] = {"get": operation("logs" + section.title(), "Current authorized log " + section + "; unavailable components are explicit.", workspace)}
    paths[base + "/catalogue"]["get"]["responses"]["200"] = response({"type": "object", "properties": {
        "items": {"type": "array", "items": ref("LogMappedCatalogueRule")}, "activation": string}})
    for section in ["overview", "volume", "sources"]:
        paths[base + "/analytics/" + section] = {"get": operation("logAnalytics" + section.title(), "Exact stored-event analytics within bounded aggregation budget.", search_params)}
    config_bodies = {
        "sources": {"type": "object", "additionalProperties": False, "required": ["name", "source_type", "site"], "properties": {**{name: string for name in ["name", "source_type", "site", "asset_id", "timezone", "description"]}, "redactions": {"type": "array", "items": obj}, "data_capabilities": {"type": "array", "items": string}}},
        "rules": {"type": "object", "additionalProperties": False, "required": ["definition"], "properties": {"site": string, "catalogue_id": string, "definition": obj}},
        "saved-searches": {"type": "object", "additionalProperties": False, "required": ["name", "query", "sharing"], "properties": {**{name: string for name in ["name", "query", "site", "description"]}, "sharing": {"enum": ["private", "workspace"]}, "favorite": {"type": "boolean"}}},
        "retention": {"type": "object", "additionalProperties": False, "required": ["days", "reason"], "properties": {**{name: string for name in ["name", "site", "source_type", "severity", "reason"]}, "days": {"type": "integer", "minimum": 1, "maximum": 3650}}}}
    for section in ["sources", "rules", "saved-searches", "retention", "receipts", "detections", "evidence", "search-history"]:
        description = "Current scoped log metadata; private history and saved searches require owner/sharing permission."
        paths[base + "/" + section] = {"get": operation("listLogs" + section.title().replace("-", ""), description, workspace + [parameter("cursor", "query", uuid, False)])}
        paths[base + "/" + section + "/{id}"] = {"get": operation("getLogs" + section.title().replace("-", ""), description, workspace + [parameter("id", schema=uuid)])}
        if section in config_bodies:
            paths[base + "/" + section]["post"] = operation("createLogs" + section.title().replace("-", ""), "Current configuration authority; source creation returns one-time existing connector credential. Saved searches use write authority.", mutation, request=config_bodies[section], status="201")
            paths[base + "/" + section + "/{id}"].update({"put": operation("updateLogs" + section.title().replace("-", ""), "Current revision required; active rules/sources must be disabled before editing.", versioned, request=config_bodies[section]), "delete": operation("archiveLogs" + section.title().replace("-", ""), "Soft archive retains history; current revision required.", versioned)})
            paths[base + "/" + section + "/{id}/history"] = {"get": operation("historyLogs" + section.title().replace("-", ""), "Retained configuration revisions, bounded latest 100 entries.", workspace + [parameter("id", schema=uuid)])}
    review_body = {"type": "object", "required": ["reason"], "properties": {"reason": {"type": "string", "minLength": 1, "maxLength": 2048}}}
    for section in ["sources", "rules", "retention"]:
        for action in ["enable", "disable", "archive"] + (["testing"] if section == "rules" else []):
            detail = "Current independent source/rule review and exact version; original proposer must remain eligible. Rule activation requires a complete historical test."
            if section == "retention" and action == "enable": detail = "Currently rejects enable: indexed selective retention is not commissioned. A policy draft does not enforce deletion."
            paths[base + "/" + section + "/{id}/" + action] = {"post": operation("logs" + section.title() + action.title(), detail, versioned, request=review_body)}
    paths[base + "/rules/{id}/test"] = {"post": operation("testLogRule", "Side-effect-free historical event evaluation; current implementation requires range within rule window and at most 24 hours. Saves test metadata; creates no incidents or pages.", mutation + [parameter("id", schema=uuid)], request={"type": "object", "additionalProperties": False, "required": ["from", "to"], "properties": {"from": date, "to": date}})}
    paths[base + "/evidence"]["post"] = operation("preserveLogEvidence", "Current configure authority; selected exact originals copied to separate encrypted evidence namespace. Completeness is selected_ids_only.", mutation, request={"type": "object", "additionalProperties": False, "required": ["incident_id", "event_ids", "reason"], "properties": {"incident_id": uuid, "event_ids": {"type": "array", "minItems": 1, "maxItems": 100, "uniqueItems": True, "items": uuid}, "reason": string, "custody_reference": string}}, status="201")
    paths[base + "/evidence/{id}/download"] = {"get": operation("exportLogEvidence", "Current audit authority; verifies against recorded manifest, exports exact sensitive evidence and records audit. Independent verification requires a separately trusted digest.", workspace + [parameter("id", schema=uuid)])}
    paths[base + "/investigations/{id}"] = {"get": operation("logInvestigation", "Current incident/site authority; bounded linked logs and operator timeline with explicit completeness.", workspace + [parameter("id", schema=uuid)])}
    paths[base + "/investigations/{id}/link"] = {"post": operation("linkIncidentLogs", "Current incident revision and write authority; every log must match incident site.", versioned, request={"type": "object", "additionalProperties": False, "required": ["event_ids", "reason"], "properties": {"event_ids": {"type": "array", "minItems": 1, "maxItems": 100, "items": uuid}, "reason": string}})}

    # Deterministic statistical anomaly subsystem (ADR-011: no ML, no Isolation
    # Forest). Anthropic-free by design: only median/MAD robust z-score, EWMA,
    # CUSUM, template lifecycle comparison and configured ordered sequences.
    detector_body = {"type": "object", "additionalProperties": False,
        "required": ["type", "window_seconds", "threshold", "min_samples"],
        "properties": {"type": {"enum": ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"]},
            "name": {"type": "string", "maxLength": 120},
            "group_by": {"type": "array", "maxItems": 4, "items": {"enum": ["hostname", "source_id", "source_name", "event_category", "service", "application", "severity", "asset_id", "user_name", "source_ip"]}},
            "window_seconds": {"type": "integer", "minimum": 10, "maximum": 86400},
            "threshold": {"type": "number", "exclusiveMinimum": 0, "maximum": 100, "description":"Robust z sensitivity for volume/frequency/statistical only; retained as a compatibility field for other detector types."},
            "min_samples": {"type": "integer", "minimum": 2, "maximum": 720, "description": "Minimum retained prior observations; history is bounded to 720."},
            "learning_seconds": {"type": "integer", "minimum": 0, "maximum": 2678400},
            "cooldown_seconds": {"type": "integer", "minimum": 0, "maximum": 86400, "description": "Atomic per-detector/site/group paging cooldown; observations remain visible and critical escalation bypasses an earlier warning."},
            "novelty_min_count": {"type":"integer", "minimum":0, "maximum":50000, "description":"Minimum matching template events; zero defaults to one."},
            "rare_share": {"type":"number", "minimum":0, "maximum":1, "description":"Rare template share; zero defaults to 0.02."},
            "min_repetitions": {"type":"integer", "minimum":0, "maximum":50000, "description":"Zero defaults to two; one is rejected."},
            "baseline_update": {"enum":["rolling","frozen"], "description":"Frozen history stops updating after readiness until explicit retrain/expiry."},
            "severity": {"enum": ["info", "warning", "critical"]},
            "enabled": {"type": "boolean"},
            "exclude_templates": {"type": "array", "maxItems": 128, "items": {"type":"string","minLength":1,"maxLength":2048}},
            "sequences": {"type": "array", "maxItems": 8, "items": {"type": "object", "additionalProperties": False, "required": ["name", "steps", "min_occurrences"], "properties": {"name": {"type": "string", "maxLength": 120}, "description": {"type": "string", "maxLength": 512}, "max_gap_seconds": {"type": "integer", "minimum": 0, "maximum": 86400}, "window_seconds": {"type": "integer", "minimum": 0, "maximum": 604800}, "min_occurrences": {"type": "integer", "minimum": 1, "maximum": 1000}, "identity_fields":{"type":"array","maxItems":3,"uniqueItems":True,"items":{"enum":["user_name","source_ip","source_id"]},"description":"Host/site are always bound; additional fields must be present and equal throughout a chain."}, "steps": {"type": "array", "maxItems": 8, "items": {"type": "object", "additionalProperties": False, "properties": {"category": {"type":"string","maxLength":256}, "action": {"type":"string","maxLength":256}, "outcome": {"type":"string","maxLength":256}, "user": {"type":"string","maxLength":256}, "min_count": {"type": "integer", "minimum": 0, "maximum": 1000}}}}}}},
            "site": string, "state": {"enum": ["enabled", "disabled"]}}}
    anomaly_note = (" Deterministic comparisons only (median/MAD robust z-score, retained profiles, template lifecycle and bounded sequences): no machine learning, Isolation Forest, LLM or external telemetry, per ADR-011. "
        "Anomaly score is a triage ranking aid, never a compromise probability, and no attack chain is claimed. "
        "Baselines persist in PostgreSQL metadata; events remain in VictoriaLogs and the encrypted journal, referenced by event_id. "
        "Detectors default to disabled drafts; enabling is audited and does not fabricate a baseline.")
    paths[base + "/anomaly-overview"] = {"get": operation("logAnomalyOverview", "Current scoped anomaly subsystem state: persisted detections, baseline states, enabled detectors and search-storage health." + anomaly_note, workspace)}
    paths[base + "/anomalies"] = {"get": operation("listLogAnomalies", "Current scoped anomaly queue, newest first, bounded 1–500 items with honest completeness flag." + anomaly_note, workspace + [parameter(name, "query", schema, False) for name, schema in [("state", {"enum": ["open", "investigating", "closed"]}), ("severity", {"enum": ["info", "warning", "critical"]}), ("type", {"enum": ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"]}), ("limit", {"type": "integer", "minimum": 1, "maximum": 500})]])}
    paths[base + "/anomalies/{id}"] = {"get": operation("getLogAnomaly", "Explainable anomaly record: expected baseline, observed value, robust deviation, score components, confidence, detection method, model version and supporting event references.", workspace + [parameter("id", schema=uuid)])}
    paths[base + "/anomalies/{id}/feedback"] = {"post": operation("feedbackLogAnomaly", "Exact If-Match version and current write authority; operator feedback is recorded and audited but never silently retrains a baseline. Retraining remains a separate authorized action.", versioned, request={"type": "object", "additionalProperties": False, "required": ["feedback"], "properties": {"feedback": {"enum": ["true_positive", "false_positive", "expected_behavior", "benign_anomaly", "needs_investigation"]}, "note": {"type": "string", "maxLength": 2048}}})}
    paths[base + "/anomalies/{id}/investigate"] = {"post": operation("investigateLogAnomaly", "Exact If-Match version and current write authority; opens a versioned investigation bound to the anomaly and its supporting event references.", versioned, request={"type": "object", "additionalProperties": False, "properties": {"note": {"type": "string", "maxLength": 4096}}}, status="201")}
    paths[base + "/baselines"] = {"get": operation("listLogBaselines", "Persisted statistical baselines per detector group with sample count, median, MAD, mean/stddev, bucket, state and expiry.", workspace)}
    paths[base + "/baselines/{id}/retrain"] = {"post": operation("retrainLogBaseline", "Current configure authority; resets a baseline to learning and audits the operator. No statistics are invented and prior versions remain in audit history.", versioned)}
    paths[base + "/detectors"] = {"get": operation("listLogDetectors", "Detector configuration records; built-in defaults are seeded as disabled drafts." + anomaly_note, workspace),
        "post": operation("createLogDetector", "Current administration/lead authority; bounded detector definition validated before persistence.", mutation, request=detector_body, status="201")}
    paths[base + "/detectors/{id}"] = {"put": operation("updateLogDetector", "Current administration/lead authority and exact version; enable/disable and threshold changes are audited.", versioned, request=detector_body)}
    paths[base + "/detectors/{id}/evaluate"] = {"post": operation("evaluateLogDetectors", "Current administration/lead authority; runs one bounded evaluation cycle over retained events and persists baselines, templates and anomalies exactly as the worker does.", mutation + [parameter("id", schema=uuid)])}
    paths[base + "/templates"] = {"get": operation("listLogTemplates", "Extracted template lifecycle records with counts and first/last seen times; extraction uses a fixed lexical tokenizer and is interchangeable.", workspace)}
    paths[base + "/anomaly-investigations"] = {"get": operation("listLogAnomalyInvestigations", "Anomaly investigations: operator-opened and identity-backed cross-source correlations. Temporal proximity alone never creates one.", workspace)}

    # Registered network point-evidence routes reuse the log authority/receipts.
    network_window = [parameter("window", "query", {"enum": ["15m", "1h", "6h", "24h"], "default": "1h"}, False),
                      parameter("to", "query", date, False)]
    for kind in ["alerts", "incidents"]:
        paths[f"/api/v1/workspaces/{{ws}}/{kind}/{{id}}/network"] = {"get": operation(
            "inspect" + kind.title() + "NetworkEvidence", "Read-only scoped network point evidence associated with current response assets. Current workspace/site/audience/source authority applies. Associations are not causality or restoration proof.", workspace + [parameter("id", schema=uuid)] + network_window)}
    paths["/api/v1/workspaces/{ws}/network/sources/{id}"] = {"get": operation(
        "inspectNetworkSourceEvidence", "Current approved source/profile/asset authority required; bounded retained point evidence, newest items and declared source/run coverage. No probe or operational mutation.", workspace + [parameter("id", schema=uuid)] + network_window)}
    finding_body = {"type": "object", "additionalProperties": False, "required": ["reason"], "properties": {
        "reason": {"type": "string", "minLength": 1, "maxLength": 1024}, "owner_id": uuid, "incident_id": uuid,
        "disposition": {"enum": ["benign", "false_positive", "confirmed", "inconclusive"]}, "audience": {"enum": ["operational", "restricted"]}}}
    paths["/api/v1/workspaces/{ws}/network/findings/{id}/{action}"] = {"post": operation(
        "reviewNetworkFinding", "Version-fenced audited operator point-finding assessment. Current write permission, CSRF, source/profile/site authority and state/owner checks required. At most 8 KiB request, 100 history entries and 20 incident links. No automatic paging, blocking, source-clear or restoration effects.",
        versioned + [parameter("action", schema={"enum": ["acknowledge", "assign", "investigate", "disposition", "close", "link-incident"]})], request=finding_body)}
