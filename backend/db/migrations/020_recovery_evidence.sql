DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=20) THEN
  CREATE TABLE recovery_evidence_receipts (
   workspace_id uuid NOT NULL,id uuid NOT NULL,access_id uuid NOT NULL,
   recovery_id uuid NOT NULL REFERENCES installation_recovery(recovery_id),checkpoint_hash text NOT NULL,
   receipt jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
   PRIMARY KEY(workspace_id,id),UNIQUE(recovery_id,workspace_id),
   FOREIGN KEY(workspace_id,access_id) REFERENCES recovery_access_receipts(workspace_id,id),
   CHECK(checkpoint_hash ~ '^[a-f0-9]{64}$'),
   CHECK(receipt->>'state' IS NOT NULL AND receipt->>'state'='evidence_reconciled'),
   CHECK(receipt->>'release_supported' IS NOT NULL AND receipt->>'release_supported'='false')
  );
  ALTER TABLE recovery_evidence_receipts ENABLE ROW LEVEL SECURITY;
  ALTER TABLE recovery_evidence_receipts FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON recovery_evidence_receipts USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(20);
 END IF;
END $migration$;

-- Version jumps are permitted only for exact carried records, during a trusted
-- owner reconciliation transaction. Runtime cannot create carried sources or
-- invoke the importer. Normal immutable/terminal rules remain in place.
CREATE OR REPLACE FUNCTION recovery_retention_write_allowed(target uuid,table_name text,row_id uuid,row_data jsonb)
 RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE section text;access_id uuid;source jsonb;
BEGIN
 IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.workspaces'::regclass),'MEMBER') THEN RETURN false;END IF;
 IF target IS DISTINCT FROM NULLIF(current_setting('app.workspace_id',true),'')::uuid OR
    NOT EXISTS(SELECT 1 FROM public.installation_recovery WHERE singleton AND state='quarantined') THEN RETURN false;END IF;
 section:=CASE table_name WHEN 'retention_policies' THEN 'policies' WHEN 'retention_holds' THEN 'holds' WHEN 'retention_runs' THEN 'runs' ELSE NULL END;
 IF section IS NULL OR NULLIF(current_setting('app.recovery_access_id',true),'') IS NULL THEN RETURN false;END IF;
 access_id:=current_setting('app.recovery_access_id')::uuid;
 SELECT a.source->'payload' INTO source FROM public.recovery_access_receipts a JOIN public.installation_recovery g ON a.recovery_id=g.recovery_id
  WHERE a.workspace_id=target AND a.id=access_id AND g.singleton AND g.state='quarantined';
 RETURN EXISTS(SELECT 1 FROM jsonb_array_elements(source->section) AS x WHERE x->>'id'=row_id::text AND x=row_data);
END $body$;
-- Trigger invocation needs this harmless predicate; it always denies runtime.
REVOKE ALL ON FUNCTION recovery_retention_write_allowed(uuid,text,uuid,jsonb) FROM PUBLIC;

DO $functions$ DECLARE definition text;BEGIN
 definition:=pg_get_functiondef('protect_retention_identity()'::regprocedure);
 IF position('recovery_retention_write_allowed' in definition)=0 THEN
  definition:=regexp_replace(definition,E'BEGIN\n',E'BEGIN\n IF NEW.workspace_id=OLD.workspace_id AND NEW.id=OLD.id AND NEW.version>OLD.version AND (NEW.data->>''version'')::bigint=NEW.version AND public.recovery_retention_write_allowed(NEW.workspace_id,TG_TABLE_NAME,NEW.id,NEW.data) THEN RETURN NEW;END IF;\n');
  EXECUTE definition;
 END IF;
 -- Schema 020 only adds retained recovery evidence; explicitly bridge the
 -- exact installation schema check without opening future versions.
 definition:=pg_get_functiondef('quarantine_installation(uuid,uuid,text,text)'::regprocedure);
 definition:=replace(definition,'max(version) FROM public.schema_migrations)<>19','max(version) FROM public.schema_migrations)<>20');
 definition:=replace(definition,'count(*) FROM public.schema_migrations)<>19','count(*) FROM public.schema_migrations)<>20');
 EXECUTE definition;
