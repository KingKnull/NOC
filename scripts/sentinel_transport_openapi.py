"""Optional native transport authentication on the existing Sentinel identity."""


def add_sentinel_transport_api(contract, operation, param):
    schemas, paths = contract["components"]["schemas"], contract["paths"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    mode = {"enum": ["mtls", "token"]}
    revision = {"type": "integer", "minimum": 0, "maximum": 10000}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    reason = {"type": "string", "minLength": 1, "maxLength": 4000, "description": "At most 4000 UTF8 bytes, nonblank, no NUL/CR/LF."}
    contract["components"]["securitySchemes"]["sentinelTransportBearer"] = {
        "type": "http", "scheme": "bearer", "description": "Exactly one Bearer header with a private 64-lowercase-hex token over direct TLS1.3, with no TLS client certificate. Only the current independently approved per-agent token digest grants authority. Exclusive profile: no mTLS fallback. Retained certificate identity/expiry, workspace/source/asset/revocation and receipt commit fences remain mandatory."
    }
    fields = {"id": uuid, "authentication": mode, "token_sha256": {"type": "string", "pattern": "^([a-f0-9]{64})?$", "description": "SHA256 fingerprint only; empty for mTLS."}, "expected_revision": {**revision, "maximum": 9999}, "reason": reason, "state": {"enum": ["proposed", "approved"]}, "proposed_by": uuid, "created_at": clock, "expires_at": clock, "approved_by": uuid, "approved_at": clock}
    schemas["SentinelTransportProposal"] = {"type": "object", "properties": fields, "required": [k for k in fields if k not in ("approved_by", "approved_at")], "additionalProperties": False}
    schemas["SentinelAgent"]["properties"].update(transport_authentication=mode, transport_revision=revision, transport_token_fingerprint={"type": "string", "pattern": "^([a-f0-9]{64})?$"}, transport_proposal=ref("SentinelTransportProposal"))
    schemas["SentinelRenewalActivation"]["properties"]["key_proof"] = {"type": "string", "minLength": 88, "maxLength": 88, "description": "Required exclusively in token mode: canonical standard base64 Ed25519 signature of aether/sentinel-token-activation/v1\\n + workspace\\n + agent\\n + request UUID\\n + previous SHA256\\n + next SHA256\\n. Exactly retained pending/current row, private-key possession and current token required."}
    root = "/api/v1/workspaces/{ws}/sentinel/agents/{id}/transport"
    parameters = [param("ws"), param("id"), param("X-CSRF-Token", "header")]
    write_fields = {k: fields[k] for k in ("authentication", "token_sha256", "expected_revision", "reason")}
    write = {"type": "object", "properties": write_fields, "required": list(write_fields), "additionalProperties": False}
    paths[root] = {"post": operation("sentinelProposeTransport", "Current engineer proposes exclusive token/mTLS policy with exact current transport revision and fingerprint only. Independent review expires in24h. Latest proposal supersedes earlier proposals; cached retries never revive them. No transport authority changes until approval; no secret generation/export. Retired fingerprints cannot be reused;64 retired tokens and10000 proposals per agent bound retained state.", ref("SentinelAgent"), parameters + [param("Idempotency-Key", "header", {"type": "string", "minLength": 1, "maxLength": 128})], write, status="201")}
    paths[root + "/{proposal}/approve"] = {"post": operation("sentinelApproveTransport", "Different current lead/admin approves the latest unexpired proposal with current proposer/scope/revision fences. Atomically retires the old digest, changes exclusive profile, advances transport revision and audits fingerprint/reason. Exact same current approval retry is read-only; stale approvals cannot revive tokens. Queues and capture certificate identity remain intact; local settings must match approved mode.", ref("SentinelAgent"), parameters + [param("proposal")], {"type": "object", "additionalProperties": False})}
    for path, verbs in paths.items():
        if path.startswith("/api/v1/sentinel/{ws}/agents/"):
            for op in verbs.values():
                op["security"] = [{"sentinelMTLS": []}, {"sentinelTransportBearer": []}]
                op["description"] = op["description"].replace("no native bearer rotation", "independently approved per-agent transport rotation").replace("Current mTLS/", "Current approved transport/").replace("Verified mTLS/", "Verified approved transport/").replace("Current unexpired mTLS certificate", "Current approved transport and unexpired retained certificate").replace("Direct TLS with the exact pending new certificate proves new-key possession.", "mTLS with the exact pending certificate, or token TLS plus key_proof, proves new-key possession.")
                op["description"] += " Uses the agent's exclusive approved authentication profile; default mTLS or explicitly approved per-agent HTTPS token. No client certificate in token mode."
    schemas["SentinelLogBatch"]["description"] = schemas["SentinelLogBatch"]["description"].replace("Native source has no bearer credential.", "Native transport tokens are separate from legacy log-source credentials; retained certificate provenance remains mandatory.")
