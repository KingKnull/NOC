-- ADR-014: certificate-enrolled native sources; no Telegraf credentials and no
-- production enrollment/CA generation. Exact samples live in encrypted journal.
CREATE TABLE IF NOT EXISTS sentinel_enrollments (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED NOT NULL,
 proposed_by uuid GENERATED ALWAYS AS ((data->>'proposed_by')::uuid) STORED NOT NULL,
 approved_by uuid GENERATED ALWAYS AS ((data->>'approved_by')::uuid) STORED,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
 FOREIGN KEY(workspace_id,proposed_by) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,approved_by) REFERENCES memberships(workspace_id,user_id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','site','asset_id','hostname','proposed_by','configuration_yaml','config_revision','config_sha256','state','created_at']),
 CHECK(data->>'state' IN ('proposed','approved','enrolled')),
 CHECK(length(data->>'site') BETWEEN 1 AND 128 AND length(data->>'hostname') BETWEEN 1 AND 253 AND data->>'config_sha256' ~ '^[a-f0-9]{64}$' AND data->>'config_revision' ~ '^[1-9][0-9]{0,19}$'),
 CHECK(data->>'state'='proposed' OR (approved_by IS NOT NULL AND approved_by<>proposed_by AND data ?& ARRAY['_token_sha256','approved_at','expires_at'] AND data->>'_token_sha256' ~ '^[a-f0-9]{64}$')),
 CHECK(data->>'state'<>'enrolled' OR data ?& ARRAY['agent_id','_request_sha256','_issuance']),
 CHECK(octet_length(data::text)<=262144)
);
CREATE UNIQUE INDEX IF NOT EXISTS sentinel_enrollment_token ON sentinel_enrollments(workspace_id,(data->>'_token_sha256')) WHERE data ? '_token_sha256';

