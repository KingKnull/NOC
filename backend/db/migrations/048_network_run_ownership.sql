-- ADR-062. Existing run tables remain the durable queue. No network work,
-- secret acquisition, evidence deletion or production activation in migration.
DO $states$ DECLARE table_name text; old_expression text; new_expression text; original record; found_count integer; expected_old text; expected_new text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['discovery_runs','snmp_runs'] LOOP
  IF table_name='snmp_runs' THEN
   old_expression:=$expr$data->>'schema_version'='1' AND data->>'record_type'='snmp_run' AND data->>'state' IN ('running','completed','completed_truncated','authorization_changed','failed')$expr$;
  ELSE
   old_expression:=$expr$data->>'schema_version'='1' AND data->>'state' IN ('running','completed','interrupted','authorization_changed','failed')$expr$;
  END IF;
  new_expression:=replace(old_expression,'''running'',''completed''','''queued'',''cancel_requested'',''cancelled'',''interrupted'',''running'',''completed''');
  EXECUTE format('CREATE TEMP TABLE _network_shape_048(data jsonb,CONSTRAINT old_shape CHECK(%s),CONSTRAINT new_shape CHECK(%s)) ON COMMIT DROP',old_expression,new_expression);
  SELECT pg_get_expr(conbin,conrelid) INTO expected_old FROM pg_constraint WHERE conrelid='pg_temp._network_shape_048'::regclass AND conname='old_shape';
  SELECT pg_get_expr(conbin,conrelid) INTO expected_new FROM pg_constraint WHERE conrelid='pg_temp._network_shape_048'::regclass AND conname='new_shape';
  IF EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=to_regclass('public.'||table_name) AND conname='network_run_state_048') THEN
   IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=48) OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid=to_regclass('public.'||table_name) AND conname='network_run_state_048' AND contype='c' AND convalidated AND pg_get_expr(conbin,conrelid)=expected_new) THEN RAISE EXCEPTION 'network state constraint differs or is unowned'; END IF;
  ELSE
   SELECT count(*) INTO found_count FROM pg_constraint WHERE conrelid=to_regclass('public.'||table_name) AND contype='c' AND pg_get_expr(conbin,conrelid)=expected_old;
   IF found_count<>1 THEN RAISE EXCEPTION 'original network run state constraint differs'; END IF;
   SELECT conname INTO original FROM pg_constraint WHERE conrelid=to_regclass('public.'||table_name) AND contype='c' AND pg_get_expr(conbin,conrelid)=expected_old;
   EXECUTE format('ALTER TABLE public.%I DROP CONSTRAINT %I, ADD CONSTRAINT network_run_state_048 CHECK(%s)',table_name,original.conname,new_expression);
  END IF;
  DROP TABLE pg_temp._network_shape_048;
 END LOOP;
END $states$;

-- Extend only the old terminal-state guard; preserve all other original fences.
DO $guards$ DECLARE name text; definition text; previous text:='OLD.data->>''state''<>''running'''; replacement text:='OLD.data->>''state'' NOT IN (''queued'',''running'',''cancel_requested'')'; BEGIN
 FOREACH name IN ARRAY ARRAY['fence_discovery_writes()','fence_snmp_writes()'] LOOP
  definition:=pg_get_functiondef(name::regprocedure);
  IF position(previous IN definition)=0 AND position(replacement IN definition)=0 THEN RAISE EXCEPTION 'original run terminal guard differs'; END IF;
  EXECUTE replace(definition,previous,replacement);
 END LOOP;
END $guards$;

DO $functions$ DECLARE
 job_body text:=$job$
