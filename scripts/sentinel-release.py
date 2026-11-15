#!/usr/bin/env python3
"""Verify and manage offline signed Sentinel Debian releases; never starts a service."""
import argparse
import contextlib
import ctypes
import fcntl
import hashlib
import io
import json
import os
import pwd
from pathlib import Path
import re
import selectors
import signal
import stat
import subprocess
import tarfile
import tempfile
import time
import uuid

REPO = Path(__file__).resolve().parents[1]
FORMAT = 'aether/sentinel-debian-release/v1'
STATE = 'aether/sentinel-local-state/approved-v1-bootstrap-v2'
PACKAGE = 'aether-sentinel'
FILES = ['aether-sentinel.deb', 'release.json', 'manifest.json', 'manifest.sig']
PAYLOAD = {'usr/lib/aether-sentinel/aether-sentinel': 0o755,
           'usr/lib/systemd/system/aether-sentinel.service': 0o644}
MAX_PACKAGE = 64 << 20


class Error(RuntimeError):
    pass


def canonical(value):
    return (json.dumps(value, indent=2, ensure_ascii=True) + '\n').encode()


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def parse(raw):
    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise Error('duplicate_json_key')
            result[key] = value
        return result
    try:
        return json.loads(raw, object_pairs_hook=unique)
    except (ValueError, UnicodeError, RecursionError) as error:
        raise Error('invalid_json') from error


def version(value):
    if not isinstance(value, str) or not re.fullmatch(r'(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})', value):
        raise Error('canonical_numeric_release_version_required')
    return tuple(int(part) for part in value.split('.'))


def absolute(path):
    path = os.fspath(path)
    if not path.startswith('/') or str(Path(path)) != path or any(part in ('..', '.') for part in path.split('/')) or any(c in path for c in '\x00\r\n') or len(path) > 4096:
        raise Error('absolute_clean_path_required')
    return path


