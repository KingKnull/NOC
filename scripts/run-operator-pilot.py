#!/usr/bin/env python3
"""Disposable loopback operator/store/browser verification; no production targets."""
import argparse
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.request

ROOT=Path(__file__).resolve().parents[1]
def port():
    with socket.socket() as listener:
        listener.bind(('127.0.0.1',0))
        return listener.getsockname()[1]
def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--run',action='store_true')
    args=parser.parse_args()
    if not args.run:parser.error('--run is required for a new isolated localhost lab')
    if os.geteuid()==0:parser.error('run as a non-root user')
    pg=Path(os.environ.get('NOC_PG_BIN','/usr/lib/postgresql/17/bin'))
    go=os.environ.get('NOC_GO','go')
    subprocess.run(['docker','image','inspect','victoriametrics/victoria-metrics:v1.154.0','victoriametrics/victoria-logs:v1.54.0'],check=True,stdout=subprocess.DEVNULL)
    artifact=ROOT/'artifacts/verification/operator-installed';artifact.mkdir(parents=True,exist_ok=True)
    summary={'profile':'disposable localhost PostgreSQL17/VM1.154.0/VL1.54.0/Chromium','production_qualified':False,'passed':False}
    containers=[];process=None
    (ROOT/'.local').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='noc-operator-',dir=ROOT/'.local') as temp:
        directory=Path(temp);data=directory/'postgres';password=directory/'store-password';password.write_text(secrets.token_urlsafe(48));password.chmod(0o600)
        pgport,vmport,vlport=port(),port(),port()
        subprocess.run([str(pg/'initdb'),'-D',str(data),'-U','noc_operator_admin','--auth=trust','--no-locale','--encoding=UTF8'],check=True,stdout=subprocess.DEVNULL)
        try:
            with (directory/'postgres.log').open('wb') as log:
                process=subprocess.Popen([str(pg/'postgres'),'-D',str(data),'-h','127.0.0.1','-p',str(pgport),'-k','','-c','max_connections=30','-c','shared_buffers=32MB'],stdout=log,stderr=log)
            for _ in range(100):
                if subprocess.run([str(pg/'pg_isready'),'-h','127.0.0.1','-p',str(pgport)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode==0:break
                if process.poll() is not None:raise RuntimeError('isolated PostgreSQL stopped')
                time.sleep(.1)
            else:raise RuntimeError('isolated PostgreSQL readiness timeout')
            subprocess.run([str(pg/'createdb'),'-h','127.0.0.1','-p',str(pgport),'-U','noc_operator_admin','noc_acceptance_lab'],check=True)
            for family,serviceport,inside,image in [('vm',vmport,8428,'victoriametrics/victoria-metrics:v1.154.0'),('vl',vlport,9428,'victoriametrics/victoria-logs:v1.54.0')]:
                name='noc-operator-'+family+'-'+secrets.token_hex(6);containers.append(name)
                subprocess.run(['docker','run','-d','--name',name,'-p',f'127.0.0.1:{serviceport}:{inside}','--mount',f'type=bind,src={password},dst=/run/store-password,readonly',image,'-httpAuth.username=noc','-httpAuth.password=file:///run/store-password','-memory.allowedBytes=67108864'],check=True,stdout=subprocess.DEVNULL)
                for _ in range(100):
                    try:
                        with urllib.request.urlopen(f'http://127.0.0.1:{serviceport}/health',timeout=1) as response:
                            if response.status==200:break
                    except (OSError,urllib.error.HTTPError):pass
                    time.sleep(.1)
                else:raise RuntimeError(f'isolated {family} readiness timeout')
            env=dict(os.environ,TMPDIR='/tmp',NOC_OPERATOR_TEST='disposable-lab',NOC_TEST_ADMIN_URL=f'postgres://noc_operator_admin@127.0.0.1:{pgport}/noc_acceptance_lab?sslmode=disable&connect_timeout=5',NOC_OPERATOR_VM_URL=f'http://127.0.0.1:{vmport}',NOC_OPERATOR_VL_URL=f'http://127.0.0.1:{vlport}',NOC_OPERATOR_STORE_PASSWORD_FILE=str(password))
            with (artifact/'go.txt').open('wb') as log:
                result=subprocess.run([go,'test','./internal/platform','-run','^TestOperatorInstalledStoresAndConsole$','-count=1','-v'],cwd=ROOT/'backend',env=env,stdout=log,stderr=subprocess.STDOUT,timeout=180)
            summary['go_exit_code']=result.returncode;summary['passed']=result.returncode==0
        finally:
            for name in containers:
                with (artifact/(name.split('-')[2]+'.log')).open('wb') as log:subprocess.run(['docker','logs',name],stdout=log,stderr=log)
                subprocess.run(['docker','stop','-t','3',name],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
                subprocess.run(['docker','rm',name],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            if process is not None:
                subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-m','fast','-w','stop'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
                process.wait(timeout=15)
            summary['cleanup_complete']=True
            (artifact/'summary.json').write_text(json.dumps(summary,indent=2)+'\n')
    print(json.dumps(summary))
    return 0 if summary['passed'] else 1
if __name__=='__main__':raise SystemExit(main())
