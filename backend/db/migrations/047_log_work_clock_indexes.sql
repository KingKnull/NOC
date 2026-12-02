-- ADR-057. Index keys classify only explicit-offset ISO clocks. Other forms
-- retain the original SQL-cast path; no JSON/row/table/column is rewritten.
-- These immutable contracts MUST NOT be replaced behind existing stored keys.
DO $functions$ DECLARE
 clock_body text:=$clock_body$
BEGIN
 IF raw !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$' THEN RETURN NULL; END IF;
 BEGIN RETURN (CASE WHEN right(raw,1)='Z' THEN left(raw,-1)||'+00:00' ELSE raw END)::timestamptz;
 EXCEPTION WHEN data_exception THEN RETURN NULL;
 END;
END
$clock_body$;
 ready_body text:=$ready_body$
DECLARE due timestamptz:=public.log_work_clock_047(document->>'due_at'); created timestamptz:=public.log_work_clock_047(document->>'created_at');
BEGIN
 IF due IS NULL OR created IS NULL THEN RETURN NULL; END IF;
 IF document->>'state'='staged' THEN RETURN greatest(due,created+interval '30 seconds'); END IF;
 RETURN due;
END
$ready_body$;
 spec record; existing record;
BEGIN
 FOR spec IN SELECT * FROM (VALUES
  ('log_work_clock_047','raw','text',clock_body,ARRAY['search_path=pg_catalog','TimeZone=UTC','DateStyle=ISO,YMD']),
  ('log_work_ready_047','document','jsonb',ready_body,ARRAY['search_path=pg_catalog','TimeZone=UTC'])
 ) AS specs(name,argname,argtype,body,settings) LOOP
  SELECT p.*,l.lanname INTO existing FROM pg_proc p JOIN pg_language l ON l.oid=p.prolang
   WHERE p.oid=to_regprocedure(format('public.%I(%s)',spec.name,spec.argtype));
  IF FOUND THEN
   IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=47) OR existing.prosrc<>spec.body
    OR existing.provolatile<>'i' OR existing.proparallel<>'s' OR NOT existing.proisstrict
    OR existing.prosecdef OR existing.proretset OR existing.prokind<>'f' OR existing.lanname<>'plpgsql'
    OR existing.prorettype<>'timestamptz'::regtype OR existing.pronargs<>1
    OR existing.proargnames<>ARRAY[spec.argname] OR existing.proconfig IS DISTINCT FROM spec.settings THEN
    RAISE EXCEPTION 'log-work clock function differs or is unowned; review before migration';
   END IF;
  ELSE
   EXECUTE format('CREATE FUNCTION public.%I(%I %s) RETURNS timestamptz LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog SET TimeZone=%L %s AS %L',
    spec.name,spec.argname,spec.argtype,'UTC',CASE WHEN spec.argtype='text' THEN 'SET DateStyle=''ISO,YMD''' ELSE '' END,spec.body);
  END IF;
  EXECUTE format('REVOKE ALL ON FUNCTION public.%I(%s) FROM PUBLIC',spec.name,spec.argtype);
 END LOOP;
END $functions$;

-- Refuse unrelated same-name objects. Full replay does not rebuild/drop indexes.
DO $indexes$ DECLARE name text; idx record; BEGIN
 FOREACH name IN ARRAY ARRAY['log_work_due_047','log_work_recent_047','log_work_ready_047','log_work_legacy_047'] LOOP
  IF to_regclass('public.'||name) IS NOT NULL THEN
   SELECT i.*,am.amname INTO idx FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_am am ON am.oid=c.relam WHERE i.indexrelid=to_regclass('public.'||name);
   IF NOT FOUND THEN RAISE EXCEPTION 'log-work index name is occupied; review before migration'; END IF;
   IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=47) OR idx.indrelid<>'public.log_records'::regclass
    OR idx.indisunique OR NOT idx.indisvalid OR NOT idx.indisready OR NOT idx.indislive
    OR idx.amname<>'btree' OR idx.indpred IS NULL OR EXISTS(SELECT 1 FROM pg_constraint WHERE conindid=idx.indexrelid) THEN
    RAISE EXCEPTION 'log-work index differs or is unowned; review before migration';
   END IF;
  END IF;
 END LOOP;
END $indexes$;
CREATE INDEX IF NOT EXISTS log_work_due_047 ON log_records(workspace_id,kind,public.log_work_clock_047(data->>'due_at'),id)
 WHERE kind IN ('receipt','rule') AND data->>'state' IN ('staged','accepted','indexing','enabled') AND public.log_work_clock_047(data->>'due_at') IS NOT NULL AND public.log_work_clock_047(data->>'created_at') IS NOT NULL;
CREATE INDEX IF NOT EXISTS log_work_recent_047 ON log_records(workspace_id,kind,public.log_work_clock_047(data->>'created_at') DESC,id)
 WHERE kind IN ('receipt','rule') AND data->>'state' IN ('staged','accepted','indexing','enabled') AND public.log_work_clock_047(data->>'due_at') IS NOT NULL AND public.log_work_clock_047(data->>'created_at') IS NOT NULL;
CREATE INDEX IF NOT EXISTS log_work_ready_047 ON log_records(workspace_id,kind,public.log_work_ready_047(data),id)
 WHERE kind IN ('receipt','rule') AND data->>'state' IN ('staged','accepted','indexing','enabled') AND public.log_work_clock_047(data->>'due_at') IS NOT NULL AND public.log_work_clock_047(data->>'created_at') IS NOT NULL;
CREATE INDEX IF NOT EXISTS log_work_legacy_047 ON log_records(workspace_id,kind,id)
 WHERE kind IN ('receipt','rule') AND data->>'state' IN ('staged','accepted','indexing','enabled') AND (public.log_work_clock_047(data->>'due_at') IS NULL OR public.log_work_clock_047(data->>'created_at') IS NULL);

INSERT INTO schema_migrations(version) VALUES(47) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,46)' IN definition)=0 AND position('generate_series(1,47)' IN definition)=0 THEN RAISE EXCEPTION 'log-work clock migration-set guard cannot be bridged'; END IF;
  definition:=replace(definition,'generate_series(1,46)','generate_series(1,47)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>47','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>47','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
