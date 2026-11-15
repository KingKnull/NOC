#!/usr/bin/env python3
"""Qualify coordinated real SQL/VM/VL/journal/key recovery in new private targets.

Requires --run, PostgreSQL17, Go1.26.10, Telegraf1.40.3, GnuPG and cached
VictoriaMetrics/vmbackup/vmrestore1.154.0 and VictoriaLogs1.54.0 images. Source
is frozen before execution. No operational DB, store, process or Sentinel is
selected; cleanup stops owned resources before removing temporary directories.
"""
import argparse
import contextlib
import importlib.util
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('freeze', ROOT / 'scripts/run-collector-commit-lab.py')
FREEZE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(FREEZE)
SPEC = importlib.util.spec_from_file_location('identity_lab', ROOT / 'scripts/run-oidc-installed-lab.py')
COMMON = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(COMMON)
PINNED_IMAGES = {
    'vm': 'sha256:4bd592341587d669b7f57d54bbb82bd21ac8675f4e24234b7703a7c0f85197d8',
    'vl': 'sha256:ee4e820cac3721f5f5d91641b950c22439593adc4224f9655e5333d5a84c1dfe',
    'backup': 'sha256:1baff6093dd7090a3f966a1df51bc65e3ffe8f3a241c9bdc6399a080484a1121',
    'restore': 'sha256:6a3bd9ac34977a922d42e638a42c48ccee8347ce6e948479bbb7198f46108763',
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--evidence', required=True, type=Path)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0:
        parser.error('--run and an ordinary non-root user required')
    evidence = args.evidence.resolve()
    if evidence.exists():
        parser.error('choose a fresh evidence directory')
    evidence.mkdir(parents=True, mode=0o700)
    prior = os.umask(0o077)
    profile = {'format': 'multistore-recovery-lab-v1', 'production_ready': False,
               'commands': [], 'cleanup_complete': False, 'runner_exit_code': None}
    processes, logs, containers = [], [], {}
    cleanup_errors = []
    code = 1

    def run(label, argv, env=None, cwd=None, timeout=60):
        path = evidence / (label + '.log')
        record = {'label': label, 'argv': argv, 'exit_code': None, 'timed_out': False}
        profile['commands'].append(record)
        try:
            with path.open('xb') as output:
                result = subprocess.run(argv, env=env, cwd=cwd, stdout=output, stderr=subprocess.STDOUT, timeout=timeout)
            record['exit_code'] = result.returncode
            if result.returncode:
                raise RuntimeError(label + ' failed; inspect private output')
            return path.read_text().strip()
        except subprocess.TimeoutExpired:
            record['timed_out'] = True
            raise

    def cleanup():
        try:
            present = set(subprocess.check_output(['docker', 'ps', '-a', '--format', '{{.Names}}'], text=True, timeout=15).splitlines())
        except (OSError, subprocess.SubprocessError):
            cleanup_errors.append('owned container inventory unavailable; private directories retained')
            present = set(containers.values())
        for key, name in list(containers.items()):
            if name in present:
                try:
                    run('runtime-' + name, ['docker', 'logs', name], timeout=15)
                except (OSError, RuntimeError, subprocess.TimeoutExpired):
                    cleanup_errors.append('owned runtime output capture failed: ' + name)
                try:
                    run('cleanup-' + name, ['docker', 'rm', '--force', name], timeout=20)
                except (OSError, RuntimeError, subprocess.TimeoutExpired):
                    cleanup_errors.append('owned container cleanup failed: ' + name)
                    continue
            containers.pop(key, None)
        for process in processes:
            if process.poll() is None:
                process.terminate()
            try:
                process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                process.kill(); process.wait(timeout=10)
                cleanup_errors.append('owned PostgreSQL required forced termination')
        processes.clear()
        for output in logs:
            output.close()
        logs.clear()

    def interrupt(signum, frame):
        raise KeyboardInterrupt
    signal.signal(signal.SIGINT, interrupt)
    signal.signal(signal.SIGTERM, interrupt)
    try:
        images = {}
        for component, reference in {'vm': 'victoriametrics/victoria-metrics:v1.154.0',
                                     'vl': 'victoriametrics/victoria-logs:v1.54.0',
                                     'backup': 'victoriametrics/vmbackup:v1.154.0',
                                     'restore': 'victoriametrics/vmrestore:v1.154.0'}.items():
            images[component] = run(component + '-image', ['docker', 'image', 'inspect', reference, '--format', '{{.Id}}'])
        if images != PINNED_IMAGES:
            raise RuntimeError('cached store/tool images differ from the reviewed immutable profile')
        profile['images'] = images
        with contextlib.ExitStack() as stack:
            folder = Path(tempfile.mkdtemp(prefix='noc-multistore-', dir='/var/tmp'))
            def remove_owned_directory():
                if cleanup_errors or containers or any(p.poll() is None for p in processes):
                    profile['retained_private_directory'] = str(folder)
                else:
                    shutil.rmtree(folder)
            stack.callback(remove_owned_directory)
            stack.callback(cleanup)
            frozen = folder / 'source'
            manifest = FREEZE.freeze(ROOT, frozen)
            COMMON.private_json(evidence / 'source-manifest.json', manifest)
            FREEZE.archive(frozen, manifest, evidence / 'source.tar.gz')
            environment = {**os.environ, 'TMPDIR': '/var/tmp', 'GOTOOLCHAIN': 'local', 'GOTELEMETRY': 'off'}
            environment.setdefault('GOCACHE', str(ROOT / '.cache/go-build'))
            environment.setdefault('GOTMPDIR', str(ROOT / '.cache/roadmap-recovery-tmp'))
            go = '/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go'
            run('frozen-compilation', [go, 'test', './internal/platform', '-run', '^$', '-count=1', '-json'],
                env=environment, cwd=frozen / 'backend', timeout=120)
            pg_bin = '/usr/lib/postgresql/17/bin'
            urls = {}
            pg_ports = set()
            for label in ('source', 'target'):
                password = secrets.token_hex(32)
                secret = folder / ('pg-' + label + '.secret'); secret.write_text(password + '\n')
                data = folder / ('pg-' + label)
                port = COMMON.port()
                if port in pg_ports:
                    raise RuntimeError('random PostgreSQL ports collided; retry with fresh evidence')
                pg_ports.add(port)
                run('postgres-' + label + '-init', [pg_bin + '/initdb', '-D', str(data), '-U', 'noc_restore_lab',
                     '--auth=scram-sha-256', '--pwfile=' + str(secret), '--no-locale'])
                output = (evidence / ('postgres-' + label + '-runtime.log')).open('xb'); logs.append(output)
                process = subprocess.Popen([pg_bin + '/postgres', '-D', str(data), '-h', '127.0.0.1', '-p', str(port), '-k', ''], stdout=output, stderr=output)
                processes.append(process)
                deadline = time.monotonic() + 30
                while subprocess.run([pg_bin + '/pg_isready', '-h', '127.0.0.1', '-p', str(port), '-U', 'noc_restore_lab'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode:
                    if process.poll() is not None or time.monotonic() > deadline:
                        raise RuntimeError('private PostgreSQL failed readiness')
                    time.sleep(0.2)
                run('postgres-' + label + '-database', [pg_bin + '/createdb', '-h', '127.0.0.1', '-p', str(port), '-U', 'noc_restore_lab', 'noc_acceptance_lab'], env={**environment, 'PGPASSWORD': password})
                urls[label] = f'postgres://noc_restore_lab:{password}@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5'
            suffix = secrets.token_hex(8)
            containers.update({key: 'noc-multistore-' + suffix + '-' + key.replace('_', '-')
                               for key in ('vm_source', 'vl_source', 'vm_target', 'vl_target', 'vl_incomplete', 'backup', 'restore')})
            ports = {key: COMMON.port() for key in ('vm_source', 'vl_source', 'vm_target', 'vl_target', 'vl_incomplete')}
            if len(set(ports.values())) != len(ports) or pg_ports.intersection(ports.values()):
                raise RuntimeError('random store ports collided; retry with fresh evidence')
            passwords = {component: secrets.token_hex(32) for component in ('vm', 'vl')}
            for component, value in passwords.items():
                (folder / (component + '.secret')).write_text(value + '\n')
            settings = {'directory': str(folder), 'evidence': str(evidence), 'images': images,
                        'containers': dict(containers), 'ports': ports, 'passwords': passwords,
                        'origins': {name: 'http://127.0.0.1:' + str(port) for name, port in ports.items()}}
            settings_path = folder / 'settings.json'; settings_path.write_text(json.dumps(settings))
            helper = frozen / 'scripts/multistore-lab-tools.py'
            run('store-source-start', ['python3', str(helper), '--settings', str(settings_path), '--action', 'start-source'], timeout=100)
            environment.update(NOC_TEST_MULTISTORE='disposable-lab', NOC_TEST_ADMIN_URL=urls['source'],
                               NOC_TEST_RESTORE_ADMIN_URL=urls['target'], NOC_MULTISTORE_SETTINGS=str(settings_path),
                               NOC_MULTISTORE_EVIDENCE=str(evidence), NOC_PG_BIN=pg_bin, NOC_TEST_GPG='1')
            run('installed-race', [go, 'test', '-race', './internal/platform', '-run', '^TestMultistoreRecoveryInstalledSQLMetricsLogsOriginalsKeysAndCurrentAuthority$',
                                  '-count=1', '-json', '-timeout=10m'], env=environment, cwd=frozen / 'backend', timeout=620)
            events = [json.loads(line) for line in (evidence / 'installed-race.log').read_text().splitlines() if line.startswith('{')]
            test = 'TestMultistoreRecoveryInstalledSQLMetricsLogsOriginalsKeysAndCurrentAuthority'
            if any(row['Action'] in {'fail', 'skip'} for row in events) or not any(row['Action'] == 'pass' and row.get('Test') == test for row in events):
                raise RuntimeError('required complete installed test did not pass without skips')
            profile['required_test'] = test
            run('frozen-platform-vet', [go, 'vet', './internal/platform'], env=environment, cwd=frozen / 'backend', timeout=120)
            profile['source_unchanged'] = all(FREEZE.digest(frozen / name) == value for name, value in manifest.items())
            profile['worktree_deltas'] = [name for name, value in manifest.items() if not (ROOT / name).exists() or FREEZE.digest(ROOT / name) != value]
            if not profile['source_unchanged']:
                raise RuntimeError('frozen source changed during qualification')
            code = 0
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired, KeyboardInterrupt) as error:
        profile['failure'] = str(error)
        print('Multi-store qualification incomplete: ' + type(error).__name__)
    finally:
        cleanup()
        profile['cleanup_errors'] = cleanup_errors
        profile['cleanup_complete'] = not cleanup_errors
        if cleanup_errors:
            code = 1
        profile['runner_exit_code'] = code
        profile['artifacts'] = {str(path.relative_to(evidence)): {'sha256': FREEZE.digest(path), 'bytes': path.stat().st_size}
                                for path in sorted(evidence.rglob('*')) if path.is_file() and path != evidence / 'lab.json'}
        COMMON.private_json(evidence / 'lab.json', profile)
        os.umask(prior)
    print('Multi-store qualification: ' + ('PASSED' if code == 0 else 'FAILED') + '; owned cleanup=' + str(profile['cleanup_complete']))
    return code


if __name__ == '__main__':
    raise SystemExit(main())
