#!/usr/bin/env python3
"""Record real log component results without certifying installed release gates."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys


ROOT = Path(__file__).resolve().parent.parent
PACKAGE = "./internal/logintel"
LIVE_TEST = "TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics"
REQUIRED_TESTS = {
    "TestJournalSurvivesWriterProcessExit",
    "TestJournalRetryAndSeparateIdenticalOccurrences",
    "TestJournalScopeAndCiphertextBinding",
    "TestJournalRejectsTamperingAndTruncation",
    "TestJournalCapacityAndDiskReserveRejectBeforePublication",
    "TestJournalConcurrentHandlesPublishOneIdentity",
    "TestJournalLockContentionHonorsCancellation",
    "TestRFC6587FramingBoundaries",
    "TestSyslogUDPRejectsTruncatedPrefix",
    "TestSyslogTLSClientIdentityAndOctetFraming",
    LIVE_TEST,
}


def utc_now():
    return datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")


def source_manifest():
    paths = list((ROOT / "backend/internal/logintel").glob("*.go"))
    paths += list((ROOT / "docs").glob("LOG_*.md"))
    paths += [ROOT / "backend/go.mod", ROOT / "backend/go.sum", Path(__file__).resolve()]
    return {
        str(path.relative_to(ROOT)): hashlib.sha256(path.read_bytes()).hexdigest()
        for path in sorted(paths)
    }


def command(args, timeout=180):
    try:
        result = subprocess.run(
            args, cwd=ROOT / "backend", capture_output=True, text=True,
            timeout=timeout, check=False,
        )
        return result.returncode, result.stdout, result.stderr
    except subprocess.TimeoutExpired:
        return 124, "", "command_timeout"
    except OSError:
        return 127, "", "command_unavailable"


def publish(path, artifact):
    # Exclusive creation protects prior evidence and existing user files.
    raw = (json.dumps(artifact, indent=2, sort_keys=True) + "\n").encode()
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as target:
        target.write(raw)
        target.flush()
        os.fsync(target.fileno())
    parent = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(parent)
    finally:
        os.close(parent)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go", default=os.environ.get("NOC_GO", "go"), help="Go executable")
    parser.add_argument("--output", type=Path, required=True, help="New artifact path; parent must exist")
    parser.add_argument("--require-live", action="store_true", help="Fail if the real backend test skips")
    options = parser.parse_args()
    executable = shutil.which(options.go)
    if executable is None:
        parser.error("Go executable is unavailable; supply --go or NOC_GO")
    output = options.output.absolute()
    if output.exists() or output.is_symlink() or not output.parent.is_dir():
        parser.error("output must be a new file in an existing directory")

    before = source_manifest()
    started = utc_now()
    revision = subprocess.run(
        ["git", "rev-parse", "HEAD"], cwd=ROOT, capture_output=True, text=True, check=False,
    )
    version_status, version, _ = command([executable, "version"])
    test_args = [executable, "test", "-race", "-json", PACKAGE, "-count=1", "-timeout=2m"]
    test_status, test_output, _ = command(test_args)
    outcomes = {}
    malformed = False
    package_passed = False
    for line in test_output.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            malformed = True
            continue
        action = event.get("Action")
        if action in {"pass", "fail", "skip"}:
            if event.get("Test"):
                outcomes[event["Test"]] = action
            elif event.get("Package") == "noc.local/platform/internal/logintel":
                package_passed = action == "pass"
    missing = sorted(REQUIRED_TESTS - outcomes.keys())
    required_failed = sorted(
        name for name in REQUIRED_TESTS - {LIVE_TEST}
        if outcomes.get(name) != "pass"
    )
    vet_args = [executable, "vet", PACKAGE]
    vet_status, _, _ = command(vet_args)
    after = source_manifest()
    changed = sorted(name for name in before.keys() | after.keys() if before.get(name) != after.get(name))
    live_status = outcomes.get(LIVE_TEST, "not_run")
    component_passed = (
        version_status == 0 and test_status == 0 and package_passed and vet_status == 0
        and not missing and not required_failed and not malformed and not changed
    )
    exit_code = 0 if component_passed else 1
    if component_passed and options.require_live and live_status != "pass":
        exit_code = 2
    artifact = {
        "format": "noc/log-contract-component-qualification/v1",
        "started_at": started,
        "finished_at": utc_now(),
        "commit": revision.stdout.strip() if revision.returncode == 0 else None,
        "go_version": version.strip() if version_status == 0 else "unavailable",
        "scope": "logintel_component_tests",
        "source_before": before,
        "source_after": after,
        "source_stable": not changed,
        "source_changed_files": changed,
        "commands": [
            {"argv": test_args, "exit_code": test_status},
            {"argv": vet_args, "exit_code": vet_status},
        ],
        "test_outcomes": outcomes,
        "missing_required_tests": missing,
        "required_nonpassing_tests": required_failed,
        "test_stream_valid": not malformed,
        "component_status": "passed" if component_passed else "failed",
        "live_backend_subset_status": live_status,
        "live_backend_subset_scope": "ingestion, query, identity counts, site/workspace filters, pagination, analytics",
        "live_backend_version_verified": False,
        "require_live": options.require_live,
        "installed_phase_status": {str(i): "unqualified" for i in range(1, 8)},
        "backend_lifecycle_qualified": False,
        "capacity_qualified": False,
        "production_ready": False,
        "release_qualified": False,
        "exit_code": exit_code,
        "limits": [
            "Source stability covers the listed log package, contracts and runner only; artifacts are unsigned.",
            "A passed live test is a limited actual-service subset; version/digest/topology require independent evidence.",
            "No power-loss, coordinated restore, authority propagation, hold/delete or capacity phase is certified.",
            "Detailed test output is deliberately omitted; credentials and raw backend error bodies are never included.",
        ],
    }
    publish(output, artifact)
    print(json.dumps({
        "artifact": str(output), "component_status": artifact["component_status"],
        "live_backend_subset_status": live_status, "release_qualified": False,
        "exit_code": exit_code,
    }, sort_keys=True))
    return exit_code


if __name__ == "__main__":
    sys.exit(main())
