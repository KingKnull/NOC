import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]


class ServiceDiagnosticsContract(unittest.TestCase):
    def test_service_profile_is_read_only_bounded_and_available_in_response_context(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        schemas = contract["components"]["schemas"]
        operation = contract["paths"]["/api/v1/workspaces/{ws}/connectors/{id}/diagnostics"]["get"]
        self.assertEqual({p["name"] for p in operation["parameters"]}, {"ws", "id"})
        self.assertEqual(operation["security"], [{"session": []}])
        self.assertEqual(operation["responses"]["200"]["content"]["application/json"]["schema"], {"$ref": "#/components/schemas/ServiceDiagnostics"})
        diagnostic = schemas["ServiceDiagnostics"]
        self.assertFalse(diagnostic["additionalProperties"])
        self.assertEqual(diagnostic["properties"]["stages"]["minItems"], 4)
        self.assertEqual(diagnostic["properties"]["stages"]["maxItems"], 4)
        self.assertEqual(set(schemas["ServiceProbeStage"]["properties"]["stage"]["enum"]), {"dns", "tcp", "tls", "http"})
        for key in ("receipt_id", "observed_at", "received_at", "coverage_state", "outcome"):
            self.assertIn(key, schemas["ServiceProbeStage"]["required"])
        self.assertEqual(schemas["ResponseContext"]["properties"]["service_diagnostics"]["maxItems"], 5)
        self.assertIn("probe_service", schemas["NumericPolicyValidation"]["properties"]["template"]["enum"])
        fields = schemas["ServiceProbeEvidence"]["properties"]["fields"]
        self.assertFalse(fields["additionalProperties"])
        self.assertNotIn("response_body", fields["properties"])
        self.assertNotIn("verification_error", fields["properties"])

    def test_external_signal_kind_remains_optional_with_explicit_semantics(self):
        contract = json.loads((ROOT / "api/openapi.json").read_text())
        event = contract["components"]["schemas"]["Event"]
        self.assertNotIn("signal_kind", event["required"])
        self.assertEqual(event["properties"]["signal_kind"]["enum"], ["availability", "performance", "security"])
        self.assertIn("omission preserves legacy availability", event["properties"]["signal_kind"]["description"])


if __name__ == "__main__":
    unittest.main()
