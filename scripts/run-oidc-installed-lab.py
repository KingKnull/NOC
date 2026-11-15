#!/usr/bin/env python3
"""Freeze sources and qualify real OIDC in a private PostgreSQL/Keycloak lab.

Requires --run, PostgreSQL17, cached digest-pinned Keycloak26.4.7, OpenSSL,
Go1.26.10, Node24 and installed frontend dependencies/Chrome. No deployed
services or Sentinel processes are selected. All credentials are temporary;
retained raw output is private, and service cleanup is always attempted.
"""
import argparse
import base64
import contextlib
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import ssl
import subprocess
import tempfile
import time
import urllib.parse
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
IMAGE = 'quay.io/keycloak/keycloak@sha256:4ee8200b0fd00de0e3743b48220f4feadbdb52deb29730ed804f9364bc2be23f'
SPEC = importlib.util.spec_from_file_location('freeze_source', ROOT / 'scripts/run-collector-commit-lab.py')
FREEZE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(FREEZE)


def port():
    with socket.socket() as listener:
        listener.bind(('127.0.0.1', 0))
        return listener.getsockname()[1]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def private_json(path, data):
    with open(path, 'x', opener=lambda name, flags: os.open(name, flags, 0o600)) as stream:
        json.dump(data, stream, indent=2)
        stream.write('\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--evidence', required=True, type=Path)
    args = parser.parse_args()
    if not args.run or os.geteuid() == 0:
        parser.error('--run and an ordinary non-root user are required')
    evidence = args.evidence.resolve()
    if evidence.exists():
        parser.error('evidence exists; select a fresh directory')
    evidence.mkdir(parents=True, mode=0o700)
    previous_umask = os.umask(0o077)
    commands, artifacts, cleanup_errors = [], {}, []
    profile = {'format': 'oidc-installed-lab-v1', 'production_ready': False,
               'image_reference': IMAGE, 'commands': commands, 'artifacts': artifacts,
               'cleanup_complete': False, 'runner_exit_code': None}
    postgres, pg_log, container = None, None, None
    code = 1

    def run(label, command, *, env=None, cwd=None, timeout=60):
        path = evidence / (label + '.log')
        command_record = {'label': label, 'argv': command, 'exit_code': None, 'timed_out': False}
        commands.append(command_record)
        try:
            with path.open('xb') as output:
                result = subprocess.run(command, env=env, cwd=cwd, stdout=output, stderr=subprocess.STDOUT, timeout=timeout)
            command_record['exit_code'] = result.returncode
        except subprocess.TimeoutExpired:
            command_record['timed_out'] = True
            raise
        finally:
            if path.is_file():
                artifacts[path.name] = {'sha256': digest(path), 'bytes': path.stat().st_size}
        if result.returncode:
            raise RuntimeError(label + ' failed; inspect private output')
        return path.read_text().strip()

    def ready(check, seconds=60):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            if postgres is not None and postgres.poll() is not None:
                raise RuntimeError('private PostgreSQL exited')
            if check():
                return
            time.sleep(0.25)
        raise RuntimeError('private component readiness deadline exceeded')

    def interrupt(signum, frame):
        raise KeyboardInterrupt

    def cleanup_services():
        nonlocal container, postgres, pg_log
        if container is not None:
            try:
                run('provider-runtime', ['docker', 'logs', container], timeout=15)
            except (OSError, RuntimeError, subprocess.TimeoutExpired):
                cleanup_errors.append('owned provider runtime capture failed')
            try:
                run('provider-cleanup', ['docker', 'rm', '--force', container], timeout=20)
                container = None
            except (OSError, RuntimeError, subprocess.TimeoutExpired):
                cleanup_errors.append('owned provider cleanup failed')
        if postgres is not None:
            if postgres.poll() is None:
                postgres.terminate()
            try:
                postgres.wait(timeout=15)
            except subprocess.TimeoutExpired:
                postgres.kill()
                postgres.wait(timeout=10)
                cleanup_errors.append('owned PostgreSQL required forced termination')
            postgres = None
        if pg_log is not None:
            pg_log.close()
            pg_log = None
    signal.signal(signal.SIGTERM, interrupt)
    signal.signal(signal.SIGINT, interrupt)
    try:
        image_id = run('image-identity', ['docker', 'image', 'inspect', IMAGE, '--format', '{{.Id}}'])
        if not image_id.startswith('sha256:') or len(image_id) != 71:
            raise RuntimeError('cached immutable image ID unavailable')
        profile['image_id'] = image_id
        profile['image_version'] = run('image-version', ['docker', 'run', '--rm', '--pull=never', image_id, '--version'])
        if '26.4.7' not in profile['image_version']:
            raise RuntimeError('installed provider version differs from reviewed profile')
        profile['tools'] = {}
        for label, command in {
            'go': ['/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go', 'version'],
            'node': ['/home/maverick/.nvm/versions/node/v24.16.0/bin/node', '--version'],
            'chrome': ['/usr/bin/google-chrome', '--version'],
            'postgres': ['/usr/lib/postgresql/17/bin/postgres', '--version'],
            'openssl': ['openssl', 'version']
        }.items():
            profile['tools'][label] = run('tool-' + label, command)
        with contextlib.ExitStack() as cleanup:
            temporary = cleanup.enter_context(tempfile.TemporaryDirectory(prefix='noc-oidc-lab-', dir='/var/tmp'))
            cleanup.callback(cleanup_services)
            folder = Path(temporary)
            frozen = folder / 'source'
            manifest = FREEZE.freeze(ROOT, frozen)
            # Freeze the existing frontend framework/assets and browser driver,
            # then build from these exact source bytes using the locked install.
            ui = [p for p in (ROOT / 'frontend').rglob('*') if p.is_file()
                  and not any(part in {'node_modules', 'dist', 'test-results', 'playwright-report', '.cache'} for part in p.relative_to(ROOT / 'frontend').parts)]
            before = {str(p.relative_to(ROOT)): digest(p) for p in ui}
            for path in ui:
                target = frozen / path.relative_to(ROOT)
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, target)
                target.chmod(0o444)
            if before != {str(p.relative_to(ROOT)): digest(p) for p in ui}:
                raise RuntimeError('frontend changed during freeze')
            manifest.update(before)
            if any(digest(frozen / name) != identity for name, identity in manifest.items()):
                raise RuntimeError('frozen source differs from captured source')
            private_json(evidence / 'source-manifest.json', manifest)
            FREEZE.archive(frozen, manifest, evidence / 'source.tar.gz')
            (frozen / 'frontend/node_modules').symlink_to(ROOT / 'frontend/node_modules', target_is_directory=True)
            environment = dict(os.environ)
            node_bin = '/home/maverick/.nvm/versions/node/v24.16.0/bin'
            environment.update(PATH=node_bin + ':' + environment.get('PATH', ''),
                               TMPDIR='/var/tmp', GOTOOLCHAIN='local', GOTELEMETRY='off')
            environment.setdefault('GOCACHE', str(ROOT / '.cache/go-build'))
            environment.setdefault('GOTMPDIR', str(ROOT / '.cache/roadmap-recovery-tmp'))
            run('frontend-build', [node_bin + '/npm', '--prefix', str(frozen / 'frontend'), 'run', 'build'], env=environment, timeout=180)
            built = {str(p.relative_to(frozen)): digest(p) for p in (frozen / 'frontend/dist').rglob('*') if p.is_file()}
            FREEZE.archive(frozen, built, evidence / 'frontend-build.tar.gz')
            profile['build_sha256'] = built
            # Local credentials are files/environment only; none enter recorded
            # argv. The private realm export disappears with the temporary lab.
            pg_password, client_secret, admin_password = (secrets.token_hex(32) for _ in range(3))
            pg_secret = folder / 'pg.secret'
            pg_secret.write_text(pg_password + '\n')
            pg_port, idp_port, api_port = port(), port(), port()
            if len({pg_port, idp_port, api_port}) != 3:
                raise RuntimeError('random ports collided; retry with fresh evidence')
            realm_name = 'noc-lab-' + secrets.token_hex(8)
            issuer = f'https://127.0.0.1:{idp_port}/realms/{realm_name}'
            api_origin = f'https://127.0.0.1:{api_port}'
            enrolled = {'username': 'enrolled@controlled.lab', 'subject': str(uuid.uuid4()), 'password': secrets.token_hex(24)}
            unknown = {'username': 'unknown@controlled.lab', 'subject': str(uuid.uuid4()), 'password': secrets.token_hex(24)}
            realm = {'realm': realm_name, 'enabled': True, 'sslRequired': 'all',
                     'clients': [{'clientId': 'noc-controlled-lab', 'secret': client_secret,
                                  'enabled': True, 'protocol': 'openid-connect', 'publicClient': False,
                                  'standardFlowEnabled': True, 'directAccessGrantsEnabled': False,
                                  'redirectUris': [api_origin + '/auth/callback'],
                                  'attributes': {'pkce.code.challenge.method': 'S256'}}],
                     'users': [{'id': actor['subject'], 'username': actor['username'], 'enabled': True,
                                'email': actor['username'], 'firstName': 'Controlled', 'lastName': 'Lab',
                                'emailVerified': True, 'credentials': [{'type': 'password', 'value': actor['password'], 'temporary': False}]}
                               for actor in [enrolled, unknown]]}
            realm_path = folder / 'realm.json'
            realm_path.write_text(json.dumps(realm))
            # Self-signed private CA/server key has an explicit loopback SAN.
            cert, key = folder / 'ca.pem', folder / 'key.pem'
            run('tls-generate', ['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
                                 '-keyout', str(key), '-out', str(cert), '-subj', '/CN=Controlled OIDC lab',
                                 '-addext', 'subjectAltName=IP:127.0.0.1,DNS:localhost'])
            public_pem = run('tls-public-key', ['openssl', 'x509', '-in', str(cert), '-pubkey', '-noout'])
            public_path = folder / 'public.pem'
            public_path.write_text(public_pem)
            run('tls-public-der', ['openssl', 'pkey', '-pubin', '-in', str(public_path), '-outform', 'DER', '-out', str(folder / 'public.der')])
            spki = base64.b64encode(hashlib.sha256((folder / 'public.der').read_bytes()).digest()).decode()
            ssl_context = ssl.create_default_context(cafile=str(cert))
            pg_bin = Path('/usr/lib/postgresql/17/bin')
            data = folder / 'postgres'
            run('postgres-init', [str(pg_bin / 'initdb'), '-D', str(data), '-U', 'noc_identity_lab',
                                  '--auth=scram-sha-256', '--pwfile=' + str(pg_secret), '--no-locale'])
            pg_log = (evidence / 'postgres-runtime.log').open('xb')
            postgres = subprocess.Popen([str(pg_bin / 'postgres'), '-D', str(data), '-h', '127.0.0.1', '-p', str(pg_port), '-k', ''], stdout=pg_log, stderr=pg_log)
            ready(lambda: subprocess.run([str(pg_bin / 'pg_isready'), '-h', '127.0.0.1', '-p', str(pg_port), '-U', 'noc_identity_lab'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=3).returncode == 0)
            pg_env = {**environment, 'PGPASSWORD': pg_password}
            run('postgres-database', [str(pg_bin / 'createdb'), '-h', '127.0.0.1', '-p', str(pg_port), '-U', 'noc_identity_lab', 'noc_acceptance_lab'], env=pg_env)
            # Keycloak requires writable Quarkus build files in start-dev. Its
            # uniquely owned disposable container is resource-bounded and has
            # no operational volumes or non-loopback published listeners.
            kc_env = folder / 'keycloak.env'
            kc_env.write_text('KC_BOOTSTRAP_ADMIN_USERNAME=controlled-admin\nKC_BOOTSTRAP_ADMIN_PASSWORD=' + admin_password + '\n')
            container = 'noc-oidc-lab-' + secrets.token_hex(8)
            run('provider-start', ['docker', 'run', '--detach', '--pull=never', '--name', container,
                                   '--cpus=2', '--memory=1536m', '--pids-limit=512',
                                   '--publish', f'127.0.0.1:{idp_port}:8443', '--env-file', str(kc_env),
                                   '--mount', f'type=bind,src={realm_path},dst=/opt/keycloak/data/import/realm.json,readonly',
                                   '--mount', f'type=bind,src={cert},dst=/run/lab/ca.pem,readonly',
                                   '--mount', f'type=bind,src={key},dst=/run/lab/key.pem,readonly',
                                   image_id, 'start-dev', '--http-enabled=false', '--https-certificate-file=/run/lab/ca.pem',
                                   '--https-certificate-key-file=/run/lab/key.pem', '--hostname=' + f'https://127.0.0.1:{idp_port}', '--import-realm'], timeout=30)
            def provider_ready():
                try:
                    with urllib.request.urlopen(issuer + '/.well-known/openid-configuration', context=ssl_context, timeout=2) as response:
                        return response.status == 200 and json.load(response)['issuer'] == issuer
                except (OSError, ValueError):
                    return False
            ready(provider_ready, seconds=120)
            admin_body = urllib.parse.urlencode({'client_id': 'admin-cli', 'grant_type': 'password',
                                                  'username': 'controlled-admin', 'password': admin_password}).encode()
            request = urllib.request.Request(f'https://127.0.0.1:{idp_port}/realms/master/protocol/openid-connect/token', data=admin_body)
            with urllib.request.urlopen(request, context=ssl_context, timeout=10) as response:
                admin_token = json.load(response)['access_token']
            settings = {'issuer': issuer, 'clientID': 'noc-controlled-lab', 'clientSecret': client_secret,
                        'localUserID': '20000000-0000-4000-8000-000000000001', 'enrolled': enrolled,
                        'unknown': unknown, 'adminUsername': 'controlled-admin', 'adminPassword': admin_password,
                        'container': container, 'spki': spki}
            # Bind to the actual exported provider UUID; username alone cannot
            # enroll an identity. The Go fixture confirms this negative twice.
            settings_path = folder / 'browser-settings.json'
            settings_path.write_text(json.dumps(settings))
            environment.update(NOC_TEST_OIDC_INSTALLED='disposable-lab',
                               NOC_TEST_ADMIN_URL=f'postgres://noc_identity_lab:{pg_password}@127.0.0.1:{pg_port}/noc_acceptance_lab?sslmode=disable&connect_timeout=5',
                               NOC_OIDC_BROWSER_SETTINGS=str(settings_path), NOC_OIDC_CA=str(cert),
                               NOC_OIDC_CERT=str(cert), NOC_OIDC_KEY=str(key), NOC_OIDC_API=api_origin,
                               NOC_NODE=node_bin + '/node', NOC_OIDC_RESULT=str(evidence / 'installed-result.json'))
            go = '/home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go'
            run('installed-race', [go, 'test', '-race', './internal/platform', '-run', '^TestOIDCInstalledKeycloakPGXBrowserCurrentAuthority$', '-count=1', '-json', '-timeout=9m'],
                env=environment, cwd=frozen / 'backend', timeout=560)
            events = [json.loads(line) for line in (evidence / 'installed-race.log').read_text().splitlines() if line.startswith('{')]
            if any(item.get('Action') in {'skip', 'fail'} for item in events) or not any(item.get('Action') == 'pass' and item.get('Test') == 'TestOIDCInstalledKeycloakPGXBrowserCurrentAuthority' for item in events):
                raise RuntimeError('required installed test did not pass without skips')
            profile['required_test'] = 'TestOIDCInstalledKeycloakPGXBrowserCurrentAuthority'
            profile['snapshot_unchanged'] = all(digest(frozen / name) == identity for name, identity in manifest.items())
            profile['worktree_deltas'] = [name for name, identity in manifest.items() if not (ROOT / name).is_file() or digest(ROOT / name) != identity]
            if not profile['snapshot_unchanged']:
                raise RuntimeError('frozen source changed during installed qualification')
            code = 0
            # Finally block must run before private directory destruction.
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired, KeyboardInterrupt) as error:
        profile['failure'] = str(error)
        print('Installed identity lab incomplete: ' + type(error).__name__)
    finally:
        cleanup_services()
        profile['cleanup_complete'] = not cleanup_errors
        profile['cleanup_errors'] = cleanup_errors
        if cleanup_errors:
            code = 1
        profile['runner_exit_code'] = code
        for path in evidence.iterdir():
            if path.is_file() and path.name != 'lab.json':
                artifacts[path.name] = {'sha256': digest(path), 'bytes': path.stat().st_size}
        private_json(evidence / 'lab.json', profile)
        os.umask(previous_umask)
    print('Installed identity lab: ' + ('PASSED' if code == 0 else 'FAILED') + '; owned cleanup=' + str(profile['cleanup_complete']))
    return code


if __name__ == '__main__':
    raise SystemExit(main())
