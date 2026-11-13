"""Exercise an installed Telegraf's native WAL with an isolated failing sink.

The approved agent/global-tag/JSON settings are reused, with a private temporary
buffer directory, deterministic file input and an exec output standing in for
HTTP. This proves native restart recovery and original serialization only; it
does not qualify real HTTP, VictoriaMetrics, disk exhaustion or power loss.
"""
import argparse
from collections import Counter
import importlib.util
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import tarfile
import time
import tomllib


def stop(process, abrupt=False):
    if process.poll() is None:
        os.killpg(process.pid, signal.SIGKILL if abrupt else signal.SIGTERM)
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        process.wait(timeout=5)


def wait_for(process, predicate, log):
    deadline = time.monotonic() + 12
    while time.monotonic() < deadline:
        value = predicate()
        if value:
            return value
        if process.poll() is not None:
            raise AssertionError(f"Telegraf exited {process.returncode}: {log.read_text()[-4000:]}")
        time.sleep(0.05)
    raise AssertionError(f"Timed out waiting for native buffering: {log.read_text()[-4000:]}")


def batches(path):
    if not path.exists():
        return []
    try:
        return [json.loads(line) for line in path.read_text().splitlines()]
    except json.JSONDecodeError:
        return []


def metric_key(metric):
    return json.dumps(metric, sort_keys=True, separators=(",", ":"))


