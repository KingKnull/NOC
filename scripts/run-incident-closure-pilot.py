#!/usr/bin/env python3
"""Incident closure verification in a new disposable loopback PostgreSQL17 lab.

Requires non-root execution, local PostgreSQL17 binaries and the backend Go
toolchain. Creates only a temporary cluster/database/runtime role; never connects
to an existing installation. Does not start collectors or seed production.
"""
import argparse
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    args = parser.parse_args()
    if not args.run: parser.error('--run required for the disposable localhost lab')
    if os.geteuid() == 0: parser.error('run as a non-root user')
    pg = Path(os.environ.get('NOC_PG_BIN', '/usr/lib/postgresql/17/bin'))
    go = os.environ.get('NOC_GO', 'go')
    artifact = ROOT / 'artifacts/verification/incident-closure-installed'
    artifact.mkdir(parents=True, exist_ok=False)
    result = {'profile': 'disposable loopback PostgreSQL17/non-owner pgx/actual HTTPS', 'passed': False, 'production_qualified': False}
    (ROOT / '.local').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='noc-closure-', dir=ROOT / '.local') as temp:
        directory = Path(temp); data = directory / 'postgres'
        with socket.socket() as listener:
            listener.bind(('127.0.0.1', 0)); port = listener.getsockname()[1]
        subprocess.run([str(pg / 'initdb'), '-D', str(data), '-U', 'noc_closure_admin', '--auth=trust', '--no-locale', '--encoding=UTF8'], check=True, stdout=subprocess.DEVNULL)
        process = None
        try:
            with (directory / 'postgres.log').open('wb') as log:
                process = subprocess.Popen([str(pg / 'postgres'), '-D', str(data), '-h', '127.0.0.1', '-p', str(port), '-k', '', '-c', 'max_connections=30', '-c', 'shared_buffers=32MB'], stdout=log, stderr=log)
            for _ in range(100):
                if process.poll() is not None: raise RuntimeError('isolated PostgreSQL stopped')
                if subprocess.run([str(pg / 'pg_isready'), '-h', '127.0.0.1', '-p', str(port)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0: break
                time.sleep(.1)
            else: raise RuntimeError('isolated PostgreSQL readiness timeout')
            subprocess.run([str(pg / 'createdb'), '-h', '127.0.0.1', '-p', str(port), '-U', 'noc_closure_admin', 'noc_acceptance_lab'], check=True)
            env = dict(os.environ, NOC_CLOSURE_TEST='disposable-lab', NOC_TEST_ADMIN_URL=f'postgres://noc_closure_admin@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5')
            with (artifact / 'go.txt').open('wb') as log:
                run = subprocess.run([go, 'test', './internal/platform', '-run', '^TestIncidentClosureLivePGXTransitionsScopeAndCommit$', '-count=1', '-v'], cwd=ROOT / 'backend', env=env, stdout=log, stderr=subprocess.STDOUT, timeout=150)
            result.update(go_exit_code=run.returncode, passed=run.returncode == 0)
        finally:
            if process is not None:
                stop = subprocess.run([str(pg / 'pg_ctl'), '-D', str(data), '-m', 'fast', '-w', 'stop'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                process.wait(timeout=15); result['cleanup_complete'] = stop.returncode == 0
            (artifact / 'postgres.txt').write_bytes((directory / 'postgres.log').read_bytes())
            (artifact / 'summary.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps(result))
    return 0 if result['passed'] and result['cleanup_complete'] else 1
if __name__ == '__main__': raise SystemExit(main())
