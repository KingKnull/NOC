#!/usr/bin/env python3
"""Freeze recovery packages and qualify actual PG17 physical/WAL target recovery.

Creates only new /var/tmp/noc-pitr-* data directories and loopback services.
Requires --run, an ordinary user, Go1.26.10, PostgreSQL17.11 and GnuPG2.4.
No operational application/Sentinel process or state is selected. Optional CLI
qualification compiles the existing nocctl and its read-only frozen dependencies.
This SQL-only qualification does not authorize operational recovery or release.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
PG = '/usr/lib/postgresql/17/bin'
GO = '/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go'
TEST = 'TestPhysicalWALLiveEncryptedBaseTimeNameTargetsCorruptionAndQuarantine'
SPEC = importlib.util.spec_from_file_location('freeze', ROOT / 'scripts/run-collector-commit-lab.py')
FREEZE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(FREEZE)


def sources(root, cli=False):
    files = [root / 'backend/go.mod', root / 'backend/go.sum', root / 'scripts/run-collector-commit-lab.py',
             root / 'scripts/run-pitr-recovery-lab.py', root / 'scripts/pitr-lab-files.py']
    for package in ('db', 'internal/dbschema', 'internal/evidence', 'internal/recovery'):
        files += list((root / 'backend' / package).rglob('*.go'))
    files += list((root / 'backend/db').rglob('*.sql'))
    if cli:
        for package in ('internal', 'cmd/nocctl'):
            files += list((root / 'backend' / package).rglob('*.go'))
    return sorted(set(files))


def port():
    with socket.socket() as listener:
        listener.bind(('127.0.0.1', 0))
        return listener.getsockname()[1]


def save(path, value):
    with open(path, 'x', opener=lambda name, flags: os.open(name, flags, 0o600)) as out:
        json.dump(value, out, indent=2); out.write('\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--proofs', action='store_true', help='Also qualify signed physical reference/inspection against separate clones')
    parser.add_argument('--cli', action='store_true', help='With --proofs, exercise the built nocctl against actual private clones')
    parser.add_argument('--base', action='store_true', help='Capture the actual physical base through the product capture/publication library')
    parser.add_argument('--archive', action='store_true', help='With --base, use product encrypted archive publication and verified extraction')
    parser.add_argument('--quarantine', action='store_true', help='With --proofs --base --archive, qualify publication/current-checkpoint-bound quarantine and actual gate-wait races')
    parser.add_argument('--reconcile', action='store_true', help='With --quarantine --cli, qualify complete physical workspace access/evidence commits and partial failure/retry')
    parser.add_argument('--review', action='store_true', help='With --reconcile, execute fresh original/reference review, independent signing and live tamper/refusal/resume')
    parser.add_argument('--pg-version', choices=('17.11', '17.12'), default='17.11', help='Explicit reviewed PostgreSQL patch profile; results qualify only this version')
    parser.add_argument('--evidence', required=True, type=Path)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0:
        parser.error('--run and an ordinary non-root user required')
    if args.cli and not args.proofs:
        parser.error('--cli requires --proofs')
    if args.archive and not args.base:
        parser.error('--archive requires --base')
    if args.quarantine and not (args.proofs and args.base and args.archive):
        parser.error('--quarantine requires --proofs --base --archive')
    if args.reconcile and not (args.quarantine and args.cli):
        parser.error('--reconcile requires --quarantine --cli')
    if args.review and not args.reconcile:
        parser.error('--review requires --reconcile')
    evidence = args.evidence.resolve()
    if evidence.exists():
        parser.error('choose a new evidence directory')
    evidence.mkdir(parents=True, mode=0o700)
    old = os.umask(0o077)
    profile = {'format': 'physical-wal-recovery-lab-v1', 'production_release': False,
               'physical_proofs': args.proofs,
               'physical_cli': args.cli,
               'physical_base_capture': args.base,
               'physical_archive_publication': args.archive,
               'physical_quarantine_admission': args.quarantine,
               'physical_current_reconciliation': args.reconcile,
               'physical_original_review': args.review,
               'postgresql_profile': args.pg_version,
               'commands': [], 'cleanup_complete': False, 'runner_exit_code': None}
    folder, source, output = None, None, None
    cleanup_errors = []
    code = 1

    def run(label, argv, env=None, cwd=None, timeout=60):
        record = {'label': label, 'argv': argv, 'exit_code': None, 'timed_out': False}
        profile['commands'].append(record)
        path = evidence / (label + '.log')
        try:
            with path.open('xb') as out:
                result = subprocess.run(argv, env=env, cwd=cwd, stdout=out, stderr=subprocess.STDOUT, timeout=timeout)
            record['exit_code'] = result.returncode
            if result.returncode:
                raise RuntimeError(label + ' failed; inspect private output')
            return path.read_text().strip()
        except subprocess.TimeoutExpired:
            record['timed_out'] = True
            raise

    def interrupted(signum, frame):
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, interrupted)
    signal.signal(signal.SIGINT, interrupted)
    try:
        for label, binary in [('postgres', PG + '/postgres'), ('basebackup', PG + '/pg_basebackup'),
                              ('verifybackup', PG + '/pg_verifybackup'), ('gpg', '/usr/bin/gpg')]:
            version = run('tool-' + label, [binary, '--version'])
            profile.setdefault('tools', {})[label] = {'version': version.splitlines()[0], 'sha256': FREEZE.digest(Path(binary))}
            if label != 'gpg' and ('PostgreSQL) ' + args.pg_version) not in version:
                raise RuntimeError('explicit reviewed PostgreSQL' + args.pg_version + ' tool required')
        profile['tools']['go'] = {'version': run('tool-go', [GO, 'version']), 'sha256': FREEZE.digest(Path(GO))}
        folder = Path(tempfile.mkdtemp(prefix='noc-pitr-', dir='/var/tmp'))
        frozen = folder / 'source'
        FREEZE.source_files = lambda root: sources(root, cli=args.cli)
        manifest = FREEZE.freeze(ROOT, frozen)
        save(evidence / 'source-manifest.json', manifest)
        FREEZE.archive(frozen, manifest, evidence / 'source.tar.gz')
        env = {**os.environ, 'TMPDIR': '/var/tmp', 'GOTOOLCHAIN': 'local', 'GOTELEMETRY': 'off',
               'GOCACHE': str(ROOT / '.cache/go-build'), 'GOTMPDIR': str(ROOT / '.cache/roadmap-recovery-tmp')}
        run('frozen-compilation', [GO, 'test', './internal/recovery', '-run', '^$', '-count=1', '-json'],
            env=env, cwd=frozen / 'backend', timeout=120)
        if args.cli:
            cli = folder / 'nocctl'
            run('frozen-cli-build', [GO, 'build', '-race', '-o', str(cli), './cmd/nocctl'], env=env, cwd=frozen / 'backend', timeout=180)
            profile['tools']['nocctl'] = {'sha256': FREEZE.digest(cli), 'scope': 'frozen existing CLI, physical commands only'}
            run('frozen-cli-race', [GO, 'test', '-race', './cmd/nocctl', '-run', '^TestPhysicalCLI', '-count=1', '-json', '-timeout=2m'], env=env, cwd=frozen / 'backend', timeout=150)
            run('frozen-cli-vet', [GO, 'vet', './cmd/nocctl'], env=env, cwd=frozen / 'backend', timeout=120)
        labels = ['source', 'exclusive', 'inclusive', 'named', 'after_c', 'missing', 'corrupt', 'unreachable']
        if args.proofs:
            labels += [name + '_comparison' for name in ('exclusive', 'inclusive', 'named', 'after_c')]
            labels += ['manual']
        ports = {label: port() for label in labels}
        if len(set(ports.values())) != len(ports):
            raise RuntimeError('private ports collided; use fresh evidence')
        password = secrets.token_hex(32)
        secret = folder / 'pg.secret'; secret.write_text(password + '\n')
        data = folder / 'pg-source'
        (folder / 'wal-complete').mkdir(mode=0o700)
        (folder / 'targets').mkdir(mode=0o700)
        run('primary-init', [PG + '/initdb', '-D', str(data), '-U', 'noc_pitr_lab', '--auth=scram-sha-256',
            '--pwfile=' + str(secret), '--no-locale', '--data-checksums', '--wal-segsize=1'])
        helper = frozen / 'scripts/pitr-lab-files.py'
        archive_command = '/usr/bin/python3 ' + str(helper) + ' --root ' + str(folder) + " --action archive --source '%p' --name '%f'"
        with (data / 'postgresql.conf').open('a') as out:
            out.write("\narchive_mode=on\nwal_level=replica\ntrack_commit_timestamp=on\narchive_timeout='2s'\n")
            out.write("archive_command='" + archive_command.replace("'", "''") + "'\n")
            out.write("max_wal_size='64MB'\nmin_wal_size='16MB'\n")
        output = (evidence / 'primary-runtime.log').open('xb')
        source = subprocess.Popen([PG + '/postgres', '-D', str(data), '-h', '127.0.0.1', '-p', str(ports['source']), '-k', ''], stdout=output, stderr=output)
        deadline = time.monotonic() + 30
        while subprocess.run([PG + '/pg_isready', '-h', '127.0.0.1', '-p', str(ports['source'])], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode:
            if source.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError('owned source failed readiness')
            time.sleep(0.2)
        run('primary-admin-db', [PG + '/createdb', '-h', '127.0.0.1', '-p', str(ports['source']), '-U', 'noc_pitr_lab', 'noc_acceptance_lab'], env={**env, 'PGPASSWORD': password})
        custody = ROOT / '.local/recovery-lab-key-custody' / folder.name
        custody.mkdir(parents=True, mode=0o700)
        settings = {'root': str(folder), 'evidence': str(evidence), 'ports': ports, 'helper': str(helper), 'pg_bin': PG,
                    'custody_directory': str(custody), 'base_capture': args.base, 'archive_publication': args.archive,
                    'expected_postgresql_version': 170000 + int(args.pg_version.split('.')[1])}
        if args.cli:
            settings['cli'] = str(cli)
        profile['private_test_key_custody'] = str(custody)
        settings_path = folder / 'settings.json'; settings_path.write_text(json.dumps(settings))
        env.update(NOC_TEST_PITR='disposable-lab', NOC_PITR_SETTINGS=str(settings_path),
                   NOC_TEST_ADMIN_URL=f'postgres://noc_pitr_lab:{password}@127.0.0.1:{ports["source"]}/noc_acceptance_lab?sslmode=disable&connect_timeout=5')
        if args.proofs:
            env['NOC_TEST_PHYSICAL_PROOFS'] = 'disposable-lab'
        if args.quarantine:
            env['NOC_TEST_PHYSICAL_QUARANTINE'] = 'disposable-lab'
        if args.reconcile:
            env['NOC_TEST_PHYSICAL_RECONCILIATION'] = 'disposable-lab'
            if args.review:
                env['NOC_TEST_PHYSICAL_ORIGINAL_REVIEW'] = 'disposable-lab'
            run('installed-reconciliation-transactions', [GO, 'test', '-race', './internal/platform',
                '-run', '^TestRecoveryLivePGXQuarantineAccessRollbackAndRetry$', '-count=1', '-json', '-timeout=2m'],
                env=env, cwd=frozen / 'backend', timeout=150)
            events = [json.loads(line) for line in (evidence / 'installed-reconciliation-transactions.log').read_text().splitlines() if line.startswith('{')]
            if any(row['Action'] in ('fail', 'skip', 'build-fail') for row in events) or not any(row['Action'] == 'pass' and row.get('Test') == 'TestRecoveryLivePGXQuarantineAccessRollbackAndRetry' for row in events):
                raise RuntimeError('required actual reconciliation transaction test did not pass without skips')
        # The complete four-target quarantine fixture has a twelve-minute
        # context. Keep the process timeout outside it so ordinary failure
        # reporting and owned cleanup can finish; no product limit changes.
        race_budget = '21m' if args.review else '13m'
        process_budget = 1280 if args.review else 800
        run('installed-race', [GO, 'test', '-race', './internal/recovery', '-run', '^' + TEST + '$', '-count=1', '-json', '-timeout=' + race_budget],
            env=env, cwd=frozen / 'backend', timeout=process_budget)
        events = [json.loads(line) for line in (evidence / 'installed-race.log').read_text().splitlines() if line.startswith('{')]
        if any(row['Action'] in ('fail', 'skip', 'build-fail') for row in events) or not any(row['Action'] == 'pass' and row.get('Test') == TEST for row in events):
            raise RuntimeError('required physical recovery test did not pass without skips')
        run('frozen-recovery-vet', [GO, 'vet', './internal/recovery'], env=env, cwd=frozen / 'backend', timeout=120)
        profile['source_unchanged'] = all(FREEZE.digest(frozen / name) == identity for name, identity in manifest.items())
        profile['worktree_deltas'] = [name for name, identity in manifest.items() if not (ROOT / name).exists() or FREEZE.digest(ROOT / name) != identity]
        if not profile['source_unchanged']:
            raise RuntimeError('frozen recovery source changed')
        code = 0
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError, KeyboardInterrupt) as error:
        profile['failure'] = str(error)
        print('Physical recovery qualification incomplete: ' + type(error).__name__)
    finally:
        if folder is not None:
            for target in sorted((folder / 'targets').glob('*')):
                if not target.is_dir():
                    continue
                try:
                    status = subprocess.run([PG + '/pg_ctl', '-D', str(target), 'status'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10)
                except (OSError, subprocess.SubprocessError):
                    cleanup_errors.append('owned target status unavailable: ' + target.name)
                    continue
                if status.returncode == 0:
                    try:
                        run('cleanup-' + target.name, [PG + '/pg_ctl', '-D', str(target), '-m', 'fast', '-t', '15', 'stop'], timeout=20)
                    except (OSError, RuntimeError, subprocess.SubprocessError):
                        cleanup_errors.append('owned target cleanup failed: ' + target.name)
                elif status.returncode != 3:
                    cleanup_errors.append('owned target status unavailable: ' + target.name)
        if source is not None:
            if source.poll() is None:
                source.send_signal(signal.SIGINT)
            try:
                source.wait(timeout=20)
            except subprocess.TimeoutExpired:
                source.kill(); source.wait(timeout=10)
                cleanup_errors.append('owned primary required forced termination')
            profile['primary_exit_code'] = source.returncode
        if output is not None:
            output.close()
        if folder is not None:
            if cleanup_errors:
                profile['retained_private_directory'] = str(folder)
            else:
                shutil.rmtree(folder)
        profile['cleanup_errors'] = cleanup_errors
        profile['cleanup_complete'] = not cleanup_errors
        if cleanup_errors:
            code = 1
        profile['runner_exit_code'] = code
        profile['artifacts'] = {str(path.relative_to(evidence)): {'sha256': FREEZE.digest(path), 'bytes': path.stat().st_size}
                                for path in sorted(evidence.rglob('*')) if path.is_file() and path.name != 'lab.json'}
        save(evidence / 'lab.json', profile)
        os.umask(old)
    print('Physical WAL recovery: ' + ('PASSED' if code == 0 else 'FAILED') + '; owned cleanup=' + str(profile['cleanup_complete']))
    return code


if __name__ == '__main__':
    raise SystemExit(main())
