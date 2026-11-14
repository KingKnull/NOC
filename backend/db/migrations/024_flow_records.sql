-- Bounded normalized flow evidence; five-tuples are records, not metric labels.
CREATE TABLE IF NOT EXISTS flow_records (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 connector_id uuid NOT NULL, record_key text NOT NULL CHECK(length(record_key)=64),
 definition_hash text NOT NULL CHECK(length(definition_hash)=64),
 site text NOT NULL, end_ms bigint NOT NULL, received_at timestamptz NOT NULL,
 data jsonb NOT NULL CHECK(jsonb_typeof(data)='object' AND octet_length(data::text)<=8192),
 PRIMARY KEY(workspace_id,connector_id,record_key)
);
CREATE INDEX IF NOT EXISTS flow_window ON flow_records(workspace_id,connector_id,definition_hash,end_ms,record_key);
ALTER TABLE flow_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE flow_records FORCE ROW LEVEL SECURITY;
DO $policy$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename='flow_records' AND policyname='workspace_boundary') THEN
  CREATE POLICY workspace_boundary ON flow_records USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
 END IF;
END $policy$;
CREATE OR REPLACE FUNCTION fence_flow_records() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'flow evidence is immutable' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501'; END IF;
 IF (SELECT count(*) FROM public.flow_records WHERE workspace_id=NEW.workspace_id AND connector_id=NEW.connector_id)>=5000 THEN RAISE EXCEPTION 'flow record budget reached' USING ERRCODE='54000'; END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_flow_records() FROM PUBLIC;
DROP TRIGGER IF EXISTS flow_record_fence ON flow_records;
CREATE TRIGGER flow_record_fence BEFORE INSERT OR UPDATE OR DELETE ON flow_records FOR EACH ROW EXECUTE FUNCTION fence_flow_records();
INSERT INTO schema_migrations(version) VALUES(24) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>24','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>24','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
