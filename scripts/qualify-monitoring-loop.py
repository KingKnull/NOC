#!/usr/bin/env python3
"""Run the opt-in controlled-component lab; skipped Go tests never qualify it."""

import argparse
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import signal
import shutil
import socket
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
TEST = "TestMonitoringLoopLiveInstalledComponents"
PACKAGE = "noc.local/platform/internal/platform"
MARKER = "NOC_MONITORING_LOOP_EVIDENCE "
STAGES = (
    "prerequisites", "database", "enrollment", "fault_and_acceptance", "replay",
    "delivery_and_engagement", "recovery_and_closure", "store_query", "complete",
)
SCOPE = "Actual installed components with controlled probe, test gateway and SQL fixture identities; in-process API/workers"


def go_executable(environ):
    return environ.get("NOC_GO") or shutil.which("go") or "/usr/local/go/bin/go"


def interpret_go_events(output, returncode):
    """Require the exact uncached test and package to pass with all stage evidence."""
    stages, test_runs, test_passes, package_passes, failures = [], 0, 0, 0, []
    if len(output) > 16 << 20:
        return [], ["Go evidence exceeded runner budget"]
    for line in output.splitlines():
        try:
            event = json.loads(line)
            if not isinstance(event, dict):
                raise ValueError()
        except (ValueError, TypeError):
            failures.append("invalid Go JSON event stream")
            continue
        action = event.get("Action")
        if event.get("Package") != PACKAGE:
            failures.append("unexpected Go package in evidence stream")
        if action == "run" and event.get("Test") == TEST:
            test_runs += 1
        if action in ("fail", "skip"):
            failures.append("Go test failure or skip; no component qualification")
        if action == "pass":
            test_passes += event.get("Test") == TEST
            package_passes += "Test" not in event
        if action == "output" and MARKER in event.get("Output", ""):
            if event.get("Test") != TEST:
                failures.append("evidence came from a different test")
                continue
            try:
                record = json.loads(event["Output"].split(MARKER, 1)[1].strip())
                if (not isinstance(record, dict) or not isinstance(record.get("detail"), dict)
                        or not isinstance(record.get("recorded_at"), str)):
                    raise ValueError()
                stages.append(record)
            except (ValueError, TypeError):
                failures.append("invalid monitoring stage evidence")
    if returncode != 0:
        failures.append("Go command failed")
    if test_runs != 1 or test_passes != 1 or package_passes != 1:
        failures.append("exact live test execution and package passes required")
    if tuple(record.get("stage") for record in stages) != STAGES:
        failures.append("complete ordered monitoring stage evidence required")
    if stages and stages[-1].get("stage") == "complete":
        final = stages[-1]["detail"]
        if final.get("production_ready") is not False or final.get("full_g1_accepted") is not False:
            failures.append("component evidence must retain open production/G1 gates")
    return stages, sorted(set(failures))


def prerequisites(environ):
    problems = []
    for key in ("NOC_TEST_ADMIN_URL", "NOC_TEST_MONITORING_TELEMETRY_URL",
                "NOC_TEST_MONITORING_TELEMETRY_PASSWORD"):
        if not environ.get(key):
            problems.append(key + " absent")
    if environ.get("NOC_TEST_MONITORING_LOOP") != "disposable-lab":
        problems.append("NOC_TEST_MONITORING_LOOP=disposable-lab required")
    go = go_executable(environ)
    if not shutil.which(go):
        problems.append("Go executable unavailable")
    telegraf = environ.get("NOC_TEST_TELEGRAF", "/usr/bin/telegraf")
    if not shutil.which(telegraf):
        problems.append("Telegraf executable unavailable")
    # Bind only a local ephemeral socket; never contact a database or gateway
    # during this preflight. Full endpoint/binding checks belong to the Go test.
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
            listener.bind(("127.0.0.1", 0))
            listener.listen(1)
    except OSError as error:
        problems.append("loopback TCP unavailable (errno " + str(error.errno) + ")")
    return problems


