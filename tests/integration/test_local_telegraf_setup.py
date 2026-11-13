"""Host setup boundaries, without launching services or requiring host sockets."""

import contextlib
import base64
import copy
import datetime
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from unittest.mock import Mock

spec = importlib.util.spec_from_file_location(
    "local_telegraf_setup", Path(__file__).resolve().parents[2] / "scripts/connect-local-telegraf.py"
)
setup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(setup)

WORKSPACE = "11111111-1111-4111-8111-111111111111"
CONNECTOR = "22222222-2222-4222-8222-222222222222"
ASSET = "33333333-3333-4333-8333-333333333333"
TOKEN = "a" * 64
HASH = "b" * 64
STATE = {"workspace_id": WORKSPACE, "connector_id": CONNECTOR, "asset_id": ASSET,
         "site": "Local host", "hostname": "workstation-01", "token": TOKEN}
DEFINITION = {"template": "host_linux", "asset_id": ASSET, "definition_hash": HASH,
              "requested_by": "engineer", "approved_by": "other-admin"}
CONFIG = f'''[global_tags]
noc_config_revision = "{HASH}"
[[inputs.internal]]
[[inputs.cpu]]
[[inputs.mem]]
[[inputs.disk]]
[[inputs.diskio]]
[[inputs.net]]
[[inputs.system]]
[[outputs.http]]
url = "{setup.ORIGIN}/api/v1/ingest/{CONNECTOR}/telegraf"
method = "POST"
data_format = "json"
json_timestamp_units = "1ns"
use_batch_format = true
[outputs.http.headers]
Authorization = "Bearer ${{NOC_INGRESS_TOKEN}}"
'''


class EnrollmentAPI:
    def __init__(self, approved=False):
        self.calls = []
        self.connector = {"id": CONNECTOR, "name": "Local Telegraf", "kind": "telegraf",
                          "site": "Local host", "state": "awaiting_approval", "version": 1}
        if approved:
            self.connector["collector_config"] = copy.deepcopy(DEFINITION)

    def request(self, path, body=None, **headers):
        self.calls.append((path, copy.deepcopy(body), headers))
        if path.endswith("/connectors") and body is not None:
            return {**self.connector, "credential_token": TOKEN}
        if path.endswith("/assets") and body is not None:
            return {"id": ASSET}
        if path.endswith("/collector-propose"):
            self.connector["collector_candidate"] = {"template": body["template"], "asset_id": body["asset_id"]}
            self.connector["version"] += 1
        return copy.deepcopy(self.connector)


