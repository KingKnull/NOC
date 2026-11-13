#!/usr/bin/env python3
"""Independent local NOC probes and durable fallback outbox (Python 3.11+)."""
import argparse
import contextlib
from dataclasses import dataclass
import fcntl
import hashlib
import importlib.util
from http.client import HTTPException
import json
import logging
import os
from pathlib import Path
import re
import secrets
import signal
import sqlite3
import ssl
import threading
import time
from urllib.parse import urlsplit
from urllib.request import Request, build_opener, HTTPSHandler, HTTPRedirectHandler
import uuid

LOG = logging.getLogger("noc-watchdog")
MAX_RESPONSE = 65536
HEALTH_PROTOCOL = "challenge-v1"


@dataclass(frozen=True)
class Probe:
    name: str
    url: str
    expected_status: str


@dataclass(frozen=True)
class CapacityProbe:
    name: str
    config_file: Path
    configuration_sha256: str
    collector_id: str
    config_revision: str
    storage_budget_bytes: int
    reserve_free_bytes: int

    def binding(self):
        return {key: getattr(self, key) for key in ('configuration_sha256', 'collector_id', 'config_revision')}


@dataclass(frozen=True)
class Config:
    watchdog_id: str
    probes: tuple[Probe, ...]
    fallback_url: str
    fallback_route: str
    token_file: Path
    ca_file: Path
    state_path: Path
    interval_seconds: int = 10
    timeout_seconds: int = 5
    failure_threshold: int = 3
    recovery_threshold: int = 2
    outbox_limit: int = 10000
    capacity_probes: tuple[CapacityProbe, ...] = ()

    @classmethod
    def load(cls, path):
        def unique_fields(pairs):
            result = {}
            for key, value in pairs:
                if key in result:
                    raise ValueError('Duplicate watchdog configuration field')
                result[key] = value
            return result

        with Path(path).open('rb') as stream:
            encoded = stream.read(MAX_RESPONSE + 1)
        if len(encoded) > MAX_RESPONSE:
            raise ValueError('Watchdog configuration exceeds its byte budget')
        raw = json.loads(encoded, object_pairs_hook=unique_fields)
        allowed_keys = {field for field in cls.__dataclass_fields__} | {"allowed_hosts"}
        if not isinstance(raw, dict) or set(raw) - allowed_keys:
            raise ValueError("Unknown watchdog configuration field")
        hosts = raw.pop("allowed_hosts", [])
        if not isinstance(hosts, list) or not hosts or any(not isinstance(h, str) or not h for h in hosts):
            raise ValueError("Explicit local host allowlist required")

        def endpoint(value):
            if not isinstance(value, str) or any(c.isspace() for c in value):
                raise ValueError("Invalid probe/gateway URL")
            try:
                parsed = urlsplit(value)
                port = parsed.port
            except ValueError:
                raise ValueError("Invalid probe/gateway URL") from None
            if (parsed.scheme != "https" or not parsed.hostname or parsed.username is not None
                    or parsed.password is not None or parsed.query or parsed.fragment
                    or parsed.hostname.lower() not in {h.lower() for h in hosts}
                    or (port is not None and not 1 <= port <= 65535)):
                raise ValueError("Probe/gateway requires allowlisted HTTPS without URL credentials")
            return parsed.hostname.lower()

        probes = raw.pop("probes", [])
        if not isinstance(probes, list) or not 2 <= len(probes) <= 32:
            raise ValueError("Configure readiness and primary-gateway probes (2–32)")
        loaded = []
        for p in probes:
            if not isinstance(p, dict) or set(p) != {"name", "url", "expected_status"}:
                raise ValueError("Probe requires name, url and expected_status")
            if not isinstance(p["name"], str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,63}", p["name"]):
                raise ValueError("Invalid probe name")
            if not isinstance(p["expected_status"], str) or not 1 <= len(p["expected_status"]) <= 64:
                raise ValueError("Probe requires bounded JSON status")
            endpoint(p["url"])
            loaded.append(Probe(**p))
        if len({p.name for p in loaded}) != len(loaded):
            raise ValueError("Probe names must be unique")
        if not {"noc-readiness", "primary-gateway"} <= {p.name for p in loaded}:
            raise ValueError("Required noc-readiness and primary-gateway probes missing")
        capacity = raw.pop('capacity_probes', [])
        if not isinstance(capacity, list) or len(capacity) > 16:
            raise ValueError('Configure at most 16 local collector capacity probes')
        loaded_capacity = []
        for item in capacity:
            if not isinstance(item, dict) or set(item) != set(CapacityProbe.__dataclass_fields__):
                raise ValueError('Capacity probe requires exact configuration, identity and storage limits')
            if not isinstance(item['name'], str) or not re.fullmatch(r'[a-z0-9][a-z0-9-]{0,63}', item['name']):
                raise ValueError('Invalid capacity probe name')
            if any(not isinstance(item[key], str) or not re.fullmatch(r'[0-9a-f]{64}', item[key]) for key in ('configuration_sha256', 'config_revision')):
                raise ValueError('Capacity probe requires exact configuration digests')
            try:
                if not isinstance(item['collector_id'], str) or str(uuid.UUID(item['collector_id'])) != item['collector_id']:
                    raise ValueError()
            except (ValueError, AttributeError):
                raise ValueError('Invalid capacity collector identity') from None
            if (not isinstance(item['config_file'], str) or not Path(item['config_file']).is_absolute()
                    or '..' in Path(item['config_file']).parts):
                raise ValueError('Capacity configuration path must be absolute without parent traversal')
            if any(type(item[key]) is not int or not 1 <= item[key] <= 2**63 - 1 for key in ('storage_budget_bytes', 'reserve_free_bytes')):
                raise ValueError('Capacity limits must be positive bounded byte counts')
            loaded_capacity.append(CapacityProbe(**(item | {'config_file': Path(item['config_file'])})))
        if len({p.name for p in loaded + loaded_capacity}) != len(loaded) + len(loaded_capacity):
            raise ValueError('Endpoint and capacity probe names must be unique')
        fallback_host = endpoint(raw.get("fallback_url"))
        if fallback_host in {urlsplit(p.url).hostname.lower() for p in loaded}:
            raise ValueError("Fallback gateway must use an independent host")
        if not isinstance(raw.get("watchdog_id"), str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,63}", raw["watchdog_id"]):
            raise ValueError("Invalid watchdog identity")
        if not isinstance(raw.get("fallback_route"), str) or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_./-]{0,255}", raw["fallback_route"]):
            raise ValueError("Invalid fallback route reference")
        for key in ("token_file", "ca_file", "state_path"):
            if not isinstance(raw.get(key), str) or not Path(raw[key]).is_absolute():
                raise ValueError("Credential, CA and state paths must be absolute")
            raw[key] = Path(raw[key])
        for key, default, minimum, maximum in (
                ("interval_seconds", 10, 1, 300), ("timeout_seconds", 5, 1, 30),
                ("failure_threshold", 3, 1, 100), ("recovery_threshold", 2, 1, 100),
                ("outbox_limit", 10000, 10, 100000)):
            value = raw.get(key, default)
            if type(value) is not int or not minimum <= value <= maximum:
                raise ValueError("Invalid watchdog threshold/budget")
        return cls(probes=tuple(loaded), capacity_probes=tuple(loaded_capacity), **raw)

    def routing_fingerprint(self):
        # Reject identity/routing changes while durable episodes belong to an older policy.
        policy = {"id": self.watchdog_id, "route": self.fallback_route,
                  "gateway": self.fallback_url,
                  "probes": [(p.name, p.url, p.expected_status) for p in self.probes]}
        # Preserve the fingerprint of existing endpoint-only installations.
        if self.capacity_probes:
            policy['capacity_probes'] = [vars(p) | {'config_file': str(p.config_file)} for p in self.capacity_probes]
        return hashlib.sha256(json.dumps(policy, sort_keys=True).encode()).hexdigest()


