#!/usr/bin/env python3
"""Run collector acceptance in private temporary PostgreSQL/VM services.

Only --run creates services. Uses a cached image without pulling, random
loopback ports, private secrets and a uniquely named disposable container.
No installed collector, application database or deployment is modified.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('monitoring_loop', ROOT / 'scripts/qualify-monitoring-loop.py')
LOOP = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(LOOP)


def port():
    with socket.socket() as listener:
        listener.bind(('127.0.0.1', 0))
        return listener.getsockname()[1]


def checked(command, *, env=None, timeout=30):
    result = subprocess.run(command, env=env, capture_output=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError('lab operation failed: ' + Path(command[0]).name)
    return result.stdout.decode().strip()


def wait_ready(check, process=None):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process is not None and process.poll() is not None:
            raise RuntimeError('temporary PostgreSQL exited during startup')
        if check():
            return
        time.sleep(0.2)
    raise RuntimeError('temporary component readiness deadline exceeded')


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--race', action='store_true')
    parser.add_argument('--scenario', choices=('monitoring-loop', 'linux-reliability', 'commit-recovery'), default='monitoring-loop')
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--vm-image', default='victoriametrics/victoria-metrics:v1.154.0')
    args = parser.parse_args(argv)
    if args.evidence.exists():
        parser.error('evidence exists; choose a new path')
    if not args.run:
        parser.error('--run is required to create disposable services')
    if os.geteuid() == 0:
        parser.error('run as an ordinary user; PostgreSQL must not run as root')
    pg_bin = Path(os.environ.get('NOC_PG_BIN', '/usr/lib/postgresql/17/bin'))
    if not all((pg_bin / name).is_file() for name in ('initdb', 'postgres', 'pg_ctl', 'createdb', 'pg_isready')):
        parser.error('PostgreSQL 17 executables unavailable')
    if shutil.which('docker') is None:
        parser.error('Docker unavailable')
    # Resolve once to the cached immutable image ID; never fetch another image.
    try:
        image = checked(['docker', 'image', 'inspect', args.vm_image, '--format', '{{.Id}}'])
    except (RuntimeError, OSError, subprocess.TimeoutExpired):
        parser.error('cached image inspection unavailable; Docker access is required')
    if not image.startswith('sha256:') or len(image) != 71:
        parser.error('cached image identity unavailable')
    evidence = args.evidence.resolve()
    launcher_sources = {str(Path(__file__).relative_to(ROOT)): LOOP.file_digest(Path(__file__))}
    environment = dict(os.environ)
    environment.setdefault('NOC_GO', '/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go')
    environment.setdefault('GOCACHE', '/tmp/noc-collector-lab-go-cache')
    container = 'noc-collector-lab-' + secrets.token_hex(8)
    postgres = None
    launched_container = False
    code = 1
    cleanup_errors = []
    profile = {'format': 'collector-lab-profile-v1', 'scenario': args.scenario,
               'vm_image_id': image, 'production_ready': False,
               'launcher_source_sha256': launcher_sources,
               'cleanup_complete': False}
    previous_umask = os.umask(0o077)
    try:
        with tempfile.TemporaryDirectory(prefix='noc-collector-lab-') as directory:
            folder = Path(directory)
            pg_secret, vm_secret = folder / 'postgres.secret', folder / 'telemetry.secret'
            for path in (pg_secret, vm_secret):
                path.write_text(secrets.token_hex(32) + '\n')
                path.chmod(0o600)
            pg_port, vm_port = port(), port()
            while vm_port == pg_port:
                vm_port = port()
            data, sock = folder / 'postgres', folder / 'socket'
            sock.mkdir(mode=0o700)
            checked([str(pg_bin / 'initdb'), '-D', str(data), '-U', 'noc_lab_admin',
                     '--auth=scram-sha-256', '--pwfile=' + str(pg_secret), '--no-locale'])
            log = (folder / 'postgres.log').open('wb')
            try:
                postgres = subprocess.Popen([str(pg_bin / 'postgres'), '-D', str(data),
                        '-h', '127.0.0.1', '-p', str(pg_port), '-k', str(sock)],
                        stdout=log, stderr=log)
                launched_container = True  # Also clean up after ambiguous run results.
                checked(['docker', 'run', '--detach', '--pull=never', '--name', container,
                         '--read-only', '--cpus=1', '--memory=384m', '--pids-limit=128',
                         '--tmpfs', '/storage:size=128m',
                         '--publish', f'127.0.0.1:{vm_port}:8428',
                         '--mount', f'type=bind,src={vm_secret},dst=/run/secrets/telemetry,readonly',
                         image, '-storageDataPath=/storage', '-retentionPeriod=1d',
                         '-dedup.minScrapeInterval=1ms', '-memory.allowedBytes=67108864',
                         '-httpAuth.username=noc', '-httpAuth.password=file:///run/secrets/telemetry'])
                pg_env = {**environment, 'PGPASSWORD': pg_secret.read_text().strip()}
                wait_ready(lambda: subprocess.run([str(pg_bin / 'pg_isready'), '-h', '127.0.0.1',
                    '-p', str(pg_port), '-U', 'noc_lab_admin'], stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL, timeout=3).returncode == 0, postgres)
                checked([str(pg_bin / 'createdb'), '-h', '127.0.0.1', '-p', str(pg_port),
                         '-U', 'noc_lab_admin', 'noc_acceptance_lab'], env=pg_env)
                # Readiness uses private secret-bearing headers only in-process.
                import urllib.request
                import base64
                credential = base64.b64encode(('noc:' + vm_secret.read_text().strip()).encode()).decode()
                vm_url = f'http://127.0.0.1:{vm_port}'
                def vm_ready():
                    request = urllib.request.Request(vm_url + '/metrics', headers={'Authorization': 'Basic ' + credential})
                    try:
                        with urllib.request.urlopen(request, timeout=2) as response:
                            return b'vm_app_version{' in response.read(4 << 20)
                    except OSError:
                        return False
                wait_ready(vm_ready, postgres)
                environment.update(NOC_TEST_MONITORING_LOOP='disposable-lab',
                    NOC_TEST_ADMIN_URL=f'postgres://noc_lab_admin@127.0.0.1:{pg_port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5',
                    NOC_TEST_MONITORING_TELEMETRY_URL=vm_url,
                    NOC_LAB_POSTGRES_PASSWORD_FILE=str(pg_secret),
                    NOC_LAB_TELEMETRY_PASSWORD_FILE=str(vm_secret))
                script = {'monitoring-loop': 'qualify-monitoring-loop.py',
                          'linux-reliability': 'qualify-linux-collector.py',
                          'commit-recovery': 'qualify-collector-commit.py'}[args.scenario]
                command = [sys.executable, str(ROOT / 'scripts' / script), '--run', '--evidence', str(evidence)]
                if args.race:
                    command.append('--race')
                result = subprocess.run(command, env=environment)
                code = result.returncode
            finally:
                if launched_container:
                    try:
                        checked(['docker', 'rm', '--force', container], timeout=15)
                    except (RuntimeError, subprocess.TimeoutExpired):
                        cleanup_errors.append('temporary container cleanup failed')
                if postgres is not None:
                    if postgres.poll() is None:
                        try:
                            checked([str(pg_bin / 'pg_ctl'), '-D', str(data), '-m', 'fast', '-w', '-t', '10', 'stop'], timeout=15)
                        except (RuntimeError, subprocess.TimeoutExpired):
                            postgres.kill()
                            cleanup_errors.append('temporary PostgreSQL required forced termination')
                    postgres.wait(timeout=10)
                log.close()
    except (OSError, RuntimeError, subprocess.TimeoutExpired, KeyboardInterrupt) as error:
        print('Disposable lab failed: ' + str(error), file=sys.stderr)
        code = 1
    finally:
        os.umask(previous_umask)
    profile['cleanup_complete'] = not cleanup_errors
    profile['cleanup_errors'] = cleanup_errors
    profile['runner_exit_code'] = code
    profile['launcher_source_unchanged'] = launcher_sources[str(Path(__file__).relative_to(ROOT))] == LOOP.file_digest(Path(__file__))
    if not profile['launcher_source_unchanged']:
        cleanup_errors.append('lab launcher source changed during execution')
    profile_path = evidence.with_name(evidence.name + '.lab.json')
    profile_path.parent.mkdir(parents=True, exist_ok=True)
    with open(profile_path, 'x', opener=lambda path, flags: os.open(path, flags, 0o600)) as stream:
        json.dump(profile, stream, indent=2)
        stream.write('\n')
    return 1 if cleanup_errors else code


if __name__ == '__main__':
    raise SystemExit(main())
