#!/usr/bin/env python3
"""Source-bound local file integrity qualification, never a deployment."""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["installed", "native", "platform", "recovery"], required=True)
    parser.add_argument("--name", required=True, help="Unique evidence name; existing evidence is preserved")
    parser.add_argument("--go", default="go", help="Supported Go executable")
    parser.add_argument("--admin-url", help="Passwordless explicit loopback noc_acceptance_lab administrator URL")
    parser.add_argument("--password-file", type=Path, help="Owned private regular file; credential is never recorded")
    parser.add_argument("--disposable-lab", action="store_true", help="Authorize creation/removal of test-owned databases/roles only")
    args = parser.parse_args()
    if not args.name or any(c not in "abcdefghijklmnopqrstuvwxyz0123456789-_" for c in args.name):
        parser.error("name must contain lowercase letters, digits, hyphen or underscore")
    if args.mode != "native":
        u = urlsplit(args.admin_url or "")
        if not args.disposable_lab or u.scheme != "postgres" or u.hostname != "127.0.0.1" or not u.port or u.path != "/noc_acceptance_lab" or not u.username or u.password is not None or u.fragment:
            parser.error("explicit disposable-lab authorization and passwordless literal-loopback noc_acceptance_lab URL required")
    snapshot = ROOT / ".local/atlas-build" / args.name
    artifact = ROOT / "artifacts/verification" / (args.name + ".json")
    event_log = artifact.with_suffix(".jsonl")
    manifest_path = artifact.with_name(args.name + "-source.json")
    if snapshot.exists() or any(p.exists() for p in [artifact, event_log, manifest_path]):
        parser.error("source snapshot or evidence already exists; select a new name")
    env = os.environ.copy()
    for key in list(env):
        if key.startswith("NOC_TEST_SENTINEL") or key in ["NOC_TEST_ADMIN_URL", "NOC_TEST_GPG", "PGPASSWORD"]:
            env.pop(key)
    if args.mode != "native":
        if args.password_file:
            fd = os.open(args.password_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
            with os.fdopen(fd, "rb") as stream:
                meta = os.fstat(stream.fileno())
                if not stat.S_ISREG(meta.st_mode) or meta.st_uid != os.geteuid() or meta.st_mode & 0o077 or meta.st_size > 4096:
                    parser.error("password file must be owned, private, regular and at most4096 bytes")
                env["PGPASSWORD"] = stream.read(4097).decode().strip()
        env["NOC_TEST_ADMIN_URL"] = args.admin_url
    shutil.copytree(ROOT / "backend", snapshot / "backend")
    for relative in ["docs/sentinel/example.yaml", "deployment/telemetry-workload.example.json"]:
        target = snapshot / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, target)
    paths = sorted(p for p in (snapshot / "backend").rglob("*") if p.is_file())
    paths += [snapshot / "docs/sentinel/example.yaml", snapshot / "deployment/telemetry-workload.example.json"]
    def manifest():
        return {str(p.relative_to(snapshot)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    before = manifest()
    artifact.parent.mkdir(parents=True, exist_ok=True)
    manifest_path.write_text(json.dumps(before, indent=2) + "\n")
    scratch = ROOT / ".local/atlas-build/tmp"
    scratch.mkdir(parents=True, exist_ok=True)
    env["TMPDIR"] = env["GOTMPDIR"] = str(scratch)
    env["GOCACHE"] = str(ROOT / ".local/atlas-build/go-cache")
    env["ATLAS_SOFTWARE_HOST_COMPARE"] = "1"
    clock = lambda: datetime.datetime.now(datetime.timezone.utc).isoformat()
    report = {"format": "aether/sentinel-fim-qualification/v1", "mode": args.mode,
              "started_at": clock(), "source_snapshot": str(snapshot.relative_to(ROOT)),
              "source_before": before, "source_manifest": str(manifest_path.relative_to(ROOT)),
              "scope": "Local source-bound qualification only; no production deployment or full-release acceptance"}
    if args.mode == "installed":
        binary = snapshot / "aether-sentinel"
        build_log = artifact.with_name(args.name + "-build.log")
        command = [args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"]
        with build_log.open("x") as stream:
            built = subprocess.run(command, cwd=snapshot / "backend", env=env, stdout=stream, stderr=subprocess.STDOUT)
        report["build"] = {"command": command, "exit_code": built.returncode, "log": str(build_log.relative_to(ROOT))}
        if built.returncode:
            report["exit_code"] = built.returncode
            artifact.write_text(json.dumps(report, indent=2) + "\n")
            return built.returncode
        report["build"]["binary_sha256"] = hashlib.sha256(binary.read_bytes()).hexdigest()
        env["NOC_TEST_SENTINEL_FIM"] = "disposable-lab"
        env["NOC_TEST_SENTINEL_LOG_BINARY"] = str(binary)
        packages, pattern = ["./internal/platform"], "^TestSentinelFIMInstalled"
    elif args.mode == "native":
        packages, pattern = ["./internal/sentinel", "./internal/sentinelrecords", "./internal/sentinelcontrol"], None
    elif args.mode == "platform":
        packages, pattern = ["./internal/platform"], "^TestSentinel|^TestFIM|^TestSoftwareDiff|^TestSoftwareSummaries|^TestRuntime|^TestCurrent"
    else:
        env["NOC_TEST_GPG"] = "1"
        packages, pattern = ["./internal/dbschema", "./internal/recovery"], "^TestBackupLive|^TestStorageLiveGnuPG|^TestCurrentMigration|^TestDeclaredCheckpoint|^TestCurrentSchema"
    command = [args.go, "test", "-race", *packages, "-count=1", "-timeout=5m", "-json"]
    if pattern:
        command += ["-run", pattern]
    report["command"] = command
    report["status"] = "running"
    artifact.write_text(json.dumps(report, indent=2) + "\n")
    with event_log.open("x") as stream:
        result = subprocess.run(command, cwd=snapshot / "backend", env=env, stdout=stream, stderr=subprocess.STDOUT)
    events = []
    for line in event_log.read_text().splitlines():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("Test") and event.get("Action") in ["pass", "fail", "skip"]:
            events.append({"test": event["Test"], "action": event["Action"]})
    after = manifest()
    report.update(status="finished", finished_at=clock(), exit_code=result.returncode,
                  source_after=after, source_unchanged=before == after, tests=events,
                  event_log=str(event_log.relative_to(ROOT)),
                  working_tree_changed_since_snapshot=[p for p, digest in before.items() if not (ROOT / p).is_file() or hashlib.sha256((ROOT / p).read_bytes()).hexdigest() != digest])
    artifact.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"exit_code": result.returncode, "passes": sum(e["action"] == "pass" for e in events),
                      "failures": sum(e["action"] == "fail" for e in events), "skips": sum(e["action"] == "skip" for e in events),
                      "source_unchanged": before == after, "artifact": str(artifact.relative_to(ROOT))}))
    return result.returncode


if __name__ == "__main__":
    sys.exit(main())
