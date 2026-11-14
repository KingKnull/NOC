#!/usr/bin/env python3
"""Freeze native queue sources and run a bounded non-root Docker tmpfs lab."""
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
import sys
import tarfile
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def parse_installed_events(text):
    """Go splits long Output lines and interleaves tests; qualify complete lines."""
    events, evidence, errors, buffers = [], [], [], {}
    marker = "SENTINEL_PRESSURE_EVIDENCE "
    for line in text.splitlines():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            errors.append("non-JSON runner output")
            continue
        if event.get("Test") and event.get("Action") in ["pass", "fail", "skip"]:
            events.append({"test": event["Test"], "action": event["Action"]})
        if "Output" not in event:
            continue
        key = (event.get("Package", ""), event.get("Test", ""))
        pending = buffers.get(key, "") + event["Output"]
        if len(pending) > 65536:
            errors.append("over-budget evidence output line")
            buffers[key] = ""
            continue
        while "\n" in pending:
            complete, pending = pending.split("\n", 1)
            if marker in complete:
                try:
                    item = json.loads(complete.split(marker, 1)[1])
                    if not isinstance(item, dict):
                        raise ValueError("evidence must be an object")
                    evidence.append(item)
                except (json.JSONDecodeError, ValueError):
                    errors.append("malformed complete pressure evidence")
        buffers[key] = pending
    if any(marker in pending for pending in buffers.values()):
        errors.append("truncated pressure evidence")
    return events, evidence, errors


