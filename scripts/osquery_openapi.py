"""Implemented osquery endpoint telemetry API (TEL-023, ADR-045)."""


def add_osquery_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    text = lambda maximum: {"type": "string", "minLength": 1, "maxLength": maximum}
    obj = lambda properties, required=None: {"type": "object", "additionalProperties": False, "required": list(properties) if required is None else required, "properties": properties}
    def param(name, location="path", schema=None, required=True):
        return {"name": name, "in": location, "required": required, "schema": schema or {"type": "string"}}

    workspace = [param("ws", schema=uuid)]
    identity = workspace + [param("id", schema=uuid)]
    csrf = param("X-CSRF-Token", "header")
    key = param("Idempotency-Key", "header", {"type": "string", "minLength": 1, "maxLength": 128})

    def operation(operation_id, summary, description, parameters, response_schema, status="200"):
        return {
            "operationId": operation_id, "summary": summary, "description": description,
            "tags": ["endpoint-telemetry"], "parameters": parameters,
            "responses": {
                status: {"description": summary, "content": {"application/json": {"schema": ref(response_schema)}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        }

    query = obj({
        "id": text(64), "sql": text(4096),
        "columns": {"type": "array", "minItems": 1, "maxItems": 64, "items": text(64)},
        "key": {"type": "string", "minLength": 1, "maxLength": 64,
                "description": "Declared column identifying a row between two runs. It must be one of the declared columns; without it a result is a snapshot and never a differential."},
        "interval_seconds": {"type": "integer", "minimum": 60, "maximum": 86400},
        "max_age_minutes": {"type": "integer", "minimum": 1, "maximum": 10080},
    })
    schemas["OsqueryQuery"] = query
    schemas["OsqueryPack"] = {
        "type": "object",
        "description": (
            "One immutable reviewed osquery pack revision. Definitions never change: a new "
            "revision supersedes the previous one explicitly, and collected results stay tied "
            "to the exact revision and definition hash that produced them."
        ),
        "required": ["id", "workspace_id", "record_type", "name", "platform", "queries", "definition_hash", "revision", "state"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "osquery_pack"}, "schema_version": {"const": 1},
            "name": text(128), "description": {"type": "string", "maxLength": 2000},
            "platform": {"enum": ["linux", "darwin", "windows"]},
            "queries": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("OsqueryQuery")},
            "definition_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
            "revision": {"type": "integer", "minimum": 1, "maximum": 1000},
            "supersedes": uuid,
            "state": {"enum": ["active", "superseded"]},
            "reason": text(4000),
            "runs": {"type": "integer", "description": "Retained runs referencing this revision."},
            "reporting_hosts": {"type": "integer"},
        },
    }
    schemas["OsqueryPackProposal"] = obj({
        "name": text(128), "description": {"type": "string", "maxLength": 2000},
        "platform": {"enum": ["linux", "darwin", "windows"]},
        "queries": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("OsqueryQuery")},
        "supersedes": {"type": ["string", "null"], "format": "uuid"},
        "reason": text(4000),
    })
    schemas["OsqueryPackList"] = obj({
        "workspace_id": uuid,
        "items": {"type": "array", "maxItems": 100, "items": ref("OsqueryPack")},
        "limit": {"const": 100}, "limitations": {"type": "string"},
    })
    schemas["OsqueryHost"] = {
        "type": "object",
        "description": (
            "One deliberately enrolled host identity. Enrollment is exact and cannot be "
            "duplicated, revived or deleted; a host that never reported is "
            "never_reported, which is unknown posture rather than a healthy host."
        ),
        "required": ["id", "workspace_id", "record_type", "host_key", "hostname", "platform", "state", "reporting"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "osquery_host"}, "schema_version": {"const": 1},
            "host_key": text(255), "hostname": text(255),
            "platform": {"enum": ["linux", "darwin", "windows"]},
            "state": {"enum": ["enrolled", "revoked"]},
            "reason": {"type": "string", "maxLength": 4000},
            "runs": {"type": "integer"},
            "latest_finished_at": {"type": "string"},
            "reporting": {"enum": ["never_reported", "reported", "unknown_clock"]},
            "seconds_since_report": {"type": "integer"},
        },
    }
    schemas["OsqueryHostProposal"] = obj({
        "host_key": text(255), "hostname": text(255),
        "platform": {"enum": ["linux", "darwin", "windows"]}, "reason": text(4000),
    })
    schemas["OsqueryHostList"] = obj({
        "workspace_id": uuid,
        "items": {"type": "array", "maxItems": 100, "items": ref("OsqueryHost")},
        "limit": {"const": 100}, "limitations": {"type": "string"},
    })
    schemas["OsqueryRunQuery"] = {
        "type": "object",
        "description": (
            "One reported question: state value (with rows), missing (the query ran and "
            "matched nothing) or error (the query failed). Missing and error never carry "
            "rows, and none of them asserts a fact beyond the observation clock."
        ),
        "required": ["query_id", "state"],
        "properties": {
            "query_id": text(64), "state": {"enum": ["value", "missing", "error"]},
            "reason": {"type": "string", "maxLength": 500},
            "columns": {"type": "array", "maxItems": 64, "items": text(64)},
            "rows": {"type": "array", "maxItems": 500, "items": {"type": "array", "items": {"type": "string", "maxLength": 4096}}},
            "duration_ms": {"type": "integer", "minimum": 0, "maximum": 3600000},
        },
    }
    schemas["OsqueryRun"] = {
        "type": "object",
        "description": (
            "One immutable host execution of one pack revision. Runs are evidence: they are "
            "never edited or deleted, queries the host did not report are absent from the run "
            "(never merged with missing), and a run with an errored query is partial evidence."
        ),
        "required": ["id", "workspace_id", "record_type", "pack_id", "pack_revision", "pack_hash", "host_key", "started_at", "finished_at", "queries", "state"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "osquery_run"}, "schema_version": {"const": 1},
            "pack_id": uuid, "pack_revision": {"type": "integer", "minimum": 1},
            "pack_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
            "host_key": text(255), "hostname": text(255),
            "platform": {"enum": ["linux", "darwin", "windows"]},
            "started_at": clock, "finished_at": clock, "received_at": {"type": "string"},
            "queries": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("OsqueryRunQuery")},
            "state": {"enum": ["complete", "partial"]},
            "reason": text(4000),
        },
    }
    schemas["OsqueryRunProposal"] = obj({
        "pack_id": uuid, "host_key": text(255), "hostname": text(255),
        "platform": {"enum": ["linux", "darwin", "windows"]},
        "started_at": clock, "finished_at": clock,
        "results": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("OsqueryRunQuery")},
        "reason": text(4000),
    })
    schemas["OsqueryRunList"] = obj({
        "workspace_id": uuid,
        "items": {"type": "array", "maxItems": 100, "items": ref("OsqueryRun")},
        "limit": {"const": 100}, "limitations": {"type": "string"},
    })
    schemas["OsqueryObservation"] = {
        "type": "object",
        "description": (
            "One query's reconciled evidence against the revision that ran. answered means "
            "the host returned rows whose schema matches the declared columns - it is not a "
            "posture verdict. Freshness is computed from the verbatim finish clock and the "
            "declared window; a future clock is never fresh."
        ),
        "required": ["query_id", "state", "answered", "fresh", "stale", "observed_at", "expires_at"],
        "properties": {
            "query_id": text(64), "state": {"enum": ["value", "missing", "error"]},
            "reason": {"type": "string"},
            "answered": {"type": "boolean"},
            "columns": {"type": "array", "items": {"type": "string"}},
            "rows": {"type": "array", "items": {"type": "array", "items": {"type": "string"}}},
            "row_count": {"type": "integer"},
            "drift": {"type": "array", "items": {"type": "string"}, "description": "'missing:<column>' and 'undeclared:<column>' entries."},
            "fresh": {"type": "boolean"}, "stale": {"type": "boolean"},
            "observed_at": {"type": "string"}, "expires_at": {"type": "string"},
            "max_age_minutes": {"type": "integer"},
            "truncated": {"type": "boolean"},
            "key": {"type": "string", "description": "Declared identity column for this query."},
            "key_ready": {"type": "boolean", "description": "True only when the result answered with a declared key, no drift and no duplicate key values, so it can take part in a differential."},
            "differential": {"$ref": "#/components/schemas/OsqueryDifferential"},
        },
    }
    schemas["OsqueryRowChange"] = obj({
        "key": {"type": "string"}, "column": {"type": "string"},
        "before": {"type": "string"}, "after": {"type": "string"},
    }, ["key", "column", "before", "after"])
    schemas["OsqueryDifferential"] = {
        "type": "object",
        "description": (
            "The exact difference between two host snapshots of one query. Additions and "
            "removals are differences between two clocks, not events: a removed key stopped "
            "appearing between them and when it actually disappeared is unknown. Any "
            "incomparable side (missing, errored, drifted, truncated, keyless or duplicate "
            "keys) is named in reason instead of producing invented adds or removals."
        ),
        "required": ["query_id", "key", "comparable", "reason", "added", "removed", "changed"],
        "properties": {
            "query_id": {"type": "string"}, "key": {"type": "string"},
            "comparable": {"type": "boolean"}, "reason": {"type": "string"},
            "earlier_observed_at": {"type": "string"}, "later_observed_at": {"type": "string"},
            "earlier_rows": {"type": "integer"}, "later_rows": {"type": "integer"},
            "added": {"type": "array", "items": {"type": "string"}},
            "removed": {"type": "array", "items": {"type": "string"}},
            "changed": {"type": "array", "items": ref("OsqueryRowChange")},
            "unchanged": {"type": "integer"},
            "limitations": {"type": "string"},
        },
    }
    schemas["OsqueryHostState"] = obj({
        "workspace_id": uuid, "host": ref("OsqueryHost"),
        "pack_id": uuid, "pack_revision": {"type": "integer"},
        "pack_hash": {"type": "string"}, "as_of": {"type": "string"},
        "stale": {"type": "boolean"}, "freshness_seconds": {"type": "integer"},
        "queries": {"type": "array", "items": obj({
            "query_id": {"type": "string"}, "state": {"type": "string"},
            "answered": {"type": "boolean"}, "key": {"type": "string"},
            "key_ready": {"type": "boolean"},
            "observed_at": {"type": "string"}, "expires_at": {"type": "string"},
            "fresh": {"type": "boolean"}, "stale": {"type": "boolean"},
            "row_count": {"type": "integer"},
            "drift": {"type": "array", "items": {"type": "string"}},
            "differential": {"$ref": "#/components/schemas/OsqueryDifferential"},
        }, ["query_id", "state"])},
        "absent_queries": {"type": "array", "items": {"type": "string"}},
        "limitations": {"type": "string"},
    })
    schemas["OsqueryPosture"] = obj({
        "workspace_id": uuid, "host": ref("OsqueryHost"),
        "items": {"type": "array", "items": obj({
            "pack_id": uuid, "pack_revision": {"type": "integer"},
            "pack_hash": {"type": "string"}, "run_id": uuid,
            "run_state": {"enum": ["complete", "partial"]},
            "observed_at": {"type": "string"},
            "pack_available": {"type": "boolean"},
            "pack_name": {"type": "string"}, "pack_state": {"type": "string"},
            "queries": {"type": "array", "items": ref("OsqueryObservation")},
            "absent_queries": {"type": "array", "items": {"type": "string"}},
        }, ["pack_id", "pack_revision", "queries", "absent_queries"])},
        "limitations": {"type": "string"},
    })
    schemas["OsqueryReason"] = obj({"reason": text(4000)})

    base = "/api/v1/workspaces/{ws}/osquery"
    paths[base + "/packs"] = {
        "get": operation("listOsqueryPacks", "Reviewed osquery pack revisions",
            "Current read authority lists at most 100 retained pack revisions (state filter optional) with the number of retained runs and reporting hosts. Revisions are immutable reviewed definitions.",
            workspace + [param("state", "query", {"enum": ["active", "superseded"]}, False)], "OsqueryPackList"),
        "post": operation("createOsqueryPack", "Publish one reviewed osquery pack revision",
            "Current engineer authority publishes one immutable pack revision of 1-32 single read-only statements with declared result columns, intervals and freshness windows. A new revision of an existing pack name must name its active predecessor and keep the same query ids; nothing is superseded silently. Required reason and Idempotency-Key return the retained revision on replay. No arbitrary SQL execution, no collection, no host contact.",
            workspace + [csrf, key], "OsqueryPack", "201"),
    }
    paths[base + "/packs/{id}"] = {
        "get": operation("getOsqueryPack", "One reviewed pack revision",
            "Current read authority reads one retained pack revision with its run and reporting-host counts.",
            identity, "OsqueryPack"),
    }
    paths[base + "/packs/{id}/supersede"] = {
        "post": operation("supersedeOsqueryPack", "Withdraw one active pack revision",
            "Current engineer authority withdraws one active revision with a reason, without creating a replacement. The revision stops being current, remains readable, and its collected runs stay untouched.",
            identity + [csrf], "OsqueryPack"),
    }
    paths[base + "/hosts"] = {
        "get": operation("listOsqueryHosts", "Enrolled osquery hosts",
            "Current read authority lists at most 100 enrollments (state filter optional) with the newest report clock and a conservative reporting state. never_reported and stale hosts are unknown posture, not healthy hosts.",
            workspace + [param("state", "query", {"enum": ["enrolled", "revoked"]}, False)], "OsqueryHostList"),
        "post": operation("createOsqueryHost", "Enroll one host identity",
            "Current engineer authority enrolls one exact host identity (host_key plus hostname and platform). One key is one enrollment: duplicate, revoked or re-declared keys fail closed and nothing is revived. Required reason and Idempotency-Key. No automatic adoption from traffic or discovery.",
            workspace + [csrf, key], "OsqueryHost", "201"),
    }
    paths[base + "/hosts/{id}"] = {
        "get": operation("getOsqueryHost", "One enrolled host",
            "Current read authority reads one enrollment with its newest report clock and reporting state.",
            identity, "OsqueryHost"),
    }
    paths[base + "/hosts/{id}/revoke"] = {
        "post": operation("revokeOsqueryHost", "Revoke one host enrollment",
            "Current engineer authority revokes one enrollment with a reason. Revocation is terminal: the host can no longer report and the enrollment is never revived or deleted. Retained runs stay readable.",
            identity + [csrf], "OsqueryHost"),
    }
    paths[base + "/hosts/{id}/posture"] = {
        "get": operation("getOsqueryPosture", "Reconciled host evidence posture",
            "Current read authority serves the latest run of each pack the host reported, reconciled against the exact revision and definition hash that run names. value, missing, error and absent stay distinct; every observation carries its own freshness, expiry and column drift, and an absent or errored query never establishes that the host lacks the fact. A run whose revision cannot be read back exactly is reported as unavailable rather than reinterpreted.",
            identity, "OsqueryPosture"),
    }
    paths[base + "/hosts/{id}/state"] = {
        "get": operation("getOsqueryHostState", "Projected host state with differentials",
            "Current read authority projects one host's evidence for an exact pack revision. History is ordered by the verbatim source clock, so a late-delivered older snapshot can never overwrite a newer one; each query keeps its own observation clock, freshness and expiry, and absent queries are stated rather than dropped. When an earlier comparable snapshot exists the response carries the differential (added, removed, changed) and names why it cannot be computed otherwise. A newest snapshot that errored, drifted or truncated is reported as such and never replaced by an older clean answer. A host that never reported has every declared question absent.",
            identity + [param("pack_id", "query", uuid, True), param("fresh_seconds", "query", {"type": "integer", "minimum": 60, "maximum": 86400}, False)], "OsqueryHostState"),
    }
    schemas["OsqueryAgentKey"] = obj({
        "id": uuid, "workspace_id": uuid, "version": {"type": "integer"},
        "schema_version": {"const": 1}, "record_type": {"const": "osquery_agent_key"},
        "host_key": {"type": "string"}, "key_id": {"type": "string"},
        "public_key": {"type": "string", "description": "Base64 Ed25519 public key. The private half never reaches the platform."},
        "fingerprint": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "algorithm": {"const": "ed25519"},
        "state": {"type": "string", "enum": ["enrolled", "retired"]},
        "reason": {"type": "string"},
    })
    schemas["OsqueryAgentKeyProposal"] = obj({
        "host_key": {"type": "string"}, "key_id": {"type": "string"},
        "public_key": {"type": "string"}, "reason": {"type": "string"},
    })
    schemas["OsqueryAgentReceipt"] = obj({
        "id": uuid, "workspace_id": uuid, "version": {"type": "integer"},
        "schema_version": {"const": 1}, "record_type": {"const": "osquery_agent_receipt"},
        "host_key": {"type": "string"}, "key_id": {"type": "string"},
        "sequence": {"type": "integer"}, "nonce": {"type": "string", "pattern": "^[0-9a-f]{32}$"},
        "envelope_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "pack_id": uuid, "pack_revision": {"type": "integer"},
        "pack_hash": {"type": "string"}, "issued_at": {"type": "string"},
        "accepted_at": {"type": "string"}, "run_id": {"type": "string"},
    })
    schemas["OsqueryAgentStream"] = obj({
        "host_key": {"type": "string"}, "key_id": {"type": "string"},
        "accepted": {"type": "integer"}, "highest_sequence": {"type": "integer"},
        "missing_sequences": {"type": "array", "items": {"type": "integer"},
            "description": "Accepted submissions this installation no longer holds. Never a submission that never happened."},
    })
    schemas["OsqueryAgentSubmissionList"] = obj({
        "workspace_id": uuid, "host_key": {"type": "string"},
        "items": {"type": "array", "items": ref("OsqueryAgentReceipt")},
        "streams": {"type": "array", "items": ref("OsqueryAgentStream")},
        "limit": {"type": "integer"}, "limitations": {"type": "string"},
    })
    paths[base + "/agent/keys"] = {
        "post": operation("createOsqueryAgentKey", "Enroll one host signing key",
            "Current engineer authority enrolls the public half of one host Ed25519 key. The host must already be exactly enrolled, one public key authorizes exactly one host and one key id, and re-submitting the same key is idempotent rather than a second enrollment. A key authorizes authorship, never secrecy: transport confidentiality is still TLS. Required reason and Idempotency-Key.",
            workspace + [csrf, key], "OsqueryAgentKey", "201"),
    }
    paths[base + "/agent/keys/{id}/retire"] = {
        "post": operation("retireOsqueryAgentKey", "Retire one host signing key",
            "Current engineer authority retires one key with a reason. Retirement is terminal: an in-flight submission signed by a retired key is refused on arrival, and the key is never revived or deleted. Retained receipts stay readable under the retired key id.",
            identity + [csrf], "OsqueryAgentKey"),
    }
    paths[base + "/agent/submissions"] = {
        "get": operation("listOsqueryAgentSubmissions", "Accepted signed-submission receipts",
            "Current read authority lists accepted envelopes optionally filtered by host_key, with per-key streams reporting the highest accepted sequence and any missing sequences. Sequences are contiguous per key; anything listed as missing is an accepted submission this installation no longer holds, never a submission that never happened.",
            workspace + [param("host_key", "query", {"type": "string"}, False)], "OsqueryAgentSubmissionList"),
        "post": operation("createOsqueryAgentSubmission", "Submit one signed agent run",
            "Accepts one Ed25519-signed envelope from an enrolled agent. Authentication is the signature, not a session: an agent has no cookie and must never be given an operator credential, so this route resolves its own authority from TLS 1.3 at the edge plus the envelope. The signature covers the host, key, pack revision, pack hash, sequence, nonce and both clocks; the inner run must validate, match the enrolled host and name exactly the signed pack revision, and may only report queries that revision declared. Sequence must be exactly the next one (a gap is refused, never skipped) and the nonce must be unused installation-wide, so a captured submission can be replayed neither verbatim nor re-targeted. An expired, future-dated, retired-key, revoked-host or below-TLS-1.3 submission is refused before any run is written. Required Idempotency-Key; replay of the same bytes returns the retained run.",
            workspace + [key], "OsqueryRun", "201"),
    }
    paths[base + "/runs"] = {
        "get": operation("listOsqueryRuns", "Retained osquery runs",
            "Current read authority lists at most 100 immutable runs newest first, optionally filtered by host_key or pack_id. Results are served verbatim.",
            workspace + [param("host_key", "query", {"type": "string", "maxLength": 255}, False), param("pack_id", "query", uuid, False)], "OsqueryRunList"),
        "post": operation("createOsqueryRun", "Retain one host submission",
            "Current engineer authority retains one immutable host submission. Only an enrolled, non-revoked host of the pack's platform with the matching hostname may report; every reported query must be declared by the pack revision the run names, so a host cannot extend what it was asked. Queries the host did not report are absent from the run. A run containing an errored query is partial evidence. Required reason and Idempotency-Key; replay returns the retained run.",
            workspace + [csrf, key], "OsqueryRun", "201"),
    }
    paths[base + "/runs/{id}"] = {
        "get": operation("getOsqueryRun", "One retained run",
            "Current read authority reads one immutable retained run verbatim.", identity, "OsqueryRun"),
    }
