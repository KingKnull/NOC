#!/usr/bin/env python3
"""Private vendor backup/restore operations for the isolated roadmap drill.

This is qualification tooling, not a production recovery command. Requires the
launcher's private settings and creates only predeclared disposable containers.
Credentials stay in files/in-process headers; no shell or operational target.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import tarfile
import time
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def save(path, value):
    with open(path, 'x', opener=lambda name, flags: os.open(name, flags, 0o600)) as stream:
        json.dump(value, stream, indent=2)
        stream.write('\n')


def inventory(directory):
    files, total = {}, 0
    for parent, directories, names in os.walk(directory, followlinks=False):
        for name in directories + names:
            path = Path(parent) / name
            info = path.lstat()
            if stat.S_ISLNK(info.st_mode) or not (stat.S_ISDIR(info.st_mode) or stat.S_ISREG(info.st_mode)):
                raise RuntimeError('store artifact contains unsupported filesystem object')
        for name in names:
            path = Path(parent) / name
            total += path.stat().st_size
            if total > 256 << 20 or len(files) >= 100000:
                raise RuntimeError('controlled store artifact exceeds declared lab bound')
            files[str(path.relative_to(directory))] = {'bytes': path.stat().st_size, 'sha256': digest(path)}
    return dict(sorted(files.items()))


class Lab:
    def __init__(self, settings, expected=None):
        self.settings = settings
        self.expected = expected
        self.root = Path(settings['directory']).resolve()
        if self.root.parent != Path('/var/tmp') or not self.root.name.startswith('noc-multistore-'):
            raise RuntimeError('private disposable lab root required')
        for component in ('vm', 'vl', 'backup', 'restore'):
            if not re.fullmatch(r'sha256:[0-9a-f]{64}', settings['images'][component]):
                raise RuntimeError('immutable cached image identity required')
        for name in settings['containers'].values():
            if not re.fullmatch(r'noc-multistore-[a-f0-9]{16}-[a-z-]+', name):
                raise RuntimeError('predeclared disposable container identity required')
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())

    def request(self, component, path, body=None, target=False):
        url = self.settings['origins'][component + ('_target' if target else '_source')]
        parsed = urllib.parse.urlparse(url)
        if parsed.scheme != 'http' or parsed.hostname != '127.0.0.1' or not parsed.port or parsed.path:
            raise RuntimeError('literal loopback private store origin required')
        request = urllib.request.Request(url + path, data=body)
        secret = self.settings['passwords'][component]
        request.add_header('Authorization', 'Basic ' + base64.b64encode(('noc:' + secret).encode()).decode())
        if body is not None:
            request.add_header('Content-Type', 'application/json')
        with self.http.open(request, timeout=20) as response:
            data = response.read((8 << 20) + 1)
        if len(data) > 8 << 20:
            raise RuntimeError('controlled store response exceeded lab bound')
        return data

    def command(self, label, argv):
        path = Path(self.settings['evidence']) / (label + '.log')
        record = {'label': label, 'argv': argv, 'exit_code': None, 'timed_out': False}
        try:
            with path.open('xb') as output:
                result = subprocess.run(argv, stdout=output, stderr=subprocess.STDOUT, timeout=90)
            record['exit_code'] = result.returncode
            if result.returncode:
                raise RuntimeError('owned vendor operation failed: ' + label)
        except subprocess.TimeoutExpired:
            record['timed_out'] = True
            raise
        finally:
            save(path.with_suffix('.command.json'), record)

    def start(self, component, target=False, incomplete=False):
        suffix = 'incomplete' if incomplete else ('target' if target else 'source')
        directory = self.root / (component + '-' + suffix)
        directory.mkdir(mode=0o700, exist_ok=True)
        port = self.settings['ports'][component + '_' + suffix]
        internal = '8428' if component == 'vm' else '9428'
        argv = ['docker', 'run', '--detach', '--pull=never', '--name', self.settings['containers'][component + '_' + suffix],
                '--read-only', '--cap-drop=ALL', '--security-opt=no-new-privileges:true',
                '--user', f'{os.getuid()}:{os.getgid()}', '--cpus=1', '--memory=384m', '--pids-limit=128',
                '--tmpfs', '/tmp:size=16m', '--publish', f'127.0.0.1:{port}:{internal}',
                '--mount', f'type=bind,src={directory},dst=/storage',
                '--mount', f'type=bind,src={self.root / (component + ".secret")},dst=/run/lab/store.secret,readonly',
                self.settings['images'][component], '-storageDataPath=/storage', '-retentionPeriod=3d',
                '-httpAuth.username=noc', '-httpAuth.password=file:///run/lab/store.secret', '-memory.allowedBytes=67108864']
        if component == 'vm':
            argv += ['-dedup.minScrapeInterval=1ms']
        else:
            argv += ['-futureRetention=2d', '-storage.minFreeDiskSpaceBytes=0', '-defaultParallelReaders=2', '-search.maxQueryDuration=10s']
        self.command(component + '-' + suffix + '-start', argv)
        url = f'http://127.0.0.1:{port}'
        deadline = time.monotonic() + 40
        while time.monotonic() < deadline:
            try:
                request = urllib.request.Request(url + '/metrics')
                request.add_header('Authorization', 'Basic ' + base64.b64encode(('noc:' + self.settings['passwords'][component]).encode()).decode())
                with self.http.open(request, timeout=2) as response:
                    if b'vm_app_version{' in response.read(4 << 20):
                        return
            except OSError:
                pass
            time.sleep(0.25)
        raise RuntimeError('owned store readiness deadline exceeded')

    def metric_census(self, target=False):
        query = urllib.parse.urlencode({'match[]': '{__name__!=""}'})
        raw = self.request('vm', '/api/v1/export?' + query, target=target)
        rows = [json.loads(line) for line in raw.splitlines() if line]
        rows.sort(key=lambda row: json.dumps(row['metric'], sort_keys=True, separators=(',', ':')))
        normalized = json.dumps(rows, sort_keys=True, separators=(',', ':')).encode()
        return {'series': len(rows), 'samples': sum(len(row['values']) for row in rows), 'sha256': hashlib.sha256(normalized).hexdigest(), 'rows': rows}

    def capture(self):
        metrics = self.metric_census()
        if metrics['samples'] == 0:
            raise RuntimeError('empty metric backup cannot qualify recovery')
        snapshot = json.loads(self.request('vm', '/snapshot/create'))
        name = snapshot.get('snapshot', '')
        if snapshot.get('status') != 'ok' or not re.fullmatch(r'[A-Za-z0-9_-]{1,128}', name):
            raise RuntimeError('invalid metric snapshot identity')
        backup = self.root / 'vm-backup'
        backup.mkdir(mode=0o700)
        self.command('vm-vendor-backup', ['docker', 'run', '--rm', '--pull=never', '--network=none',
             '--name', self.settings['containers']['backup'], '--read-only', '--cap-drop=ALL', '--user', f'{os.getuid()}:{os.getgid()}',
             '--cpus=1', '--memory=256m', '--pids-limit=64', '--tmpfs', '/tmp:size=16m',
             '--mount', f'type=bind,src={self.root / "vm-source"},dst=/storage,readonly',
             '--mount', f'type=bind,src={backup},dst=/backup', self.settings['images']['backup'],
             '-storageDataPath=/storage', '-snapshotName=' + name, '-dst=fs:///backup', '-concurrency=1', '-httpListenAddr='])
        partitions = json.loads(self.request('vl', '/internal/partition/list', b''))
        if not isinstance(partitions, list) or len(partitions) < 2:
            raise RuntimeError('two populated log partitions required for this drill')
        destination = self.root / 'vl-backup'
        destination.mkdir(mode=0o700)
        captured = []
        for partition in partitions:
            day = partition if isinstance(partition, str) else partition.get('name', '')
            if not re.fullmatch(r'[0-9]{8}', day):
                raise RuntimeError('invalid log partition identity')
            paths = json.loads(self.request('vl', '/internal/partition/snapshot/create?partition_prefix=' + day, b''))
            if not isinstance(paths, list) or len(paths) != 1 or not isinstance(paths[0], str) or not paths[0].startswith('/storage/'):
                raise RuntimeError('invalid per-day snapshot response')
            source = (self.root / 'vl-source' / paths[0][len('/storage/'):]).resolve()
            if not source.is_relative_to(self.root / 'vl-source') or not source.is_dir():
                raise RuntimeError('snapshot escaped owned storage root')
            before = inventory(source)
            shutil.copytree(source, destination / day)
            after = inventory(destination / day)
            if before != after or before != inventory(source):
                raise RuntimeError('copied log snapshot differs from frozen source')
            captured.append({'day': day, 'snapshot_path': paths[0], 'inventory': before})
        result = {'format': 'multistore-lab-store-backup-v1', 'metrics': metrics, 'vm_snapshot': name,
                  'vm_backup_files': inventory(backup), 'vl_partitions': sorted(captured, key=lambda row: row['day']),
                  'vl_backup_files': inventory(destination), 'images': self.settings['images'], 'production_release': False}
        save(Path(self.settings['evidence']) / 'store-backup.json', result)
        # Retain the actual vendor backups as private evidence, with no keys or
        # credentials. Inventory rejects symlinks/special files before archiving.
        path = Path(self.settings['evidence']) / 'vendor-store-backups.tar.gz'
        with path.open('xb') as output, tarfile.open(fileobj=output, mode='w:gz') as archive:
            archive.add(backup, arcname='vm-backup', recursive=True)
            archive.add(destination, arcname='vl-backup', recursive=True)
        return result

    def restore(self):
        backup = self.verified_backup()
        if inventory(self.root / 'vm-backup') != backup['vm_backup_files'] or inventory(self.root / 'vl-backup') != backup['vl_backup_files']:
            raise RuntimeError('store backup differs from independently recorded inventory')
        target = self.root / 'vm-target'
        target.mkdir(mode=0o700)
        self.command('vm-vendor-restore', ['docker', 'run', '--rm', '--pull=never', '--network=none',
             '--name', self.settings['containers']['restore'], '--read-only', '--cap-drop=ALL', '--user', f'{os.getuid()}:{os.getgid()}',
             '--cpus=1', '--memory=256m', '--pids-limit=64', '--tmpfs', '/tmp:size=16m',
             '--mount', f'type=bind,src={self.root / "vm-backup"},dst=/backup,readonly',
             '--mount', f'type=bind,src={target},dst=/storage', self.settings['images']['restore'],
             '-src=fs:///backup', '-storageDataPath=/storage', '-concurrency=1', '-httpListenAddr='])
        target = self.root / 'vl-target' / 'partitions'
        target.mkdir(parents=True, mode=0o700)
        for partition in backup['vl_partitions']:
            shutil.copytree(self.root / 'vl-backup' / partition['day'], target / partition['day'])
            if inventory(target / partition['day']) != partition['inventory']:
                raise RuntimeError('restored per-day snapshot bytes differ')
        self.start('vm', target=True)
        self.start('vl', target=True)
        restored = self.metric_census(target=True)
        if restored['sha256'] != backup['metrics']['sha256']:
            raise RuntimeError('actual restored metric values/timestamps/series differ')
        return {'format': 'multistore-lab-store-restore-v1', 'metrics': restored,
                'partitions': [row['day'] for row in backup['vl_partitions']], 'raw_backup_inventories_verified': True,
                'actual_vendor_restore': True, 'release_supported': False}

    def inconsistent(self):
        # Deliberately populate only one restored partition in a third stopped
        # target. The caller checks actual missing records; no fixture re-index.
        backup = self.verified_backup()
        target = self.root / 'vl-incomplete' / 'partitions'
        target.mkdir(parents=True, mode=0o700)
        partition = backup['vl_partitions'][0]
        shutil.copytree(self.root / 'vl-backup' / partition['day'], target / partition['day'])
        self.start('vl', incomplete=True)
        return {'missing_partitions': [row['day'] for row in backup['vl_partitions'][1:]], 'restored_partitions': [partition['day']]}

    def verified_backup(self):
        path = Path(self.settings['evidence']) / 'store-backup.json'
        if not self.expected or not re.fullmatch(r'[0-9a-f]{64}', self.expected) or digest(path) != self.expected:
            raise RuntimeError('independently retained store manifest digest required')
        backup = json.loads(path.read_text())
        if backup.get('format') != 'multistore-lab-store-backup-v1' or backup.get('images') != self.settings['images']:
            raise RuntimeError('store backup image/format binding differs')
        return backup


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--settings', required=True, type=Path)
    parser.add_argument('--action', required=True, choices=['start-source', 'capture', 'restore', 'inconsistent'])
    parser.add_argument('--expected-sha256')
    args = parser.parse_args()
    previous = os.umask(0o077)
    try:
        lab = Lab(json.loads(args.settings.read_text()), args.expected_sha256)
        if args.action == 'start-source':
            lab.start('vm'); lab.start('vl'); result = {'owned_sources_ready': True}
        else:
            result = getattr(lab, args.action)()
        print(json.dumps(result))
        return 0
    except Exception as error:
        print('Owned multi-store operation failed: ' + str(error), file=__import__('sys').stderr)
        return 1
    finally:
        os.umask(previous)


if __name__ == '__main__':
    raise SystemExit(main())
