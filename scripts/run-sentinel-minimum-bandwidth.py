#!/usr/bin/env python3
"""Freeze and qualify the explicitly disposable full-profile minimum-rate lab."""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import stat
import subprocess
import tarfile
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", default="go")
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--admin-url", required=True)
    parser.add_argument("--password-file", type=Path, required=True)
    parser.add_argument("--vm-binary", type=Path, required=True)
    args = parser.parse_args()
    url = urlsplit(args.admin_url)
    if not args.disposable_lab or url.scheme != "postgres" or url.hostname != "127.0.0.1" or not url.port or not url.username or url.password is not None or url.path != "/noc_acceptance_lab" or url.fragment:
        parser.error("explicit passwordless literal-loopback noc_acceptance_lab URL and --disposable-lab required")
    if not args.name or len(args.name) > 64 or any(c not in "abcdefghijklmnopqrstuvwxyz0123456789-_" for c in args.name):
        parser.error("name must be unique lowercase letters, numbers, hyphen/underscore")
    if not args.vm_binary.is_absolute() or not args.vm_binary.is_file():
        parser.error("absolute actual dedicated VictoriaMetrics executable required")
    fd = os.open(args.password_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        metadata = os.fstat(stream.fileno())
        if not stat.S_ISREG(metadata.st_mode) or metadata.st_uid != os.geteuid() or metadata.st_mode & 0o077 or not 0 < metadata.st_size <= 4096:
            parser.error("password file must be private, owned, regular and at most4096 bytes")
        password = stream.read(4097).decode().strip()
    evidence = ROOT / "artifacts/verification"
    snapshot = ROOT / ".local/atlas-build" / args.name
    result_path = evidence / (args.name + ".json")
    manifest_path = evidence / (args.name + "-source.json")
    archive_path = evidence / (args.name + "-source.tar.gz")
    if snapshot.exists() or any(p.exists() for p in [result_path, manifest_path, archive_path]):
        parser.error("choose a new evidence name; existing captures are immutable")
    evidence.mkdir(parents=True, exist_ok=True)
    shutil.copytree(ROOT / "backend", snapshot / "backend")
    for name in ["scripts/run-sentinel-minimum-bandwidth.py", "scripts/run-sentinel-storage-pressure.py", "docs/sentinel/example.yaml", "deployment/telemetry-workload.example.json", "docs/plans/SENTINEL-MINIMUM-BANDWIDTH.md"]:
        destination = snapshot / name
        destination.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, destination)
    paths = sorted(p for p in snapshot.rglob("*") if p.is_file())
    inputs = {str(p.relative_to(snapshot)): digest(p) for p in paths}
    manifest_path.write_text(json.dumps(inputs, indent=2) + "\n")
    with tarfile.open(archive_path, "w:gz") as archive:
        for p in paths:
            archive.add(p, arcname=str(p.relative_to(snapshot)))
    scratch = snapshot / "scratch"
    scratch.mkdir()
    env = os.environ.copy()
    for name in list(env):
        if name.startswith(("NOC_TEST_", "ATLAS_PRESSURE", "ATLAS_NATIVE_PRESSURE")) or name == "PGPASSWORD":
            env.pop(name)
    env.update(NOC_TEST_ADMIN_URL=args.admin_url, PGPASSWORD=password,
               NOC_TEST_SENTINEL_VM_BINARY=str(args.vm_binary),
               NOC_TEST_SENTINEL_MINIMUM_BANDWIDTH="disposable-lab",
               TMPDIR=str(scratch), GOTMPDIR=str(scratch),
               GOCACHE=str(ROOT / ".local/atlas-build/go-cache"), GOTOOLCHAIN="local")
    clock = lambda: datetime.datetime.now(datetime.timezone.utc).isoformat()
    result = {"format": "aether/sentinel-minimum-bandwidth/v1", "status": "running", "started_at": clock(),
              "revision": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
              "source_manifest": str(manifest_path.relative_to(ROOT)), "source_manifest_sha256": digest(manifest_path),
              "source_archive": str(archive_path.relative_to(ROOT)), "source_archive_sha256": digest(archive_path),
              "runner_sha256": inputs["scripts/run-sentinel-minimum-bandwidth.py"],
              "vm_binary_sha256": digest(args.vm_binary), "commands": [],
              "scope": "Bounded full actual kernel profile; one seeded sample plus actual daemon offline/restart/minimum1024B/s mTLS/non-owner PostgreSQL30/VM. Embedded API, host process/soft memory target, no fleet/media/standalone proxy/production qualification."}

    def save():
        result_path.write_text(json.dumps(result, indent=2) + "\n")

    def run(command, label, timeout):
        log = evidence / (args.name + "-" + label + ".log")
        started, timed_out = clock(), False
        with log.open("x") as stream:
            child = subprocess.Popen(command, cwd=snapshot / "backend", env=env,
                                     stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out = True
                os.killpg(child.pid, signal.SIGKILL)
                code = child.wait()
        result["commands"].append({"command": command, "started_at": started, "finished_at": clock(),
                                    "exit_code": code, "timed_out": timed_out, "child_reaped": True,
                                    "log": str(log.relative_to(ROOT)), "log_sha256": digest(log)})
        save()
        return code, log

    save()
    code, _ = run([args.go, "version"], "toolchain", 30)
    binary = snapshot / "aether-sentinel"
    if code == 0:
        env["CGO_ENABLED"] = "0"
        code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "build-native", 180)
        env.pop("CGO_ENABLED", None)
        if code == 0:
            result["binary_sha256"] = digest(binary)
            env["NOC_TEST_SENTINEL_LOG_BINARY"] = str(binary)
    if code == 0:
        command = [args.go, "test", "-race", "./internal/platform", "-run", "^TestSentinelMinimumBandwidthInstalled$", "-count=1", "-timeout=24m", "-json"]
        code, log = run(command, "installed", 1500)
        # Reuse the established complete-line Go JSON evidence parser.
        import importlib.util
        spec = importlib.util.spec_from_file_location("pressure_evidence", snapshot / "scripts/run-sentinel-storage-pressure.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        events, items, errors = module.parse_installed_events(log.read_text(), "SENTINEL_MINIMUM_BANDWIDTH_EVIDENCE ")
        result["tests"], result["pilot_evidence"], result["evidence_errors"] = events, items, errors
        result["installed_scope_passed"] = (code == 0 and not errors and events == [{"test": "TestSentinelMinimumBandwidthInstalled", "action": "pass"}]
                                            and len(items) == 1 and items[0].get("maximum_bytes_per_second") == 1024
                                            and all(items[0].get(k) is True for k in ["actual_native_process", "actual_pg_receipts", "actual_vm_query_visible", "actual_full_kernel_profile", "approved_configuration_during_upload", "collection_during_upload", "exact_originals_preserved", "producer_key_preserved", "writer_reaped"]))
        if code == 0 and not result["installed_scope_passed"]:
            code = 1
    if code == 0:
        code, _ = run([args.go, "vet", "./internal/sentinel", "./internal/platform"], "vet", 180)
    if code == 0:
        code, _ = run([args.go, "build", "./cmd/noc-api"], "build-api", 180)
    result["source_unchanged"] = all((snapshot / p).is_file() and digest(snapshot / p) == h for p, h in inputs.items())
    result["current_source_drift"] = [p for p, h in inputs.items() if not (ROOT / p).is_file() or digest(ROOT / p) != h]
    result["status"], result["finished_at"] = "finished", clock()
    result["exit_code"] = code if result["source_unchanged"] else 1
    save()
    print(json.dumps({"exit_code": result["exit_code"], "installed_scope_passed": result.get("installed_scope_passed"), "source_unchanged": result["source_unchanged"], "artifact": str(result_path.relative_to(ROOT))}))
    raise SystemExit(result["exit_code"])


if __name__ == "__main__":
    main()
