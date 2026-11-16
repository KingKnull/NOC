#!/usr/bin/env python3
"""Frozen full10000-event/continuous23-input native fair drain acceptance.
Journal output uses an explicitly synthetic ELF inside an owned container.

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
    parser.add_argument('--go', required=True)
    parser.add_argument('--disposable-lab', action='store_true')
    parser.add_argument('--standalone-api', action='store_true', help='actual non-race API/native executables, HTTPS discovery fixture and normalized private PostgreSQL profile')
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
    for relative in ['scripts/run-sentinel-fair-drain.py', 'docs/plans/SENTINEL-FAIR-DRAIN.md', 'docs/plans/SENTINEL-STANDALONE-INGEST.md', 'docs/plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md', 'docs/decisions/SENTINEL_FAIR_LOG_DELIVERY.md', 'scripts/labs/sentinel-drain-profile.json','scripts/labs/sentinel-journal-output/main.go','scripts/labs/sentinel-standalone-syscalls.py']:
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
    env = {k:v for k,v in os.environ.items() if not k.startswith(('NOC_','ATLAS_','PG','SSL_CERT_'))}
    env.update(GOCACHE=str(ROOT/'.local/atlas-build/go-cache'),TMPDIR=str(scratch),GOTMPDIR=str(scratch),
               GOTOOLCHAIN='local',GOMAXPROCS='2',GOFLAGS='-p=2',GORACE='atexit_sleep_ms=0')
    report = {'format':'aether/sentinel-fair-drain/v1','status':'running','commands':[],
              'os':list(os.uname()),'cpu_ticks_per_second':os.sysconf('SC_CLK_TCK'),
              'go_binary_sha256':digest(Path(args.go)),
              'source_manifest':str(manifest.relative_to(ROOT)),'source_manifest_sha256':digest(manifest),
              'revision':subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),'source_archive':str(archive.relative_to(ROOT)),'source_archive_sha256':digest(archive),
              'scope':'actual native/container/mTLS/non-owner PostgreSQL17/current schema/actual VictoriaLogs; complete synthetic23-input profile, queue10000 and180s continuous arrivals; NOT actual journald/operating workload/fleet/production qualification',
              'cases':[],'errors':[]}
    report['standalone_api'] = args.standalone_api
    if args.standalone_api:
        report['scope'] += '; actual production-build non-race API with Dev=false/OIDC discovery fixture, SQL fixture sessions and disposable same-certificate TLS relay; NOT installed IdP/proxy qualification'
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
        env['CGO_ENABLED']='0'
        run([args.go,'build','-trimpath','-o',str(binary),'./cmd/aether-sentinel'],'native-build')
        if args.standalone_api:
            api_binary = lab/'noc-api'
            run([args.go,'build','-trimpath','-o',str(api_binary),'./cmd/noc-api'],'api-build')
            report['api_binary_sha256'] = digest(api_binary)
            env.update(NOC_TEST_SENTINEL_API_BINARY=str(api_binary),NOC_TEST_SENTINEL_STANDALONE='disposable-lab')
        helper=lab/'journal-output'
        run([args.go,'build','-trimpath','-o',str(helper),str(snapshot/'scripts/labs/sentinel-journal-output/main.go')],'helper-build')
        env.pop('CGO_ENABLED')
        image=subprocess.check_output(['docker','image','inspect','python:3.11-slim','--format','{{.Id}}'],text=True).strip()
        report['container_image']=image;report['synthetic_helper_sha256']=digest(helper)
        report['retained_data_directory']=str((lab/'runtime').relative_to(ROOT))
        env.update(NOC_TEST_SENTINEL_DRAIN_DATA=str(lab/'runtime'),NOC_TEST_SENTINEL_DRAIN_IMAGE=image,NOC_TEST_SENTINEL_JOURNAL_HELPER=str(helper),NOC_TEST_SENTINEL_DRAIN_PROFILE=str(snapshot/'scripts/labs/sentinel-drain-profile.json'))
        report['native_binary_sha256']=digest(binary)
        password=lab/'password'
        password.write_text(secrets.token_urlsafe(32)+'\n');password.chmod(0o600)
        env['PGPASSWORD']=password.read_text().strip()
        probe=socket.socket();probe.bind(('127.0.0.1',0));port=probe.getsockname()[1];probe.close()
        run([str(pg/'initdb'),'-D',str(data),'-U','sentinel_lab_admin','--pwfile='+str(password),
             '--auth-host=scram-sha-256','--auth-local=scram-sha-256','--encoding=UTF8','--locale=C.UTF-8'],'initdb')
        with (data/'postgresql.conf').open('a') as output:
            output.write("\nlisten_addresses='127.0.0.1'\nport="+str(port)+"\nunix_socket_directories=''\n")
            if args.standalone_api:
                output.write("shared_preload_libraries='pg_stat_statements'\npg_stat_statements.track='all'\ntrack_io_timing=on\ntrack_wal_io_timing=on\n")
        # pg_ctl starts a daemon deliberately; run() must not reap its process group.
        with (lab/'pg-start.log').open('x') as output:
            child=subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-l',str(lab/'postgres.log'),'-w','-t','30','start'],env=env,stdout=output,stderr=subprocess.STDOUT,timeout=40)
        if child.returncode: raise RuntimeError('owned PostgreSQL startup failed')
        started=True
        run([str(pg/'createdb'),'-h','127.0.0.1','-p',str(port),'-U','sentinel_lab_admin','noc_acceptance_lab'],'createdb')
        vl = Path(os.environ.get('NOC_TEST_VICTORIALOGS_BINARY', str(ROOT/'.local/logs-dev/victoria-logs-prod'))).resolve()
        if not vl.is_file(): raise RuntimeError('explicit actual VictoriaLogs executable unavailable')
        report['victorialogs_binary_sha256']=digest(vl)
        env.update(NOC_TEST_ADMIN_URL='postgres://sentinel_lab_admin@127.0.0.1:'+str(port)+'/noc_acceptance_lab?sslmode=disable',
                   NOC_TEST_SENTINEL_LOG_BINARY=str(binary),NOC_TEST_SENTINEL_FAIR_DRAIN='disposable-lab',
                   NOC_TEST_VICTORIALOGS_BINARY=str(vl))
        if args.standalone_api:
            env['NOC_TEST_SENTINEL_WORKSPACE_ERRORS']='disposable-lab'
            workspace_log=run([args.go,'test','-race','./internal/platform','-run','^TestSentinelWorkspaceCursorPostgresErrors$','-count=1','-timeout=3m','-v'],'workspace-errors',timeout=200)
            if '--- SKIP:' in workspace_log.read_text() or 'SENTINEL_WORKSPACE_ERROR_EVIDENCE ' not in workspace_log.read_text():
                raise RuntimeError('actual PostgreSQL workspace-error case must execute')
            env['NOC_TEST_LOG_INDEX_BATCH']='disposable-lab'
            batch_log=run([args.go,'test','-race','./internal/platform','-run','^TestLogIndexBatchPostgresRollbackAndUnlockedBackend$','-count=1','-timeout=3m','-v'],'index-batch-sql',timeout=200)
            if '--- SKIP:' in batch_log.read_text() or 'SENTINEL_INDEX_BATCH_SQL_EVIDENCE ' not in batch_log.read_text():
                raise RuntimeError('actual PostgreSQL batch rollback/cursor case must execute')
        test_command = [args.go,'test']
        if not args.standalone_api:
            test_command.append('-race')
        case = 'TestSentinelStandaloneLogContinuousDrain' if args.standalone_api else 'TestSentinelFairLogContinuousDrain'
        test_command += ['./internal/platform','-run','^'+case+'$','-count=1','-timeout=37m','-v']
        log=run(test_command,'installed',timeout=2250)
        report['cases']=[json.loads(line.split('SENTINEL_FAIR_DRAIN_EVIDENCE ',1)[1]) for line in log.read_text().splitlines() if 'SENTINEL_FAIR_DRAIN_EVIDENCE ' in line]
        if len(report['cases']) != 1 or '--- SKIP:' in log.read_text() or report['cases'][0]['exact_originals'] != 15640 or report['cases'][0]['retained_backlog'] != 10000 or len(report['cases'][0]['per_input_receipts']) != 23:
            raise RuntimeError('complete declared installed case must execute without skips')
        run([args.go,'vet','./internal/logcollector','./internal/sentinel','./internal/platform'],'vet')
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
        if started and report.get('postgres_stopped'):
            password.unlink(missing_ok=True)
        current={str(p.relative_to(snapshot)):digest(p) for p in sorted(snapshot.rglob('*')) if p.is_file()}
        report['source_unchanged']=current==inputs
        report['working_tree_changed_since_snapshot']=[name for name,value in inputs.items() if not (ROOT/name).is_file() or digest(ROOT/name)!=value]
        if not report['source_unchanged']: code=1
        report.update(status='passed' if code==0 else 'failed',exit_code=code,finished_at_epoch=time.time())
        save()
    print(json.dumps({'exit_code':code,'cases':len(report['cases']),'artifact':str(record.relative_to(ROOT))}))
    return code

if __name__=='__main__': raise SystemExit(main())