def installed_passed(code, events, evidence, errors):
    expected = {"TestSentinelStoragePressureInstalled", "TestSentinelStoragePressureInstalled/bytes", "TestSentinelStoragePressureInstalled/inodes"}
    return (code == 0 and not errors and len(events) == 3
            and {e["test"] for e in events} == expected
            and all(e["action"] == "pass" for e in events)
            and len(evidence) == 2 and {e.get("mode") for e in evidence} == {"bytes", "inodes"})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True, help="Unique retained evidence name")
    parser.add_argument("--go", default="go")
    parser.add_argument("--mode", choices=["kernel", "native", "installed", "platform"], default="kernel")
    parser.add_argument("--disposable-tmpfs", action="store_true")
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--admin-url", help="Passwordless literal-loopback noc_acceptance_lab URL")
    parser.add_argument("--password-file", type=Path)
    parser.add_argument("--vm-binary", type=Path, help="Actual dedicated VictoriaMetrics executable")
    parser.add_argument("--baseline-writer-from-head", action="store_true",
                        help="Reproduce old writer failure in copied sources only; does not alter working tree")
    args = parser.parse_args()
    if not args.name or len(args.name) > 64 or any(c not in "abcdefghijklmnopqrstuvwxyz0123456789-_" for c in args.name):
        parser.error("name must contain only lowercase letters, numbers, hyphen and underscore")
    if args.mode in ["kernel", "installed"] and not args.disposable_tmpfs:
        parser.error("--disposable-tmpfs is required for the isolated storage lab")
    if args.mode != "kernel" and args.baseline_writer_from_head:
        parser.error("baseline reproduction applies only to the kernel lab")
    if args.mode == "installed":
        u = urlsplit(args.admin_url or "")
        if not args.disposable_lab or u.scheme != "postgres" or u.hostname != "127.0.0.1" or not u.port or u.path != "/noc_acceptance_lab" or not u.username or u.password is not None or u.fragment:
            parser.error("installed mode requires an explicit passwordless literal-loopback noc_acceptance_lab URL and --disposable-lab")
        if not args.password_file or not args.vm_binary or not args.vm_binary.is_absolute() or not args.vm_binary.is_file():
            parser.error("installed mode requires a private password file and absolute actual VM binary")
    evidence = ROOT / "artifacts/verification"
    snapshot = ROOT / ".local/atlas-build" / args.name
    report_path = evidence / (args.name + ".json")
    manifest_path = evidence / (args.name + "-source.json")
    archive_path = evidence / (args.name + "-source.tar.gz")
    if snapshot.exists() or any(p.exists() for p in [report_path, manifest_path, archive_path]):
        parser.error("sources/evidence already exist; choose another name")
    evidence.mkdir(parents=True, exist_ok=True)
    shutil.copytree(ROOT / "backend", snapshot / "backend")
    for relative in ["docs/sentinel/example.yaml", "deployment/telemetry-workload.example.json",
                     "scripts/run-sentinel-storage-pressure.py"]:
        target = snapshot / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, target)
    writer = "backend/internal/sentinel/private_io.go"
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    if args.baseline_writer_from_head:
        old = subprocess.check_output(["git", "show", "HEAD:" + writer], cwd=ROOT)
        (snapshot / writer).write_bytes(old)
    paths = sorted(p for p in snapshot.rglob("*") if p.is_file())
    manifest = lambda: {str(p.relative_to(snapshot)): digest(p) for p in paths}
    before = manifest()
    manifest_path.write_text(json.dumps(before, indent=2) + "\n")
    with tarfile.open(archive_path, "w:gz") as archive:
        for path in paths:
            archive.add(path, arcname=str(path.relative_to(snapshot)))
    env = os.environ.copy()
    for key in list(env):
        if key.startswith(("NOC_TEST_", "ATLAS_PRESSURE", "ATLAS_NATIVE_PRESSURE")) or key == "PGPASSWORD":
            env.pop(key)
    if args.mode == "installed":
        fd = os.open(args.password_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as stream:
            meta = os.fstat(stream.fileno())
            if not stat.S_ISREG(meta.st_mode) or meta.st_uid != os.geteuid() or meta.st_mode & 0o077 or meta.st_size < 1 or meta.st_size > 4096:
                parser.error("password file must be owned, private, regular and at most4096 bytes")
            env["PGPASSWORD"] = stream.read(4097).decode().strip()
        env["NOC_TEST_ADMIN_URL"] = args.admin_url
        env["NOC_TEST_SENTINEL_VM_BINARY"] = str(args.vm_binary)
        env["ATLAS_PRESSURE_RUN"] = args.name
    scratch = snapshot / "scratch"
    scratch.mkdir(parents=True, exist_ok=True)
    env.update(TMPDIR=str(scratch), GOTMPDIR=str(scratch),
               GOCACHE=str(ROOT / ".local/atlas-build/go-cache"), GOTOOLCHAIN="local")
    clock = lambda: datetime.datetime.now(datetime.timezone.utc).isoformat()
    report = {"format": "aether/native-storage-pressure/v1", "mode": args.mode,
              "started_at": clock(), "revision": revision, "status": "running",
              "baseline_writer_from_head": args.baseline_writer_from_head,
              "source_manifest": str(manifest_path.relative_to(ROOT)),
              "source_manifest_sha256": digest(manifest_path),
              "source_archive": str(archive_path.relative_to(ROOT)),
              "source_archive_sha256": digest(archive_path), "commands": [],
              "runner_sha256": before["scripts/run-sentinel-storage-pressure.py"],
              "scope": "Native component/kernel/process lab with local synthetic receipts; no enrolled daemon, server, media/power-loss, host loss or production qualification"}
    if args.mode == "installed":
        report["scope"] = "Two enrolled metrics/private tmpfs/native-process/mTLS/non-owner PostgreSQL/actual VM cases; embedded API and test-owned identity bind state. No fleet/long-outage/media/host-loss or production qualification."
        report["vm_binary_sha256"] = digest(args.vm_binary)
    elif args.mode == "platform":
        report["scope"] = "Scoped actual TLS client/handler with in-memory domain fixtures: capacity heartbeat persistence/negatives, original lifecycle and enrollment retry. No installed PostgreSQL/store or production qualification."
    report_path.write_text(json.dumps(report, indent=2) + "\n")

    def run(command, label, timeout=180):
        log = evidence / (args.name + "-" + label + ".log")
        started = clock()
        timed_out = False
        with log.open("x") as stream:
            child = subprocess.Popen(command, cwd=snapshot / "backend", env=env,
                                     stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out = True
                os.killpg(child.pid, signal.SIGKILL)
                code = child.wait()
        item = {"command": command, "started_at": started, "finished_at": clock(),
                "exit_code": code, "timed_out": timed_out, "runner_child_reaped": True,
                "log": str(log.relative_to(ROOT)), "log_sha256": digest(log)}
        report["commands"].append(item)
        report_path.write_text(json.dumps(report, indent=2) + "\n")
        return code, log

    code, _ = run([args.go, "version"], "toolchain")
    container_name = "atlas-pressure-" + args.name
    if code == 0 and args.mode == "installed":
        code, image_log = run(["docker", "image", "inspect", "python:3.11-slim", "--format", "{{.Id}}"], "image")
        if code == 0:
            report["image_id"] = image_log.read_text().strip()
            binary = snapshot / "aether-sentinel"
            env["CGO_ENABLED"] = "0"
            code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "build")
        if code == 0:
            env.pop("CGO_ENABLED", None)
            env["NOC_TEST_SENTINEL_LOG_BINARY"] = str(binary)
            env["NOC_TEST_SENTINEL_PRESSURE"] = "disposable-lab"
            report["binary_sha256"] = digest(binary)
            command = [args.go, "test", "-race", "./internal/platform", "-run", "^TestSentinelStoragePressureInstalled$", "-count=1", "-timeout=6m", "-json"]
            try:
                code, log = run(command, "installed", timeout=390)
                events, evidence_items, parse_errors = parse_installed_events(log.read_text())
                report["tests"], report["pilot_evidence"] = events, evidence_items
                report["evidence_errors"] = parse_errors
                report["installed_scope_passed"] = installed_passed(code, events, evidence_items, parse_errors)
                if code == 0 and not report["installed_scope_passed"]:
                    code = 1
            finally:
                cleanup = []
                for mode in ["bytes", "inodes"]:
                    name = "atlas-enrolled-pressure-" + args.name + "-" + mode
                    subprocess.run(["docker", "rm", "-f", name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                    remaining = subprocess.run(["docker", "ps", "-a", "--filter", "name=^/" + name + "$", "--format", "{{.Names}}"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                    cleanup.append({"name": name, "absence_check_exit_code": remaining.returncode, "absent": remaining.returncode == 0 and not remaining.stdout.strip()})
                report["installed_container_cleanup"] = cleanup
                if not all(c["absent"] for c in cleanup) and code == 0:
                    code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./internal/platform"], "vet")
    elif code == 0 and args.mode == "kernel":
        binary = snapshot / "sentinel-pressure.test"
        env["CGO_ENABLED"] = "0"
        code, image_log = run(["docker", "image", "inspect", "python:3.11-slim", "--format", "{{.Id}}"], "image")
        if code == 0:
            report["image_id"] = image_log.read_text().strip()
            code, _ = run([args.go, "test", "-c", "-o", str(binary), "./internal/sentinel"], "build")
        if code == 0:
            report["binary_sha256"] = digest(binary)
            command = ["docker", "run", "--rm", "--name", container_name,
                       "--network=none", "--read-only", "--cap-drop=ALL",
                       "--security-opt=no-new-privileges", "--user=65534:65534",
                       "--pids-limit=64", "--memory=256m", "--memory-swap=256m",
                       "--tmpfs", "/pressure:rw,noexec,nosuid,nodev,size=32m,nr_inodes=512,mode=0700,uid=65534,gid=65534",
                       "--mount", "type=bind,src=" + str(binary) + ",dst=/pressure.test,readonly",
                       "--env", "ATLAS_NATIVE_PRESSURE=isolated-tmpfs-v1",
                       "--entrypoint=/pressure.test", "python:3.11-slim",
                       "-test.run=^TestNativeQueueStoragePressure$", "-test.v", "-test.timeout=90s"]
            try:
                code, log = run(command, "kernel", timeout=120)
                text = log.read_text()
                report["passed_cases"] = [line.strip() for line in text.splitlines()
                                          if "--- PASS: TestNativeQueueStoragePressure/" in line]
                report["failed_cases"] = [line.strip() for line in text.splitlines()
                                          if "--- FAIL: TestNativeQueueStoragePressure/" in line]
                report["skipped_cases"] = [line.strip() for line in text.splitlines() if "--- SKIP:" in line]
                expected = {"metric_bytes", "metric_inodes", "log_bytes", "log_inodes", "software_bytes", "software_inodes"}
                actual = {line.split("/", 1)[1].split(" ", 1)[0] for line in report["passed_cases"]}
                report["kernel_scope_passed"] = code == 0 and actual == expected and len(report["passed_cases"]) == 6 and not report["skipped_cases"] and not report["failed_cases"]
                if code == 0 and not report["kernel_scope_passed"]:
                    code = 1
            finally:
                cleanup = subprocess.run(["docker", "rm", "-f", container_name],
                                         stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
                remaining = subprocess.run(["docker", "ps", "-a", "--filter", "name=^/" + container_name + "$", "--format", "{{.Names}}"],
                                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                report["container_cleanup"] = {"exit_code": cleanup.returncode,
                                                "absence_check_exit_code": remaining.returncode,
                                                "absent_after_cleanup": remaining.returncode == 0 and not remaining.stdout.strip()}
                if not report["container_cleanup"]["absent_after_cleanup"] and code == 0:
                    code = 1
    elif code == 0 and args.mode == "platform":
        command = [args.go, "test", "-race", "./internal/platform", "-run", "^TestSentinel(CapacityAccounting|ActualClientTLSLifecycle|EnrollmentExactConcurrent)", "-count=1", "-timeout=90s", "-json"]
        code, log = run(command, "race", timeout=110)
        events = []
        for line in log.read_text().splitlines():
            event = json.loads(line)
            if event.get("Test") and event.get("Action") in ["pass", "fail", "skip"]:
                events.append({"package": event["Package"], "test": event["Test"], "action": event["Action"]})
        report["tests"] = events
        report["test_counts"] = dict(collections.Counter(e["action"] for e in events))
        expected = {"TestSentinelCapacityAccountingAuthenticatedPersistenceAndRegressions", "TestSentinelActualClientTLSLifecycleDurableExactSampleAndRevocation", "TestSentinelEnrollmentExactConcurrentCSRRetryAndTokenRedaction"}
        if code == 0 and (len(events) != 3 or {e["test"] for e in events} != expected or any(e["action"] != "pass" for e in events)):
            code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./internal/platform"], "vet")
        if code == 0:
            code, _ = run([args.go, "build", "./cmd/noc-api", "./cmd/aether-sentinel"], "build")
    elif code == 0:
        # External live tests remain explicit skips, never qualification.
        command = [args.go, "test", "-race", "./internal/sentinel", "./internal/logcollector",
                   "./internal/sentinelrecords", "./internal/sentinelcontrol", "-count=1", "-timeout=3m", "-json"]
        code, log = run(command, "race", timeout=210)
        events = []
        for line in log.read_text().splitlines():
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            if event.get("Test") and event.get("Action") in ["pass", "fail", "skip"]:
                events.append({"package": event["Package"], "test": event["Test"], "action": event["Action"]})
        report["tests"] = events
        report["test_counts"] = dict(collections.Counter(e["action"] for e in events))
        if code == 0:
            code, _ = run([args.go, "vet", "./internal/sentinel", "./internal/logcollector",
                           "./internal/sentinelrecords", "./internal/sentinelcontrol"], "vet")
        if code == 0:
            code, _ = run([args.go, "build", "./cmd/aether-sentinel"], "native-build")
    after = manifest()
    report.update(status="finished", finished_at=clock(), exit_code=code,
                  source_unchanged=before == after,
                  working_tree_changed_since_snapshot=[p for p, h in before.items()
                                                       if not (ROOT / p).is_file() or digest(ROOT / p) != h])
    if before != after and code == 0:
        code = report["exit_code"] = 1
    report_path.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"exit_code": code, "source_unchanged": before == after,
                      "counts": report.get("test_counts"), "kernel_scope_passed": report.get("kernel_scope_passed"),
                      "installed_scope_passed": report.get("installed_scope_passed"),
                      "artifact": str(report_path.relative_to(ROOT))}))
    return code


if __name__ == "__main__":
    sys.exit(main())