END $functions$;

CREATE OR REPLACE FUNCTION apply_recovery_evidence(target uuid,access_receipt uuid,expected_checkpoint text,recovery_reason text)
 RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE a public.recovery_access_receipts%ROWTYPE;g public.installation_recovery%ROWTYPE;p jsonb;section text;tab text;r jsonb;old jsonb;stored jsonb;field text;v bigint;
 l jsonb;s jsonb;b jsonb;run jsonb;snapshot public.inventory_snapshots%ROWTYPE;batch public.inventory_batches%ROWTYPE;
 result jsonb;previous jsonb;stamp timestamptz;rid uuid:=gen_random_uuid();affected integer;
 controls integer:=0;history_count integer:=0;ledger_count integer:=0;replayed integer:=0;replayed_items integer:=0;absent integer:=0;already integer:=0;
 w public.workspaces%ROWTYPE;next_state text;floor timestamptz;archive_stamp timestamptz;before_version bigint;before_state text;
BEGIN
 IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.workspaces'::regclass),'MEMBER') THEN RAISE EXCEPTION 'trusted recovery owner required' USING ERRCODE='42501';END IF;
 IF target IS NULL OR access_receipt IS NULL OR expected_checkpoint IS NULL OR expected_checkpoint !~ '^[a-f0-9]{64}$' OR recovery_reason IS NULL OR length(trim(recovery_reason)) NOT BETWEEN 1 AND 4000 THEN RAISE EXCEPTION 'invalid recovery evidence request' USING ERRCODE='22023';END IF;
 SELECT * INTO g FROM public.installation_recovery WHERE singleton FOR UPDATE;
 IF NOT FOUND OR g.state<>'quarantined' THEN RAISE EXCEPTION 'durable quarantine required' USING ERRCODE='55000';END IF;
 PERFORM set_config('app.workspace_id',target::text,true);
 SELECT * INTO a FROM public.recovery_access_receipts WHERE workspace_id=target AND id=access_receipt AND recovery_id=g.recovery_id;
 IF NOT FOUND OR a.checkpoint_hash IS DISTINCT FROM expected_checkpoint OR encode(sha256(a.checkpoint),'hex') IS DISTINCT FROM expected_checkpoint THEN RAISE EXCEPTION 'access/checkpoint binding differs' USING ERRCODE='40001';END IF;
 SELECT receipt INTO previous FROM public.recovery_evidence_receipts WHERE recovery_id=g.recovery_id AND workspace_id=target;
 IF FOUND THEN RETURN previous;END IF;
 p:=a.source->'payload';
 IF p->>'installation_id' IS DISTINCT FROM g.installation_id::text OR p->'workspace'->>'id' IS DISTINCT FROM target::text OR
  (SELECT max(version) FROM public.schema_migrations)<>20 OR (SELECT count(*) FROM public.schema_migrations)<>20 THEN RAISE EXCEPTION 'recovery evidence domain/schema differs' USING ERRCODE='23514';END IF;
 SELECT * INTO w FROM public.workspaces WHERE id=target FOR UPDATE;
 IF NOT FOUND OR w.state='active' OR coalesce((SELECT cursor FROM public.ui_cursors WHERE workspace_id=target),0)>(p->>'source_cursor')::bigint THEN RAISE EXCEPTION 'target workspace/cursor changed' USING ERRCODE='40001';END IF;
 before_version:=w.version;before_state:=w.state;
 IF w.state='suspended' AND w.state_reason='Recovery quarantine' AND EXISTS(SELECT 1 FROM public.workspace_lifecycle lif WHERE lif.workspace_id=target AND lif.version=w.version AND lif.previous_state='active' AND lif.next_state='suspended' AND lif.reason='Recovery quarantine') THEN before_version:=w.version-1;before_state:='active';END IF;
 IF before_version>(p->'workspace'->>'version')::bigint OR (before_version=(p->'workspace'->>'version')::bigint AND before_state IS DISTINCT FROM p->'workspace'->>'state') THEN RAISE EXCEPTION 'restored workspace baseline is newer or differs' USING ERRCODE='40001';END IF;
 -- Prove that every restored control is an equal/older version of carried
 -- evidence. Do not discard uncaptured controls or rewrite historical proofs.
 FOREACH section IN ARRAY ARRAY['policies','holds','runs'] LOOP
  tab:=CASE section WHEN 'policies' THEN 'retention_policies' WHEN 'holds' THEN 'retention_holds' ELSE 'retention_runs' END;
  FOR stored IN EXECUTE format('SELECT jsonb_build_object(''id'',id,''version'',version,''data'',data) FROM public.%I WHERE workspace_id=$1 FOR UPDATE',tab) USING target LOOP
   old:=stored->'data';
   IF stored->>'id' IS DISTINCT FROM old->>'id' OR stored->>'version' IS DISTINCT FROM old->>'version' THEN RAISE EXCEPTION 'restored control storage identity differs' USING ERRCODE='40001';END IF;
   SELECT value INTO r FROM jsonb_array_elements(p->section) WHERE value->>'id'=old->>'id';
   IF r IS NULL OR (old->>'version')::bigint>(r->>'version')::bigint OR ((old->>'version')::bigint=(r->>'version')::bigint AND old<>r) THEN RAISE EXCEPTION 'restored control is newer or differs' USING ERRCODE='40001';END IF;
   FOREACH field IN ARRAY CASE section WHEN 'policies' THEN ARRAY['definition','definition_hash','base_policy_id','requester_id'] WHEN 'holds' THEN ARRAY['target_kind','target_id','reason','case_ref','placed_by'] ELSE ARRAY['manifest','manifest_hash','policy_id','policy_version','requester_id'] END LOOP
    IF old->field IS DISTINCT FROM r->field THEN RAISE EXCEPTION 'immutable restored control differs' USING ERRCODE='40001';END IF;
   END LOOP;
   IF old->>'state' IN ('released','executed','cancelled') AND old<>r THEN RAISE EXCEPTION 'restored terminal control differs' USING ERRCODE='40001';END IF;
  END LOOP;
 END LOOP;
 FOREACH section IN ARRAY ARRAY['history','ledger'] LOOP
  tab:=CASE section WHEN 'history' THEN 'retention_entries' ELSE 'deletion_ledger' END;
  v:=0;
  FOR stored IN EXECUTE format('SELECT jsonb_build_object(''id'',id,''sequence'',sequence,''data'',data) FROM public.%I WHERE workspace_id=$1 ORDER BY sequence FOR UPDATE',tab) USING target LOOP
   v:=v+1;
   old:=stored->'data';
   IF stored->>'id' IS DISTINCT FROM old->>'id' OR (stored->>'sequence')::bigint<>v OR (old->>'sequence')::bigint IS DISTINCT FROM v THEN RAISE EXCEPTION 'restored history/ledger storage identity differs' USING ERRCODE='40001';END IF;
   SELECT value INTO r FROM jsonb_array_elements(p->section) WHERE (value->>'sequence')::bigint=v;
   IF r IS NULL OR old<>r THEN RAISE EXCEPTION 'restored history/ledger is not exact checkpoint prefix' USING ERRCODE='40001';END IF;
  END LOOP;
 END LOOP;
 PERFORM set_config('app.recovery_access_id',a.id::text,true);
 -- Retire superseded source policies before installing the one current policy.
 FOREACH section IN ARRAY ARRAY['policies','holds','runs'] LOOP
  tab:=CASE section WHEN 'policies' THEN 'retention_policies' WHEN 'holds' THEN 'retention_holds' ELSE 'retention_runs' END;
  FOR r IN SELECT value FROM jsonb_array_elements(p->section) ORDER BY (value->>'state'='approved'),value->>'id' LOOP
   EXECUTE format('INSERT INTO public.%I(workspace_id,id,data,version) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id,id) DO UPDATE SET data=EXCLUDED.data,version=EXCLUDED.version WHERE %I.version<EXCLUDED.version',tab,tab)
    USING target,(r->>'id')::uuid,r,(r->>'version')::bigint;
   GET DIAGNOSTICS affected=ROW_COUNT;controls:=controls+affected;
  END LOOP;
 END LOOP;
 -- Replay original ledger-authorized compactions; do not recalculate expired
 -- review windows or create new deletion authority at recovery time.
 FOR l IN SELECT value FROM jsonb_array_elements(p->'ledger') ORDER BY (value->>'sequence')::bigint LOOP
  SELECT value INTO run FROM jsonb_array_elements(p->'runs') WHERE value->>'id'=l->>'run_id';
  FOR s IN SELECT value FROM jsonb_array_elements(run->'manifest'->'snapshots') LOOP
   FOR b IN SELECT value FROM jsonb_array_elements(s->'batches') LOOP
    SELECT * INTO batch FROM public.inventory_batches WHERE workspace_id=target AND snapshot_id=(s->>'snapshot_id')::uuid AND batch_index=(b->>'batch_index')::integer FOR UPDATE;
    IF NOT FOUND THEN absent:=absent+1;CONTINUE;END IF;
    SELECT * INTO snapshot FROM public.inventory_snapshots WHERE workspace_id=target AND id=batch.snapshot_id FOR UPDATE;
    IF NOT FOUND OR snapshot.connector_id::text IS DISTINCT FROM s->>'connector_id' OR snapshot.state IS DISTINCT FROM s->>'state' OR
       snapshot.completed_at IS DISTINCT FROM (s->>'completed_at')::timestamptz OR batch.connector_id<>snapshot.connector_id OR
       batch.payload_hash IS DISTINCT FROM b->>'payload_hash' OR coalesce(batch.original_item_count,jsonb_array_length(batch.items))<>(b->>'item_count')::integer THEN
     RAISE EXCEPTION 'historical compaction cohort differs' USING ERRCODE='40001';END IF;
    IF batch.compacted_at IS NOT NULL THEN
     IF batch.cleanup_run_id IS DISTINCT FROM (run->>'id')::uuid OR batch.compacted_at IS DISTINCT FROM (run->>'executed_at')::timestamptz THEN RAISE EXCEPTION 'historical compaction marker differs' USING ERRCODE='40001';END IF;
     already:=already+1;CONTINUE;
    END IF;
    UPDATE public.inventory_batches SET original_item_count=jsonb_array_length(items),items='[]'::jsonb,compacted_at=(run->>'executed_at')::timestamptz,cleanup_run_id=(run->>'id')::uuid
     WHERE workspace_id=target AND snapshot_id=batch.snapshot_id AND batch_index=batch.batch_index AND compacted_at IS NULL;
    GET DIAGNOSTICS affected=ROW_COUNT;
    IF affected<>1 THEN RAISE EXCEPTION 'compaction cohort changed' USING ERRCODE='40001';END IF;
    replayed:=replayed+1;replayed_items:=replayed_items+(b->>'item_count')::integer;
   END LOOP;
  END LOOP;
 END LOOP;
 FOR r IN SELECT value FROM jsonb_array_elements(p->'history') ORDER BY (value->>'sequence')::bigint LOOP
  INSERT INTO public.retention_entries(workspace_id,id,sequence,data) VALUES(target,(r->>'id')::uuid,(r->>'sequence')::bigint,r) ON CONFLICT(workspace_id,sequence) DO NOTHING;
  GET DIAGNOSTICS affected=ROW_COUNT;history_count:=history_count+affected;
 END LOOP;
 FOR r IN SELECT value FROM jsonb_array_elements(p->'ledger') ORDER BY (value->>'sequence')::bigint LOOP
  INSERT INTO public.deletion_ledger(workspace_id,id,run_id,sequence,data) VALUES(target,(r->>'id')::uuid,(r->>'run_id')::uuid,(r->>'sequence')::bigint,r) ON CONFLICT(workspace_id,sequence) DO NOTHING;
  GET DIAGNOSTICS affected=ROW_COUNT;ledger_count:=ledger_count+affected;
 END LOOP;
 stamp:=clock_timestamp();
 next_state:=CASE WHEN p->'workspace'->>'state'='archived' THEN 'archived' ELSE w.state END;
 floor:=greatest(w.retention_until,NULLIF(p->'workspace'->>'retention_until','')::timestamptz);
 archive_stamp:=coalesce(w.archived_at,NULLIF(p->'workspace'->>'archived_at','')::timestamptz);
 IF next_state IS DISTINCT FROM w.state OR floor IS DISTINCT FROM w.retention_until OR archive_stamp IS DISTINCT FROM w.archived_at THEN
  UPDATE public.workspaces SET state=next_state,retention_until=floor,archived_at=archive_stamp,version=version+1,updated_at=stamp,state_reason='Recovery retained evidence reconciliation' WHERE id=target;
  INSERT INTO public.workspace_lifecycle(workspace_id,id,version,actor,previous_state,next_state,reason) VALUES(target,gen_random_uuid(),w.version+1,'database.'||current_user,w.state,next_state,'Recovery retained evidence reconciliation');
 END IF;
 result:=jsonb_build_object('schema_version',1,'id',rid,'state','evidence_reconciled','workspace_id',target,'recovery_id',g.recovery_id,'access_id',a.id,'checkpoint_hash',expected_checkpoint,
  'controls_imported',controls,'history_entries_imported',history_count,'ledger_entries_imported',ledger_count,'batches_replayed',replayed,'items_compacted',replayed_items,
  'batches_absent',absent,'batches_already_compacted',already,'retention_until',floor,'created_at',stamp,'reason',recovery_reason,'release_supported',false);
 INSERT INTO public.recovery_evidence_receipts(workspace_id,id,access_id,recovery_id,checkpoint_hash,receipt) VALUES(target,rid,a.id,g.recovery_id,expected_checkpoint,result);
 INSERT INTO public.audit_records(workspace_id,id,actor,action,resource_id,data) VALUES(target,gen_random_uuid(),'database.'||current_user,'recovery.evidence_reconciled',rid::text,result);
 RETURN result;
