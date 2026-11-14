"""Native SENTINEL implemented operator/direct TLS contracts, no planned routes."""


def add_sentinel_api(contract):
    paths = contract["paths"]
    schemas = contract["components"]["schemas"]
    security = contract["components"]["securitySchemes"]
    security["sentinelEnrollmentBearer"] = {"type": "http", "scheme": "bearer", "description": "One-use short-lived independently approved enrollment token. Accepted only over direct verified server TLS."}
    security["sentinelMTLS"] = {"type": "mutualTLS", "description": "Direct TLS1.3 verified chain plus current database fingerprint, exact agent/workspace URI SAN, expiry, asset/source/workspace authority. Proxy identity headers confer no authority."}
    ref = lambda n: {"$ref": "#/components/schemas/" + n}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    revision = {"type": "string", "pattern": "^[1-9][0-9]{0,19}$", "description": "Canonical uint64 decimal string, at most 18446744073709551615; never float64."}
    string = lambda limit: {"type": "string", "maxLength": limit}
    obj = lambda fields, required=None, extra=False: {"type": "object", "properties": fields, "required": list(fields) if required is None else required, "additionalProperties": extra}
    array = lambda item, maximum: {"type": "array", "items": item, "maxItems": maximum}
    yaml = {**string(65536), "minLength": 1, "description": "One strict YAML document, at most64KiB UTF8 bytes. schema_version1, positive revision, approved collectors/bounds. No local control_plane/queue/log_queue keys, aliases, unknown/duplicate fields or implicit scalar coercion. Canonical effective configuration defines sha256."}
    base = {"id": uuid, "workspace_id": uuid, "site": {**string(128), "minLength": 1}, "asset_id": uuid, "hostname": {"type": "string", "pattern": "^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$"}, "created_at": clock}
    schemas["SentinelAgent"] = obj({**base, "source_id": uuid, "state": {"enum": ["active", "revoked"]}, "certificate_sha256": digest, "certificate_expires_at": clock, "desired_config_revision": revision, "desired_config_sha256": digest, "applied_config_revision": {"type": "string"}, "applied_config_sha256": {"type": "string"}, "last_contact_at": clock, "last_observed_at": clock, "last_sample_at": clock, "last_sample_state": {"enum": ["accepted", "indexed", "retry_pending", "quarantined"]}}, list(base)+["source_id", "state", "certificate_sha256", "certificate_expires_at", "desired_config_revision", "desired_config_sha256"], True)
    schemas["SentinelEnrollment"] = obj({**base, "state": {"enum": ["proposed", "approved", "enrolled", "revoked", "expired"]}, "proposed_by": uuid, "approved_by": uuid, "configuration_yaml": yaml, "config_revision": revision, "config_sha256": digest, "expires_at": clock, "agent_id": uuid}, list(base)+["state", "proposed_by", "configuration_yaml", "config_revision", "config_sha256"], True)
    schemas["SentinelConfiguration"] = obj({"agent_id": uuid, "workspace_id": uuid, "site": base["site"], "asset_id": uuid, "revision": revision, "sha256": digest, "configuration_yaml": yaml, "state": {"enum": ["proposed", "approved"]}, "proposed_by": uuid, "approved_by": uuid, "created_at": clock, "approved_at": clock}, ["agent_id", "workspace_id", "site", "asset_id", "revision", "sha256", "configuration_yaml", "state", "proposed_by", "created_at"], True)
    schemas["SentinelSnapshot"] = obj({"enabled": {"type": "boolean"}, "agents": array(ref("SentinelAgent"), 100), "enrollments": array(ref("SentinelEnrollment"), 100), "configurations": array(ref("SentinelConfiguration"), 3200)}, extra=True)
    schemas["SentinelEnrollmentProposal"] = obj({"site": {**string(128), "minLength": 1}, "asset_id": uuid, "hostname": base["hostname"], "configuration_yaml": yaml})
    schemas["SentinelEnrollmentApproval"] = obj({"enrollment": ref("SentinelEnrollment"), "enrollment_token": {**string(512), "minLength": 32, "description": "Secret returned only in the original successful approval response; never list, log or persist in the browser."}, "expires_at": clock})
    schemas["SentinelConfigurationProposal"] = obj({"configuration_yaml": yaml})
    schemas["SentinelEnrollmentRequest"] = obj({"protocol_version": {"const": 1}, "csr_pem": string(16384), "hostname": base["hostname"]})
    schemas["SentinelEnrollmentResponse"] = obj({"agent_id": uuid, "workspace_id": uuid, "site_id": string(128), "asset_id": uuid, "source_id": uuid, "certificate_pem": string(65536), "issuing_ca_pem": string(65536), "expires_at": clock, "config_revision": revision, "config_sha256": digest})
    schemas["SentinelQueue"] = obj({"events": {"type": "integer", "minimum": 0}, "bytes": {"type": "integer", "minimum": 0}, "max_events": {"type": "integer", "minimum": 1}, "max_bytes": {"type": "integer", "minimum": 1}, "state": string(64)})
    schemas["SentinelHeartbeat"] = obj({"protocol_version": {"const": 1}, "producer_id": uuid, "boot_id": uuid, "observed_at": clock, "applied_config_revision": revision, "applied_config_sha256": digest, "queue": ref("SentinelQueue")}, ["protocol_version", "producer_id", "observed_at", "applied_config_revision", "applied_config_sha256", "queue"])
    schemas["SentinelLogProvenance"] = obj({"agent_id":uuid,"certificate_sha256":digest,"config_revision":revision,"config_sha256":digest})
    schemas["SentinelLogHealth"] = obj({"observed_at":clock,"state":{"enum":["starting","idle","unconfirmed","receipt_confirmed","disabled"]},"queue":ref("SentinelQueue"),"captured":{"type":"integer","minimum":0},"acknowledged":{"type":"integer","minimum":0},"input_states":{"type":"object","maxProperties":32,"additionalProperties":{"enum":["available","input_unavailable"]}}})
    schemas["SentinelHeartbeat"]["properties"]["logs"] = ref("SentinelLogHealth")
    schemas["SentinelLogItem"] = obj({"event_id":uuid,"raw_base64":{"type":"string","format":"byte","minLength":4,"maxLength":87384},"collector_metadata":ref("LogCollectorMetadata")})
    schemas["SentinelLogBatch"] = {**obj({"source_id":uuid,"events":{**array(ref("SentinelLogItem"),8),"minItems":1}}),"description":"At most1MiB uncompressed JSON. Native provenance is mandatory per item and bound to the actual certificate/source/retained approved configuration and input ID/mode. Native source has no bearer credential. Source truth is an endpoint assertion."}
    schemas["SentinelLogReceiptItem"] = obj({"index":{"type":"integer","minimum":0,"maximum":7},"state":{"enum":["accepted","indexed","unconfirmed","rejected"]},"event_id":uuid,"receipt_id":uuid,"duplicate":{"type":"boolean"},"parse_status":string(128),"code":string(128),"retryable":{"type":"boolean"}},["index","state"])
    schemas["SentinelLogReceipts"] = obj({"items":array(ref("SentinelLogReceiptItem"),8),"accepted":{"type":"integer","minimum":0},"rejected":{"type":"integer","minimum":0},"acceptance":string(256)})
    schemas["SentinelHeartbeatResponse"] = obj({"agent_id": uuid, "state": {"const": "active"}, "received_at": clock, "desired_config_revision": revision, "desired_config_sha256": digest})
    schemas["SentinelManagedConfiguration"] = obj({"agent_id": uuid, "revision": revision, "sha256": digest, "configuration_yaml": yaml})
    schemas["SentinelConfigurationAck"] = obj({"revision": revision, "sha256": digest, "state": {"const": "applied"}})
    identifier = {"type": "string", "pattern": "^[a-z][a-z0-9_.]{0,127}$"}
    schemas["SentinelCapability"] = obj({"source": identifier, "state": {"enum": ["available", "partial", "unavailable", "disabled"]}, "code": string(128)}, ["source", "state"])
    schemas["SentinelMeasurement"] = obj({"name": identifier, "source": identifier, "unit": {"type": "string", "pattern": "^[a-zA-Z0-9_]{1,64}$"}, "kind": {"enum": ["gauge", "counter"]}, "value": {"type": "string", "maxLength": 64, "pattern": "^-?(0|[1-9][0-9]*)(\\.[0-9]+)?$"}, "labels": {"type": "object", "maxProperties": 8, "additionalProperties": string(4096)}, "counter_state": {"enum": ["continuous", "baseline", "reset", "clock_unordered", "boot_unknown"]}, "delta": {"type": "string", "pattern": "^(0|[1-9][0-9]*)$"}, "interval_nanoseconds": revision}, ["name", "source", "unit", "kind", "value"])
    schemas["SentinelSample"] = obj({"format": {"const": "aether/sentinel-sample/v1"}, "identity_state": {"const": "enrolled"}, "agent_id": uuid, "producer_id": uuid, "certificate_sha256": digest, "sequence": revision, "config_revision": revision, "config_sha256": digest, "collector": identifier, "observed_at": clock, "boot_id": uuid, "measurements": array(ref("SentinelMeasurement"), 4096), "capabilities": {**array(ref("SentinelCapability"), 32), "minItems": 1}}, ["format", "identity_state", "agent_id", "producer_id", "certificate_sha256", "sequence", "config_revision", "config_sha256", "collector", "observed_at", "measurements", "capabilities"])
    schemas["SentinelSampleRequest"] = {**obj({"event_id": uuid, "sample": ref("SentinelSample")}), "description": "At most4MiB of strict UTF8 JSON. Full canonical request SHA256 binds event identity and exact original sample. Unknown/case-folded/duplicate fields, invalid authority labels, duplicate series and incorrect counter provenance rejected. Exact original is retained encrypted; VictoriaMetrics float64 is a separate retryable projection."}
    schemas["SentinelSampleReceipt"] = obj({"event_id": uuid, "sha256": digest, "state": {"const": "accepted"}, "receipt_id": uuid, "received_at": clock})

    def param(name, location="path", schema=uuid):
        return {"name": name, "in": location, "required": True, "schema": schema}

    def operation(name, description, result, parameters, body=None, auth="session", status="200"):
        op = {"operationId": name, "description": description, "parameters": parameters, "security": [{auth: []}], "responses": {status: {"description": "Verified result for this scope only", "content": {"application/json": {"schema": result}}}}}
        if auth.startswith("sentinel"):
            op["servers"] = [{"url": "https://{sentinelHost}:{sentinelPort}", "description": "Direct native TLS origin configured independently of the operator API", "variables": {"sentinelHost": {"default": "localhost"}, "sentinelPort": {"default": "9443"}}}]
        if body is not None:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": body}}}
        for code in ["400", "401", "403", "404", "409", "412", "422", "503"]:
            op["responses"][code] = {"description": "Bounded input, current authority, conflict, capacity, durability or recovery fence rejected; a transport failure does not establish rollback", "content": {"application/json": {"schema": ref("Problem")}}}
        return op

    ws = [param("ws")]
    csrf = [param("X-CSRF-Token", "header", string(256))]
    idem = [param("Idempotency-Key", "header", {"type": "string", "minLength": 1, "maxLength": 128})]
    root = "/api/v1/workspaces/{ws}/sentinel"
    paths[root] = {"get": operation("sentinelList", "Current session/site-scoped bounded native agent/proposal inventory. No token, key or hidden original issuance material. Enabled does not prove health, coverage or installed qualification.", ref("SentinelSnapshot"), ws)}
    paths[root+"/enrollments"] = {"post": operation("sentinelProposeEnrollment", "Engineer proposes exact existing eligible asset/site/hostname and strict managed config. Idempotent proposal retry returns current retained state; does not issue a credential.", ref("SentinelEnrollment"), ws+csrf+idem, ref("SentinelEnrollmentProposal"), status="201")}
    paths[root+"/enrollments/{id}/approve"] = {"post": operation("sentinelApproveEnrollment", "Different current lead/admin approves exact retained request and issues15-minute one-use token. Plaintext is returned once; repeated approval never re-exposes it. Securely provision outside browser persistence.", ref("SentinelEnrollmentApproval"), ws+[param("id")]+csrf, obj({}))}
    agentpath = root+"/agents/{id}"
    paths[agentpath] = {"get": operation("sentinelAgentDetail", "Current authorized native authority and up to32 configuration records. Applied revision is an endpoint report.", obj({"agent": ref("SentinelAgent"), "configurations": array(ref("SentinelConfiguration"), 32)}), ws+[param("id")])}
    paths[agentpath+"/revoke"] = {"post": operation("sentinelRevokeAgent", "Configure-authorized operator revokes native agent and source; retained evidence preserved. No remote destructive operation.", ref("SentinelAgent"), ws+[param("id")]+csrf, obj({"reason": {**string(4000), "minLength": 1}}))}
    paths[agentpath+"/configurations"] = {"post": operation("sentinelProposeConfiguration", "Engineer proposes a strictly newer revision. Idempotency binds exact body; up to32 retained configurations per agent; no local trust/queue override.", ref("SentinelConfiguration"), ws+[param("id")]+csrf+idem, ref("SentinelConfigurationProposal"), status="201")}
    paths[agentpath+"/configurations/{revision}/approve"] = {"post": operation("sentinelApproveConfiguration", "Different current lead/admin approves retained exact configuration and advances desired revision. Endpoint application remains distinct and pending.", ref("SentinelConfiguration"), ws+[param("id"), param("revision", schema=revision)]+csrf, obj({}))}
    direct = "/api/v1/sentinel/{ws}"
    paths[direct+"/enroll"] = {"post": operation("sentinelEnroll", "Direct TLS proof-of-possession CSR enrollment, scoped one-use token. Ambiguous identical CSR/hostname retry returns original identity/certificate within scope/expiry; never issues a second agent. No proxy identity trust or plaintext enrollment.", ref("SentinelEnrollmentResponse"), ws, ref("SentinelEnrollmentRequest"), auth="sentinelEnrollmentBearer")}
    native = direct+"/agents/{id}"
    params = ws+[param("id")]
    paths[native+"/heartbeat"] = {"post": operation("sentinelHeartbeat", "Verified mTLS/current DB authority, stable producer binding and bounded queue/config report. Contact does not establish monitoring coverage.", ref("SentinelHeartbeatResponse"), params, ref("SentinelHeartbeat"), auth="sentinelMTLS")}
    paths[native+"/samples"] = {"post": operation("sentinelAcceptSample", "Exact original encrypted file and directory fsync, then committed PostgreSQL receipt/audit before accepted acknowledgment. Matching event/hash returns original receipt; conflicting provenance rejected. VictoriaMetrics unavailable does not erase acceptance; projection retries under current authority.", ref("SentinelSampleReceipt"), params, ref("SentinelSampleRequest"), auth="sentinelMTLS")}
    paths[native+"/logs"] = {"post":operation("sentinelAcceptLogs","Current mTLS/source/config scope checked at receipt staging and after encrypted original fsync before receipt commit. Retained approved revisions allow restart replay. Only per-item accepted/indexed states acknowledge durable originals; indexing is asynchronous. Source disable/revoke retains queued data and originals; no native bearer rotation.",ref("SentinelLogReceipts"),params,ref("SentinelLogBatch"),auth="sentinelMTLS",status="202")}
    paths[native+"/logs"]["post"]["responses"]["207"] = {"description":"Partial/ambiguous items retained locally; inspect every receipt", "content":{"application/json":{"schema":ref("SentinelLogReceipts")}}}
    paths[native+"/logs"]["post"]["responses"]["415"] = {"description":"Unsupported content encoding; gzip is rejected"}
    paths[native+"/configuration"] = {"get": operation("sentinelConfiguration", "Verified mTLS returns exact approved desired collector configuration; endpoint trust/storage remain locally provisioned.", ref("SentinelManagedConfiguration"), params, auth="sentinelMTLS")}
    paths[native+"/configuration/ack"] = {"post": operation("sentinelConfigurationAck", "Record exact desired revision/hash reported applied. Echo exact acknowledgment only after transaction; not independent validation of execution or recovery.", ref("SentinelConfigurationAck"), params, ref("SentinelConfigurationAck"), auth="sentinelMTLS")}
