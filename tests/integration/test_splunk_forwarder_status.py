"""Status evidence must not confuse an active process with delivered data."""
from contextlib import ExitStack
import datetime
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("uf_status", ROOT / "scripts/inspect-local-splunk-forwarder.py")
STATUS = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(STATUS)
NOW = datetime.datetime(2026, 11, 21, 0, 0, tzinfo=datetime.timezone.utc)


class FakeAPI:
    def __init__(self, state):
        self.state = state
        self.ready_value = True
        self.source = {"id": state["source_id"], "asset_id": state["asset_id"], "site": state["site"], "state": "enabled", "last_received_at": NOW.isoformat(), "received_events": 42}
        self.health = {"storage": {"available": True}}
        self.events = [{"source_id": state["source_id"], "received_timestamp": NOW.isoformat()}]
        self.reads = []
        self.logged_in = False

    def available(self): return True
    def ready(self): return self.ready_value
    def login(self): self.logged_in = True

    def request(self, path, body=None):
        assert body is None, "Status may not mutate API configuration"
        self.reads.append(path)
        if "/sources/" in path: return self.source
        if path.endswith("/health"): return self.health
        if "/search?" in path: return {"events": self.events}
        raise AssertionError("Unexpected read, including originals: " + path)


class ForwarderStatusTests(unittest.TestCase):
    def setUp(self):
        self.stack = ExitStack()
        self.addCleanup(self.stack.close)
        self.local = Path(self.stack.enter_context(tempfile.TemporaryDirectory()))
        self.directory = self.local / "splunk-forwarder"
        self.directory.mkdir(mode=0o700)
        self.home = self.directory / "package"
        for name, value in (("LOCAL", self.local), ("DIRECTORY", self.directory), ("HOME", self.home)):
            self.stack.enter_context(patch.object(STATUS.uf, name, value))
        self.state = {"workspace_id": "10000000-0000-4000-8000-000000000001", "source_id": "20000000-0000-4000-8000-000000000001", "asset_id": "30000000-0000-4000-8000-000000000001", "site": "Status fixture"}
        self.binding = {"source_id": self.state["source_id"], "network": "tls-raw", "address": "127.0.0.1:17414", "certificate_sha256": "a" * 64}
        self.write(self.local / "collector-selection.json", {"provider": "splunk-universal-forwarder"})
        self.write(self.directory / "state.json", self.state)
        self.write(self.directory / "listeners.json", [self.binding])
        self.checkpoint = self.home / "var/lib/splunk/modinputs/journald/atlas_local.checkpoint"
        self.checkpoint.parent.mkdir(parents=True)
        self.checkpoint.write_text("retained fixture checkpoint")
        self.checkpoint.chmod(0o600)
        self.stack.enter_context(patch.object(STATUS.uf, "listener_binding", return_value=self.binding))
        self.service = self.stack.enter_context(patch.object(STATUS, "service_status", return_value={"state": "active", "running": True, "pid": 123, "process_identity_matches": True}))
        self.connection = self.stack.enter_context(patch.object(STATUS, "forwarder_connection", return_value={"state": "established", "established_connections_owned_by_UF": 1}))
        self.cert = self.stack.enter_context(patch.object(STATUS, "certificate_status", return_value={"valid_now": True, "renewal_due_within_7_days": False}))
        self.receiver = self.stack.enter_context(patch.object(STATUS, "receiver_status", return_value={"server_identity_verified": True, "event_sent": False}))
        self.api = FakeAPI(self.state)
        for name in ("publish", "private", "command", "prepare", "inputs", "restart_atlas", "retire_native_source"):
            self.stack.enter_context(patch.object(STATUS.uf, name, side_effect=AssertionError("Status attempted a write/action: " + name)))

    def write(self, path, value):
        path.write_text(json.dumps(value))
        path.chmod(0o600)

    def collect(self): return STATUS.collect_status(now=NOW, api=self.api)

    def test_healthy_reads_keep_checkpoint_and_separate_delivery_observations(self):
        before = self.checkpoint.read_bytes()
        report = self.collect()
        self.assertTrue(report["checks_passed"])
        self.assertEqual(report["issues"], [])
        self.assertEqual(report["acceptance"]["state"], "recent")
        self.assertEqual(report["search_projection"]["state"], "recent")
        self.assertFalse(report["receiver"]["event_sent"])
        self.assertEqual(before, self.checkpoint.read_bytes())
        self.assertEqual(len(self.api.reads), 3)

    def test_active_service_with_offline_receiver_is_not_a_success(self):
        self.api.ready_value = False
        self.receiver.side_effect = ConnectionRefusedError()
        report = self.collect()
        self.assertFalse(report["checks_passed"])
        self.assertTrue(report["service"]["running"])
        self.assertIn("atlas_api_not_ready", report["issues"])
        self.assertIn("receiver_tls_unavailable_or_identity_invalid", report["issues"])
        self.assertFalse(self.api.logged_in)
        self.assertNotIn("acceptance", report)

    def test_quiet_data_does_not_become_a_delivery_or_outage_claim(self):
        self.api.source["last_received_at"] = (NOW - datetime.timedelta(hours=1)).isoformat()
        self.api.events = []
        report = self.collect()
        self.assertTrue(report["checks_passed"])
        self.assertEqual(report["acceptance"]["state"], "stale_or_quiet")
        self.assertEqual(report["search_projection"]["state"], "unobserved")
        self.assertEqual(len(report["warnings"]), 2)

    def test_arrivals_during_API_reads_use_each_response_completion_clock(self):
        self.api.source["last_received_at"] = (NOW + datetime.timedelta(seconds=1)).isoformat()
        self.api.events[0]["received_timestamp"] = (NOW + datetime.timedelta(seconds=2)).isoformat()
        clocks = iter((NOW, NOW + datetime.timedelta(seconds=2), NOW + datetime.timedelta(seconds=3)))
        report = STATUS.collect_status(api=self.api, clock=lambda: next(clocks))
        self.assertEqual(report["acceptance"]["state"], "recent")
        self.assertEqual(report["acceptance"]["age_seconds"], 1)
        self.assertEqual(report["search_projection"]["state"], "recent")
        self.assertEqual(report["search_projection"]["age_seconds"], 1)
        self.assertEqual(report["warnings"], [])

    def test_genuinely_future_arrivals_still_warn_after_response_completion(self):
        self.api.source["last_received_at"] = (NOW + datetime.timedelta(seconds=30)).isoformat()
        clocks = iter((NOW, NOW + datetime.timedelta(seconds=2), NOW + datetime.timedelta(seconds=3)))
        report = STATUS.collect_status(api=self.api, clock=lambda: next(clocks))
        self.assertEqual(report["acceptance"]["state"], "clock_ahead")
        self.assertIn("acceptance_quiet_stale_or_clock_unconfirmed", report["warnings"])

    def test_ready_receiver_with_disconnected_UF_still_fails(self):
        self.connection.return_value = {"state": "not_connected", "established_connections_owned_by_UF": 0}
        report = self.collect()
        self.assertTrue(report["receiver"]["server_identity_verified"])
        self.assertTrue(report["atlas_api_ready"])
        self.assertFalse(report["checks_passed"])
        self.assertIn("forwarder_not_connected_to_atlas", report["issues"])

    def test_disabled_source_and_failed_storage_are_reported_without_repair(self):
        self.api.source["state"] = "disabled"
        self.api.health = {"storage": {"available": False}}
        report = self.collect()
        self.assertFalse(report["checks_passed"])
        self.assertIn("atlas_source_not_enabled", report["issues"])
        self.assertIn("search_backend_unavailable", report["issues"])

    def test_foreign_or_malformed_search_cannot_be_reported_as_healthy(self):
        for events in ([{"source_id": "foreign"}], [None], "not an event page"):
            self.api.events = events
            report = self.collect()
            self.assertFalse(report["checks_passed"])
            self.assertIn("authenticated_atlas_observation_unavailable_or_invalid", report["issues"])

    def test_invalid_or_rebound_profile_prevents_network_observations(self):
        for value in ([{**self.binding, "certificate_sha256": "b" * 64}], []):
            self.write(self.directory / "listeners.json", value)
            report = self.collect()
            self.assertEqual(report["issues"], ["selected_private_profile_invalid_or_unavailable"])
        self.service.assert_not_called()
        self.receiver.assert_not_called()
        self.assertFalse(self.api.logged_in)

    def test_missing_or_symlink_checkpoint_is_preserved_and_reported(self):
        self.checkpoint.unlink()
        self.assertIn("native_journal_checkpoint_unavailable", self.collect()["issues"])
        target = self.home / "retained"
        target.write_text("do not replace")
        target.chmod(0o600)
        self.checkpoint.symlink_to(target)
        self.assertIn("native_journal_checkpoint_unavailable", self.collect()["issues"])
        self.assertEqual(target.read_text(), "do not replace")

    def test_expiry_and_renewal_have_distinct_severity(self):
        self.cert.return_value = {"valid_now": False, "renewal_due_within_7_days": True}
        self.assertFalse(self.collect()["checks_passed"])
        self.cert.return_value = {"valid_now": True, "renewal_due_within_7_days": True}
        report = self.collect()
        self.assertTrue(report["checks_passed"])
        self.assertIn("client_certificate_renewal_due_within_7_days", report["warnings"])

    def test_auth_failure_does_not_print_exception_secrets(self):
        self.api.login = lambda: (_ for _ in ()).throw(STATUS.uf.setup.local.SetupError("private-password-must-not-escape"))
        report = self.collect()
        self.assertFalse(report["checks_passed"])
        self.assertNotIn("private-password", json.dumps(report))