def check_capacity(probe):
    # Load only the bundled inspector, never an operator-selected executable.
    spec = importlib.util.spec_from_file_location('noc_capacity_inspector', Path(__file__).resolve().parents[1] / 'scripts/check-collector-buffer.py')
    try:
        inspector = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(inspector)
        result = inspector.check(probe.config_file, probe.storage_budget_bytes, probe.reserve_free_bytes,
                                 expected_binding=probe.binding())
        status = result['status']
        if status == 'capacity_within_declared_limits':
            return True, status
        return False, 'capacity_attention' if status == 'capacity_attention' else 'capacity_unverified'
    except (OSError, ValueError, TypeError, KeyError, ImportError, SyntaxError):
        return False, 'capacity_unverified'


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise ValueError("Redirect refused")


class HTTPS:
    def __init__(self, cfg):
        self.cfg = cfg
        context = ssl.create_default_context(cafile=str(cfg.ca_file))
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        # Ignore proxy environment; these are explicitly configured local routes.
        from urllib.request import ProxyHandler
        self.opener = build_opener(ProxyHandler({}), HTTPSHandler(context=context), NoRedirect())

    def probe(self, probe):
        try:
            started = time.monotonic()
            challenge = secrets.token_hex(32)
            request = Request(probe.url, headers={"Accept": "application/json",
                              "Cache-Control": "no-cache, no-store",
                              "X-NOC-Health-Challenge": challenge})
            with self.opener.open(request, timeout=self.cfg.timeout_seconds) as response:
                if response.status != 200:
                    return False, "http_failure"
                raw = response.read(MAX_RESPONSE + 1)
                if len(raw) > MAX_RESPONSE:
                    return False, "invalid_health_response"
                health = json.loads(raw)
                if not isinstance(health, dict) or health.get("status") != probe.expected_status:
                    return False, "not_ready"
                if health.get("health_protocol") != HEALTH_PROTOCOL or health.get("health_challenge") != challenge:
                    return False, "health_freshness_unverified"
                # Socket timeouts are per I/O operation. Even if a slow response
                # eventually finishes, it cannot establish current readiness.
                if time.monotonic() - started > self.cfg.timeout_seconds:
                    return False, "probe_deadline_exceeded"
            return True, "healthy"
        except (OSError, ValueError, HTTPException):
            # Never persist URLs, TLS details, response bodies or credentials.
            return False, "probe_unavailable"

    def send(self, payload):
        try:
            token = self.cfg.token_file.read_text().strip()
            if not re.fullmatch(r"[A-Za-z0-9._~+/=-]{24,8192}", token):
                return False
            request = Request(self.cfg.fallback_url, data=json.dumps(payload, sort_keys=True).encode(),
                              headers={"Content-Type": "application/json", "Authorization": "Bearer " + token,
                                       "Idempotency-Key": payload["notification_id"]}, method="POST")
            with self.opener.open(request, timeout=self.cfg.timeout_seconds) as response:
                response.read(4096)
                return 200 <= response.status <= 299
        except (OSError, ValueError, HTTPException):
            return False


