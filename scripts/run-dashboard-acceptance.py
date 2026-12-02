#!/usr/bin/env python3
"""Isolated PostgreSQL17/HTTPS/browser dashboard acceptance; never targets existing data."""
import argparse,hashlib,json,os,secrets,shutil,signal,socket,subprocess,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def digest(p): return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--run',action='store_true');p.add_argument('--name',required=True);p.add_argument('--go',required=True);a=p.parse_args()
 if not a.run or os.geteuid()==0 or not a.name or len(a.name)>48 or any(c not in 'abcdefghijklmnopqrstuvwxyz0123456789-' for c in a.name):p.error('explicit non-root run and unique safe name required')
 lab=ROOT/'.cache/dashboard-acceptance'/a.name;out=ROOT/'artifacts/governed-dashboards'/a.name
 if lab.exists() or out.exists():p.error('existing source/evidence preserved; choose a fresh name')
 lab.mkdir(parents=True,mode=0o700);out.mkdir(parents=True);snapshot=lab/'source'
 shutil.copytree(ROOT/'backend',snapshot/'backend',ignore=shutil.ignore_patterns('.local','.cache','__pycache__'))
 shutil.copytree(ROOT/'frontend/dist',snapshot/'frontend/dist')
 (snapshot/'frontend/scripts').mkdir();shutil.copy2(ROOT/'frontend/scripts/installed-dashboards.mjs',snapshot/'frontend/scripts/installed-dashboards.mjs')
 (snapshot/'frontend/node_modules').symlink_to(ROOT/'frontend/node_modules',target_is_directory=True)
 inputs={str(x.relative_to(snapshot)):digest(x) for subtree in ['backend','frontend/dist','frontend/scripts'] for x in sorted((snapshot/subtree).rglob('*')) if x.is_file()}
 (out/'source.json').write_text(json.dumps(inputs,indent=2)+'\n')
 scratch=lab/'scratch';scratch.mkdir(mode=0o700)
 env={k:v for k,v in os.environ.items() if not k.startswith('NOC_TEST_') and k!='PGPASSWORD'}
 env.update(GOTOOLCHAIN='local',GOCACHE=str(ROOT/'.cache/dashboard-go'),GOTMPDIR=str(scratch),TMPDIR=str(scratch),GOMAXPROCS='2',GOFLAGS='-p=2',GORACE='atexit_sleep_ms=0',NOC_NODE='/home/maverick/.nvm/versions/node/v24.16.0/bin/node',NOC_DASHBOARD_TEST='disposable-lab',NOC_DASHBOARD_ARTIFACT_DIR=str(out))
 report={'status':'running','commands':[],'errors':[],'scope':'test-owned PostgreSQL17/non-owner current-schema runtime (actual version in cases), HTTPS handlers and compiled Svelte browser; labelled lab records, not production/IdP/real-estate qualification'}
 def save(): (out/'result.json').write_text(json.dumps(report,indent=2)+'\n')
 def run(cmd,label,timeout=240):
  log=out/(label+'.log')
  with log.open('x') as f:
   child=subprocess.Popen(cmd,cwd=snapshot/'backend',env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
   timed=False
   try:code=child.wait(timeout=timeout)
   except subprocess.TimeoutExpired:timed=True;os.killpg(child.pid,signal.SIGKILL);code=child.wait()
   try:os.killpg(child.pid,signal.SIGKILL)
   except ProcessLookupError:pass
  report['commands'].append({'command':cmd,'exit_code':code,'timeout':timed,'reaped':True,'log':str(log.relative_to(ROOT)),'sha256':digest(log)});save()
  if code:raise RuntimeError(label+' failed; see retained log')
  return log
 pg=Path('/usr/lib/postgresql/17/bin');data=lab/'postgres';started=False;code=1
 try:
  password=lab/'password';password.write_text(secrets.token_urlsafe(32)+'\n');password.chmod(0o600);env['PGPASSWORD']=password.read_text().strip()
  probe=socket.socket();probe.bind(('127.0.0.1',0));port=probe.getsockname()[1];probe.close()
  run([str(pg/'initdb'),'-D',str(data),'-U','dashboard_lab_admin','--pwfile='+str(password),'--auth-host=scram-sha-256','--auth-local=scram-sha-256','--encoding=UTF8','--locale=C.UTF-8'],'initdb')
  with (data/'postgresql.conf').open('a') as f:f.write("\nlisten_addresses='127.0.0.1'\nport="+str(port)+"\nunix_socket_directories=''\n")
  with (lab/'pg-start.log').open('x') as f:r=subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-l',str(lab/'postgres.log'),'-w','-t','30','start'],env=env,stdout=f,stderr=subprocess.STDOUT,timeout=40)
  if r.returncode:raise RuntimeError('owned PostgreSQL startup failed')
  started=True
  run([str(pg/'createdb'),'-h','127.0.0.1','-p',str(port),'-U','dashboard_lab_admin','noc_acceptance_lab'],'createdb')
  env['NOC_TEST_ADMIN_URL']=f'postgres://dashboard_lab_admin@127.0.0.1:{port}/noc_acceptance_lab?sslmode=disable'
  log=run([a.go,'test','-race','./internal/platform','-run','^TestDashboardsInstalled$','-count=1','-timeout=4m','-v'],'installed',270)
  raw=log.read_text();report['cases']=[json.loads(line.split('DASHBOARD_INSTALLED ',1)[1]) for line in raw.splitlines() if line.startswith('DASHBOARD_INSTALLED ')]
  if len(report['cases'])!=1 or '--- SKIP:' in raw:raise RuntimeError('installed acceptance must execute with zero skips')
  cleanup=run([str(pg/'psql'),'-X','-A','-t','-h','127.0.0.1','-p',str(port),'-U','dashboard_lab_admin','-d','noc_acceptance_lab','-c',"SELECT (SELECT count(*) FROM pg_database WHERE datname LIKE 'noc_loop_%')+(SELECT count(*) FROM pg_roles WHERE rolname LIKE 'noc_loop_runtime_%')"],'cleanup')
  report['owned_database_roles_absent']=cleanup.read_text().strip()=='0'
  if not report['owned_database_roles_absent']:raise RuntimeError('owned database/role cleanup incomplete')
  code=0
 except Exception as e:report['errors'].append(str(e))
 finally:
  if started:
   try:
    with (lab/'pg-stop.log').open('x') as f:r=subprocess.run([str(pg/'pg_ctl'),'-D',str(data),'-m','fast','-w','-t','30','stop'],env=env,stdout=f,stderr=subprocess.STDOUT,timeout=40)
    report['owned_postgres_stopped']=r.returncode==0 and not (data/'postmaster.pid').exists()
    if not report['owned_postgres_stopped']:code=1
   except Exception as e:report['errors'].append(str(e));code=1
  if report.get('owned_postgres_stopped'):
   shutil.rmtree(data)
   password.unlink(missing_ok=True)
   report['owned_cluster_removed']=not data.exists() and not password.exists()
  report['source_unchanged']=all(digest(snapshot/name)==value for name,value in inputs.items())
  report['working_tree_deltas']=[name for name,value in inputs.items() if not (ROOT/name).is_file() or digest(ROOT/name)!=value]
  if not report['source_unchanged']:code=1
  report.update(status='PASSED' if code==0 else 'FAILED',exit_code=code,finished_at=time.time());save()
 print(json.dumps({'status':report['status'],'artifact':str(out.relative_to(ROOT))}));return code
if __name__=='__main__':raise SystemExit(main())
