#!/usr/bin/env python3
"""Commission the installed Linux Telegraf agent against the local NOC.

Run as the normal desktop user. System changes use sudo; enrollment approval
continues to require a different authorized NOC person. --check is read-only.
"""

import argparse
import base64
import datetime
import fcntl
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import tomllib
import urllib.error
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
LOCAL = ROOT / ".local"
STORE = LOCAL / "telemetry-dev"
HOST = LOCAL / "telegraf-host"
ORIGIN = "http://127.0.0.1:9258"
# Version used by the official single-node quick start, reviewed 2026-11-03:
# https://docs.victoriametrics.com/victoriametrics/quick-start/
# Resolve and record its immutable repository digest before creating a container.
DEFAULT_IMAGE = "victoriametrics/victoria-metrics:v1.154.0"
CONTAINER = "noc-victoriametrics-dev"
CORE_WORKSPACE = "10000000-0000-4000-8000-000000000001"


class SetupError(Exception):
    pass


class APIHTTPError(SetupError):
    def __init__(self, status, path):
        self.status = status
        super().__init__(f"NOC request failed: HTTP {status} for {path}.")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise SetupError("Unexpected HTTP redirect; setup stopped.")


def private_write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    path.parent.chmod(0o700)
    fd, temporary = tempfile.mkstemp(dir=path.parent, prefix=".setup-")
    try:
        with os.fdopen(fd, "w") as output:
            output.write(value)
            output.flush()
            os.fsync(output.fileno())
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def save_state(state):
    private_write(HOST / "state.json", json.dumps(state, indent=2) + "\n")


class API:
    def __init__(self):
        self.opener = urllib.request.build_opener(
            urllib.request.ProxyHandler({}), NoRedirect(),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        )
        self.csrf = ""

    def request(self, path, body=None, version=None, key=None):
        headers = {"Origin": ORIGIN}
        if self.csrf:
            headers["X-CSRF-Token"] = self.csrf
        if body is not None:
            headers["Content-Type"] = "application/json"
            headers["Idempotency-Key"] = key or str(uuid.uuid4())
        if version is not None:
            headers["If-Match"] = str(version)
        request = urllib.request.Request(
            ORIGIN + path, headers=headers,
            data=json.dumps(body).encode() if body is not None else None,
        )
        try:
            with self.opener.open(request, timeout=15) as response:
                data = response.read(2 * 1024 * 1024 + 1)
        except urllib.error.HTTPError as error:
            raise APIHTTPError(error.code, path) from None
        except (urllib.error.URLError, TimeoutError, OSError):
            raise SetupError(f"NOC is unreachable at {ORIGIN}.") from None
        if len(data) > 2 * 1024 * 1024:
            raise SetupError("NOC response exceeds the setup response limit.")
        return json.loads(data)

    def available(self):
        try:
            config = self.request("/api/v1/auth/config")
        except SetupError:
            return False
        if not config.get("development") or config.get("mode") != "local":
            raise SetupError("This helper supports the local development installation only.")
        return True

    def login(self):
        try:
            credentials = json.loads((LOCAL / "dev-credentials.json").read_text())
            body = {key: credentials[key] for key in ("username", "password")}
        except (OSError, KeyError, ValueError):
            raise SetupError("Local sign-in credentials are unavailable. Start npm run dev first.") from None
        user = self.request("/auth/login", body)
        self.csrf = user["csrf_token"]
        return user

    def ready(self):
        if not self.available():
            return False
        try:
            return self.request("/health/ready").get("status") == "ready"
        except SetupError:
            return False


def command(args, capture=False):
    result = subprocess.run(args, cwd=ROOT, text=True,
                            stdout=subprocess.PIPE if capture else None,
                            stderr=subprocess.PIPE if capture else None)
    if result.returncode:
        # Arguments can include secrets in other programs; report only executable.
        raise SetupError(f"{Path(args[0]).name} failed (exit {result.returncode}).")
    return result.stdout if capture else ""


def sudo():
    if os.geteuid() == 0:
        raise SetupError("Run this helper as your normal desktop user, without sudo.")
    command(["sudo", "-v"])


