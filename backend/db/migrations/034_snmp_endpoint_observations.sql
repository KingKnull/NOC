-- Bounded ARP/FDB endpoint observation retention for the approved SNMP
-- workflow (ADR-043). Rows record exactly what a polled device table reported
-- at observed_at: they never establish live presence, are never aggregated or
-- merged, and absence of a row never establishes absence of an endpoint. No
-- request, collection or publication is performed by a migration.
CREATE TABLE IF NOT EXISTS snmp_endpoint_observations (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version=1),
 run_id uuid GENERATED ALWAYS AS ((data->>'run_id')::uuid) STORED NOT NULL,
 plan_id uuid GENERATED ALWAYS AS ((data->>'plan_id')::uuid) STORED NOT NULL,
 connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,run_id) REFERENCES snmp_runs(workspace_id,id),
 FOREIGN KEY(workspace_id,plan_id) REFERENCES snmp_plans(workspace_id,id),
 FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='snmp_endpoint_observation' AND data->>'table_source' IN ('arp','fdb')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','run_id','plan_id','connector_id','site','observed_at','table_source','source_row_id','if_index','phys_address','config_hash','profile_hash']),
 CHECK(length(data->>'source_row_id') BETWEEN 1 AND 128 AND length(data->>'phys_address')=17 AND length(data->>'config_hash')=64 AND length(data->>'profile_hash')=64),
 CHECK((data->>'if_index')::integer BETWEEN 1 AND 2147483647),
 CHECK(((data->>'table_source')='arp' AND jsonb_typeof(data->'network_address')='string' AND length(data->>'network_address') BETWEEN 1 AND 45) OR ((data->>'table_source')='fdb' AND jsonb_typeof(data->'network_address')='null')),
 CHECK(jsonb_typeof(data->'if_name')='null' OR (jsonb_typeof(data->'if_name')='string' AND length(data->>'if_name') BETWEEN 1 AND 255)),
 CHECK(octet_length(data::text)<=4096)
);
CREATE INDEX IF NOT EXISTS snmp_endpoint_run ON snmp_endpoint_observations(workspace_id,run_id,id);
CREATE INDEX IF NOT EXISTS snmp_endpoint_fresh ON snmp_endpoint_observations(workspace_id,run_id,(data->>'observed_at'));
ALTER TABLE snmp_endpoint_observations ENABLE ROW LEVEL SECURITY;
ALTER TABLE snmp_endpoint_observations FORCE ROW LEVEL SECURITY;
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['snmp_endpoint_observations'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;
CREATE OR REPLACE FUNCTION fence_snmp_endpoint_writes() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'snmp endpoint evidence is retained' USING ERRCODE='42501'; END IF;
 IF TG_OP='UPDATE' THEN RAISE EXCEPTION 'snmp endpoint evidence is immutable' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501';
 END IF;
 IF (SELECT count(*) FROM public.snmp_endpoint_observations WHERE workspace_id=NEW.workspace_id)>=5000 THEN
  RAISE EXCEPTION 'snmp endpoint capacity reached' USING ERRCODE='54000';
 END IF;
 IF (SELECT count(*) FROM public.snmp_endpoint_observations WHERE workspace_id=NEW.workspace_id AND run_id=NEW.run_id)>=100 THEN
  RAISE EXCEPTION 'snmp run endpoint capacity reached' USING ERRCODE='54000';
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_snmp_endpoint_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS snmp_endpoint_write_fence ON snmp_endpoint_observations;
CREATE TRIGGER snmp_endpoint_write_fence BEFORE INSERT OR UPDATE OR DELETE ON snmp_endpoint_observations FOR EACH ROW EXECUTE FUNCTION fence_snmp_endpoint_writes();
INSERT INTO schema_migrations(version) VALUES(34) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,33)' IN definition)=0 AND position('generate_series(1,34)' IN definition)=0 THEN RAISE EXCEPTION 'snmp recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,33)','generate_series(1,34)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>34','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>34','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