class State:
    def __init__(self, cfg):
        self.cfg = cfg
        cfg.state_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        self.db = sqlite3.connect(cfg.state_path, timeout=5)
        os.chmod(cfg.state_path, 0o600)
        self.db.row_factory = sqlite3.Row
        self.db.execute("PRAGMA journal_mode=WAL")
        self.db.execute("PRAGMA synchronous=FULL")
        self.db.execute("PRAGMA foreign_keys=ON")
        self.db.executescript("""
CREATE TABLE IF NOT EXISTS metadata(key TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS probes(name TEXT PRIMARY KEY,status TEXT NOT NULL,
 failures INTEGER NOT NULL DEFAULT 0,successes INTEGER NOT NULL DEFAULT 0,
 last_checked REAL,episode_id TEXT,last_error TEXT NOT NULL DEFAULT 'not_checked');
CREATE TABLE IF NOT EXISTS outbox(sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT UNIQUE NOT NULL,episode_id TEXT NOT NULL,phase TEXT NOT NULL,
 payload TEXT NOT NULL,state TEXT NOT NULL DEFAULT 'pending',
 attempts INTEGER NOT NULL DEFAULT 0,next_attempt REAL NOT NULL DEFAULT 0,
 accepted_at REAL,last_error TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS pending ON outbox(state,next_attempt,sequence);
""")
        policy = self.db.execute("SELECT value FROM metadata WHERE key='routing'").fetchone()
        if policy and policy[0] != cfg.routing_fingerprint():
            self.db.close()
            raise ValueError("Watchdog identity/routing changed; reconcile durable state before reconfiguration")
        with self.db:
            self.db.execute("INSERT OR IGNORE INTO metadata VALUES('routing',?)", (cfg.routing_fingerprint(),))
            for probe in cfg.probes + cfg.capacity_probes:
                self.db.execute("INSERT OR IGNORE INTO probes(name,status) VALUES(?,'initializing')", (probe.name,))

    def close(self):
        self.db.close()

    def observe(self, probe, healthy, error_class, now):
        capacity = isinstance(probe, CapacityProbe)
        valid_errors = {'capacity_within_declared_limits', 'capacity_attention', 'capacity_unverified'} if capacity else {"healthy", "http_failure", "invalid_health_response", "not_ready", "probe_unavailable", "health_freshness_unverified", "probe_deadline_exceeded"}
        if error_class not in valid_errors or (capacity and healthy != (error_class == 'capacity_within_declared_limits')):
            healthy, error_class = False, 'capacity_unverified' if capacity else 'probe_unavailable'
        with self.db:
            row = self.db.execute("SELECT * FROM probes WHERE name=?", (probe.name,)).fetchone()
            failures = 0 if healthy else min(row["failures"] + 1, self.cfg.failure_threshold)
            successes = min(row["successes"] + 1, self.cfg.recovery_threshold) if healthy else 0
            status, episode = row["status"], row["episode_id"]
            phase = None
            if failures >= self.cfg.failure_threshold and status != "alarm":
                status, episode, phase = "alarm", str(uuid.uuid4()), "firing"
            elif successes >= self.cfg.recovery_threshold and status != "healthy":
                phase = "recovered" if status == "alarm" else None
                status = "healthy"
            if phase:
                pending = self.db.execute("SELECT count(*) FROM outbox WHERE state='pending'").fetchone()[0]
                if pending >= self.cfg.outbox_limit:
                    raise RuntimeError("Watchdog outbox capacity exhausted; transition not discarded")
                notification = str(uuid.uuid4())
                payload = {"schema_version": 1, "kind": "platform_watchdog", "watchdog_id": self.cfg.watchdog_id,
                           "notification_id": notification, "occurrence_id": episode, "probe": probe.name,
                           "state": phase, "occurred_at": now, "route_ref": self.cfg.fallback_route,
                           "summary": "NOC platform probe " + probe.name + " " + phase,
                           "error_class": error_class}
                if capacity:
                    payload.update(kind='collector_capacity_watchdog', summary='Collector capacity probe ' + probe.name + ' ' + phase,
                                   collector_id=probe.collector_id, config_revision=probe.config_revision,
                                   configuration_sha256=probe.configuration_sha256,
                                   measurement_scope='Local filesystem capacity only; no quota, queue, delivery or device-health claim')
                self.db.execute("INSERT INTO outbox(id,episode_id,phase,payload) VALUES(?,?,?,?)",
                                (notification, episode, phase, json.dumps(payload, sort_keys=True)))
            self.db.execute("UPDATE probes SET status=?,failures=?,successes=?,episode_id=?,last_checked=?,last_error=? WHERE name=?",
                            (status, failures, successes, episode, now, error_class, probe.name))
        return phase

    def flush(self, transport, now, limit=16):
        # Keep accepted watchdog delivery history for 30 days; never prune pending work.
        with self.db:
            self.db.execute("DELETE FROM outbox WHERE sequence IN (SELECT sequence FROM outbox WHERE state='gateway_accepted' AND accepted_at<? ORDER BY sequence LIMIT 1000)",
                            (now - 30 * 86400,))
        # Recovery stays behind the corresponding firing page, including after restart.
        rows = self.db.execute("""SELECT * FROM outbox o WHERE state='pending' AND next_attempt<=?
 AND NOT EXISTS(SELECT 1 FROM outbox prior WHERE prior.episode_id=o.episode_id
 AND prior.sequence<o.sequence AND prior.state='pending') ORDER BY sequence LIMIT ?""", (now, limit)).fetchall()
        for row in rows:
            accepted = transport.send(json.loads(row["payload"]))
            attempts = row["attempts"] + 1
            with self.db:
                self.db.execute("UPDATE outbox SET state=?,attempts=?,next_attempt=?,accepted_at=?,last_error=? WHERE id=?",
                                ("gateway_accepted" if accepted else "pending", attempts,
                                 now + min(300, 5 * 2 ** min(attempts - 1, 6)), now if accepted else None,
                                 "" if accepted else "fallback_unavailable_or_ambiguous", row["id"]))
            LOG.info("Fallback %s; attempt %d", "accepted" if accepted else "pending", attempts)
        return len(rows)

    def report(self):
        return report(self.db, self.cfg.watchdog_id, {p.name for p in self.cfg.capacity_probes})


