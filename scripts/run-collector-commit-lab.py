#!/usr/bin/env python3
"""Freeze and archive source, then run the disposable commit/crash recovery lab."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def source_files(root):
    paths = [root / 'backend/go.mod', root / 'backend/go.sum', root / 'deployment/monitoring-loop.lab.yaml']
    paths += list((root / 'backend').rglob('*.go'))
    # Embedded mappings and schema test fixtures are build inputs too.
    paths += list((root / 'backend').rglob('*.sql'))
    paths += list((root / 'backend').rglob('*.json'))
    paths += list((root / 'scripts').glob('*.py'))
    candidate = root / 'third_party/telegraf-wal'
    if candidate.is_dir():
        paths += [path for path in candidate.rglob('*') if path.is_file()
                  and (path.suffix == '.go' or path.name in ('go.mod', 'go.sum', 'LICENSE', 'UPSTREAM.json'))]
    return sorted(set(paths))


def freeze(root, destination):
    paths = source_files(root)
    before = {str(path.relative_to(root)): digest(path) for path in paths}
    for path in paths:
        if path.is_symlink():
            raise ValueError('source symlinks are not accepted in qualification snapshots')
        target = destination / path.relative_to(root)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(path, target)
        target.chmod(0o444)
    after = {str(path.relative_to(root)): digest(path) for path in source_files(root)}
    copied = {name: digest(destination / name) for name in before}
    if before != after or before != copied:
        raise ValueError('source changed while freezing; no qualification attempted')
    return before


def archive(destination, manifest, path):
    with path.open('xb') as output:
        with gzip.GzipFile(filename='', mode='wb', fileobj=output, mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode='w') as bundle:
                for name in sorted(manifest):
                    source = destination / name
                    info = tarfile.TarInfo(name)
                    info.size = source.stat().st_size
                    info.mode = 0o444
                    info.uid = info.gid = info.mtime = 0
                    with source.open('rb') as stream:
                        bundle.addfile(info, stream)


def terminate(signum, frame):
    raise KeyboardInterrupt


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run', action='store_true')
    parser.add_argument('--race', action='store_true')
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--vm-image', default='victoriametrics/victoria-metrics:v1.154.0')
    args = parser.parse_args(argv)
    if not args.run:
        parser.error('--run is required to create a disposable lab')
    evidence = args.evidence.resolve()
    snapshot_record = evidence.with_name(evidence.name + '.snapshot.json')
    source_archive = evidence.with_name(evidence.name + '.source.tar.gz')
    if any(path.exists() for path in (evidence, snapshot_record, source_archive, evidence.with_name(evidence.name + '.lab.json'))):
        parser.error('evidence or companion files exist; choose a new path')
    evidence.parent.mkdir(parents=True, exist_ok=True)
    launcher_hash = digest(Path(__file__))
    record = {'format': 'collector-commit-source-snapshot-v1', 'production_ready': False,
              'launcher_sha256': launcher_hash, 'runner_exit_code': None,
              'snapshot_unchanged': False, 'cleanup_complete': False}
    process = None
    code = 1
    try:
        with tempfile.TemporaryDirectory(prefix='noc-commit-snapshot-') as folder:
            frozen = Path(folder)
            manifest = freeze(ROOT, frozen)
            archive(frozen, manifest, source_archive)
            record.update(source_sha256=manifest, source_archive=str(source_archive),
                          source_archive_sha256=digest(source_archive))
            command = [sys.executable, str(frozen / 'scripts/run-collector-lab.py'), '--run',
                       '--scenario', 'commit-recovery', '--evidence', str(evidence), '--vm-image', args.vm_image]
            if args.race:
                command.append('--race')
            process = subprocess.Popen(command, start_new_session=True)
            try:
                code = process.wait(timeout=390)
            except (KeyboardInterrupt, subprocess.TimeoutExpired):
                os.killpg(process.pid, signal.SIGINT)
                try:
                    process.wait(timeout=25)
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait(timeout=10)
                raise
            record['runner_exit_code'] = code
            record['snapshot_unchanged'] = manifest == {name: digest(frozen / name) for name in manifest}
            profile = json.loads(evidence.with_name(evidence.name + '.lab.json').read_text())
            result = json.loads(evidence.read_text())
            record['cleanup_complete'] = profile.get('cleanup_complete') is True
            record['qualification_passed'] = (code == 0 and result.get('command_exit_code') == 0
                and result.get('component_path_passed') is True and profile.get('runner_exit_code') == 0
                and profile.get('launcher_source_unchanged') is True and record['cleanup_complete']
                and record['snapshot_unchanged'])
            if not record['qualification_passed']:
                code = 1
    except (OSError, ValueError, subprocess.TimeoutExpired, KeyboardInterrupt):
        record['qualification_passed'] = False
        record['failure'] = 'snapshot or disposable lab did not complete cleanly; no qualification'
        code = 1
    record['launcher_unchanged'] = digest(Path(__file__)) == launcher_hash
    if not record['launcher_unchanged']:
        code = 1
        record['qualification_passed'] = False
    with snapshot_record.open('x') as stream:
        json.dump(record, stream, indent=2)
        stream.write('\n')
    print('Frozen source/lab ' + ('passed' if code == 0 else 'failed') + ': ' + str(snapshot_record))
    return code


if __name__ == '__main__':
    signal.signal(signal.SIGTERM, terminate)
    raise SystemExit(main())
