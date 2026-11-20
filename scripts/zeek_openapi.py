"""Implemented Zeek sensor governance and run receipts (TEL-024, ADR-045)."""


def add_zeek_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    ref = lambda name: {"$ref": "#/components/schemas/" + name}
    uuid = {"type": "string", "format": "uuid"}
    text = lambda maximum: {"type": "string", "minLength": 1, "maxLength": maximum}
    obj = lambda properties, required=None: {"type": "object", "additionalProperties": False, "required": list(properties) if required is None else required, "properties": properties}
    def param(name, location="path", schema=None, required=True):
        return {"name": name, "in": location, "required": required, "schema": schema or {"type": "string"}}

    workspace = [param("ws", schema=uuid)]
    identity = workspace + [param("id", schema=uuid)]
    csrf = param("X-CSRF-Token", "header")
    key = param("Idempotency-Key", "header", {"type": "string", "minLength": 1, "maxLength": 128})
    sensor_key = {"type": "string", "pattern": "^[A-Za-z0-9_.:-]{1,120}$"}

    def operation(operation_id, summary, description, parameters, response_schema, status="200"):
        return {
            "operationId": operation_id, "summary": summary, "description": description,
            "tags": ["network-metadata"], "parameters": parameters,
            "responses": {
                status: {"description": summary, "content": {"application/json": {"schema": ref(response_schema)}}},
                "400": {"$ref": "#/components/responses/BadRequest"},
                "403": {"$ref": "#/components/responses/Forbidden"},
                "500": {"$ref": "#/components/responses/Internal"},
            },
        }

    schemas["ZeekScript"] = obj({
        "name": text(160), "version": text(64),
        "sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    })
    schemas["ZeekSensor"] = {
        "type": "object",
        "description": (
            "One deliberately enrolled passive Zeek sensor with an immutable reviewed script "
            "set (name, version and digest only - never script bodies) and declared visibility "
            "paths. Retirement is terminal and enrollments are never deleted. A sensor with no "
            "receipt has no coverage; that is not evidence of clean traffic."
        ),
        "required": ["id", "workspace_id", "record_type", "sensor_key", "name", "deployment", "engine_version", "scripts", "script_hash", "paths", "state"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "zeek_sensor"}, "schema_version": {"const": 1},
            "sensor_key": sensor_key, "name": text(120), "site": text(120),
            "deployment": sensor_key, "engine_version": text(64),
            "mode": {"enum": ["offline", "passive"]},
            "scripts": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("ZeekScript")},
            "script_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
            "paths": {"type": "array", "minItems": 1, "maxItems": 16, "items": {"type": "string"}},
            "state": {"enum": ["enrolled", "retired"]},
            "reason": text(4000),
            "runs": {"type": "integer"}, "measured_runs": {"type": "integer"},
            "unknown_loss_runs": {"type": "integer"},
            "latest_window_to": {"type": "string"}, "stale": {"type": "boolean"},
            "coverage": {"const": "no_receipts"},
        },
    }
    schemas["ZeekSensorProposal"] = obj({
        "sensor_key": sensor_key, "name": text(120), "site": text(120),
        "deployment": sensor_key, "engine_version": text(64),
        "mode": {"enum": ["offline", "passive"]},
        "scripts": {"type": "array", "minItems": 1, "maxItems": 32, "items": ref("ZeekScript")},
        "paths": {"type": "array", "minItems": 1, "maxItems": 16, "items": {"type": "string", "maxLength": 160}},
        "reason": text(4000),
    })
    schemas["ZeekSensorList"] = obj({
        "workspace_id": uuid,
        "items": {"type": "array", "maxItems": 100, "items": ref("ZeekSensor")},
        "limit": {"const": 100}, "limitations": {"type": "string"},
    })
    schemas["ZeekPackets"] = {
        "type": "object",
        "description": (
            "Packet accounting for one run. measured requires exact counters; unknown "
            "carries no counters at all, because an unmeasurable sensor must never report "
            "numbers. per_mille is integer arithmetic (dropped*1000/total, rounded) and is "
            "absent exactly when the state is unknown."
        ),
        "required": ["state"],
        "properties": {
            "state": {"enum": ["measured", "unknown"]},
            "total": {"type": "integer", "minimum": 0},
            "dropped": {"type": "integer", "minimum": 0},
            "per_mille": {"type": "integer", "minimum": 0, "maximum": 1000},
            "capture_lag_seconds": {"type": "integer", "minimum": 0, "maximum": 3600},
        },
    }
    schemas["ZeekRun"] = {
        "type": "object",
        "description": (
            "One immutable analysis-run receipt: exact capture window, engine and script-set "
            "identity, measured-or-unknown loss and capture lag. A run with unmeasurable loss "
            "is unknown_loss, never complete. Receipts are never edited or deleted."
        ),
        "required": ["id", "workspace_id", "record_type", "sensor_key", "run_key", "deployment", "engine_version", "script_hash", "window_from", "window_to", "packets", "paths", "state"],
        "properties": {
            "id": uuid, "workspace_id": uuid,
            "record_type": {"const": "zeek_run"}, "schema_version": {"const": 1},
            "sensor_key": sensor_key, "run_key": sensor_key, "deployment": sensor_key,
            "engine_version": text(64), "script_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
            "window_from": {"type": "string", "format": "date-time"},
            "window_to": {"type": "string", "format": "date-time"},
            "observed_at": {"type": "string", "format": "date-time"},
            "packets": ref("ZeekPackets"),
            "paths": {"type": "array", "items": {"type": "string"}},
            "state": {"enum": ["complete", "partial", "unknown_loss"]},
            "received_at": {"type": "string"}, "reason": text(4000),
        },
    }
    schemas["ZeekRunProposal"] = obj({
        "sensor_key": sensor_key, "run_key": sensor_key, "deployment": sensor_key,
        "engine_version": text(64), "script_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "window_from": {"type": "string", "format": "date-time"},
        "window_to": {"type": "string", "format": "date-time"},
        "observed_at": {"type": "string", "format": "date-time"},
        "packets": ref("ZeekPackets"),
        "paths": {"type": "array", "minItems": 1, "maxItems": 16, "items": {"type": "string", "maxLength": 160}},
        "reason": text(4000),
    })
    schemas["ZeekRunList"] = obj({
        "workspace_id": uuid,
        "items": {"type": "array", "maxItems": 100, "items": ref("ZeekRun")},
        "limit": {"const": 100}, "limitations": {"type": "string"},
    })
    schemas["ZeekCoverage"] = obj({
        "workspace_id": uuid, "sensor": ref("ZeekSensor"),
        "coverage": obj({
            "runs": {"type": "integer"}, "measured_runs": {"type": "integer"},
            "unknown_runs": {"type": "integer"},
            "latest_window_to": {"type": "string"}, "latest_observed_at": {"type": "string"},
            "visible_from": {"type": "string"}, "stale": {"type": "boolean"},
            "worst_per_mille": {"type": ["integer", "null"]},
            "max_capture_lag_seconds": {"type": ["integer", "null"]},
            "engine_versions": {"type": "array", "items": {"type": "string"}},
            "script_hashes": {"type": "array", "items": {"type": "string"}},
            "freshness_seconds": {"type": "integer"},
        }, ["runs", "measured_runs", "unknown_runs", "stale", "freshness_seconds"]),
        "limitations": {"type": "string"},
    })
    schemas["ZeekSessionKey"] = obj({
        "workspace_id": uuid, "session_key": {"type": "string"},
        "deployment": {"type": "string"}, "sensor_key": {"type": "string"},
        "run_key": {"type": "string"}, "run_retained": {"type": "boolean"},
        "limitations": {"type": "string"},
    })
    schemas["ZeekReason"] = obj({"reason": text(4000)})
    schemas["ZeekSession"] = obj({
        "uid": text(200), "origin": text(200), "respond": text(200), "service": text(200),
        "state": {"type": "string", "enum": ["first", "cumulative", "terminal"]},
        "bytes": {"type": "integer", "minimum": 0},
        "packets": {"type": "integer", "minimum": 0},
        "duration_ms": {"type": "integer", "minimum": 0},
    })
    schemas["ZeekSensorKey"] = obj({
        "id": uuid, "workspace_id": uuid, "version": {"type": "integer", "minimum": 1},
        "schema_version": {"const": 1}, "record_type": {"const": "zeek_sensor_key"},
        "sensor_key": sensor_key, "key_id": sensor_key,
        "fingerprint": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "algorithm": {"const": "ed25519"},
        "state": {"type": "string", "enum": ["enrolled", "retired"]},
        "reason": text(4000), "created_at": {"type": "string"}, "created_by": uuid,
    })
    schemas["ZeekSensorKeyProposal"] = obj({
        "sensor_key": sensor_key, "key_id": sensor_key, "public_key": text(88),
        "reason": text(4000),
    }, required=["sensor_key", "key_id", "public_key", "reason"])
    schemas["ZeekSensorKeyList"] = obj({
        "items": {"type": "array", "items": ref("ZeekSensorKey")},
        "count": {"type": "integer", "minimum": 0},
    }, required=["items", "count"])
    schemas["ZeekSensorSubmission"] = obj({
        "id": uuid, "sensor_key": sensor_key, "key_id": sensor_key,
        "sequence": {"type": "integer", "minimum": 1},
        "nonce": {"type": "string", "pattern": "^[0-9a-f]{32}$"},
        "deployment": sensor_key, "script_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "envelope_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
        "accepted_at": {"type": "string"}, "run_id": uuid,
    }, required=["id", "sensor_key", "key_id", "sequence", "nonce", "deployment",
                 "script_hash", "envelope_sha256", "accepted_at", "run_id"])
    schemas["ZeekSensorSubmissionList"] = obj({
        "items": {"type": "array", "items": ref("ZeekSensorSubmission")},
        "count": {"type": "integer", "minimum": 0},
        "streams": {"type": "array", "items": obj({
            "stream": text(520),
            "accepted": {"type": "integer", "minimum": 0},
            "highest_sequence": {"type": "integer", "minimum": 0},
            "missing_sequences": {"type": "array", "items": {"type": "integer", "minimum": 1}},
        }, required=["stream", "accepted", "highest_sequence", "missing_sequences"])},
    }, required=["items", "count", "streams"])
    schemas["ZeekObservation"] = {
        "type": "object",
        "description": (
            "One periodic in-progress statement for one receipted run. Counters inside an "
            "observation are cumulative for the session since it was first seen, so a session "
            "re-reported while still open is a delta, not a second session. Epochs order the "
            "stream and are assigned by the sensor; a wall clock is never trusted for ordering. "
            "A session missing from a later observation is unreported, never closed."
        ),
        "additionalProperties": False,
        "required": ["id", "workspace_id", "version", "schema_version", "record_type", "sensor_key",
                     "run_key", "epoch", "state", "observed_at", "window_from", "window_to",
                     "sessions", "truncated", "received_at", "reason"],
        "properties": {
            "id": uuid, "workspace_id": uuid, "version": {"type": "integer", "minimum": 1},
            "schema_version": {"const": 1}, "record_type": {"const": "zeek_observation"},
            "sensor_key": sensor_key, "run_key": sensor_key,
            "epoch": {"type": "integer", "minimum": 1, "maximum": 256},
            "state": {"type": "string", "enum": ["live", "final"]},
            "observed_at": {"type": "string"}, "window_from": {"type": "string"}, "window_to": {"type": "string"},
            "sessions": {"type": "array", "maxItems": 2000, "items": ref("ZeekSession")},
            "truncated": {"type": "boolean", "description": "The sensor withheld sessions it could not fit. A truncated observation is excluded from every fold, because it cannot prove which sessions it omitted."},
            "received_at": {"type": "string"}, "reason": text(2000),
        },
    }
    schemas["ZeekObservationProposal"] = obj({
        "sensor_key": sensor_key, "run_key": sensor_key,
        "epoch": {"type": "integer", "minimum": 1, "maximum": 256},
        "state": {"type": "string", "enum": ["live", "final"]},
        "observed_at": {"type": "string"}, "window_from": {"type": "string"}, "window_to": {"type": "string"},
        "sessions": {"type": "array", "maxItems": 2000, "items": ref("ZeekSession")},
        "truncated": {"type": "boolean"}, "reason": text(2000),
    })
    schemas["ZeekObservationList"] = obj({
        "workspace_id": uuid, "run_id": uuid, "sensor_key": sensor_key, "run_key": sensor_key,
        "items": {"type": "array", "items": ref("ZeekObservation")},
        "limit": {"type": "integer"}, "limitations": {"type": "string"},
    })
    schemas["ZeekDelta"] = obj({
        "uid": text(200), "state": {"type": "string", "enum": ["first", "cumulative", "terminal"]},
        "bytes_delta": {"type": "integer"}, "packets_delta": {"type": "integer"},
        "duration_ms": {"type": "integer"},
    })
    schemas["ZeekStep"] = obj({
        "epoch": {"type": "integer"}, "state": {"type": "string"}, "observed_at": {"type": "string"},
        "new_sessions": {"type": "integer"}, "continued_sessions": {"type": "integer"},
        "closed_sessions": {"type": "integer"},
        "bytes_delta": {"type": "integer"}, "packets_delta": {"type": "integer"},
        "deltas": {"type": "array", "items": ref("ZeekDelta")},
        "unreported": {"type": "array", "items": {"type": "string"},
                       "description": "Sessions open before this observation that it did not mention. A collection gap, never a closure."},
        "continuity_breaks": {"type": "array", "items": {"type": "string"},
                              "description": "Keys whose counters or state cannot continue the previous sighting. Excluded from the fold, never summed across."},
        "excluded": {"type": "string", "description": "Why this observation was not folded at all (e.g. truncated_observation)."},
    })
    schemas["ZeekProjection"] = {
        "type": "object",
        "description": (
            "The folded in-progress view of one run. Only a final observation closes a run and "
            "an observed window end is reported only when one was observed. Distinct sessions, "
            "unreported sessions, unreported sightings, continuity breaks and excluded "
            "observations are all named, and nothing here states that unobserved traffic did not "
            "happen."
        ),
        "required": ["sensor_key", "run_key", "epochs", "state", "steps", "limitations"],
        "properties": {
            "sensor_key": sensor_key, "run_key": sensor_key,
            "epochs": {"type": "integer"},
            "state": {"type": "string", "enum": ["in_progress", "closed"],
                      "description": "closed only when a final observation exists; never a statement about traffic outside the window."},
            "window_from": {"type": "string"},
            "window_to": {"type": "string", "description": "Empty while in_progress: an unobserved window end is not reported as observed."},
            "latest_observed_at": {"type": "string"},
            "distinct_sessions": {"type": "integer"},
            "closed_sessions": {"type": "integer"}, "open_sessions": {"type": "integer"},
            "unreported_sessions": {"type": "integer"},
            "unreported_sightings": {"type": "integer"},
            "continuity_breaks": {"type": "integer"}, "excluded_observations": {"type": "integer"},
            "bytes_delta_total": {"type": "integer"}, "packets_delta_total": {"type": "integer"},
            "steps": {"type": "array", "items": ref("ZeekStep")},
            "missing_epochs": {"type": "array", "items": {"type": "integer"}},
            "truncated": {"type": "boolean"}, "limitations": {"type": "string"},
        },
    }
    schemas["ZeekRunProjection"] = obj({
        "workspace_id": uuid, "run_id": uuid, "sensor_key": sensor_key, "run_key": sensor_key,
        "receipt_state": {"type": "string"}, "receipt_window_from": {"type": "string"},
        "receipt_window_to": {"type": "string"},
        "projection": ref("ZeekProjection"),
        "state": {"type": "string", "description": "unobserved when the run has no in-progress observation at all."},
        "epochs": {"type": "integer"},
        "distinct_sessions": {"type": "integer", "description": "null, never 0, when the run is unobserved."},
        "steps": {"type": "array", "items": ref("ZeekStep")},
        "missing_epochs": {"type": "array", "items": {"type": "integer"}},
        "limitations": {"type": "string"},
    })

    base = "/api/v1/workspaces/{ws}/zeek"
    paths[base + "/sensors"] = {
        "get": operation("listZeekSensors", "Enrolled passive Zeek sensors",
            "Current read authority lists at most 100 sensor enrollments (state filter optional) with receipt counts, measured versus unknown-loss runs and a staleness flag. A sensor with no receipt reports no_receipts, never health.",
            workspace + [param("state", "query", {"enum": ["enrolled", "retired"]}, False)], "ZeekSensorList"),
        "post": operation("createZeekSensor", "Enroll one passive Zeek sensor",
            "Current engineer authority enrolls one sensor with its deployment, engine version, mode and an immutable reviewed script set (name, version and digest only) plus declared visibility paths. One key is one enrollment: duplicate, retired or re-declared keys fail closed. Required reason and Idempotency-Key. No capture, no script execution, no automatic adoption.",
            workspace + [csrf, key], "ZeekSensor", "201"),
    }
    paths[base + "/sensors/{id}"] = {
        "get": operation("getZeekSensor", "One enrolled sensor",
            "Current read authority reads one enrollment with its receipt counts and staleness.", identity, "ZeekSensor"),
    }
    paths[base + "/sensors/{id}/retire"] = {
        "post": operation("retireZeekSensor", "Retire one sensor enrollment",
            "Current engineer authority retires one enrollment with a reason. Retirement is terminal: the sensor can no longer submit receipts and is never revived or deleted. Retained receipts stay readable.",
            identity + [csrf], "ZeekSensor"),
    }
    paths[base + "/sensors/{id}/coverage"] = {
        "get": operation("getZeekCoverage", "Measured sensor coverage",
            "Current read authority serves what the sensor actually delivered: measured versus unknown-loss runs, worst measured loss in per mille and worst measured capture lag, the exact visible window, engine versions and script hashes, and staleness against a bounded freshness budget (60-86400 seconds, default 3600). Unknown loss is never reported as zero, and no window establishes that unobserved traffic did not occur.",
            identity + [param("fresh_seconds", "query", {"type": "integer", "minimum": 60, "maximum": 86400}, False)], "ZeekCoverage"),
    }
    paths[base + "/runs"] = {
        "get": operation("listZeekRuns", "Retained analysis-run receipts",
            "Current read authority lists at most 100 immutable receipts newest window first, optionally filtered by sensor_key.",
            workspace + [param("sensor_key", "query", sensor_key, False)], "ZeekRunList"),
        "post": operation("createZeekRun", "Retain one analysis-run receipt",
            "Current engineer authority retains one immutable receipt. Only an enrolled sensor may report, and the receipt must match that sensor's deployment, engine version and script-set hash with every path declared: a sensor cannot silently run a different script set or widen its own visibility. One run key per sensor, so a replayed capture must use a new key and its UIDs never collide with the original analysis. Measured loss is stored as exact counters; unknown loss stores none. Required reason and Idempotency-Key; replay returns the retained receipt.",
            workspace + [csrf, key], "ZeekRun", "201"),
    }
    paths[base + "/runs/{id}"] = {
        "get": operation("getZeekRun", "One retained receipt",
            "Current read authority reads one immutable receipt verbatim.", identity, "ZeekRun"),
    }
    paths[base + "/runs/{id}/observations"] = {
        "get": operation("listZeekObservations", "Ordered in-progress observation stream",
            "Current read authority lists one run's retained epochs in epoch order, never in arrival order. Each epoch is immutable, one sensor cannot retain the same epoch twice, and counters inside an epoch are cumulative for the session since it was first seen. A session missing from a later epoch is unreported, never closed.",
            identity, "ZeekObservationList"),
        "post": operation("createZeekObservation", "Retain one incremental in-progress observation",
            "Current engineer authority appends one immutable epoch to a receipted run. The observation must match the receipt's sensor key, run key and exact capture window, the sensor must still be enrolled, and the whole stream is folded before retention so a duplicate, gapped, out-of-order, post-final or continuity-breaking epoch is refused instead of stored. A truncated observation is retained but excluded from every fold. Required Idempotency-Key; replay returns the retained epoch.",
            identity + [csrf, key], "ZeekObservation", "201"),
    }
    paths[base + "/runs/{id}/projection"] = {
        "get": operation("getZeekRunProjection", "Folded in-progress projection",
            "Current read authority folds the run's epochs into per-epoch deltas and an honest summary: distinct sessions counted once however often they were re-reported, closures only from terminal sightings, unreported sessions and unreported sightings counted separately, continuity breaks and excluded observations named, and no observed window end while the run is in_progress. A run with no observation is unobserved with a null session count, never an idle window with zero sessions.",
            identity, "ZeekRunProjection"),
    }
    schemas["ZeekCorrelatedFlow"] = obj({
        "flow_key": text(64), "origin": text(200), "respond": text(200), "service": text(200),
        "sensor_count": {"type": "integer", "minimum": 1},
        "sighting_count": {"type": "integer", "minimum": 1},
        "sightings": {"type": "array", "items": text(80)},
        "sensors": {"type": "array", "items": sensor_key},
        "states": {"type": "object", "additionalProperties": {"type": "string"}},
        "open_sightings": {"type": "integer", "minimum": 0},
        "conflicted": {"type": "boolean"},
    }, required=["flow_key", "origin", "respond", "service", "sensor_count", "sighting_count",
                 "sightings", "sensors", "states", "open_sightings", "conflicted"])
    schemas["ZeekCorrelation"] = obj({
        "deployment": {"type": "array", "items": sensor_key},
        "sensors": {"type": "array", "items": sensor_key},
        "flows": {"type": "array", "items": ref("ZeekCorrelatedFlow")},
        "multi_sensor": {"type": "integer", "minimum": 0},
        "single_sensor": {"type": "integer", "minimum": 0},
        "cross_deployment": {"type": "boolean"},
        "excluded": {"type": "array", "items": obj({
            "sighting": text(200), "reason": text(200),
        }, required=["sighting", "reason"])},
    }, required=["deployment", "sensors", "flows", "multi_sensor", "single_sensor",
                 "cross_deployment", "excluded"])
    paths[base + "/correlation"] = {
        "get": operation("getZeekCorrelation", "Cross-sensor correlation over retained evidence",
            "Current read authority correlates retained observations across the sensors that reported. Flows are grouped by five-tuple, never by Zeek UID: a UID is unique only inside one analysis run and changes on replay, so sightings are named by their namespaced keys and a bare UID never identifies a flow. Each flow states how many distinct sensors saw it, so a one-sensor sighting stays visible as one sighting, is not promoted to a correlation, and is never suppressed. A disagreement about whether a flow closed is reported as conflicted rather than resolved, and a sighting left open is not a live session. Truncated observations are excluded because a known-incomplete session list would understate how many sensors saw a flow, every unusable sighting is listed with a reason rather than silently dropped, and an empty window is an empty answer - never coverage of zero traffic. Optional deployment and windows narrow the question; a half-specified or backwards window is refused.",
            workspace + [param("deployment", "query", sensor_key, False),
                         param("window_from", "query", {"type": "string", "format": "date-time"}, False),
                         param("window_to", "query", {"type": "string", "format": "date-time"}, False)],
            "ZeekCorrelation"),
    }
    paths[base + "/sensor-keys"] = {
        "get": operation("listZeekSensorKeys", "Enrolled sensor keys",
            "Current read authority lists enrolled and retired sensor keys without returning the public key itself: listing a key is not an operation that needs it, and returning it would put every enrolled identity in one response. A key is enrolled or retired for a stated reason, never both and never deleted.",
            workspace + [param("sensor_key", "query", sensor_key, False)], "ZeekSensorKeyList"),
        "post": operation("createZeekSensorKey", "Enroll the public key of one sensor",
            "Current engineer authority enrolls one Ed25519 public key for one already-enrolled sensor. A key never creates a sensor, one public key authorizes exactly one sensor, and a key id is never rebound to a different key. Only the public half is stored, so no database read can forge a capture. Required reason and Idempotency-Key; replay returns the retained key.",
            workspace + [csrf, key], "ZeekSensorKey", "201"),
    }
    paths[base + "/sensor-keys/{id}/retire"] = {
        "post": operation("retireZeekSensorKey", "Retire one sensor key",
            "Current engineer authority retires one key with a reason. Retirement is terminal: a retired key cannot be re-enrolled, and the sensor cannot resume an old sequence through it. Retained receipts stay readable.",
            identity + [csrf], "ZeekSensorKey"),
    }
    paths[base + "/sensor-submissions"] = {
        "get": operation("listZeekSensorSubmissions", "Accepted sensor submission stream",
            "Current read authority lists accepted sensor envelopes and, per sensor and key, the highest consumed sequence and every sequence missing below it. A gap means an accepted submission is missing: it is named, never closed by accepting the next number.",
            workspace + [param("sensor_key", "query", sensor_key, False)], "ZeekSensorSubmissionList"),
        "post": operation("submitZeekSensorCapture", "Submit one signed sensor capture",
            "Accepts one Ed25519 envelope from an enrolled sensor. Authentication is the signature, not a session: a sensor has no cookie and must never be given an operator credential, so the route resolves its own authority from TLS 1.3 at the edge plus the envelope. The signed fields carry the sensor's deployment and reviewed script-set revision and hash, and the capture must match that sensor's enrollment exactly, including every declared visibility path. Sequence must be exactly the next one (a gap is refused, never skipped) and the nonce must be unused workspace-wide. The run and its opening observation are retained in one transaction, so a receipt never outlives the evidence it describes. An osquery envelope is refused by domain, and plain HTTP is refused before any proof is evaluated. Required Idempotency-Key; replay of the same bytes returns the retained run.",
            workspace + [key], "ZeekRun", "201"),
    }
    paths[base + "/session-keys"] = {
        "get": operation("getZeekSessionKey", "Namespaced Zeek session key",
            "Current read authority derives the only safe cross-run session name from deployment, sensor_key, run_key and uid together. A bare UID is refused, because a Zeek UID is unique only inside one analysis run and changes on replay; run_retained reports whether that run has a retained receipt, and a key for an unretained run is never evidence that the session existed.",
            workspace + [param("deployment", "query", sensor_key, True), param("sensor_key", "query", sensor_key, True), param("run_key", "query", sensor_key, True), param("uid", "query", {"type": "string", "maxLength": 200}, True)], "ZeekSessionKey"),
    }
