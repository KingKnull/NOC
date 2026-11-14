"""Explicit-file FIM API, extending the existing typed record transport."""
import copy


def add_sentinel_fim_api(contract, operation, param):
    schemas, paths = contract["components"]["schemas"], contract["paths"]
    ref = lambda n: {"$ref": "#/components/schemas/" + n}
    string = lambda size: {"type": "string", "maxLength": size}
    uuid = {"type": "string", "format": "uuid"}
    clock = {"type": "string", "format": "date-time"}
    digest = {"type": "string", "pattern": "^[a-f0-9]{64}$"}
    maybe_digest = {"type": "string", "pattern": "^([a-f0-9]{64})?$"}
    revision = {"type": "string", "pattern": "^[1-9][0-9]{0,19}$"}
    obj = lambda fields, required=None, extra=False: {"type": "object", "properties": fields, "required": list(fields) if required is None else required, "additionalProperties": extra}
    array = lambda item, maximum: {"type": "array", "items": item, "maxItems": maximum}
    for name, schema in schemas.items():
        yaml = schema.get("properties", {}).get("configuration_yaml")
        if name.startswith("Sentinel") and yaml:
            yaml["description"] = "Strict YAML, at most64KiB UTF8. Approved bounded collectors include optional dpkg software_inventory and explicit-file SHA256 file_integrity. Endpoint independently requires exact local file_integrity_paths authority. Managed YAML rejects local control_plane/queue/log_queue/records_queue/file_integrity_paths keys, aliases, unknown/duplicate fields and scalar coercion. Effective configuration defines SHA256."
    entry = {"id": {"type": "string", "pattern": "^[a-z][a-z0-9_.-]{0,63}$"}, "path": {**string(1024), "minLength": 2, "description": "Clean absolute UTF8 path; root, /proc, /sys, /dev and control characters forbidden."}, "state": {"enum": ["present", "missing", "unreadable", "unstable", "unsupported"]}, "reason": {"type": "string", "pattern": "^[a-z][a-z0-9_]{0,127}$"}}
    for field in ["parent_device", "parent_inode", "device", "inode", "size", "uid", "gid", "link_count", "mode", "modified_at", "changed_at", "sha256"]:
        entry[field] = string(64)
    schemas["SentinelFIMEntry"] = {**obj(entry, [k for k in entry if k != "reason"]), "description": "No file contents. Present requires canonical decimal metadata, four octal mode digits, UTC RFC3339Nano timestamps and SHA256. Size<=int64; UID/GID<=uint32. Non-present entries have empty file metadata/hash. Missing requires stable parent identity and absent reason; unreadable/unstable/unsupported require reason. Parent identity pair is either present or empty."}
    files = array(ref("SentinelFIMEntry"), 256)
    schemas["SentinelFIMCapture"] = {**obj({"hash_algorithm": {"const": "sha256"}, "policy_sha256": digest, "source_generation": maybe_digest, "state": {"enum": ["complete", "partial", "unavailable"]}, "reason": string(128), "files": files}, ["hash_algorithm", "policy_sha256", "source_generation", "state", "files"]), "description": "Unique IDs and paths matching approved scope. Complete requires nonempty present/missing entries, recomputed canonical generation and no reason. Partial has usable and failed entries; unavailable has no usable entries. Failed captures require reason and preserve every configured path."}
    legacy = copy.deepcopy(schemas["SentinelRecordRequest"])
    schemas["SentinelSoftwareRecordRequest"] = legacy
    fim_request = copy.deepcopy(legacy)
    fim_request["properties"].pop("software")
    fim_request["required"].remove("software")
    fim_request["properties"]["category"] = {"const": "file_integrity"}
    fim_request["properties"]["file_integrity"] = ref("SentinelFIMCapture")
    fim_request["required"].append("file_integrity")
    fim_request["description"] = "Strict canonical FIM original with exactly the file_integrity payload; software is absent. Shared durable events sequence, at most4MiB. Current and retained approved same-policy authority and capture eligibility required."
    schemas["SentinelFIMRecordRequest"] = fim_request
    schemas["SentinelRecordRequest"] = {"oneOf": [ref("SentinelSoftwareRecordRequest"), ref("SentinelFIMRecordRequest")], "description": "Exactly one category-specific payload; legacy software bytes are preserved."}
    schemas["SentinelRecordReceipt"]["properties"]["category"] = {"enum": ["software_inventory", "file_integrity"]}
    schemas["SentinelFIMHealth"] = obj({"observed_at": clock, "state": {"enum": ["starting", "captured", "partial", "unavailable", "queue_blocked"]}, "collection_state": {"enum": ["", "complete", "partial", "unavailable"]}, "reason": string(128), "file_count": {"type": "integer", "minimum": 0, "maximum": 256}, "policy_sha256": digest, "queue": ref("SentinelQueue")}, ["observed_at", "state", "collection_state", "file_count", "policy_sha256", "queue"])
    schemas["SentinelHeartbeat"]["properties"]["file_integrity"] = ref("SentinelFIMHealth")
    schemas["SentinelAgent"]["properties"]["reported_file_integrity"] = ref("SentinelFIMHealth")
    summary = {"id": uuid, "workspace_id": uuid, "agent_id": uuid, "asset_id": uuid, "site": string(128), "source_id": uuid, "version": {"type": "integer", "minimum": 1}, "observed_at": clock, "received_at": clock, "sha256": digest, "hash_algorithm": {"const": "sha256"}, "source_generation": maybe_digest, "policy_sha256": digest, "collection_state": {"enum": ["complete", "partial", "unavailable"]}, "reason": string(128), "file_count": {"type": "integer", "minimum": 1, "maximum": 256}, "state": {"enum": ["pending", "baselined"]}, "config_revision": revision, "config_sha256": digest, "configuration_proposed_by": uuid, "configuration_approved_by": uuid, "reviewed_by": uuid, "reviewed_at": clock, "review_reason": string(4000), "basis_snapshot_id": string(36)}
    required = [k for k in summary if k not in ["reason", "reviewed_by", "reviewed_at", "review_reason", "basis_snapshot_id"]]
    schemas["SentinelFIMSummary"] = obj(summary, required, True)
    schemas["SentinelFIMSnapshot"] = obj({**summary, "files": files}, required + ["files"], True)
    change = obj({"id": entry["id"], "path": entry["path"], "kinds": array({"enum": ["created", "missing", "replaced", "content_changed", "metadata_changed"]}, 5), "before": ref("SentinelFIMEntry"), "after": ref("SentinelFIMEntry")})
    schemas["SentinelFIMComparison"] = obj({"baseline_snapshot_id": string(36), "state": {"enum": ["available", "not_available"]}, "reason": {"enum": ["baseline_missing", "incomplete_snapshot", "scope_changed", "parent_changed"]}, "changes": array(change, 256)}, ["baseline_snapshot_id", "state", "changes"])
    schemas["SentinelFIMList"] = obj({"workspace_id": uuid, "agent_id": uuid, "asset_id": uuid, "site": string(128), "snapshots": array(ref("SentinelFIMSummary"), 16), "baseline_snapshot_id": string(36), "limitations": string(4096)})
    schemas["SentinelFIMDetail"] = obj({"snapshot": ref("SentinelFIMSnapshot"), "comparison": ref("SentinelFIMComparison"), "baseline_snapshot_id": string(36)}, ["snapshot", "comparison"])
    ws = [param("ws"), param("id")]
    base = "/api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity"
    paths[base] = {"get": operation("sentinelFIMList", "Current session/site/asset-authorized latest16 summaries ordered by actual receive time, plus independent baseline pointer. Retained observations remain readable after collector disable.", ref("SentinelFIMList"), ws)}
    paths[base + "/{snapshot}"] = {"get": operation("sentinelFIMDetail", "Validate exact protected original. Pending detail uses current reviewed baseline; approved detail retains its reviewed prior basis. No inferred absence for incomplete, changed policy/path set or changed parent identity. No actor or intermediate-history claim.", ref("SentinelFIMDetail"), ws + [param("snapshot")])}
    paths[base + "/{snapshot}/baseline"] = {"post": operation("sentinelFIMBaseline", "Current authorized lead/admin distinct from both configuration actors reviews a complete newer snapshot. Snapshot, pointer and audit commit atomically. Exact current actor/reason/version retry reconciles lost reply. Collection never advances baseline. Enabled current same-policy authority required; no filesystem mutation or incident/remediation.", ref("SentinelFIMDetail"), ws + [param("snapshot"), param("X-CSRF-Token", "header", string(256))], obj({"expected_version": {"type": "integer", "minimum": 1}, "reason": {**string(4000), "minLength": 1}}))}
    incident_reference = obj({"format": {"const": "aether/sentinel-fim-incident/v1"}, "workspace_id": uuid, "agent_id": uuid, "asset_id": uuid, "site": string(128), "snapshot_id": uuid, "snapshot_version": {"type": "integer", "minimum": 1}, "snapshot_sha256": digest, "observed_at": clock, "basis_snapshot_id": uuid, "basis_sha256": digest, "basis_observed_at": clock, "baseline_reviewed_by": uuid, "policy_sha256": digest, "changed_path_count": {"type": "integer", "minimum": 1, "maximum": 256}, "reviewed_by": uuid, "reviewed_at": clock, "request_sha256": digest, "scope": string(512)})
    schemas["SentinelFIMIncidentReference"] = incident_reference
    schemas["SentinelFIMIncidentResult"] = obj({"incident": {"type": "object", "additionalProperties": True}, "reference": ref("SentinelFIMIncidentReference"), "replayed": {"type": "boolean"}})
    paths[base + "/{snapshot}/incidents"] = {"post": operation("sentinelFIMIncident", "Explicit current engineer/lead/admin reviews a complete nonempty stable-parent comparison to an independently reviewed retained baseline. Exact snapshot version/basis and key/body required. Revalidate current source/capture/policy, original/basis and configuration/reviewer eligibility before creation and retry. Existing incident ownership/lifecycle; server-generated IDs/hash references only, no file paths/contents, automatic alert/page, baseline advance or acquired evidence. Incident/reference/audit/change/idempotency commit together. Exact key retry fetches current authorized incident without duplicate even after baseline pointer advances; new requests with stale basis/version reject. Disable/revoke/site changes deny retries.", ref("SentinelFIMIncidentResult"), ws + [param("snapshot"), param("X-CSRF-Token", "header", string(256)), param("Idempotency-Key", "header", {**string(128), "minLength": 1})], obj({"expected_version": {"type": "integer", "minimum": 1}, "basis_snapshot_id": uuid, "summary": {**string(256), "minLength": 1}, "priority": {"enum": ["P1", "P2", "P3", "P4"]}, "reason": {**string(4000), "minLength": 1}}))}
    paths["/api/v1/sentinel/{ws}/agents/{id}/records"]["post"]["description"] = "Current direct mTLS admits approved bounded software/FIM captures under current enabled same-policy authority. Exact encrypted original fsync precedes category-specific snapshot/receipt/audit COMMIT. Exact replay retains receipt; conflicts reject. SQL failure retains orphan. Accepted capture confers no independent baseline/publication or filesystem action."
