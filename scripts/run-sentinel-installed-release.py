#!/usr/bin/env python3
"""Frozen native configuration acceptance using a test-owned PostgreSQL cluster."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import subprocess
import tarfile
import time

ROOT = Path(__file__).resolve().parents[1]

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name', required=True)
    parser.add_argument('--go', required=True)
    parser.add_argument('--disposable-lab', action='store_true')
    parser.add_argument('--authentication', choices=['mtls', 'token', 'both'], default='mtls',
                        help='native transport scope; default preserves the original mTLS lab')
    parser.add_argument('--systemd', action='store_true',
                        help='run native children in test-owned hardened transient user services')
    args = parser.parse_args()
    if not args.disposable_lab or os.geteuid() == 0 or not args.name or len(args.name) > 64 or any(c not in 'abcdefghijklmnopqrstuvwxyz0123456789-' for c in args.name):
        parser.error('explicit non-root disposable lab and unique safe name required')
    lab = ROOT / '.local/atlas-build' / args.name
    evidence = ROOT / 'artifacts/verification'
    record = evidence / (args.name + '.json')
    if lab.exists() or record.exists():
        parser.error('existing evidence preserved; choose a new name')
    lab.mkdir(mode=0o700)
    snapshot = lab / 'source'
    shutil.copytree(ROOT/'backend', snapshot/'backend', ignore=shutil.ignore_patterns('.local','.cache','__pycache__'))
    for relative in ['scripts/run-sentinel-installed-release.py', 'docs/plans/SENTINEL-INSTALLED-RELEASE.md', 'deployment/aether-sentinel.service']:
        target = snapshot / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / relative, target)
    inputs = {str(p.relative_to(snapshot)):digest(p) for p in sorted(snapshot.rglob('*')) if p.is_file()}
    manifest = evidence / (args.name+'-source.json')
    manifest.write_text(json.dumps(inputs, indent=2)+'\n')
    archive = evidence / (args.name+'-source.tar.gz')
    with tarfile.open(archive,'w:gz') as output:
        for name in inputs:
            output.add(snapshot/name, arcname=name)
    scratch = lab/'scratch'
    scratch.mkdir(mode=0o700)
    env = {k:v for k,v in os.environ.items() if not k.startswith(('NOC_TEST_','ATLAS_')) and k != 'PGPASSWORD'}
    env.update(GOCACHE=str(ROOT/'.local/atlas-build/go-cache'),TMPDIR=str(scratch),GOTMPDIR=str(scratch),
               GOTOOLCHAIN='local',GOMAXPROCS='2',GOFLAGS='-p=2',GORACE='atexit_sleep_ms=0')
    report = {'format':'aether/sentinel-installed-configuration/v1','status':'running','commands':[],
              'source_manifest':str(manifest.relative_to(ROOT)),'source_manifest_sha256':digest(manifest),
              'source_archive':str(archive.relative_to(ROOT)),'source_archive_sha256':digest(archive),
              'scope':'actual native subprocess/'+args.authentication+'/non-owner PostgreSQL17/schema30; test-owned identities/cluster, embedded API; not estate/production qualification',
              'authentication':args.authentication,
              'systemd_user_units':args.systemd,
              'cases':[],'errors':[]}
    def save():
        record.write_text(json.dumps(report,indent=2)+'\n')
    def run(command,label,timeout=180):
        log = evidence / (args.name+'-'+label+'.log')
        with log.open('x') as output:
            child = subprocess.Popen(command,cwd=snapshot/'backend',env=env,stdout=output,stderr=subprocess.STDOUT,start_new_session=True)
            timed_out = False
            try:
                code=child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timed_out=True;os.killpg(child.pid,signal.SIGKILL);code=child.wait()
            # Descendants of this owned command have no continuing work.
            try: os.killpg(child.pid,signal.SIGKILL)
            except ProcessLookupError: pass
        report['commands'].append({'command':command,'exit_code':code,'timeout':timed_out,
                                   'child_reaped':True,'log':str(log.relative_to(ROOT)),'log_sha256':digest(log)})
        save()
        if code: raise RuntimeError(label+' failed; inspect retained log')
        return log
    pg = Path('/usr/lib/postgresql/17/bin')
    data = lab/'postgres'
    binary = lab/'aether-sentinel'
    started=False
    code=1
    save()
    try:
        run([args.go,'build','-trimpath','-o',str(binary),'./cmd/aether-sentinel'],'native-build')
        report['native_binary_sha256']=digest(binary)
        password=lab/'password'
        password.write_text(secrets.token_urlsafe(32)+'\n');password.chmod(0o600)
        env['PGPASSWORD']=password.read_text().strip()
        probe=socket.socket();probe.bind(('127.0.0.1',0));port=probe.getsockname()[1];probe.close()
        run([str(pg/'initdb'),'-D',str(data),'-U','sentinel_lab_admin','--pwfile='+str(password),
             '--auth-host=scram-sha-256','--auth-local=scram-sha-256','--encoding=UTF8','--locale=C.UTF-8'],'initdb')
        with (data/'postgresql.conf').open('a') as output:
            output.write("\nlisten_addresses='127.0.0.1'\nport="+str(port)+"\nunix_socket_directories=''\n")
        # pg_ctl starts a daemon deliberately; run() must not reap its process group.
        with (lab/'pg-start.log').open('x') as output:
            child=subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-l',str(lab/'postgres.log'),'-w','-t','30','start'],env=env,stdout=output,stderr=subprocess.STDOUT,timeout=40)
        if child.returncode: raise RuntimeError('owned PostgreSQL startup failed')
        started=True
        run([str(pg/'createdb'),'-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin','noc_acceptance_lab'],'createdb')
        env.update(NOC_TEST_ADMIN_URL='postgres://sentinel_lab_admin@127.0.0.1:'+str(port)+'/noc_acceptance_lab?sslmode=disable',
                   NOC_TEST_SENTINEL_LOG_BINARY=str(binary),NOC_TEST_SENTINEL_CONFIGURATION='disposable-lab',
                   NOC_TEST_SENTINEL_CONFIGURATION_AUTHENTICATION=args.authentication)
        if args.systemd:
            env['NOC_TEST_SENTINEL_CONFIGURATION_SYSTEMD']='disposable-user-unit'
        log=run([args.go,'test','-race','./internal/platform','-run','^TestSentinelApprovedConfigurationInstalled$','-count=1','-timeout=7m','-v'],'installed',timeout=440)
        report['cases']=[json.loads(line.split('SENTINEL_CONFIGURATION_INSTALLED ',1)[1]) for line in log.read_text().splitlines() if line.startswith('SENTINEL_CONFIGURATION_INSTALLED ')]
        modes = ['mtls', 'token'] if args.authentication == 'both' else [args.authentication]
        if len(report['cases']) != 2*len(modes) or {(case['authentication'], case['legacy']) for case in report['cases']} != {(mode, legacy) for mode in modes for legacy in [True,False]} or '--- SKIP:' in log.read_text():
            raise RuntimeError('all declared installed cases must execute')
        run([args.go,'vet','./internal/platform'],'vet')
        cleanup=run([str(pg/'psql'),'-X','-A','-t','-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin','-d','noc_acceptance_lab','-c',
                     "SELECT (SELECT count(*) FROM pg_database WHERE datname LIKE 'noc_loop_%')+(SELECT count(*) FROM pg_roles WHERE rolname LIKE 'noc_loop_runtime_%')"],'database-cleanup')
        report['disposable_database_roles_absent']=cleanup.read_text().strip()=='0'
        if not report['disposable_database_roles_absent']: raise RuntimeError('owned database/role cleanup incomplete')
        code=0
    except Exception as error:
        report['errors'].append(str(error))
    finally:
        if started:
            try:
                with (lab/'pg-stop.log').open('x') as output:
                    stopped=subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-m','fast','-w','-t','30','stop'],env=env,stdout=output,stderr=subprocess.STDOUT,timeout=40)
                report['postgres_stopped']=stopped.returncode==0 and not (data/'postmaster.pid').exists()
                if not report['postgres_stopped']: code=1
            except Exception as error:
                report['errors'].append(str(error));code=1
        current={str(p.relative_to(snapshot)):digest(p) for p in sorted(snapshot.rglob('*')) if p.is_file()}
        report['source_unchanged']=current==inputs
        report['working_tree_changed_since_snapshot']=[name for name,value in inputs.items() if not (ROOT/name).is_file() or digest(ROOT/name)!=value]
        if not report['source_unchanged']: code=1
        report.update(status='passed' if code==0 else 'failed',exit_code=code,finished_at_epoch=time.time())
        save()
    print(json.dumps({'exit_code':code,'cases':len(report['cases']),'artifact':str(record.relative_to(ROOT))}))
    return code

if __name__=='__main__': raise SystemExit(main())
