#!/usr/bin/env python3
"""Build/test an isolated Telegraf candidate; never install or start a service."""
import argparse
import base64
import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tarfile
import tempfile
import time
import zipfile

ROOT = Path(__file__).resolve().parents[1]
TAGS = ['custom'] + ['inputs.'+name for name in
    ('cpu', 'mem', 'disk', 'diskio', 'net', 'system', 'internal', 'file',
     'vsphere', 'snmp', 'http_response', 'net_response')] + [
    'outputs.http', 'outputs.exec', 'parsers.influx', 'parsers.json',
    'serializers.json', 'serializers.influx']
MODEL_PACKAGE = 'github.com/influxdata/telegraf/models'
REQUIRED_MODELS = {
    'TestDiskBufferTruncate', 'TestDiskBufferEmptyReuse', 'TestDiskBufferEmptyClose',
    'TestDiskBufferRetainsTrackingInformation', 'TestDiskBufferTrackingDroppedFromOldWal',
    'TestDiskBufferTrackingOnOutputOutage', 'TestDiskBufferSuite'}
UPSTREAM_SUM = 'h1:xEcooSn4LXPUrMsL1EF52Aln16xUQ4I+RzzdyjNOeXE='


def sha(path):
    digest = hashlib.sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b''):
            digest.update(chunk)
    return digest.hexdigest()


def manifest(root):
    files, total = {}, 0
    for path in sorted(root.rglob('*')):
        if path.is_symlink():
            raise ValueError('source symlinks not accepted')
        if path.is_file():
            total += path.stat().st_size
            if len(files) >= 30000 or total > 256 << 20:
                raise ValueError('source snapshot budget exceeded')
            files[str(path.relative_to(root))] = sha(path)
    return files


def archive(root, hashes, destination):
    with destination.open('xb') as stream:
        with gzip.GzipFile(filename='', mode='wb', fileobj=stream, mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode='w') as bundle:
                for name in sorted(hashes):
                    source = root/name
                    item = tarfile.TarInfo(name)
                    item.size, item.mode = source.stat().st_size, 0o444
                    with source.open('rb') as data:
                        bundle.addfile(item, data)


def verified_module(source, package_zip):
    prefix = 'github.com/influxdata/telegraf@v1.40.3/'
    content, tree, total = {}, hashlib.sha256(), 0
    with zipfile.ZipFile(package_zip) as bundle:
        for item in sorted(bundle.infolist(), key=lambda entry: entry.filename):
            name = item.filename
            relative = name[len(prefix):]
            if (not name.startswith(prefix) or item.is_dir() or relative in content
                    or not relative or '..' in Path(relative).parts or item.file_size > (256 << 20)-total):
                raise ValueError('invalid upstream module archive')
            raw = bundle.read(item)
            total += len(raw)
            if total > 256 << 20:
                raise ValueError('upstream module exceeded budget')
            digest = hashlib.sha256(raw).hexdigest()
            tree.update((digest+'  '+name+'\n').encode())
            content[relative] = digest
    checksum = 'h1:'+base64.b64encode(tree.digest()).decode()
    if checksum != UPSTREAM_SUM or manifest(source) != content:
        raise ValueError('upstream source does not match pinned verified module')
    return content


def terminate(signum, frame):
    raise KeyboardInterrupt


