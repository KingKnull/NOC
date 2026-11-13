DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=21) THEN
  CREATE TABLE telemetry_admission_buckets (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),scope_key text NOT NULL,
   policy_hash text NOT NULL CHECK(policy_hash ~ '^[a-f0-9]{64}$'),
   sample_tokens bigint NOT NULL CHECK(sample_tokens>=0),byte_tokens bigint NOT NULL CHECK(byte_tokens>=0),
   updated_at timestamptz NOT NULL,PRIMARY KEY(workspace_id,scope_key),
   CHECK(scope_key='workspace' OR scope_key ~ '^collector:[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$')
  );
  CREATE TABLE telemetry_series_registry (
   workspace_id uuid NOT NULL,connector_id uuid NOT NULL,series_hash text NOT NULL CHECK(series_hash ~ '^[a-f0-9]{64}$'),
   last_attempt_at timestamptz NOT NULL,PRIMARY KEY(workspace_id,connector_id,series_hash),
   FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id)
  );
  CREATE INDEX telemetry_series_expiry ON telemetry_series_registry(workspace_id,last_attempt_at);
  ALTER TABLE telemetry_admission_buckets ENABLE ROW LEVEL SECURITY;
  ALTER TABLE telemetry_admission_buckets FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON telemetry_admission_buckets USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  ALTER TABLE telemetry_series_registry ENABLE ROW LEVEL SECURITY;
  ALTER TABLE telemetry_series_registry FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON telemetry_series_registry USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(21);
 END IF;
END $migration$;

-- Quota metadata is included in complete raw backups/census. Preserve the
-- recovery fence and exact schema gate for matching schema-021 tooling.
DO $bridge$ DECLARE definition text;function_name text;BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  definition:=replace(definition,'max(version) FROM public.schema_migrations)<>20','max(version) FROM public.schema_migrations)<>21');
  definition:=replace(definition,'count(*) FROM public.schema_migrations)<>20','count(*) FROM public.schema_migrations)<>21');
  EXECUTE definition;
 END LOOP;
END $bridge$;