DECLARE j jsonb; oldj jsonb; active boolean; before_state text; after_state text; advancing boolean;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'network run evidence is retained' USING ERRCODE='42501'; END IF;
 j:=NEW.data->'job';after_state:=NEW.data->>'state';
 IF TG_OP='UPDATE' AND (NEW.data->>'plan_id' IS DISTINCT FROM OLD.data->>'plan_id' OR NEW.data->>'connector_id' IS DISTINCT FROM OLD.data->>'connector_id' OR NEW.data->>'reason' IS DISTINCT FROM OLD.data->>'reason' OR NEW.data->>'actor' IS DISTINCT FROM OLD.data->>'actor' OR NEW.data->>'requested_at' IS DISTINCT FROM OLD.data->>'requested_at' OR NEW.data->>'snapshot_id' IS DISTINCT FROM OLD.data->>'snapshot_id') THEN RAISE EXCEPTION 'network original run provenance is immutable' USING ERRCODE='42501'; END IF;
 IF j IS NULL THEN
  IF after_state IN ('queued','cancel_requested','cancelled') OR (TG_OP='UPDATE' AND OLD.data ? 'job') THEN RAISE EXCEPTION 'background run ownership cannot be omitted' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF NOT coalesce(jsonb_typeof(j)='object' AND j ?& ARRAY['schema_version','mode','queued_at','due_at','workspace_version','attempt','max_attempts','generation','owner','deadline_at','progress']
  AND j-ARRAY['schema_version','mode','queued_at','due_at','workspace_version','attempt','max_attempts','generation','owner','deadline_at','progress']='{}'::jsonb
  AND j->>'schema_version'='1' AND j->>'mode'='background' AND (j->>'workspace_version')::bigint>0
  AND (j->>'max_attempts')::integer=3 AND (j->>'attempt')::integer BETWEEN 0 AND 3 AND (j->>'generation')::integer=(j->>'attempt')::integer
  AND public.log_work_clock_047(j->>'queued_at') IS NOT NULL AND public.log_work_clock_047(j->>'due_at') IS NOT NULL
  AND jsonb_typeof(j->'progress')='object' AND j->'progress' ?& ARRAY['total_targets','processed_targets','rows_acquired','updated_at']
  AND (j->'progress'->>'total_targets')::integer BETWEEN 1 AND 64 AND (j->'progress'->>'processed_targets')::integer BETWEEN 0 AND (j->'progress'->>'total_targets')::integer
  AND (j->'progress'->>'rows_acquired')::integer BETWEEN 0 AND 5000 AND public.log_work_clock_047(j->'progress'->>'updated_at') IS NOT NULL
  AND (CASE WHEN after_state IN ('running','cancel_requested') THEN (j->>'attempt')::integer>0 AND (j->>'owner')~'^[a-f0-9-]{36}$' AND public.log_work_clock_047(j->>'deadline_at') IS NOT NULL AND public.log_work_clock_047(NEW.data->>'lease_until')>=public.log_work_clock_047(j->>'deadline_at') ELSE true END),false)
 THEN RAISE EXCEPTION 'invalid bounded network ownership' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' THEN
  IF after_state<>'queued' OR j->>'attempt'<>'0' OR j->>'owner'<>'' THEN RAISE EXCEPTION 'background runs begin queued without an owner' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 oldj:=OLD.data->'job';before_state:=OLD.data->>'state';
 IF oldj IS NULL OR (j-ARRAY['attempt','generation','owner','deadline_at','due_at','progress']) IS DISTINCT FROM (oldj-ARRAY['attempt','generation','owner','deadline_at','due_at','progress']) OR j->'progress'->'total_targets' IS DISTINCT FROM oldj->'progress'->'total_targets' THEN RAISE EXCEPTION 'queued authority and limits are immutable' USING ERRCODE='42501'; END IF;
 IF before_state NOT IN ('queued','running','cancel_requested') THEN RAISE EXCEPTION 'terminal network evidence is immutable' USING ERRCODE='42501'; END IF;
 IF (before_state='queued' AND after_state NOT IN ('running','cancelled','authorization_changed','interrupted')) OR (before_state='cancel_requested' AND after_state NOT IN ('cancel_requested','cancelled','authorization_changed','interrupted')) THEN RAISE EXCEPTION 'invalid network state transition' USING ERRCODE='40001'; END IF;
 advancing:=(j->>'generation')::integer=(oldj->>'generation')::integer+1;
 IF advancing THEN
  IF after_state<>'running' OR before_state='cancel_requested' OR public.log_work_clock_047(oldj->>'due_at')>clock_timestamp() OR public.log_work_clock_047(j->>'deadline_at')>clock_timestamp()+interval '60 seconds' OR public.log_work_clock_047(NEW.data->>'lease_until')>clock_timestamp()+interval '70 seconds' OR (j->>'attempt')::integer<>(oldj->>'attempt')::integer+1 OR (before_state='running' AND public.log_work_clock_047(OLD.data->>'lease_until')>clock_timestamp()) THEN RAISE EXCEPTION 'claim is not eligible for reclaim' USING ERRCODE='40001'; END IF;
 ELSE
  IF NEW.data->>'lease_until' IS DISTINCT FROM OLD.data->>'lease_until' OR j->'generation' IS DISTINCT FROM oldj->'generation' OR j->'attempt' IS DISTINCT FROM oldj->'attempt' OR j->'deadline_at' IS DISTINCT FROM oldj->'deadline_at' OR (after_state<>'queued' AND j->'owner' IS DISTINCT FROM oldj->'owner') THEN RAISE EXCEPTION 'claim ownership changed without a generation' USING ERRCODE='40001'; END IF;
  IF after_state='running' AND before_state<>'running' THEN RAISE EXCEPTION 'claim generation must advance' USING ERRCODE='40001'; END IF;
  IF (j->'progress'->>'processed_targets')::integer<(oldj->'progress'->>'processed_targets')::integer OR (j->'progress'->>'rows_acquired')::integer<(oldj->'progress'->>'rows_acquired')::integer THEN RAISE EXCEPTION 'claim progress cannot move backwards' USING ERRCODE='40001'; END IF;
 END IF;
 RETURN NEW;
