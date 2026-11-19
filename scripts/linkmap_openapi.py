"""Implemented versioned link-claim API (NET-005 M1, ADR-044)."""


def add_linkmap_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    text = lambda maximum: {"type": "string", "minLength": 1, "maxLength": maximum}
    integer = lambda low, high: {"type": "integer", "minimum": low, "maximum": high}
    array = lambda schema, maximum, minimum=0: {"type": "array", "minItems": minimum, "maxItems": maximum, "items": schema}
    obj = lambda properties, required=None, extra=False: {"type": "object", "additionalProperties": extra, "required": list(properties) if required is None else required, "properties": properties}
    def param(name, location="path", schema=None, required=True):
        return {"name": name, "in": location, "required": required, "schema": schema or {"type": "string"}}
    def response(description, schema=None):
        value = {"description": description}
        if schema is not None:
            value["content"] = {"application/json": {"schema": schema}}
        return value

    endpoint = obj({
        "device": text(128),
        "if_index": {"type": ["integer", "null"], "minimum": 1, "maximum": 2147483647},
        "if_name": {"type": "string", "maxLength": 255},
    }, ["device", "if_index", "if_name"])
    schemas["LinkClaimEndpoint"] = {**endpoint, "description": "One interface endpoint of a claim: a device label plus an interface identity. At least one of if_index or if_name must identify the interface."}
    schemas["LinkClaimProposal"] = obj({
        "kind": {"enum": ["cable", "circuit"]},
        "name": text(128), "provider": {"type": "string", "maxLength": 128},
        "endpoint_a": ref("LinkClaimEndpoint"), "endpoint_b": ref("LinkClaimEndpoint"),
        "source": {"enum": ["manual", "snmp_run", "lldp_observer"]},
        "source_ref": {"type": "string", "maxLength": 128},
        "observed_at": clock, "reason": text(4000),
    }, ["kind", "name", "provider", "endpoint_a", "endpoint_b", "source", "source_ref", "observed_at", "reason"])
    schemas["LinkClaimReason"] = obj({"reason": text(4000)})
    schemas["LinkGraphNode"] = {
        "type": "object",
        "required": ["device", "origins"],
        "properties": {
            "device": {"type": "string"},
            "origins": {"type": "array", "items": {"type": "string", "enum": ["claim", "observed", "vlan"]}},
            "kinds": {"type": "array", "items": {"type": "string"}},
            "ports": {"type": "array", "items": {"type": "string"}},
            "sites": {"type": "array", "items": {"type": "string"}},
        },
    }
    schemas["LinkGraphEdge"] = {
        "type": "object",
        "required": ["edge_id", "origin", "kind", "from_device"],
        "properties": {
            "edge_id": {"type": "string", "description": "Deterministic id scoped to its origin; claim and observed edges never share ids."},
            "origin": {"type": "string", "enum": ["claim", "observed", "vlan"]},
            "kind": {"type": "string"},
            "vlan_id": {"type": "integer", "minimum": 1, "maximum": 4094, "description": "Carried VLAN identifier for vlan_membership edges."},
            "name": {"type": "string"},
            "provider": {"type": "string"},
            "protocol": {"type": "string"},
            "from_device": {"type": "string"},
            "from_if_index": {"type": "integer", "nullable": True},
            "from_if_name": {"type": "string"},
            "to_device": {"type": "string"},
            "to_if_index": {"type": "integer", "nullable": True},
            "to_if_name": {"type": "string"},
            "source": {"type": "string"},
            "source_ref": {"type": "string"},
            "source_row_id": {"type": "string"},
            "profile_id": {"type": "string"},
            "batch_id": {"type": "string"},
            "observer_asset_id": {"type": "string"},
            "connector_id": {"type": "string"},
            "site": {"type": "string"},
            "observed_at": {"type": "string"},
            "conflict": {"type": "boolean", "description": "True when another active claim asserts a different name for the same kind and endpoint identity."},
            "conflicting_ids": {"type": "array", "items": {"type": "string"}},
            "source_ids": {"type": "array", "items": {"type": "string"}},
        },
    }
    schemas["LinkGraphView"] = {
        "type": "object",
        "required": ["workspace_id", "nodes", "edges", "limitations"],
        "properties": {
            "workspace_id": {"type": "string"},
            "device": {"type": "string", "nullable": True},
            "depth": {"type": "integer"},
            "nodes": {"type": "array", "items": {"$ref": "#/components/schemas/LinkGraphNode"}},
            "edges": {"type": "array", "items": {"$ref": "#/components/schemas/LinkGraphEdge"}},
            "node_limit": {"type": "integer"},
            "edge_limit": {"type": "integer"},
            "limitations": {"type": "array", "items": {"type": "string"}},
        },
    }

    schemas["InterfaceEntity"] = {
        "type": "object",
        "description": (
            "One governed interface entity: the name of a single interface endpoint with "
            "mandatory provenance and optimistic versioning. Distinct from link claims "
            "(source assertions) and observed neighbor rows; the surfaces are never merged."
        ),
        "required": ["id", "workspace_id", "record_type", "name", "device", "state", "version"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "interface_entity"},
            "schema_version": {"const": 1},
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "device": {"type": "string", "minLength": 1, "maxLength": 128},
            "if_index": {"type": "integer", "minimum": 1, "maximum": 2147483647, "nullable": True},
            "if_name": {"type": "string", "maxLength": 255},
            "source": {"type": "string", "enum": ["manual", "snmp_run", "lldp_observer"]},
            "source_ref": {"type": "string", "maxLength": 128},
            "observed_at": {"type": "string", "format": "date-time", "description": "Verbatim source clock."},
            "state": {"enum": ["active", "retracted"]},
            "reason": {"type": "string", "maxLength": 4000},
            "version": {"type": "integer", "minimum": 1},
            "conflict": {"type": "boolean", "description": "True when another active entity binds the same interface identity to a different governed name."},
            "conflicting_ids": {"type": "array", "items": {"type": "string"}},
        },
    }
    schemas["InterfaceEntityList"] = {
        "type": "object",
        "required": ["workspace_id", "items", "limitations"],
        "properties": {
            "workspace_id": uuid,
            "items": {"type": "array", "maxItems": 100, "items": {"$ref": "#/components/schemas/InterfaceEntity"}},
            "limit": {"const": 100},
            "limitations": {"type": "string"},
        },
    }
    schemas["InterfaceEntityProposal"] = {
        "type": "object",
        "required": ["name", "device", "source", "observed_at", "reason"],
        "properties": {
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "device": {"type": "string", "minLength": 1, "maxLength": 128},
            "if_index": {"type": "integer", "minimum": 1, "maximum": 2147483647, "nullable": True},
            "if_name": {"type": "string", "maxLength": 255},
            "source": {"type": "string", "enum": ["manual", "snmp_run", "lldp_observer"]},
            "source_ref": {"type": "string", "maxLength": 128},
            "observed_at": {"type": "string", "format": "date-time"},
            "reason": {"type": "string", "minLength": 1, "maxLength": 4000},
        },
    }
    schemas["InterfaceEntityRename"] = {
        "type": "object",
        "required": ["name", "reason"],
        "properties": {
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "reason": {"type": "string", "minLength": 1, "maxLength": 4000},
        },
    }
    schemas["InterfaceEntityReason"] = {
        "type": "object",
        "required": ["reason"],
        "properties": {"reason": {"type": "string", "minLength": 1, "maxLength": 4000}},
    }

    schemas["VlanEntity"] = {
        "type": "object",
        "description": (
            "One governed VLAN membership entity: VLAN <vlan_id> carrying the governed "
            "name <name> on exactly one interface endpoint, with mandatory provenance and "
            "optimistic versioning. Never reuses cable or circuit link-claim kinds; the "
            "entity registry, link claims and observed rows are never merged."
        ),
        "required": ["id", "workspace_id", "record_type", "vlan_id", "name", "device", "state", "version"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "vlan_entity"},
            "schema_version": {"const": 1},
            "vlan_id": {"type": "integer", "minimum": 1, "maximum": 4094},
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "device": {"type": "string", "minLength": 1, "maxLength": 128},
            "if_index": {"type": "integer", "minimum": 1, "maximum": 2147483647, "nullable": True},
            "if_name": {"type": "string", "maxLength": 255},
            "source": {"type": "string", "enum": ["manual", "snmp_run", "lldp_observer"]},
            "source_ref": {"type": "string", "maxLength": 128},
            "observed_at": {"type": "string", "format": "date-time", "description": "Verbatim source clock."},
            "state": {"enum": ["active", "retracted"]},
            "reason": {"type": "string", "maxLength": 4000},
            "version": {"type": "integer", "minimum": 1},
            "conflict": {"type": "boolean", "description": "True when another active entity asserts the same vlan_id under a different governed name."},
            "conflicting_ids": {"type": "array", "items": {"type": "string"}},
        },
    }
    schemas["VlanEntityList"] = {
        "type": "object",
        "required": ["workspace_id", "items", "limitations"],
        "properties": {
            "workspace_id": uuid,
            "items": {"type": "array", "maxItems": 100, "items": {"$ref": "#/components/schemas/VlanEntity"}},
            "limit": {"const": 100},
            "limitations": {"type": "string"},
        },
    }
    schemas["VlanEntityProposal"] = {
        "type": "object",
        "required": ["vlan_id", "name", "device", "source", "observed_at", "reason"],
        "properties": {
            "vlan_id": {"type": "integer", "minimum": 1, "maximum": 4094},
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "device": {"type": "string", "minLength": 1, "maxLength": 128},
            "if_index": {"type": "integer", "minimum": 1, "maximum": 2147483647, "nullable": True},
            "if_name": {"type": "string", "maxLength": 255},
            "source": {"type": "string", "enum": ["manual", "snmp_run", "lldp_observer"]},
            "source_ref": {"type": "string", "maxLength": 128},
            "observed_at": {"type": "string", "format": "date-time"},
            "reason": {"type": "string", "minLength": 1, "maxLength": 4000},
        },
    }
    schemas["VlanEntityRename"] = {
        "type": "object",
        "required": ["name", "reason"],
        "properties": {
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "reason": {"type": "string", "minLength": 1, "maxLength": 4000},
        },
    }
    schemas["VlanEntityReason"] = {
        "type": "object",
        "required": ["reason"],
        "properties": {"reason": {"type": "string", "minLength": 1, "maxLength": 4000}},
    }

    schemas["LinkClaim"] = {
        **obj({
            "id": uuid, "workspace_id": uuid, "version": integer(1, 9223372036854775807),
            "schema_version": {"const": 1}, "record_type": {"const": "link_claim"},
            "kind": {"enum": ["cable", "circuit"]}, "name": text(128),
            "provider": {"type": "string", "maxLength": 128},
            "endpoint_a": ref("LinkClaimEndpoint"), "endpoint_b": ref("LinkClaimEndpoint"),
            "source": {"enum": ["manual", "snmp_run", "lldp_observer"]},
            "source_ref": {"type": "string", "maxLength": 128},
            "observed_at": clock, "reason": text(4000),
            "state": {"enum": ["active", "retracted"]},
            "conflict": {"type": "boolean"},
            "conflicting_ids": array(uuid, 100),
            "created_at": clock, "updated_at": clock,
        }, extra=True),
        "description": "One source assertion that a cable or circuit exists between exactly two interface endpoints, with a verbatim observed_at clock. Claims are never merged or inferred; two active claims of one kind binding the same endpoint to different link names carry conflict=true with each other's ids, and only explicit retraction resolves a disagreement. Absence of claims cannot establish absence of links.",
    }
    schemas["LinkClaimList"] = {
        **obj({
            "workspace_id": uuid, "items": array(ref("LinkClaim"), 100),
            "limit": {"type": "integer", "const": 100}, "limitations": text(512),
        }),
        "description": "Versioned link claims visible to the current read authority with conflict annotation computed over active claims. Conflicts are surfaced, never silently resolved.",
    }

    workspace = [param("ws", "path", uuid)]
    identity = [*workspace, param("id", "path", uuid)]
    csrf = param("X-CSRF-Token", "header", text(256))
    key = param("Idempotency-Key", "header", text(128))
    version = param("If-Match", "header", {"type": "string", "pattern": "^[1-9][0-9]*$"})

    def operation(name, description, parameters, schema, request=None, status="200"):
        result = {"operationId": name, "security": [{"session": []}], "description": description, "parameters": parameters,
                  "responses": {status: response("Scoped retained result", ref(schema)), **{str(code): response(message, ref("Problem")) for code, message in [
                      (400, "Invalid bounded claim or reason"), (401, "Authentication required"), (403, "Role/origin/CSRF denial"),
                      (404, "Unavailable under current workspace authority"), (409, "Changed idempotency content"),
                      (412, "Current version conflict"), (422, "Retained claim capacity full; prior evidence preserved"),
                      (500, "Dependency failure; inspect retained state before repeating"), (503, "Installation recovery quarantine or inactive workspace"),
                  ]}}}
        if request:
            result["requestBody"] = {"required": True, "content": {"application/json": {"schema": ref(request)}}}
        return result

    base = "/api/v1/workspaces/{ws}/link-claims"
    paths[base] = {
        "get": operation("listLinkClaims", "Current read authority lists at most 100 retained link claims (kind/state filters optional) with conflict annotation computed over active claims: disagreeing assertions surface each other and are never merged or silently resolved. Absence of claims cannot establish absence of links. No network work.", [*workspace, param("kind", "query", {"enum": ["cable", "circuit"]}, False), param("state", "query", {"enum": ["active", "retracted"]}, False)], "LinkClaimList"),
        "post": operation("createLinkClaim", "Current engineer authority records one source assertion of a cable or circuit between exactly two distinct interface endpoints with verbatim observed_at and mandatory provenance (manual, or a named run/observer reference). Required reason and Idempotency-Key; same body/key returns the retained claim without re-publishing. Conflicts with existing active claims surface on the response. No discovery or inference.", [*workspace, csrf, key], "LinkClaim", "LinkClaimProposal", "201"),
    }
    paths["/api/v1/workspaces/{ws}/link-graph"] = {
        "get": {
            "operationId": "getLinkGraph",
            "summary": "Scoped link graph over governed claims and observed adjacency",
            "description": (
                "Bounded (depth 1-3, default 2) traversal over governed link claims, "
                "retained neighbor rows from discovery and governed VLAN membership "
                "entities. Claim, observed and vlan edges are never merged: each keeps "
                "its origin, source identifiers and clocks verbatim; "
                "claims stay claims and observations stay observations; disagreement is "
                "represented (conflict + conflicting_ids), never resolved here. Unknown "
                "devices return empty views: absence of edges cannot establish absence of links."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [
                {"name": "device", "in": "query", "required": False, "description": "Device label to focus the traversal; omit for the whole live graph.", "schema": {"type": "string", "maxLength": 255}},
                {"name": "depth", "in": "query", "required": False, "description": "Traversal depth in hops (1-3, default 2).", "schema": {"type": "integer", "minimum": 1, "maximum": 3, "default": 2}},
            ],
            "responses": {
                "200": {"description": "Scoped link graph view.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/LinkGraphView"}}}},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }

    paths["/api/v1/workspaces/{ws}/interface-entities"] = {
        "get": {
            "operationId": "listInterfaceEntities",
            "summary": "Governed interface inventory with conflict annotation",
            "description": (
                "Current read authority lists at most 100 retained interface entities "
                "(state filter optional) with conflict annotation computed over active "
                "entities: the same interface identity bound to different governed names "
                "surfaces each other and is never merged or silently resolved. Absence of "
                "entities cannot establish absence of interfaces. No network work."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [param("state", "query", {"enum": ["active", "retracted"]}, False)],
            "responses": {
                "200": {"description": "Interface entity list.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntityList"}}}},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
        "post": {
            "operationId": "createInterfaceEntity",
            "summary": "Publish one governed interface entity",
            "description": (
                "Current engineer authority records one governed interface entity: the name "
                "of a single interface endpoint (device label plus if_index and/or if_name) "
                "with verbatim observed_at and mandatory provenance (manual, or a named "
                "run/observer reference). Required reason and Idempotency-Key; same body/key "
                "returns the retained entity without re-publishing. Conflicts with existing "
                "active entities surface on the response. No discovery or inference."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*workspace, csrf, key],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntityProposal"}}}},
            "responses": {
                "201": {"description": "Published entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }
    paths["/api/v1/workspaces/{ws}/interface-entities/{id}"] = {
        "get": {
            "operationId": "getInterfaceEntity",
            "summary": "One governed interface entity with conflict annotation",
            "tags": ["network-link-mapping"],
            "parameters": [*identity],
            "responses": {
                "200": {"description": "The retained entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntity"}}}},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "404": {"$ref": "#/components/responses/NotFound"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
        "put": {
            "operationId": "renameInterfaceEntity",
            "summary": "Rename one governed interface entity under exact versioning",
            "description": (
                "Current engineer authority renames one active interface entity with exact "
                "If-Match version and reason. Identity and provenance are immutable; the "
                "governed name changes with a new version. The rename is audited and "
                "conflicts are recomputed at read time."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*identity, csrf, version],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntityRename"}}}},
            "responses": {
                "200": {"description": "The renamed entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "412": {"$ref": "#/components/responses/Conflict"},
                "428": {"$ref": "#/components/responses/PreconditionRequired"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }
    paths["/api/v1/workspaces/{ws}/interface-entities/{id}/retract"] = {
        "post": {
            "operationId": "retractInterfaceEntity",
            "summary": "Retract one governed interface entity",
            "description": (
                "Current engineer authority retracts one active entity with exact If-Match "
                "version and reason. Retraction resolves conflicts the entity took part in; "
                "retracted entities are retained as provenance history and never deleted."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*identity, csrf, version],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntityReason"}}}},
            "responses": {
                "200": {"description": "The retracted entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/InterfaceEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "412": {"$ref": "#/components/responses/Conflict"},
                "428": {"$ref": "#/components/responses/PreconditionRequired"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }

    paths["/api/v1/workspaces/{ws}/vlan-entities"] = {
        "get": {
            "operationId": "listVlanEntities",
            "summary": "Governed VLAN membership inventory with conflict annotation",
            "description": (
                "Current read authority lists at most 100 retained VLAN membership entities "
                "(state and vlan_id filters optional) with conflict annotation computed over "
                "active entities: the same vlan_id governed under different names surfaces "
                "each other and is never merged or silently resolved. Absence of entities "
                "cannot establish absence of VLANs. No network work."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [
                param("state", "query", {"enum": ["active", "retracted"]}, False),
                param("vlan_id", "query", {"type": "integer", "minimum": 1, "maximum": 4094}, False),
            ],
            "responses": {
                "200": {"description": "VLAN entity list.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntityList"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
        "post": {
            "operationId": "createVlanEntity",
            "summary": "Publish one governed VLAN membership entity",
            "description": (
                "Current engineer authority records that one VLAN (vlan_id 1-4094 with a "
                "governed name) is carried on one interface endpoint (device label plus "
                "if_index and/or if_name), with verbatim observed_at and mandatory "
                "provenance (manual, or a named run/observer reference). Required reason and "
                "Idempotency-Key; same body/key returns the retained entity without "
                "re-publishing. Conflicts with existing active entities surface on the "
                "response. No discovery, inference or link-claim reuse."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*workspace, csrf, key],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntityProposal"}}}},
            "responses": {
                "201": {"description": "Published entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }
    paths["/api/v1/workspaces/{ws}/vlan-entities/{id}"] = {
        "get": {
            "operationId": "getVlanEntity",
            "summary": "One governed VLAN membership entity with conflict annotation",
            "tags": ["network-link-mapping"],
            "parameters": [*identity],
            "responses": {
                "200": {"description": "The retained entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntity"}}}},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "404": {"$ref": "#/components/responses/NotFound"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
        "put": {
            "operationId": "renameVlanEntity",
            "summary": "Rename one governed VLAN membership under exact versioning",
            "description": (
                "Current engineer authority renames one active VLAN entity with exact "
                "If-Match version and reason. Endpoint identity, vlan_id and provenance are "
                "immutable; the governed name changes with a new version. The rename is "
                "audited and conflicts are recomputed at read time."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*identity, csrf, version],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntityRename"}}}},
            "responses": {
                "200": {"description": "The renamed entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "412": {"$ref": "#/components/responses/Conflict"},
                "428": {"$ref": "#/components/responses/PreconditionRequired"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }
    paths["/api/v1/workspaces/{ws}/vlan-entities/{id}/retract"] = {
        "post": {
            "operationId": "retractVlanEntity",
            "summary": "Retract one governed VLAN membership entity",
            "description": (
                "Current engineer authority retracts one active entity with exact If-Match "
                "version and reason. Retraction resolves conflicts the entity took part in; "
                "retracted entities are retained as provenance history and never deleted."
            ),
            "tags": ["network-link-mapping"],
            "parameters": [*identity, csrf, version],
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntityReason"}}}},
            "responses": {
                "200": {"description": "The retracted entity.", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/VlanEntity"}}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "412": {"$ref": "#/components/responses/Conflict"},
                "428": {"$ref": "#/components/responses/PreconditionRequired"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        },
    }

    paths[base + "/{id}/retract"] = {"post": operation("retractLinkClaim", "Current engineer authority retracts one active claim with exact If-Match version and reason. Retraction resolves conflicts the claim took part in; retracted claims are retained as provenance history and never deleted.", [*identity, csrf, version], "LinkClaim", "LinkClaimReason")}