def report(db, watchdog_id, capacity_names=()):
    probes = [dict(row) for row in db.execute("SELECT * FROM probes ORDER BY name")]
    pending = db.execute("SELECT count(*) FROM outbox WHERE state='pending'").fetchone()[0]
    result = {"watchdog_id": watchdog_id, "probes": probes, "pending_notifications": pending,
            "health_claim": "fresh endpoint readiness only; device/service restoration is not established",
            "delivery_claim": "gateway acceptance only; no human acknowledgement asserted"}
    if capacity_names:
        for probe in probes:
            probe['probe_kind'] = 'collector_capacity' if probe['name'] in capacity_names else 'endpoint_readiness'
        result['capacity_claim'] = 'Local filesystem capacity at last inspection only; no enforced quota, queue emptiness, sample age, delivery or device-health verification'
    return result


@contextlib.contextmanager
def single_writer(path):
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    with open(str(path) + ".lock", "a", encoding="utf8") as lock:
        os.chmod(lock.name, 0o600)
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise RuntimeError("Another watchdog owns this state") from None
        yield


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True)
    parser.add_argument("--once", action="store_true", help="Probe and flush once; can send real pages")
    parser.add_argument("--status", action="store_true", help="Read local state without network requests")
    args = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    os.umask(0o077)
    try:
        cfg = Config.load(args.config)
        if args.status:
            with contextlib.closing(sqlite3.connect(cfg.state_path.as_uri() + "?mode=ro", uri=True)) as db:
                db.row_factory = sqlite3.Row
                print(json.dumps(report(db, cfg.watchdog_id, {p.name for p in cfg.capacity_probes}), indent=2))
            return 0
        with single_writer(cfg.state_path):
            state = State(cfg)
            try:
                transport = HTTPS(cfg)
                stopped = threading.Event()
                for sig in (signal.SIGTERM, signal.SIGINT):
                    signal.signal(sig, lambda *_: stopped.set())
                while not stopped.is_set():
                    state.flush(transport, time.time())
                    for probe in cfg.probes:
                        healthy, error = transport.probe(probe)
                        phase = state.observe(probe, healthy, error, time.time())
                        if phase:
                            LOG.warning("Probe %s %s", probe.name, phase)
                    for probe in cfg.capacity_probes:
                        healthy, error = check_capacity(probe)
                        phase = state.observe(probe, healthy, error, time.time())
                        if phase:
                            LOG.warning('Capacity probe %s %s', probe.name, phase)
                    state.flush(transport, time.time())
                    if args.once:
                        return 0
                    stopped.wait(cfg.interval_seconds)
            finally:
                state.close()
    except (OSError, ValueError, RuntimeError, sqlite3.Error, TypeError, KeyError):
        LOG.error("Watchdog configuration, state or capacity unavailable; inspect locally")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
