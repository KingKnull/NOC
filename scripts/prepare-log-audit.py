#!/usr/bin/env python3
"""Prepare additive Linux audit rules and a UF input; never install as root.

The generated profile is for the commissioned local Linux host. An administrator
must review volume, kernel syscall support, existing audit policy and UF read
permissions. No -D, immutable-policy change, daemon restart or audit reset.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import re

SPEC=importlib.util.spec_from_file_location('uf',Path(__file__).with_name('configure-local-splunk-forwarder.py'))
uf=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(uf)

def rules(directories):
    out=['# AETHER ATLAS additive audit profile; review before root installation.',
         '# Signal audit covers all senders, including root/services. No auid filter.',
         '-a always,exit -F arch=b64 -S kill,tkill,tgkill,pidfd_send_signal -k atlas_signals']
    for path in directories:
        if not re.fullmatch(r'/[A-Za-z0-9_./-]+',path)or '..'in Path(path).parts:raise ValueError('Safe absolute audit directory required')
        out.extend([
            '-a always,exit -F arch=b64 -S unlink,unlinkat,rename,renameat,renameat2,rmdir -F dir='+path+' -k atlas_log_delete',
            '-a always,exit -F arch=b64 -S truncate,ftruncate -F dir='+path+' -k atlas_log_truncate',
            '-a always,exit -F arch=b64 -S open -F dir='+path+' -F a1&=512 -k atlas_log_truncate',
            '-a always,exit -F arch=b64 -S openat -F dir='+path+' -F a2&=512 -k atlas_log_truncate'])
    out.append('# Watch static key/config only. Auditing guard SQLite/ledger writes would create a telemetry feedback loop.')
    for filename in ['guard.key','config.json']:
        out.append('-a always,exit -F arch=b64 -F path='+directories[-1]+'/'+filename+' -F perm=wa -k atlas_custody_state')
    return '\n'.join(out)+'\n'

def main():
    parser=argparse.ArgumentParser(description=__doc__);parser.parse_args();os.umask(0o077)
    config=json.loads(uf.setup.private_read(uf.LOCAL/'log-custody/config.json'))
    directories=['/var/log',config['central_directory'],config['directory']]
    directory=uf.LOCAL/'log-audit';uf.private(directory)
    uf.publish(directory/'60-aether-log-custody.rules',rules(directories),replace=True)
    uf.publish(directory/'inputs.conf','[monitor:///var/log/audit/audit.log]\ndisabled = false\nindex = main\nsourcetype = linux_audit\nfollowTail = 0\ncrcSalt = <SOURCE>\n',replace=True)
    report={'implementation':'prepared only','installed':False,'paths':directories,'architecture':'x86_64/b64; review compat32 and syscall support separately','requires':'root auditd installation/policy review; permitted UF read access; separately commissioned host/scope','limitations':['ordinary source writes are not all audited','openat2 flags are pointer-based and not covered by these O_TRUNC filters','mmap, fallocate and partial in-place rewrites are not comprehensively syscall-audited by this profile','directory rules do not cross mount boundaries; list mounted log volumes separately','root/kernel compromise can disable local auditing; independent remote custody required']}
    uf.publish(directory/'prepared.json',json.dumps(report,indent=2)+'\n',replace=True)
    print(json.dumps(report))

if __name__=='__main__':main()