def open_path(path, flags=os.O_RDONLY):
    parts = absolute(path).split('/')[1:]
    fd = os.open('/', os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        for index, part in enumerate(parts):
            if not part:
                continue
            mode = flags if index == len(parts)-1 else os.O_RDONLY | os.O_DIRECTORY
            next_fd = os.open(part, mode | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        return fd
    except BaseException:
        os.close(fd)
        raise


def read(path, limit=65536, private=False):
    fd = open_path(path)
    return read_fd(fd, limit, private)


def read_at(directory, name, limit=65536, private=False):
    if not isinstance(name, str) or '/' in name or name in ('', '.', '..'):
        raise Error('single_filename_required')
    fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=directory)
    return read_fd(fd, limit, private)


def read_fd(fd, limit, private):
    try:
        before = os.fstat(fd)
        if not stat.S_ISREG(before.st_mode) or not 0 < before.st_size <= limit or before.st_mode & (0o077 if private else 0o022) or before.st_nlink != 1 or private and before.st_uid != os.geteuid():
            raise Error('unsafe_or_oversized_file')
        chunks, size = [], 0
        while size <= limit:
            raw = os.read(fd, min(65536, limit+1-size))
            if not raw:
                break
            chunks.append(raw)
            size += len(raw)
        after = os.fstat(fd)
        if size != before.st_size or after.st_size != before.st_size or after.st_mtime_ns != before.st_mtime_ns or after.st_ctime_ns != before.st_ctime_ns:
            raise Error('file_changed_during_read')
        return b''.join(chunks)
    finally:
        os.close(fd)


class Executable:
    def __init__(self, path):
        self.path = absolute(path)
        self.fd = open_path(path)
        s = os.fstat(self.fd)
        if not stat.S_ISREG(s.st_mode) or s.st_uid not in (0, os.geteuid()) or s.st_mode & 0o022 or not s.st_mode & 0o111 or os.pread(self.fd, 4, 0) != b'\x7fELF':
            self.close()
            raise Error('trusted_elf_executable_required')

    def close(self):
        os.close(self.fd)

    def run(self, args, timeout=30, limit=65536, env=None, allowed=(0,)):
        task_env = {'PATH': '/usr/sbin:/usr/bin:/sbin:/bin', 'LANG': 'C', 'LC_ALL': 'C',
                    'TZ': 'UTC', 'TMPDIR': tempfile.gettempdir(), 'GOMAXPROCS': '2', 'GOMEMLIMIT': '128MiB', 'SYSTEMD_PAGER': '', 'SYSTEMD_COLORS': '0'}
        if env:
            task_env.update(env)
        child = subprocess.Popen([self.path, *args], executable='/proc/self/fd/'+str(self.fd), pass_fds=(self.fd,),
                                 env=task_env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                 stderr=subprocess.STDOUT, start_new_session=True)
        output = bytearray()
        deadline = time.monotonic()+timeout
        poll = selectors.DefaultSelector()
        poll.register(child.stdout, selectors.EVENT_READ)
        try:
            while poll.get_map():
                if time.monotonic() >= deadline:
                    raise Error('owned_command_timeout_preserve_pending')
                for key, _ in poll.select(min(0.2, max(0, deadline-time.monotonic()))):
                    raw = os.read(key.fileobj.fileno(), 8192)
                    if not raw:
                        poll.unregister(key.fileobj)
                        continue
                    output.extend(raw)
                    if len(output) > limit:
                        raise Error('owned_command_output_limit_preserve_pending')
            code = child.wait(timeout=max(0.01, deadline-time.monotonic()))
            if code not in allowed:
                raise Error('owned_command_failed_'+str(code)+': '+output.decode('utf-8', 'replace')[-2048:])
            return bytes(output)
        finally:
            try:
                os.killpg(child.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            child.wait()
            poll.close()
            child.stdout.close()


def private_dir(path):
    # Directory creation is confined to release staging/control, never endpoint state.
    parts = absolute(path).split('/')[1:]
    fd = os.open('/', os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        for part in parts:
            try:
                next_fd = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=fd)
            except FileNotFoundError:
                os.mkdir(part, 0o700, dir_fd=fd)
                os.fsync(fd)
                next_fd = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        s = os.fstat(fd)
        if s.st_uid != os.geteuid() or s.st_mode & 0o077:
            raise Error('private_owned_release_directory_required')
        return fd
    except BaseException:
        os.close(fd)
        raise


def publish(directory, name, raw, replace=False):
    # Complete unnamed files avoid partial pending/receipt publication.
    fd = os.open('.', os.O_WRONLY | os.O_TMPFILE | os.O_CLOEXEC, 0o600, dir_fd=directory)
    linked = name if not replace else '.commit-'+str(uuid.uuid4())
    try:
        offset = 0
        while offset < len(raw):
            offset += os.write(fd, raw[offset:])
        os.fsync(fd)
        libc = ctypes.CDLL(None, use_errno=True)
        link = libc.linkat
        link.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_int]
        link.restype = ctypes.c_int
        if link(-100, ('/proc/self/fd/'+str(fd)).encode(), directory, linked.encode(), 0x400):
            error = ctypes.get_errno()
            raise OSError(error, os.strerror(error))
        os.fsync(directory)
        if replace:
            os.rename(linked, name, src_dir_fd=directory, dst_dir_fd=directory)
            os.fsync(directory)
    finally:
        os.close(fd)


def validate_metadata(metadata):
    required = {'format', 'version', 'os', 'architecture', 'state_contract', 'payload'}
    if not isinstance(metadata, dict) or set(metadata) != required or metadata['format'] != FORMAT or metadata['os'] != 'linux' or not isinstance(metadata['architecture'], str) or metadata['architecture'] not in ('amd64', 'arm64') or metadata['state_contract'] != STATE:
        raise Error('unsupported_release_profile_or_state_contract')
    version(metadata['version'])
    entries = metadata['payload']
    if not isinstance(entries, list) or len(entries) != len(PAYLOAD):
        raise Error('exact_release_payload_required')
    seen = set()
    for entry in entries:
        if not isinstance(entry, dict) or set(entry) != {'path', 'sha256', 'size', 'mode'} or not isinstance(entry['path'], str) or entry['path'] not in PAYLOAD or entry['path'] in seen or type(entry['size']) is not int or not 0 < entry['size'] <= MAX_PACKAGE or type(entry['mode']) is not int or entry['mode'] != PAYLOAD[entry['path']] or not isinstance(entry['sha256'], str) or not re.fullmatch('[a-f0-9]{64}', entry['sha256']):
            raise Error('invalid_release_payload')
        seen.add(entry['path'])
    if [entry['path'] for entry in entries] != sorted(PAYLOAD):
        raise Error('canonical_payload_order_required')


def debian_control(release_version, architecture):
    return ('Package: '+PACKAGE+'\nVersion: '+release_version+'\nArchitecture: '+architecture+
            '\nMaintainer: AETHER ATLAS release engineering\nSection: admin\nPriority: optional\nDescription: Native infrastructure collector; explicit local provisioning required\n').encode()


def package_contents(package, dpkg_deb, metadata):
    raw = dpkg_deb.run(['--fsys-tarfile', str(package)], limit=MAX_PACKAGE+65536)
    found = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode='r:') as archive:
        for member in archive:
            name = member.name.removeprefix('./').rstrip('/')
            if member.isdir() and (member.mode != 0o755 or member.uid != 0 or member.gid != 0):
                raise Error('unsafe_package_directory_metadata')
            if name in ('', '.') and member.isdir():
                continue
            if member.isdir():
                if name not in {str(Path(path).parent) for path in PAYLOAD} and not any(path.startswith(name+'/') for path in PAYLOAD):
                    raise Error('undeclared_package_directory')
                if member.mode & 0o022:
                    raise Error('writable_package_directory')
                continue
            if not member.isfile() or name not in PAYLOAD or name in found or not 0 < member.size <= MAX_PACKAGE or member.mode != PAYLOAD[name] or member.uid != 0 or member.gid != 0:
                raise Error('undeclared_or_unsafe_package_member')
            found[name] = archive.extractfile(member).read()
    if set(found) != set(PAYLOAD):
        raise Error('incomplete_package_payload')
    control = dpkg_deb.run(['--ctrl-tarfile', str(package)], limit=65536)
    with tarfile.open(fileobj=io.BytesIO(control), mode='r:') as archive:
        members = []
        for member in archive:
            if member.isdir():
                if member.name.removeprefix('./').rstrip('/') not in ('', '.') or member.mode != 0o755 or member.uid != 0 or member.gid != 0:
                    raise Error('unsafe_package_control_directory')
            else:
                members.append(member)
        if len(members) != 1 or members[0].name.removeprefix('./') != 'control' or not members[0].isfile() or members[0].size > 8192:
            raise Error('package_scripts_triggers_or_extra_control_forbidden')
        member = members[0]
        if member.uid != 0 or member.gid != 0 or member.mode != 0o644 or archive.extractfile(member).read() != debian_control(metadata['version'], metadata['architecture']):
            raise Error('noncanonical_or_unsafe_package_control')
    return found


