#!/usr/bin/env python3
"""Exercise real bounded tmpfs byte/inode exhaustion with installed Telegraf WAL.

The host entry point freezes source and uses cached, network-isolated containers.
The inside entry point refuses a filesystem other than the declared private tmpfs.
Only synthetic metrics, owned pressure files and temporary collector processes
are used. Operational services and the host filesystem are never filled.
"""
import argparse
from collections import Counter
from datetime import datetime, timezone
import errno
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import select
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
WAL_BYTES = 10 << 20
WAL_INODES = 256


def sha(path):
    value = hashlib.sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b''):
            value.update(chunk)
    return value.hexdigest()


def stamp():
    return datetime.now(timezone.utc).isoformat()


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def space(path):
    info = os.statvfs(path)
    return {'total_bytes': info.f_blocks * info.f_frsize, 'available_bytes': info.f_bavail * info.f_frsize,
            'total_inodes': info.f_files, 'available_inodes': info.f_favail}


def private_tmpfs(path, work):
    matches = []
    for line in Path('/proc/self/mountinfo').read_text().splitlines():
        fields = line.split()
        if len(fields) > 6 and fields[4] == str(path):
            tail = fields[fields.index('-')+1:]
            matches.append(tail[0])
    if matches != ['tmpfs'] or os.stat(path).st_dev == os.stat(work).st_dev:
        raise AssertionError('declared private tmpfs required')
    observed = space(path)
    if observed['total_bytes'] != WAL_BYTES or observed['total_inodes'] != WAL_INODES or os.geteuid() == 0:
        raise AssertionError('bounded non-root filesystem profile required')
    return observed


def wait(predicate, timeout=15, process=None):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = predicate()
        if value:
            return value
        if process is not None and process.poll() is not None:
            raise AssertionError('controlled collector exited before observation')
        time.sleep(0.05)
    raise AssertionError('controlled observation deadline exceeded')


def inventory(path, allow_empty=False):
    files = {}
    total = 0
    for source in sorted(path.rglob('*')):
        if source.is_symlink():
            raise AssertionError('unsafe native WAL entry')
        if source.is_file():
            total += source.stat().st_size
            if len(files) >= 1024 or total > 32 << 20:
                raise AssertionError('native WAL inventory exceeded budget')
            files[str(source.relative_to(path))] = sha(source)
    if not allow_empty and (not files or total <= 0):
        raise AssertionError('nonempty original WAL required')
    return files