END
$job$;
 ready_body text:=$ready$
BEGIN
 IF requested_limit<1 OR requested_limit>64 THEN RAISE EXCEPTION 'invalid network work limit' USING ERRCODE='22023'; END IF;
 PERFORM public.require_normal_installation();
 RETURN QUERY SELECT q.workspace_id FROM (
  SELECT r.workspace_id,public.log_work_clock_047(r.data->'job'->>'due_at') AS due FROM public.snmp_runs r WHERE r.data->'job'->>'mode'='background' AND r.data->>'state' IN ('queued','running','cancel_requested')
  UNION ALL
  SELECT r.workspace_id,public.log_work_clock_047(r.data->'job'->>'due_at') AS due FROM public.discovery_runs r WHERE r.data->'job'->>'mode'='background' AND r.data->>'state' IN ('queued','running','cancel_requested')
 ) q JOIN public.workspaces w ON w.id=q.workspace_id WHERE w.state='active' AND q.due<=clock_timestamp() GROUP BY q.workspace_id ORDER BY min(q.due),q.workspace_id LIMIT requested_limit;
END
$ready$;
 spec record; existing record;
BEGIN
 FOR spec IN SELECT * FROM (VALUES
 ('fence_network_job_048','','trigger',job_body,false),
 ('network_ready_workspaces_048','requested_limit integer','SETOF uuid',ready_body,true)
 ) AS definitions(name,args,result,body,definer) LOOP
  SELECT p.*,l.lanname INTO existing FROM pg_proc p JOIN pg_language l ON l.oid=p.prolang WHERE p.oid=to_regprocedure('public.'||spec.name||CASE WHEN spec.definer THEN '(integer)' ELSE '()' END);
  IF FOUND THEN
   IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=48) OR existing.prosrc<>spec.body OR existing.prosecdef<>spec.definer OR existing.lanname<>'plpgsql' OR existing.proconfig IS DISTINCT FROM ARRAY['search_path=pg_catalog, public'] THEN RAISE EXCEPTION 'network ownership function differs or is unowned'; END IF;
  ELSE
   EXECUTE format('CREATE FUNCTION public.%I(%s) RETURNS %s LANGUAGE plpgsql %s SET search_path=pg_catalog,public AS %L',spec.name,spec.args,spec.result,CASE WHEN spec.definer THEN 'SECURITY DEFINER' ELSE 'SECURITY INVOKER' END,spec.body);
  END IF;
  EXECUTE format('REVOKE ALL ON FUNCTION public.%I(%s) FROM PUBLIC',spec.name,CASE WHEN spec.definer THEN 'integer' ELSE '' END);
 END LOOP;