def verify_copy(source, scratch, nocctl, public_key, dpkg_deb):
    source = Path(absolute(source))
    source_fd = open_path(source, os.O_RDONLY | os.O_DIRECTORY)
    try:
        if set(os.listdir(source_fd)) != set(FILES):
            raise Error('exact_signed_release_directory_required')
        copies = {}
        for name in FILES:
            copies[name] = read_at(source_fd, name, MAX_PACKAGE if name.endswith('.deb') else 65536)
    finally:
        os.close(source_fd)
    target = Path(scratch)/('verified-'+str(uuid.uuid4()))
    target.mkdir(mode=0o700)
    for name, raw in copies.items():
        with (target/name).open('xb') as output:
            output.write(raw)
        (target/name).chmod(0o600)
    nocctl.run(['bundle-verify', '--directory', str(target), '--key', str(public_key)])
    manifest = parse(copies['manifest.json'])
    # Verify canonical existing bundle metadata as well as its signature.
    if not isinstance(manifest, dict) or set(manifest) != {'schema_version', 'release', 'created_at', 'files'} or type(manifest['schema_version']) is not int or manifest['schema_version'] != 1 or not isinstance(manifest['release'], str) or not isinstance(manifest['created_at'], str) or not isinstance(manifest['files'], list) or len(manifest['files']) != 2:
        raise Error('noncanonical_bundle_manifest')
    for entry, name in zip(manifest['files'], ['aether-sentinel.deb', 'release.json']):
        if not isinstance(entry, dict) or set(entry) != {'path', 'sha256', 'size'} or entry['path'] != name or type(entry['size']) is not int or entry['size'] != len(copies[name]) or entry['sha256'] != digest(copies[name]):
            raise Error('invalid_bundle_file_binding')
    normalized = {key: manifest[key] for key in ['schema_version', 'release', 'created_at', 'files']}
    normalized['files'] = [{key: entry[key] for key in ['path', 'sha256', 'size']} for entry in manifest['files']]
    if canonical(normalized) != copies['manifest.json']:
        raise Error('noncanonical_bundle_manifest')
    metadata = parse(copies['release.json'])
    validate_metadata(metadata)
    normalized_metadata = {key: metadata[key] for key in ['format', 'version', 'os', 'architecture', 'state_contract', 'payload']}
    normalized_metadata['payload'] = [{key: entry[key] for key in ['path', 'sha256', 'size', 'mode']} for entry in metadata['payload']]
    if canonical(normalized_metadata) != copies['release.json'] or manifest['release'] != PACKAGE+'@'+metadata['version']:
        raise Error('noncanonical_or_mismatched_release_identity')
    payload = package_contents(target/'aether-sentinel.deb', dpkg_deb, metadata)
    for entry in metadata['payload']:
        raw = payload[entry['path']]
        if len(raw) != entry['size'] or digest(raw) != entry['sha256']:
            raise Error('signed_package_payload_mismatch')
    fields = dpkg_deb.run(['--field', str(target/'aether-sentinel.deb'), 'Package', 'Version', 'Architecture']).decode().splitlines()
    expected = ['Package: '+PACKAGE, 'Version: '+metadata['version'], 'Architecture: '+metadata['architecture']]
    if fields != expected:
        raise Error('debian_control_release_mismatch')
    binary = target/'aether-sentinel'
    binary.write_bytes(payload['usr/lib/aether-sentinel/aether-sentinel'])
    binary.chmod(0o700)
    with contextlib.closing(Executable(binary)) as command:
        build = parse(command.run(['version'], timeout=5, limit=4096))
    if build != {'format': 'aether/sentinel-build/v1', 'version': metadata['version'], 'state_contract': STATE, 'os': 'linux', 'architecture': metadata['architecture']}:
        raise Error('native_build_identity_disagrees_with_release')
    # The executable copy is inspection-only and never part of the retained bundle.
    return target, metadata, copies, digest(copies['manifest.json'])