def fill(path, mode):
    """Fill only the checked private tmpfs and retain the exact owned paths."""
    before = space(path)
    if before['total_bytes'] != WAL_BYTES or before['total_inodes'] != WAL_INODES:
        raise AssertionError('pressure target differs from declared filesystem')
    created, written, error_code = [], 0, None
    if mode == 'bytes':
        item = path / ('pressure-bytes-' + uuid.uuid4().hex)
        descriptor = os.open(item, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        created.append(item)
        try:
            while written <= WAL_BYTES:
                try:
                    written += os.write(descriptor, b'x' * 65536)
                except OSError as error:
                    error_code = error.errno
                    break
        finally:
            os.close(descriptor)
    else:
        for index in range(WAL_INODES + 1):
            item = path / ('pressure-inode-' + str(index))
            try:
                descriptor = os.open(item, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            except OSError as error:
                error_code = error.errno
                break
            os.close(descriptor)
            created.append(item)
    after = space(path)
    if error_code != errno.ENOSPC or (after['available_bytes'] if mode == 'bytes' else after['available_inodes']) != 0:
        raise AssertionError('real kernel ENOSPC and exhausted capacity required')
    return created, {'before': before, 'after': after, 'errno': error_code,
                     'pressure_files': len(created), 'pressure_bytes_written': written}


def metric_key(metric):
    return json.dumps(metric, sort_keys=True, separators=(',', ':'), allow_nan=False)


def recovered_metrics(path):
    if not path.exists():
        return []
    raw = path.read_bytes()
    if len(raw) > 8 << 20:
        raise AssertionError('accepted fixture evidence exceeded budget')
    rows = []
    for line in raw.splitlines(keepends=True):
        if not line.endswith(b'\n'):
            break  # Only the final incomplete append may still be in progress.
        try:
            batch = json.loads(line)
            metrics = batch['metrics']
            if not isinstance(metrics, list) or not metrics:
                raise ValueError('nonempty metric list required')
            for metric in metrics:
                if (not isinstance(metric, dict) or not isinstance(metric.get('tags'), dict)
                        or type(metric.get('timestamp')) is not int):
                    raise ValueError('timestamped metric object required')
                metric_key(metric)
            rows.extend(metrics)
        except (ValueError, KeyError, TypeError) as error:
            raise AssertionError('malformed completed accepted batch') from error
    return rows


def recovery_observation(original, recovered, supplied):
    wanted = Counter(metric_key(m) for m in original)
    present = Counter(metric_key(m) for m in recovered)
    if not wanted or any(present[key] < count for key, count in wanted.items()):
        raise AssertionError('exact unacknowledged original batch not recovered')
    observed = {(m['tags'].get('cpu'), m['timestamp']) for m in recovered}
    unobserved = [point for point in supplied if (point['cpu'], point['timestamp']) not in observed]
    return {'unacknowledged_original_batch_recovered': True,
            'unobserved_supplied_pressure_points': unobserved,
            'supplied_fixture_observation_gap': bool(unobserved),
            'other_unacknowledged_history_preserved': 'unverified',
            'queue_empty_status': 'unverified'}


def wait_stable_output(path, process, timeout=25, quiet_seconds=3):
    """Bound the fixture observation window; this does not prove queue emptiness."""
    deadline, changed, previous = time.monotonic() + timeout, time.monotonic(), None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise AssertionError('collector exited during recovery observation')
        recovered_metrics(path)  # A malformed completed record must fail immediately.
        current = path.stat().st_size if path.exists() else 0
        if current != previous:
            previous, changed = current, time.monotonic()
        elif time.monotonic() - changed >= quiet_seconds:
            return {'accepted_output_bytes': current, 'quiet_seconds': quiet_seconds,
                    'queue_empty_status': 'unverified'}
        time.sleep(0.05)
    raise AssertionError('accepted fixture output did not stabilize within budget')


def native_framing(path, expected):
    exporter = load('filesystem_wal_export', ROOT/'scripts/export-collector-wal.py')
    result = []
    for name, digest in sorted(expected.items()):
        raw = (path/name).read_bytes()
        if len(raw) > 32 << 20 or hashlib.sha256(raw).hexdigest() != digest:
            raise AssertionError('native frame inspection differs from preserved inventory')
        item = {'name': name, 'bytes': len(raw), 'sha256': digest, 'framing_valid': False}
        try:
            item.update(complete_frames=exporter.frames(raw), framing_valid=True)
        except exporter.capacity.Unverified as error:
            item['rejection'] = str(error)
        result.append(item)
    return result


def case_summary(cases):
    completed = (len(cases) == 2 and {c.get('case', {}).get('mode') for c in cases} == {'bytes', 'inodes'}
                 and all(c.get('case', {}).get('kernel_exhaustion', {}).get('errno') == errno.ENOSPC for c in cases))
    recovered = (completed and all(c.get('container_exit_code') == 0
                                   and c['case'].get('unacknowledged_original_batch_recovered') is True for c in cases))
    return {'kernel_exhaustion_cases_completed': completed,
            'unacknowledged_original_batches_recovered': recovered,
            'collector_loss_detected': any(c.get('case', {}).get('collector_loss_detected') is True for c in cases),
            'native_corrupt_wal_rejected': any(c.get('case', {}).get('native_corrupt_wal_rejected') is True for c in cases),
            'loss_free_recovery_qualified': False}


def exercise(mode, work, binary, record):
    profile = private_tmpfs(Path('/wal'), work)
    record.update(mode=mode, filesystem=profile, completed_stage='private_tmpfs_verified',
                  unacknowledged_original_batch_recovered=False, loss_free_recovery_qualified=False)
    host = load('filesystem_host', ROOT / 'scripts/collector-host.py')
    collector, revision = str(uuid.uuid4()), 'a' * 64
    spool = Path('/wal/buffer') / collector / revision
    spool.mkdir(parents=True, mode=0o700)
    # The empty cold-start directory is created before inode exhaustion so its
    # subsequent WAL open, rather than directory creation, hits the kernel limit.
    cold_spool = Path('/wal/buffer') / str(uuid.uuid4()) / revision
    cold_spool.mkdir(parents=True, mode=0o700)
    config, fixture, sink, offline, accepted, online = [work / name for name in
        ('telegraf.conf', 'input.lp', 'sink.py', 'offline.json', 'accepted.jsonl', 'online')]
    source_clock = time.time_ns()
    fixture.write_text(f'cpu,host=filesystem-fixture,cpu=cpu-total usage_idle=75.25 {source_clock}\n'
                       f'internal_agent,host=filesystem-fixture metrics_gathered=2i {source_clock}\n')
    sink.write_text('''import json,os,sys
from pathlib import Path
raw=sys.stdin.buffer.read(262145)
if len(raw)>262144: sys.exit(76)
batch=json.loads(raw)
work=Path(sys.argv[1])
if (work/'online').exists():
 with (work/'accepted.jsonl').open('ab') as stream:
  stream.write(json.dumps(batch,separators=(',',':')).encode()+b'\\n')
  stream.flush();os.fsync(stream.fileno())
 sys.exit(0)
temporary=work/'offline.tmp'
with temporary.open('w') as stream:
 json.dump(batch,stream);stream.flush();os.fsync(stream.fileno())
temporary.replace(work/'offline.json')
sys.exit(75)
''')
    config.write_text(f'''[global_tags]
  noc_config_revision = "{revision}"
[agent]
  interval = "1s"
  precision = "1ns"
  flush_interval = "200ms"
  round_interval = false
  metric_batch_size = 2
  metric_buffer_limit = 1000
  buffer_strategy = "disk"
  buffer_disk_sync = true
  buffer_directory = {json.dumps(str(spool))}
[[inputs.file]]
  files = [{json.dumps(str(fixture))}]
  data_format = "influx"
[[outputs.exec]]
  command = [{json.dumps(sys.executable)}, {json.dumps(str(sink))}, {json.dumps(str(work))}]
  timeout = "2s"
  use_batch_format = true
  data_format = "json"
  json_timestamp_units = "1ns"
''')
    config.chmod(0o600)
    policy = {'version': 1, 'storage_budget_bytes': 16 << 20, 'reserve_free_bytes': 1,
              'stop_headroom_bytes': 1 << 20, 'resume_headroom_bytes': 4 << 20,
              'poll_milliseconds': 10000 if mode == 'bytes' else 250,
              'scan_milliseconds': 500, 'max_entries': 1000}
    policy_path = work / 'policy.json'
    policy_path.write_text(json.dumps(policy))
    policy_path.chmod(0o600)
    control = work / 'control'
    configuration_hash, binary_hash = sha(config), sha(binary)
    binding = {'collector': collector, 'revision': revision, 'digest': configuration_hash}
    enrolled = host.storage_operation(config, binding, control, policy_path=policy_path)
    record.update(enrollment=enrolled, completed_stage='guard_enrolled')
    command = [sys.executable, str(ROOT / 'scripts/collector-host.py'), 'run', '--config', str(config),
               '--collector', collector, '--revision', revision, '--configuration-sha256', configuration_hash,
               '--control-root', str(control), '--binary', str(binary), '--binary-sha256', binary_hash]
    process, child_fd, pressure = None, None, []
    log_path = work / 'collector.log'
    original_batch = None
    pressure_clock = None
    with log_path.open('wb') as output:
        try:
            process = subprocess.Popen(command, stdout=output, stderr=output, start_new_session=True)
            wait(lambda: offline.exists(), process=process)
            original_batch = json.loads(offline.read_text())
            if len(original_batch['metrics']) != 2 or {m['timestamp'] for m in original_batch['metrics']} != {source_clock}:
                raise AssertionError('original timestamped fixture batch required')
            running_path = control / collector / 'running.json'
            running = wait(lambda: json.loads(running_path.read_text()) if running_path.exists() else None, process=process)
            child_fd = os.pidfd_open(running['child_pid'])
            baseline_wal = inventory(spool)
            record.update(original_batch=original_batch, baseline_wal_sha256=baseline_wal,
                          completed_stage='original_unacknowledged_batch_observed')
            pressure, exhausted = fill(Path('/wal'), mode)
            record.update(kernel_exhaustion=exhausted, completed_stage='kernel_enospc_observed')
            native_error = False
            cold_start = None
            supplied_pressure = []
            if mode == 'bytes':
                # Force native append allocation before the deliberately slower
                # guard poll. The generated set is finite, uniquely timestamped
                # and recorded so any missing post-pressure observations are visible.
                pressure_clock = time.time_ns()
                fields = ','.join(['usage_idle=25.5'] + [f'field_{i}={i}i' for i in range(127)])
                lines = []
                for index in range(16):
                    at = pressure_clock + index
                    lines.append(f'cpu,host=filesystem-fixture,cpu=pressure-{index} {fields} {at}')
                    supplied_pressure.append({'cpu': 'pressure-'+str(index), 'timestamp': at})
                fixture.write_text('\n'.join(lines)+'\n')
                wait(lambda: re.search(rb'Metric buffer overflow; [1-9][0-9]* metrics have been dropped',
                                       log_path.read_bytes()), timeout=8, process=process)
                # The kernel returns ENOSPC to our owned filesystem writer.
                # Telegraf only reports metric drops here, not a native errno.
            else:
                cold_config = work / 'cold.conf'
                cold_config.write_text(config.read_text().replace(str(spool), str(cold_spool)))
                cold = subprocess.run([str(binary), '--once', '--config', str(cold_config)], capture_output=True, timeout=10)
                native_error = b'no space left on device' in cold.stderr
                cold_start = {'exit_code': cold.returncode, 'native_enospc': native_error}
                if not native_error or cold.returncode == 0:
                    raise AssertionError('native WAL creation must fail at zero available inodes')
            record.update(native_enospc_log_observed=native_error, cold_start=cold_start,
                          supplied_pressure_points=supplied_pressure)
            process.wait(timeout=16)
            if process.returncode != 2 or not select.select([child_fd], [], [], 5)[0]:
                raise AssertionError('managed stop and terminated collector required')
            stopped = host.status(config, binding, control)
            if not stopped['restart_fenced'] or not stopped['managed_lease_available']:
                raise AssertionError('durable storage restart block required')
            observed = host.capacity.check(config, policy['storage_budget_bytes'], policy['reserve_free_bytes'])
            if observed['status'] != 'capacity_attention':
                raise AssertionError('current exhausted capacity must report attention')
            after_failure_wal = inventory(spool)
            record.update(stopped=stopped, capacity_attention=observed, failed_wal_sha256=after_failure_wal,
                          completed_stage='managed_stop_observed')
            blocked = subprocess.run(command, capture_output=True, timeout=12)
            if blocked.returncode != 2 or b'restart_fenced' not in blocked.stderr:
                raise AssertionError('managed restart must remain blocked')
            event_id = stopped['storage_guard']['event']['event_id']
            try:
                host.storage_operation(config, binding, control, resume_event=event_id)
            except host.Error as error:
                if 'headroom_unverified' not in str(error):
                    raise
            else:
                raise AssertionError('resume with exhausted storage must be rejected')
            # Preserve every native file before capacity restoration or restart.
            archive_path = work / 'native-before-resume.tar'
            with tarfile.open(archive_path, mode='x') as archive:
                for name in sorted(after_failure_wal):
                    archive.add(spool/name, arcname=name, recursive=False)
            record.update(native_archive_sha256=sha(archive_path), blocked_restart=True,
                          low_capacity_resume_rejected=True, completed_stage='native_wal_preserved')
            record['preserved_native_framing'] = native_framing(spool, after_failure_wal)
            for item in pressure:
                item.unlink()
            pressure.clear()
            if inventory(spool) != after_failure_wal:
                raise AssertionError('restoring capacity altered original WAL')
            restored = space(Path('/wal'))
            resumed = host.storage_operation(config, binding, control, resume_event=event_id)
            if inventory(spool) != after_failure_wal:
                raise AssertionError('managed resume altered original WAL')
            record.update(restored_capacity=restored, resume=resumed, guard_preserved_native_files=True,
                          completed_stage='capacity_restored_and_guard_resumed')
            fixture.write_text('')  # Restart can recover only from WAL, not regather.
            online.write_text('accepted fixture output only\n')
            process = subprocess.Popen(command, stdout=output, stderr=output, start_new_session=True)
            record['completed_stage'] = 'native_recovery_attempted'
            recovered_running = wait(lambda: json.loads(running_path.read_text()) if running_path.exists()
                                     and json.loads(running_path.read_text()).get('broker_pid') == process.pid else None,
                                     process=process)
            recovered_fd = os.pidfd_open(recovered_running['child_pid'])
            try:
                wanted = Counter(metric_key(m) for m in original_batch['metrics'])
                wait(lambda: all(Counter(metric_key(m) for m in recovered_metrics(accepted))[key] >= count
                                 for key, count in wanted.items()), timeout=25, process=process)
                stable_output = wait_stable_output(accepted, process)
                process.send_signal(signal.SIGINT)
                process.wait(timeout=10)
                if process.returncode != 2 or not select.select([recovered_fd], [], [], 5)[0]:
                    raise AssertionError('resumed managed collector did not stop cleanly')
            finally:
                os.close(recovered_fd)
            recovered = recovered_metrics(accepted)
            recovery = recovery_observation(original_batch['metrics'], recovered, supplied_pressure)
            dropped = [int(count) for count in re.findall(rb'Metric buffer overflow; ([0-9]+) metrics have been dropped',
                                                          log_path.read_bytes())]
            record.update(completed_stage='original_batch_recovered')
            return {'mode': mode, 'filesystem': profile, 'kernel_exhaustion': exhausted,
                    'native_enospc_log_observed': native_error, 'cold_start': cold_start,
                    'native_metric_drop_warnings': dropped, 'native_reported_metrics_dropped': sum(dropped),
                    'collector_loss_detected': bool(sum(dropped)), 'loss_free_recovery_qualified': False,
                    'original_batch': original_batch, 'baseline_wal_sha256': baseline_wal,
                    'failed_wal_sha256': after_failure_wal, 'native_archive': str(archive_path),
                    'native_archive_sha256': sha(archive_path), 'enrollment': enrolled, 'stopped': stopped,
                    'capacity_attention': observed, 'blocked_restart': True, 'low_capacity_resume_rejected': True,
                    'restored_capacity': restored, 'resume': resumed, 'guard_preserved_native_files': True,
                    **recovery, 'stable_fixture_output': stable_output,
                    'accepted_batches_file_sha256': sha(accepted),
                    'accepted_metrics': recovered, 'supplied_pressure_points': supplied_pressure,
                    'control_filesystem_separate': True, 'configuration_unchanged': sha(config) == configuration_hash,
                    'scope': 'Actual tmpfs kernel failures, installed Telegraf WAL and managed guard; synthetic file/exec transport only'}
        finally:
            if process is not None and process.poll() is None:
                process.kill()
                process.wait(timeout=10)
            if child_fd is not None:
                try:
                    signal.pidfd_send_signal(child_fd, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                os.close(child_fd)
            # Failure evidence must survive removal of the disposable tmpfs,
            # including a guard deadline failure before the normal archive.
            try:
                failed_wal = inventory(spool, allow_empty=True)
                retained = work/'native-after-case.tar'
                with tarfile.open(retained, mode='x') as archive:
                    for name in sorted(failed_wal):
                        archive.add(spool/name, arcname=name, recursive=False)
                record['final_native_sha256'] = failed_wal
                record['final_native_archive_sha256'] = sha(retained)
                record['final_managed_state'] = host.status(config, binding, control)
            except Exception as error:
                record['final_diagnostic_error'] = str(error)


def inside(args):
    os.umask(0o077)
    work = Path('/work')
    report = {'format': 'collector-kernel-filesystem-case-v1', 'recorded_at': stamp(),
              'status': 'failed', 'production_ready': False, 'full_g1_accepted': False, 'case': {}}
    code = 1
    try:
        result = exercise(args.case, work, Path('/usr/local/bin/telegraf-noc'), report['case'])
        report['case'].update(result)
        result = report['case']
        report['status'] = ('original_recovery_passed_with_reported_drops' if result['collector_loss_detected']
                            else 'recovery_passed_with_supplied_fixture_gap' if result['supplied_fixture_observation_gap']
                            else 'original_recovery_passed')
        code = 0
    except Exception as error:
        report['failure'] = str(error)
        log = work/'collector.log'
        raw = log.read_bytes() if log.exists() else b''
        dropped = [int(count) for count in re.findall(rb'Metric buffer overflow; ([0-9]+) metrics have been dropped', raw)]
        report['case'].update(native_metric_drop_warnings=dropped, native_reported_metrics_dropped=sum(dropped),
                              collector_loss_detected=bool(sum(dropped)),
                              native_corrupt_wal_rejected=b'wal file is corrupt' in raw)
        try:
            native = subprocess.run(['/usr/local/bin/telegraf-noc', 'version'], capture_output=True, timeout=5,
                                    env={'LANG': 'C', 'PATH': '/usr/bin:/bin'})
            report['native_version_diagnostic'] = {'exit_code': native.returncode,
                'output': (native.stdout + native.stderr).decode(errors='replace')[:8192]}
        except Exception as diagnostic:
            report['native_version_diagnostic'] = {'failure': str(diagnostic)}
    with (work/'case.json').open('x') as stream:
        json.dump(report, stream, indent=2)
        stream.write('\n')
    print(report['status'])
    return code


def checked(command, timeout=20, include_stderr=False):
    result = subprocess.run(command, capture_output=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError('controlled Docker operation failed: ' + ' '.join(command[:2]) + ': '
                           + result.stderr.decode(errors='replace')[-2000:])
    return (result.stdout + (result.stderr if include_stderr else b'')).decode(errors='replace').strip()


def outside(args):
    if not args.run:
        raise ValueError('--run is required for disposable filesystem tests')
    evidence = args.evidence.resolve()
    source_archive = evidence.with_name(evidence.name+'.source.tar.gz')
    if evidence.exists() or list(evidence.parent.glob(evidence.name+'.*')):
        raise ValueError('choose a new evidence basename')
    evidence.parent.mkdir(parents=True, exist_ok=True)
    freezer = load('filesystem_freezer', ROOT/'scripts/run-collector-commit-lab.py')
    image = checked(['docker', 'image', 'inspect', args.image, '--format', '{{.Id}}'])
    if not image.startswith('sha256:') or len(image) != 71:
        raise ValueError('immutable cached Python image required')
    binary = args.telegraf.resolve()
    binary_hash = sha(binary)
    launcher_hash = sha(Path(__file__))
    version = subprocess.run([str(binary), 'version'], check=True, capture_output=True, timeout=10).stdout.decode().strip()
    if not version.startswith('Telegraf 1.40.3 '):
        raise ValueError('reviewed installed Telegraf required')
    report = {'format': 'collector-kernel-filesystem-run-v1', 'recorded_at': stamp(),
              'status': 'failed', 'production_ready': False, 'full_g1_accepted': False,
              'image_id': image, 'telegraf_version': version, 'telegraf_sha256': binary_hash,
              'cases': [], 'cleanup_errors': [], 'companion_sha256': {}, 'launcher_sha256': launcher_hash,
              'scope': 'Private tmpfs byte/inode exhaustion; no operational filesystem, services, API or store'}
    code = 1
    with tempfile.TemporaryDirectory(prefix='noc-kernel-filesystem-') as directory:
        root = Path(directory)
        frozen = root/'source'
        manifest = freezer.freeze(ROOT, frozen)
        freezer.archive(frozen, manifest, source_archive)
        report.update(source_sha256=manifest, source_archive_sha256=sha(source_archive))
        report['source_manifest_sha256'] = hashlib.sha256(json.dumps(manifest, sort_keys=True, separators=(',', ':')).encode()).hexdigest()
        report['companion_sha256'][source_archive.name] = sha(source_archive)
        # Docker's numeric --user alone does not provide an OS account. Telegraf
        # resolves the service user's home even during its version check.
        passwd, group = root/'passwd', root/'group'
        passwd.write_text('root:x:0:0:root:/root:/bin/sh\n'
                          + f'noc:x:{os.getuid()}:{os.getgid()}:Disposable collector:/work:/usr/sbin/nologin\n')
        group.write_text('root:x:0:\n'+f'noc:x:{os.getgid()}:\n')
        passwd.chmod(0o444)
        group.chmod(0o444)
        for mode in ('bytes', 'inodes'):
            work = root/mode
            work.mkdir(mode=0o700)
            name = 'noc-wal-kernel-'+uuid.uuid4().hex[:16]
            launched = False
            try:
                command = ['docker', 'run', '--detach', '--pull=never', '--name', name,
                           '--network=none', '--read-only', '--cap-drop=ALL', '--security-opt=no-new-privileges',
                           '--user='+str(os.getuid())+':'+str(os.getgid()), '--memory=512m', '--cpus=1', '--pids-limit=96',
                           '--tmpfs', f'/wal:rw,size={WAL_BYTES},nr_inodes={WAL_INODES},mode=0700,uid={os.getuid()},gid={os.getgid()}',
                           '--tmpfs', '/tmp:rw,size=16m,mode=1777',
                           '--mount', f'type=bind,src={frozen},dst=/opt/noc,readonly',
                           '--mount', f'type=bind,src={work},dst=/work',
                           '--mount', f'type=bind,src={binary},dst=/usr/local/bin/telegraf-noc,readonly',
                           '--mount', f'type=bind,src={passwd},dst=/etc/passwd,readonly',
                           '--mount', f'type=bind,src={group},dst=/etc/group,readonly',
                           image, '/usr/local/bin/python3', '/opt/noc/scripts/qualify-collector-filesystem.py',
                           '--inside', '--case', mode]
                launched = True
                checked(command)
                exit_code = int(checked(['docker', 'wait', name], timeout=100))
                state = json.loads(checked(['docker', 'inspect', name, '--format', '{{json .State}}']))
                report.setdefault('container_states', []).append({'case': mode, **state})
                if state['Running'] or state['ExitCode'] != exit_code or state['OOMKilled']:
                    raise RuntimeError('controlled container did not finish normally')
                result = json.loads((work/'case.json').read_text())
                result['container_exit_code'] = exit_code
                report['cases'].append(result)
                for suffix, source in [('case-'+mode+'.json', work/'case.json'),
                                       ('case-'+mode+'.log', work/'collector.log'),
                                       ('case-'+mode+'.native.tar', work/'native-before-resume.tar'),
                                       ('case-'+mode+'.final-native.tar', work/'native-after-case.tar'),
                                       ('case-'+mode+'.accepted.jsonl', work/'accepted.jsonl'),
                                       ('case-'+mode+'.offline.json', work/'offline.json')]:
                    if source.exists():
                        target = evidence.with_name(evidence.name+'.'+suffix)
                        with source.open('rb') as inp, target.open('xb') as out:
                            while chunk := inp.read(1 << 20):
                                out.write(chunk)
                        report['companion_sha256'][target.name] = sha(target)
            except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as error:
                report['failure'] = 'controlled case or container did not complete; no qualification: '+str(error)
                break
            finally:
                if launched:
                    try:
                        logs = checked(['docker', 'logs', name], include_stderr=True)
                        target = evidence.with_name(evidence.name+'.case-'+mode+'.container.log')
                        target.write_text(logs)
                        report['companion_sha256'][target.name] = sha(target)
                    except (OSError, RuntimeError, subprocess.TimeoutExpired) as error:
                        report['container_log_error'] = str(error)
                    try:
                        checked(['docker', 'rm', '--force', name])
                    except (OSError, RuntimeError, subprocess.TimeoutExpired):
                        report['cleanup_errors'].append('owned temporary container cleanup failed')
        report['snapshot_unchanged'] = manifest == {name: sha(frozen/name) for name in manifest}
        report['binary_unchanged'] = sha(binary) == binary_hash
        report['launcher_unchanged'] = sha(Path(__file__)) == launcher_hash
    report['cleanup_complete'] = not report['cleanup_errors']
    report.update(case_summary(report['cases']))
    success = (report['unacknowledged_original_batches_recovered']
               and report['snapshot_unchanged'] and report['binary_unchanged'] and report['launcher_unchanged'] and report['cleanup_complete'])
    if success:
        gap = any(c['case']['supplied_fixture_observation_gap'] for c in report['cases'])
        loss = any(c['case']['collector_loss_detected'] for c in report['cases'])
        report['status'] = ('original_recovery_passed_with_reported_drops' if loss
                            else 'controlled_recovery_passed_with_supplied_fixture_gap' if gap
                            else 'controlled_original_kernel_recovery_passed')
        report['collector_loss_detected'] = loss
        report['loss_free_recovery_qualified'] = False
        report['unacknowledged_original_batches_recovered'] = True
        report['other_unacknowledged_history_preserved'] = 'unverified'
        code = 0
    elif report['kernel_exhaustion_cases_completed']:
        report['status'] = 'kernel_exhaustion_confirmed_recovery_failed'
    report['runner_exit_code'] = code
    with evidence.open('x') as stream:
        json.dump(report, stream, indent=2)
        stream.write('\n')
    print(report['status']+': '+str(evidence))
    for case in report['cases']:
        print(case['status'] + ': ' + case.get('failure', case.get('case', {}).get('mode', 'unknown')))
    return code


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--inside', action='store_true', help=argparse.SUPPRESS)
    parser.add_argument('--case', choices=('bytes', 'inodes'), help=argparse.SUPPRESS)
    parser.add_argument('--evidence', type=Path)
    parser.add_argument('--telegraf', type=Path, default=Path('/usr/bin/telegraf'))
    parser.add_argument('--image', default='python:3.11-slim')
    args = parser.parse_args()
    if args.inside:
        if args.case is None:
            parser.error('one inside case required')
        return inside(args)
    if args.evidence is None or not args.run:
        parser.error('--run and a new --evidence path required')
    return outside(args)


if __name__ == '__main__':
    raise SystemExit(main())
