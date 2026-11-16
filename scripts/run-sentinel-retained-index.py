#!/usr/bin/env python3
"""Restore and finish the actual retained Sentinel log-index dataset.
Separate evidence from the failed full native drain scenario.

--disposable-lab creates only a new private loopback PostgreSQL17 cluster and
test-owned native/VictoriaLogs children. No installed endpoint is modified."""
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
    parser.add_argument('--source-lab', required=True)
    parser.add_argument('--go', required=True)
    parser.add_argument('--disposable-lab', action='store_true')
    args = parser.parse_args()
    if not args.disposable_lab or os.geteuid() == 0 or not args.name or len(args.name) > 64 or any(c not in 'abcdefghijklmnopqrstuvwxyz0123456789-' for c in args.name):
        parser.error('explicit non-root disposable lab and unique safe name required')
    if not args.source_lab or any(c not in 'abcdefghijklmnopqrstuvwxyz0123456789-' for c in args.source_lab): parser.error('safe retained owned source lab required')
    original=ROOT/'.local/atlas-build'/args.source_lab
    backup=json.loads((original/'index-backup-record.json').read_text())
    dump=original/'index-before-cleanup.dump'
    if digest(dump)!=backup['sha256']: parser.error('retained actual dump hash changed')
    dbname,role=backup['database'],backup['runtime_role']
    import re
    if not re.fullmatch(r'noc_loop_[a-z0-9]+',dbname) or not re.fullmatch(r'noc_loop_runtime_[a-z0-9]+',role): parser.error('owned fixture bindings required')
    lab = ROOT / '.local/atlas-build' / args.name
    evidence = ROOT / 'artifacts/verification'
    record = evidence / (args.name + '.json')
    if lab.exists() or record.exists():
        parser.error('existing evidence preserved; choose a new name')
    lab.mkdir(mode=0o700)
    snapshot = lab / 'source'
    shutil.copytree(original/'source/backend', snapshot/'backend', ignore=shutil.ignore_patterns('.local','.cache','__pycache__'))
    shutil.copy2(ROOT/'backend/internal/platform/sentinel_retained_index_live_test.go',snapshot/'backend/internal/platform/sentinel_retained_index_live_test.go')
    for relative in ['scripts/run-sentinel-retained-index.py', 'docs/plans/SENTINEL-FAIR-DRAIN.md', 'docs/decisions/SENTINEL_FAIR_LOG_DELIVERY.md']:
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
    report = {'format':'aether/sentinel-retained-index/v1','status':'running','commands':[],
              'os':list(os.uname()),'cpu_ticks_per_second':os.sysconf('SC_CLK_TCK'),
              'go_binary_sha256':digest(Path(args.go)),
              'source_manifest':str(manifest.relative_to(ROOT)),'source_manifest_sha256':digest(manifest),
              'source_archive':str(archive.relative_to(ROOT)),'source_archive_sha256':digest(archive),
              'scope':'restored actual owned full15640-receipt SQL dataset/retained exact originals/restarted same actual VL/current native authority/non-owner runtime; separate from FAILED native003; no fresh native or production qualification','source_lab':args.source_lab,'source_dump_sha256':digest(dump),'source_database':dbname,'runtime_role':role,
              'cases':[],'errors':[]}
    def save():
        record.write_text(json.dumps(report,indent=2)+'\n')
    def run(command,label,timeout=300):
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
        report['original_native_binary_sha256']=digest(original/'aether-sentinel')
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
        run([str(pg/'createdb'),'-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin',dbname],'createdb')
        role_password=secrets.token_urlsafe(32)
        sql=lab/'role.sql';sql.write_text('CREATE ROLE "'+role+'" LOGIN PASSWORD '+"'"+role_password+"';\n");sql.chmod(0o600)
        run([str(pg/'psql'),'-X','-v','ON_ERROR_STOP=1','-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin','-d',dbname,'-f',str(sql)],'create-restricted-role')
        sql.unlink()
        run([str(pg/'pg_restore'),'-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin','-d',dbname,'--exit-on-error','--no-owner',str(dump)],'restore-owned-snapshot')
        vl = Path(os.environ.get('NOC_TEST_VICTORIALOGS_BINARY', str(ROOT/'.local/logs-dev/victoria-logs-prod'))).resolve()
        if not vl.is_file(): raise RuntimeError('explicit actual VictoriaLogs executable unavailable')
        report['victorialogs_binary_sha256']=digest(vl)
        env.update(PGPASSWORD=role_password,NOC_TEST_RUNTIME_URL='postgres://'+role+'@127.0.0.1:'+str(port)+'/'+dbname+'?sslmode=disable',NOC_TEST_SENTINEL_RETAINED_INDEX='disposable-lab',NOC_TEST_SENTINEL_RETAINED_DATA=str(original/'runtime'),NOC_TEST_VICTORIALOGS_BINARY=str(vl))
        log=run([args.go,'test','-race','./internal/platform','-run','^TestSentinelRetainedLogIndexCompletion$','-count=1','-timeout=28m','-v'],'installed',timeout=1750)
        report['cases']=[json.loads(line.split('SENTINEL_RETAINED_INDEX_EVIDENCE ',1)[1]) for line in log.read_text().splitlines() if 'SENTINEL_RETAINED_INDEX_EVIDENCE ' in line]
        if len(report['cases']) != 1 or '--- SKIP:' in log.read_text() or report['cases'][0]['originals'] != 15640 or report['cases'][0]['actual_index_identities'] != 15640:
            raise RuntimeError('complete declared installed case must execute without skips')
        run([args.go,'vet','./internal/platform'],'vet')
        # Keep the restored actual SQL dataset in this stopped private cluster;
        # the final dataset is available for independently scoped recovery work.
        report['restored_sql_retained']=True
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
        if started and report.get('postgres_stopped'):
            password.unlink(missing_ok=True)
            (lab/'role.sql').unlink(missing_ok=True)
        current={str(p.relative_to(snapshot)):digest(p) for p in sorted(snapshot.rglob('*')) if p.is_file()}
        report['source_unchanged']=current==inputs
        report['working_tree_changed_since_snapshot']=[name for name,value in inputs.items() if not (ROOT/name).is_file() or digest(ROOT/name)!=value]
        if not report['source_unchanged']: code=1
        report.update(status='passed' if code==0 else 'failed',exit_code=code,finished_at_epoch=time.time())
        save()
    print(json.dumps({'exit_code':code,'cases':len(report['cases']),'artifact':str(record.relative_to(ROOT))}))
    return code

if __name__=='__main__': raise SystemExit(main())
