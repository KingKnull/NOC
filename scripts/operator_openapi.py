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
