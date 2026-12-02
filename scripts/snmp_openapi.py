"""Governed SNMP plan/approve/run workflow API for read-only LLDP neighbor evidence.

Secrets never appear in this contract: credential material is provisioned
operationally (NOC_SNMP_CREDENTIALS[_FILE]) and only a credential reference and
its public kind are exchanged or stored. Remote neighbor rows are admitted only
as ordinary topology.Batch records through the governed pipeline.
"""


def add_snmp_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    text = lambda maximum: {"type": "string", "minLength": 1, "maxLength": maximum}
    integer = lambda low, high: {"type": "integer", "minimum": low, "maximum": high}
    array = lambda schema, maximum, minimum=0: {"type": "array", "minItems": minimum, "maxItems": maximum, "items": schema}
    obj = lambda properties, required=None, extra=False: {"type": "object", "additionalProperties": extra, "required": list(properties) if required is None else required, "properties": properties}

    schemas["SnmpConfig"] = {
        **obj({
            "schema_version": {"const": 1},
            "tables": {**array({"enum": ["lldp", "arp", "fdb"]}, 3, 1), "uniqueItems": True,
                       "description": "Immutable fact families for the plan; absent means single-table lldp. Proposals state the set explicitly."},
            "targets": {**array(text(64), 4, 1), "uniqueItems": True,
                        "description": "Literal IP:port endpoints with explicit ports. New proposals and new runs containing LLDP require exactly one target for the approved observer; historical multi-target records remain readable. Endpoint-only ARP/FDB plans retain up to four targets."},
            "credential_ref": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$"},
            "credential_revision": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$", "description": "Non-secret startup profile revision. Required for new proposals/approval/execution; absent only in retained historical plans, which remain readable/revocable."},
            "connector_id": uuid,
            "profile_hash": digest,
            "timeout_ms": integer(100, 5000),
            "retries": integer(0, 1),
            "budget_seconds": {**integer(1, 60), "description": "One wall deadline for the entire collection across all agents, families, walks, current-authority checks and retries. Per-request and per-walk limits cannot extend it."},
            "max_rows": integer(1, 100),
            "max_response_bytes": integer(512, 65535),
        }),
        "description": "Exact workspace/site/target credential grants and credential_revision must remain current at proposal, approval, start, every datagram and publication. Legacy profiles without grants are disabled; old revision-less plans remain readable/revocable but cannot execute. Read-only LLDP/ARP/FDB collection. Targets are literal IP:port endpoints with required explicit ports; hostnames, zones, IPv4-mapped IPv6, unspecified, multicast and duplicates are rejected. LLDP proposals/runs require one target per approved observer until separate per-target observer bindings exist; historical multi-target plans remain readable but new neighbor runs return snmp_observer_binding_required before creating a run. Endpoint-only plans retain up to four agents. The credential_ref names an operator-provisioned NOC_SNMP_CREDENTIALS profile; secret material is never accepted here. connector_id/profile_hash pin the governed topology destination whose LocalChassis identifies the observer. One collection deadline spans all agents/families/walks and retries; current plan/run authority is checked before every datagram, including v3 discovery/retries, and again before publication. Cancellation interrupts active reads. max_rows bounds retained contract-valid rows overall and max_response_bytes bounds each response; the retained result states rows_expected/rows_acquired/rows_published and explicit truncation when cut. Only GET/GETNEXT/GETBULK are issued; SET/write PDUs are refused in both directions.",
    }
    schemas["SnmpConfig"]["required"].remove("credential_revision")
    schemas["SnmpProposal"] = obj({"name": text(128), "site": text(128), "reason": text(512), "validity_minutes": integer(1, 1440), "config": {"allOf": [ref("SnmpConfig"), {"required": ["credential_revision"]}]}})
    schemas["SnmpReason"] = obj({"reason": text(512)})
    plan = {
        "id": uuid, "workspace_id": uuid, "version": integer(1, 9223372036854775807),
        "schema_version": {"const": 1}, "record_type": {"const": "snmp_plan"},
        "name": text(128), "site": text(128), "reason": text(512), "config": ref("SnmpConfig"),
        "config_hash": digest, "target_count": integer(1, 4),
        "credential_kind": {"enum": ["v2c", "v3-authPriv"]},
        "credential_ref": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$"},
        "profile_hash": digest, "connector_id": uuid,
        "requested_by": uuid, "requested_at": clock,
        "state": {"enum": ["proposed", "approved", "revoked"]},
        "created_at": clock, "updated_at": clock,
        "approved_by": uuid, "approved_at": clock, "expires_at": clock,
        "review_reason": text(512), "revoked_by": uuid, "revoked_at": clock,
        "revoke_reason": text(512), "active_run_id": uuid, "latest_run_id": uuid,
    }
    required_plan = [name for name in plan if name not in {"approved_by", "approved_at", "expires_at", "review_reason", "revoked_by", "revoked_at", "revoke_reason", "active_run_id", "latest_run_id"}]
    schemas["SnmpPlan"] = {**obj(plan, required_plan, True),
        "description": "Secret-free authority record. Config/name/reason/validity/target_count and the credential reference, connector and profile hash are immutable; changed scope requires a new plan. A different current lead/admin approves; approval sets expires_at within 1–1440 minutes and separation from requested_by is enforced. Revoked authority cannot be revived and blocks new runs. 50 retained plans per workspace; no purge operation."}
    schemas["SnmpAgentEvidence"] = obj({
        "agent": text(64), "state": {"enum": ["collected", "failed"]},
        "rows": integer(0, 100), "truncated": {"type": "boolean"}, "error": text(256),
    }, ["agent", "state", "rows", "truncated"])
    schemas["SnmpBatchReceipt"] = {**obj({"id": uuid, "receipt": digest, "profile_hash": digest, "connector_id": uuid}),
        "description": "The ordinary topology.Batch admission receipt: profile-hash and binding verified through the governed pipeline with idempotent retention and topology generation publication. No invented links or health."}
    schemas["SnmpResult"] = {
        **obj({
            "state": {"enum": ["completed", "completed_truncated", "authorization_changed", "failed"]},
            "started_at": clock, "completed_at": clock,
            "rows_expected": integer(0, 100), "rows_acquired": integer(0, 100), "rows_published": integer(0, 100),
            "endpoint_rows": integer(0, 100),
            "truncation_reason": {"const": "max_rows"},
            "agents": array(ref("SnmpAgentEvidence"), 4, 1),
            "batch": ref("SnmpBatchReceipt"),
        }, ["state", "started_at", "completed_at", "rows_expected", "rows_acquired", "rows_published", "endpoint_rows", "agents"]),
        "description": "Actual outcome only: rows_acquired equals the sum of agent rows; completed publishes every acquired row, completed_truncated publishes max_rows rows with truncation_reason=max_rows, and failed/authorization_changed publish zero rows and carry no batch. endpoint_rows counts retained endpoint binding rows; the topology batch is present exactly when rows_published exceeds endpoint_rows. Partial agent failures are preserved. No absence, health or coverage claims."}
    schemas["SnmpEndpointObservation"] = {**obj({
        "id": uuid, "workspace_id": uuid, "version": {**integer(1, 9223372036854775807), "const": 1},
        "schema_version": {"const": 1}, "record_type": {"const": "snmp_endpoint_observation"},
        "run_id": uuid, "plan_id": uuid, "connector_id": uuid, "site": text(128), "observed_at": clock,
        "table_source": {"enum": ["arp", "fdb"]}, "source_row_id": text(128),
        "agent": {**text(64), "description": "Reporting agent target whose table namespace binds if_index."},
        "if_index": integer(1, 2147483647), "if_name": {"type": ["string", "null"], "maxLength": 255},
        "network_address": {"type": ["string", "null"], "maxLength": 45},
        "phys_address": {"type": "string", "pattern": "^[0-9a-f]{2}(:[0-9a-f]{2}){5}$"},
        "config_hash": digest, "profile_hash": digest,
    }),
        "description": "One timestamped, interface-bound ARP or FDB endpoint observation exactly as reported by the device, with source-row provenance (plan/run/config/profile hashes). Rows are never aggregated or merged: the same address behind several interfaces stays several rows, preserving multi-interface ambiguity. Stale rows cannot establish live presence."}
    schemas["SnmpEndpointList"] = {**obj({
        "workspace_id": uuid, "run_id": uuid, "items": array(ref("SnmpEndpointObservation"), 100),
        "limit": {**integer(1, 100), "const": 100}, "limitations": text(512),
    }),
        "description": "Immutable endpoint evidence for one run, optionally bounded by freshness: absent rows cannot establish absence of an endpoint and stale rows cannot establish live presence."}
    schemas["SnmpEndpointCandidateEvidence"] = obj({
        "table_source": {"enum": ["arp", "fdb"]}, "source_row_id": text(128), "agent": text(64),
        "observed_at": clock, "run_id": uuid, "plan_id": uuid, "connector_id": uuid,
    })
    schemas["SnmpEndpointCandidate"] = {**obj({
        "source_id": text(128), "physical": {"type": "string", "pattern": "^[0-9a-f]{2}(:[0-9a-f]{2}){5}$"},
        "agent": text(64), "table_sources": array({"enum": ["arp", "fdb"]}, 2, 1),
        "network_addresses": array(text(45), 100),
        "if_index": integer(1, 2147483647), "if_name": {"type": ["string", "null"], "maxLength": 255},
        "observed_at": clock, "oldest_evidence_at": clock,
        "presence": {"enum": ["recent", "stale"]}, "ambiguity_group": {"type": "string", "pattern": "^[0-9a-f]{2}(:[0-9a-f]{2}){5}$"},
        "evidence": array(ref("SnmpEndpointCandidateEvidence"), 100),
    }, ["source_id", "physical", "agent", "table_sources", "network_addresses", "if_index", "if_name", "observed_at", "oldest_evidence_at", "presence", "ambiguity_group", "evidence"]),
        "description": "One identity binding reconciled from approved ARP/FDB observations: the physical address on one interface binding of one reporting agent, with joined identity-pair addresses and per-row evidence clocks carried verbatim. Rows that differ never merge; a shared physical address stays an explicit ambiguity group across interfaces and agents. presence is recent only when the freshest joined evidence lies inside the requested freshness window at the server clock; stale entries can never establish live presence."}
    schemas["SnmpEndpointCandidateList"] = {**obj({
        "workspace_id": uuid, "items": array(ref("SnmpEndpointCandidate"), 100),
        "limit": {**integer(1, 100), "const": 100}, "fresh_seconds": integer(1, 86400), "limitations": text(512),
    }),
        "description": "Identity candidates reconciled over the workspace's retained endpoint observations. Candidates are identity evidence only: absence of candidates cannot establish absence of endpoints, and nothing here adopts inventory."}
    schemas["SnmpEndpointGroupBinding"] = obj({
        "source_id": text(128), "agent": text(64), "if_index": integer(1, 2147483647),
        "if_name": {"type": [ "string", "null"], "maxLength": 255},
        "table_sources": array({"enum": [ "arp", "fdb"]}, 2, 1),
        "network_addresses": array(text(45), 100),
        "observed_at": clock, "oldest_evidence_at": clock,
        "presence": {"enum": [ "recent", "stale"]},
    })
    schemas["SnmpEndpointGroup"] = {**obj({
        "group_id": text(128), "physical": {"type": "string", "pattern": "^[0-9a-f]{2}(:[0-9a-f]{2}){5}$"},
        "network_addresses": array(text(45), 100), "table_sources": array({"enum": [ "arp", "fdb"]}, 2, 1),
        "bindings": array(ref("SnmpEndpointGroupBinding"), 100),
        "observed_at": clock, "oldest_evidence_at": clock,
        "presence": {"enum": [ "recent", "stale"]},
        "binding_count": integer(1, 100), "agent_count": integer(1, 100),
    }, ["group_id", "physical", "network_addresses", "table_sources", "bindings", "observed_at", "oldest_evidence_at", "presence", "binding_count", "agent_count"]),
        "description": "One physical endpoint identity aggregated across its interface bindings: the union of identity-pair addresses and evidence sources, every binding with per-binding presence and verbatim clocks, and conservative group presence - recent only when at least one member binding is recent inside the requested freshness window. A group of only stale bindings is stale and can never establish live presence; groups are evidence views, never adopted inventory."}
    schemas["SnmpEndpointGroupList"] = {**obj({
        "workspace_id": uuid, "items": array(ref("SnmpEndpointGroup"), 100),
        "limit": {**integer(1, 100), "const": 100}, "fresh_seconds": integer(1, 86400), "limitations": text(512),
    }),
        "description": "Identity groups aggregated over the workspace's retained endpoint observations. Absence of groups cannot establish absence of endpoints, and nothing here adopts inventory."}
    run = {
        "id": uuid, "workspace_id": uuid, "version": integer(1, 9223372036854775807),
        "schema_version": {"const": 1}, "record_type": {"const": "snmp_run"},
        "plan_id": uuid, "site": text(128), "config_hash": digest,
        "connector_id": uuid, "profile_hash": digest, "plan_version": integer(1, 9223372036854775807),
        "requested_by": uuid, "actor": text(128), "reason": text(512),
        "requested_at": clock, "lease_until": clock,
        "state": {"enum": ["running", "completed", "completed_truncated", "authorization_changed", "failed"]},
        "completed_at": clock, "result": ref("SnmpResult"),
    }
    schemas["SnmpRun"] = {**obj(run, [name for name in run if name not in {"completed_at", "result"}], True),
        "description": "One active bounded run per plan with a retained 60-second lease. Authority (state, expiry, version, connector/profile, binding, lease) is rechecked at start and before admission; mid-run revocation becomes authorization_changed with zero publication. Completed evidence is immutable; 100 retained runs per plan. Same Idempotency-Key returns the original retained run without recollecting."}
    schemas["SnmpCredential"] = {**obj({"credential_ref": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$"}, "credential_kind": {"enum": ["v2c", "v3-authPriv"]}, "credential_revision": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,31}$"}}),
        "description": "Provisioned reference and public kind only. Secret material is never returned."}
    schemas["SnmpCredentialList"] = obj({"credentials": array(ref("SnmpCredential"), 16)})
    schemas["SnmpPlanList"] = obj({"workspace_id": uuid, "items": array(ref("SnmpPlan"), 50), "limit": {"const": 50}, "limitations": text(512)})
    schemas["SnmpPlanDetail"] = obj({"plan": ref("SnmpPlan"), "runs": array(ref("SnmpRun"), 100)})

    response = lambda description, schema: {"description": description, "content": {"application/json": {"schema": schema}}}
    param = lambda name, location, schema: {"name": name, "in": location, "required": True, "schema": schema}
    workspace = [param("ws", "path", uuid)]
    identity = [*workspace, param("id", "path", uuid)]
    csrf = param("X-CSRF-Token", "header", text(256))
    key = param("Idempotency-Key", "header", text(128))
    version = param("If-Match", "header", {"type": "string", "pattern": "^[1-9][0-9]*$"})

    def operation(name, description, parameters, schema, request=None, status="200"):
        result = {"operationId": name, "security": [{"session": []}], "description": description, "parameters": parameters,
                  "responses": {status: response("Scoped retained result", ref(schema)), **{str(code): response(message, ref("Problem")) for code, message in [
                      (400, "Invalid bounded plan, config or reason"), (401, "Authentication required"), (403, "Role/origin/CSRF or self-approval denial"),
                      (404, "Unavailable under current workspace/site/audience authority"), (409, "Changed idempotency content"),
                      (412, "Current version, approval, expiry, connector, binding or lease conflict"), (422, "Retained plan/run capacity full; prior evidence preserved"),
                      (500, "Dependency failure; inspect retained state before repeating a collection"), (503, "Installation recovery quarantine or inactive workspace"),
                  ]}}}
        if request:
            result["requestBody"] = {"required": True, "content": {"application/json": {"schema": ref(request)}}}
        return result

    base = "/api/v1/workspaces/{ws}/snmp"
    paths[base + "/credentials"] = {"get": operation("snmpCredentials", "List at most 16 credential references, public kinds and revision pins with an explicit grant for a currently readable site in this workspace. Current membership is rechecked in the transaction; disabled/foreign-site/foreign-workspace references and target grants are not returned. Secrets are never returned; requests never carry them.", workspace, "SnmpCredentialList")}
    paths[base + "/plans"] = {
        "get": operation("snmpPlans", "List at most 50 current-authority visible retained plans; no network work.", workspace, "SnmpPlanList"),
        "post": operation("proposeSnmpPlan", "Current engineer authority for the exact site. Immutable finite targets, credential reference, destination profile, budgets and validity. Idempotent same-body/key proposal; changed content conflicts. No packets sent.", [*workspace, csrf, key], "SnmpPlan", "SnmpProposal", "201"),
    }
    paths[base + "/plans/{id}"] = {"get": operation("snmpPlanDetail", "Current read authority; immutable plan plus at most 100 retained scoped runs, newest first. No network work.", identity, "SnmpPlanDetail")}
    paths[base + "/plans/{id}/approve"] = {"post": operation("approveSnmpPlan", "A different current lead/admin approves the original proposer's still-authorized plan with an explicit review reason; exact If-Match required. Sets expires_at from validity_minutes. No packets sent.", [*identity, csrf, version], "SnmpPlan", "SnmpReason")}
    paths[base + "/plans/{id}/revoke"] = {"post": operation("revokeSnmpPlan", "Current lead/admin revokes the plan; exact If-Match and reason required. Blocks new runs and suppresses admission of an in-flight run. Revoked authority cannot be revived.", [*identity, csrf, version], "SnmpPlan", "SnmpReason")}
    paths[base + "/plans/{id}/runs"] = {"post": operation("runSnmpPlan", "Current engineer authority starts a synchronous bounded read-only collection under independent current approval. Required exact plan version, reason and Idempotency-Key; same body/key returns the original retained run without recollecting. Rows are admitted only as ordinary topology.Batch records through the governed pipeline with profile-hash and binding verification and idempotent receipts.", [*identity, csrf, key, version], "SnmpRun", "SnmpReason")}
    paths[base + "/runs/{id}"] = {"get": operation("snmpRunEvidence", "Current read authority returns immutable retained evidence: per-agent outcomes, exact publication accounting and the topology batch receipt. No network work.", identity, "SnmpRun")}
    paths[base + "/runs/{id}/endpoints"] = {"get": operation("getSnmpRunEndpoints", "Current read authority returns the immutable timestamped ARP/FDB endpoint observations of one run with interface bindings and provenance; the optional fresh_seconds query bounds the observation window. Stale rows cannot establish live presence and absence of rows cannot establish absence of endpoints. No network work.", [*identity, {"name": "fresh_seconds", "in": "query", "required": False, "schema": integer(1, 86400)}], "SnmpEndpointList")}
    paths[base + "/endpoint-candidates"] = {"get": operation("getSnmpEndpointCandidates", "Current read authority reconciles the workspace's retained ARP/FDB endpoint observations into identity candidates with aging and preserved multi-interface ambiguity; bindings join only within one agent's table namespace and a shared physical address stays an explicit ambiguity group. fresh_seconds (default 86400) classifies presence: stale entries cannot establish live presence and absence of candidates cannot establish absence of endpoints. No network work.", [*workspace, {"name": "fresh_seconds", "in": "query", "required": False, "schema": integer(1, 86400)}], "SnmpEndpointCandidateList")}
    paths[base + "/endpoint-groups"] = {"get": operation("getSnmpEndpointGroups", "Current read authority aggregates the reconciled identity candidates by physical endpoint identity: one item per ambiguity group with every interface binding, per-binding presence and verbatim evidence clocks. Group presence is conservative - recent only when at least one member binding is recent inside the requested freshness window (default 86400 seconds). A group of only stale bindings is stale and can never establish live presence; absence of groups cannot establish absence of endpoints; groups never adopt inventory. No network work.", [*workspace, {"name": "fresh_seconds", "in": "query", "required": False, "schema": integer(1, 86400)}], "SnmpEndpointGroupList")}
