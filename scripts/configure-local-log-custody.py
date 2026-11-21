#!/usr/bin/env python3
"""Prepare/start the unprivileged local custody observer and explicit UF input."""
import argparse
import datetime
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import time

SPEC=importlib.util.spec_from_file_location('uf',Path(__file__).with_name('configure-local-splunk-forwarder.py'))
uf=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(uf)

def main(connect=False):
    os.umask(0o077);directory=uf.LOCAL/'log-custody';uf.private(directory);uf.private(directory/'fixtures')
    state=json.loads(uf.setup.private_read(uf.DIRECTORY/'state.json'))
    runtime=json.loads(uf.setup.private_read(uf.LOCAL/'logs-dev/runtime.json'))
    scope=json.loads(uf.setup.private_read(uf.DIRECTORY/'input-scope.json'))
    fixture=directory/'fixtures/source.log'
    if not fixture.exists():uf.publish(fixture,'ATLAS_CUSTODY_SOURCE_FIXTURE initial\n')
    sources=[p for p in scope['monitored_files']if p!=str(directory/'events.log')]+[str(fixture)]
    config={'directory':str(directory),'central_directory':str(Path(runtime['NOC_LOGS_SPOOL_DIR'])/state['workspace_id']),'workspace_id':state['workspace_id'],'source_files':sources}
    uf.publish(directory/'config.json',json.dumps(config,indent=2)+'\n')
    if not(directory/'events.log').exists():uf.publish(directory/'events.log','')
    if not connect:print('Private custody configuration prepared; use --connect for the authorized local service.');return
    api=uf.setup.local.API()
    if not api.available()or not api.ready():raise RuntimeError('Ready local development Atlas required')
    api.login();start=datetime.datetime.now(datetime.timezone.utc).isoformat()
    unit=Path.home()/'.config/systemd/user/aether-log-custody.service'
    unit.parent.mkdir(parents=True,exist_ok=True,mode=0o700)
    if unit.parent.is_symlink()or unit.parent.stat().st_uid!=os.getuid():raise RuntimeError('Owned user unit directory required')
    text='[Unit]\nDescription=AETHER ATLAS local log custody observations\nAfter=network.target\nStartLimitIntervalSec=300\nStartLimitBurst=3\n[Service]\nType=simple\nExecStart=/usr/bin/python3 '+str(uf.ROOT/'scripts/log-custody-guard.py')+' --config '+str(directory/'config.json')+'\nWorkingDirectory='+str(uf.ROOT)+'\nRestart=on-failure\nRestartSec=10\nTimeoutStopSec=30\nUMask=0077\nNoNewPrivileges=true\nLimitCORE=0\nNice=10\n[Install]\nWantedBy=default.target\n'
    uf.publish(unit,text)
    uf.command(['systemctl','--user','daemon-reload']);uf.command(['systemctl','--user','enable','aether-log-custody.service']);uf.command(['systemctl','--user','restart','aether-log-custody.service'])
    deadline=time.monotonic()+300;ready=False
    while time.monotonic()<deadline:
        raw=uf.setup.private_read(directory/'events.log',64<<20)
        records=[json.loads(line)for line in raw.splitlines()]
        if any(r['event_type']=='monitor_started'and r['timestamp']>=start for r in records):ready=True;break
        active=subprocess.run(['systemctl','--user','is-active','--quiet','aether-log-custody.service']).returncode
        if active:raise RuntimeError('Custody observer not active; inspect private state/user journal; no reset performed')
        time.sleep(1)
    if not ready:raise RuntimeError('Custody baseline not complete within deadline; no protection success claimed')
    uf.publish(directory/'enabled.json',json.dumps({'monitor':str(directory/'events.log')})+'\n')
    uf.inputs(api,False);uf.command([uf.HOME/'bin/splunk','btool','check']);uf.command(['systemctl','--user','restart','aether-splunk-forwarder.service'])
    report={'recorded_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'service':'aether-log-custody.service','central_directory':config['central_directory'],'source_files_observed':len(sources),'baseline_complete':True,'forwarding':'UF private custody-file monitor; existing raw TLS limitations remain','root_audit':'not installed; no root authentication available','scope':'post-baseline local workspace custody; no remote deployment or root-proof claim'}
    uf.publish(directory/'commissioned.json',json.dumps(report,indent=2)+'\n',replace=True)
    out=uf.ROOT/'artifacts/verification/log-custody-20261121';out.mkdir(parents=True,exist_ok=True);(out/'custody-commissioned.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps(report))

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--connect',action='store_true');main(p.parse_args().connect)