END $body$;
REVOKE ALL ON FUNCTION apply_recovery_evidence(uuid,uuid,text,text) FROM PUBLIC;

-- Additive schema-020 authority helper. Migrate deliberately reapplies current
-- function definitions. No operational row/table format changes are made.
CREATE OR REPLACE FUNCTION lock_response_member(target uuid,person uuid)
 RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
DECLARE result jsonb;
BEGIN
 IF target IS NULL OR person IS NULL OR NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN RETURN NULL;END IF;
 PERFORM public.require_normal_installation();
 PERFORM id FROM public.workspaces WHERE id=target AND state='active' FOR SHARE;
 IF NOT FOUND THEN RETURN NULL;END IF;
 SELECT jsonb_build_object('id',u.id,'name',u.name,'role',m.role,'sites',m.sites) INTO result
 FROM public.users u JOIN public.memberships m ON m.user_id=u.id
 WHERE u.id=person AND u.active AND m.workspace_id=target AND m.active
 FOR SHARE OF u,m;
 RETURN result;
END $body$;
REVOKE ALL ON FUNCTION lock_response_member(uuid,uuid) FROM PUBLIC;
CREATE INDEX IF NOT EXISTS notification_response_ack_idx ON notifications
 (workspace_id,(data->>'alert_id'),(data->>'site'),id)
 WHERE coalesce(data->>'ack_state','')<>'acknowledged';
