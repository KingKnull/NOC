#!/usr/bin/env python3
"""Freeze source and verify native neighbors in an owned packet/PostgreSQL lab.

Synthetic Ethernet and fixture identities qualify component integration only.
The runner never captures a shared host interface or changes an operational DB.
"""
import argparse
from contextlib import contextmanager
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import subprocess
import tarfile
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]


def native_acceptance(listing, output):
    """Require every listed top-level native test, not merely one pass line."""
    expected = [line for line in listing.splitlines()
                if re.fullmatch(r'TestNative[A-Za-z0-9_]+', line)]
    actual = re.findall(r'^--- PASS: (TestNative[A-Za-z0-9_]+) \(', output, re.M)
    if (not expected or len(expected) != len(set(expected))
            or len(actual) != len(set(actual)) or set(actual) != set(expected)
            or '--- SKIP:' in output or '--- FAIL:' in output
            or not re.search(r'^PASS\s*$', output, re.M)):
        raise RuntimeError('native acceptance missing, failed, skipped or duplicated')
    return sorted(actual)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def sources():
    paths = [ROOT / 'backend/go.mod', ROOT / 'backend/go.sum', ROOT / 'Makefile',
             ROOT / 'Dockerfile', Path(__file__).resolve()]
    paths += list((ROOT / 'backend').rglob('*.go'))
    paths += list((ROOT / 'backend/db').rglob('*.sql'))
    return sorted(set(paths))


def freeze(target, archive):
    files = sources()
    before = {str(p.relative_to(ROOT)): sha(p) for p in files}
    for path in files:
        if path.is_symlink():
            raise ValueError('source symlink is not accepted')
        copy = target / path.relative_to(ROOT)
        copy.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(path, copy)
        copy.chmod(0o444)
    if before != {str(p.relative_to(ROOT)): sha(p) for p in sources()}:
        raise ValueError('source changed during freeze')
    if before != {name: sha(target / name) for name in before}:
        raise ValueError('frozen bytes differ')
    with archive.open('xb') as output:
        with gzip.GzipFile(filename='', mode='wb', fileobj=output, mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode='w') as bundle:
                for name in sorted(before):
                    p = target / name
                    info = tarfile.TarInfo(name)
                    info.size, info.mode = p.stat().st_size, 0o444
                    info.uid = info.gid = info.mtime = 0
                    with p.open('rb') as stream:
                        bundle.addfile(info, stream)
    return before


@contextmanager
def owned_scratch(record):
    directory = tempfile.mkdtemp(prefix='noc-neighbor-lab-', dir='/var/tmp')
    try:
        yield directory
    finally:
        # Preserve an owned cluster when shutdown was not established. Removing
        # a still-running database directory would destroy diagnostic state.
        if record['cleanup_complete']:
            shutil.rmtree(directory)