def exercise(binary, approved, mode, directory, wal_decoder=None):
    directory.mkdir(mode=0o700)
    original_directory = Path(tomllib.loads(approved)["agent"]["buffer_directory"])
    spool = directory / "buffer" / original_directory.parent.name / original_directory.name
    spool.mkdir(mode=0o700, parents=True)
    fixture, sink, config = [directory / name for name in ("input.lp", "sink.py", "telegraf.conf")]
    failed, accepted, marker = [directory / name for name in ("failed.json", "accepted.jsonl", "accept")]
    # One deterministic gather per process. The replacement input is isolated
    # qualification plumbing; exec is never added to production templates.
    agent = approved.split("[[inputs.", 1)[0]
    agent = agent.replace('interval = "60s"', 'interval = "1h"')
    agent = agent.replace('flush_interval = "10s"', 'flush_interval = "200ms"')
    agent += '  round_interval = false\n'
    if mode == "disk":
        agent = agent.replace(json.dumps(str(original_directory)), json.dumps(str(spool)))
    else:
        agent = "\n".join(line for line in agent.splitlines() if not line.strip().startswith(("buffer_strategy =", "buffer_directory =", "buffer_disk_sync ="))) + "\n"
    sink.write_text('''import json, os, sys
from pathlib import Path
directory = Path(sys.argv[1])
batch = json.loads(sys.stdin.read())
if not (directory / "accept").exists():
    with (directory / "failed.json").open("w") as output:
        json.dump(batch, output)
        output.flush()
        os.fsync(output.fileno())
    sys.exit(75)
with (directory / "accepted.jsonl").open("a") as output:
    output.write(json.dumps(batch) + "\\n")
    output.flush()
    os.fsync(output.fileno())
''')
    config.write_text(agent + f'''\n[[inputs.file]]
  files = [{json.dumps(str(fixture))}]
  data_format = "influx"
[[outputs.exec]]
  command = [{json.dumps(sys.executable)}, {json.dumps(str(sink))}, {json.dumps(str(directory))}]
  timeout = "2s"
  use_batch_format = true
  data_format = "json"
  json_timestamp_units = "1ns"
''')
    # The approved 60s agent has default 1s input precision, encoded in ns.
    old_clock = (time.time_ns() // 1_000_000_000 - 2) * 1_000_000_000
    fixture.write_text(f"cpu,host=buffer-qualification,cpu=cpu-total usage_idle=75.25 {old_clock}\ninternal_agent metrics_gathered=2i {old_clock}\n")
    log = directory / "agent.log"
    process = None
    capacity_observations = []
    native_capture = None
    def observe_capacity():
        spec = importlib.util.spec_from_file_location("collector_capacity", Path(__file__).with_name("check-collector-buffer.py"))
        inspector = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(inspector)
        observed = inspector.check(config, 1 << 30, 1)
        assert observed["status"] == "capacity_within_declared_limits", observed
        assert observed["queue_empty_verification"] == "unverified" and observed["sample_age_verification"] == "unverified", observed
        capacity_observations.append(observed)
    with log.open("w") as output:
        try:
            process = subprocess.Popen([binary, "--config", str(config)], stdout=output, stderr=output, start_new_session=True, umask=0o077)
            def attempted():
                if not failed.exists():
                    return None
                try:
                    return json.loads(failed.read_text())
                except json.JSONDecodeError:
                    return None
            before = wait_for(process, attempted, log)
            assert len(before["metrics"]) == 2, before
            assert {metric["timestamp"] for metric in before["metrics"]} == {old_clock}, before
            wal_files = [p for p in spool.rglob("*") if p.is_file() and p.stat().st_size]
            if mode == "disk":
                assert wal_files, "Output failure did not leave a native WAL"
            stop(process, abrupt=True)
            assert process.returncode == -signal.SIGKILL
            if mode == "disk":
                observe_capacity()
                assert capacity_observations[-1]["observation"]["files"] > 0
                if wal_decoder:
                    wal_before = {str(p.relative_to(spool)): hashlib.sha256(p.read_bytes()).hexdigest() for p in spool.rglob('*') if p.is_file()}
                    archive_path = directory / 'native-capture.tar'
                    command = [sys.executable, str(Path(__file__).with_name('export-collector-wal.py')),
                               '--config', str(config), '--configuration-sha256', hashlib.sha256(config.read_bytes()).hexdigest(),
                               '--collector', spool.parent.name, '--revision', spool.name,
                               '--decoder', str(wal_decoder), '--decoder-sha256', hashlib.sha256(Path(wal_decoder).read_bytes()).hexdigest(),
                               '--output', str(archive_path)]
                    exported = subprocess.run(command, capture_output=True, text=True, timeout=45)
                    assert exported.returncode == 0, 'Native export failed: ' + exported.stderr
                    with tarfile.open(archive_path) as archive:
                        manifest = json.load(archive.extractfile('manifest.json'))
                        captured = [m for item in manifest['batch_files'] for m in json.load(archive.extractfile(item['archive_name']))['metrics']]
                        assert Counter(metric_key(m) for m in captured) == Counter(metric_key(m) for m in before['metrics']), 'Native export changed metrics or multiplicity'
                        archived_config = archive.extractfile('configuration.toml').read()
                        assert archived_config == config.read_bytes(), 'Native export changed configuration bytes'
                        assert hashlib.sha256(archived_config).hexdigest() == manifest['configuration_sha256']
                        assert manifest['decoder_sha256'] == hashlib.sha256(Path(wal_decoder).read_bytes()).hexdigest()
                        for item in manifest['source_files']:
                            assert hashlib.sha256(archive.extractfile(item['archive_name']).read()).hexdigest() == item['sha256']
                        for item in manifest['batch_files']:
                            content = archive.extractfile(item['archive_name']).read()
                            assert len(content) == item['bytes'] and hashlib.sha256(content).hexdigest() == item['sha256']
                    assert {str(p.relative_to(spool)): hashlib.sha256(p.read_bytes()).hexdigest() for p in spool.rglob('*') if p.is_file()} == wal_before
                    assert archive_path.stat().st_mode & 0o777 == 0o600
                    assert manifest['live_backlog_age_status'] == 'unverified' and manifest['repair_authorization'] == 'not_granted'
                    native_capture = manifest
            # All first-process memory is gone. New input has a new clock and
            # value, so only the native WAL can restore the original sample.
            new_clock = (time.time_ns() // 1_000_000_000) * 1_000_000_000
            fixture.write_text(f"cpu,host=buffer-qualification,cpu=cpu-total usage_idle=21.5 {new_clock}\ninternal_agent metrics_gathered=2i {new_clock}\n")
            marker.touch()
            process = subprocess.Popen([binary, "--config", str(config)], stdout=output, stderr=output, start_new_session=True, umask=0o077)
            def delivered():
                metrics = [m for batch in batches(accepted) for m in batch["metrics"]]
                old = [m for m in metrics if m["timestamp"] == old_clock]
                new = [m for m in metrics if m["timestamp"] == new_clock]
                expected = {metric_key(m) for m in before["metrics"]}
                restored = {metric_key(m) for m in old}
                return metrics if new and (expected <= restored or mode == "memory") else None
            received = wait_for(process, delivered, log)
            stop(process)
            if mode == "disk":
                observe_capacity()
            received = [m for batch in batches(accepted) for m in batch["metrics"]]
            original = [m for m in received if m["timestamp"] == old_clock]
            # The contract is at least once. Every restored copy must match the
            # original exactly, but a successful sink write may be replayed if
            # acknowledgement is interrupted. Keep actual batches for ingress
            # validation and compare all original identities without demanding
            # a delivery-count guarantee that Telegraf does not provide.
            original_keys = {metric_key(m) for m in original}
            if mode == "disk":
                assert original_keys == {metric_key(m) for m in before["metrics"]}, f"Recovered values, timestamps or revision tags changed: before={before['metrics']!r}, recovered={original!r}"
            else:
                assert not original, "Memory control unexpectedly restored the old sample"
            unique = list({metric_key(m): m for m in received}.values())
            return {"mode": mode, "crash": "SIGKILL", "original_metrics": len(before["metrics"]), "recovered_original_metrics": len(original_keys), "replayed_original_copies": len(original) - len(original_keys), "new_metrics": len([m for m in unique if m["timestamp"] == new_clock]), "native_wal_files": len(wal_files), "capacity_observations": capacity_observations, "native_capture": native_capture, "metrics": unique, "batches": batches(accepted)}
        finally:
            if process is not None:
                stop(process)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--telegraf", required=True)
    parser.add_argument("--config", required=True, type=Path, help="Approved disk-mode Linux-host config")
    parser.add_argument("--report", type=Path)
    parser.add_argument("--wal-decoder", type=Path, help="Reviewed noc-wal-decode binary for native capture qualification")
    args = parser.parse_args()
    version = subprocess.run([args.telegraf, "version"], capture_output=True, text=True, timeout=10, check=True).stdout.strip()
    assert version.startswith("Telegraf 1.40.3 "), f"Qualification target is Telegraf 1.40.3, got {version}"
    approved = args.config.read_text()
    parsed = tomllib.loads(approved)
    assert parsed["agent"]["buffer_strategy"] == "disk" and parsed["agent"]["buffer_disk_sync"] is True
    assert parsed["outputs"]["http"][0]["json_timestamp_units"] == "1ns"
    with tempfile.TemporaryDirectory(prefix="atlas-buffer-") as temporary:
        os.chmod(temporary, 0o700)
        root = Path(temporary)
        cases = [exercise(args.telegraf, approved, mode, root / mode, args.wal_decoder) for mode in ("disk", "memory")]
    record = {"recorded_at": datetime.now(timezone.utc).isoformat(), "telegraf_version": version, "qualification_scope": "native disk WAL + exec surrogate sink + original JSON serialization; no HTTP/store/power-loss/space-exhaustion qualification", "cases": cases}
    if args.report:
        # Reports contain synthetic samples only; never export real collector credentials.
        with args.report.open("x") as output:
            os.chmod(args.report, 0o600)
            json.dump(record, output, indent=2)
            output.write("\n")
    print(json.dumps({"version": version, "cases": [{k: v for k, v in case.items() if k not in {"metrics", "batches"}} for case in cases]}))


if __name__ == "__main__":
    main()
