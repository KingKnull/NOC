-- Approved finite network probes extend the existing inventory review boundary.
-- No scans or asset adoption are performed by a migration.
CREATE TABLE IF NOT EXISTS discovery_plans (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 requested_by uuid GENERATED ALWAYS AS ((data->>'requested_by')::uuid) STORED NOT NULL,
 approved_by uuid GENERATED ALWAYS AS ((data->>'approved_by')::uuid) STORED,
 connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,requested_by) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,approved_by) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'state' IN ('proposed','approved','revoked')),
 CHECK(jsonb_typeof(data->'config')='object' AND jsonb_typeof(data->'site')='string' AND length(btrim(data->>'site')) BETWEEN 1 AND 128),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','name','site','reason','config','config_hash','requested_by','state','validity_minutes']),
 CHECK(length(data->>'config_hash')=64 AND (data->>'validity_minutes')::integer BETWEEN 1 AND 1440),
 CHECK(octet_length(data::text)<=32768),
 CHECK(data->>'state'<>'approved' OR (approved_by IS NOT NULL AND connector_id IS NOT NULL AND approved_by<>requested_by AND data ? 'expires_at'))
);
CREATE INDEX IF NOT EXISTS discovery_plan_scope ON discovery_plans(workspace_id,(data->>'site'),(data->>'state'),id);

CREATE TABLE IF NOT EXISTS discovery_runs (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 plan_id uuid GENERATED ALWAYS AS ((data->>'plan_id')::uuid) STORED NOT NULL,
 requester_id uuid GENERATED ALWAYS AS ((data->>'requested_by')::uuid) STORED NOT NULL,
 connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,plan_id) REFERENCES discovery_plans(workspace_id,id),
 FOREIGN KEY(workspace_id,requester_id) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'state' IN ('running','completed','interrupted','authorization_changed','failed')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','plan_id','site','config','config_hash','requested_by','state','lease_until','generation','snapshot_id','plan_version']),
 CHECK(length(data->>'config_hash')=64 AND jsonb_typeof(data->'config')='object' AND (data->>'generation')::bigint=1),
 CHECK(octet_length(data::text)<=131072)
);
CREATE INDEX IF NOT EXISTS discovery_run_plan ON discovery_runs(workspace_id,plan_id,id);
CREATE INDEX IF NOT EXISTS discovery_run_active ON discovery_runs(workspace_id,(data->>'state'),(data->>'lease_until'));
ALTER TABLE discovery_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE discovery_plans FORCE ROW LEVEL SECURITY;
ALTER TABLE discovery_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE discovery_runs FORCE ROW LEVEL SECURITY;
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['discovery_plans','discovery_runs'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;
CREATE OR REPLACE FUNCTION fence_discovery_writes() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'discovery evidence is retained' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501';
 END IF;
 IF TG_OP='UPDATE' THEN
  IF NEW.data->'config' IS DISTINCT FROM OLD.data->'config' OR NEW.data->>'config_hash' IS DISTINCT FROM OLD.data->>'config_hash'
   OR NEW.data->>'site' IS DISTINCT FROM OLD.data->>'site' OR NEW.data->>'requested_by' IS DISTINCT FROM OLD.data->>'requested_by'
   OR NEW.data->>'created_at' IS DISTINCT FROM OLD.data->>'created_at'
   OR NEW.data->'resolved_targets' IS DISTINCT FROM OLD.data->'resolved_targets'
   OR (TG_TABLE_NAME='discovery_plans' AND (NEW.data->>'name' IS DISTINCT FROM OLD.data->>'name' OR NEW.data->>'reason' IS DISTINCT FROM OLD.data->>'reason' OR NEW.data->>'validity_minutes' IS DISTINCT FROM OLD.data->>'validity_minutes')) THEN
   RAISE EXCEPTION 'discovery scope and original provenance are immutable' USING ERRCODE='42501';
  END IF;
  IF TG_TABLE_NAME='discovery_runs' AND OLD.data->>'state'<>'running' THEN
   RAISE EXCEPTION 'completed discovery evidence is immutable' USING ERRCODE='42501';
  END IF;
  IF TG_TABLE_NAME='discovery_plans' AND OLD.data->>'state'='revoked' THEN
   RAISE EXCEPTION 'revoked discovery authority cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF TG_TABLE_NAME='discovery_plans' AND (SELECT count(*) FROM public.discovery_plans WHERE workspace_id=NEW.workspace_id)>=50 THEN
   RAISE EXCEPTION 'discovery plan capacity reached' USING ERRCODE='54000';
  END IF;
  -- NEW has a different composite type on plans. Keep the run-only field
  -- reference inside its own branch; SQL boolean short-circuiting does not
  -- prevent PostgreSQL from resolving an absent record field.
  IF TG_TABLE_NAME='discovery_runs' THEN
   IF (SELECT count(*) FROM public.discovery_runs WHERE workspace_id=NEW.workspace_id AND plan_id=NEW.plan_id)>=100 THEN
    RAISE EXCEPTION 'discovery run capacity reached' USING ERRCODE='54000';
   END IF;
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_discovery_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS discovery_plan_write_fence ON discovery_plans;
CREATE TRIGGER discovery_plan_write_fence BEFORE INSERT OR UPDATE OR DELETE ON discovery_plans FOR EACH ROW EXECUTE FUNCTION fence_discovery_writes();
DROP TRIGGER IF EXISTS discovery_run_write_fence ON discovery_runs;
CREATE TRIGGER discovery_run_write_fence BEFORE INSERT OR UPDATE OR DELETE ON discovery_runs FOR EACH ROW EXECUTE FUNCTION fence_discovery_writes();
INSERT INTO schema_migrations(version) VALUES(25) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text;
 schema_guard text := '(SELECT coalesce(array_agg(version ORDER BY version),''{}''::integer[]) FROM public.schema_migrations) IS DISTINCT FROM ARRAY(SELECT generate_series(1,25))';
BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>25','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>25','g');
  -- Validate every version before any mutation or idempotent receipt return.
  -- Maximum/count alone can hide a missing required migration behind version 0.
  -- Keep the bridge idempotent and fail if the expected function body is absent.
  IF position(schema_guard IN definition)=0 THEN
   IF position(E'\nBEGIN\n' IN definition)=0 THEN RAISE EXCEPTION 'recovery function body cannot be bridged'; END IF;
   definition:=regexp_replace(definition,E'\nBEGIN\n',E'\nBEGIN\n IF '||schema_guard||E' THEN RAISE EXCEPTION ''recovery migration ledger is incomplete or unsupported'' USING ERRCODE=''23514''; END IF;\n');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
