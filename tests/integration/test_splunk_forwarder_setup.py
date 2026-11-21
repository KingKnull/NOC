"""Local commissioning recovery/security checks; no live processes or services."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("splunk_setup", ROOT / "scripts/configure-local-splunk-forwarder.py")
UF = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(UF)


class ForwarderSetupTests(unittest.TestCase):
    def test_retirement_refuses_agent_bound_to_replacement_source(self):
        with tempfile.TemporaryDirectory() as temporary:
            state = {"workspace_id": "10000000-0000-4000-8000-000000000001", "asset_id": "asset", "site": "Local host", "source_id": "20000000-0000-4000-8000-000000000001"}
            native = {**state, "agent_id": "30000000-0000-4000-8000-000000000001"}
            calls = []

            class API:
                def request(self, path, body=None):
                    calls.append((path, body))
                    return {"agent": state}

            with patch.object(UF, "DIRECTORY", Path(temporary)), patch.object(UF.setup, "private_read", return_value=json.dumps(native)):
                with self.assertRaisesRegex(RuntimeError, "identity changed"):
                    UF.retire_native_source(API(), state)
            self.assertEqual(len(calls), 1)
            self.assertIsNone(calls[0][1])

    def test_retained_draft_completes_approval_without_creating_duplicate(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            native = {"workspace_id": "10000000-0000-4000-8000-000000000001", "asset_id": "asset", "site": "Local host"}
            state = {**native, "source_id": "20000000-0000-4000-8000-000000000001"}
            (directory / "state.json").write_text(json.dumps(state))
            source = {**state, "id": state["source_id"], "source_type": "linux", "state": "draft", "version": 1}
            calls = []

            class API:
                def request(self, path, body=None, version=None):
                    calls.append((path, body, version))
                    return {**source, "state": "enabled"} if body else source

            def read(path, *args, binary=False):
                if path.name == "enrollment.json": return json.dumps(native)
                return path.read_bytes() if binary else path.read_text()

            with patch.object(UF, "DIRECTORY", directory), patch.object(UF.setup, "private_read", side_effect=read), patch.object(UF.setup, "reviewer_api", return_value=(API(), None)):
                self.assertEqual(UF.configure_source(API()), state)
                self.assertEqual(len(calls), 2)
                self.assertTrue(calls[0][0].endswith(state["source_id"]))
                self.assertTrue(calls[1][0].endswith("/enable"))
                self.assertEqual(calls[1][2], 1)

            source["state"] = "disabled"
            calls.clear()
            with patch.object(UF, "DIRECTORY", directory), patch.object(UF.setup, "private_read", side_effect=read):
                with self.assertRaisesRegex(RuntimeError, "explicitly enabled"):
                    UF.configure_source(API())
            self.assertEqual(len(calls), 1)  # Never undo an operator disable on retry.

    def test_inputs_resume_cursor_and_disable_vendor_destructive_inputs(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            home = directory / "package"
            (home / "etc/system/default").mkdir(parents=True)
            (home / "etc/system/local").mkdir()
            (home / "etc/apps/vendor/default").mkdir(parents=True)
            (home / "etc/system/default/inputs.conf").write_text("[batch://spool]\nmove_policy = sinkhole\n")
            (home / "etc/apps/vendor/default/inputs.conf").write_text("[monitor://internal]\n_TCP_ROUTING = *\n[script://./bin/default]\n")
            (directory / "input-boundary.json").write_text(json.dumps({"initial_since_utc": "2026-11-20 23:00:00 UTC"}))
            (directory / "journal.cursor").write_text("s=retained-journal-cursor\n")
            native = {"workspace_id": "workspace", "agent_id": "agent"}

            class API:
                def request(self, path):
                    return {"agent": {"desired_config_revision": 10}, "configurations": [{"revision": 10, "configuration_yaml": json.dumps({"logs": {"files": []}})}]}

            def read(path, *args, binary=False):
                if path.name == "enrollment.json": return json.dumps(native)
                return path.read_bytes() if binary else path.read_text()

            with patch.object(UF, "LOCAL", directory), patch.object(UF, "DIRECTORY", directory), patch.object(UF, "HOME", home), patch.object(UF.setup, "private_read", side_effect=read), patch.object(UF.subprocess, "check_output") as seed:
                UF.inputs(API(), False)
                seed.assert_not_called()
            inputs = (home / "etc/system/local/inputs.conf").read_text()
            self.assertFalse((home / "etc/apps/atlas_forwarder/bin/atlas-journal.sh").exists())
            self.assertIn("[journald://atlas_local]", inputs)
            self.assertIn("journalctl-identifier = atlas-uf-commissioning", inputs)
            self.assertIn("[batch://spool]\ndisabled = true", inputs)
            self.assertIn("[script://./bin/default]\ndisabled = true", inputs)
            self.assertIn("[monitor://internal]\ndisabled = true", inputs)
            self.assertNotIn("followTail = 1", inputs)
            self.assertEqual((directory / "journal.cursor").read_text(), "s=retained-journal-cursor\n")
            # After the real labelled native check succeeds, broadening scope
            # never rewrites the vendor's retained journal checkpoint.
            checkpoint = home / "var/lib/splunk/modinputs/journald/atlas_local.checkpoint"
            checkpoint.parent.mkdir(parents=True)
            checkpoint.write_text("vendor-retained-checkpoint")
            (directory / "native-journald-activated.json").write_text("{}")
            with patch.object(UF, "LOCAL", directory), patch.object(UF, "DIRECTORY", directory), patch.object(UF, "HOME", home), patch.object(UF.setup, "private_read", side_effect=read):
                UF.inputs(API(), False)
            self.assertNotIn("journalctl-identifier =", (home / "etc/system/local/inputs.conf").read_text())
            self.assertEqual(checkpoint.read_text(), "vendor-retained-checkpoint")


if __name__ == "__main__":
    unittest.main()
