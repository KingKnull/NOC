#!/usr/bin/env python3
"""Read local UF/Atlas state without changing collectors, keys or checkpoints.

Authenticated API reads use normal login/search audit/history. No test event is
injected and no protected original is read. Exit 0 means required checks passed,
not that a quiet source is delivering or that raw TLS is lossless.
"""
import argparse
import datetime
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import socket
import ssl
import stat
import subprocess
import urllib.parse
import uuid

SPEC = importlib.util.spec_from_file_location("uf_setup", Path(__file__).with_name("configure-local-splunk-forwarder.py"))
uf = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(uf)
UNIT = "aether-splunk-forwarder.service"
UTC = datetime.timezone.utc


def read_json(path):
    return json.loads(uf.setup.private_read(path))


def selected_profile():
    for path in (uf.LOCAL, uf.DIRECTORY):
        info = path.lstat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077 or path.resolve() != path:
            raise ValueError("invalid private profile")
    if read_json(uf.LOCAL / "collector-selection.json") != {"provider": "splunk-universal-forwarder"}:
        raise ValueError("forwarder not selected")
    state = read_json(uf.DIRECTORY / "state.json")
    if set(state) != {"workspace_id", "source_id", "asset_id", "site"}:
        raise ValueError("invalid source fields")
    for key in ("workspace_id", "source_id", "asset_id"):
        if not isinstance(state[key], str) or str(uuid.UUID(state[key])) != state[key]:
            raise ValueError("invalid source identity")
    if not isinstance(state["site"], str) or not 1 <= len(state["site"]) <= 200:
        raise ValueError("invalid site")
    if read_json(uf.DIRECTORY / "listeners.json") != [uf.listener_binding(state)]:
        raise ValueError("listener identity differs")
    return state


def service_status():
    args = ["systemctl", "--user", "show", UNIT, "--property=ActiveState,SubState,MainPID,NRestarts"]
    result = subprocess.run(args, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=5, check=True)
    if len(result.stdout) > 4096:
        raise ValueError("service response exceeds bound")
    values = dict(line.split("=", 1) for line in result.stdout.splitlines() if "=" in line)
    pid = int(values["MainPID"])
    if not 0 <= pid < 2**31:
        raise ValueError("invalid process identity")
    bound = pid > 0 and (Path("/proc") / str(pid) / "exe").resolve() == uf.HOME / "bin/splunkd"
    states = {"active", "inactive", "failed", "activating", "deactivating", "reloading", "maintenance"}
    return {"unit": UNIT, "state": values["ActiveState"] if values["ActiveState"] in states else "unknown",
            "running": values.get("ActiveState") == "active" and values.get("SubState") == "running" and bound,
            "pid": pid, "process_identity_matches": bound, "restarts": int(values["NRestarts"])}


def certificate_status(name, now):
    pem = uf.setup.private_read(uf.DIRECTORY / (name + ".pem"), binary=True)
    result = subprocess.run(["/usr/bin/openssl", "x509", "-noout", "-startdate", "-enddate"], input=pem,
                            capture_output=True, timeout=3, check=True)
    dates = dict(line.split("=", 1) for line in result.stdout.decode("ascii").splitlines())
    start, end = [datetime.datetime.fromtimestamp(ssl.cert_time_to_seconds(dates[key]), UTC) for key in ("notBefore", "notAfter")]
    remaining = (end - now).total_seconds()
    return {"valid_now": start <= now < end, "not_before": start.isoformat(), "expires_at": end.isoformat(),
            "remaining_days": round(remaining / 86400, 3), "renewal_due_within_7_days": remaining <= 7 * 86400}


def matching_connections(tcp, owned_inodes):
    # Linux /proc TCP records use little-endian IPv4 and hexadecimal ports.
    remote = "0100007F:" + format(17414, "04X")
    return sum(len(fields) > 9 and fields[2] == remote and fields[3] == "01" and fields[9] in owned_inodes
               for line in tcp.splitlines()[1:] for fields in [line.split()])


