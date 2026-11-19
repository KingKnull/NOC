-- Approved bounded read-only SNMP neighbor acquisition workflow. Secrets never
-- enter this schema: plans reference operator-provisioned credential profiles
-- by name only. No request, collection or publication is performed by a
-- migration.
CREATE TABLE IF NOT EXISTS snmp_plans (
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
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='snmp_plan' AND data->>'state' IN ('proposed','approved','revoked')),
 CHECK(jsonb_typeof(data->'config')='object' AND jsonb_typeof(data->'site')='string' AND length(btrim(data->>'site')) BETWEEN 1 AND 128),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','name','site','reason','config','config_hash','requested_by','state','validity_minutes','target_count','credential_kind','profile_hash','connector_id']),
 CHECK(length(data->>'config_hash')=64 AND length(data->>'profile_hash')=64 AND (data->>'validity_minutes')::integer BETWEEN 1 AND 1440 AND (data->>'target_count')::integer BETWEEN 1 AND 4),
 CHECK(data->>'credential_kind' IN ('v2c','v3-authPriv') AND length(btrim(data->'config'->>'credential_ref')) BETWEEN 1 AND 32),
 CHECK(octet_length(data::text)<=32768),
 CHECK(data->>'state'<>'approved' OR (approved_by IS NOT NULL AND data->>'approved_by'<>data->>'requested_by' AND data ? 'expires_at'))
);
CREATE INDEX IF NOT EXISTS snmp_plan_scope ON snmp_plans(workspace_id,(data->>'site'),(data->>'state'),id);

CREATE TABLE IF NOT EXISTS snmp_runs (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 plan_id uuid GENERATED ALWAYS AS ((data->>'plan_id')::uuid) STORED NOT NULL,
 requester_id uuid GENERATED ALWAYS AS ((data->>'requested_by')::uuid) STORED NOT NULL,
 connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,plan_id) REFERENCES snmp_plans(workspace_id,id),
 FOREIGN KEY(workspace_id,requester_id) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='snmp_run' AND data->>'state' IN ('running','completed','completed_truncated','authorization_changed','failed')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','plan_id','site','config_hash','connector_id','profile_hash','requested_by','requested_at','state','lease_until','plan_version','actor']),
 CHECK(length(data->>'config_hash')=64 AND length(data->>'profile_hash')=64 AND (data->>'plan_version')::bigint>=1),
 CHECK(octet_length(data::text)<=131072)
);
CREATE INDEX IF NOT EXISTS snmp_run_plan ON snmp_runs(workspace_id,plan_id,id);
CREATE INDEX IF NOT EXISTS snmp_run_active ON snmp_runs(workspace_id,(data->>'state'),(data->>'lease_until'));
ALTER TABLE snmp_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE snmp_plans FORCE ROW LEVEL SECURITY;
ALTER TABLE snmp_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE snmp_runs FORCE ROW LEVEL SECURITY;
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['snmp_plans','snmp_runs'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;
CREATE OR REPLACE FUNCTION fence_snmp_writes() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'snmp workflow evidence is retained' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501';
 END IF;
 IF TG_OP='UPDATE' THEN
  IF NEW.data->'config' IS DISTINCT FROM OLD.data->'config' OR NEW.data->>'config_hash' IS DISTINCT FROM OLD.data->>'config_hash'
   OR NEW.data->>'profile_hash' IS DISTINCT FROM OLD.data->>'profile_hash'
   OR NEW.data->>'credential_kind' IS DISTINCT FROM OLD.data->>'credential_kind'
   OR NEW.data->>'site' IS DISTINCT FROM OLD.data->>'site' OR NEW.data->>'requested_by' IS DISTINCT FROM OLD.data->>'requested_by'
   OR NEW.data->>'created_at' IS DISTINCT FROM OLD.data->>'created_at'
   OR (TG_TABLE_NAME='snmp_plans' AND (NEW.data->>'name' IS DISTINCT FROM OLD.data->>'name' OR NEW.data->>'reason' IS DISTINCT FROM OLD.data->>'reason' OR NEW.data->>'validity_minutes' IS DISTINCT FROM OLD.data->>'validity_minutes' OR NEW.data->>'target_count' IS DISTINCT FROM OLD.data->>'target_count' OR NEW.data->>'connector_id' IS DISTINCT FROM OLD.data->>'connector_id')) THEN
   RAISE EXCEPTION 'snmp scope and original provenance are immutable' USING ERRCODE='42501';
  END IF;
  IF TG_TABLE_NAME='snmp_runs' AND OLD.data->>'state'<>'running' THEN
   RAISE EXCEPTION 'completed snmp run evidence is immutable' USING ERRCODE='42501';
  END IF;
  IF TG_TABLE_NAME='snmp_plans' AND OLD.data->>'state'='revoked' THEN
   RAISE EXCEPTION 'revoked snmp authority cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF TG_TABLE_NAME='snmp_plans' AND (SELECT count(*) FROM public.snmp_plans WHERE workspace_id=NEW.workspace_id)>=50 THEN
   RAISE EXCEPTION 'snmp plan capacity reached' USING ERRCODE='54000';
  END IF;
  IF TG_TABLE_NAME='snmp_runs' THEN
   IF (SELECT count(*) FROM public.snmp_runs WHERE workspace_id=NEW.workspace_id AND plan_id=NEW.plan_id)>=100 THEN
    RAISE EXCEPTION 'snmp run capacity reached' USING ERRCODE='54000';
   END IF;
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_snmp_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS snmp_plan_write_fence ON snmp_plans;
CREATE TRIGGER snmp_plan_write_fence BEFORE INSERT OR UPDATE OR DELETE ON snmp_plans FOR EACH ROW EXECUTE FUNCTION fence_snmp_writes();
DROP TRIGGER IF EXISTS snmp_run_write_fence ON snmp_runs;
CREATE TRIGGER snmp_run_write_fence BEFORE INSERT OR UPDATE OR DELETE ON snmp_runs FOR EACH ROW EXECUTE FUNCTION fence_snmp_writes();
INSERT INTO schema_migrations(version) VALUES(33) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,32)' IN definition)=0 AND position('generate_series(1,33)' IN definition)=0 THEN RAISE EXCEPTION 'snmp recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,32)','generate_series(1,33)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>33','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>33','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
