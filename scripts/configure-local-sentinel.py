#!/usr/bin/env python3
"""Configure/enroll a logs-only Sentinel in the existing loopback development app.

--connect uses the existing two development test identities for API approval;
it never changes production identities, host services or authentication controls.
"""
import argparse
import base64
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import socket
import ssl
import stat
import subprocess
import time
import uuid
import urllib.parse
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
LOCAL = ROOT / ".local"
DIRECTORY = LOCAL / "sentinel-dev"
spec = importlib.util.spec_from_file_location("local_telegraf", ROOT / "scripts/connect-local-telegraf.py")
local = importlib.util.module_from_spec(spec)
spec.loader.exec_module(local)


def private_directory(path):
    if not path.exists():
        path.mkdir(mode=0o700)
    info = path.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077 or path.resolve() != path:
        raise RuntimeError("Sentinel setup requires private owned directories without symlinks")


def private_read(path, limit=65536, binary=False):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as source:
        info = os.fstat(source.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077 or info.st_nlink != 1 or info.st_size > limit:
            raise RuntimeError("Sentinel setup requires bounded private regular files")
        data = source.read(limit + 1)
        if len(data) > limit:
            raise RuntimeError("Sentinel setup file exceeds its bound")
        return data if binary else data.decode("utf-8")


def publish(path, text):
    if path.exists() or path.is_symlink():
        if private_read(path) != text:
            raise RuntimeError("Retained Sentinel configuration differs; no files replaced")
        return
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "w") as target:
        target.write(text)
        target.flush()
        os.fsync(target.fileno())


