#!/usr/bin/env python3
"""Exercise only an owned disposable file-input/output CLI fixture."""
import argparse
import hashlib
import json
from pathlib import Path
import signal
import subprocess
import tempfile
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    args = parser.parse_args()
    binary = args.binary.resolve(strict=True)
    result = {
        "scope": "Owned disposable process fixture: compiled Aether CLI and native Telegraf file input/output. No NOC/backend/network/service installation qualification.",
        "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
        "retained_binary_path": str(binary),
        "version": json.loads(subprocess.check_output([str(binary), "version"], timeout=10)),
        "runs": [],
    }
    registry = json.loads(subprocess.check_output([str(binary), "collectors", "list"], timeout=10))
    source_marker = result["version"]["upstream_source_marker"]
    if source_marker != "unknown" and result["version"].get("runtime_telegraf_version") != source_marker:
        raise RuntimeError("reported source version does not match the actual Telegraf runtime build identity")
    result["compiled_registry_counts"] = {kind: len(names) for kind, names in registry.items()}
    with tempfile.TemporaryDirectory(prefix="aether-agent-process-") as scratch:
        root = Path(scratch)
        source, output, config, state = (root / name for name in ("fixture.influx", "out.influx", "agent.conf", "state"))
        source.write_text("aether_fixture value=42i\n")
        config.write_text(
            '[agent]\ninterval="20ms"\nflush_interval="20ms"\nround_interval=false\n'
            f'[[inputs.file]]\nfiles=[{json.dumps(str(source))}]\ndata_format="influx"\n'
            f'[[outputs.file]]\nfiles=[{json.dumps(str(output))}]\ndata_format="influx"\n'
        )
        validation = subprocess.run([str(binary), "validate", "--config", str(config)], capture_output=True, text=True, timeout=10)
        if validation.returncode:
            raise RuntimeError("fixture configuration validation failed")
        result["parse_validation"] = json.loads(validation.stdout)
        expected = None
        for iteration in range(2):
            if output.exists():
                output.unlink()  # Only this disposable fixture output, never a WAL.
            with (root / f"run-{iteration}.log").open("wb") as log:
                command = [str(binary), "run", "--config", str(config), "--state-dir", str(state)]
                process = subprocess.Popen(command, stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 8
                    while True:
                        if process.poll() is not None:
                            raise RuntimeError("runtime exited before observed native output")
                        if output.exists() and "value=42i" in output.read_text():
                            break
                        if time.monotonic() >= deadline:
                            raise RuntimeError("timed out waiting for native output")
                        time.sleep(0.02)
                    status_command = [str(binary), "status", "--state-dir", str(state)]
                    live = json.loads(subprocess.check_output(status_command, timeout=5))
                    if not live["runtime_lease_held"] or not live["snapshot_fresh"]:
                        raise RuntimeError("live runtime lease/fresh snapshot not observed")
                    if live["retained_health"]["readiness"] != "unknown" or live["retained_health"]["last_successful_export"] is not None:
                        raise RuntimeError("file fixture falsely claims central readiness/export")
                    producer = json.loads((state / "producer.json").read_text())["producer_id"]
                    if expected is None:
                        expected = producer
                    if producer != expected:
                        raise RuntimeError("producer identity changed across restart")
                    denied = subprocess.run(command, capture_output=True, timeout=5)
                    if not denied.returncode:
                        raise RuntimeError("duplicate runtime was admitted")
                    process.send_signal(signal.SIGTERM)
                    exit_code = process.wait(timeout=5)
                    if exit_code:
                        raise RuntimeError("graceful runtime shutdown failed")
                    stopped = json.loads(subprocess.check_output(status_command, timeout=5))
                    if stopped["runtime_lease_held"] or stopped["retained_health"]["state"] != "stopped":
                        raise RuntimeError("stopped runtime still reports an active lease/state")
                    result["runs"].append({
                        "iteration": iteration + 1, "live_status": live,
                        "stopped_status": stopped, "duplicate_exit_code": denied.returncode,
                        "graceful_exit_code": exit_code,
                        "observed_output": output.read_text().splitlines()[:3],
                    })
                finally:
                    if process.poll() is None:
                        process.terminate()
                        try:
                            process.wait(timeout=3)
                        except subprocess.TimeoutExpired:
                            process.kill()
                            process.wait()
    result["persistent_identity_verified"] = True
    result["outcome"] = "PASSED"
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