class StatusPrimitiveTests(unittest.TestCase):
    def test_only_established_receiver_sockets_owned_by_UF_are_counted(self):
        tcp = "header\n0: 0100007F:9000 0100007F:4406 01 0:0 0:0 0 1000 0 111\n1: 0100007F:9001 0100007F:4406 01 0:0 0:0 0 1000 0 222\n2: 0100007F:9002 0100007F:4406 06 0:0 0:0 0 1000 0 333\n3: 0100007F:9003 0100007F:8089 01 0:0 0:0 0 1000 0 444\n"
        self.assertEqual(STATUS.matching_connections(tcp, {"111", "333", "444"}), 1)
        self.assertEqual(STATUS.matching_connections(tcp, {"333", "444"}), 0)

    def test_receiver_probe_checks_exact_server_identity_without_sending_an_event(self):
        with patch.object(STATUS.uf.setup, "private_read", return_value="labelled certificate fixture"), patch.object(STATUS.ssl, "PEM_cert_to_DER_cert", return_value=b"expected server certificate"), patch.object(STATUS.ssl, "create_default_context") as create, patch.object(STATUS.socket, "create_connection"):
            connection = create.return_value.wrap_socket.return_value.__enter__.return_value
            connection.getpeercert.return_value = b"expected server certificate"
            connection.version.return_value = "TLSv1.3"
            report = STATUS.receiver_status()
            self.assertTrue(report["server_identity_verified"])
            self.assertFalse(report["event_sent"])
            connection.send.assert_not_called()
            connection.sendall.assert_not_called()

    def test_receiver_with_trusted_but_changed_certificate_is_not_the_selected_identity(self):
        with patch.object(STATUS.uf.setup, "private_read", return_value="labelled certificate fixture"), patch.object(STATUS.ssl, "PEM_cert_to_DER_cert", return_value=b"expected server certificate"), patch.object(STATUS.ssl, "create_default_context") as create, patch.object(STATUS.socket, "create_connection"):
            create.return_value.wrap_socket.return_value.__enter__.return_value.getpeercert.return_value = b"another trusted server"
            with self.assertRaisesRegex(ValueError, "receiver certificate differs"):
                STATUS.receiver_status()

    def test_unqualified_and_future_clocks_remain_explicit(self):
        self.assertEqual(STATUS.clock_observation("2026-11-21T00:00:00", NOW, 300)["state"], "unobserved")
        self.assertEqual(STATUS.clock_observation(None, NOW, 300)["state"], "unobserved")
        future = (NOW + datetime.timedelta(seconds=20)).isoformat()
        self.assertEqual(STATUS.clock_observation(future, NOW, 300)["state"], "clock_ahead")

    def test_active_systemd_state_alone_cannot_match_a_foreign_executable(self):
        output = f"ActiveState=active\nSubState=running\nMainPID={os.getpid()}\nNRestarts=0\n"
        with patch.object(STATUS.subprocess, "run", return_value=SimpleNamespace(stdout=output)):
            report = STATUS.service_status()
        self.assertFalse(report["running"])
        self.assertFalse(report["process_identity_matches"])

    def test_certificate_expiry_uses_UTC_and_seven_day_boundary(self):
        output = b"notBefore=Nov  1 00:00:00 2026 GMT\nnotAfter=Nov 28 00:00:00 2026 GMT\n"
        with patch.object(STATUS.uf.setup, "private_read", return_value=b"labelled certificate fixture"), patch.object(STATUS.subprocess, "run", return_value=SimpleNamespace(stdout=output)) as call:
            report = STATUS.certificate_status("client", NOW)
        self.assertTrue(report["valid_now"])
        self.assertTrue(report["renewal_due_within_7_days"])
        self.assertEqual(report["expires_at"], "2026-11-28T00:00:00+00:00")
        self.assertEqual(call.call_args.kwargs["input"], b"labelled certificate fixture")


if __name__ == "__main__":
    unittest.main()