def command(args, timeout=120):
    env = {**os.environ, "GOCACHE": str(ROOT / ".cache/go-build"), "GOTELEMETRY": "off"}
    result = subprocess.run(args, cwd=ROOT, env=env, capture_output=True, text=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError(f"{Path(args[0]).name} failed ({result.returncode}): {result.stderr[-2000:]}")
    return result.stdout


def runtime_environment():
    return {
        "NOC_SENTINEL_ADDR": "127.0.0.1:9443",
        "NOC_SENTINEL_SERVER_CERT_FILE": str(DIRECTORY / "server.pem"),
        "NOC_SENTINEL_SERVER_KEY_FILE": str(DIRECTORY / "server-key.pem"),
        "NOC_SENTINEL_CA_CERT_FILE": str(DIRECTORY / "issuer.pem"),
        "NOC_SENTINEL_CA_KEY_FILE": str(DIRECTORY / "issuer-key.pem"),
        "NOC_SENTINEL_JOURNAL_DIR": str(DIRECTORY / "originals"),
        "NOC_SENTINEL_STORAGE_KEY_FILE": str(DIRECTORY / "storage-key"),
    }


def prepare():
    os.umask(0o077)
    private_directory(LOCAL)
    private_directory(DIRECTORY)
    for name in ["originals", "identity", "metrics-queue", "log-queue"]:
        private_directory(DIRECTORY / name)
    host = json.loads(private_read(LOCAL / "telegraf-host/state.json"))
    if host.get("workspace_id") != local.CORE_WORKSPACE or host.get("site") != "Local host" or not re.fullmatch(r"[a-f0-9-]{36}", host.get("asset_id", "")):
        raise RuntimeError("An existing commissioned local host asset is required; no substitute asset created")
    go = os.environ.get("NOC_GO", "/usr/local/go/bin/go")
    # Build from the actual Go module, before restarting a working console.
    for binary, package in [("aether-sentinel", "./cmd/aether-sentinel"), ("noc-api-preflight", "./cmd/noc-api")]:
        env = {**os.environ, "GOCACHE": str(ROOT / ".cache/go-build"), "GOTELEMETRY": "off"}
        result = subprocess.run([go, "build", "-buildvcs=false", "-o", str(DIRECTORY / binary), package], cwd=ROOT / "backend", env=env, capture_output=True, text=True, timeout=180)
        if result.returncode:
            raise RuntimeError("Preflight Go build failed before restart: " + result.stderr[-2000:])
        os.chmod(DIRECTORY / binary, 0o700)
    names = ["issuer.pem", "issuer-key.pem", "server.pem", "server-key.pem", "storage-key"]
    present = [(DIRECTORY / name).exists() or (DIRECTORY / name).is_symlink() for name in names]
    if any(present) and not all(present):
        raise RuntimeError("Incomplete retained Sentinel credentials; preserve and recover them before retrying")
    if not any(present):
        for name in ["originals", "identity", "metrics-queue", "log-queue"]:
            if any((DIRECTORY / name).iterdir()):
                raise RuntimeError("Retained Sentinel data requires its original credentials")
        command(["openssl", "genpkey", "-algorithm", "ED25519", "-out", str(DIRECTORY / "issuer-key.pem")])
        command(["openssl", "req", "-new", "-x509", "-key", str(DIRECTORY / "issuer-key.pem"), "-out", str(DIRECTORY / "issuer.pem"), "-days", "90", "-subj", "/CN=AETHER ATLAS local development Sentinel issuer", "-addext", "basicConstraints=critical,CA:TRUE,pathlen:0", "-addext", "keyUsage=critical,keyCertSign,cRLSign"])
        command(["openssl", "genpkey", "-algorithm", "ED25519", "-out", str(DIRECTORY / "server-key.pem")])
        command(["openssl", "req", "-new", "-key", str(DIRECTORY / "server-key.pem"), "-out", str(DIRECTORY / "server.csr"), "-subj", "/CN=localhost"])
        publish(DIRECTORY / "server-extensions.cnf", "basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:localhost,IP:127.0.0.1\n")
        command(["openssl", "x509", "-req", "-in", str(DIRECTORY / "server.csr"), "-CA", str(DIRECTORY / "issuer.pem"), "-CAkey", str(DIRECTORY / "issuer-key.pem"), "-set_serial", "0x" + secrets.token_hex(16), "-days", "30", "-extfile", str(DIRECTORY / "server-extensions.cnf"), "-out", str(DIRECTORY / "server.pem")])
        command([str(ROOT / "bin/nocctl"), "backup-keygen", "--output", str(DIRECTORY / "storage-key")])
    for name in names:
        private_read(DIRECTORY / name)
    command(["openssl", "verify", "-purpose", "sslserver", "-verify_ip", "127.0.0.1", "-CAfile", str(DIRECTORY / "issuer.pem"), str(DIRECTORY / "server.pem")])
    managed = "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nlogs:\n  enabled: true\n  poll_milliseconds: 1000\n  files:\n    - id: aether-api-log-v1\n      path: " + json.dumps(str(DIRECTORY / "api.log")) + "\n      max_lines: 1\n      assembly_timeout_seconds: 1\n      mode: live_recovery\n"
    endpoint = managed + "control_plane:\n  origin: https://127.0.0.1:9443\n  allowed_hosts: [127.0.0.1]\n  workspace_id: " + host["workspace_id"] + "\n  server_ca_file: " + json.dumps(str(DIRECTORY / "issuer.pem")) + "\n  identity_directory: " + json.dumps(str(DIRECTORY / "identity")) + "\n  request_timeout: 10s\n  max_bytes_per_second: 1048576\n"
    for section, directory in [("queue", "metrics-queue"), ("log_queue", "log-queue")]:
        endpoint += section + ":\n  directory: " + json.dumps(str(DIRECTORY / directory)) + "\n  max_bytes: 67108864\n  max_events: 10000\n  reserve_bytes: 16777216\n"
    publish(DIRECTORY / "managed.yaml", managed)
    publish(DIRECTORY / "sentinel.yaml", endpoint)
    validation = json.loads(command([str(DIRECTORY / "aether-sentinel"), "check-config", "--config", str(DIRECTORY / "sentinel.yaml")]))
    if not validation.get("valid"):
        raise RuntimeError("Native endpoint configuration validation failed")
    publish(DIRECTORY / "runtime.json", json.dumps(runtime_environment(), indent=2) + "\n")
    return host, managed


def restart_dev():
    original_env, original_node = local.stop_project_noc()
    local.wait_local_ports()
    node = original_node or "/home/maverick/.nvm/versions/node/v24.16.0/bin/node"
    env = {**os.environ, **original_env}
    env["PATH"] = str(Path(node).parent) + os.pathsep + env.get("PATH", "")
    for key in list(env):
        if key.startswith("NOC_SENTINEL_"):
            env.pop(key)
    fd = os.open(DIRECTORY / "launcher.log", os.O_WRONLY | os.O_APPEND | os.O_CREAT | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "a") as log:
        child = subprocess.Popen([node, str(ROOT / "scripts/dev.mjs")], cwd=ROOT, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)
    deadline = time.monotonic() + 180
    api = local.API()
    while time.monotonic() < deadline:
        if child.poll() is not None:
            raise RuntimeError("Development launcher exited; review .local/sentinel-dev/launcher.log")
        if api.ready():
            return api, child
        time.sleep(0.5)
    raise RuntimeError("Development API readiness timed out")


def reviewer_api():
    api = local.API()
    credentials = json.loads(private_read(LOCAL / "dev-reviewer-credentials.json"))
    user = api.request("/auth/login", {k: credentials[k] for k in ["username", "password"]})
    api.csrf = user["csrf_token"]
    return api, user


def connect(host, managed):
    check = local.API()
    if not check.available():
        raise RuntimeError("Start the existing loopback development console first")
    user = check.login()
    base = "/api/v1/workspaces/" + host["workspace_id"]
    asset = check.request(base + "/assets/" + host["asset_id"])
    if asset.get("site") != "Local host" or asset.get("state") in ["retired", "disabled"]:
        raise RuntimeError("Existing local asset is not eligible for enrollment")
    key_paths = [".local/dev-credentials.json", ".local/dev-reviewer-credentials.json", ".local/logs-dev/password", ".local/logs-dev/storage-key", ".local/sentinel-dev/issuer-key.pem", ".local/sentinel-dev/server-key.pem", ".local/sentinel-dev/storage-key"]
    identities = {name: hashlib.sha256((ROOT / name).read_bytes()).hexdigest() for name in key_paths}
    publish(DIRECTORY / "pre-connect-identities.json", json.dumps(identities, indent=2) + "\n")
    previous_path = ROOT / "artifacts/verification/local-sentinel-api-logs.json"
    restart_path = DIRECTORY / "pre-restart-identities.json"
    if previous_path.exists() and not restart_path.exists():
        previous = json.loads(previous_path.read_text())
        files = ["issuer-key.pem", "server-key.pem", "storage-key", "identity/identity.json", "identity/applied.yaml", "metrics-queue/state.json", "log-queue/buffer.key"]
        identities = {name: hashlib.sha256((DIRECTORY / name).read_bytes()).hexdigest() for name in files}
        identities.update(first_marker=previous["marker"], first_event_id=previous["event"]["event_id"])
        publish(restart_path, json.dumps(identities, indent=2) + "\n")
    api, child = restart_dev()
    user = api.login()
    reviewer, review_user = reviewer_api()
    if user["id"] == review_user["id"]:
        raise RuntimeError("Separate development identities are required")
    snapshot = api.request(base + "/sentinel")
    if not snapshot["enabled"]:
        raise RuntimeError("Native TLS runtime is unavailable")
    state_path = DIRECTORY / "enrollment.json"
    state = json.loads(private_read(state_path)) if state_path.exists() else {"proposal_key": str(uuid.uuid4()), "hostname": host["hostname"]}
    local.private_write(state_path, json.dumps(state, indent=2) + "\n")
    if not (DIRECTORY / "identity/identity.json").exists():
        if not state.get("enrollment_id"):
            proposal = api.request(base + "/sentinel/enrollments", {"site": host["site"], "asset_id": host["asset_id"], "hostname": state["hostname"], "configuration_yaml": managed}, key=state["proposal_key"])
            state["enrollment_id"] = proposal["id"]
            local.private_write(state_path, json.dumps(state, indent=2) + "\n")
        path = base + "/sentinel/enrollments/" + state["enrollment_id"] + "/approve"
        token_path = DIRECTORY / "enrollment.token"
        if not token_path.exists():
            try:
                api.request(path, {})
                raise RuntimeError("Requester unexpectedly approved its own enrollment")
            except local.APIHTTPError as error:
                if error.status != 403:
                    raise
            approved = reviewer.request(path, {})
            if approved["enrollment"]["proposed_by"] == approved["enrollment"]["approved_by"]:
                raise RuntimeError("Enrollment approval identities are not distinct")
            publish(token_path, approved["enrollment_token"] + "\n")
        enrolled = json.loads(command([str(DIRECTORY / "aether-sentinel"), "enroll", "--config", str(DIRECTORY / "sentinel.yaml"), "--token-file", str(token_path), "--hostname", state["hostname"]]))
        state["agent_id"] = enrolled["agent_id"]
        local.private_write(state_path, json.dumps(state, indent=2) + "\n")
        token_path.unlink()
    snapshot = api.request(base + "/sentinel")
    agents = [a for a in snapshot["agents"] if a["asset_id"] == host["asset_id"] and a["hostname"] == state["hostname"] and a["state"] == "active"]
    if len(agents) != 1:
        raise RuntimeError("Expected one enrolled local endpoint")
    state["agent_id"] = agents[0]["id"]
    state["workspace_id"], state["asset_id"], state["site"] = host["workspace_id"], host["asset_id"], host["site"]
    local.private_write(state_path, json.dumps(state, indent=2) + "\n")
    deadline = time.monotonic() + 90
    while time.monotonic() < deadline:
        if child.poll() is not None:
            raise RuntimeError("Development launcher stopped during Sentinel activation")
        detail = api.request(base + "/sentinel/agents/" + state["agent_id"])
        agent = detail["agent"]
        if agent.get("applied_config_revision") == "1" and agent.get("reported_logs"):
            break
        time.sleep(1)
    else:
        raise RuntimeError("Native applied configuration/log heartbeat timed out")
    marker = "AETHER_SENTINEL_LOCAL_VERIFICATION_" + str(uuid.uuid4())
    line = json.dumps({"message": "Development verification only: " + marker, "application": "aether-atlas-api", "severity": "info"}, separators=(",", ":"))
    fd = os.open(DIRECTORY / "api.log", os.O_WRONLY | os.O_APPEND | os.O_NOFOLLOW)
    with os.fdopen(fd, "a") as log:
        log.write(line + "\n")
        log.flush()
        os.fsync(log.fileno())
    deadline = time.monotonic() + 60
    search_path = base + "/logs/search?" + urllib.parse.urlencode({"q": marker})
    while time.monotonic() < deadline:
        result = api.request(search_path)
        if result.get("count") == 1:
            break
        time.sleep(1)
    else:
        raise RuntimeError("Native smoke marker did not become searchable")
    event = result["events"][0]
    original = api.request(base + "/logs/events/" + event["event_id"] + "/original")
    raw = base64.b64decode(original["raw_base64"], validate=True)
    if raw != (line + "\n").encode() or hashlib.sha256(raw).hexdigest() != original["raw_sha256"]:
        raise RuntimeError("Protected smoke-marker original or hash differs from source bytes")
    report = {"scope": "Local development API logs only; separate test identities, no production approval/qualification", "workspace_id": host["workspace_id"], "asset_id": host["asset_id"], "agent_id": state["agent_id"], "source_id": event["source_id"], "launcher_pid": child.pid, "marker": marker, "marker_line": line, "event": event, "original": original, "agent": agent, "distinct_development_approval": True}
    output = ROOT / "artifacts/verification/local-sentinel-api-logs.json"
    output.parent.mkdir(parents=True, exist_ok=True)
    first_path = output.with_name("local-sentinel-api-logs-first.json")
    if not first_path.exists():
        first_path.write_text(json.dumps(report, indent=2) + "\n")
    output.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"agent_id": state["agent_id"], "workspace_id": host["workspace_id"], "native_tls_origin": "https://127.0.0.1:9443", "logs_searchable": True, "evidence": str(output.relative_to(ROOT))}), flush=True)