CREATE TABLE IF NOT EXISTS sentinel_agents (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED NOT NULL,
 source_id uuid GENERATED ALWAYS AS ((data->>'source_id')::uuid) STORED NOT NULL,
 enrollment_id uuid GENERATED ALWAYS AS ((data->>'enrollment_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,source_id), UNIQUE(workspace_id,enrollment_id),
 FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
 FOREIGN KEY(workspace_id,source_id) REFERENCES connectors(workspace_id,id),
 FOREIGN KEY(workspace_id,enrollment_id) REFERENCES sentinel_enrollments(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','site','asset_id','source_id','hostname','state','source_state','certificate_sha256','certificate_expires_at','certificate_not_before','desired_config_revision','desired_config_sha256','applied_config_revision','applied_config_sha256','_certificate_pem','_csr_sha256','created_at']),
 CHECK(data->>'state' IN ('active','revoked') AND data->>'source_state' IN ('active','revoked')),
 CHECK(data->>'certificate_sha256' ~ '^[a-f0-9]{64}$' AND data->>'_csr_sha256' ~ '^[a-f0-9]{64}$' AND length(data->>'site') BETWEEN 1 AND 128 AND length(data->>'hostname') BETWEEN 1 AND 253),
 CHECK(data->>'desired_config_revision' ~ '^[1-9][0-9]{0,19}$' AND data->>'desired_config_sha256' ~ '^[a-f0-9]{64}$'),
 CHECK(NOT data ? 'producer_id' OR data->>'producer_id' ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'),
 CHECK(octet_length(data::text)<=65536)
);
CREATE UNIQUE INDEX IF NOT EXISTS sentinel_active_asset ON sentinel_agents(workspace_id,asset_id) WHERE data->>'state'='active';

CREATE TABLE IF NOT EXISTS sentinel_configurations (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 agent_id uuid GENERATED ALWAYS AS ((data->>'agent_id')::uuid) STORED NOT NULL,
 proposed_by uuid GENERATED ALWAYS AS ((data->>'proposed_by')::uuid) STORED NOT NULL,
 approved_by uuid GENERATED ALWAYS AS ((data->>'approved_by')::uuid) STORED,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,agent_id) REFERENCES sentinel_agents(workspace_id,id),
 FOREIGN KEY(workspace_id,proposed_by) REFERENCES memberships(workspace_id,user_id),
 FOREIGN KEY(workspace_id,approved_by) REFERENCES memberships(workspace_id,user_id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','site','agent_id','revision','sha256','configuration_yaml','state','proposed_by','created_at']),
 CHECK(data->>'state' IN ('proposed','approved') AND data->>'revision' ~ '^[1-9][0-9]{0,19}$' AND data->>'sha256' ~ '^[a-f0-9]{64}$'),
 CHECK(data->>'state'<>'approved' OR (approved_by IS NOT NULL AND approved_by<>proposed_by AND data ? 'approved_at')),
 CHECK(octet_length(data::text)<=131072)
);

CREATE TABLE IF NOT EXISTS sentinel_samples (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 agent_id uuid GENERATED ALWAYS AS ((data->>'agent_id')::uuid) STORED NOT NULL,
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED NOT NULL,
 source_id uuid GENERATED ALWAYS AS ((data->>'source_id')::uuid) STORED NOT NULL,
 producer_id uuid GENERATED ALWAYS AS ((data->>'producer_id')::uuid) STORED NOT NULL,
 sequence text GENERATED ALWAYS AS (data->>'sequence') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,agent_id,producer_id,sequence),
 FOREIGN KEY(workspace_id,agent_id) REFERENCES sentinel_agents(workspace_id,id),
 FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
 FOREIGN KEY(workspace_id,source_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','receipt_id','site','asset_id','source_id','agent_id','producer_id','sequence','certificate_sha256','config_revision','config_sha256','collector','sha256','journal_key','received_at','observed_at','measurements','state','projection_offset','projection_attempts','generation']),
 CHECK(data->>'state' IN ('accepted','indexed','retry_pending','quarantined')),
 CHECK(sequence ~ '^[1-9][0-9]{0,19}$' AND data->>'sha256' ~ '^[a-f0-9]{64}$' AND data->>'journal_key' ~ '^[a-f0-9]{64}$'),
 CHECK((data->>'measurements')::integer BETWEEN 0 AND 4096 AND (data->>'projection_offset')::integer BETWEEN 0 AND (data->>'measurements')::integer AND (data->>'projection_attempts')::bigint>=0 AND (data->>'generation')::bigint>=0),
 CHECK(octet_length(data::text)<=32768)
);
CREATE INDEX IF NOT EXISTS sentinel_pending_projection ON sentinel_samples(workspace_id,(data->>'received_at'),id) WHERE data->>'state' IN ('accepted','retry_pending');

-- A generated revision column allows a real composite uniqueness constraint.
ALTER TABLE sentinel_configurations ADD COLUMN IF NOT EXISTS revision text GENERATED ALWAYS AS (data->>'revision') STORED;
CREATE UNIQUE INDEX IF NOT EXISTS sentinel_configuration_revision ON sentinel_configurations(workspace_id,agent_id,revision);

DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['sentinel_enrollments','sentinel_agents','sentinel_configurations','sentinel_samples'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',table_name);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;

CREATE OR REPLACE FUNCTION fence_sentinel_writes() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE budget integer; retained integer;
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'native identity and original receipts are retained' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN RAISE EXCEPTION 'native workspace is paused' USING ERRCODE='42501'; END IF;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=NEW.workspace_id FOR UPDATE;
 IF TG_OP='INSERT' THEN
  budget:=CASE TG_TABLE_NAME WHEN 'sentinel_agents' THEN 100 WHEN 'sentinel_enrollments' THEN 100 WHEN 'sentinel_configurations' THEN 3200 ELSE 100000 END;
  EXECUTE format('SELECT count(*) FROM public.%I WHERE workspace_id=$1',TG_TABLE_NAME) INTO retained USING NEW.workspace_id;
  IF retained>=budget THEN RAISE EXCEPTION 'native retained capacity reached' USING ERRCODE='54000'; END IF;
  IF TG_TABLE_NAME='sentinel_configurations' THEN
   IF (SELECT count(*) FROM public.sentinel_configurations WHERE workspace_id=NEW.workspace_id AND agent_id=(NEW.data->>'agent_id')::uuid)>=32 THEN RAISE EXCEPTION 'native revision capacity reached' USING ERRCODE='54000'; END IF;
  END IF;
  IF TG_TABLE_NAME IN ('sentinel_agents','sentinel_enrollments') THEN
   IF NOT EXISTS(SELECT 1 FROM public.assets WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'asset_id')::uuid AND data->>'site'=NEW.data->>'site') THEN RAISE EXCEPTION 'native asset scope differs' USING ERRCODE='42501'; END IF;
  END IF;
  IF TG_TABLE_NAME IN ('sentinel_samples','sentinel_configurations') THEN
   IF NOT EXISTS(SELECT 1 FROM public.sentinel_agents WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid AND data->>'site'=NEW.data->>'site' AND data->>'asset_id'=NEW.data->>'asset_id') THEN RAISE EXCEPTION 'native agent scope differs' USING ERRCODE='42501'; END IF;
  END IF;
  IF TG_TABLE_NAME='sentinel_samples' THEN
   IF NOT EXISTS(SELECT 1 FROM public.sentinel_agents WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid AND data->>'source_id'=NEW.data->>'source_id' AND data->>'certificate_sha256'=NEW.data->>'certificate_sha256' AND data->>'producer_id'=NEW.data->>'producer_id' AND data->>'state'='active') THEN RAISE EXCEPTION 'native sample enrolled provenance differs' USING ERRCODE='42501'; END IF;
  END IF;
 ELSE
  IF NEW.workspace_id<>OLD.workspace_id OR NEW.id<>OLD.id OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'native record identity/version changed' USING ERRCODE='42501'; END IF;
  IF TG_TABLE_NAME='sentinel_enrollments' THEN
   IF (NEW.data-ARRAY['version','updated_at','state','approved_by','approved_at','expires_at','_token_sha256','agent_id','_request_sha256','_issuance']) IS DISTINCT FROM (OLD.data-ARRAY['version','updated_at','state','approved_by','approved_at','expires_at','_token_sha256','agent_id','_request_sha256','_issuance']) OR
    (OLD.data->>'state'<>'proposed' AND (NEW.data->>'approved_by' IS DISTINCT FROM OLD.data->>'approved_by' OR NEW.data->>'approved_at' IS DISTINCT FROM OLD.data->>'approved_at' OR NEW.data->>'expires_at' IS DISTINCT FROM OLD.data->>'expires_at' OR NEW.data->>'_token_sha256' IS DISTINCT FROM OLD.data->>'_token_sha256')) OR OLD.data->>'state'='enrolled' OR NOT ((OLD.data->>'state'='proposed' AND NEW.data->>'state'='approved') OR (OLD.data->>'state'='approved' AND NEW.data->>'state'='enrolled')) THEN RAISE EXCEPTION 'native enrollment scope/issuance is immutable' USING ERRCODE='42501'; END IF;
  ELSIF TG_TABLE_NAME='sentinel_configurations' THEN
   IF (NEW.data-ARRAY['version','updated_at','state','approved_by','approved_at']) IS DISTINCT FROM (OLD.data-ARRAY['version','updated_at','state','approved_by','approved_at']) OR OLD.data->>'state'<>'proposed' OR NEW.data->>'state'<>'approved' THEN RAISE EXCEPTION 'native configuration approval is immutable' USING ERRCODE='42501'; END IF;
  ELSIF TG_TABLE_NAME='sentinel_samples' THEN
   IF (NEW.data-ARRAY['version','updated_at','state','projection_offset','projection_attempts','projection_owner','projection_error','lease_until','generation','retry_at']) IS DISTINCT FROM (OLD.data-ARRAY['version','updated_at','state','projection_offset','projection_attempts','projection_owner','projection_error','lease_until','generation','retry_at']) OR OLD.data->>'state' IN ('indexed','quarantined') THEN RAISE EXCEPTION 'native exact receipt/provenance is immutable' USING ERRCODE='42501'; END IF;
  ELSE
   IF NEW.data->>'site' IS DISTINCT FROM OLD.data->>'site' OR NEW.data->>'asset_id' IS DISTINCT FROM OLD.data->>'asset_id' OR NEW.data->>'source_id' IS DISTINCT FROM OLD.data->>'source_id' OR NEW.data->>'hostname' IS DISTINCT FROM OLD.data->>'hostname' OR NEW.data->>'enrollment_id' IS DISTINCT FROM OLD.data->>'enrollment_id' OR NEW.data->>'certificate_sha256' IS DISTINCT FROM OLD.data->>'certificate_sha256' OR NEW.data->>'certificate_expires_at' IS DISTINCT FROM OLD.data->>'certificate_expires_at' OR NEW.data->>'certificate_not_before' IS DISTINCT FROM OLD.data->>'certificate_not_before' OR NEW.data->>'_certificate_pem' IS DISTINCT FROM OLD.data->>'_certificate_pem' OR NEW.data->>'_csr_sha256' IS DISTINCT FROM OLD.data->>'_csr_sha256' OR NEW.data->>'created_at' IS DISTINCT FROM OLD.data->>'created_at' OR (OLD.data ? 'producer_id' AND NEW.data->>'producer_id' IS DISTINCT FROM OLD.data->>'producer_id') OR OLD.data->>'state'='revoked' THEN RAISE EXCEPTION 'native enrolled identity is immutable' USING ERRCODE='42501'; END IF;
   IF NEW.data->>'desired_config_revision' IS DISTINCT FROM OLD.data->>'desired_config_revision' OR NEW.data->>'desired_config_sha256' IS DISTINCT FROM OLD.data->>'desired_config_sha256' THEN
    IF (NEW.data->>'desired_config_revision')::numeric<=(OLD.data->>'desired_config_revision')::numeric OR NOT EXISTS(SELECT 1 FROM public.sentinel_configurations WHERE workspace_id=NEW.workspace_id AND agent_id=NEW.id AND revision=NEW.data->>'desired_config_revision' AND data->>'sha256'=NEW.data->>'desired_config_sha256' AND data->>'state'='approved') THEN RAISE EXCEPTION 'native desired revision requires approved increasing configuration' USING ERRCODE='42501'; END IF;
   END IF;
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_sentinel_writes() FROM PUBLIC;
DO $triggers$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['sentinel_enrollments','sentinel_agents','sentinel_configurations','sentinel_samples'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS native_write_fence ON %I',table_name);
  EXECUTE format('CREATE TRIGGER native_write_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION fence_sentinel_writes()',table_name);
 END LOOP;
END $triggers$;

INSERT INTO schema_migrations(version) VALUES(27) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,26)' IN definition)=0 AND position('generate_series(1,27)' IN definition)=0 THEN RAISE EXCEPTION 'recovery migration-set guard cannot be bridged'; END IF;
  definition:=replace(definition,'generate_series(1,26)','generate_series(1,27)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>27','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>27','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
