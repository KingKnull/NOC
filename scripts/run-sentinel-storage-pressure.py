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


def parse_installed_events(text, marker="SENTINEL_PRESSURE_EVIDENCE "):
    """Go splits long Output lines and interleaves tests; qualify complete lines."""
    events, evidence, errors, buffers = [], [], [], {}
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


def replay_passed(code, events, evidence, errors):
    root = "TestSentinelExtendedReplayInstalled"
    expected = {root, root + "/recovered", root + "/blocked"}
    return (code == 0 and not errors and len(events) == 3
            and {e["test"] for e in events} == expected
            and all(e["action"] == "pass" for e in events)
            and len(evidence) == 2
            and {e.get("mode") for e in evidence} == {"recovered", "blocked"}
            and all(e.get("backlog_samples", 0) >= 32
                    and e.get("actual_native_process") is True
                    and e.get("actual_pg_receipts") is True
                    and e.get("actual_vm_query_visible") is True
                    and e.get("fresh_before_history_complete") is True
                    and e.get("exact_originals_preserved") is True
                    and e.get("writer_reaped") is True
                    and e.get("rss_peak_bytes", 0) > 0
                    and e.get("rss_peak_bytes", 0) <= 128 << 20
                    for e in evidence))


def families_passed(code, events, evidence, errors):
    root = "TestSentinelFamiliesKernelPressureInstalled"
    cases = {(family, mode) for family in ["logs", "software", "file_integrity"]
             for mode in ["bytes", "inodes"]}
    expected = {root} | {root + "/" + f + "_" + m for f, m in cases}
    if (code != 0 or errors or len(events) != 7
            or {e["test"] for e in events} != expected
            or any(e["action"] != "pass" for e in events)
            or len(evidence) != 6
            or {(e.get("family"), e.get("mode")) for e in evidence} != cases):
        return False
    for e in evidence:
        if not all(e.get(k) is True for k in ["actual_native_process", "actual_mtls",
                "actual_nonowner_postgresql", "actual_kernel_enospc",
                "original_checkpoint_preserved", "exact_central_originals_and_receipts",
                "fresh_collection_and_ack_progress", "writer_reaped", "container_cleanup_complete"]):
            return False
        if (e.get("restart_exit") != 0 or e.get("native_failure_exit") !=
                (137 if e["mode"] == "bytes" else 1)
                or not isinstance(e.get("admitted_originals"), int)
                or e["admitted_originals"] < (2 if e["family"] == "logs" else 3)
                or len(e.get("original_sha256", {})) != e["admitted_originals"]
                or not 1 <= e.get("outage_requests", 0) <= 8
                or e.get("lost_reply_attempts", 0) < 2
                or e.get("actual_victorialogs_visible") is not (e["family"] == "logs")):
            return False
        blocks, inodes = e.get("kernel_free_blocks"), e.get("kernel_free_inodes")
        if (e["mode"] == "bytes" and (blocks != 0 or not isinstance(inodes, int) or inodes <= 0)
                or e["mode"] == "inodes" and (inodes != 0 or not isinstance(blocks, int) or blocks <= 0)):
            return False
        a = e.get("log_accounting" if e["family"] == "logs" else "typed_accounting")
        if not isinstance(a, dict) or a.get("uncertain") is not True or a.get("unclean_restarts") != "1":
            return False
        field = {"logs": "admission_blocks_lower_bound", "software": "rejected_software_snapshots_lower_bound",
                 "file_integrity": "rejected_file_integrity_snapshots_lower_bound"}[e["family"]]
        value = a.get(field)
        if not isinstance(value, str) or not value.isascii() or not value.isdecimal():
            return False
        if (e["mode"] == "bytes" and int(value) < 1 or e["mode"] == "inodes" and int(value) != 0):
            return False
    return True