def lab_environment(environ):
    """Optional secret files avoid putting passwords in shell history/DSNs."""
    result, errors = dict(environ), []
    for path_key, value_key in (("NOC_LAB_POSTGRES_PASSWORD_FILE", "PGPASSWORD"),
                                ("NOC_LAB_TELEMETRY_PASSWORD_FILE", "NOC_TEST_MONITORING_TELEMETRY_PASSWORD")):
        if not environ.get(path_key):
            continue
        try:
            path = Path(environ[path_key])
            if not path.is_file() or path.stat().st_mode & 0o077:
                raise ValueError()
            with path.open("rb") as stream:
                raw = stream.read(4097)
            secret = raw.decode("utf-8").removesuffix("\n")
            if len(raw) > 4096 or len(secret) < 24 or any(c in secret for c in "\r\n\x00"):
                raise ValueError()
            result[value_key] = secret
        except (OSError, ValueError, UnicodeError):
            errors.append(path_key + " must name a readable private file containing one 24+ character secret")
    return result, errors


def source_hashes():
    paths = (
        "scripts/qualify-monitoring-loop.py",
        "backend/internal/platform/monitoring_loop_live_test.go",
        "backend/internal/platform/collectors.go",
        "backend/internal/platform/metric_conditions.go",
        "backend/internal/platform/telemetry_store.go",
        "backend/internal/platform/paging.go",
        "backend/internal/platform/callbacks.go",
        "backend/internal/platform/actions.go",
        "backend/internal/platform/database.go",
        "backend/db/runtime_grants.sql",
        "deployment/monitoring-loop.lab.yaml",
    )
    paths += tuple(str(p.relative_to(ROOT)) for p in sorted((ROOT / "backend/db/migrations").glob("*.sql")))
    return {path: hashlib.sha256((ROOT / path).read_bytes()).hexdigest() for path in paths}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true", help="execute against explicitly opted-in disposable services")
    parser.add_argument("--evidence", type=Path, required=True, help="new JSON evidence path; existing records are preserved")
    args = parser.parse_args(argv)
    if args.evidence.exists():
        parser.error("evidence path already exists; choose a new record")
    environment, secret_errors = lab_environment(os.environ)
    record = {
        "recorded_at": dt.datetime.now(dt.timezone.utc).isoformat(),
        "scope": SCOPE,
        "status": "not_executed",
        "live_test_executed": False,
        "command_attempted": False,
        "component_path_passed": False,
        "full_g1_accepted": False,
        "production_ready": False,
        "limitations": [
            "Controlled HTTP target, test-only gateway and SQL fixture identities",
            "No independently confirmed human delivery or real service/device recovery",
            "Ephemeral TLS certificate, accelerated collector cadence and sampled windows",
            "API and worker code run in-process; deployment, IdP, HA, load and outage/drain acceptance remain open",
            "VictoriaMetrics data volume must be disposable; uniquely scoped samples are retained there",
        ],
        "source_sha256": source_hashes(),
        "stages": [],
        "blocking_conditions": secret_errors + prerequisites(environment),
    }
    code = 2
    if args.run and not record["blocking_conditions"]:
        command = [go_executable(environment), "test", "./internal/platform",
                   "-run", "^" + TEST + "$", "-count=1", "-timeout=5m", "-json"]
        record["command_attempted"] = True
        process = None
        try:
            process = subprocess.Popen(command, cwd=ROOT / "backend", env=environment,
                                       stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                       text=True, start_new_session=True)
            output, _ = process.communicate(timeout=360)
            for line in output.splitlines():
                try:
                    event = json.loads(line)
                    if isinstance(event, dict) and event.get("Action") == "run" and event.get("Test") == TEST:
                        record["live_test_executed"] = True
                except (ValueError, TypeError):
                    pass
            record["stages"], errors = interpret_go_events(output, process.returncode)
            record["command_exit_code"] = process.returncode
            record["blocking_conditions"] = errors
            record["status"] = "failed" if errors else "controlled_component_path_passed"
            record["component_path_passed"] = not errors
            code = 1 if errors else 0
        except (OSError, subprocess.TimeoutExpired, KeyboardInterrupt):
            if process is not None:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.communicate()
            record["status"] = "failed"
            record["blocking_conditions"] = ["live Go command could not complete"]
            code = 1
    elif not args.run:
        record["blocking_conditions"].append("--run absent; preflight only")
    record["finished_at"] = dt.datetime.now(dt.timezone.utc).isoformat()
    args.evidence.parent.mkdir(parents=True, exist_ok=True)
    # Exclusive creation keeps an older accepted record intact even on a race.
    with args.evidence.open("x") as stream:
        json.dump(record, stream, indent=2)
        stream.write("\n")
    print(record["status"] + ": " + str(args.evidence))
    for problem in record["blocking_conditions"]:
        print("  " + problem)
    return code


if __name__ == "__main__":
    sys.exit(main())
