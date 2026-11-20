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
import sys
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


def retain_private(output, suffix, raw):
    path = output.with_name(output.name + suffix)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open('xb') as stream:
        path.chmod(0o600)
        stream.write(raw)
    return {'path': str(path), 'sha256': hashlib.sha256(raw).hexdigest(), 'bytes': len(raw)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--suite', choices=['recovery', 'recovery-database', 'operations', 'all'], default='all')
    parser.add_argument('--race', action='store_true', help='Run Go race checks for the selected boundary')
    parser.add_argument('--exclude-native', action='store_true',
                        help='Exclude dedicated native-agent SQL scenarios and record their IDs')
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0:
        parser.error('--run and an ordinary non-root user are required')
    output = args.evidence.resolve()
    if output.exists():
        parser.error('evidence exists; choose a new filename')
    pg = Path(os.environ.get('NOC_PG_BIN', '/usr/lib/postgresql/17/bin'))
    go = os.environ.get('NOC_GO') or shutil.which('go') or '/usr/local/go/bin/go'
    if not (pg / 'initdb').is_file() or not Path(go).is_file():
        parser.error('PostgreSQL 17 and a supported Go executable are required')
    database_only = args.suite == 'recovery-database'
    exclude_native = database_only or args.exclude_native
    if args.suite in ('operations', 'all') and not (ROOT / 'frontend/dist/index.html').is_file():
        parser.error('build frontend assets before operator qualification')
    tests = ([RECOVERY[0]] if database_only else
             (RECOVERY if args.suite != 'operations' else []) +
             (OPERATIONS if args.suite != 'recovery' else []))
    scope = ('Disposable PostgreSQL17 archive/encryption/restore, recovery/dbschema checks and non-native SQL isolation/recovery only'
             if database_only else 'Disposable PostgreSQL/pgx, genuine backup/encryption/restore and selected real-API browser operations')
    record = {'format': 'pilot-component-qualification-v1', 'started_at': datetime.now(timezone.utc).isoformat(),
              'scope': scope, 'race': args.race, 'native_sql_excluded': exclude_native,
              'suite': args.suite, 'full_g1_accepted': False, 'production_ready': False,
              'excluded_go_tests': RECOVERY[1:] + OPERATIONS if database_only else [],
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
            data, password = temporary / 'pg', temporary / 'password'
            password.write_text(secrets.token_hex(32) + '\n')
            password.chmod(0o600)
            with socket.socket() as listener:
                listener.bind(('127.0.0.1', 0))
                port = listener.getsockname()[1]
            invoke([str(pg / 'initdb'), '-D', str(data), '-U', 'noc_lab_admin',
                    '--auth=scram-sha-256', '--pwfile=' + str(password), '--no-locale', '--encoding=UTF8'])
            environment = {**os.environ, 'PGPASSWORD': password.read_text().strip(),
                'GOCACHE': os.environ.get('GOCACHE') or str(temporary / 'go-cache'), 'GOTOOLCHAIN': 'local',
                'NOC_PG_BIN': str(pg), 'NOC_TEST_GPG': '1', 'NOC_TEST_CONSOLE_LIVE': 'disposable-lab',
                'NOC_TEST_ADMIN_URL': f'postgres://noc_lab_admin@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5'}
            # Explicitly clear ambient connection routing; the lab owns every DB.
            for key in ['PGDATABASE', 'PGHOST', 'PGPORT', 'PGUSER', 'PGSERVICE', 'PGSERVICEFILE']:
                environment.pop(key, None)
            node_bin = os.environ.get('NOC_NODE_BIN')
            if node_bin and os.path.isdir(node_bin):
                # Prepending a directory that does not exist only hides which
                # node the lab actually used, so it is opt-in.
                environment['PATH'] = node_bin + os.pathsep + environment.get('PATH', '')
            with (temporary / 'postgres.log').open('wb') as log:
                process = subprocess.Popen([str(pg / 'postgres'), '-D', str(data), '-h', '127.0.0.1',
                    '-p', str(port), '-k', ''], stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 20
                    while subprocess.run([str(pg / 'pg_isready'), '-h', '127.0.0.1', '-p', str(port)],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode:
                        if process.poll() is not None or time.monotonic() >= deadline:
                            log.flush()
                            record['postgres_startup_output'] = retain_private(output, '.postgres.private.log',
                                                                               (temporary / 'postgres.log').read_bytes())
                            raise RuntimeError('temporary PostgreSQL readiness failed')
                        time.sleep(0.2)
                    invoke([str(pg / 'createdb'), '-h', '127.0.0.1', '-p', str(port), '-U',
                            'noc_lab_admin', 'noc_acceptance_lab'], env=environment)
                    go_command = [go, 'test', '-json'] + (['-race'] if args.race else [])
                    go_command += (['./internal/recovery', './internal/dbschema'] if database_only else
                                   ['./internal/recovery', './internal/platform', '-run', '^(' + '|'.join(tests) + ')$'])
                    go_command += ['-count=1', '-timeout=8m']
                    record['go_command'] = go_command
                    result = subprocess.run(go_command,
                        cwd=ROOT / 'backend', env=environment, capture_output=True, timeout=510)
                    record['go_exit_code'] = result.returncode
                    record['go_stdout'] = retain_private(output, '.go.private.jsonl', result.stdout)
                    record['go_stderr'] = retain_private(output, '.go.stderr.private.log', result.stderr)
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
                    sql_command = [sys.executable, '-m', 'unittest', 'test_postgres_live', '-v']
                    if exclude_native:
                        # This scope deliberately excludes native-agent acceptance;
                        # full suites retain their original complete test selection.
                        program = '''import json, unittest
def cases(suite):
    for item in suite:
        if isinstance(item, unittest.TestSuite):
            yield from cases(item)
        else:
            yield item
tests = list(cases(unittest.defaultTestLoader.loadTestsFromName('test_postgres_live')))
excluded = [test.id() for test in tests if 'sentinel' in test.id().lower()]
print('NOC_PILOT_SQL_EXCLUSIONS ' + json.dumps(excluded), flush=True)
selected = unittest.TestSuite(test for test in tests if test.id() not in excluded)
result = unittest.TextTestRunner(verbosity=2).run(selected)
raise SystemExit(not result.wasSuccessful())
'''
                        sql_command = [sys.executable, '-c', program]
                    record['sql_command'] = sql_command
                    sql = subprocess.run(sql_command,
                        cwd=ROOT / 'tests/integration', env=environment, capture_output=True, timeout=180)
                    sql_output = sql.stdout + sql.stderr
                    record['sql_output'] = retain_private(output, '.sql.private.log', sql_output)
                    sql_lines = sql_output.decode('utf8', errors='replace').splitlines()
                    record['excluded_sql_tests'] = [name for line in sql_lines if line.startswith('NOC_PILOT_SQL_EXCLUSIONS ')
                                                    for name in json.loads(line.removeprefix('NOC_PILOT_SQL_EXCLUSIONS '))]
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