def cpu_passed(code, events, evidence, errors):
    root = "TestSentinelCPUUtilizationInstalledNativePostgresVMRestart"
    if (code != 0 or errors or events != [{"test": root, "action": "pass"}]
            or len(evidence) != 1):
        return False
    e = evidence[0]
    return (all(e.get(k) is True for k in ["actual_native_process", "actual_kernel_aggregate_and_cores",
                "actual_mtls", "actual_nonowner_postgresql", "cpu_basis_consistent",
                "exact_originals_and_receipts", "restart_baseline_omitted", "writer_reaped"])
            and e.get("actual_vm_cpu_visible", 0) >= 2 and e.get("admitted_originals", 0) >= 3
            and len(e.get("original_sha256", {})) == e.get("admitted_originals")
            and e.get("fresh_receipts", 0) >= 3 and e.get("lost_reply_attempts", 0) >= 2
            and e.get("outage_requests", 0) >= 1 and e.get("restart_exit") == 0
            and e.get("native_failure_signal") == "SIGKILL"
            and e.get("crash_boundary") == "settled_publication"
            and e.get("freeze_attempts", 0) >= 1
            and e.get("frozen_next_sequence") == e.get("admitted_originals") + 1)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--name", required=True, help="Unique retained evidence name")
    parser.add_argument("--go", default="go")
    parser.add_argument("--mode", choices=["kernel", "checkpoint-kernel", "log-checkpoint-kernel", "bootstrap-kernel", "ledger-bootstrap-kernel", "enrollment-kernel", "renewal-kernel", "configuration-kernel", "native", "installed", "platform", "replay", "replay-platform", "families", "cpu"], default="kernel")
    parser.add_argument("--disposable-tmpfs", action="store_true")
    parser.add_argument("--disposable-lab", action="store_true")
    parser.add_argument("--admin-url", help="Passwordless literal-loopback noc_acceptance_lab URL")
    parser.add_argument("--password-file", type=Path)
    parser.add_argument("--vl-binary", type=Path, help="Actual dedicated VictoriaLogs executable")
    parser.add_argument("--vm-binary", type=Path, help="Actual dedicated VictoriaMetrics executable")
    parser.add_argument("--baseline-writer-from-head", action="store_true",
                        help="Reproduce old writer failure in copied sources only; does not alter working tree")
    args = parser.parse_args()
    if not args.name or len(args.name) > 64 or any(c not in "abcdefghijklmnopqrstuvwxyz0123456789-_" for c in args.name):
        parser.error("name must contain only lowercase letters, numbers, hyphen and underscore")
    if args.mode in ["kernel", "checkpoint-kernel", "log-checkpoint-kernel", "bootstrap-kernel", "ledger-bootstrap-kernel", "enrollment-kernel", "renewal-kernel", "configuration-kernel", "installed", "families"] and not args.disposable_tmpfs:
        parser.error("--disposable-tmpfs is required for the isolated storage lab")
    if args.mode not in ["kernel", "checkpoint-kernel", "log-checkpoint-kernel", "bootstrap-kernel", "ledger-bootstrap-kernel", "enrollment-kernel", "renewal-kernel", "configuration-kernel"] and args.baseline_writer_from_head:
        parser.error("baseline reproduction applies only to the kernel lab")
    if args.mode in ["installed", "replay", "families", "cpu"]:
        u = urlsplit(args.admin_url or "")
        if not args.disposable_lab or u.scheme != "postgres" or u.hostname != "127.0.0.1" or not u.port or u.path != "/noc_acceptance_lab" or not u.username or u.password is not None or u.fragment:
            parser.error("installed mode requires an explicit passwordless literal-loopback noc_acceptance_lab URL and --disposable-lab")
        store_binary = args.vl_binary if args.mode == "families" else args.vm_binary
        if not args.password_file or not store_binary or not store_binary.is_absolute() or not store_binary.is_file():
            parser.error("installed mode requires a private password file and absolute actual store binary")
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
                     "scripts/run-sentinel-storage-pressure.py",
                     "docs/plans/SENTINEL-LOG-TYPED-KERNEL-PRESSURE.md",
                     "docs/plans/SENTINEL-CPU-UTILIZATION.md",
                     "tests/integration/test_sentinel_pressure_evidence.py"]:
        target = snapshot / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, target)
    if args.mode == "configuration-kernel":
        relative = "docs/plans/SENTINEL-APPROVED-CONFIGURATION.md"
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
    if args.mode in ["installed", "replay", "families", "cpu"]:
        fd = os.open(args.password_file, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as stream:
            meta = os.fstat(stream.fileno())
            if not stat.S_ISREG(meta.st_mode) or meta.st_uid != os.geteuid() or meta.st_mode & 0o077 or meta.st_size < 1 or meta.st_size > 4096:
                parser.error("password file must be owned, private, regular and at most4096 bytes")
            env["PGPASSWORD"] = stream.read(4097).decode().strip()
        env["NOC_TEST_ADMIN_URL"] = args.admin_url
        if args.mode == "families":
            env["NOC_TEST_VICTORIALOGS_BINARY"] = str(args.vl_binary)
        else:
            env["NOC_TEST_SENTINEL_VM_BINARY"] = str(args.vm_binary)
        env["ATLAS_PRESSURE_RUN"] = args.name
    scratch = snapshot / "scratch"
    scratch.mkdir(parents=True, exist_ok=True)
    env.update(TMPDIR=str(scratch), GOTMPDIR=str(scratch),
               GOCACHE=os.environ.get("GOCACHE", str(ROOT / ".local/atlas-build/go-cache")), GOTOOLCHAIN="local")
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
    if args.mode in ["installed", "replay", "families", "cpu"]:
        report["scope"] = "Two enrolled metrics/private tmpfs/native-process/mTLS/non-owner PostgreSQL/actual VM cases; embedded API and test-owned identity bind state. No fleet/long-outage/media/host-loss or production qualification."
        if args.mode == "families":
            report["scope"] = "Six enrolled log/software/FIM private-tmpfs native/mTLS/non-owner PostgreSQL receipt/original cases; actual VictoriaLogs for file logs. Embedded API/test-owned identity; no journald/fleet/whole-network/media/production qualification."
            report["victorialogs_binary_sha256"] = digest(args.vl_binary)
        else:
            report["vm_binary_sha256"] = digest(args.vm_binary)
        if args.mode == "replay":
            report["scope"] = "Two bounded32-sample actual host-native-process/restart/mTLS/non-owner PostgreSQL/VM replay cases, including rejected historical head and new admission opportunities. No fleet/media/production qualification."
    elif args.mode == "platform":
        report["scope"] = "Scoped actual TLS client/handler with in-memory domain fixtures: capacity heartbeat persistence/negatives, original lifecycle and enrollment retry. No installed PostgreSQL/store or production qualification."
    elif args.mode == "replay-platform":
        report["scope"] = "Native source freshness/replay, capacity, enrollment, renewal, logs and typed records through actual TLS and in-memory domain fixtures. External installed tests remain explicit exclusions. No installed PostgreSQL/store qualification."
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
    if code == 0 and args.mode == "replay":
        binary = snapshot / "aether-sentinel"
        env["CGO_ENABLED"] = "0"
        code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "build")
        if code == 0:
            env.pop("CGO_ENABLED", None)
            env["NOC_TEST_SENTINEL_LOG_BINARY"] = str(binary)
            env["NOC_TEST_SENTINEL_REPLAY"] = "disposable-lab"
            report["binary_sha256"] = digest(binary)
            command = [args.go, "test", "-race", "./internal/platform", "-run", "^TestSentinelExtendedReplayInstalled$", "-count=1", "-timeout=6m", "-json"]
            code, log = run(command, "replay", timeout=390)
            events, evidence_items, parse_errors = parse_installed_events(log.read_text(), "SENTINEL_REPLAY_EVIDENCE ")
            report["tests"], report["pilot_evidence"] = events, evidence_items
            report["evidence_errors"] = parse_errors
            report["installed_scope_passed"] = replay_passed(code, events, evidence_items, parse_errors)
            if code == 0 and not report["installed_scope_passed"]:
                code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./internal/platform"], "vet")
    elif code == 0 and args.mode == "cpu":
        report["scope"] = "Native actual-kernel aggregate/core percentages, mTLS/non-owner PostgreSQL30 exact original/receipt/crash replay and actual VM queries; embedded API/fixture identity, no full Linux/estate/production qualification."
        binary = snapshot / "aether-sentinel"
        env["CGO_ENABLED"] = "0"
        code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "native-build")
        env.pop("CGO_ENABLED", None)
        if code == 0:
            env.update(NOC_TEST_SENTINEL_LOG_BINARY=str(binary), NOC_TEST_SENTINEL_CPU="disposable-lab")
            report["binary_sha256"] = digest(binary)
            code, log = run([args.go, "test", "-race", "./internal/platform", "-run",
                            "^TestSentinelCPUUtilizationInstalledNativePostgresVMRestart$", "-count=1", "-timeout=3m", "-json"], "cpu", timeout=210)
            events, items, errors = parse_installed_events(log.read_text(), "SENTINEL_CPU_EVIDENCE ")
            report.update(tests=events, pilot_evidence=items, evidence_errors=errors,
                          installed_scope_passed=cpu_passed(code,events,items,errors))
            if code == 0 and not report["installed_scope_passed"]:
                code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./..."], "vet", timeout=300)
        if code == 0:
            code, _ = run([args.go, "build", "./cmd/noc-api", "./cmd/aether-sentinel"], "build")
    elif code == 0 and args.mode == "families":
        code, image_log = run(["docker", "image", "inspect", "python:3.11-slim", "--format", "{{.Id}}"], "image")
        if code == 0:
            image = image_log.read_text().strip()
            if len(image) != 71 or not image.startswith("sha256:") or any(c not in "0123456789abcdef" for c in image[7:]):
                code = 1
            else:
                report["image_id"] = image
                env["NOC_TEST_SENTINEL_PRESSURE_IMAGE"] = image
        if code == 0:
            binary = snapshot / "aether-sentinel"
            env["CGO_ENABLED"] = "0"
            code, _ = run([args.go, "build", "-o", str(binary), "./cmd/aether-sentinel"], "native-build")
        if code == 0:
            env.pop("CGO_ENABLED", None)
            env.update(NOC_TEST_SENTINEL_LOG_BINARY=str(binary), NOC_TEST_SENTINEL_FAMILIES_PRESSURE="disposable-lab")
            report["binary_sha256"] = digest(binary)
            try:
                code, log = run([args.go, "test", "-race", "./internal/platform", "-run",
                                "^TestSentinelFamiliesKernelPressureInstalled$", "-count=1", "-timeout=12m", "-json"],
                                "families", timeout=750)
                events, items, errors = parse_installed_events(log.read_text(), "SENTINEL_FAMILIES_PRESSURE_EVIDENCE ")
                report.update(tests=events, pilot_evidence=items, evidence_errors=errors,
                              installed_scope_passed=families_passed(code, events, items, errors))
                if code == 0 and not report["installed_scope_passed"]:
                    code = 1
            finally:
                cleanup = []
                for family in ["logs", "software", "file_integrity"]:
                    for mode in ["bytes", "inodes"]:
                        name = "atlas-family-pressure-" + args.name + "-" + family + "-" + mode
                        try:
                            subprocess.run(["docker", "rm", "-f", name], stdout=subprocess.DEVNULL,
                                           stderr=subprocess.DEVNULL, timeout=15)
                            remaining = subprocess.run(["docker", "ps", "-a", "--filter", "name=^/" + name + "$",
                                                        "--format", "{{.Names}}"], stdout=subprocess.PIPE,
                                                       stderr=subprocess.PIPE, text=True, timeout=15)
                            cleanup.append({"name": name, "absence_check_exit_code": remaining.returncode,
                                            "absent": remaining.returncode == 0 and not remaining.stdout.strip()})
                        except subprocess.TimeoutExpired:
                            cleanup.append({"name": name, "absent": False, "timed_out": True})
                report["installed_container_cleanup"] = cleanup
                if not all(c["absent"] for c in cleanup) and code == 0:
                    code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./..."], "vet", timeout=300)
        if code == 0:
            code, _ = run([args.go, "build", "./cmd/noc-api", "./cmd/aether-sentinel"], "build")
    elif code == 0 and args.mode == "installed":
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
    elif code == 0 and args.mode in ["kernel", "checkpoint-kernel", "log-checkpoint-kernel", "bootstrap-kernel", "ledger-bootstrap-kernel", "enrollment-kernel", "renewal-kernel", "configuration-kernel"]:
        test_root = "TestApprovedConfigurationKernelPressure" if args.mode == "configuration-kernel" else "TestRenewalPublicationKernelPressure" if args.mode == "renewal-kernel" else "TestInitialEnrollmentKernelPressure" if args.mode == "enrollment-kernel" else "TestLedgerBootstrapKernelRecovery" if args.mode == "ledger-bootstrap-kernel" else "TestBootstrapKernelRecovery" if args.mode == "bootstrap-kernel" else "TestLogCheckpointKernelRecovery" if args.mode == "log-checkpoint-kernel" else "TestCheckpointKernelRecovery" if args.mode == "checkpoint-kernel" else "TestNativeQueueStoragePressure"
        test_package = "./internal/logcollector" if args.mode == "log-checkpoint-kernel" else "./internal/sentinel"
        binary = snapshot / "sentinel-pressure.test"
        env["CGO_ENABLED"] = "0"
        code, image_log = run(["docker", "image", "inspect", "python:3.11-slim", "--format", "{{.Id}}"], "image")
        if code == 0:
            report["image_id"] = image_log.read_text().strip()
            code, _ = run([args.go, "test", "-c", "-o", str(binary), test_package], "build")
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
                       "-test.run=^" + test_root + "$", "-test.v", "-test.timeout=90s"]
            try:
                code, log = run(command, "kernel", timeout=120)
                text = log.read_text()
                report["passed_cases"] = [line.strip() for line in text.splitlines()
                                          if "--- PASS: " + test_root + "/" in line]
                report["failed_cases"] = [line.strip() for line in text.splitlines()
                                          if "--- FAIL: " + test_root + "/" in line]
                report["skipped_cases"] = [line.strip() for line in text.splitlines() if "--- SKIP:" in line]
                expected = {"metric_bytes", "metric_inodes", "log_bytes", "log_inodes", "software_bytes", "software_inodes"}
                if args.mode == "checkpoint-kernel":
                    expected = {f + "_" + op + "_" + m for f in ["metric", "software"] for op in (["repair", "candidate"] if f == "metric" else ["repair", "candidate", "ack"]) for m in ["bytes", "inodes"]}
                if args.mode == "configuration-kernel":
                    expected = {op + "_" + m for op in ["initial", "replace", "legacy", "recovery_replace", "recovery_legacy", "duplicate_replace", "duplicate_legacy"] for m in ["bytes", "inodes"]}
                if args.mode == "renewal-kernel":
                    expected = {op + "_" + m for op in ["initial", "issuance", "activation", "identity", "recovery_issuance", "recovery_activation", "recovery_identity"] for m in ["bytes", "inodes"]}
                if args.mode == "enrollment-kernel":
                    expected = {op + "_" + m for op in ["pending", "identity", "cleanup"] for m in ["bytes", "inodes"]}
                if args.mode == "ledger-bootstrap-kernel":
                    expected = {f + "_" + op + "_" + m for f in ["metric", "software", "log"] for op in ["start", "repair", "complete"] for m in ["bytes", "inodes"]}
                if args.mode == "bootstrap-kernel":
                    expected = {f + "_" + m for f in ["metric", "software", "log"] for m in ["bytes", "inodes"]}
                if args.mode == "log-checkpoint-kernel":
                    expected = {k + "_" + op + "_" + m for k in ["file", "journald"] for op in ["repair", "candidate"] for m in ["bytes", "inodes"]}
                actual = {line.split("/", 1)[1].split(" ", 1)[0] for line in report["passed_cases"]}
                report["kernel_scope_passed"] = code == 0 and actual == expected and len(report["passed_cases"]) == len(expected) and not report["skipped_cases"] and not report["failed_cases"]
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
    elif code == 0 and args.mode in ["platform", "replay-platform"]:
        pattern = "^TestSentinel" if args.mode == "replay-platform" else "^TestSentinel(CapacityAccounting|ActualClientTLSLifecycle|EnrollmentExactConcurrent)"
        command = [args.go, "test", "-race", "./internal/platform", "-run", pattern, "-count=1", "-timeout=3m", "-json"]
        code, log = run(command, "race", timeout=210)
        events = []
        for line in log.read_text().splitlines():
            event = json.loads(line)
            if event.get("Test") and event.get("Action") in ["pass", "fail", "skip"]:
                events.append({"package": event["Package"], "test": event["Test"], "action": event["Action"]})
        report["tests"] = events
        report["test_counts"] = dict(collections.Counter(e["action"] for e in events))
        expected = {"TestSentinelCapacityAccountingAuthenticatedPersistenceAndRegressions", "TestSentinelActualClientTLSLifecycleDurableExactSampleAndRevocation", "TestSentinelEnrollmentExactConcurrentCSRRetryAndTokenRedaction"}
        if args.mode == "replay-platform":
            expected.update({"TestSentinelReplayOutOfOrderTLSKeepsNewestSourceAndExactReceipts", "TestSentinelNewestSourceUsesNanosecondsAcrossSecondRollover", "TestSentinelRenewalLostRepliesRestartAndHistoricalReplay", "TestSentinelTypedSoftwareTLSOriginalReviewDeltaAndPartialNoRemoval", "TestSentinelFIMTLSOriginalBaselineComparisonAndOrdering", "TestSentinelCPUUtilizationTLSExactOriginalAndMalformedBasis"})
            passed = {e["test"] for e in events if e["action"] == "pass"}
            if code == 0 and (not expected <= passed or any(e["action"] == "fail" for e in events)):
                code = 1
        elif code == 0 and (len(events) != 3 or {e["test"] for e in events} != expected or any(e["action"] != "pass" for e in events)):
            code = 1
        if code == 0:
            code, _ = run([args.go, "vet", "./internal/platform"], "vet")
        if code == 0:
            code, _ = run([args.go, "build", "./cmd/noc-api", "./cmd/aether-sentinel"], "build")
    elif code == 0:
        # External live tests remain explicit skips, never qualification.
        command = [args.go, "test", "-race", "./internal/sentinel", "./internal/logcollector",
                   "./internal/sentinelrecords", "./internal/sentinelcontrol", "./internal/spoolpublish", "./internal/spoolslot", "-count=1", "-timeout=3m", "-json"]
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
                           "./internal/sentinelrecords", "./internal/sentinelcontrol", "./internal/spoolpublish", "./internal/spoolslot"], "vet")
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