END $functions$;
DO $triggers$ DECLARE name text; BEGIN
 FOREACH name IN ARRAY ARRAY['discovery_runs','snmp_runs'] LOOP
  IF EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=to_regclass('public.'||name) AND tgname='network_job_write_fence_048' AND (tgfoid<>'public.fence_network_job_048()'::regprocedure OR tgtype<>31 OR tgenabled NOT IN ('O','A'))) THEN RAISE EXCEPTION 'network job trigger differs'; END IF;
  IF NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid=to_regclass('public.'||name) AND tgname='network_job_write_fence_048') THEN EXECUTE format('CREATE TRIGGER network_job_write_fence_048 BEFORE INSERT OR UPDATE OR DELETE ON public.%I FOR EACH ROW EXECUTE FUNCTION public.fence_network_job_048()',name); END IF;
 END LOOP;
END $triggers$;
DO $indexes$ DECLARE name text; relation text; expected_expr text; expected_pred text; existing record; BEGIN
 CREATE TEMP TABLE _network_index_shape_048(data jsonb,workspace_id uuid,id uuid) ON COMMIT DROP;
 CREATE INDEX _network_index_probe_048 ON _network_index_shape_048(public.log_work_clock_047(data->'job'->>'due_at'),workspace_id,id) WHERE data->'job'->>'mode'='background' AND data->>'state' IN ('queued','running','cancel_requested');
 SELECT pg_get_expr(indexprs,indrelid),pg_get_expr(indpred,indrelid) INTO expected_expr,expected_pred FROM pg_index WHERE indexrelid='pg_temp._network_index_probe_048'::regclass;
 FOREACH relation IN ARRAY ARRAY['snmp_runs','discovery_runs'] LOOP
  name:=CASE WHEN relation='snmp_runs' THEN 'snmp_job_due_048' ELSE 'discovery_job_due_048' END;
  IF to_regclass('public.'||name) IS NOT NULL THEN
   SELECT i.*,am.amname INTO existing FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_am am ON am.oid=c.relam WHERE i.indexrelid=to_regclass('public.'||name);
   IF NOT FOUND OR NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=48) OR existing.indrelid<>to_regclass('public.'||relation) OR existing.indisunique OR NOT existing.indisvalid OR NOT existing.indisready OR NOT existing.indislive OR existing.amname<>'btree' OR existing.indkey::text<>'0 1 2' OR pg_get_expr(existing.indexprs,existing.indrelid)<>expected_expr OR pg_get_expr(existing.indpred,existing.indrelid)<>expected_pred THEN RAISE EXCEPTION 'network due index differs or is unowned'; END IF;
  END IF;
 END LOOP;
 DROP TABLE pg_temp._network_index_shape_048;
END $indexes$;
CREATE INDEX IF NOT EXISTS snmp_job_due_048 ON snmp_runs(public.log_work_clock_047(data->'job'->>'due_at'),workspace_id,id) WHERE data->'job'->>'mode'='background' AND data->>'state' IN ('queued','running','cancel_requested');
CREATE INDEX IF NOT EXISTS discovery_job_due_048 ON discovery_runs(public.log_work_clock_047(data->'job'->>'due_at'),workspace_id,id) WHERE data->'job'->>'mode'='background' AND data->>'state' IN ('queued','running','cancel_requested');
INSERT INTO schema_migrations(version) VALUES(48) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,47)' IN definition)=0 AND position('generate_series(1,48)' IN definition)=0 THEN RAISE EXCEPTION 'network ownership migration-set guard cannot be bridged'; END IF;
  definition:=replace(definition,'generate_series(1,47)','generate_series(1,48)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>48','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>48','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