def setup_store(image):
    STORE.mkdir(parents=True, exist_ok=True, mode=0o700)
    STORE.chmod(0o700)
    password_file = STORE / "password"
    if not password_file.exists():
        private_write(password_file, secrets.token_hex(32))
    password = password_file.read_text().strip()
    if len(password) < 24 or any(c in password for c in "\r\n"):
        raise SetupError("Existing telemetry password is invalid; preserve it and review setup.")
    # Bind mounts retain the host file's UID and mode. A root container with
    # all capabilities dropped cannot read a mode-0600 desktop-user file.
    # The private mode-0700 parent protects the host secret; the mounted file
    # must be readable by the container, as with Compose's file-backed secrets.
    password_file.chmod(0o644)
    docker = ["docker"]
    if subprocess.run(docker + ["info"], stdout=subprocess.DEVNULL,
                      stderr=subprocess.DEVNULL).returncode:
        docker = ["sudo", "docker"]
        command(docker + ["info"], capture=True)
    existing = subprocess.run(docker + ["inspect", CONTAINER], text=True,
                              stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if existing.returncode == 0:
        config = json.loads(existing.stdout)[0]
        mounts = config.get("Mounts", [])
        binding = config.get("HostConfig", {}).get("PortBindings", {}).get("8428/tcp", [])
        expected_args = {"-storageDataPath=/storage", "-retentionPeriod=30d",
                         "-dedup.minScrapeInterval=1ms", "-httpAuth.username=noc",
                         "-httpAuth.password=file:///run/secrets/telemetry_password"}
        if (not any(m.get("Source") == str(password_file) and
                    m.get("Destination") == "/run/secrets/telemetry_password" and
                    not m.get("RW") for m in mounts)
                or binding != [{"HostIp": "127.0.0.1", "HostPort": "8428"}]
                or set(config.get("Config", {}).get("Cmd", [])) != expected_args):
            raise SetupError(f"Existing {CONTAINER} has a different configuration; it was preserved.")
        command(docker + ["start", CONTAINER], capture=True)
    else:
        try:
            info = json.loads(command(docker + ["image", "inspect", image], capture=True))[0]
        except SetupError:
            command(docker + ["pull", image])
            info = json.loads(command(docker + ["image", "inspect", image], capture=True))[0]
        digests = info.get("RepoDigests", [])
        if "@sha256:" in image:
            digest = image
        elif digests:
            digest = digests[0]
        else:
            raise SetupError("The selected image has no repository digest; supply a digest-pinned image.")
        private_write(STORE / "image.txt", digest + "\n")
        command(docker + ["run", "-d", "--name", CONTAINER, "--restart", "unless-stopped",
                         "--publish", "127.0.0.1:8428:8428", "--read-only", "--tmpfs", "/tmp",
                         "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
                         "--mount", "type=volume,source=noc_telemetry_dev,target=/storage",
                         "--mount", f"type=bind,source={password_file},target=/run/secrets/telemetry_password,readonly",
                         digest, "-storageDataPath=/storage", "-retentionPeriod=30d",
                         "-dedup.minScrapeInterval=1ms", "-httpAuth.username=noc",
                         "-httpAuth.password=file:///run/secrets/telemetry_password"])
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    authorization = base64.b64encode(("noc:" + password).encode()).decode()
    last_error = "No authenticated query response received."
    for _ in range(30):
        request = urllib.request.Request("http://127.0.0.1:8428/api/v1/query?query=1",
                                         headers={"Authorization": "Basic " + authorization})
        try:
            with opener.open(request, timeout=2) as response:
                if json.loads(response.read(65536)).get("status") == "success":
                    return
                last_error = "Query returned an unsuccessful result."
        except urllib.error.HTTPError as error:
            last_error = f"Authenticated query returned HTTP {error.code}."
            if error.code in (401, 403):
                break
        except (urllib.error.URLError, TimeoutError, OSError) as error:
            last_error = f"Authenticated query failed: {error}."
        time.sleep(2)
    raise store_diagnostics(docker, password, last_error)


def store_diagnostics(docker, password, last_error):
    pieces = [last_error]
    for args in (["inspect", "--format", "{{json .State}}", CONTAINER],
                 ["logs", "--tail", "60", CONTAINER]):
        try:
            result = subprocess.run(docker + args, text=True, stdout=subprocess.PIPE,
                                    stderr=subprocess.STDOUT, timeout=10)
            pieces.append(result.stdout or "No Docker diagnostic output.")
        except (OSError, subprocess.TimeoutExpired):
            pieces.append("Docker diagnostics were unavailable.")
    diagnostics = "\n".join(pieces)
    for secret in (password, base64.b64encode(("noc:" + password).encode()).decode()):
        diagnostics = diagnostics.replace(secret, "[redacted]")
        last_error = last_error.replace(secret, "[redacted]")
    diagnostics = diagnostics[-32000:]
    private_write(STORE / "docker-startup.log", diagnostics + "\n")
    return SetupError("VictoriaMetrics authenticated readiness failed: " + last_error + "\n" + diagnostics[-4000:]
                      + "\nFull diagnostics: .local/telemetry-dev/docker-startup.log")


def project_snapshot():
    found = {}
    for process in Path("/proc").iterdir():
        if not process.name.isdigit():
            continue
        try:
            if process.stat().st_uid != os.getuid():
                continue
            fields = (process / "stat").read_text().rsplit(") ", 1)[1].split()
            found[int(process.name)] = {
                "parent": int(fields[1]), "state": fields[0], "started": fields[19],
                "cwd": Path(os.readlink(process / "cwd")).resolve(),
                "exe": Path(os.readlink(process / "exe").removesuffix(" (deleted)")).resolve(),
                "args": [os.fsdecode(arg) for arg in (process / "cmdline").read_bytes().split(b"\0") if arg],
            }
        except (OSError, UnicodeError):
            continue
    return found


def project_process_kind(info):
    if info["exe"].name in ("node", "nodejs"):
        if (info["cwd"] == ROOT and any(arg in ("scripts/dev.mjs", str(ROOT / "scripts/dev.mjs")) for arg in info["args"])):
            return "launcher"
        if info["cwd"] == ROOT / "frontend":
            for arg in info["args"]:
                if arg.endswith(("/vite", "/vite.js")) and (info["cwd"] / arg).resolve() == ROOT / "frontend/node_modules/vite/bin/vite.js":
                    return "vite"
    if info["cwd"] == ROOT and info["exe"] == ROOT / "bin/noc-api":
        return "api"
    return ""


def listening_inodes():
    inodes = set()
    for name in ("tcp", "tcp6"):
        for line in (Path("/proc/net") / name).read_text().splitlines()[1:]:
            fields = line.split()
            if fields[3] == "0A" and int(fields[1].rsplit(":", 1)[1], 16) in (8728, 9258):
                inodes.add("socket:[" + fields[9] + "]")
    return inodes


def process_has_listener(pid, inodes):
    try:
        for fd in (Path("/proc") / str(pid) / "fd").iterdir():
            try:
                if os.readlink(fd) in inodes:
                    return True
            except OSError:
                continue
    except OSError:
        pass
    return False


def process_running(pid, started):
    try:
        fields = (Path("/proc") / str(pid) / "stat").read_text().rsplit(") ", 1)[1].split()
        return fields[19] == started and fields[0] != "Z"
    except OSError:
        return False


def signal_process(pid, info, sig):
    if process_running(pid, info["started"]):
        try:
            os.kill(pid, sig)
        except ProcessLookupError:
            pass


def stop_project_noc():
    snapshot = project_snapshot()
    roots = {pid for pid, info in snapshot.items() if project_process_kind(info) == "launcher"}
    original_env, original_node = {}, None
    if roots:
        source = max(roots, key=lambda pid: int(snapshot[pid]["started"]))
        original_node = str(snapshot[source]["exe"])
        # Preserve database/toolchain settings in memory, without logging them.
        for entry in (Path("/proc") / str(source) / "environ").read_bytes().split(b"\0"):
            key, separator, value = entry.partition(b"=")
            if separator:
                original_env[os.fsdecode(key)] = os.fsdecode(value)
    selected = set(roots)
    while True:
        descendants = {pid for pid, info in snapshot.items() if info["parent"] in selected}
        if descendants <= selected:
            break
        selected.update(descendants)
    inodes = listening_inodes()
    for pid, info in snapshot.items():
        if project_process_kind(info) in ("vite", "api") and process_has_listener(pid, inodes):
            selected.add(pid)
    if selected:
        print("Stopping this project's dev processes and leftover NOC listeners.", flush=True)
        for pid in roots:
            signal_process(pid, snapshot[pid], signal.SIGTERM)
        for pid in selected - roots:
            signal_process(pid, snapshot[pid], signal.SIGTERM)
        for _ in range(40):
            alive = {pid for pid in selected if process_running(pid, snapshot[pid]["started"])}
            if not alive:
                break
            time.sleep(0.25)
        else:
            for pid in alive:
                signal_process(pid, snapshot[pid], signal.SIGKILL)
            for _ in range(20):
                if not any(process_running(pid, snapshot[pid]["started"]) for pid in selected):
                    break
                time.sleep(0.25)
            else:
                raise SetupError("Owned NOC processes did not stop; no replacement was started.")
    return original_env, original_node


def wait_local_ports():
    for _ in range(40):
        busy = []
        for port in (8728, 9258):
            try:
                with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
                    probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
                    probe.bind(("127.0.0.1", port))
            except OSError:
                busy.append(port)
        if not busy:
            return
        time.sleep(0.25)
    raise SetupError(f"Local ports {busy} are still occupied; no competing NOC was started.")


def start_noc(api):
    environment = {
        "NOC_TELEMETRY_URL": "http://127.0.0.1:8428",
        "NOC_TELEMETRY_ALLOWED_HOSTS": "127.0.0.1",
        "NOC_TELEMETRY_ALLOW_INTERNAL_HTTP": "1",
        "NOC_TELEMETRY_PASSWORD_FILE": str(STORE / "password"),
    }
    private_write(STORE / "runtime.json", json.dumps(environment, indent=2) + "\n")
    original_env, original_node = stop_project_noc()
    wait_local_ports()
    node = original_node or shutil.which("node")
    if not node:
        candidates = sorted((Path.home() / ".nvm/versions/node").glob("*/bin/node"),
                            key=lambda path: tuple(int(part) for part in re.findall(r"\d+", path.parent.parent.name)))
        node = str(candidates[-1]) if candidates else None
    if not node:
        raise SetupError("Node.js is unavailable; start npm run dev in your normal terminal.")
    env = {**os.environ, **original_env, **environment}
    env.pop("NOC_TELEMETRY_PASSWORD", None)
    env["PATH"] = str(Path(node).parent) + os.pathsep + env.get("PATH", "")
    log_path = STORE / "noc.log"
    fd = os.open(log_path, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    with os.fdopen(fd, "a") as log:
        launcher = subprocess.Popen([node, str(ROOT / "scripts/dev.mjs")], cwd=ROOT, env=env,
                                    stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)
    ready_since = None
    for _ in range(180):
        if launcher.poll() is not None:
            raise SetupError(f"NOC launcher exited ({launcher.returncode}). Review {log_path}.")
        if api.ready():
            now = time.monotonic()
            if ready_since is None:
                ready_since = now
            elif now - ready_since >= 2:
                try:
                    user = api.login()
                except APIHTTPError as error:
                    if error.status not in (500, 502, 503):
                        raise
                    ready_since = None
                else:
                    if launcher.poll() is None:
                        return user
        else:
            ready_since = None
        time.sleep(1)
    raise SetupError(f"NOC did not reach stable database/login readiness. Review {log_path}.")


def enroll(api, user, state, site, requested_workspace):
    workspaces = [w for w in user["workspaces"] if w["role"] == "admin" and w["state"] == "active"]
    chosen = requested_workspace or state.get("workspace_id")
    if not chosen and any(w["id"] == CORE_WORKSPACE for w in workspaces):
        chosen = CORE_WORKSPACE
    if chosen:
        workspaces = [w for w in workspaces if w["id"] == chosen]
    if len(workspaces) != 1:
        raise SetupError("Use --workspace ID to select one active workspace where you are an administrator.")
    workspace = workspaces[0]
    site = state.get("site") or site or (workspace.get("sites") or ["Local host"])[0]
    if workspace.get("sites") and site not in workspace["sites"]:
        raise SetupError("The selected site is outside your workspace membership.")
    state.update(workspace_id=workspace["id"], site=site)
    state.setdefault("hostname", socket.gethostname())
    state.setdefault("connector_key", str(uuid.uuid4()))
    state.setdefault("asset_key", str(uuid.uuid4()))
    save_state(state)
    base = f"/api/v1/workspaces/{workspace['id']}"
    if not state.get("connector_id"):
        result = api.request(base + "/connectors", {"name": "Telegraf · " + state["hostname"],
                             "kind": "telegraf", "site": site}, key=state["connector_key"])
        state["connector_id"] = result["id"]
        if result.get("credential_token"):
            state["token"] = result["credential_token"]
        save_state(state)
    path = base + "/connectors/" + state["connector_id"]
    connector = api.request(path)
    if connector.get("kind") != "telegraf" or connector.get("site") != site or connector.get("state") == "disabled":
        raise SetupError("Saved integration is no longer eligible; it was preserved.")
    if not state.get("token"):
        if connector.get("collector_config"):
            raise SetupError("Saved credential is missing for an approved integration; rotate it through the NOC.")
        result = api.request(path + "/rotate-credential", {}, version=connector["version"])
        state["token"] = result["credential_token"]
        save_state(state)
        connector = result
    if not state.get("asset_id"):
        hostname = re.sub(r"[^A-Za-z0-9_.-]", "-", state["hostname"])[:100]
        result = api.request(base + "/assets", {"name": state["hostname"], "source_id": "telegraf:host:" + hostname,
                             "connector_id": state["connector_id"], "site": site, "type": "host"},
                             key=state["asset_key"])
        state["asset_id"] = result["id"]
        save_state(state)
    for definition in (connector.get("collector_config"), connector.get("collector_candidate")):
        if definition and (definition.get("template") != "host_linux" or definition.get("asset_id") != state["asset_id"]):
            raise SetupError("Saved integration has another enrollment; it was preserved.")
    if not connector.get("collector_config") and not connector.get("collector_candidate"):
        connector = api.request(path + "/collector-propose", {
            "template": "host_linux", "asset_id": state["asset_id"], "settings_json": "{}",
            "max_age_seconds": "180", "reason": "Enroll the installed local Linux Telegraf host with heartbeat and sample coverage.",
        }, version=connector["version"])
    return path, connector


def wait_approval(api, path, connector):
    if not connector.get("collector_config"):
        print(f"Enrollment submitted: {connector['name']} ({connector['id']}).", flush=True)
        print(f"A different lead/admin must approve it in {ORIGIN} → Integrations.", flush=True)
        if connector.get("site") == "Local host" and "10000000-0000-4000-8000-000000000001" in path:
            print("For local development testing, sign in with the reviewer login from .local/dev-reviewer-credentials.json and approve this enrollment in Core network. This is a test identity, not independent human review.", flush=True)
        print("Waiting for that approval. Ctrl+C preserves enrollment; rerun this command to resume.", flush=True)
    while not connector.get("collector_config"):
        time.sleep(3)
        connector = api.request(path)
        if connector.get("state") == "disabled":
            raise SetupError("Integration was disabled; setup stopped.")
        if not connector.get("collector_candidate") and not connector.get("collector_config"):
            raise SetupError("Enrollment was withdrawn; setup stopped.")
    return connector["collector_config"]


def validate_config(text, definition, state):
    config = tomllib.loads(text)
    inputs = {"internal", "cpu", "mem", "disk", "diskio", "net", "system"}
    outputs = config.get("outputs", {}).get("http", [])
    if (definition.get("template") != "host_linux" or definition.get("asset_id") != state["asset_id"]
            or not definition.get("approved_by") or definition.get("approved_by") == definition.get("requested_by")
            or not re.fullmatch(r"[a-f0-9]{64}", definition.get("definition_hash", ""))
            or config.get("global_tags", {}).get("noc_config_revision") != definition["definition_hash"]
            or set(config.get("inputs", {})) != inputs
            or set(config.get("outputs", {})) != {"http"} or len(outputs) != 1
            or config.get("processors") or config.get("aggregators") or config.get("secretstores")):
        raise SetupError("Exported configuration does not match this approved Linux-host enrollment.")
    output = outputs[0]
    if (output.get("url") != ORIGIN + "/api/v1/ingest/" + state["connector_id"] + "/telegraf"
            or output.get("method") != "POST" or output.get("data_format") != "json"
            or output.get("json_timestamp_units") != "1ns" or output.get("use_batch_format") is not True
            or output.get("headers", {}).get("Authorization") != "Bearer ${NOC_INGRESS_TOKEN}"):
        raise SetupError("Exported output does not match the local NOC ingestion endpoint.")


def install_collector(api, path, definition, state):
    exported = api.request(path + "/collector-config")
    if exported.get("definition_hash") != definition["definition_hash"]:
        raise SetupError("Approval changed during export; rerun setup.")
    validate_config(exported["config"], definition, state)
    if not re.fullmatch(r"[a-f0-9]{64}", state.get("token", "")):
        raise SetupError("Saved integration credential is invalid.")
    config_file, env_file = HOST / "telegraf.conf", HOST / "noc.env"
    private_write(config_file, exported["config"])
    private_write(env_file, "NOC_INGRESS_TOKEN=" + state["token"] + "\n")
    stage = "/etc/telegraf/noc-setup-" + uuid.uuid4().hex
    staged_config, staged_env = stage + ".conf", stage + ".env"
    try:
        command(["sudo", "install", "-o", "root", "-g", "telegraf", "-m", "0640", str(config_file), staged_config])
        command(["sudo", "install", "-o", "root", "-g", "root", "-m", "0600", str(env_file), staged_env])
        print("Testing approved host inputs as the Telegraf service user.", flush=True)
        test = subprocess.run([
            "sudo", "systemd-run", "--wait", "--pipe", "--collect",
            "--property=User=telegraf", "--property=Group=telegraf",
            "--property=EnvironmentFile=" + staged_env,
            "/usr/bin/telegraf", "--config", staged_config, "--test",
        ], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        private_write(HOST / "test.log", test.stdout)
        if test.returncode or re.search(r"\bE!", test.stdout):
            raise SetupError("Host validation failed; see .local/telegraf-host/test.log. Existing service configuration was preserved.")
        targets = {
            "/etc/telegraf/telegraf.conf": (config_file, "telegraf", "0640"),
            "/etc/telegraf/noc.env": (env_file, "root", "0600"),
            "/etc/systemd/system/telegraf-noc.service": (ROOT / "deployment/telegraf-noc.service", "root", "0644"),
        }
        suffix = ".pre-atlas-" + datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ") + "-" + uuid.uuid4().hex[:8]
        backups = {}
        for target in targets:
            backups[target] = target + suffix if Path(target).exists() else None
            if backups[target]:
                command(["sudo", "cp", "-a", target, backups[target]])
        previously_active = {name: subprocess.run(["sudo", "systemctl", "is-active", "--quiet", name]).returncode == 0
                             for name in ("telegraf", "telegraf-noc")}
        try:
            for name, active in previously_active.items():
                if active:
                    command(["sudo", "systemctl", "stop", name])
            for target, (source, group, mode) in targets.items():
                command(["sudo", "install", "-o", "root", "-g", group, "-m", mode, str(source), target])
            command(["sudo", "systemctl", "daemon-reload"])
            began = time.time()
            command(["sudo", "systemctl", "start", "telegraf-noc"])
            print("Waiting for fresh NOC heartbeat, source samples and CPU time series.", flush=True)
            received = False
            for _ in range(40):
                if subprocess.run(["sudo", "systemctl", "is-active", "--quiet", "telegraf-noc"]).returncode:
                    raise SetupError("The Telegraf service stopped; inspect journalctl -u telegraf-noc.")
                telemetry = api.request(path + "/telemetry?metric=telegraf_cpu_usage_idle")
                if received_samples(telemetry, began):
                    received = True
                    break
                time.sleep(3)
            if not received:
                raise SetupError("No fresh Telegraf delivery was confirmed within two minutes.")
        except BaseException:
            print("Restoring previous Telegraf configuration and service state.", file=sys.stderr, flush=True)
            subprocess.run(["sudo", "systemctl", "stop", "telegraf-noc"], check=False)
            for target, backup in backups.items():
                command(["sudo", "cp", "-a", backup, target] if backup else ["sudo", "rm", "-f", target])
            command(["sudo", "systemctl", "daemon-reload"])
            for name, active in previously_active.items():
                if active:
                    command(["sudo", "systemctl", "start", name])
            raise
        command(["sudo", "systemctl", "disable", "telegraf"])
        command(["sudo", "systemctl", "enable", "telegraf-noc"])
        state["installed_definition_hash"] = definition["definition_hash"]
        state["connected_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        state["system_backups"] = backups
        save_state(state)
        print(f"Connected {state['hostname']} to AETHER ATLAS: fresh heartbeat and CPU samples confirmed.", flush=True)
    finally:
        subprocess.run(["sudo", "rm", "-f", staged_config, staged_env], check=False)


def received_samples(telemetry, began):
    try:
        clocks = [datetime.datetime.fromisoformat(telemetry[field].replace("Z", "+00:00")).timestamp()
                  for field in ("last_seen", "last_sample_at")]
    except (KeyError, ValueError, TypeError):
        return False
    series = telemetry.get("series", {})
    try:
        fresh_cpu = any(float(value[0]) >= began
                        for row in series.get("data", {}).get("result", [])
                        for value in row.get("values", []))
    except (IndexError, TypeError, ValueError):
        return False
    return (telemetry.get("store_configured") is True
            and telemetry.get("heartbeat_status") == "current"
            and all(clock >= began for clock in clocks)
            and series.get("status") == "success"
            and fresh_cpu)


def check():
    print(f"Telegraf: {shutil.which('telegraf') or 'not installed'}")
    try:
        print(f"Local NOC: {'reachable' if API().available() else 'unreachable'} at {ORIGIN}")
    except SetupError as error:
        print(error)
    docker = shutil.which("docker")
    accessible = bool(docker) and subprocess.run([docker, "info"], stdout=subprocess.DEVNULL,
                                                stderr=subprocess.DEVNULL).returncode == 0
    print(f"Docker: {'accessible' if accessible else 'requires host access or sudo'}")
    print(f"System Telegraf config: {'writable' if os.access('/etc/telegraf', os.W_OK) else 'requires sudo'}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="read-only host prerequisite check")
    parser.add_argument("--site", help="site label (default: membership site, or Local host)")
    parser.add_argument("--workspace", help="active workspace ID when the account has multiple workspaces")
    parser.add_argument("--image", default=os.environ.get("NOC_VICTORIAMETRICS_IMAGE", DEFAULT_IMAGE))
    args = parser.parse_args()
    if args.check:
        check()
        return
    for executable in ("telegraf", "docker", "sudo", "systemd-run", "systemctl"):
        if not shutil.which(executable):
            raise SetupError(f"Required host program is unavailable: {executable}.")
    LOCAL.mkdir(parents=True, exist_ok=True, mode=0o700)
    LOCAL.chmod(0o700)
    HOST.mkdir(parents=True, exist_ok=True, mode=0o700)
    HOST.chmod(0o700)
    with (HOST / "setup.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SetupError("Another local Telegraf setup is running.") from None
        api = API()
        api.available()  # Reject an unsupported profile; stale proxy health is not login readiness.
        sudo()
        print("Starting authenticated local VictoriaMetrics.", flush=True)
        setup_store(args.image)
        user = start_noc(api)
        state_file = HOST / "state.json"
        state = json.loads(state_file.read_text()) if state_file.exists() else {}
        path, connector = enroll(api, user, state, args.site, args.workspace)
        definition = wait_approval(api, path, connector)
        telemetry = api.request(path + "/telemetry")
        if not telemetry.get("store_configured"):
            raise SetupError("NOC telemetry store is not configured; collection was not started.")
        install_collector(api, path, definition, state)


if __name__ == "__main__":
    try:
        main()
    except (SetupError, OSError, ValueError, KeyError) as error:
        print(f"Setup stopped: {error}", file=sys.stderr)
        sys.exit(1)
    except KeyboardInterrupt:
        print("\nSetup interrupted. Existing enrollment and data were preserved.", file=sys.stderr)
        sys.exit(130)
