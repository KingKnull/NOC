#!/usr/bin/env python3
"""Exercise recovery and operator components on a private PostgreSQL 17 lab.

--run creates a new temporary cluster on a random loopback port. Never uses or
modifies the installed database. Secrets stay in private files/child environment.
Passing this runner does not establish human, device, IdP or release acceptance.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
RECOVERY = [
    'TestBackupLivePGXExportedSnapshotRestoreAndTamper',
    'TestRecoveryLivePGXQuarantineAccessRollbackAndRetry',
    'TestInstallationLivePGXCensusStoredCaptureAndCurrentAccess',
    'TestPreservationLivePGXCurrentHoldsSharedSnapshotRawRestoreAndTamper',
]
OPERATIONS = [
    'TestAcknowledgementReportLivePGXScopedProjectionAndBudget',
    'TestAlertBatchLivePGXSavepointsRetryAndAuthority',
    'TestPagingReconciliationLivePGXRollbackRetiredCallbacksAndIdentity',
    'TestDutyReplacementLivePGXAtomicCutoverRollbackAndWithdrawal',
    'TestConsoleLivePGXBrowserKeyboardReloadAndAccessibility',
]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def manifest():
    paths = [*ROOT.glob('backend/**/*.go'), *ROOT.glob('backend/db/**/*.sql'),
             ROOT / 'backend/go.mod', ROOT / 'backend/go.sum', Path(__file__),
             ROOT / 'frontend/scripts/live-console.mjs']
    paths += list((ROOT / 'frontend/dist').rglob('*'))
    paths += list((ROOT / 'frontend/src').rglob('*'))
    paths += list((ROOT / 'tests/integration').glob('test_postgres*.py'))
    return {str(p.relative_to(ROOT)): digest(p) for p in sorted(paths) if p.is_file()}


def invoke(command, env=None, timeout=30):
    result = subprocess.run(command, env=env, capture_output=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError('lab operation failed: ' + Path(command[0]).name)
    return result.stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--suite', choices=['recovery', 'operations', 'all'], default='all')
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0:
        parser.error('--run and an ordinary non-root user are required')
    output = args.evidence.resolve()
    if output.exists():
        parser.error('evidence exists; choose a new filename')
    pg = Path(os.environ.get('NOC_PG_BIN', '/usr/lib/postgresql/17/bin'))
    go = os.environ.get('NOC_GO', '/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go')
    if not (pg / 'initdb').is_file() or not Path(go).is_file():
        parser.error('PostgreSQL 17 and a supported Go executable are required')
    if args.suite != 'recovery' and not (ROOT / 'frontend/dist/index.html').is_file():
        parser.error('build frontend assets before operator qualification')
    tests = (RECOVERY if args.suite != 'operations' else []) + (OPERATIONS if args.suite != 'recovery' else [])
    record = {'format': 'pilot-component-qualification-v1', 'started_at': datetime.now(timezone.utc).isoformat(),
              'scope': 'Disposable PostgreSQL/pgx, genuine backup/encryption/restore and selected real-API browser operations',
              'suite': args.suite, 'full_g1_accepted': False, 'production_ready': False,
              'source_sha256': manifest(), 'required_tests': tests, 'cleanup_complete': False,
              'limitations': ['No independent human recipient/operator/reviewer acceptance',
                  'Local password identities are development accounts; production OIDC/MFA remains open',
                  'Browser automation and axe are not a human screen-reader qualification',
                  'Single disposable PostgreSQL cluster; no HA/PITR/power-loss/capacity qualification']}
    process = None
    cleanup_errors = []
    exit_code = 1
    previous_umask = os.umask(0o077)
    try:
        with tempfile.TemporaryDirectory(prefix='noc-pilot-components-') as directory:
            temporary = Path(directory)
            data, sock, password = temporary / 'pg', temporary / 'socket', temporary / 'password'
            sock.mkdir(mode=0o700)
            password.write_text(secrets.token_hex(32) + '\n')
            password.chmod(0o600)
            with socket.socket() as listener:
                listener.bind(('127.0.0.1', 0))
                port = listener.getsockname()[1]
            invoke([str(pg / 'initdb'), '-D', str(data), '-U', 'noc_lab_admin',
                    '--auth=scram-sha-256', '--pwfile=' + str(password), '--no-locale', '--encoding=UTF8'])
            environment = {**os.environ, 'PGPASSWORD': password.read_text().strip(),
                'GOCACHE': '/tmp/noc-pilot-component-go-cache', 'GOTOOLCHAIN': 'local',
                'NOC_PG_BIN': str(pg), 'NOC_TEST_GPG': '1', 'NOC_TEST_CONSOLE_LIVE': 'disposable-lab',
                'NOC_TEST_ADMIN_URL': f'postgres://noc_lab_admin@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5'}
            # Explicitly clear ambient connection routing; the lab owns every DB.
            for key in ['PGDATABASE', 'PGHOST', 'PGPORT', 'PGUSER', 'PGSERVICE', 'PGSERVICEFILE']:
                environment.pop(key, None)
            environment['PATH'] = '/home/maverick/.nvm/versions/node/v24.16.0/bin:' + environment.get('PATH', '')
            with (temporary / 'postgres.log').open('wb') as log:
                process = subprocess.Popen([str(pg / 'postgres'), '-D', str(data), '-h', '127.0.0.1',
                    '-p', str(port), '-k', str(sock)], stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 20
                    while subprocess.run([str(pg / 'pg_isready'), '-h', '127.0.0.1', '-p', str(port)],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode:
                        if process.poll() is not None or time.monotonic() >= deadline:
                            raise RuntimeError('temporary PostgreSQL readiness failed')
                        time.sleep(0.2)
                    invoke([str(pg / 'createdb'), '-h', '127.0.0.1', '-p', str(port), '-U',
                            'noc_lab_admin', 'noc_acceptance_lab'], env=environment)
                    result = subprocess.run([go, 'test', '-json', './internal/recovery', './internal/platform',
                        '-run', '^(' + '|'.join(tests) + ')$', '-count=1', '-timeout=8m'],
                        cwd=ROOT / 'backend', env=environment, capture_output=True, timeout=510)
                    record['go_exit_code'] = result.returncode
                    record['stderr_sha256'] = hashlib.sha256(result.stderr).hexdigest()
                    outcomes, skipped, details = {}, [], []
                    for line in result.stdout.splitlines():
                        try:
                            event = json.loads(line)
                        except (ValueError, UnicodeDecodeError):
                            continue
                        name, action = event.get('Test'), event.get('Action')
                        if name and action in ('pass', 'fail', 'skip'):
                            outcomes[name] = action
                        if name and action == 'skip':
                            skipped.append(name)
                        if name and action == 'output':
                            text = event.get('Output', '').strip()
                            if text.startswith('CONSOLE_LIVE_EVIDENCE '):
                                details.append(json.loads(text.removeprefix('CONSOLE_LIVE_EVIDENCE ')))
                    record.update(test_outcomes=outcomes, skipped_tests=skipped, operator_evidence=details)
                    exit_code = 0 if result.returncode == 0 and not skipped and all(outcomes.get(n) == 'pass' for n in tests) else 1
                    sql = subprocess.run(['python3', '-m', 'unittest', 'test_postgres_live', '-v'],
                        cwd=ROOT / 'tests/integration', env=environment, capture_output=True, timeout=180)
                    sql_output = sql.stdout + sql.stderr
                    sql_lines = sql_output.decode('utf8', errors='replace').splitlines()
                    sql_cases = [line for line in sql_lines if line.startswith('test_')]
                    sql_passed = sql.returncode == 0 and bool(sql_cases) and all(line.endswith(' ... ok') for line in sql_cases)
                    record['postgres_live'] = {'exit_code': sql.returncode, 'passed': sql_passed,
                        'cases': sql_cases, 'output_sha256': hashlib.sha256(sql_output).hexdigest()}
                    if not sql_passed:
                        exit_code = 1
                    if exit_code:
                        # Keep diagnostics private; never include raw credential-bearing output in evidence.
                        diagnostic = output.with_name(output.name + '.private.log')
                        diagnostic.parent.mkdir(parents=True, exist_ok=True)
                        with diagnostic.open('xb') as stream:
                            stream.write(result.stdout + b'\n' + result.stderr + b'\n' + sql_output)
                        diagnostic.chmod(0o600)
                        record['diagnostic_file'] = str(diagnostic.relative_to(ROOT)) if diagnostic.is_relative_to(ROOT) else str(diagnostic)
                finally:
                    if process.poll() is None:
                        try:
                            invoke([str(pg / 'pg_ctl'), '-D', str(data), '-m', 'fast', '-w', '-t', '10', 'stop'], timeout=15)
                        except (RuntimeError, subprocess.TimeoutExpired):
                            process.kill()
                            cleanup_errors.append('temporary PostgreSQL required forced termination')
                    process.wait(timeout=10)
    except (OSError, RuntimeError, subprocess.TimeoutExpired) as error:
        record['failure'] = str(error)
    finally:
        os.umask(previous_umask)
    record['source_unchanged'] = record['source_sha256'] == manifest()
    record.update(cleanup_complete=not cleanup_errors, cleanup_errors=cleanup_errors,
                  finished_at=datetime.now(timezone.utc).isoformat())
    record['component_path_passed'] = exit_code == 0 and not cleanup_errors and record['source_unchanged']
    output.parent.mkdir(parents=True, exist_ok=True)
    with output.open('x') as stream:
        json.dump(record, stream, indent=2)
        stream.write('\n')
    print(json.dumps({'component_path_passed': record['component_path_passed'],
        'cleanup_complete': record['cleanup_complete'], 'evidence': str(output), 'full_g1_accepted': False}))
    return 0 if record['component_path_passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
