import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("noc_watchdog", ROOT / "watchdog/watchdog.py")
watchdog = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = watchdog
spec.loader.exec_module(watchdog)


class FakeTransport:
    def __init__(self, accept=True):
        self.accept = accept
        self.sent = []

    def send(self, payload):
        self.sent.append(payload)
        return self.accept


class HealthResponse(io.BytesIO):
    status = 200


class HealthOpener:
    def __init__(self, reply=None):
        self.requests = []
        self.responses = []
        self.reply = reply

    def open(self, request, timeout):
        self.requests.append(request)
        body = self.reply(request) if self.reply else {
            "status": "ready", "health_protocol": "challenge-v1",
            "health_challenge": request.get_header("X-noc-health-challenge"),
        }
        raw = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.responses.append(raw)
        return HealthResponse(raw)


class Watchdog(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="noc-watchdog-")
        self.addCleanup(self.temp.cleanup)
        self.path = Path(self.temp.name)
        self.raw = json.loads((ROOT / "watchdog/config.example.json").read_text())
        for key in ("state_path", "ca_file", "token_file"):
            self.raw[key] = str(self.path / key)
        self.config_path = self.path / "config.json"
        self.cfg = self.load()

    def load(self):
        self.config_path.write_text(json.dumps(self.raw))
        return watchdog.Config.load(self.config_path)

    def state(self):
        state = watchdog.State(self.cfg)
        self.addCleanup(state.close)
        return state

    def health_transport(self, opener=None):
        transport = watchdog.HTTPS.__new__(watchdog.HTTPS)
        transport.cfg = self.cfg
        transport.opener = opener or HealthOpener()
        return transport

    def test_failure_hysteresis_survives_restart_and_recovers_same_occurrence(self):
        state = watchdog.State(self.cfg)
        probe = self.cfg.probes[0]
        self.assertIsNone(state.observe(probe, False, "probe_unavailable", 100))
        self.assertIsNone(state.observe(probe, False, "probe_unavailable", 110))
        state.close()
        state = self.state()
        self.assertEqual(state.observe(probe, False, "probe_unavailable", 120), "firing")
        self.assertIsNone(state.observe(probe, False, "probe_unavailable", 130))
        transport = FakeTransport()
        self.assertEqual(state.flush(transport, 130), 1)
        self.assertIsNone(state.observe(probe, True, "healthy", 140))
        self.assertEqual(state.observe(probe, True, "healthy", 150), "recovered")
        state.flush(transport, 150)
        self.assertEqual([p["state"] for p in transport.sent], ["firing", "recovered"])
        self.assertEqual(transport.sent[0]["occurrence_id"], transport.sent[1]["occurrence_id"])
        self.assertNotEqual(transport.sent[0]["notification_id"], transport.sent[1]["notification_id"])
        self.assertEqual(state.report()["pending_notifications"], 0)

    def test_ambiguous_send_retry_preserves_identity_and_recovery_waits(self):
        probe = self.cfg.probes[0]
        state = watchdog.State(self.cfg)
        for now in (100, 110, 120):
            state.observe(probe, False, "probe_unavailable", now)
        transport = FakeTransport(False)
        state.flush(transport, 120)
        original = transport.sent[0]
        for now in (121, 122):
            state.observe(probe, True, "healthy", now)
        self.assertEqual(state.flush(transport, 123), 0)
        state.close()
        state = self.state()
        transport.accept = True
        self.assertEqual(state.flush(transport, 130), 1)
        self.assertEqual(transport.sent[1], original)
        self.assertEqual(state.flush(transport, 130), 1)
        self.assertEqual(transport.sent[2]["state"], "recovered")
        self.assertEqual(state.flush(transport, 140), 0)

    def test_flapping_does_not_emit_duplicate_alarm_and_new_outage_has_new_identity(self):
        state = self.state()
        probe = self.cfg.probes[0]
        for now in (100, 110, 120):
            state.observe(probe, False, "not_ready", now)
        state.observe(probe, True, "healthy", 130)
        state.observe(probe, False, "not_ready", 140)
        self.assertEqual(state.report()["pending_notifications"], 1)
        state.observe(probe, True, "healthy", 150)
        state.observe(probe, True, "healthy", 160)
        for now in (170, 180, 190):
            state.observe(probe, False, "not_ready", now)
        rows = state.db.execute("SELECT episode_id FROM outbox WHERE phase='firing'").fetchall()
        self.assertEqual(len(rows), 2)
        self.assertNotEqual(rows[0][0], rows[1][0])

    def test_rejects_plaintext_unlisted_same_host_credentials_and_invalid_thresholds(self):
        cases = [
            {"fallback_url": "http://paging-independent.lan/pages"},
            {"fallback_url": "https://unlisted.lan/pages"},
            {"fallback_url": "https://noc.lan/pages"},
            {"fallback_url": "https://token@paging-independent.lan/pages"},
            {"fallback_url": "https://paging-independent.lan/pages?token=secret"},
            {"failure_threshold": 0}, {"failure_threshold": True},
            {"state_path": "relative.db"}, {"probes": []}, {"unknown": True},
        ]
        original = self.raw.copy()
        for changed in cases:
            with self.subTest(changed=changed):
                self.raw = original | changed
                with self.assertRaises(ValueError):
                    self.load()

    def test_routing_changes_cannot_orphan_durable_episodes(self):
        state = watchdog.State(self.cfg)
        state.close()
        self.raw["fallback_route"] = "other.route"
        with self.assertRaises(ValueError):
            watchdog.State(self.load())

    def test_outbox_capacity_rolls_back_transition_without_discarding_alarm(self):
        from dataclasses import replace
        self.cfg = replace(self.cfg, outbox_limit=1)
        state = self.state()
        probe = self.cfg.probes[0]
        for now in (100, 110, 120):
            state.observe(probe, False, "not_ready", now)
        state.observe(probe, True, "healthy", 130)
        with self.assertRaises(RuntimeError):
            state.observe(probe, True, "healthy", 140)
        self.assertEqual(state.report()["probes"][0]["status"], "alarm")
        transport = FakeTransport()
        state.flush(transport, 150)
        self.assertEqual(state.observe(probe, True, "healthy", 160), "recovered")

    def test_health_payload_and_authenticated_stable_gateway_key(self):
        class Response(io.BytesIO):
            status = 200

        class Opener:
            def __init__(self):
                self.requests = []
                self.health = b'{"status":"ready"}'

            def open(self, request, timeout):
                self.requests.append(request)
                if self.health == b'{"status":"ready"}':
                    return Response(json.dumps({"status": "ready", "health_protocol": "challenge-v1",
                        "health_challenge": request.get_header("X-noc-health-challenge")}).encode())
                return Response(self.health)

        # Exercise transport contracts without opening sockets or sending real pages.
        transport = watchdog.HTTPS.__new__(watchdog.HTTPS)
        transport.cfg = self.cfg
        transport.opener = Opener()
        self.assertEqual(transport.probe(self.cfg.probes[0]), (True, "healthy"))
        transport.opener.health = b'{"status":"degraded"}'
        self.assertEqual(transport.probe(self.cfg.probes[0]), (False, "not_ready"))
        transport.opener.health = b'x' * (watchdog.MAX_RESPONSE + 1)
        self.assertFalse(transport.probe(self.cfg.probes[0])[0])
        secret = "private-gateway-token-123456789"
        self.cfg.token_file.write_text(secret)
        payload = {"notification_id": "stable-watchdog-notification"}
        self.assertTrue(transport.send(payload))
        request = transport.opener.requests[-1]
        self.assertEqual(request.get_header("Idempotency-key"), payload["notification_id"])
        self.assertEqual(request.get_header("Authorization"), "Bearer " + secret)
        self.assertEqual(json.loads(request.data), payload)
        self.cfg.token_file.write_text("bad\nheader" + secret)
        self.assertFalse(transport.send(payload))
        with self.assertRaises(ValueError):
            watchdog.NoRedirect().redirect_request(None, None, 302, "", {}, "https://other.lan")

    def test_fresh_challenges_reject_a_replayed_ready_response(self):
        opener = HealthOpener()
        transport = self.health_transport(opener)
        self.assertEqual(transport.probe(self.cfg.probes[0]), (True, "healthy"))
        cached = opener.responses[0]
        opener.reply = lambda request: cached
        self.assertEqual(transport.probe(self.cfg.probes[0]), (False, "health_freshness_unverified"))
        first, second = opener.requests
        self.assertNotEqual(first.get_header("X-noc-health-challenge"), second.get_header("X-noc-health-challenge"))
        self.assertRegex(second.get_header("X-noc-health-challenge"), r"^[0-9a-f]{64}$")
        self.assertEqual(second.get_header("Cache-control"), "no-cache, no-store")

    def test_status_only_wrong_protocol_and_wrong_challenge_never_establish_health(self):
        for body in [{"status": "ready"}, {"status": "ready", "health_protocol": "unknown", "health_challenge": "a" * 64},
                     {"status": "ready", "health_protocol": "challenge-v1", "health_challenge": "a" * 64},
                     {"status": "ready", "health_protocol": "challenge-v1", "health_challenge": []}]:
            with self.subTest(body=body):
                opener = HealthOpener(lambda request: body)
                self.assertEqual(self.health_transport(opener).probe(self.cfg.probes[0]), (False, "health_freshness_unverified"))
        transport = self.health_transport()
        for probe in self.cfg.probes:
            self.assertEqual(transport.probe(probe), (True, "healthy"))

    def test_a_fresh_but_late_reply_does_not_establish_current_readiness(self):
        transport = self.health_transport()
        with patch.object(watchdog.time, "monotonic", side_effect=[100, 100 + self.cfg.timeout_seconds + 0.1]):
            self.assertEqual(transport.probe(self.cfg.probes[0]), (False, "probe_deadline_exceeded"))

    def test_unverified_health_cannot_clear_an_active_outage(self):
        state = self.state()
        probe = self.cfg.probes[0]
        for now in (100, 110, 120):
            state.observe(probe, False, "probe_unavailable", now)
        episode = state.report()["probes"][0]["episode_id"]
        transport = self.health_transport(HealthOpener(lambda request: {"status": "ready"}))
        for now in (130, 140, 150):
            healthy, error = transport.probe(probe)
            self.assertIsNone(state.observe(probe, healthy, error, now))
        current = state.report()["probes"][0]
        self.assertEqual(current["status"], "alarm")
        self.assertEqual(current["episode_id"], episode)
        self.assertEqual(current["successes"], 0)
        self.assertEqual(current["last_error"], "health_freshness_unverified")
        self.assertEqual(state.report()["pending_notifications"], 1)
        transport = self.health_transport()
        self.assertIsNone(state.observe(probe, *transport.probe(probe), 160))
        self.assertEqual(state.observe(probe, *transport.probe(probe), 170), "recovered")
        phases = state.db.execute("SELECT phase,episode_id FROM outbox ORDER BY sequence").fetchall()
        self.assertEqual([(row["phase"], row["episode_id"]) for row in phases], [("firing", episode), ("recovered", episode)])
        self.assertIn("device/service restoration is not established", state.report()["health_claim"])

    def test_only_one_writer_owns_state(self):
        with watchdog.single_writer(self.cfg.state_path):
            with self.assertRaises(RuntimeError):
                with watchdog.single_writer(self.cfg.state_path):
                    pass


if __name__ == "__main__":
    unittest.main()
