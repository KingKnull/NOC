#!/usr/bin/env python3
"""Grant read-only access to this host's log files, never firewall rules.

Run --dry-run for review; sudo is required for --apply. No credentials accepted.
Only /var/log text-log families and persistent journals are selected. Existing
ACLs are retained; the added named-user ACL also applies to future rotations in
selected service/journal directories. Services can override inherited ACL masks;
the collector must continue reporting unavailable inputs explicitly.
"""
import argparse
import os
from pathlib import Path
import pwd
import re
import stat
import subprocess

LOG = Path('/var/log')
SERVICES = ('apt', 'nginx', 'postgresql', 'cups', 'zabbix', 'vmware', 'libvirt', 'openvpn', 'runit', 'telegraf',
            'clickhouse-server', 'clickhouse-keeper', 'forticlient', 'gdm3',
            'opensearch', 'speech-dispatcher')
TOP = re.compile(r'^(syslog|auth\.log|kern\.log|ufw\.log|dpkg\.log|daemon\.log|messages|debug|boot\.log|alternatives\.log|dmesg|vnetlib|Xorg\.\d+\.log)([.\d-]*(\.gz|\.xz)?)?$')
TEXT = re.compile(r'^.*(?:\.log|_log)(?:[.\d-]*(?:\.gz|\.xz)?)?$')

def selected(path):
    relative = path.relative_to(LOG)
    if len(relative.parts) == 1:
        return bool(TOP.fullmatch(path.name))
    if relative.parts[0] == 'installer':
        return len(relative.parts) == 2 and (path.name in ('syslog', 'partman', 'hardware-summary', 'firmware-summary', 'status') or bool(re.fullmatch(r'Xorg.*\.log', path.name)))
    if relative.parts[0] == 'apt':
        return bool(re.fullmatch(r'(history|term)\.log(?:\.\d+)?(?:\.gz|\.xz)?', path.name))
    return relative.parts[0] in SERVICES and (bool(TEXT.fullmatch(path.name)) or relative.parts[0] == 'runit' and path.name == 'current')

def sources():
    files, directories, denied = [], [LOG], []
    for root in [LOG / name for name in ('installer', *SERVICES)]:
        if not root.exists() or root.is_symlink(): continue
        for base, dirs, names in os.walk(root, followlinks=False, onerror=lambda e: denied.append(e.filename)):
            directory = Path(base)
            dirs[:] = [d for d in dirs if not (directory / d).is_symlink()]
            directories.append(directory)
            for name in names:
                p = directory / name
                if selected(p) and stat.S_ISREG(p.lstat().st_mode): files.append(p)
    for p in LOG.iterdir():
        if selected(p) and stat.S_ISREG(p.lstat().st_mode): files.append(p)
    return sorted(set(files)), sorted(set(directories)), denied

def apply_access(uid):
    if os.geteuid() != 0: raise RuntimeError('--apply requires sudo in your terminal')
    files, directories, denied = sources()
    if denied: raise RuntimeError('Cannot enumerate selected log directories')
    # The installer contains non-log configuration; do not grant a default ACL.
    for p in directories:
        entry = f'u:{uid}:rx'
        if p != LOG and p.parts[3] != 'installer': entry += f',d:u:{uid}:rx'
        subprocess.run(['/usr/bin/setfacl', '-m', entry, str(p)], check=True)
    for p in files:
        subprocess.run(['/usr/bin/setfacl', '-m', f'u:{uid}:r', str(p)], check=True)
    journal = LOG / 'journal'
    if journal.exists() and not journal.is_symlink():
        for base, dirs, names in os.walk(journal, followlinks=False):
            p = Path(base)
            dirs[:] = [d for d in dirs if not (p / d).is_symlink()]
            subprocess.run(['/usr/bin/setfacl', '-m', f'u:{uid}:rx,d:u:{uid}:rx', str(p)], check=True)
            for name in names:
                f = p / name
                if name.endswith(('.journal', '.journal~')) and stat.S_ISREG(f.lstat().st_mode):
                    subprocess.run(['/usr/bin/setfacl', '-m', f'u:{uid}:r', str(f)], check=True)
    print(f'Read-only log ACLs added for UID {uid}; {len(files)} text files. No firewall settings changed.')

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--user', required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    uid = pwd.getpwnam(args.user).pw_uid
    if uid < 1000: raise RuntimeError('Select the normal enrolled collector user')
    if args.apply: apply_access(uid)
    else:
        files, dirs, denied = sources()
        print(f'Review: UID {uid}, {len(files)} discovered text files, {len(dirs)} directories plus journals; inaccessible directories: {denied}')
        print('Sources: ' + ', '.join(map(str, files)))