def build(args, scratch, nocctl, dpkg_deb):
    version(args.version)
    out = Path(absolute(args.output))
    if out.exists():
        raise Error('release_output_exists_preserve_existing_artifact')
    private_key = read(args.private_key, private=True)
    if not private_key.startswith(b'-----BEGIN PRIVATE KEY-----'):
        raise Error('private_offline_signer_required')
    stage = Path(scratch)/'package'
    (stage/'DEBIAN').mkdir(parents=True, mode=0o755)
    stage.chmod(0o755)
    binary = stage/'usr/lib/aether-sentinel/aether-sentinel'
    binary.parent.mkdir(parents=True)
    env = {k: v for k, v in os.environ.items() if k.startswith(('GO', 'CGO_', 'TMP')) or k in ('GOPATH', 'PATH')}
    env.update(GOTOOLCHAIN='local', GOMAXPROCS='2', GOFLAGS='-p=2', GOTMPDIR=str(scratch), TMPDIR=str(scratch))
    with contextlib.closing(Executable(args.go)) as go:
        go.run(['-C', str(REPO/'backend'), 'build', '-trimpath', '-buildvcs=false', '-ldflags=-X main.buildVersion='+args.version,
                '-o', str(binary), './cmd/aether-sentinel'], timeout=180, env=env)
    binary.chmod(0o700)
    with contextlib.closing(Executable(binary)) as command:
        identity = parse(command.run(['version'], timeout=5, limit=4096))
    service = stage/'usr/lib/systemd/system/aether-sentinel.service'
    service.parent.mkdir(parents=True)
    service.write_bytes(read(REPO/'deployment/aether-sentinel.service'))
    service.chmod(0o644)
    binary.chmod(0o755)
    for directory in stage.rglob('*'):
        if directory.is_dir():
            directory.chmod(0o755)
    (stage/'DEBIAN/control').write_bytes(debian_control(args.version, identity['architecture']))
    (stage/'DEBIAN/control').chmod(0o644)
    out.mkdir(mode=0o700)
    dpkg_deb.run(['--build', '--root-owner-group', str(stage), str(out/'aether-sentinel.deb')], timeout=60,
                 env={'SOURCE_DATE_EPOCH': str(args.source_date_epoch), 'TMPDIR': str(scratch)})
    (out/'aether-sentinel.deb').chmod(0o644)
    metadata = {'format': FORMAT, 'version': args.version, 'os': 'linux', 'architecture': identity['architecture'], 'state_contract': STATE,
                'payload': [{'path': path, 'sha256': digest(read(stage/path, MAX_PACKAGE)), 'size': (stage/path).stat().st_size, 'mode': mode} for path, mode in sorted(PAYLOAD.items())]}
    (out/'release.json').write_bytes(canonical(metadata))
    (out/'release.json').chmod(0o644)
    key_copy = Path(scratch)/'offline-private.pem'
    key_copy.write_bytes(private_key)
    key_copy.chmod(0o600)
    nocctl.run(['bundle-seal', '--directory', str(out), '--release', PACKAGE+'@'+args.version, '--key', str(key_copy)])
    return {'built': True, 'version': args.version, 'directory': str(out), 'state_contract': STATE, 'qualification': 'unqualified artifact; verify against independently pinned publisher before install'}


def mapped(root, path):
    absolute(path)
    if path == '/':
        raise Error('state_root_forbidden')
    return root/path.lstrip('/')


def installed_matches(root, metadata, absent=False, partial_prior=None):
    for entry in metadata['payload']:
        path = root/entry['path']
        try:
            raw = read(path, MAX_PACKAGE)
            mode = os.stat(path, follow_symlinks=False).st_mode & 0o777
        except FileNotFoundError:
            if absent or partial_prior is not None:
                continue
            return False
        if absent:
            return False
        expected = digest(raw) == entry['sha256'] and mode == entry['mode']
        if not expected and partial_prior is not None:
            old = next(e for e in partial_prior['payload'] if e['path'] == entry['path'])
            expected = digest(raw) == old['sha256'] and mode == old['mode']
        if not expected:
            return False
    return True


def safe_install_paths(root):
    # dpkg uses pathnames: reject replaceable/symlinked destination ancestors.
    paths = {root/path for path in PAYLOAD}
    paths.add(root/'var/lib/dpkg')
    for path in paths:
        for parent in reversed([path, *path.parents]):
            if parent != root and root not in parent.parents:
                continue
            try:
                fd = open_path(parent)
            except FileNotFoundError:
                break
            try:
                s = os.fstat(fd)
                if s.st_uid not in (0, os.geteuid()) or s.st_mode & 0o022:
                    raise Error('unsafe_package_destination')
            finally:
                os.close(fd)


def package_status(root):
    admin = root/'var/lib/dpkg'
    try:
        fd = open_path(admin, os.O_RDONLY | os.O_DIRECTORY)
    except FileNotFoundError:
        return None
    os.close(fd)
    with contextlib.closing(Executable('/usr/bin/dpkg-query')) as query:
        raw = query.run(['--admindir='+str(admin), '--show', '--showformat=${Status}\t${Version}\t${Architecture}\n', PACKAGE], allowed=(0, 1))
    lines = raw.decode().splitlines()
    if len(lines) == 1 and lines[0].startswith('dpkg-query: no packages found matching '):
        return None
    if len(lines) != 1 or len(lines[0].split('\t')) != 3:
        raise Error('package_database_status_unknown')
    status, release, architecture = lines[0].split('\t')
    return status, release, architecture


def database_matches(root, metadata, absent=False):
    current = package_status(root)
    if absent:
        return current is None or current[0] in ('unknown ok not-installed', 'deinstall ok not-installed')
    return current == ('install ok installed', metadata['version'], metadata['architecture'])