def model_results(path):
    raw = path.read_bytes()
    if len(raw) > 20 << 20:
        raise ValueError('model test evidence exceeded budget')
    running, terminal, output, skipped, packages = set(), {}, {}, [], 0
    for line in raw.splitlines():
        if not line.startswith(b'{'):
            continue  # Go dependency/build diagnostics precede test JSON.
        event = json.loads(line)
        if event.get('Package') != MODEL_PACKAGE:
            continue
        action, test = event.get('Action'), event.get('Test')
        if action == 'fail':
            raise ValueError('model test failed')
        if not test:
            packages += action == 'pass'
            continue
        if action == 'run':
            if test in running:
                raise ValueError('duplicate model test run')
            running.add(test)
        elif action == 'output':
            output.setdefault(test, []).append(event.get('Output', ''))
        elif action in ('pass', 'skip'):
            if test not in running or test in terminal:
                raise ValueError('model terminal without unique run')
            terminal[test] = action
            if action == 'skip':
                text = ''.join(output.get(test, []))
                if (not test.startswith('TestDiskBufferSuite/')
                        or 'tested buffer does not have a maximum capacity' not in text):
                    raise ValueError('unexpected skipped model test')
                skipped.append({'test': test, 'reason': 'tested buffer does not have a maximum capacity'})
    if packages != 1 or any(terminal.get(test) != 'pass' for test in REQUIRED_MODELS) or running != set(terminal):
        raise ValueError('complete required model test results missing')
    return {'passed_test_events': sum(action == 'pass' for action in terminal.values()),
            'required_passed': sorted(REQUIRED_MODELS), 'skipped': skipped,
            'bounded_native_queue_qualified': False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--source', type=Path, required=True, help='Verified cached Telegraf v1.40.3 module directory')
    parser.add_argument('--go', type=Path, required=True, help='Downloaded pinned Go 1.27.3 executable')
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    if not args.run:
        parser.error('--run required')
    source, go, evidence = args.source.resolve(), args.go.resolve(), args.evidence.resolve()
    if evidence.exists() or list(evidence.parent.glob(evidence.name+'.*')):
        parser.error('choose a new evidence basename')
    evidence.parent.mkdir(parents=True, exist_ok=True)
    cache = ROOT/'.cache/telegraf-wal-candidate'
    cache.mkdir(parents=True, exist_ok=True)
    if shutil.disk_usage(cache).free < 4 << 30:
        raise ValueError('at least 4 GiB free on build filesystem required')
    if not (source/'go.mod').read_text().startswith('module github.com/influxdata/telegraf\n\ngo 1.27.0\n'):
        raise ValueError('reviewed Telegraf source required')
    record = {'format': 'telegraf-wal-candidate-build-v1', 'status': 'failed',
              'production_ready': False, 'deployed': False, 'full_g1_accepted': False,
              'tags': TAGS, 'go_sha256': sha(go), 'launcher_sha256': sha(Path(__file__)),
              'stages': [], 'cleanup_complete': False, 'runner_exit_code': 1}
    process = None
    environment = dict(os.environ, GOCACHE=str(cache/'go-cache'), GOMODCACHE=str(cache/'mod-cache'),
                       GOMAXPROCS='2', GOMEMLIMIT='256MiB', CGO_ENABLED='0', GOTOOLCHAIN='local')
    for sig in (signal.SIGTERM, signal.SIGINT):
        signal.signal(sig, terminate)

    def run(command, cwd, stage, timeout):
        nonlocal process
        log = evidence.with_name(evidence.name+'.'+stage+'.log')
        started = time.monotonic()
        with log.open('xb') as output:
            stage_environment = dict(environment, CGO_ENABLED='1') if stage == 'models' else environment
            process = subprocess.Popen(command, cwd=cwd, env=stage_environment, stdout=output, stderr=output,
                                       start_new_session=True,
                                       preexec_fn=lambda: os.sched_setaffinity(0, {min(os.sched_getaffinity(0))}))
            while process.poll() is None:
                if time.monotonic()-started > timeout:
                    raise TimeoutError(stage+' exceeded declared deadline')
                if shutil.disk_usage(cache).free < 4 << 30:
                    raise ValueError('build filesystem reserve reached')
                time.sleep(0.25)
            result = {'stage': stage, 'exit_code': process.returncode,
                      'seconds': round(time.monotonic()-started, 3), 'log_sha256': sha(log), 'command': command}
            record['stages'].append(result)
            process = None
            if result['exit_code'] != 0:
                raise ValueError(stage+' failed; inspect retained stage log')

    try:
        with tempfile.TemporaryDirectory(prefix='source-', dir=cache) as directory:
            frozen = Path(directory)
            package_zip = source.parents[2]/'cache/download/github.com/influxdata/telegraf/@v/v1.40.3.zip'
            upstream = verified_module(source, package_zip)
            record.update(upstream_module_sum=UPSTREAM_SUM, upstream_zip_sha256=sha(package_zip))
            shutil.copytree(source, frozen/'telegraf', copy_function=shutil.copyfile)
            if manifest(frozen/'telegraf') != upstream or manifest(source) != upstream:
                raise ValueError('upstream source changed during copy')
            wal = ROOT/'third_party/telegraf-wal'
            wal_before = manifest(wal)
            shutil.copytree(wal, frozen/'wal', copy_function=shutil.copyfile)
            if manifest(frozen/'wal') != wal_before or manifest(wal) != wal_before:
                raise ValueError('WAL candidate source changed during copy')
            shutil.copyfile(Path(__file__), frozen/'build-runner.py')
            if sha(frozen/'build-runner.py') != record['launcher_sha256']:
                raise ValueError('build runner changed during source capture')
            record.update(upstream_source_sha256=upstream, wal_candidate_sha256=wal_before)
            run([str(go), 'mod', 'edit', '-replace=github.com/tidwall/wal=../wal'], frozen/'telegraf', 'link', 30)
            frozen_hashes = manifest(frozen)
            source_archive = evidence.with_name(evidence.name+'.source.tar.gz')
            archive(frozen, frozen_hashes, source_archive)
            record.update(source_sha256=frozen_hashes, source_archive_sha256=sha(source_archive))
            run([str(go), 'test', '-p=1', '-race', '-json', '-count=1', '-timeout=5m', '-tags='+','.join(TAGS),
                 '-run=^TestDiskBuffer', './models'], frozen/'telegraf', 'models', 900)
            record['model_tests'] = model_results(evidence.with_name(evidence.name+'.models.log'))
            binary = evidence.with_name(evidence.name+'.telegraf')
            run([str(go), 'build', '-p=1', '-buildvcs=false', '-trimpath', '-tags='+','.join(TAGS),
                 '-ldflags=-w -s -X github.com/influxdata/telegraf/internal.Version=1.40.3 '
                 '-X github.com/influxdata/telegraf/internal.Branch=noc-wal-candidate '
                 '-X github.com/influxdata/telegraf/internal.Commit='+wal_before['wal.go'][:12],
                 '-o', str(binary), './cmd/telegraf'], frozen/'telegraf', 'build', 1800)
            run([str(binary), 'version'], frozen/'telegraf', 'version', 10)
            run([str(binary), 'plugins'], frozen/'telegraf', 'plugins', 10)
            plugins = {line for line in evidence.with_name(evidence.name+'.plugins.log').read_text().splitlines()
                       if line.startswith(('inputs.', 'outputs.', 'parsers.', 'serializers.'))}
            if not set(TAGS[1:]).issubset(plugins):
                raise ValueError('candidate is missing a declared collector plugin')
            record['registered_plugins'] = sorted(plugins)
            run([str(go), 'version', '-m', str(binary)], frozen/'telegraf', 'build-info', 10)
            info = evidence.with_name(evidence.name+'.build-info.log').read_text()
            if '\t=>\t../wal\t(devel)' not in info:
                raise ValueError('built executable is not linked to frozen WAL candidate')
            if manifest(frozen) != frozen_hashes or manifest(wal) != wal_before:
                raise ValueError('source changed during candidate build')
            binary.chmod(0o755)
            record.update(status='candidate_built', binary_sha256=sha(binary), binary=str(binary),
                          source_unchanged=True, runner_exit_code=0)
    except (Exception, KeyboardInterrupt) as error:
        record['failure'] = str(error) or 'candidate build interrupted'
    finally:
        if process is not None and process.poll() is None:
            os.killpg(process.pid, signal.SIGKILL)
            process.wait(timeout=10)
        record['cleanup_complete'] = process is None or process.poll() is not None
        with evidence.open('x') as stream:
            json.dump(record, stream, indent=2)
            stream.write('\n')
    print(record['status']+': '+str(evidence))
    return record['runner_exit_code']


if __name__ == '__main__':
    raise SystemExit(main())