class LocalTelegrafSetupTests(unittest.TestCase):
    def test_recovery_stops_only_this_projects_owned_listeners(self):
        def vite(cwd, args=None):
            return {"parent": 1, "state": "S", "started": "123", "cwd": cwd,
                    "exe": Path("/usr/bin/node"), "args": args or [str(setup.ROOT / "frontend/node_modules/vite/bin/vite.js")]}
        snapshot = {5: vite(setup.ROOT / "frontend"),
                    10: vite(Path("/another/project/frontend")),
                    11: vite(setup.ROOT / "frontend")}
        alive, signaled = set(snapshot), []

        def kill(pid, sig):
            signaled.append(pid)
            alive.discard(pid)

        with patch.object(setup, "project_snapshot", return_value=snapshot), \
                patch.object(setup, "listening_inodes", return_value={"socket:[123]"}), \
                patch.object(setup, "process_has_listener", side_effect=lambda pid, _: pid in (5, 10)), \
                patch.object(setup, "process_running", side_effect=lambda pid, _: pid in alive), \
                patch.object(setup.os, "kill", side_effect=kill), contextlib.redirect_stdout(io.StringIO()):
            setup.stop_project_noc()
        self.assertEqual(signaled, [5])
        self.assertEqual(alive, {10, 11})

    def test_dead_replacement_launcher_does_not_use_old_proxy_or_login(self):
        api = Mock()
        launcher = Mock(returncode=1)
        launcher.poll.return_value = 1
        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "STORE", Path(directory)), \
                patch.object(setup, "stop_project_noc", return_value=({}, "/usr/bin/node")), \
                patch.object(setup, "wait_local_ports"), \
                patch.object(setup.subprocess, "Popen", return_value=launcher), self.assertRaises(setup.SetupError):
            setup.start_noc(api)
        api.ready.assert_not_called()
        api.login.assert_not_called()

    def test_login_waits_for_stable_database_readiness(self):
        api = Mock()
        api.ready.side_effect = [False, True, False, True, True]
        api.login.return_value = {"id": "operator"}
        launcher = Mock()
        launcher.poll.return_value = None
        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "STORE", Path(directory)), \
                patch.object(setup, "stop_project_noc", return_value=({}, "/usr/bin/node")), \
                patch.object(setup, "wait_local_ports"), \
                patch.object(setup.subprocess, "Popen", return_value=launcher), \
                patch.object(setup.time, "sleep"), patch.object(setup.time, "monotonic", side_effect=[10, 20, 22]):
            self.assertEqual(setup.start_noc(api), {"id": "operator"})
        self.assertEqual(api.ready.call_count, 5)
        api.login.assert_called_once()

    def test_auth_config_response_cannot_substitute_for_database_readiness(self):
        api = setup.API()
        with patch.object(api, "available", return_value=True), \
                patch.object(api, "request", side_effect=setup.APIHTTPError(503, "/health/ready")):
            self.assertFalse(api.ready())

    def test_enrollment_is_resumable_and_never_self_approves(self):
        user = {"workspaces": [{"id": WORKSPACE, "role": "admin", "state": "active", "sites": []}]}
        api, state = EnrollmentAPI(), {}
        with patch.object(setup, "save_state"):
            path, _ = setup.enroll(api, user, state, None, None)
            key = state["connector_key"]
            setup.enroll(api, user, state, None, None)
        mutations = [(path, body) for path, body, _ in api.calls if body is not None]
        self.assertEqual(len(mutations), 3)
        self.assertEqual(state["token"], TOKEN)
        self.assertEqual(state["connector_key"], key)
        self.assertEqual(path, f"/api/v1/workspaces/{WORKSPACE}/connectors/{CONNECTOR}")
        self.assertFalse(any("collector-approve" in path for path, _, _ in api.calls))

    def test_missing_approved_credential_does_not_rotate_a_live_integration(self):
        user = {"workspaces": [{"id": WORKSPACE, "role": "admin", "state": "active", "sites": []}]}
        api, state = EnrollmentAPI(approved=True), {key: value for key, value in STATE.items() if key != "token"}
        with patch.object(setup, "save_state"), self.assertRaises(setup.SetupError):
            setup.enroll(api, user, state, None, None)
        self.assertFalse(any("rotate-credential" in path for path, _, _ in api.calls))

    def test_site_scope_is_respected_before_mutation(self):
        user = {"workspaces": [{"id": WORKSPACE, "role": "admin", "state": "active", "sites": ["Tripoli DC"]}]}
        api = EnrollmentAPI()
        with self.assertRaises(setup.SetupError):
            setup.enroll(api, user, {}, "Another site", None)
        self.assertEqual(api.calls, [])

    def test_development_core_workspace_is_selected_over_research(self):
        user = {"workspaces": [{"id": ident, "role": "admin", "state": "active", "sites": []}
                               for ident in (WORKSPACE, setup.CORE_WORKSPACE)]}
        state = {}
        with patch.object(setup, "save_state"):
            setup.enroll(EnrollmentAPI(), user, state, None, None)
        self.assertEqual(state["workspace_id"], setup.CORE_WORKSPACE)

    def test_independent_approval_removes_candidate_and_resumes(self):
        api = EnrollmentAPI(approved=True)
        with patch.object(setup.time, "sleep"), contextlib.redirect_stdout(io.StringIO()) as output:
            actual = setup.wait_approval(api, "/collector", {"name": "Local Telegraf", "id": CONNECTOR})
        self.assertEqual(actual, DEFINITION)
        self.assertNotIn(TOKEN, output.getvalue())
        self.assertTrue(all(body is None for _, body, _ in api.calls))

    def test_withdrawn_enrollment_stops_installation(self):
        with patch.object(setup.time, "sleep"), contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(setup.SetupError):
                setup.wait_approval(EnrollmentAPI(), "/collector", {"name": "Local Telegraf", "id": CONNECTOR})

    def test_export_requires_independent_approval_and_correct_destination(self):
        setup.validate_config(CONFIG, DEFINITION, STATE)
        invalid = [
            (CONFIG, {**DEFINITION, "approved_by": "engineer"}),
            (CONFIG.replace(setup.ORIGIN, "http://external.example"), DEFINITION),
            (CONFIG.replace("[[inputs.cpu]]", "[[inputs.exec]]"), DEFINITION),
            (CONFIG.replace(HASH, "c" * 64), DEFINITION),
        ]
        for text, definition in invalid:
            with self.subTest(text=text[:30]), self.assertRaises(setup.SetupError):
                setup.validate_config(text, definition, STATE)

    def test_old_clocks_or_empty_series_cannot_claim_a_live_connection(self):
        began = 1700000000
        fresh = datetime.datetime.fromtimestamp(began + 10, datetime.timezone.utc).isoformat()
        old = datetime.datetime.fromtimestamp(began - 10, datetime.timezone.utc).isoformat()
        receipt = {"last_seen": fresh, "last_sample_at": fresh, "store_configured": True,
                   "heartbeat_status": "current", "series": {"status": "success", "data": {
                       "result": [{"values": [[began + 10, "25.5"]]}]}}}
        self.assertTrue(setup.received_samples(receipt, began))
        for change in ({"last_seen": old}, {"last_sample_at": old}, {"store_configured": False},
                       {"series": {"status": "success", "data": {"result": [{"values": [[began - 10, "25.5"]]}]}}},
                       {"series": {"status": "success", "data": {"result": []}}}):
            self.assertFalse(setup.received_samples({**receipt, **change}, began))

    def test_plugin_errors_at_exit_zero_preserve_system_configuration(self):
        class ExportAPI:
            def request(self, path):
                return {"config": CONFIG, "definition_hash": HASH}

        calls = []

        def run(args, **kwargs):
            calls.append(args)
            return subprocess.CompletedProcess(args, 0, "E! [inputs.net] Permission denied\n")

        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "HOST", Path(directory)), \
                patch.object(setup, "command", side_effect=lambda args, **kw: calls.append(args)), \
                patch.object(setup.subprocess, "run", side_effect=run), \
                contextlib.redirect_stdout(io.StringIO()), self.assertRaises(setup.SetupError):
            setup.install_collector(ExportAPI(), "/collector", DEFINITION, copy.deepcopy(STATE))
        self.assertFalse(any("systemctl" in args for args in calls))
        self.assertFalse(any(args[-1] in ("/etc/telegraf/telegraf.conf", "/etc/telegraf/noc.env") for args in calls))

    def test_failed_service_start_restores_previous_configuration(self):
        class ExportAPI:
            def request(self, path):
                return {"config": CONFIG, "definition_hash": HASH}

        calls = []

        def command(args, **kwargs):
            calls.append(args)
            if args == ["sudo", "systemctl", "start", "telegraf-noc"]:
                raise setup.SetupError("Service failed")
            return ""

        def run(args, **kwargs):
            calls.append(args)
            active = args == ["sudo", "systemctl", "is-active", "--quiet", "telegraf"]
            status = 0 if active or "is-active" not in args else 3
            return subprocess.CompletedProcess(args, status, "Host inputs OK\n")

        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "HOST", Path(directory)), \
                patch.object(setup, "command", side_effect=command), \
                patch.object(setup.subprocess, "run", side_effect=run), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()), \
                self.assertRaises(setup.SetupError):
            setup.install_collector(ExportAPI(), "/collector", DEFINITION, copy.deepcopy(STATE))
        self.assertIn(["sudo", "systemctl", "start", "telegraf"], calls)
        self.assertFalse(any("enable" in args or "disable" in args for args in calls))
        self.assertEqual(calls.count(["sudo", "systemctl", "daemon-reload"]), 2)

    def test_service_is_enabled_only_after_fresh_receipts(self):
        calls = []
        began = 1700000000
        fresh = datetime.datetime.fromtimestamp(began + 10, datetime.timezone.utc).isoformat()

        class ReceiptAPI:
            def request(self, path):
                calls.append(["API", path])
                if path.endswith("/collector-config"):
                    return {"config": CONFIG, "definition_hash": HASH}
                return {"last_seen": fresh, "last_sample_at": fresh, "store_configured": True,
                        "heartbeat_status": "current", "series": {"status": "success", "data": {
                            "result": [{"values": [[began + 10, "25.5"]]}]}}}

        def run(args, **kwargs):
            calls.append(args)
            started = ["sudo", "systemctl", "start", "telegraf-noc"] in calls
            inactive = "is-active" in args and args[-1] == "telegraf-noc" and not started
            return subprocess.CompletedProcess(args, 3 if inactive else 0, "Host inputs OK\n")

        state = copy.deepcopy(STATE)
        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "HOST", Path(directory)), \
                patch.object(setup, "command", side_effect=lambda args, **kw: calls.append(args)), \
                patch.object(setup.subprocess, "run", side_effect=run), \
                patch.object(setup.time, "time", return_value=began), contextlib.redirect_stdout(io.StringIO()) as output:
            setup.install_collector(ReceiptAPI(), "/collector", DEFINITION, state)
        confirmed = calls.index(["API", "/collector/telemetry?metric=telegraf_cpu_usage_idle"])
        enabled = calls.index(["sudo", "systemctl", "enable", "telegraf-noc"])
        self.assertGreater(enabled, confirmed)
        self.assertEqual(state["installed_definition_hash"], HASH)
        self.assertNotIn(TOKEN, output.getvalue())

    def test_private_state_and_credentials_have_owner_only_access(self):
        with tempfile.TemporaryDirectory() as directory:
            secret = Path(directory) / "private/state.json"
            setup.private_write(secret, TOKEN)
            self.assertEqual(secret.stat().st_mode & 0o777, 0o600)
            self.assertEqual(secret.parent.stat().st_mode & 0o777, 0o700)

    def test_documented_secret_file_flag_reuses_only_loopback_store(self):
        with tempfile.TemporaryDirectory() as directory:
            store = Path(directory)
            setup.private_write(store / "password", TOKEN)
            config = {"Mounts": [{"Source": str(store / "password"), "Destination": "/run/secrets/telemetry_password", "RW": False}],
                      "HostConfig": {"PortBindings": {"8428/tcp": [{"HostIp": "127.0.0.1", "HostPort": "8428"}]}},
                      "Config": {"Cmd": ["-storageDataPath=/storage", "-retentionPeriod=30d", "-dedup.minScrapeInterval=1ms",
                                           "-httpAuth.username=noc", "-httpAuth.password=file:///run/secrets/telemetry_password"]}}
            calls = []

            def run(args, **kwargs):
                data = json.dumps([config]) if "inspect" in args else ""
                return subprocess.CompletedProcess(args, 0, data)

            class StoreOpener:
                def open(self, request, **kwargs):
                    self.request = request
                    return io.BytesIO(b'{"status":"success"}')

            opener = StoreOpener()
            with patch.object(setup, "STORE", store), patch.object(setup.subprocess, "run", side_effect=run), \
                    patch.object(setup, "command", side_effect=lambda args, **kw: calls.append(args)), \
                    patch.object(setup.urllib.request, "build_opener", return_value=opener):
                setup.setup_store(setup.DEFAULT_IMAGE)
                self.assertEqual((store / "password").stat().st_mode & 0o777, 0o644)
                self.assertEqual(store.stat().st_mode & 0o777, 0o700)
                self.assertEqual(opener.request.get_header("Authorization"),
                                 "Basic " + base64.b64encode(("noc:" + TOKEN).encode()).decode())
                self.assertNotIn(TOKEN, str(calls))
                config["HostConfig"]["PortBindings"]["8428/tcp"][0]["HostIp"] = "0.0.0.0"
                calls.clear()
                with self.assertRaises(setup.SetupError):
                    setup.setup_store(setup.DEFAULT_IMAGE)
                self.assertEqual(calls, [])

    def test_readiness_failure_includes_diagnostics_without_credentials(self):
        encoded = base64.b64encode(("noc:" + TOKEN).encode()).decode()
        output = "permission denied while reading secret\n" + TOKEN + "\n" + encoded
        with tempfile.TemporaryDirectory() as directory, patch.object(setup, "STORE", Path(directory)), \
                patch.object(setup.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, output)):
            error = setup.store_diagnostics(["sudo", "docker"], TOKEN, "Authenticated query returned HTTP 401.")
            text = str(error)
            saved = (Path(directory) / "docker-startup.log").read_text()
            self.assertIn("HTTP 401", text)
            self.assertIn("permission denied", text)
            for value in (text, saved):
                self.assertNotIn(TOKEN, value)
                self.assertNotIn(encoded, value)
                self.assertIn("[redacted]", value)
            self.assertEqual((Path(directory) / "docker-startup.log").stat().st_mode & 0o777, 0o600)


if __name__ == "__main__":
    unittest.main()