def forwarder_connection(pid):
    process = Path("/proc") / str(pid)
    if (process / "exe").resolve() != uf.HOME / "bin/splunkd":
        raise ValueError("forwarder process changed")
    owned = set()
    for index, fd in enumerate((process / "fd").iterdir()):
        if index >= 65536:
            raise ValueError("descriptor inspection exceeds bound")
        try:
            link = os.readlink(fd)
        except FileNotFoundError:
            continue  # A descriptor can close during this read-only snapshot.
        if link.startswith("socket:[") and link.endswith("]"):
            owned.add(link[8:-1])
    with (process / "net/tcp").open() as source:
        tcp = source.read((1 << 20) + 1)
    if len(tcp) > 1 << 20:
        raise ValueError("connection inspection exceeds bound")
    count = matching_connections(tcp, owned)
    return {"destination": "127.0.0.1:17414", "established_connections_owned_by_UF": count,
            "state": "established" if count else "not_connected", "application_acknowledgement": False}


def receiver_status():
    # Check the exact configured identity, not merely an open TCP port.
    ca = uf.setup.private_read(uf.DIRECTORY / "ca.pem")
    for name in ("client.pem", "client-key.pem"):
        uf.setup.private_read(uf.DIRECTORY / name)
    expected = ssl.PEM_cert_to_DER_cert(uf.setup.private_read(uf.DIRECTORY / "server.pem"))
    context = ssl.create_default_context(cadata=ca)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    context.load_cert_chain(uf.DIRECTORY / "client.pem", uf.DIRECTORY / "client-key.pem")
    with socket.create_connection(("127.0.0.1", 17414), timeout=3) as tcp:
        with context.wrap_socket(tcp, server_hostname="127.0.0.1") as connection:
            if connection.getpeercert(binary_form=True) != expected:
                raise ValueError("receiver certificate differs")
            return {"address": "127.0.0.1:17414", "server_identity_verified": True, "tls_version": connection.version(),
                    "server_sha256": hashlib.sha256(expected).hexdigest(), "event_sent": False,
                    "client_binding": "configured fingerprint checked; no application acknowledgement probed"}


def clock_observation(value, now, freshness_seconds):
    try:
        stamp = datetime.datetime.fromisoformat(value.replace("Z", "+00:00"))
        if stamp.utcoffset() is None:
            raise ValueError("unqualified clock")
        age = (now - stamp).total_seconds()
    except (AttributeError, TypeError, ValueError, OverflowError):
        return {"state": "unobserved", "at": None, "age_seconds": None}
    return {"state": "clock_ahead" if age < 0 else "recent" if age <= freshness_seconds else "stale_or_quiet",
            "at": stamp.astimezone(UTC).isoformat(), "age_seconds": round(age, 3)}


