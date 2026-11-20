-- Operational log metadata; raw log bytes live only in protected external storage.
CREATE TABLE IF NOT EXISTS log_records (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('source','rule','saved_search','receipt','detection','evidence','search_history','retention','export')),
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','site','version','created_at','updated_at']),
 CHECK(jsonb_typeof(data->'site')='string' AND octet_length(data->>'site')<=256),
 CHECK(octet_length(data::text)<=65536)
);
-- Startup replays these scripts. Once 023 is applied, later migrations own
-- extensions to this constraint (043 adds anomaly/baseline records). Replacing
-- it with the original kinds would reject retained records on the next restart.
DO $kinds$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=23) THEN
  ALTER TABLE log_records DROP CONSTRAINT IF EXISTS log_records_kind_check;
  ALTER TABLE log_records ADD CONSTRAINT log_records_kind_check CHECK(kind IN ('source','rule','saved_search','receipt','detection','evidence','search_history','retention','export'));
 END IF;
END $kinds$;
CREATE INDEX IF NOT EXISTS log_records_scope ON log_records(workspace_id,kind,(data->>'site'),id);
CREATE INDEX IF NOT EXISTS log_records_work ON log_records(workspace_id,kind,(data->>'state'),(data->>'due_at'),id);
CREATE TABLE IF NOT EXISTS log_record_history (
 workspace_id uuid NOT NULL, record_id uuid NOT NULL, version bigint NOT NULL,
 data jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,record_id,version), FOREIGN KEY(workspace_id,record_id) REFERENCES log_records(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND octet_length(data::text)<=65536)
);
ALTER TABLE log_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_records FORCE ROW LEVEL SECURITY;
ALTER TABLE log_record_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_record_history FORCE ROW LEVEL SECURITY;
DO $policies$ DECLARE name text; BEGIN
 FOREACH name IN ARRAY ARRAY['log_records','log_record_history'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',name);
  END IF;
 END LOOP;
END $policies$;
CREATE OR REPLACE FUNCTION fence_log_records() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' OR (TG_TABLE_NAME='log_record_history' AND TG_OP='UPDATE') THEN RAISE EXCEPTION 'log metadata history is retained' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501'; END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_log_records() FROM PUBLIC;
DROP TRIGGER IF EXISTS log_records_fence ON log_records;
CREATE TRIGGER log_records_fence BEFORE INSERT OR UPDATE OR DELETE ON log_records FOR EACH ROW EXECUTE FUNCTION fence_log_records();
DROP TRIGGER IF EXISTS log_history_fence ON log_record_history;
CREATE TRIGGER log_history_fence BEFORE INSERT OR UPDATE OR DELETE ON log_record_history FOR EACH ROW EXECUTE FUNCTION fence_log_records();
INSERT INTO schema_migrations(version) VALUES(23) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>23','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>23','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