def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--go', default=shutil.which('go'))
    parser.add_argument('--pg-bin', type=Path, default=Path('/usr/lib/postgresql/17/bin'))
    args = parser.parse_args()
    if not args.run or not args.go:
        parser.error('--run and an available Go toolchain are required')
    evidence = args.evidence.resolve()
    if evidence.exists():
        parser.error('choose a fresh evidence directory')
    evidence.mkdir(parents=True, mode=0o700)
    record = {'format': 'native-neighbor-local-lab-v1', 'production_ready': False,
              'device_qualification': False, 'commands': [], 'status': 'FAILED',
              'cleanup_complete': False, 'source_sha256': {}, 'artifact_sha256': {}}
    processes = []
    pg_started = False
    code = 1

    def interrupted(signum, frame):
        raise KeyboardInterrupt

    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, interrupted)

    with owned_scratch(record) as temp:
        scratch = Path(temp)
        scratch.chmod(0o700)
        frozen = scratch / 'source'
        frozen.mkdir(mode=0o700)
        data = scratch / 'postgres'
        env = {**os.environ, 'TMPDIR': str(scratch), 'GOTMPDIR': str(scratch),
               'PGCONNECT_TIMEOUT': '5'}

        def run(name, argv, *, runtime_env=None, cwd=None, timeout=300, inherited=()):
            log = evidence / (name + '.log')
            started = time.monotonic()
            item = {'name': name, 'argv': [str(x) for x in argv], 'exit_code': None}
            record['commands'].append(item)
            with log.open('xb') as output:
                child = subprocess.Popen(item['argv'], env=runtime_env or env,
                                         cwd=cwd, stdout=output, stderr=subprocess.STDOUT,
                                         start_new_session=True, pass_fds=inherited)
                processes.append(child)
                try:
                    item['exit_code'] = child.wait(timeout=timeout)
                finally:
                    if child.poll() is None:
                        os.killpg(child.pid, signal.SIGTERM)
                        try:
                            child.wait(timeout=10)
                        except subprocess.TimeoutExpired:
                            os.killpg(child.pid, signal.SIGKILL)
                            child.wait(timeout=10)
                    item['elapsed_seconds'] = round(time.monotonic() - started, 3)
            if item['exit_code'] != 0:
                raise RuntimeError('command failed: ' + name)

        try:
            record['source_sha256'] = freeze(frozen, evidence / 'source.tar.gz')
            run('toolchain', [args.go, 'version'])
            run('component-races', [args.go, 'test', '-race', '-json', '-count=1',
                                   './internal/neighborcapture', './internal/neighbordelivery',
                                   './cmd/noc-neighbor-capture'], cwd=frozen / 'backend')
            run('native-test-build', [args.go, 'test', '-race', '-c', '-o',
                                     scratch / 'capture.test', './internal/neighborcapture'],
                cwd=frozen / 'backend')
            run('native-test-list', [scratch / 'capture.test', '-test.list=^TestNative'])
            # veth is created only inside this fresh, unprivileged user/network
            # namespace. The native test sends explicitly synthetic fixture frames.
            namespace = ('set -eu\n'
                         'ip link add ncapture0 type veth peer name npeer0\n'
                         'ip link set ncapture0 up\n'
                         'ip link set npeer0 up\n'
                         'export NOC_TEST_NEIGHBOR_INTERFACE=ncapture0\n'
                         'export NOC_TEST_NEIGHBOR_PEER=npeer0\n'
                         'exec "$1" -test.v -test.run=TestNative -test.count=1\n')
            # Inspect the caller's real baseline namespace through a pinned FD.
            # /proc/1 belongs to another user and may be unreadable; no string
            # assertion or weakened namespace comparison substitutes for this FD.
            baseline = os.open('/proc/self/ns/net', os.O_RDONLY | os.O_CLOEXEC)
            try:
                metadata = os.fstat(baseline)
                record['baseline_netns'] = {'device': metadata.st_dev, 'inode': metadata.st_ino}
                nativeenv = {**env, 'NOC_TEST_NEIGHBOR_PARENT_NETNS_FD': str(baseline)}
                run('native-packet-socket', ['unshare', '--user', '--map-root-user', '--net',
                                            'sh', '-c', namespace, 'native-test', scratch / 'capture.test'],
                    runtime_env=nativeenv, inherited=(baseline,))
            finally:
                os.close(baseline)
            password = os.urandom(24).hex()
            pwfile = scratch / 'postgres-password'
            pwfile.write_text(password + '\n')
            pwfile.chmod(0o600)
            run('postgres-version', [args.pg_bin / 'postgres', '--version'])
            run('postgres-init', [args.pg_bin / 'initdb', '-D', data, '-U', 'noc_neighbor_lab',
                                  '--auth=scram-sha-256', '--pwfile', pwfile, '--encoding=UTF8',
                                  '--locale=C'])
            with socket.socket() as reserve:
                reserve.bind(('127.0.0.1', 0))
                port = reserve.getsockname()[1]
            with (data / 'postgresql.conf').open('a') as config:
                config.write(f"\nlisten_addresses='127.0.0.1'\nport={port}\n"
                             f"unix_socket_directories='{scratch}'\nfsync=on\n")
            run('postgres-start', [args.pg_bin / 'pg_ctl', '-D', data, '-l',
                                   scratch / 'postgres.log', '-w', '-t', '20', 'start'])
            pg_started = True
            pgenv = {**env, 'PGPASSWORD': password}
            run('postgres-lab-database', [args.pg_bin / 'createdb', '-h', '127.0.0.1',
                                         '-p', str(port), '-U', 'noc_neighbor_lab',
                                         'noc_acceptance_lab'], runtime_env=pgenv)
            liveenv = {**env, 'NOC_TEST_NEIGHBOR_DELIVERY': 'disposable-lab',
                       'NOC_TEST_ADMIN_URL': f'postgres://noc_neighbor_lab:{password}@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5'}
            run('actual-api-database-races', [args.go, 'test', '-race', '-json', '-count=1',
                                            '-run', '^TestNativeNeighborDelivery', './internal/platform'],
                runtime_env=liveenv, cwd=frozen / 'backend', timeout=300)
            run('scope-vet', [args.go, 'vet', './internal/neighborcapture',
                             './internal/neighbordelivery', './cmd/noc-neighbor-capture',
                             './internal/platform'], cwd=frozen / 'backend')
            run('cli-build', [args.go, 'build', '-buildvcs=false', '-trimpath', '-o',
                             scratch / 'noc-neighbor-capture', './cmd/noc-neighbor-capture'],
                cwd=frozen / 'backend')
            record['frozen_unchanged'] = record['source_sha256'] == {
                name: sha(frozen / name) for name in record['source_sha256']}
            if not record['frozen_unchanged']:
                raise RuntimeError('frozen sources changed')
            # Success must include actual named native/DB tests, without skips.
            native = (evidence / 'native-packet-socket.log').read_text()
            live = [json.loads(line) for line in (evidence / 'actual-api-database-races.log').read_text().splitlines()
                    if line.startswith('{')]
            passes = [event.get('Test') for event in live if event.get('Action') == 'pass' and event.get('Test')]
            skips = [event.get('Test') for event in live if event.get('Action') == 'skip']
            record['native_passes'] = native_acceptance(
                (evidence / 'native-test-list.log').read_text(), native)
            if not passes or skips:
                raise RuntimeError('native or installed acceptance absent/skipped')
            record['installed_passes'], record['installed_skips'] = passes, skips
            record['status'], code = 'PASSED', 0
        except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired, KeyboardInterrupt) as failure:
            record['failure'] = str(failure)
        finally:
            if pg_started or (data / 'postmaster.pid').exists():
                try:
                    run('postgres-stop', [args.pg_bin / 'pg_ctl', '-D', data,
                                          '-m', 'fast', '-w', '-t', '20', 'stop'], timeout=30)
                except (OSError, RuntimeError, subprocess.TimeoutExpired):
                    record['cleanup_failure'] = 'owned PostgreSQL did not stop'
                    code = 1
            for child in processes:
                if child.poll() is None:
                    os.killpg(child.pid, signal.SIGKILL)
                    child.wait(timeout=10)
            record['cleanup_complete'] = (not (data / 'postmaster.pid').exists()
                                           and all(p.poll() is not None for p in processes))
            if not record['cleanup_complete']:
                record['status'], code = 'FAILED', 1
                record['retained_private_scratch'] = str(scratch)
            current = {str(p.relative_to(ROOT)): sha(p) for p in sources()}
            record['current_source_deltas'] = sorted(name for name in set(current) | set(record['source_sha256'])
                                                     if current.get(name) != record['source_sha256'].get(name))
            record['artifact_sha256'] = {p.name: sha(p) for p in evidence.iterdir() if p.is_file()}
            record['runner_exit_code'] = code
            (evidence / 'lab.json').write_text(json.dumps(record, indent=2) + '\n')
    return code


if __name__ == '__main__':
    raise SystemExit(main())