def collect_status(now=None, freshness_seconds=300, api=None, clock=None):
    clock = clock or ((lambda: now) if now is not None else (lambda: datetime.datetime.now(UTC)))
    now = clock()
    result = {"recorded_at": now.isoformat(), "checks_passed": False, "issues": [], "warnings": [],
              "delivery_boundary": "Raw TLS has no application/indexer ACK; observations do not establish lossless delivery."}
    issues, warnings = result["issues"], result["warnings"]
    try:
        state = selected_profile()
        result["source_id"] = state["source_id"]
    except (OSError, RuntimeError, TypeError, ValueError, KeyError):
        issues.append("selected_private_profile_invalid_or_unavailable")
        return result  # Never contact a destination from an invalid profile.
    try:
        result["service"] = service_status()
        if not result["service"]["running"]:
            issues.append("forwarder_not_running_with_expected_identity")
        else:
            result["forwarder_connection"] = forwarder_connection(result["service"]["pid"])
            if result["forwarder_connection"]["state"] != "established":
                issues.append("forwarder_not_connected_to_atlas")
    except (OSError, subprocess.SubprocessError, ValueError, KeyError):
        issues.append("forwarder_service_or_connection_state_unavailable")
    result["certificates"] = {}
    for name in ("ca", "server", "client"):
        try:
            cert = certificate_status(name, now)
            result["certificates"][name] = cert
            if not cert["valid_now"]:
                issues.append(name + "_certificate_not_currently_valid")
            elif cert["renewal_due_within_7_days"]:
                warnings.append(name + "_certificate_renewal_due_within_7_days")
        except (OSError, RuntimeError, subprocess.SubprocessError, ValueError, KeyError, UnicodeError):
            issues.append(name + "_certificate_metadata_unavailable")
    try:
        checkpoint = uf.HOME / "var/lib/splunk/modinputs/journald/atlas_local.checkpoint"
        result["native_journal_checkpoint_present"] = bool(uf.setup.private_read(checkpoint))
        if not result["native_journal_checkpoint_present"]:
            issues.append("native_journal_checkpoint_empty")
    except (OSError, RuntimeError, UnicodeError):
        issues.append("native_journal_checkpoint_unavailable")
    try:
        result["receiver"] = receiver_status()
    except (OSError, RuntimeError, ssl.SSLError, ValueError):
        issues.append("receiver_tls_unavailable_or_identity_invalid")
    try:
        api = api or uf.setup.local.API()
        result["atlas_api_ready"] = api.available() and api.ready()
        if not result["atlas_api_ready"]:
            issues.append("atlas_api_not_ready")
            return result
        api.login()
        base = "/api/v1/workspaces/" + state["workspace_id"] + "/logs"
        source = api.request(base + "/sources/" + state["source_id"])
        if not isinstance(source, dict) or any(source.get(key) != state[key] for key in ("asset_id", "site")) or source.get("id") != state["source_id"]:
            raise ValueError("source scope differs")
        result["source_enabled"] = source.get("state") == "enabled"
        if not result["source_enabled"]:
            issues.append("atlas_source_not_enabled")
        result["acceptance"] = clock_observation(source.get("last_received_at"), clock(), freshness_seconds)
        count = source.get("received_events")
        result["acceptance"]["received_events"] = count if isinstance(count, int) and not isinstance(count, bool) and count >= 0 else None
        health = api.request(base + "/health")
        storage = health.get("storage") if isinstance(health, dict) else None
        if not isinstance(storage, dict):
            raise ValueError("invalid storage health evidence")
        result["search_backend_available"] = storage.get("available") is True
        if not result["search_backend_available"]:
            issues.append("search_backend_unavailable")
        query = urllib.parse.urlencode({"q": "source_id:" + state["source_id"], "limit": 1,
            "from": (now - datetime.timedelta(hours=1)).isoformat(), "to": now.isoformat()})
        page = api.request(base + "/search?" + query)
        events = page["events"]
        if not isinstance(events, list) or len(events) > 1 or any(not isinstance(e, dict) or e.get("source_id") != state["source_id"] for e in events):
            raise ValueError("search source scope differs")
        result["search_projection"] = clock_observation(events[0].get("received_timestamp") if events else None, clock(), freshness_seconds)
        result["search_projection"]["events_returned"] = len(events)
        result["search_projection"]["window"] = "event time within the last hour; not an intake queue census"
        for name in ("acceptance", "search_projection"):
            if result[name]["state"] != "recent":
                warnings.append(name + "_quiet_stale_or_clock_unconfirmed")
    except (uf.setup.local.SetupError, OSError, RuntimeError, ValueError, TypeError, KeyError):
        issues.append("authenticated_atlas_observation_unavailable_or_invalid")
    result["checks_passed"] = not issues
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--freshness-seconds", type=int, default=300, help="Observation age threshold, 10..86400; quiet is not an outage")
    args = parser.parse_args()
    if not 10 <= args.freshness_seconds <= 86400:
        parser.error("--freshness-seconds must be between 10 and 86400")
    result = collect_status(freshness_seconds=args.freshness_seconds)
    print(json.dumps(result, indent=2))
    return 0 if result["checks_passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