def verify():
    api = local.API()
    if not api.available():
        raise RuntimeError("The local development console is unavailable")
    user = api.login()
    state = json.loads(private_read(DIRECTORY / "enrollment.json"))
    base = "/api/v1/workspaces/" + state["workspace_id"]
    first = json.loads((ROOT / "artifacts/verification/local-sentinel-api-logs-first.json").read_text())
    current = json.loads((ROOT / "artifacts/verification/local-sentinel-api-logs.json").read_text())
    if first["marker"] == current["marker"]:
        raise RuntimeError("Run --connect once more to capture a normal restart before --verify")
    if first["agent_id"] != current["agent_id"] or current["agent_id"] != state["agent_id"]:
        raise RuntimeError("The enrolled identity changed on restart")
    checks = {}
    for record in [first, current]:
        result = api.request(base + "/logs/search?" + urllib.parse.urlencode({"q": record["marker"]}))
        if result["count"] != 1 or result["events"][0]["event_id"] != record["event"]["event_id"]:
            raise RuntimeError("Smoke-marker identity/count changed across restart")
        original = api.request(base + "/logs/events/" + record["event"]["event_id"] + "/original")
        if original != record["original"]:
            raise RuntimeError("Protected original changed across restart")
    checks["same_agent_exact_originals_and_no_marker_replay_duplicates"] = True
    baseline = json.loads(private_read(DIRECTORY / "pre-connect-identities.json"))
    for name, digest in baseline.items():
        if hashlib.sha256((ROOT / name).read_bytes()).hexdigest() != digest:
            raise RuntimeError("An existing login/log-store/native storage key changed")
    checks["existing_login_log_store_and_native_keys_unchanged"] = True
    restarted = json.loads(private_read(DIRECTORY / "pre-restart-identities.json"))
    for name, digest in restarted.items():
        if name.startswith("first_"):
            continue
        if hashlib.sha256((DIRECTORY / name).read_bytes()).hexdigest() != digest:
            raise RuntimeError("Native identity/applied config/queue key changed across restart")
    checks["identity_applied_config_and_queue_keys_preserved"] = True
    context = ssl.create_default_context(cafile=str(DIRECTORY / "issuer.pem"))
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    with socket.create_connection(("127.0.0.1", 9443), timeout=5) as plain:
        with context.wrap_socket(plain, server_hostname="127.0.0.1") as tls:
            if tls.version() != "TLSv1.3":
                raise RuntimeError("Native TLS version differs")
            server_fingerprint = hashlib.sha256(tls.getpeercert(binary_form=True)).hexdigest()
    checks["issuer_pinned_tls13_and_loopback_san"] = True
    native_path = "/api/v1/sentinel/" + state["workspace_id"] + "/agents/" + state["agent_id"] + "/configuration"
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=context))
    try:
        opener.open("https://127.0.0.1:9443" + native_path, timeout=5)
        raise RuntimeError("Native agent route unexpectedly allowed without a client certificate")
    except urllib.error.HTTPError as error:
        if error.code != 401:
            raise
    checks["native_route_denied_without_client_certificate"] = True
    try:
        with socket.create_connection(("127.0.0.1", 9443), timeout=5) as plain:
            with ssl.create_default_context().wrap_socket(plain, server_hostname="127.0.0.1"):
                raise RuntimeError("Unknown development issuer unexpectedly trusted")
    except ssl.SSLCertVerificationError:
        checks["untrusted_ca_verification_denied"] = True
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        detail = api.request(base + "/sentinel/agents/" + state["agent_id"])
        agent = detail["agent"]
        health = agent.get("reported_logs") or {}
        if agent.get("applied_config_revision") == "1" and health.get("acknowledged", 0) > 0 and health.get("queue", {}).get("events") == 0 and health.get("input_states", {}).get("aether-api-log-v1") == "available":
            break
        time.sleep(1)
    else:
        raise RuntimeError("Fresh applied configuration/log heartbeat did not show acknowledged drain")
    checks["applied_config_available_api_input_and_drained_log_queue"] = True
    source_results = api.request(base + "/logs/search?" + urllib.parse.urlencode({"q": "source_id:" + current["source_id"], "limit": "200"}))
    startup = [e for e in source_results["events"] if "AETHER ATLAS API starting" in e["message"]]
    if len(startup) < 2:
        raise RuntimeError("Actual API startup occurrences from both launches are not indexed")
    checks["actual_api_logs_from_both_launches_searchable"] = True
    others = [w for w in user["workspaces"] if w["id"] != state["workspace_id"] and w["state"] == "active"]
    if others:
        other = api.request("/api/v1/workspaces/" + others[0]["id"] + "/logs/search?" + urllib.parse.urlencode({"q": current["marker"]}))
        if other["count"] != 0:
            raise RuntimeError("Native local log became visible in another workspace")
        checks["other_workspace_search_excludes_native_marker"] = True
    modes = {}
    for name in ["issuer.pem", "issuer-key.pem", "server.pem", "server-key.pem", "storage-key", "runtime.json", "sentinel.yaml", "api.log", "identity/identity.json", "log-queue/buffer.key"]:
        private_read(DIRECTORY / name, limit=64 << 20 if name == "api.log" else 65536, binary=name == "log-queue/buffer.key")
        modes[name] = oct((DIRECTORY / name).stat().st_mode & 0o777)
    checks["private_bounded_configuration_identity_and_source_files"] = True
    report = {"scope": "Local API-log native TLS/enrollment/approval/original/index/normal-restart verification only", "checks": checks, "agent": agent, "source_id": current["source_id"], "server_certificate_sha256": server_fingerprint, "source_event_count": source_results["count"], "actual_api_startup_occurrences": len(startup), "private_modes": modes, "test_markers": [first["marker"], current["marker"]]}
    files = ["scripts/dev.mjs", "scripts/local-sentinel.mjs", "scripts/configure-local-sentinel.py", "scripts/local-sentinel.test.mjs", "backend/internal/platform/sentinel_native.go", "backend/internal/platform/sentinel_logs.go", "backend/internal/platform/logs_runtime.go"]
    report["source_hashes"] = {name: hashlib.sha256((ROOT / name).read_bytes()).hexdigest() for name in files}
    report["binary_hashes"] = {name: hashlib.sha256(path.read_bytes()).hexdigest() for name, path in {"api": ROOT / "bin/noc-api", "sentinel": DIRECTORY / "aether-sentinel", "victorialogs": LOCAL / "logs-dev/victoria-logs-prod"}.items()}
    path = ROOT / "artifacts/verification/local-sentinel-api-logs-verification.json"
    path.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"checks_passed": len(checks), "agent_id": state["agent_id"], "source_events": source_results["count"], "log_queue_events": health["queue"]["events"], "evidence": str(path.relative_to(ROOT))}), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--connect", action="store_true", help="Restart the local dev console and enroll using its two development test identities")
    modes.add_argument("--verify", action="store_true", help="Read-only verification against the two retained local delivery/restart snapshots")
    args = parser.parse_args()
    if args.verify:
        verify()
        return
    host, managed = prepare()
    print("Private local Sentinel TLS and API-log configuration prepared; retained keys preserved.", flush=True)
    if args.connect:
        connect(host, managed)


if __name__ == "__main__":
    main()
