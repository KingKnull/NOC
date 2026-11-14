#!/usr/bin/env python3
"""Installed Telegraf storage-stop/resume exercise with synthetic file input/exec sink.

Uses a private temporary WAL and a synthetic pressure file. It never fills the
host filesystem, contacts an API/store or modifies an operational collector.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import select
import signal
import subprocess
import sys
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]


def wait(process, predicate, timeout=12):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = predicate()
        if value:
            return value
        if process.poll() is not None:
            raise AssertionError('Synthetic installed collector exited before observation')
        time.sleep(0.05)
    raise AssertionError('Synthetic installed collector observation timed out')


def inventory(spool):
    return {str(p.relative_to(spool)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(spool.rglob('*')) if p.is_file()}


def exercise(binary, folder, log):
    started_at = datetime.now(timezone.utc).isoformat()
    collector, revision = str(uuid.uuid4()), 'a' * 64
    spool = folder / 'buffer' / collector / revision
    spool.mkdir(mode=0o700, parents=True)
    control = folder / 'control'
    fixture, config, sink, failed, policy_file = [folder / name for name in
        ('input.lp', 'reviewed.conf', 'sink.py', 'failed.json', 'storage-policy.json')]
    source_clock = (time.time_ns() // 1000000000 - 2) * 1000000000
    fixture.write_text(f'cpu,host=storage-synthetic,cpu=cpu-total usage_idle=75.25 {source_clock}\n'
                       f'internal_agent metrics_gathered=2i {source_clock}\n')
    sink.write_text('''import json,os,sys
from pathlib import Path
batch=json.loads(sys.stdin.read());path=Path(sys.argv[1]);temporary=path.with_suffix('.tmp')
with temporary.open('w') as stream:
    json.dump(batch,stream);stream.flush();os.fsync(stream.fileno())
temporary.replace(path)
sys.exit(75)
''')
    config.write_text(f'''[global_tags]
  noc_config_revision = "{revision}"
[agent]
  interval = "1h"
  flush_interval = "200ms"
  round_interval = false
  buffer_strategy = "disk"
  buffer_disk_sync = true
  buffer_directory = {json.dumps(str(spool))}
[[inputs.file]]
  files = [{json.dumps(str(fixture))}]
  data_format = "influx"
[[outputs.exec]]
  command = [{json.dumps(sys.executable)}, {json.dumps(str(sink))}, {json.dumps(str(failed))}]
  timeout = "2s"
  use_batch_format = true
  data_format = "json"
  json_timestamp_units = "1ns"
''')
    config.chmod(0o600)
    policy = {'version': 1, 'storage_budget_bytes': 16 << 20, 'reserve_free_bytes': 1,
              'stop_headroom_bytes': 1 << 20, 'resume_headroom_bytes': 4 << 20,
              'poll_milliseconds': 250, 'scan_milliseconds': 500, 'max_entries': 1000}
    policy_file.write_text(json.dumps(policy))
    policy_file.chmod(0o600)
    config_hash = hashlib.sha256(config.read_bytes()).hexdigest()
    binary_hash = hashlib.sha256(binary.read_bytes()).hexdigest()
    base = [sys.executable, str(ROOT / 'scripts/collector-host.py')]
    binding = ['--config', str(config), '--collector', collector, '--revision', revision,
               '--configuration-sha256', config_hash, '--control-root', str(control)]
    launch = base + ['run'] + binding + ['--binary', str(binary), '--binary-sha256', binary_hash]

    def operation(name, extra=()):
        result = subprocess.run(base + [name] + binding + list(extra), capture_output=True, text=True, timeout=15)
        assert result.returncode == 0, name + ' failed: ' + result.stderr
        return json.loads(result.stdout)

    def gathered(process):
        running_file = control / collector / 'running.json'
        def read():
            if not failed.exists() or not running_file.exists():
                return None
            try:
                running, batch = json.loads(running_file.read_text()), json.loads(failed.read_text())
            except json.JSONDecodeError:
                return None
            return (running, batch) if running['broker_pid'] == process.pid else None
        return wait(process, read)

    enrolled = operation('storage-enroll', ['--storage-policy', str(policy_file)])
    process = None
    child_fds = []
    with log.open('w') as output:
        try:
            process = subprocess.Popen(launch, stdout=output, stderr=output, start_new_session=True, umask=0o077)
            running, original_batch = gathered(process)
            child_fds.append(os.pidfd_open(running['child_pid']))
            assert len(original_batch['metrics']) == 2
            assert {m['timestamp'] for m in original_batch['metrics']} == {source_clock}
            pressure = spool / 'synthetic-storage-pressure'
            pressure.write_bytes(b'x' * policy['storage_budget_bytes'])
            process.wait(timeout=10)
            assert process.returncode == 2
            stopped = operation('status')
            assert stopped['restart_fenced'] and stopped['managed_lease_available']
            event = stopped['storage_guard']['event']
            assert event['reason'] == 'storage_pressure_or_unverified'
            assert event['observation']['status'] == 'capacity_attention'
            native_stopped = inventory(spool)
            native_stopped.pop(pressure.name)
            assert native_stopped
            blocked = subprocess.run(launch, capture_output=True, text=True, timeout=15)
            assert blocked.returncode == 2 and 'restart_fenced' in blocked.stderr
            low_resume = subprocess.run(base + ['storage-resume'] + binding + ['--storage-event-id', event['event_id']],
                                        capture_output=True, text=True, timeout=15)
            assert low_resume.returncode == 2 and 'headroom_unverified' in low_resume.stderr
            pressure.unlink()  # Remove only our synthetic pressure fixture.
            assert inventory(spool) == native_stopped
            resumed = operation('storage-resume', ['--storage-event-id', event['event_id']])
            assert inventory(spool) == native_stopped
            assert resumed['event']['previous_event_id'] == event['event_id']
            # Empty the synthetic input outside the WAL so the next observed
            # batch must come from native restart recovery, rather than regather.
            fixture.write_text('')
            failed.unlink()
            process = subprocess.Popen(launch, stdout=output, stderr=output, start_new_session=True, umask=0o077)
            recovered_running, recovered_batch = gathered(process)
            child_fds.append(os.pidfd_open(recovered_running['child_pid']))
            assert recovered_batch == original_batch
            active_before_crash = operation('status')['storage_guard']['event']
            process.kill()
            process.wait(timeout=5)
            assert select.select([child_fds[-1]], [], [], 8)[0], 'Telegraf survived guarded supervisor death'
            deadline = time.monotonic() + 8
            while True:
                after_crash = operation('status')
                if after_crash['managed_lease_available']:
                    break
                assert time.monotonic() < deadline, 'Inherited holder did not release managed lease'
                time.sleep(0.05)
            assert after_crash['restart_fenced']
            assert after_crash['storage_guard']['event'] == active_before_crash
            assert hashlib.sha256(config.read_bytes()).hexdigest() == config_hash
            assert hashlib.sha256(binary.read_bytes()).hexdigest() == binary_hash
            return {'started_at': started_at, 'finished_at': datetime.now(timezone.utc).isoformat(),
                    'binding': enrolled['binding'], 'policy': policy, 'enrollment': enrolled,
                    'first_running': running, 'recovered_running': recovered_running,
                    'stopped': stopped, 'resume': resumed, 'after_supervisor_crash': after_crash,
                    'blocked_restart': True, 'low_headroom_resume_rejected': True,
                    'guard_resume_native_files_unchanged': native_stopped,
                    'original_source_clock': source_clock, 'original_batch_sha256': hashlib.sha256(
                        json.dumps(original_batch, sort_keys=True).encode()).hexdigest(),
                    'recovered_batch_equals_original': True, 'original_metric_count': 2,
                    'supervisor_death_stops_telegraf': True, 'enforces_quota': False}
        finally:
            for fd in child_fds:
                try:
                    signal.pidfd_send_signal(fd, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                os.close(fd)
            if process is not None and process.poll() is None:
                process.kill()
                process.wait(timeout=8)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--telegraf', type=Path, default=Path('/usr/bin/telegraf'))
    parser.add_argument('--report', required=True, type=Path)
    parser.add_argument('--log', required=True, type=Path)
    args = parser.parse_args()
    if args.report.exists() or args.log.exists():
        parser.error('new report and log paths required')
    version = subprocess.run([str(args.telegraf), 'version'], check=True, capture_output=True, text=True, timeout=10).stdout.strip()
    assert version.startswith('Telegraf 1.40.3 ')
    sources = ['scripts/collector-host.py', 'scripts/check-collector-buffer.py', 'scripts/smoke-collector-storage.py']
    source_hashes = {name: hashlib.sha256((ROOT / name).read_bytes()).hexdigest() for name in sources}
    with tempfile.TemporaryDirectory(prefix='noc-storage-native-') as temporary:
        folder = Path(temporary)
        assert os.statvfs(folder).f_bavail * os.statvfs(folder).f_frsize > 64 << 20
        report = {'format': 'collector-storage-installed-exercise-v1',
                  'recorded_at': datetime.now(timezone.utc).isoformat(), 'status': 'passed',
                  'telegraf_version': version, 'telegraf_sha256': hashlib.sha256(args.telegraf.read_bytes()).hexdigest(),
                  'scope': 'Installed Telegraf; SYNTHETIC file input/failing exec sink/pressure file; temporary WAL only',
                  'case': exercise(args.telegraf, folder, args.log),
                  'hard_quota_qualified': False, 'systemd_qualified': False, 'real_device_http_store_qualified': False,
                  'global_source_quiescence': 'unverified', 'production_ready': False, 'full_g1_accepted': False}
        after_hashes = {name: hashlib.sha256((ROOT / name).read_bytes()).hexdigest() for name in sources}
        assert after_hashes == source_hashes, 'Source changed during installed exercise'
        report.update(source_sha256=source_hashes, source_sha256_after=after_hashes)
        descriptor = os.open(args.report, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(descriptor, 'w') as stream:
            json.dump(report, stream, indent=2)
            stream.write('\n')
            stream.flush()
            os.fsync(stream.fileno())
    print('Passed installed Telegraf synthetic storage-stop/native-resume/supervisor-crash exercise; enterprise gates remain open.')


if __name__ == '__main__':
    main()