def safe_package_database(root, current, prior, target=None, resume=False):
    admin = root/'var/lib/dpkg'
    try:
        directory = open_path(admin/'info', os.O_RDONLY | os.O_DIRECTORY)
    except FileNotFoundError:
        directory = None
    if directory is not None:
        try:
            for name in os.listdir(directory):
                if name.startswith(PACKAGE+'.') or name.startswith(PACKAGE+':'):
                    # Neither old nor target packages may execute installed scripts.
                    if name not in (PACKAGE+'.list', PACKAGE+'.md5sums'):
                        raise Error('unexpected_installed_package_control_file')
                    raw = read_at(directory, name, private=False)
                    if name.endswith('.list'):
                        allowed = {'/.', *('/'+p for p in PAYLOAD)}
                        for path in PAYLOAD:
                            allowed.update('/'+str(p) for p in Path(path).parents if str(p) != '.')
                        lines = raw.decode().splitlines()
                        if not lines or len(lines) != len(set(lines)) or any(line not in allowed for line in lines):
                            raise Error('installed_package_file_list_disagrees_with_signed_payload')
        finally:
            os.close(directory)
    if not resume:
        if not database_matches(root, prior, absent=not current or not current['installed']):
            raise Error('package_database_disagrees_with_retained_receipt')
    else:
        status = package_status(root)
        if status is not None and status[0] not in ('unknown ok not-installed', 'deinstall ok not-installed'):
            possibilities = {(m['version'], m['architecture']) for m in (prior, target) if m is not None}
            if tuple(status[1:]) not in possibilities or status[0] not in ('install ok installed', 'install ok unpacked', 'install ok half-installed', 'install reinstreq half-installed', 'deinstall ok installed', 'deinstall ok half-configured'):
                raise Error('unrelated_or_unsafe_pending_package_database')
    # Prevent taking ownership of files registered to another package.
    if admin.exists():
        with contextlib.closing(Executable('/usr/bin/dpkg-query')) as query:
            for path in PAYLOAD:
                raw = query.run(['--admindir='+str(admin), '--search', '/'+path], allowed=(0, 1))
                for line in raw.decode().splitlines():
                    if line.startswith('dpkg-query: no path found matching pattern '):
                        continue
                    if not line.startswith(PACKAGE+': /'+path):
                        raise Error('package_payload_owned_by_another_package')


@contextlib.contextmanager
def state_locks(root, config_binary, scratch, control):
    config = mapped(root, '/etc/aether-sentinel/sentinel.yaml')
    handles = []
    directories = []
    try:
        if os.path.lexists(config):
            raw = read(config)
            copy = Path(scratch)/('configuration-'+str(uuid.uuid4())+'.yaml')
            copy.write_bytes(raw)
            copy.chmod(0o600)
            with contextlib.closing(Executable(config_binary)) as command:
                view = parse(command.run(['inspect-installation', '--config', str(copy)], timeout=5, limit=8192))
            if not isinstance(view, dict) or set(view) != {'format', 'state_contract', 'locks'} or view['format'] != 'aether/sentinel-installation/v1' or view['state_contract'] != STATE or not isinstance(view['locks'], list) or not 2 <= len(view['locks']) <= 4:
                raise Error('invalid_native_installation_view')
            identity_held = False
            for index, item in enumerate(view['locks']):
                if not isinstance(item, dict) or set(item) != {'directory', 'name'} or not isinstance(item['directory'], str) or not isinstance(item['name'], str) or item['name'] not in ('instance.lock', '.collector.lock'):
                    raise Error('invalid_native_state_lock')
                path = mapped(root, item['directory'])
                if path == control or path in control.parents or control in path.parents:
                    raise Error('release_control_overlaps_endpoint_state')
                try:
                    directory = open_path(path, os.O_RDONLY | os.O_DIRECTORY)
                except FileNotFoundError:
                    if index != 0 and identity_held:
                        continue
                    raise Error('configured_identity_directory_missing_preserve_state')
                s = os.fstat(directory)
                owner = os.geteuid() if root != Path('/') else pwd.getpwnam('aether-sentinel').pw_uid
                if s.st_mode & 0o077 or s.st_uid != owner:
                    os.close(directory)
                    raise Error('unsafe_state_directory')
                directories.append((path, directory))
                try:
                    fd = os.open(item['name'], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=directory)
                except FileNotFoundError:
                    if index != 0 and identity_held and not os.listdir(directory):
                        continue
                    raise Error('missing_used_state_lock_preserve_state')
                s = os.fstat(fd)
                if not stat.S_ISREG(s.st_mode) or s.st_mode & 0o077 or s.st_nlink != 1 or s.st_uid != owner:
                    os.close(fd)
                    raise Error('unsafe_state_lock')
                try:
                    fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError:
                    os.close(fd)
                    raise Error('collector_instance_active_preserve_state')
                handles.append((directory, item['name'], fd))
                identity_held |= index == 0
            if read(config) != raw:
                raise Error('configuration_changed_during_lock_inspection')
        elif mapped(root, '/var/lib/aether-sentinel').exists() and os.listdir(mapped(root, '/var/lib/aether-sentinel')):
            raise Error('configuration_missing_with_retained_state')
        for path, directory in directories:
            check = open_path(path, os.O_RDONLY | os.O_DIRECTORY)
            try:
                if (os.fstat(check).st_dev, os.fstat(check).st_ino) != (os.fstat(directory).st_dev, os.fstat(directory).st_ino):
                    raise Error('state_directory_replaced')
            finally:
                os.close(check)
        for directory, name, fd in handles:
            s = os.stat(name, dir_fd=directory, follow_symlinks=False)
            if (s.st_dev, s.st_ino) != (os.fstat(fd).st_dev, os.fstat(fd).st_ino):
                raise Error('state_lock_replaced')
        yield
    finally:
        for _, _, fd in reversed(handles):
            os.close(fd)
        for _, fd in reversed(directories):
            os.close(fd)


