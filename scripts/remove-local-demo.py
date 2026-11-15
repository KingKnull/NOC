#!/usr/bin/env python3
"""Inspect/remove bootstrap synthetic data in the fixed loopback development DB.

Retains audit, mutation and UI history. Refuses unknown dependencies. A private
full pg_dump precedes deletion; it is verified by pg_restore --list. Never accepts
a remote database URL or production credentials.
"""
import argparse, hashlib, json, os, re, subprocess, time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
PG=Path('/usr/lib/postgresql/17/bin')
CONNECTION=['-h',str(ROOT/'.local/pg-socket'),'-p','5548','-d','postgres']
SETUP="""
CREATE TEMP TABLE demo_targets (kind text, workspace_id uuid, id uuid, PRIMARY KEY(kind,workspace_id,id));
INSERT INTO demo_targets SELECT 'connectors',workspace_id,id FROM connectors WHERE
 data->>'kind'='lab' AND data->>'name'='Local training source' AND
 data->>'description'='Synthetic training events; no production network is monitored.';
INSERT INTO demo_targets SELECT 'assets',a.workspace_id,a.id FROM assets a JOIN demo_targets c
 ON c.kind='connectors' AND c.workspace_id=a.workspace_id AND c.id=a.connector_id
 WHERE a.source_id ~ '^lab:host:[1-9]$' AND a.data->>'manufacturer'='Training fixture' AND a.data->>'scope'='lab';
INSERT INTO demo_targets SELECT 'alerts',a.workspace_id,a.id FROM alerts a JOIN demo_targets c
 ON c.kind='connectors' AND c.workspace_id=a.workspace_id AND c.id=a.connector_id WHERE a.condition_key='lab:availability';
INSERT INTO demo_targets SELECT 'incidents',a.workspace_id,a.id FROM incidents a JOIN demo_targets c
 ON c.kind='alerts' AND c.workspace_id=a.workspace_id AND c.id=a.alert_id;
INSERT INTO demo_targets SELECT 'notifications',a.workspace_id,a.id FROM notifications a JOIN demo_targets c
 ON c.kind='alerts' AND c.workspace_id=a.workspace_id AND c.id=(a.data->>'alert_id')::uuid;
INSERT INTO demo_targets SELECT 'event_receipts',a.workspace_id,a.id FROM event_receipts a JOIN demo_targets c
 ON c.kind='connectors' AND c.workspace_id=a.workspace_id AND c.id=a.connector_id
 WHERE a.event->>'condition_key'='lab:availability' AND (a.event->'evidence'->>'source'='training fixture' OR a.source_event_id LIKE 'lab:%');
INSERT INTO demo_targets SELECT 'jobs',a.workspace_id,a.id FROM jobs a JOIN demo_targets c
 ON c.kind='event_receipts' AND c.workspace_id=a.workspace_id AND c.id=a.receipt_id;
INSERT INTO demo_targets SELECT 'services',a.workspace_id,a.id FROM services a JOIN connectors c
 ON c.workspace_id=a.workspace_id AND c.data->>'created_at'=a.data->>'created_at'
 JOIN demo_targets d ON d.kind='connectors' AND d.workspace_id=c.workspace_id AND d.id=c.id
 WHERE a.version=1 AND a.data->>'owner'='Infrastructure engineering'
 AND a.data->>'measurement_note'='No independent service-level probe configured.';
INSERT INTO demo_targets SELECT 'runbooks',a.workspace_id,a.id FROM runbooks a JOIN connectors c
 ON c.workspace_id=a.workspace_id AND c.data->>'created_at'=a.data->>'created_at'
 JOIN demo_targets d ON d.kind='connectors' AND d.workspace_id=c.workspace_id AND d.id=c.id
 WHERE a.version=1 AND a.data->>'name'='WAN link failure' AND a.data->>'risk'='Read-only guidance';
CREATE TEMP TABLE demo_dependencies(kind text, count bigint);
DO $body$ DECLARE tab text; n bigint; BEGIN
 FOR tab IN SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' LOOP
  IF tab IN ('audit_records','ui_changes','mutations','connector_credentials','job_ready_metadata') THEN CONTINUE; END IF;
  EXECUTE format('SELECT count(*) FROM public.%I row WHERE EXISTS (SELECT 1 FROM demo_targets d WHERE to_jsonb(row)::text LIKE ''%%''||d.id::text||''%%'') AND NOT EXISTS (SELECT 1 FROM demo_targets d WHERE d.kind=%L AND to_jsonb(row)->>''id''=d.id::text AND to_jsonb(row)->>''workspace_id''=d.workspace_id::text)',tab,tab) INTO n;
  IF n>0 THEN INSERT INTO demo_dependencies VALUES(tab,n); END IF;
 END LOOP;
END $body$;
SELECT json_build_object('targets',(SELECT json_object_agg(kind,n) FROM (SELECT kind,count(*) n FROM demo_targets GROUP BY kind) a),'dependencies',(SELECT coalesce(json_object_agg(kind,count),'{}') FROM demo_dependencies));
"""
DELETE="""
DO $body$ DECLARE tab text; BEGIN
 IF EXISTS(SELECT 1 FROM demo_dependencies) THEN RAISE EXCEPTION 'unknown or operator-owned dependency; deletion refused'; END IF;
 DELETE FROM job_ready_metadata WHERE (workspace_id,job_id) IN (SELECT workspace_id,id FROM demo_targets WHERE kind='jobs');
 DELETE FROM connector_credentials WHERE (workspace_id,connector_id) IN (SELECT workspace_id,id FROM demo_targets WHERE kind='connectors');
 FOREACH tab IN ARRAY ARRAY['notifications','jobs','event_receipts','incidents','alerts','assets','services','runbooks','connectors'] LOOP
  EXECUTE format('DELETE FROM public.%I WHERE (workspace_id,id) IN (SELECT workspace_id,id FROM demo_targets WHERE kind=%L)',tab,tab);
 END LOOP;
 INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data)
 SELECT workspace_id,gen_random_uuid(),'local-development-maintenance','training.removed',workspace_id::text,
 jsonb_build_object('counts',jsonb_object_agg(kind,n),'reason','User requested removal of synthetic development data; private pre-removal archive retained')
 FROM (SELECT workspace_id,kind,count(*) n FROM demo_targets GROUP BY workspace_id,kind) a GROUP BY workspace_id;
 UPDATE ui_cursors SET cursor=cursor+1 WHERE workspace_id IN (SELECT workspace_id FROM demo_targets);
 INSERT INTO ui_changes(workspace_id,cursor,kind,resource_id) SELECT workspace_id,cursor,'snapshot',workspace_id::text FROM ui_cursors WHERE workspace_id IN (SELECT workspace_id FROM demo_targets);
END $body$;
"""
def main():
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--apply',action='store_true');args=parser.parse_args()
 os.umask(0o077)
 # Require the known dev listener, without reading/logging sign-in credentials.
 import urllib.request
 opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
 with opener.open('http://127.0.0.1:8728/api/v1/auth/config',timeout=5) as response: config=json.load(response)
 if not config.get('development') or config.get('mode')!='local': raise RuntimeError('fixed local development profile required')
 directory=ROOT/'.local/atlas-build'/('demo-removal-'+str(time.time_ns()));directory.mkdir(mode=0o700)
 psql=[str(PG/'psql'),'-X','-A','-t','-q','-v','ON_ERROR_STOP=1',*CONNECTION]
 sql='BEGIN; SET LOCAL lock_timeout=\'5s\';\n'+SETUP
 if args.apply:
  backup=directory/'before.dump'
  subprocess.run([str(PG/'pg_dump'),*CONNECTION,'-Fc','-f',str(backup)],check=True,timeout=120)
  subprocess.run([str(PG/'pg_restore'),'--list',str(backup)],stdout=subprocess.DEVNULL,check=True,timeout=30)
  sql+='\n'+DELETE+'\nCOMMIT;'
 else: sql+='\nROLLBACK;'
 (directory/'operation.sql').write_text(sql)
 result=subprocess.run(psql,input=sql,text=True,capture_output=True,timeout=60)
 (directory/'result.log').write_text(result.stdout+result.stderr)
 lines=[line for line in result.stdout.splitlines() if line.startswith('{')]
 report={'applied':args.apply and result.returncode==0,'exit_code':result.returncode,'plan':json.loads(lines[-1]) if lines else {},'private_artifacts':str(directory.relative_to(ROOT))}
 if args.apply: report['backup_sha256']=hashlib.sha256(backup.read_bytes()).hexdigest()
 (directory/'report.json').write_text(json.dumps(report,indent=2)+'\n')
 print(json.dumps(report));return result.returncode
if __name__=='__main__': raise SystemExit(main())
