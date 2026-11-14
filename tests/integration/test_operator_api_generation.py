"""Regeneration must preserve the console's published operator contracts."""

from copy import deepcopy
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]


class OperatorAPIGeneration(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        directory = tempfile.TemporaryDirectory(prefix="noc-operator-api-")
        cls.addClassCleanup(directory.cleanup)
        cls.root = Path(directory.name)
        for name in ["scripts", "api", "backend/internal/dbschema"]:
            (cls.root / name).mkdir(parents=True)
        scripts = set((ROOT / "scripts").glob("*openapi.py"))
        scripts.add(ROOT / "scripts/generate-openapi.py")
        for source in scripts:
            shutil.copy2(source, cls.root / "scripts" / source.name)
        shutil.copy2(ROOT / "backend/internal/dbschema/schema.go",
                     cls.root / "backend/internal/dbschema/schema.go")
        cls.command = [sys.executable, str(cls.root / "scripts/generate-openapi.py")]
        subprocess.run(cls.command, check=True, capture_output=True, text=True)
        cls.contract = json.loads((cls.root / "api/openapi.json").read_text())

    def test_regeneration_keeps_operator_routes_and_consumer_metadata(self):
        paths = self.contract["paths"]
        health = paths["/api/v1/workspaces/{ws}/alerts/rule-health"]["get"]
        self.assertEqual(health["operationId"], "alertRuleHealth")
        self.assertEqual(health["security"], [{"session": []}])
        self.assertEqual([(p["name"], p["in"]) for p in health["parameters"]], [("ws", "path")])
        result = health["responses"]["200"]["content"]["application/json"]["schema"]
        self.assertEqual(result["properties"]["items"]["maxItems"], 2000)
        self.assertTrue({"items", "counts", "complete", "as_of"}.issubset(result["required"]))
        collection = paths["/api/v1/workspaces/{ws}/{kind}"]
        filters = {p["name"]: p for p in collection["get"]["parameters"] if p["in"] == "query"}
        for name in ["owner_id", "priority", "rule_id", "group"]:
            self.assertIn(name, filters)
            self.assertFalse(filters[name]["required"])
        self.assertEqual(filters["group"]["schema"]["enum"], ["logs", "metric_condition", "metric_coverage"])
        schemas = self.contract["components"]["schemas"]
        self.assertFalse(schemas["IncidentTemplateDraft"]["additionalProperties"])
        self.assertEqual(schemas["IncidentTemplateDraft"]["properties"]["record_type"], {"const": "incident_template"})
        self.assertEqual(set(schemas["IncidentTemplateApplication"]["required"]), {"template_id", "template_version"})
        self.assertIn("IncidentTemplateApplication", collection["post"]["description"])
        action = paths["/api/v1/workspaces/{ws}/{kind}/{id}/{action}"]["post"]
        self.assertIn("template-approve", action["description"])
        self.assertIn("template-retire", action["description"])
        overview = paths["/api/v1/workspaces/{ws}/logs/analytics/overview"]["get"]
        schema = overview["responses"]["200"]["content"]["application/json"]["schema"]
        self.assertEqual(schema["properties"]["query"], {"$ref": "#/components/schemas/LogExplorerAnalyticsQuery"})
        self.assertEqual(set(schemas["LogExplorerAnalyticsQuery"]["required"]),
                         {"q", "from", "to", "as_of", "case_sensitive", "bucket_seconds"})

    def test_operator_helper_is_idempotent_and_does_not_change_other_families(self):
        spec = importlib.util.spec_from_file_location("operator_api", ROOT / "scripts/operator_openapi.py")
        helper = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(helper)
        contract = deepcopy(self.contract)
        helper.add_operator_api(contract)
        self.assertEqual(contract, self.contract)
        helper.add_operator_api(contract)
        self.assertEqual(contract, self.contract)
        # Exercise the legacy in-memory response alias used by log_openapi.
        overview = contract["paths"]["/api/v1/workspaces/{ws}/logs/analytics/overview"]["get"]
        search = contract["paths"]["/api/v1/workspaces/{ws}/logs/search"]["get"]
        shared = {"type": "object", "additionalProperties": True}
        overview["responses"]["200"]["content"]["application/json"]["schema"] = shared
        search["responses"]["200"]["content"]["application/json"]["schema"] = shared
        untouched = deepcopy(search)
        helper.add_operator_api(contract)
        self.assertEqual(search, untouched)
        self.assertNotIn("properties", shared)

    def test_running_the_full_generator_twice_preserves_exact_output(self):
        first = (self.root / "api/openapi.json").read_bytes()
        subprocess.run(self.command, check=True, capture_output=True, text=True)
        self.assertEqual((self.root / "api/openapi.json").read_bytes(), first)

    def test_regeneration_keeps_closure_precision_and_conditional_contract(self):
        schemas = self.contract["components"]["schemas"]
        closure = schemas["RecordedIncidentClosureSummary"]
        self.assertEqual(set(closure["required"]), {"samples", "not_currently_closed", "missing_closure", "invalid_closure", "invalid_reopening", "total_nanoseconds", "mean_recorded_seconds"})
        self.assertEqual(closure["properties"]["total_nanoseconds"]["type"], "string")
        self.assertEqual(closure["properties"]["mean_recorded_seconds"]["oneOf"][1], {"type": "null"})
        report = self.contract["paths"]["/api/v1/workspaces/{ws}/reports/{report}"]["get"]
        self.assertIn("Queue search/status/priority/owner filters do not apply", report["description"])
        condition = report["responses"]["200"]["content"]["application/json"]["schema"]["allOf"][-1]
        self.assertEqual(condition["then"], {"$ref": "#/components/schemas/RecordedIncidentClosureReport"})


if __name__ == "__main__":
    unittest.main()
