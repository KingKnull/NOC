#!/usr/bin/env python3
"""Freeze and verify bounded typed snapshot capacity accounting; no deployment."""
import argparse
import collections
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
    parser.add_argument("--mode", choices=["platform", "installed"], required=True)
    parser.add_argument("--name", required=True)
    parser.add_argument("--go", default="go")
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--admin-url")
    parser.add_argument("--password-file", type=Path)
    args = parser.parse_args()
    if not args.name or len(args.name) > 64 or any(c not in "abcdefghijklmnopqrstuvwxyz0123456789-_" for c in args.name):
        parser.error("unique lowercase letters/digits/hyphen/underscore name required")
    env = os.environ.copy()
    for name in list(env):
        if name.startswith(("NOC_TEST_", "ATLAS_PRESSURE", "ATLAS_NATIVE_PRESSURE")) or name == "PGPASSWORD":
            env.pop(name)
    if args.mode == "installed":
        u = urlsplit(args.admin_url or "")
        if not args.disposable_lab or u.scheme != "postgres" or u.hostname != "127.0.0.1" or not u.port or not u.username or u.password is not None or u.path != "/noc_acceptance_lab" or u.fragment or not args.password_file:
            parser.error("explicit disposable loopback noc_acceptance_lab URL and private password file required")
        fd = os.open(args.password_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as stream:
            meta = os.fstat(stream.fileno())
            if not stat.S_ISREG(meta.st_mode) or meta.st_uid != os.geteuid() or meta.st_mode & 0o077 or not 0 < meta.st_size <= 4096:
                parser.error("password file must be owned, private, regular and at most4096 bytes")
            env["PGPASSWORD"] = stream.read(4097).decode().strip()
        env["NOC_TEST_ADMIN_URL"] = args.admin_url
    evidence = ROOT / "artifacts/verification"
    snapshot = ROOT / ".local/atlas-build" / args.name
    result_path = evidence / (args.name + ".json")
    manifest_path = evidence / (args.name + "-source.json")
    archive_path = evidence / (args.name + "-source.tar.gz")
    if snapshot.exists() or any(p.exists() for p in [result_path, manifest_path, archive_path]):
        parser.error("existing sources/evidence preserved; choose a new name")
    evidence.mkdir(parents=True, exist_ok=True)
    shutil.copytree(ROOT / "backend", snapshot / "backend")
    for name in ["scripts/run-sentinel-typed-capacity.py", "docs/sentinel/example.yaml", "deployment/telemetry-workload.example.json", "docs/plans/SENTINEL-TYPED-CAPACITY.md", "docs/decisions/SENTINEL_CAPACITY_ACCOUNTING.md"]:
        target = snapshot / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, target)
    paths = sorted(p for p in snapshot.rglob("*") if p.is_file())
    inputs = {str(p.relative_to(snapshot)): digest(p) for p in paths}
    manifest_path.write_text(json.dumps(inputs, indent=2) + "\n")
    with tarfile.open(archive_path, "w:gz") as archive:
        for p in paths:
            archive.add(p, arcname=str(p.relative_to(snapshot)))
    scratch = snapshot / "scratch"
    scratch.mkdir()
    env.update(TMPDIR=str(scratch), GOTMPDIR=str(scratch), GOCACHE=str(ROOT / ".local/atlas-build/go-cache"), GOTOOLCHAIN="local")
    clock = lambda: datetime.datetime.now(datetime.timezone.utc).isoformat()
    report = {"format": "aether/sentinel-typed-capacity/v1", "mode": args.mode, "status": "running", "started_at": clock(),
              "revision": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
              "source_manifest": str(manifest_path.relative_to(ROOT)), "source_manifest_sha256": digest(manifest_path),
              "source_archive": str(archive_path.relative_to(ROOT)), "source_archive_sha256": digest(archive_path),
              "commands": [], "scope": "Bounded typed snapshot refusals, shared accounting and receipts. Embedded API, fixture identity; no fleet/media/standalone proxy or production qualification."}

    def save():
        result_path.write_text(json.dumps(report, indent=2) + "\n")

    def run(command, label, timeout=210):
        log = evidence / (args.name + "-" + label + ".log")
        started, timed_out = clock(), False
        with log.open("x") as stream:
            child = subprocess.Popen(command, cwd=snapshot / "backend", env=env, stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out = True
                os.killpg(child.pid, signal.SIGKILL)
                code = child.wait()
        report["commands"].append({"command": command, "started_at": started, "finished_at": clock(), "exit_code": code, "timed_out": timed_out, "child_reaped": True, "log": str(log.relative_to(ROOT)), "log_sha256": digest(log)})
        save()
        return code, log

    save()
    code, _ = run([args.go, "version"], "toolchain")
    if code == 0 and args.mode == "installed":
        binary = snapshot / "aether-sentinel"
        code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "native-build")
        if code == 0:
            env.update(NOC_TEST_SENTINEL_TYPED_CAPACITY="disposable-lab", NOC_TEST_SENTINEL_LOG_BINARY=str(binary))
            report["binary_sha256"] = digest(binary)
    if code == 0:
        pattern = "^TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal$" if args.mode == "installed" else "^TestSentinel"
        code, log = run([args.go, "test", "-race", "./internal/platform", "-run", pattern, "-count=1", "-timeout=3m", "-json"], "tests")
        events = [json.loads(line) for line in log.read_text().splitlines()]
        report["tests"] = [{"test": e["Test"], "action": e["Action"]} for e in events if e.get("Test") and e["Action"] in ["pass", "fail", "skip"]]
        report["test_counts"] = dict(collections.Counter(e["action"] for e in report["tests"]))
        required = {"TestSentinelTypedCapacityInstalledDaemonPostgresRestartAndOriginal"} if args.mode == "installed" else {"TestSentinelTypedCapacityTLSContactPersistenceAndFences", "TestSentinelFIMHeartbeatRequiresApprovedExactPolicyAndCoverage", "TestSentinelCapacityAccountingAuthenticatedPersistenceAndRegressions"}
        passed = {e["test"] for e in report["tests"] if e["action"] == "pass"}
        report["required_passed"] = required <= passed and not any(e["action"] == "fail" for e in report["tests"])
        if args.mode == "installed":
            report["required_passed"] &= len(report["tests"]) == 1 and not report["test_counts"].get("skip", 0)
            output = "".join(e.get("Output", "") for e in events if e.get("Test") in required)
            observations = [json.loads(line.split("SENTINEL_TYPED_CAPACITY_EVIDENCE ", 1)[1]) for line in output.splitlines() if "SENTINEL_TYPED_CAPACITY_EVIDENCE " in line]
            report["observations"] = observations
            report["required_passed"] &= len(observations) == 1 and all(observations[0].get(k) is True for k in ["actual_native_process", "actual_mtls", "actual_nonowner_postgresql", "killed_and_reaped", "shared_accounting_preserved_when_disabled", "exact_original_and_sql_receipt"])
        if code == 0 and not report["required_passed"]:
            code = 1
    if code == 0:
        code, _ = run([args.go, "vet", "./internal/platform", "./internal/sentinel"], "vet")
    if code == 0:
        code, _ = run([args.go, "build", "./cmd/noc-api", "./cmd/aether-sentinel"], "build")
    report.update(status="finished", finished_at=clock(), exit_code=code,
                  source_unchanged=all(digest(snapshot / p) == h for p, h in inputs.items()),
                  working_tree_changed_since_snapshot=[p for p, h in inputs.items() if not (ROOT / p).is_file() or digest(ROOT / p) != h])
    if not report["source_unchanged"] and code == 0:
        code = report["exit_code"] = 1
    save()
    print(json.dumps({"exit_code": code, "counts": report.get("test_counts"), "required_passed": report.get("required_passed"), "artifact": str(result_path.relative_to(ROOT))}))
    return code


if __name__ == "__main__":
    raise SystemExit(main())
