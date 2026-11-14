"""Implemented finite discovery API; no planned topology/SNMP endpoints."""


def add_discovery_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    text = lambda maximum: {"type": "string", "minLength": 1, "maxLength": maximum}
    integer = lambda low, high: {"type": "integer", "minimum": low, "maximum": high}
    array = lambda schema, maximum, minimum=0: {"type": "array", "minItems": minimum, "maxItems": maximum, "items": schema}
    obj = lambda properties, required=None, extra=False: {"type": "object", "additionalProperties": extra, "required": list(properties) if required is None else required, "properties": properties}
    config = {
        "schema_version": {"const": 1},
        "targets": array(text(64), 4, 1),
        "exclusions": {**array(text(64), 16), "default": []},
        "ports": {**array(integer(1, 65535), 8), "uniqueItems": True, "default": []},
        "icmp": {"type": "boolean", "default": False},
        "reverse_dns": {"type": "boolean", "default": False},
        "timeout_ms": integer(100, 1000), "concurrency": integer(1, 8),
        "budget_seconds": integer(1, 30), "probes_per_second": integer(1, 64),
    }
    schemas["DiscoveryConfig"] = {
        **obj(config, ["schema_version", "targets", "timeout_ms", "concurrency", "budget_seconds", "probes_per_second"]),
        "description": "Literal IPs or canonical CIDRs only. Each range and the complete target union contain at most 64 addresses before exclusions. Up to 16 literal/CIDR exclusions are applied before scheduling; at least one address remains. Hostnames, zones, IPv4-mapped IPv6, unspecified, multicast, link-local and 255.255.255.255 are rejected. At least one TCP port or icmp=true is required. One shared, cancellable start limiter covers TCP, ICMP and optional PTR lookups; idle time cannot accumulate a burst. PTR uses the installation's configured resolver. IPv4 raw ICMP requires installed privilege; IPv6 ICMP reports capability_unavailable.",
        "anyOf": [{"required": ["icmp"], "properties": {"icmp": {"const": True}}}, {"required": ["ports"], "properties": {"ports": {"minItems": 1}}}],
    }
    schemas["DiscoveryProposal"] = obj({"name": text(128), "site": text(128), "reason": text(4000), "validity_minutes": integer(1, 1440), "config": ref("DiscoveryConfig")})
    schemas["DiscoveryReason"] = obj({"reason": text(4000)})
    plan = {
        "id": uuid, "workspace_id": uuid, "version": integer(1, 9223372036854775807),
        "schema_version": {"const": 1}, "record_type": {"const": "discovery_plan"},
        "name": text(128), "site": text(128), "reason": text(4000), "config": ref("DiscoveryConfig"),
        "config_hash": digest, "target_count": integer(1, 64),
        "resolved_targets": {**array(text(64), 64, 1), "uniqueItems": True},
        "validity_minutes": integer(1, 1440), "requested_by": uuid,
        "state": {"enum": ["proposed", "approved", "revoked"]},
        "created_at": clock, "updated_at": clock,
        "approved_by": uuid, "approved_at": clock, "expires_at": clock,
        "connector_id": uuid, "active_run_id": uuid, "latest_run_id": uuid,
        "revoked_by": uuid, "revoked_at": clock, "review_reason": text(4000),
    }
    required_plan = [name for name in plan if name not in {"approved_by", "approved_at", "expires_at", "connector_id", "active_run_id", "latest_run_id", "revoked_by", "revoked_at", "review_reason"}]
    schemas["DiscoveryPlan"] = {**obj(plan, required_plan, True), "description": "Scope/configuration/hash/resolved targets and original proposer are immutable. A different current lead/admin approves; approval creates a native_discovery connector. Changed scope requires a new plan. Revoked authority cannot be revived. 50 retained plans per workspace; no purge operation."}
    network_states = ["refused", "timeout", "unreachable", "error", "cancelled"]
    schemas["DiscoveryProbe"] = {"oneOf": [
        obj({"protocol": {"const": "tcp"}, "port": integer(1, 65535), "state": {"enum": ["connected", *network_states]}, "elapsed_us": integer(0, 60000000)}),
        obj({"protocol": {"const": "icmp"}, "state": {"enum": ["echo_reply", "capability_unavailable", *network_states]}, "elapsed_us": integer(0, 60000000)}),
    ]}
    schemas["DiscoveryObservation"] = {**obj({
        "address": text(64), "observed_at": clock, "reachable": {"type": "boolean"},
        "names": array(text(256), 4), "dns_state": {"enum": ["not_requested", "observed", "unavailable"]},
        "probes": array(ref("DiscoveryProbe"), 9, 1),
    }), "description": "Actual first probe start clock and explicit per-port/protocol outcomes. Only connected/echo_reply means provisional reachability. Names are untrusted PTR enrichment. No absence, health, hardware identity or coverage inference."}
    outcomes = ["completed", "interrupted", "authorization_changed", "failed"]
    schemas["DiscoveryResult"] = obj({"started_at": clock, "completed_at": clock, "state": {"enum": outcomes}, "expected": integer(1, 64), "observed": integer(0, 64), "observations": array(ref("DiscoveryObservation"), 64)})
    run = {
        "id": uuid, "workspace_id": uuid, "version": integer(1, 9223372036854775807), "schema_version": {"const": 1},
        "plan_id": uuid, "site": text(128), "config": ref("DiscoveryConfig"), "config_hash": digest,
        "connector_id": uuid, "requested_by": uuid, "reason": text(4000), "state": {"enum": ["running", *outcomes]},
        "lease_until": clock, "generation": {"const": 1}, "snapshot_id": uuid,
        "plan_version": integer(1, 9223372036854775807), "created_at": clock, "updated_at": clock,
        "completed_at": clock, "result": ref("DiscoveryResult"),
        "inventory_state": {"enum": ["not_published", "review_required"]},
        "positive_observations": integer(0, 64), "inventory_semantics": {"const": "positive_address_observations_only; no absence inference"},
        "visibility": {"const": "interrupted_unverified"},
    }
    schemas["DiscoveryRun"] = {**obj(run, [name for name in run if name not in {"completed_at", "result", "inventory_state", "positive_observations", "inventory_semantics", "visibility"}], True),
        "description": "One active bounded run per workspace; retained 40-second lease and up to 30 seconds network work. Current authority/config/site/expiry/version/connector/lease are checked before every probe. Browser cancellation never resumes network work; result retention has a separate five-second commit budget. Host termination may leave interrupted_unverified state. Completed evidence cannot be rewritten or deleted. Up to 100 retained runs per plan. Only completed/still-authorized runs publish positive inventory; carried candidates preserve original clocks/snapshots and do not imply absence. Asset adoption uses separate existing inventory review."}
    schemas["DiscoveryPlanList"] = obj({"workspace_id": uuid, "items": array(ref("DiscoveryPlan"), 50), "limit": {"const": 50}, "limitations": text(512)})
    schemas["DiscoveryPlanDetail"] = obj({"plan": ref("DiscoveryPlan"), "runs": array(ref("DiscoveryRun"), 100)})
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
                      (400, "Invalid bounded plan or reason"), (401, "Authentication required"), (403, "Role/origin/CSRF or self-approval denial"),
                      (404, "Unavailable under current workspace/site/audience authority"), (409, "Changed idempotency content"),
                      (412, "Current version, approval, expiry, connector or lease conflict"), (422, "Retained plan/run capacity full; prior evidence preserved"),
                      (500, "Dependency failure; inspect retained state before repeating a scan"), (503, "Installation recovery quarantine or inactive workspace"),
                  ]}}}
        if request:
            result["requestBody"] = {"required": True, "content": {"application/json": {"schema": ref(request)}}}
        return result

    base = "/api/v1/workspaces/{ws}/discovery"
    paths[base + "/plans"] = {
        "get": operation("discoveryPlans", "List at most 50 current-authority visible retained plans; no network work.", workspace, "DiscoveryPlanList"),
        "post": operation("proposeDiscoveryPlan", "Current engineer authority for the exact site. Immutable finite scope, reason and validity. Idempotent same-body/key proposal; changed content conflicts. No probes or adoption.", [*workspace, csrf, key], "DiscoveryPlan", "DiscoveryProposal", "201"),
    }
    paths[base + "/plans/{id}"] = {"get": operation("discoveryPlanDetail", "Current read authority; immutable plan plus at most 100 retained scoped runs, newest first. No network work.", identity, "DiscoveryPlanDetail")}
    paths[base + "/plans/{id}/approve"] = {"post": operation("approveDiscoveryPlan", "A different current lead/admin approves the original proposer's still-authorized site/scope. Creates the native_discovery connector and expiry; exact If-Match and reason required.", [*identity, csrf, version], "DiscoveryPlan", "DiscoveryReason")}
    paths[base + "/plans/{id}/revoke"] = {"post": operation("revokeDiscoveryPlan", "Current lead/admin revokes the plan; exact If-Match and reason required. Prevents further starts; already sent packets are not undone. Revoked authority cannot be revived.", [*identity, csrf, version], "DiscoveryPlan", "DiscoveryReason")}
    paths[base + "/plans/{id}/runs"] = {"post": operation("runDiscoveryPlan", "Current engineer authority starts synchronous bounded real probes under independent current approval. Required exact plan version, reason and key. Same body/key returns the original retained run without rescanning, even after version advance; current scope still applies. Unknown/lost response requires retained-state review. Only completed authorized positive observations publish candidates; silence preserves old clocks/assets and never means absence.", [*identity, csrf, key, version], "DiscoveryRun", "DiscoveryReason")}
    paths[base + "/runs/{id}"] = {"get": operation("discoveryRunEvidence", "Current read authority returns immutable retained evidence. Running records past lease expiry expose visibility=interrupted_unverified rather than claiming completion. No network work.", identity, "DiscoveryRun")}
