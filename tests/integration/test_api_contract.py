import json
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]


class APIContract(unittest.TestCase):
    def test_log_attack_mapping_is_read_only_reference_metadata(self):
        contract = json.loads((ROOT / 'api/openapi.json').read_text())
        schemas = contract['components']['schemas']
        mapping = schemas['LogAttackMapping']
        self.assertTrue(mapping['readOnly'])
        self.assertIn('source_commit', mapping['required'])
        self.assertEqual(mapping['properties']['status']['enum'], ['mapped', 'unmapped'])
        catalogue = contract['paths']['/api/v1/workspaces/{ws}/logs/catalogue']['get']
        items = catalogue['responses']['200']['content']['application/json']['schema']['properties']['items']
        self.assertEqual(items['items']['$ref'], '#/components/schemas/LogMappedCatalogueRule')
        self.assertIn('Strip that annotation', schemas['LogMappedCatalogueRule']['description'])

    def test_counter_rate_contract_preserves_optional_gauge_mode_and_unknown_values(self):
        contract = json.loads((ROOT / 'api/openapi.json').read_text())
        schemas = contract['components']['schemas']
        rule = schemas['MetricConditionRule']
        self.assertNotIn('counter_rate', rule['required'])
        self.assertEqual(rule['properties']['counter_rate'], {'$ref': '#/components/schemas/MetricCounterRatePolicy'})
        policy = schemas['MetricCounterRatePolicy']
        self.assertEqual(set(policy['required']), {'scale_numerator', 'scale_denominator'})
        self.assertFalse(policy['additionalProperties'])
        for scale in policy['properties'].values():
            self.assertEqual(scale, {'type': 'integer', 'minimum': 1, 'maximum': 1000000000})
        evidence = schemas['MetricCounterRateEvidence']
        self.assertFalse(evidence['additionalProperties'])
        for key in ('counter', 'previous_counter', 'delta', 'interval_nanoseconds', 'rate_exact'):
            self.assertIn(key, evidence['required'])
            self.assertEqual(evidence['properties'][key], {'type': 'string'})
        self.assertEqual(schemas['NumericBacktestPoint']['properties']['value']['type'], ['number', 'null'])
        for name in ('NumericBacktestPoint', 'NumericBacktestEvent', 'NumericBacktestFinalState'):
            self.assertIn('counter_rate', schemas[name]['properties'])
            self.assertNotIn('counter_rate', schemas[name]['required'])
        op = contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/condition-backtest']['post']
        for text in ('exact uint64', 'rational', 'reject noninteger', 'without fabricating zero', 'no policy'):
            self.assertIn(text, op['description'].lower())

    def test_telemetry_admission_snapshot_is_read_only_and_restricts_workspace_usage(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/admission-capacity']['get']
        for text in ('If-Match','no query','after the workspace lock','workspace=null','site-scoped','no quota debit','no migration','no reset','not a batch','configured budgets'):
            # The description states the detailed constraints without deriving
            # live qualification from this source contract.
            if text=='not a batch': self.assertIn('does not mean a batch',op['description'].lower())
            elif text=='no reset': self.assertIn('reset/bypass',op['description'])
            elif text=='configured budgets': self.assertIn('budgets do not prove',op['description'].lower())
            else: self.assertIn(text.lower(),op['description'].lower())
        report=contract['components']['schemas']['TelemetryAdmissionCapacity']
        self.assertFalse(report['additionalProperties'])
        self.assertEqual(report['properties']['operational_changes'],{'const':False})
        self.assertEqual(report['properties']['admission_status'],{'const':'not_attempted'})
        self.assertEqual(report['allOf'][0]['then']['properties']['workspace'],{'type':'null'})
        for status in ('412','428','503'): self.assertIn(status,op['responses'])
        policy=contract['components']['schemas']['TelemetryCapacityPolicy']
        self.assertEqual(set(policy['required']),{'version','workspace','collector','series_retention_seconds'})
        ingest=contract['paths']['/api/v1/ingest/{connector}/telegraf']['post']
        self.assertIn('Retry-After',ingest['responses']['429']['headers'])
        self.assertIn('422',ingest['responses'])
        for text in ('no refund','2000','256 KiB','no reset','preserve original','do not configure telegraf to discard'):
            self.assertIn(text.lower(),ingest['description'].lower())

    def test_numeric_policy_backtest_preserves_history_scope_and_simulation_boundary(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/condition-backtest']['post']
        request=op['requestBody']['content']['application/json']['schema']
        self.assertEqual(set(request['required']),{'rules_json','collector_definition_hash','history_json'})
        self.assertFalse(request['additionalProperties'])
        self.assertEqual(request['properties']['history_json']['maxLength'],262144)
        for text in ('CSRF','If-Match','before export','2 MiB','nanosecond','shared live','trailing','truncation','outside the operational transaction','no policy','operator_supplied_unverified','no database migration'):
            self.assertIn(text.lower(),op['description'].lower())
        report=contract['components']['schemas']['NumericPolicyBacktest']
        self.assertFalse(report['additionalProperties'])
        self.assertEqual(report['properties']['operational_changes'],{'const':False})
        self.assertEqual(report['properties']['evaluation_status'],{'const':'simulation_only'})
        self.assertEqual(report['properties']['event_limit_per_rule'],{'const':100})
        self.assertEqual(report['properties']['point_limit_per_rule'],{'const':200})
        history=contract['components']['schemas']['NumericPolicyHistory']
        self.assertEqual(history['properties']['initial_state'],{'const':'unobserved'})
        self.assertFalse(history['properties']['frames']['items']['additionalProperties'])
        for key in ('412','428'): self.assertIn(key,op['responses'])

    def test_numeric_policy_validation_is_exact_scoped_and_has_no_operational_effects(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/condition-validate']['post']
        request=op['requestBody']['content']['application/json']['schema']
        self.assertEqual(set(request['required']), {'rules_json','collector_definition_hash'})
        self.assertFalse(request['additionalProperties'])
        self.assertEqual(request['properties']['rules_json']['maxLength'],16000)
        for text in ('CSRF','If-Match','duplicate/case-aliased','no sample preview or historical backtest','idempotency cache','current database schema is 021'):
            self.assertIn(text.lower(),op['description'].lower())
        result=contract['components']['schemas']['NumericPolicyValidation']
        self.assertFalse(result['additionalProperties'])
        self.assertEqual(result['properties']['policy_status'],{'const':'not_proposed'})
        self.assertEqual(result['properties']['evaluation_status'],{'const':'not_evaluated'})
        for field in ('connector_version','asset_id','source_asset_id','rules_json_sha256','canonical_rules_json','canonical_rules_sha256'):
            self.assertIn(field,result['required'])
    def test_backout_contract_preserves_current_and_original_data_and_cannot_release(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        for action in ('propose','approve','authority','claim','report'):
            op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-'+action]['post']
            request=op['requestBody']['content']['application/json']['schema']
            self.assertFalse(request['additionalProperties'])
            for text in ['ACTUAL','fences admission','operator_report_only','retry never renews','current database schema is 021']:
                self.assertIn(text.lower(),op['description'].lower())
        plan=contract['components']['schemas']['CollectorBackoutPlan']
        self.assertFalse(plan['additionalProperties'])
        for name in ('quarantine_authority_id','quarantine_report_sha256','current_snapshot_sha256','current_tree_sha256','original_native_sha256'):
            self.assertIn(name,plan['required'])
        self.assertEqual(plan['properties']['restore_action'],{'const':'restore_original_keep_fenced'})
        self.assertEqual(plan['properties']['duplicate_delivery_status'],{'const':'unverified'})
        self.assertIn('backout',contract['components']['schemas']['CollectorHostAuthoritySource']['properties']['operation']['enum'])
    def test_consumed_backout_retry_binds_local_evidence_and_keeps_qualification_separate(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-claim-review']['post']
        request=op['requestBody']['content']['application/json']['schema']
        self.assertFalse(request['additionalProperties'])
        self.assertEqual(set(request['required']),{'repair_id','plan_sha256','authority_id','claim_nonce','evidence_json','evidence_sha256'})
        for text in ['expired consumed backout','operator_report_only','100-attempt','cached retries','current uncommitted spool layout']:
            self.assertIn(text.lower(),op['description'].lower())
        source=contract['components']['schemas']['CollectorHostAuthoritySource']
        self.assertIn('backout_retry',source['properties']);self.assertNotIn('backout_retry',source['required'])
        proof=contract['components']['schemas']['CollectorBackoutRetryEvidence']
        self.assertEqual(proof['properties']['outcome'],{'const':'backout_not_observed_keep_fenced'})
        review=contract['components']['schemas']['CollectorBackoutRetryReview']
        self.assertFalse(review['additionalProperties'])
        self.assertEqual(review['properties']['decision_authority'],{'const':'fresh_backout_capture_only'})

    def test_consumed_release_review_contract_requires_exact_prior_claim_and_operator_evidence(self):
        contract=json.loads((ROOT/'api/openapi.json').read_text())
        op=contract['paths']['/api/v1/workspaces/{ws}/connectors/{id}/collector-repair-claim-review']['post']
        body=op['requestBody']['content']['application/json']['schema']
        self.assertFalse(body['additionalProperties'])
        self.assertEqual(set(body['required']),{'repair_id','plan_sha256','execution_sha256','authority_id','claim_nonce','review_sha256','review_evidence','local_fence_release_status'})
        self.assertEqual(body['properties']['local_fence_release_status'],{'const':'not_committed_block_verified'})
        result=contract['components']['schemas']['CollectorHostClaimReview']
        self.assertFalse(result['additionalProperties'])
        self.assertEqual(result['properties']['verification_status'],{'const':'operator_report_only'})
        self.assertEqual(result['properties']['decision_authority'],{'const':'fresh_release_capture_only'})
        for text in ['expired consumed release claim','retains the original claim','not independent host proof','does not mutate spool data']:
            self.assertIn(text,op['description'])
        headers={p['name']:p for p in op['parameters']}
        self.assertTrue(headers['If-Match']['required']);self.assertTrue(headers['X-CSRF-Token']['required'])

    def test_collector_repair_contract_keeps_host_execution_and_recovery_unverified(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        for suffix in ("fence", "refresh", "propose", "approve", "execution", "release", "cancel"):
            operation = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/collector-repair-" + suffix]["post"]
            body = operation["requestBody"]["content"]["application/json"]["schema"]
            self.assertFalse(body["additionalProperties"])
            for text in ("monotonic repair generation", "Session/role/site are rechecked", "No-change cancellation is forbidden after any approval", "Queue emptiness, local fencing and service recovery remain unverified", "No local command, replay, deletion or quarantine is executed", "Cached outcomes require the current record/binding/member eligibility"):
                self.assertIn(text, operation["description"])
            self.assertIn("412", operation["responses"])
        telemetry = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/telemetry"]["get"]
        self.assertIn("repair_fenced", telemetry["responses"]["200"]["content"]["application/json"]["schema"]["properties"]["heartbeat_status"]["enum"])

    def test_collector_replay_review_is_bounded_snapshot_evidence_without_admission_or_approval(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/replay-review"]["post"]
        body = operation["requestBody"]["content"]["application/json"]["schema"]
        self.assertEqual(body["required"], ["collector_definition_hash", "batch_json"])
        self.assertFalse(body["additionalProperties"])
        self.assertEqual(body["properties"]["batch_json"]["maxLength"], 65536)
        review = contract["components"]["schemas"]["CollectorReplayReview"]
        self.assertFalse(review["additionalProperties"])
        props = review["properties"]
        self.assertEqual(props["admission_status"], {"const": "not_attempted"})
        self.assertEqual(props["repair_authorization"], {"const": "not_granted"})
        self.assertEqual(props["local_backlog_age_status"], {"const": "unverified"})
        self.assertEqual(review["allOf"][0]["else"]["properties"]["numeric_sample_count"], {"type": "null"})
        for text in ["Session/role/site are rechecked", "syntax/normalization passed only", "not persisted or cached", "native-WAL export"]:
            self.assertIn(text.lower(), operation["description"].lower())
        self.assertIn("412", operation["responses"])

    def test_collector_admission_contract_preserves_atomic_operational_and_partial_store_outcomes(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/api/v1/ingest/{connector}/telegraf"]["post"]
        self.assertIn("409", operation["responses"])
        self.assertIn("412", operation["responses"])
        for text in ["one workspace domain transaction", "active credential hash and credential generation", "rolls back all operational changes", "raw store writes may remain", "Pending proposals", "Existing profiles/receipts are not rewritten"]:
            self.assertIn(text, operation["description"])
        observations = contract["paths"]["/api/v1/ingest/{connector}/observations"]["post"]["requestBody"]["content"]["application/json"]["schema"]["properties"]["observations"]["items"]
        self.assertFalse(observations["additionalProperties"])
        self.assertNotIn("collector_definition_hash", observations["properties"])
        coverage = contract["paths"]["/api/v1/workspaces/{ws}/assets/{id}/coverage"]["get"]["description"]
        self.assertIn("before_collector_configuration", coverage)
        self.assertIn("collector_configuration_unverified", coverage)
        history = contract["paths"]["/api/v1/workspaces/{ws}/assets/{id}/coverage-history"]["get"]["description"]
        self.assertIn("empty for legacy/source-neutral receipts", history)

    def test_collector_freshness_contract_keeps_unknown_age_and_approved_identity_explicit(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/telemetry"]["get"]
        result = operation["responses"]["200"]["content"]["application/json"]["schema"]
        self.assertFalse(result["additionalProperties"])
        for field in ["connector_id", "asset_id", "definition_hash", "revision", "as_of", "sample_freshness"]:
            self.assertIn(field, result["required"])
        freshness = contract["components"]["schemas"]["CollectorSampleFreshness"]
        self.assertFalse(freshness["additionalProperties"])
        self.assertEqual(freshness["properties"]["local_backlog_age_status"], {"const": "unverified"})
        self.assertEqual(freshness["properties"]["ingress_max_sample_age_seconds"], {"const": 86400})
        conditional = freshness["allOf"][0]
        self.assertEqual(conditional["if"]["properties"]["status"]["enum"], ["not_observed", "clock_unverified"])
        self.assertEqual(conditional["then"]["properties"]["age_seconds"], {"type": "null"})
        self.assertEqual(conditional["else"]["properties"]["age_seconds"], {"type": "number", "minimum": 0})
        for statement in ["Newest accepted source age is distinct", "legacy unbound metadata", "Matching API/console builds"]:
            self.assertIn(statement, operation["description"])
        self.assertIn("412", operation["responses"])

    def test_readiness_challenge_is_optional_and_binds_only_a_checked_response(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/health/ready"]["get"]
        header = next(p for p in operation["parameters"] if p["name"] == "X-NOC-Health-Challenge")
        self.assertEqual(header["in"], "header")
        self.assertFalse(header["required"])
        self.assertEqual(header["schema"]["pattern"], "^[0-9a-f]{64}$")
        success = operation["responses"]["200"]["content"]["application/json"]["schema"]
        self.assertEqual(success["properties"]["health_protocol"]["const"], "challenge-v1")
        self.assertEqual(success["dependentRequired"]["health_challenge"], ["health_protocol"])
        self.assertIn("400", operation["responses"])
        self.assertIn("503", operation["responses"])
        self.assertIn("not the truth of the underlying device/service state", operation["description"])

    def test_bulk_triage_binds_explicit_versions_retry_identity_and_partial_outcomes(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        op = contract["paths"]["/api/v1/workspaces/{ws}/alerts/bulk-triage"]["post"]
        headers = {p["name"]: p for p in op["parameters"]}
        self.assertTrue(headers["Idempotency-Key"]["required"])
        body = op["requestBody"]["content"]["application/json"]["schema"]
        self.assertEqual(body["properties"]["items"]["maxItems"], 50)
        self.assertEqual(body["properties"]["items"]["items"]["required"], ["id", "version"])
        self.assertEqual(body["allOf"][0]["then"]["required"], ["owner_id"])
        outcome = contract["components"]["schemas"]["AlertTriageOutcome"]
        self.assertEqual(outcome["properties"]["status"]["enum"], ["applied", "conflict", "unavailable"])
        self.assertNotIn("summary", outcome["properties"])
        for text in ["Dependency failure rolls back", "Cached failures stay frozen", "Current actor role/site", "historical commit evidence"]:
            self.assertIn(text, op["description"])

    def test_collection_ordering_declares_query_bound_cursors_and_explicit_deadline_scope(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/api/v1/workspaces/{ws}/{kind}"]["get"]
        parameters = {p["name"]: p for p in operation["parameters"]}
        self.assertEqual(parameters["sort"]["schema"]["enum"], ["id", "priority", "age", "owner", "updated", "deadline"])
        cursor = parameters["cursor"]["schema"]
        self.assertEqual(cursor["maxLength"], 4096)
        self.assertEqual(len(cursor["oneOf"]), 2)
        self.assertIn("pattern", cursor["oneOf"][0])
        self.assertIn("q1", cursor["oneOf"][1]["pattern"])
        self.assertEqual(contract["components"]["schemas"]["Page"]["properties"]["next_cursor"], cursor)
        for statement in ["deadline applies only to alerts", "caller identity/role/state/sites", "original deadline", "no immutable snapshot"]:
            self.assertIn(statement, operation["description"])

    def test_incident_readiness_contract_distinguishes_partial_review_and_evidence_metadata(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        context = schemas["ResponseContext"]
        self.assertEqual(context["allOf"][0]["then"]["required"], ["incident_response"])
        readiness = schemas["IncidentResponseReadiness"]
        self.assertFalse(readiness["additionalProperties"])
        recovery = readiness["properties"]["recovery"]["properties"]
        self.assertEqual(recovery["restoration"]["properties"]["status"]["enum"], ["missing", "recorded", "restricted", "historical"])
        self.assertEqual(set(recovery["restoration"]["properties"]), {"status", "at", "current"})
        review = recovery["signal_review"]
        self.assertEqual(review["allOf"][0]["else"], {"not": {"required": ["grouped"]}})
        self.assertNotIn("group_review_hash", review["properties"])
        commitments = schemas["ResponseCommitments"]["properties"]
        self.assertEqual(commitments["items"]["maxItems"], 20)
        self.assertEqual(commitments["total"]["maximum"], 201)
        self.assertEqual(commitments["next_due"]["anyOf"][1], {"type": "null"})

    def test_paging_reconciliation_contract_preserves_distinct_delivery_and_review(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        proposal = schemas["PagingReconciliationProposal"]
        self.assertEqual(proposal["properties"]["gateway_contract"]["const"], "delivery-id-v2")
        self.assertFalse(proposal["additionalProperties"])
        approval = schemas["PagingReconciliationApproval"]
        self.assertEqual(approval["required"], ["review_sha256", "duplicate_risk_acceptance"])
        self.assertEqual(approval["properties"]["duplicate_risk_acceptance"]["maxLength"], 4000)
        record = schemas["PagingReconciliationRecord"]["properties"]
        self.assertEqual(record["delivery_history"]["maxItems"], 64)
        gateway = schemas["PagingGatewayRequestV2"]
        self.assertIn("notification_id", gateway["required"])
        self.assertIn("delivery_id", gateway["required"])
        self.assertEqual(gateway["properties"]["stage"]["const"], 2)
        callback = contract["paths"]["/api/v1/callbacks/{gateway}"]["post"]
        self.assertIn("delivery_id", callback["requestBody"]["content"]["application/json"]["schema"]["properties"])
        self.assertIn("Omission always means the original", callback["description"])

    def test_numeric_rules_require_explicit_windows_identity_and_uncertainty(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        rule = schemas["MetricConditionRule"]
        self.assertFalse(rule["additionalProperties"])
        self.assertEqual(set(rule["required"]), set(rule["properties"]) - {"gap_alarm", "counter_rate", "rate_of_change", "enum_state", "compound"})
        self.assertEqual(rule["properties"]["fire_seconds"]["minimum"], 0)
        self.assertEqual(rule["properties"]["max_age_seconds"]["minimum"], 60)
        context = schemas["MetricConditionContext"]
        self.assertEqual(context["properties"]["items"]["maxItems"], 30)
        item = context["properties"]["items"]["items"]["properties"]
        self.assertEqual(item["value"]["type"], ["number", "null"])
        self.assertIn("trust_state", item)
        self.assertEqual(schemas["MetricConditionProposal"]["properties"]["rules_json"]["maxLength"], 16000)
        operation = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/conditions"]["get"]
        self.assertIn("Missing selected values stay unknown", operation["description"])

    def test_selected_numeric_coverage_is_optional_and_separate_from_thresholds(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        self.assertNotIn("gap_alarm", schemas["MetricConditionRule"]["required"])
        gap = schemas["MetricGapAlarmPolicy"]
        self.assertFalse(gap["additionalProperties"])
        self.assertEqual(gap["required"], ["enabled"])
        self.assertEqual(gap["allOf"][0]["then"]["properties"]["delay_seconds"]["minimum"], 60)
        item = schemas["MetricConditionContext"]["properties"]["items"]["items"]
        self.assertEqual(item["properties"]["coverage"]["$ref"], "#/components/schemas/MetricConditionCoverage")
        self.assertNotIn("coverage", item["required"])
        op = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/conditions"]["get"]
        self.assertIn("clock rollback cannot recover", op["description"])

    def test_every_implemented_route_has_unique_contract_operation(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        routes = re.findall(r'HandleFunc\("(GET|POST) ([^\"]+)"', (ROOT / "backend/internal/platform/server.go").read_text())
        operations = set()
        for method, path in routes:
            operation = contract["paths"][path][method.lower()]
            self.assertNotIn(operation["operationId"], operations)
            operations.add(operation["operationId"])
            for name in re.findall(r"\{([^}]+)\}", path):
                self.assertTrue(any(p["name"] == name and p["in"] == "path" and p["required"] for p in operation["parameters"]))
        self.assertEqual(contract["openapi"], "3.1.0")
        self.assertEqual(len(operations), len(routes))

    def test_paging_evidence_declares_bound_continuation_and_metadata_only_history(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        operation = contract["paths"]["/api/v1/workspaces/{ws}/notifications/{id}/paging-evidence"]["get"]
        parameters = {p["name"]: p for p in operation["parameters"]}
        self.assertEqual(parameters["cursor"]["schema"]["maxLength"], 4096)
        schema = contract["components"]["schemas"]["PagingEvidence"]
        self.assertFalse(schema["additionalProperties"])
        self.assertEqual(schema["properties"]["deliveries"]["maxItems"], 65)
        self.assertEqual(schema["properties"]["events"]["properties"]["items"]["maxItems"], 50)
        event = contract["components"]["schemas"]["PagingEventEvidence"]
        self.assertFalse(event["additionalProperties"])
        self.assertEqual(event["properties"]["delivery_binding"]["enum"], ["current", "historical", "unbound"])
        self.assertNotIn("body", event["properties"])
        for statement in ["both notification and source alert", "no immutable snapshot", "claims can lack results", "cannot fabricate gateway acceptance", "Legacy events"]:
            self.assertIn(statement, operation["description"])

    def test_connector_requires_bearer_and_mutations_declare_csrf(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        for path, methods in contract["paths"].items():
            if path.startswith("/api/v1/ingest/"):
                self.assertEqual(methods["post"]["security"], [{"connectorBearer": []}])
            if path.startswith("/api/v1/callbacks/"):
                self.assertEqual(methods["post"]["security"], [{"gatewayBearer": []}])
                self.assertEqual(contract["components"]["securitySchemes"]["gatewayBearer"]["scheme"], "bearer")
            if path.startswith("/api/v1/workspaces/") and "post" in methods:
                signed = {
                    "/api/v1/workspaces/{ws}/osquery/agent/submissions": ("osquery", "OsqueryAgentEnvelope"),
                    "/api/v1/workspaces/{ws}/zeek/sensor-submissions": ("zeek", "ZeekSensorEnvelope"),
                }
                if path in signed:
                    domain, schema = signed[path]
                    operation = methods["post"]
                    self.assertEqual(operation["security"], [])
                    self.assertEqual(operation["x-authentication"], {"type": "ed25519-envelope", "domain": domain, "minimum_tls": "1.3", "session_credentials": False, "max_envelope_bytes": 1048576})
                    self.assertTrue(operation["requestBody"]["required"])
                    self.assertEqual(operation["requestBody"]["content"]["application/json"]["schema"], {"$ref": "#/components/schemas/" + schema})
                    envelope = contract["components"]["schemas"][schema]
                    self.assertFalse(envelope["additionalProperties"])
                    self.assertIn("signature", envelope["required"])
                    self.assertEqual(envelope["properties"]["domain"], {"const": domain})
                    self.assertEqual(envelope["properties"]["signature"]["minLength"], 88)
                    continue
                self.assertTrue(any(p["name"] == "X-CSRF-Token" and p["required"] for p in methods["post"]["parameters"]))

    def test_recurring_calendar_contract_exposes_review_and_coverage_limits(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        rule = schemas["WeeklyDutyRule"]
        self.assertFalse(rule["additionalProperties"])
        self.assertIn("ambiguous_time", rule["required"])
        self.assertIn("nonexistent_time", rule["required"])
        self.assertEqual(rule["properties"]["interval_weeks"]["maximum"], 8)
        self.assertEqual(schemas["CompiledDutyCalendar"]["properties"]["occurrences"]["maxItems"], 366)
        draft = schemas["OncallScheduleDraft"]
        self.assertEqual(draft["oneOf"][1]["required"], ["recurrence_json", "calendar_preview_sha256"])
        projection = schemas["OncallCalendarProjection"]["properties"]
        self.assertFalse(projection["paging_routes_evaluated"]["const"])
        self.assertEqual(projection["limit"]["const"], 2048)
        query = contract["paths"]["/api/v1/workspaces/{ws}/oncall-calendar"]["get"]
        self.assertIn("413", query["responses"])

    def test_replacement_contract_requires_complete_reference_and_explicit_review(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        draft = schemas["OncallScheduleDraft"]
        self.assertEqual(draft["dependentRequired"]["replaces_id"], ["replaces_version", "cutover_at"])
        review = schemas["DutyReplacementReview"]
        self.assertFalse(review["additionalProperties"])
        self.assertEqual(review["properties"]["scope"]["const"], "approved_source_duty_replacement")
        self.assertIn("source_definition_sha256", review["required"])
        self.assertIn("replacement_definition_sha256", review["required"])
        approval = schemas["DutyReplacementApproval"]
        self.assertEqual(approval["required"], ["replacement_review_sha256"])
        self.assertEqual(approval["properties"]["gap_acceptance"]["maxLength"], 4000)
        record = schemas["DutyReplacementRecord"]["properties"]
        self.assertIn("replaced", record["duty_status"]["enum"])
        self.assertIn("routing_binding_version", record)

    def test_anomaly_detection_contract_is_deterministic_bounded_and_not_a_probability(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        base = "/api/v1/workspaces/{ws}/logs"
        create = contract["paths"][base + "/detectors"]["post"]
        body = create["requestBody"]["content"]["application/json"]["schema"]
        self.assertFalse(body["additionalProperties"])
        self.assertEqual(set(body["required"]), {"type", "window_seconds", "threshold", "min_samples"})
        self.assertEqual(
            body["properties"]["type"]["enum"],
            ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"],
        )
        # A detector definition cannot name a detector the deterministic core lacks,
        # and its windows are bounded so one cycle can never scan unbounded history.
        self.assertEqual(body["properties"]["window_seconds"]["minimum"], 10)
        self.assertEqual(body["properties"]["window_seconds"]["maximum"], 86400)
        self.assertEqual(body["properties"]["learning_seconds"]["maximum"], 2678400)
        self.assertEqual(body["properties"]["group_by"]["maxItems"], 4)
        self.assertEqual(body["properties"]["sequences"]["maxItems"], 8)
        self.assertEqual(body["properties"]["sequences"]["items"]["properties"]["steps"]["maxItems"], 8)
        sequence_step = body["properties"]["sequences"]["items"]["properties"]["steps"]["items"]
        self.assertFalse(sequence_step["additionalProperties"])
        # Enabling is an explicit, separate state field, not a valid creation state.
        self.assertEqual(body["properties"]["state"]["enum"], ["enabled", "disabled"])
        self.assertNotIn("state", body["required"])
        self.assertEqual(body["properties"]["threshold"]["exclusiveMinimum"], 0)
        for operation in [
            create,
            contract["paths"][base + "/detectors/{id}"]["put"],
            contract["paths"][base + "/detectors/{id}/evaluate"]["post"],
        ]:
            self.assertIn("administration/lead", operation["summary"])
            self.assertTrue(any(p["name"] == "X-CSRF-Token" and p["required"] for p in operation["parameters"]))
        # Evaluation is a bounded manual run that reuses the worker path, and it is
        # not a promise that detections appear immediately.
        evaluate = contract["paths"][base + "/detectors/{id}/evaluate"]["post"]
        self.assertIn("bounded evaluation cycle", evaluate["summary"])
        self.assertIn("exactly as the worker does", evaluate["summary"])
        feedback = contract["paths"][base + "/anomalies/{id}/feedback"]["post"]
        feedback_body = feedback["requestBody"]["content"]["application/json"]["schema"]
        self.assertFalse(feedback_body["additionalProperties"])
        self.assertEqual(
            feedback_body["properties"]["feedback"]["enum"],
            ["true_positive", "false_positive", "expected_behavior", "benign_anomaly", "needs_investigation"],
        )
        self.assertIn("never silently retrains", feedback["summary"])
        investigate = contract["paths"][base + "/anomalies/{id}/investigate"]["post"]
        self.assertIn("201", investigate["responses"])
        retrain = contract["paths"][base + "/baselines/{id}/retrain"]["post"]
        self.assertIn("No statistics are invented", retrain["summary"])
        for path in [
            base + "/anomaly-overview",
            base + "/anomalies",
            base + "/baselines",
            base + "/templates",
            base + "/anomaly-investigations",
        ]:
            operation = contract["paths"][path]["get"]
            self.assertNotIn("requestBody", operation)
        list_anomalies = contract["paths"][base + "/anomalies"]["get"]
        limits = {p["name"]: p["schema"] for p in list_anomalies["parameters"] if "schema" in p}
        self.assertEqual(limits["limit"]["maximum"], 500)
        self.assertEqual(limits["severity"]["enum"], ["info", "warning", "critical"])
        self.assertEqual(
            limits["type"]["enum"],
            ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"],
        )
        # ADR-011 wording is contractual, not decorative: read-only views must say
        # what the subsystem does not do, and that the score is not a probability.
        for path in [base + "/anomaly-overview", base + "/anomalies", base + "/detectors"]:
            description = contract["paths"][path]["get"]["summary"]
            self.assertIn("no machine learning", description)
            self.assertIn("ADR-011", description)
            self.assertIn("never a compromise probability", description)
        self.assertNotIn("Isolation Forest, LLM", create["summary"])

    def test_rate_of_change_telemetry_purge_and_service_slo_contracts(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        roc = schemas["MetricRateOfChangePolicy"]
        self.assertFalse(roc["additionalProperties"])
        self.assertEqual(roc["properties"]["mode"]["enum"], ["signed", "absolute"])
        purge = contract["paths"]["/api/v1/workspaces/{ws}/retention/telemetry-purge"]["post"]
        self.assertIn("412", purge["responses"])
        self.assertIn("503", purge["responses"])
        avail = contract["paths"]["/api/v1/workspaces/{ws}/services/{id}/availability"]["get"]
        self.assertEqual(avail["responses"]["200"]["content"]["application/json"]["schema"], {"$ref": "#/components/schemas/ServiceAvailabilityReport"})
        for slo_act in ("slo-propose", "slo-approve", "slo-retire"):
            op = contract["paths"][f"/api/v1/workspaces/{{ws}}/services/{{id}}/{slo_act}"]["post"]
            self.assertIn("412", op["responses"])
            self.assertTrue(any(p["name"] == "X-CSRF-Token" and p["required"] for p in op["parameters"]))
        report_enum = contract["paths"]["/api/v1/workspaces/{ws}/reports/{report}"]["get"]["parameters"][1]["schema"]["enum"]
        for expected_report in ("sla", "mttd", "noise", "paging"):
            self.assertIn(expected_report, report_enum)
        self.assertIn("MetricEnumStatePolicy", schemas)
        self.assertIn("MetricCompoundPolicy", schemas)
        self.assertEqual(schemas["MetricCompoundPolicy"]["properties"]["operator"]["enum"], ["all", "any", "at_least"])
        self.assertIn("enum", schemas["MetricConditionRule"]["properties"]["direction"]["enum"])
        self.assertIn("compound", schemas["MetricConditionRule"]["properties"]["direction"]["enum"])
        for get_path in ("/api/v1/workspaces/{ws}/suppressions", "/api/v1/workspaces/{ws}/incidents/{id}/root-cause"):
            self.assertIn("get", contract["paths"][get_path])
        for post_path in ("/api/v1/workspaces/{ws}/services/{id}/evaluate-burn-alert", "/api/v1/workspaces/{ws}/maintenance/simulate-impact"):
            op = contract["paths"][post_path]["post"]
            self.assertTrue(any(p["name"] == "X-CSRF-Token" and p["required"] for p in op["parameters"]))