def stopped(root, disposable):
    if disposable:
        return
    if root != Path('/') or os.geteuid() != 0:
        raise Error('production_root_requires_root_account')
    with contextlib.closing(Executable('/usr/bin/systemctl')) as systemctl:
        raw = systemctl.run(['show', '--no-pager', '--property=LoadState,ActiveState,SubState,MainPID,ControlGroup', '--', 'aether-sentinel.service'], allowed=(0, 1))
    fields = dict(line.split('=', 1) for line in raw.decode().splitlines() if '=' in line)
    if fields.get('ActiveState') != 'inactive' or fields.get('SubState') != 'dead' or fields.get('MainPID') != '0':
        raise Error('managed_service_must_be_stopped_and_reaped')
    group = fields.get('ControlGroup')
    if group:
        absolute(group)
        fd = open_path('/sys/fs/cgroup'+group+'/cgroup.events')
        try:
            s = os.fstat(fd)
            if not stat.S_ISREG(s.st_mode) or s.st_uid != 0:
                raise Error('managed_cgroup_inspection_unsafe')
            events = os.read(fd, 4097)
            if len(events) > 4096 or dict(line.split() for line in events.decode().splitlines()).get('populated') != '0':
                raise Error('managed_service_has_unreaped_processes')
        finally:
            os.close(fd)


def recheck_control(control, directory, guard):
    fd = open_path(control, os.O_RDONLY | os.O_DIRECTORY)
    try:
        a, b = os.fstat(fd), os.fstat(directory)
        s, locked = os.stat('operation.lock', dir_fd=directory, follow_symlinks=False), os.fstat(guard)
        if (a.st_dev, a.st_ino) != (b.st_dev, b.st_ino) or (s.st_dev, s.st_ino) != (locked.st_dev, locked.st_ino):
            raise Error('release_control_or_guard_replaced')
    finally:
        os.close(fd)


def cache_release(control, copies, metadata, manifest_hash):
    name = metadata['version']+'-'+manifest_hash
    target = control/'cache'/name
    if target.exists():
        if set(os.listdir(target)) != set(FILES) or any(read(target/path, MAX_PACKAGE) != raw for path, raw in copies.items()):
            raise Error('retained_signed_release_conflict')
        return name
    if len(os.listdir(control/'cache')) >= 64:
        raise Error('retained_release_capacity_review_required')
    staging = control/'cache'/('.staging-'+str(uuid.uuid4()))
    staging.mkdir(mode=0o700)
    fd = open_path(staging, os.O_RDONLY | os.O_DIRECTORY)
    try:
        for path, raw in copies.items():
            publish(fd, path, raw)
        os.fsync(fd)
    finally:
        os.close(fd)
    fd = open_path(control/'cache', os.O_RDONLY | os.O_DIRECTORY)
    try:
        libc = ctypes.CDLL(None, use_errno=True)
        rename = libc.renameat2
        rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
        rename.restype = ctypes.c_int
        if rename(fd, staging.name.encode(), fd, name.encode(), 1):
            error = ctypes.get_errno()
            raise OSError(error, os.strerror(error))
        os.fsync(fd)
    finally:
        os.close(fd)
    return name


def uuid_valid(value):
    try:
        return isinstance(value, str) and str(uuid.UUID(value)) == value
    except ValueError:
        return False


def validate_receipt(value):
    if not isinstance(value, dict) or set(value) != {'format', 'installed', 'cache', 'publisher_sha256', 'operation_id', 'highest_version'} or value['format'] != 'aether/sentinel-installed-release/v1' or type(value['installed']) is not bool or not isinstance(value['cache'], str) or not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+-[a-f0-9]{64}', value['cache']) or not isinstance(value['publisher_sha256'], str) or not re.fullmatch('[a-f0-9]{64}', value['publisher_sha256']) or not uuid_valid(value['operation_id']):
        raise Error('invalid_retained_installation_receipt')
    if version(value['highest_version']) < version(value['cache'].split('-')[0]):
        raise Error('invalid_retained_version_high_water')


def verify_retained(control, name, scratch, nocctl, public_key, dpkg_deb):
    result = verify_copy(control/'cache'/name, scratch, nocctl, public_key, dpkg_deb)
    if name != result[1]['version']+'-'+result[3]:
        raise Error('retained_cache_name_disagrees_with_signature')
    return result


def receipt(control):
    try:
        raw = read(control/'current.json', private=True)
    except FileNotFoundError:
        return None, b''
    value = parse(raw)
    validate_receipt(value)
    return value, raw


