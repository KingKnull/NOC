"""Implemented operator exploration contracts; no separate runtime endpoints."""

from copy import deepcopy


def add_operator_api(contract):
    paths, schemas = contract["paths"], contract["components"]["schemas"]
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}

    def ref(name):
        return {"$ref": "#/components/schemas/" + name}

    def obj(properties, required=None, extra=False):
        return {"type": "object", "properties": properties,
                "required": list(properties) if required is None else required,
                "additionalProperties": extra}

    def string(maximum, minimum=0):
        return {"type": "string", "minLength": minimum, "maxLength": maximum}

    closure_count = {"type": "integer", "minimum": 0, "maximum": 2000}
    exact_integer = {"type": "string", "pattern": "^(0|[1-9][0-9]{0,39})$"}
    mean = obj({"numerator": exact_integer, "denominator": {"type": "string", "pattern": "^[1-9][0-9]{0,39}$"}})
    schemas["RecordedIncidentClosureSummary"] = obj({
        **{name: closure_count for name in ["samples", "not_currently_closed", "missing_closure", "invalid_closure", "invalid_reopening"]},
        "total_nanoseconds": exact_integer,
        "mean_recorded_seconds": {"oneOf": [mean, {"type": "null"}]},
    })
    schemas["RecordedIncidentClosureRow"] = obj({
        "closure_measurement_status": {"enum": ["sample", "not_currently_closed", "missing_closure", "invalid_closure", "invalid_reopening"]},
        "recorded_closure_seconds": {"type": ["string", "null"], "description": "Exact decimal seconds for eligible current closure; null otherwise."},
        "recorded_closure_nanoseconds": {"oneOf": [exact_integer, {"type": "null"}]},
    }, extra=True)
    schemas["RecordedIncidentClosureReport"] = obj({
        "kind": {"const": "incidents"}, "formula_version": {"const": "incident-opening-to-current-closure-v1"},
        "summary": obj({"closure": ref("RecordedIncidentClosureSummary")}, extra=True),
        "items": {"type": "array", "maxItems": 2000, "items": ref("RecordedIncidentClosureRow")},
        "truncated": {"const": False}, "row_limit_per_collection": {"const": 2000},
    }, extra=True)
    report = paths["/api/v1/workspaces/{ws}/reports/{report}"]["get"]
    closure_note = (" Incident closure additionally uses formula_version=incident-opening-to-current-closure-v1, "
                    "summary.closure and RecordedIncidentClosureRow fields. Current closed state, valid closure "
                    "and latest reopening clocks are required. Closure may occur after to; it measures original "
                    "opening to latest current closure, separately from restoration and approved outcomes. "
                    "Exact nanoseconds/decimal seconds and a rational mean use valid closure samples only. "
                    "Non-current, missing-closure, invalid-closure and invalid-reopening counts partition the "
                    "cohort with samples. CSV appends reopened_at, closure_measurement_status, "
                    "recorded_closure_seconds and recorded_closure_nanoseconds; select columns by header. "
                    "Queue search/status/priority/owner filters do not apply to this report.")
    if closure_note not in report["description"]:
        report["description"] += closure_note
    media = report["responses"]["200"]["content"]["application/json"]
    media["schema"] = deepcopy(media["schema"])
    conditional = {"if": {"properties": {"kind": {"const": "incidents"}}, "required": ["kind"]},
                   "then": ref("RecordedIncidentClosureReport")}
    conditions = media["schema"].setdefault("allOf", [])
    if conditional not in conditions:
        conditions.append(conditional)

    # The generic collection route rejects these refinements on other kinds.
    collection = paths["/api/v1/workspaces/{ws}/{kind}"]
    filters = {
        "owner_id": {"type": "string", "oneOf": [
            {"enum": ["me", "unassigned"]}, uuid],
            "description": "Incidents only: current caller, no assigned owner, or exact owner UUID."},
        "priority": {"enum": ["P1", "P2", "P3", "P4"],
                     "description": "Incidents only: exact recorded priority."},
        "rule_id": {**string(256, 1), "description":
                    "Alerts only: exact log-rule UUID or connector UUID followed by :noc:metric:<key> or :noc:metric-gap:<key>."},
        "group": {"enum": ["logs", "metric_condition", "metric_coverage"],
                  "description": "Alerts only: exact persisted origin."},
    }
    parameters = collection["get"]["parameters"]
    parameters[:] = [p for p in parameters if not (p["in"] == "query" and p["name"] in filters)]
    parameters.extend({"name": name, "in": "query", "required": False, "schema": schema}
                      for name, schema in filters.items())
    queue_note = (" Incidents additionally support exact owner_id (me, unassigned or UUID) and priority P1-P4. "
                  "Alerts support rule_id and group (logs, metric_condition, metric_coverage). "
                  "Other collection kinds reject these refinements. Filters are applied before SQL/memory "
                  "keyset pagination and bind continuation cursors; URL/shared/personal view choices do not grant access.")
    if queue_note not in collection["get"]["description"]:
        collection["get"]["description"] += queue_note

    schemas["IncidentTemplateDraft"] = obj({
        "record_type": {"const": "incident_template"},
        "name": string(120, 1), "summary": string(256, 1),
        "content": string(8000, 1), "priority": {"enum": ["P1", "P2", "P3", "P4"]},
        "site": string(256, 1), "risk": string(256),
    }, ["record_type", "name", "summary", "content", "priority", "site"])
    schemas["IncidentTemplateReview"] = obj({"reason": string(2048, 1)})
    schemas["IncidentTemplateApplication"] = obj({
        "template_id": uuid,
        "template_version": {"type": "string", "pattern": "^[1-9][0-9]*$",
                             "description": "Current approved resource version, supplied as decimal text."},
    }, extra=True)
    create_note = (" Incident templates use runbooks with IncidentTemplateDraft fields and record_type=incident_template; "
                   "new templates are draft. Incident creation optionally accepts IncidentTemplateApplication fields "
                   "template_id and template_version (decimal text). The current approved version, same site, "
                   "independent eligible reviewer and unexpired 90-day review are mandatory. Defaults may be customized "
                   "for the incident; approved template provenance is retained in the ordinary incident. "
                   "Draft, expired, retired, self-reviewed or cross-site templates cannot be applied.")
    if create_note not in collection["post"]["description"]:
        collection["post"]["description"] += create_note
    action = paths["/api/v1/workspaces/{ws}/{kind}/{id}/{action}"]["post"]
    review_note = (" Runbooks support template-approve (independent current lead/admin) and template-retire (configure). "
                   "Both require IncidentTemplateReview reason and If-Match. Approved template contents are immutable; "
                   "revisions are new drafts. Retirement preserves previously created incident provenance. "
                   "Current scope, reviewer eligibility, expiry and version are rechecked before cached template replay.")
    if review_note not in action["description"]:
        action["description"] += review_note

    count = {"type": "integer", "minimum": 0, "maximum": 2000}
    item = obj({
        "id": {"type": "string"}, "name": {"type": "string"}, "site": {"type": "string"},
        "group": {"enum": ["logs", "metric_condition", "metric_coverage"]},
        "configuration": {"type": "string"}, "evaluation": {"type": "string"},
        "evaluated_at": {"type": "string", "description": "Retained RFC3339 clock, or empty if unobserved."},
        "coverage": {"type": "string"},
        "evaluation_freshness_seconds": {"const": 900},
    }, ["id", "name", "site", "group", "configuration", "evaluation", "evaluated_at"])
    result = obj({
        "items": {"type": "array", "maxItems": 2000, "items": item},
        "counts": obj({name: count for name in ["total", "enabled", "disabled", "errors", "unknown_or_stale"]}),
        "complete": {"type": "boolean"}, "as_of": clock,
        "scan_limit_per_family": {"const": 1000}, "max_items": {"const": 2000},
        "measurement_note": {"type": "string"},
    })
    responses = {"200": {"description": "Visible configuration/evaluation evidence; incomplete counts are lower bounds",
                         "content": {"application/json": {"schema": result}}}}
    for code in ["400", "401", "403", "404", "409", "412", "500", "503"]:
        responses[code] = {"description": "Bounded input, current authority, conflict or dependency failure",
                           "content": {"application/json": {"schema": ref("Problem")}}}
    paths["/api/v1/workspaces/{ws}/alerts/rule-health"] = {"get": {
        "operationId": "alertRuleHealth", "summary": "Scoped alert rule configuration and evaluation health",
        "description": ("Bounded current workspace/site configuration/evaluation evidence for log rules and "
                        "numeric/evidence-gap policies. No query parameters. At most 1000 log records and 1000 "
                        "connectors scanned, at most 2000 items. complete=false denotes truncated/inaccessible "
                        "binding lower bounds. Enabled configuration does not prove successful evaluation or "
                        "monitoring coverage. Log complete evaluations older than 900 seconds are stale; numeric "
                        "freshness uses rule MaxAgeSeconds. Disabled/inactive configuration, evaluation errors, "
                        "stale/unobserved evidence and insufficient coverage remain distinct. Maintenance suppression "
                        "affects alert routing; it is not an evaluation error or an inactive rule count. "
                        "Current authority is rechecked before response."),
        "parameters": [{"name": "ws", "in": "path", "required": True, "schema": uuid}],
        "security": [{"session": []}], "responses": responses,
    }}

    schemas["LogExplorerAnalyticsQuery"] = obj({
        "q": string(4096), "from": clock, "to": clock, "as_of": clock,
        "case_sensitive": {"type": "boolean"},
        "bucket_seconds": {"type": "integer", "minimum": 60, "maximum": 86400},
    })
    overview = paths["/api/v1/workspaces/{ws}/logs/analytics/overview"]["get"]
    media = overview["responses"]["200"]["content"]["application/json"]
    # Several legacy log operations share their generic schema object in memory.
    # Copy before adding overview-only metadata so other responses stay unchanged.
    media["schema"] = deepcopy(media["schema"])
    media["schema"].setdefault("properties", {})["query"] = ref("LogExplorerAnalyticsQuery")
    if "query" not in media["schema"].setdefault("required", []):
        media["schema"]["required"].append("query")
    overview["description"] = ("Exact stored-event analytics include the executed q/from/to/as_of/case_sensitive "
                               "and bucket_seconds metadata. The explorer histogram must match the search snapshot "
                               "and reject incomplete counts or mismatched context. Returned-page field statistics "
                               "describe that page only; they are not query-wide field aggregates.")

    severity = obj({"timestamp": clock, "severity": {"enum": ["emergency", "alert", "critical", "error", "warning", "notice", "info", "debug", "unknown"]}, "count": {"type": "integer", "minimum": 0}})
    media["schema"]["properties"]["severity_timeline"] = {"type": "array", "maxItems": 4518, "items": severity}
    overview["description"] += " Severity buckets reconcile with each independent total bucket. Detection markers in the UI reference only returned events in the visible metadata page."
    schemas["LogPattern"] = obj({
        "id": {"type": "string", "pattern": "^[a-f0-9]{64}$"}, "template": string(16384), "application": string(256),
        "count": {"type": "integer", "minimum": 1, "maximum": 5000}, "rarity_bits": {"type": "number", "minimum": 0},
        "event_ids": {"type": "array", "maxItems": 5, "items": uuid},
        "timeline": {"type": "array", "minItems": 24, "maxItems": 24, "items": {"type": "integer", "minimum": 0}},
    })
    schemas["LogPatterns"] = obj({
        "items": {"type": "array", "maxItems": 5000, "items": ref("LogPattern")}, "examined": {"type": "integer", "minimum": 0, "maximum": 5000},
        "complete": {"type": "boolean"}, "as_of": clock, "query": ref("LogExplorerAnalyticsQuery"),
        "method": {"const": "fixed_lexical_fingerprint_v1"}, "limit": {"const": 5000}, "rarity_basis": string(256),
    })
    # Pattern query bindings have no histogram bucket size.
    schemas["LogPatternQuery"] = deepcopy(schemas["LogExplorerAnalyticsQuery"])
    del schemas["LogPatternQuery"]["properties"]["bucket_seconds"]
    schemas["LogPatternQuery"]["required"].remove("bucket_seconds")
    schemas["LogPatterns"]["properties"]["query"] = ref("LogPatternQuery")
    search = paths["/api/v1/workspaces/{ws}/logs/search"]["get"]
    patterns = deepcopy(search)
    patterns["operationId"] = "logsPatterns"
    patterns["description"] = "Deterministic fixed lexical fingerprints for at most 5,000 unique indexed events / 25 pages under 15 seconds. No page cursor. Completeness and frequency-derived rarity describe only examined events; not ML or a historical anomaly score. Current authority is rechecked before output."
    patterns["parameters"] = [p for p in patterns.get("parameters", []) if p["name"] not in {"cursor", "format", "saved_search_id"}]
    patterns["responses"]["200"] = {"description": "Scoped bounded pattern scan", "content": {"application/json": {"schema": ref("LogPatterns")}}}
    paths["/api/v1/workspaces/{ws}/logs/patterns"] = {"get": patterns}
    paths["/api/v1/workspaces/{ws}/logs/tail"] = {"get": {
        "operationId": "logsTail", "tags": ["logs"], "security": [{"session": []}],
        "description": "Authenticated SSE snapshot event every 2 seconds with newest 100 query matches, overflow, completeness, as_of and q/hours/case_sensitive bindings. Five-minute connections, independent 2-stream concurrency bound, session and current membership/site rechecks before every output; no durable resume or lossless claim. Raw originals excluded. Client reconnects with backoff; freeze uses existing audited original-evidence acquisition.",
        "parameters": [{"name": "ws", "in": "path", "required": True, "schema": uuid}, {"name": "hours", "in": "query", "required": True, "schema": {"type": "integer", "minimum": 1, "maximum": 744}}, {"name": "q", "in": "query", "schema": string(4096)}, {"name": "case_sensitive", "in": "query", "schema": {"type": "boolean"}}],
        "responses": {"200": {"description": "SSE snapshot data is JSON: events (up to 100 normalized events), as_of, complete, overflow, limit=100, query={q,hours,case_sensitive}.", "content": {"text/event-stream": {"schema": {"type": "string"}}}}, **{str(code): {"description": description} for code, description in [(400,"Invalid query"),(401,"Session required"),(403,"Scope denied"),(409,"Workspace paused"),(429,"Two live streams already active"),(503,"Log index unavailable")]}}}
    }
