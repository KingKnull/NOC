"""Log accounting qualification requires complete observations and a clean runner."""
import importlib.util
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("log_accounting_runner", ROOT / "scripts/run-sentinel-log-accounting.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class LogAccountingEvidence(unittest.TestCase):
    def test_partial_observations_skips_and_failed_wrapper_cannot_qualify(self):
        events = [{"test": "TestSentinelLogAccountingPostgresVictoriaLogsCrashReplay", "action": "pass"}]
        observation = dict(actual_native_process=True, workspace_site_isolation=True, runtime_role_nonowner=True,
                           pressure_checkpoint_retained=True, gap_preserved_after_success_and_disable=True,
                           sigkill_restarts=2, actual_index_visible=3, exact_originals=3,
                           log_accounting=dict(uncertain=True, unclean_restarts="2"))
        self.assertTrue(runner.installed_passed(0, events, [observation], []))
        for code in (1, 124, 143):
            self.assertFalse(runner.installed_passed(code, events, [observation], []))
        self.assertFalse(runner.installed_passed(0, [{**events[0], "action":"skip"}], [observation], []))
        self.assertFalse(runner.installed_passed(0, events, [observation, observation], []))
        self.assertFalse(runner.installed_passed(0, events, [observation], ["truncated evidence"]))
        for field in observation:
            with self.subTest(field=field):
                bad=dict(observation); bad.pop(field)
                self.assertFalse(runner.installed_passed(0,events,[bad],[]))

    def test_log_health_contract_separates_retryable_blocks_and_gap_metadata(self):
        contract=json.loads((ROOT/"api/openapi.json").read_text())
        schemas=contract["components"]["schemas"]
        health=schemas["SentinelLogHealth"]
        self.assertNotIn("accounting",health["required"])
        self.assertEqual(health["properties"]["accounting"],{"$ref":"#/components/schemas/SentinelLogAccounting"})
        self.assertNotIn("capacity_accounting",schemas["SentinelLogQueue"]["properties"])
        self.assertNotIn("typed_capacity_accounting",schemas["SentinelLogQueue"]["properties"])
        accounting=schemas["SentinelLogAccounting"]
        self.assertFalse(accounting["additionalProperties"])
        for field in ("admission_blocks_lower_bound","admission_bytes_lower_bound","source_gap_observations_lower_bound","oversized_observations_lower_bound","unclean_restarts"):
            self.assertEqual(accounting["properties"][field]["type"],"string")
        for schema in ("SentinelLogBlock","SentinelLogGap","SentinelLogOversized"):
            self.assertFalse(schemas[schema]["additionalProperties"])
            for sensitive in ("path","raw","cursor","content"):
                self.assertNotIn(sensitive,schemas[schema]["properties"])