def operate(args, scratch, nocctl, public_key, dpkg_deb):
    root = Path(absolute(args.root))
    root_fd = open_path(root, os.O_RDONLY | os.O_DIRECTORY)
    os.close(root_fd)
    if args.disposable_root and (root == Path('/') or os.geteuid() == 0):
        raise Error('disposable_root_requires_nonroot_private_root')
    if args.disposable_root:
        s = os.stat(root, follow_symlinks=False)
        if s.st_uid != os.geteuid() or s.st_mode & 0o077:
            raise Error('disposable_root_must_be_private_and_owned')
    stopped(root, args.disposable_root)
    safe_install_paths(root)
    control = mapped(root, '/var/lib/aether-sentinel-release')
    directory = private_dir(control)
    guard = os.open('operation.lock', os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, 0o600, dir_fd=directory)
    try:
        s = os.fstat(guard)
        if not stat.S_ISREG(s.st_mode) or s.st_uid != os.geteuid() or s.st_mode & 0o077 or s.st_nlink != 1:
            raise Error('unsafe_release_operation_lock')
        fcntl.flock(guard, fcntl.LOCK_EX | fcntl.LOCK_NB)
        for name in ['cache', 'history']:
            fd = private_dir(control/name)
            os.close(fd)
        current, current_raw = receipt(control)
        publisher = digest(read(public_key))
        prior_metadata = None
        if current:
            if current['publisher_sha256'] != publisher:
                raise Error('publisher_change_requires_separate_review')
            _, prior_metadata, _, _ = verify_retained(control, current['cache'], scratch, nocctl, public_key, dpkg_deb)
        try:
            pending_raw = read(control/'pending.json', private=True)
        except FileNotFoundError:
            pending_raw = None
        if pending_raw is not None:
            if args.action != 'resume':
                raise Error('pending_release_operation_requires_explicit_resume')
            pending = parse(pending_raw)
            if not isinstance(pending, dict) or set(pending) != {'format', 'operation_id', 'action', 'prior_sha256', 'prior', 'target', 'receipt'} or pending['format'] != 'aether/sentinel-release-operation/v1' or not isinstance(pending['action'], str) or pending['action'] not in ('install', 'rollback', 'uninstall') or not uuid_valid(pending['operation_id']):
                raise Error('invalid_pending_release_operation')
            validate_receipt(pending['receipt'])
            previous = pending['prior']
            if previous is not None:
                validate_receipt(previous)
                if previous['publisher_sha256'] != publisher:
                    raise Error('pending_prior_publisher_changed')
                _, prior_metadata, _, _ = verify_retained(control, previous['cache'], scratch, nocctl, public_key, dpkg_deb)
            else:
                prior_metadata = None
            if digest(canonical(previous) if previous else b'') != pending['prior_sha256']:
                raise Error('pending_prior_receipt_binding_changed')
            if pending['target'] != pending['receipt']['cache'] or not isinstance(pending['prior_sha256'], str) or not re.fullmatch('[a-f0-9]{64}', pending['prior_sha256']):
                raise Error('invalid_pending_prior_or_target')
            expected_current = canonical(pending['receipt'])
            if digest(current_raw) != pending['prior_sha256'] and current_raw != expected_current:
                raise Error('pending_prior_installation_changed')
            target, metadata, _, _ = verify_retained(control, pending['target'], scratch, nocctl, public_key, dpkg_deb)
            if pending['receipt']['cache'] != pending['target'] or pending['receipt']['publisher_sha256'] != publisher or pending['receipt']['operation_id'] != pending['operation_id'] or pending['receipt']['installed'] != (pending['action'] != 'uninstall'):
                raise Error('pending_receipt_binding_changed')
            action = pending['action']
            expected_high = max(version(previous['highest_version']) if previous else (0, 0, 0), version(metadata['version']))
            if version(pending['receipt']['highest_version']) != expected_high:
                raise Error('pending_version_high_water_changed')
        else:
            if args.action == 'resume':
                raise Error('no_pending_release_operation')
            action = args.action
            if action in ('rollback', 'uninstall') and (not current or not current['installed']):
                raise Error('installed_signed_release_required')
            if action == 'uninstall':
                target, metadata, copies, manifest_hash = verify_retained(control, current['cache'], scratch, nocctl, public_key, dpkg_deb)
            else:
                target, metadata, copies, manifest_hash = verify_copy(args.release, scratch, nocctl, public_key, dpkg_deb)
                if action == 'rollback' and not (control/'cache'/(metadata['version']+'-'+manifest_hash)).is_dir():
                    raise Error('rollback_requires_exact_retained_signed_release')
            if current and current['installed']:
                if not installed_matches(root, prior_metadata):
                    raise Error('installed_bytes_changed_preserve_pending_and_state')
                if action == 'install' and version(metadata['version']) <= version(prior_metadata['version']):
                    raise Error('update_requires_increasing_release_version')
                if action == 'rollback' and version(metadata['version']) >= version(prior_metadata['version']):
                    raise Error('rollback_requires_prior_compatible_version')
            elif any((root/path).exists() or (root/path).is_symlink() for path in PAYLOAD):
                raise Error('untracked_installation_preserve_existing_files')
            if action == 'install' and current and version(metadata['version']) < version(current['highest_version']):
                raise Error('install_below_retained_version_high_water_requires_explicit_rollback')
            cache = cache_release(control, copies, metadata, manifest_hash)
            identifier = str(uuid.uuid4())
            next_receipt = {'format': 'aether/sentinel-installed-release/v1', 'installed': action != 'uninstall', 'cache': cache,
                            'publisher_sha256': publisher, 'operation_id': identifier,
                            'highest_version': '.'.join(str(p) for p in max(version(current['highest_version']) if current else (0, 0, 0), version(metadata['version'])))}
            pending = {'format': 'aether/sentinel-release-operation/v1', 'operation_id': identifier, 'action': action,
                       'prior_sha256': digest(current_raw), 'prior': current, 'target': cache, 'receipt': next_receipt}
            pending_raw = canonical(pending)
        # Resume can complete only files matching the exact signed old/new releases.
        if args.action == 'resume' and not installed_matches(root, metadata, partial_prior=prior_metadata or metadata):
            raise Error('unknown_installed_bytes_require_independent_reconciliation')
        inspection_binary = target/'aether-sentinel'
        with state_locks(root, inspection_binary, scratch, control):
            stopped(root, args.disposable_root)
            recheck_control(control, directory, guard)
            safe_install_paths(root)
            safe_package_database(root, current, prior_metadata, metadata, args.action == 'resume')
            if args.action != 'resume':
                publish(directory, 'pending.json', pending_raw)
            with contextlib.closing(Executable('/usr/bin/dpkg')) as dpkg:
                flags = ['--root='+str(root), '--no-triggers']
                if args.disposable_root:
                    flags.append('--force-not-root')
                if action == 'uninstall':
                    dpkg.run([*flags, '--remove', PACKAGE], timeout=60)
                else:
                    dpkg.run([*flags, '--install', str(target/'aether-sentinel.deb')], timeout=60)
            if not installed_matches(root, metadata, absent=action == 'uninstall') or not database_matches(root, metadata, absent=action == 'uninstall'):
                raise Error('installed_outcome_unconfirmed_preserve_pending')
            recheck_control(control, directory, guard)
            new_raw = canonical(pending['receipt'])
            publish(directory, 'current.json', new_raw, replace=True)
            history = open_path(control/'history', os.O_RDONLY | os.O_DIRECTORY)
            try:
                try:
                    publish(history, pending['operation_id']+'.json', pending_raw)
                except FileExistsError:
                    if read(control/'history'/(pending['operation_id']+'.json'), private=True) != pending_raw:
                        raise Error('release_history_conflict')
            finally:
                os.close(history)
            os.unlink('pending.json', dir_fd=directory)
            os.fsync(directory)
        return {'action': action, 'version': metadata['version'], 'installed': action != 'uninstall', 'confirmed': True,
                'root': str(root), 'mutable_state_changed': False, 'service_started': False, 'operation_id': pending['operation_id']}
    finally:
        os.close(guard)
        os.close(directory)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--nocctl', required=True, help='Separately trusted absolute nocctl ELF path')
    sub = parser.add_subparsers(dest='action', required=True)
    b = sub.add_parser('build')
    for flag in ['version', 'output', 'private-key', 'go']:
        b.add_argument('--'+flag, required=True)
    b.add_argument('--source-date-epoch', type=int, default=0)
    v = sub.add_parser('verify')
    v.add_argument('--release', required=True)
    v.add_argument('--public-key', required=True)
    for action in ['install', 'rollback', 'uninstall', 'resume']:
        p = sub.add_parser(action)
        p.add_argument('--root', required=True)
        p.add_argument('--public-key', required=True)
        p.add_argument('--disposable-root', action='store_true', help='Non-root isolated dpkg tree; never contacts host systemd')
        p.add_argument('--apply', action='store_true', required=True, help='Explicitly execute the prepared package operation')
        if action in ('install', 'rollback'):
            p.add_argument('--release', required=True)
    args = parser.parse_args()
    try:
        with tempfile.TemporaryDirectory(prefix='sentinel-release-') as scratch:
            with contextlib.closing(Executable(args.nocctl)) as nocctl, contextlib.closing(Executable('/usr/bin/dpkg-deb')) as dpkg_deb:
                if args.action == 'build':
                    if args.source_date_epoch < 0:
                        raise Error('source_date_epoch_invalid')
                    result = build(args, scratch, nocctl, dpkg_deb)
                else:
                    public = Path(scratch)/'publisher.pem'
                    public.write_bytes(read(args.public_key))
                    public.chmod(0o600)
                    if args.action == 'verify':
                        _, metadata, _, manifest_hash = verify_copy(args.release, scratch, nocctl, public, dpkg_deb)
                        result = {'verified': True, 'version': metadata['version'], 'manifest_sha256': manifest_hash, 'state_contract': STATE, 'qualification': 'signature/content verified only'}
                    else:
                        result = operate(args, scratch, nocctl, public, dpkg_deb)
                print(json.dumps(result))
        return 0
    except (Error, OSError, ValueError, KeyError, TypeError, tarfile.TarError, subprocess.SubprocessError) as error:
        print(json.dumps({'confirmed': False, 'error': str(error), 'preserve_state_and_pending': True}))
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
