-- ADR-016: retained same-agent capture history; one transactional current transport.
CREATE TABLE IF NOT EXISTS sentinel_certificates (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 agent_id uuid GENERATED ALWAYS AS ((data->>'agent_id')::uuid) STORED NOT NULL,
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED NOT NULL,
 source_id uuid GENERATED ALWAYS AS ((data->>'source_id')::uuid) STORED NOT NULL,
 generation integer GENERATED ALWAYS AS ((data->>'generation')::integer) STORED NOT NULL,
 certificate_sha256 text GENERATED ALWAYS AS (data->>'certificate_sha256') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,agent_id,generation),
 UNIQUE(workspace_id,agent_id,generation,certificate_sha256), UNIQUE(workspace_id,certificate_sha256),
 FOREIGN KEY(workspace_id,agent_id) REFERENCES sentinel_agents(workspace_id,id),
 FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
 FOREIGN KEY(workspace_id,source_id) REFERENCES connectors(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','agent_id','generation','site','asset_id','source_id','state','certificate_sha256','previous_sha256','certificate_not_before','certificate_expires_at','_certificate_pem','_csr_sha256','created_at']),
 CHECK(jsonb_typeof(data->'state')='string' AND jsonb_typeof(data->'_csr_sha256')='string' AND jsonb_typeof(data->'_certificate_pem')='string' AND jsonb_typeof(data->'site')='string' AND jsonb_typeof(data->'previous_sha256')='string' AND jsonb_typeof(data->'certificate_not_before')='string' AND jsonb_typeof(data->'certificate_expires_at')='string' AND jsonb_typeof(data->'created_at')='string'),
 CHECK(generation BETWEEN 1 AND 64 AND data->>'generation'=generation::text AND data->>'state' IN ('pending','active','retired')),
 CHECK(certificate_sha256 ~ '^[a-f0-9]{64}$' AND data->>'_csr_sha256' ~ '^[a-f0-9]{64}$' AND (generation=1 AND data->>'previous_sha256'='' OR generation>1 AND data->>'previous_sha256' ~ '^[a-f0-9]{64}$')),
 CHECK(data->>'state'='pending' AND NOT data ? 'activated_at' AND NOT data ? 'retired_at' OR data->>'state'='active' AND data ? 'activated_at' AND NOT data ? 'retired_at' OR data->>'state'='retired' AND data ?& ARRAY['activated_at','retired_at']),
 CHECK(length(data->>'_certificate_pem') BETWEEN 1 AND 32768 AND length(data->>'site') BETWEEN 1 AND 128 AND octet_length(data::text)<=65536)
);
ALTER TABLE sentinel_certificates ENABLE ROW LEVEL SECURITY;
ALTER TABLE sentinel_certificates FORCE ROW LEVEL SECURITY;
DO $p$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename='sentinel_certificates' AND policyname='workspace_boundary') THEN
  CREATE POLICY workspace_boundary ON sentinel_certificates USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
 END IF;
END $p$;

-- Only the owner-run schema upgrade can backfill retained schema027 identities.
DROP TRIGGER IF EXISTS native_write_fence ON sentinel_agents;
DO $backfill$ DECLARE ws uuid; original_scope text:=current_setting('app.workspace_id',true); BEGIN
 FOR ws IN SELECT id FROM workspaces LOOP
  PERFORM set_config('app.workspace_id',ws::text,true);
  UPDATE sentinel_agents SET data=jsonb_set(data,'{certificate_generation}','"1"') WHERE NOT data ? 'certificate_generation';
  INSERT INTO sentinel_certificates(workspace_id,id,data,version)
   SELECT workspace_id,id,jsonb_build_object('id',id::text,'workspace_id',workspace_id::text,'version',1,'agent_id',id::text,'generation','1','site',data->>'site','asset_id',data->>'asset_id','source_id',data->>'source_id','state','active','certificate_sha256',data->>'certificate_sha256','previous_sha256','','certificate_not_before',data->>'certificate_not_before','certificate_expires_at',data->>'certificate_expires_at','_certificate_pem',data->>'_certificate_pem','_csr_sha256',data->>'_csr_sha256','created_at',data->>'created_at','activated_at',data->>'created_at'),1
   FROM sentinel_agents a WHERE workspace_id=ws AND data->>'certificate_generation'='1' AND NOT EXISTS(SELECT 1 FROM sentinel_certificates c WHERE c.workspace_id=a.workspace_id AND c.agent_id=a.id AND c.generation=1) ON CONFLICT DO NOTHING;
 END LOOP;
 PERFORM set_config('app.workspace_id',coalesce(original_scope,''),true);
END $backfill$;
ALTER TABLE sentinel_agents ADD COLUMN IF NOT EXISTS certificate_generation integer GENERATED ALWAYS AS ((data->>'certificate_generation')::integer) STORED;
ALTER TABLE sentinel_agents ADD COLUMN IF NOT EXISTS certificate_sha256 text GENERATED ALWAYS AS (data->>'certificate_sha256') STORED;
DO $fk$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='sentinel_agents'::regclass AND conname='sentinel_current_certificate') THEN
  ALTER TABLE sentinel_agents ADD CONSTRAINT sentinel_current_certificate FOREIGN KEY(workspace_id,id,certificate_generation,certificate_sha256) REFERENCES sentinel_certificates(workspace_id,agent_id,generation,certificate_sha256) DEFERRABLE INITIALLY DEFERRED;
  ALTER TABLE sentinel_agents ADD CONSTRAINT sentinel_generation_required CHECK(data ? 'certificate_generation' AND certificate_generation BETWEEN 1 AND 64 AND data->>'certificate_generation'=certificate_generation::text);
 END IF;
END $fk$;

CREATE OR REPLACE FUNCTION sentinel_capture_authorized(ws uuid,agent uuid,fingerprint text,observed timestamptz) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,public AS $b$
 SELECT EXISTS(SELECT 1 FROM public.sentinel_certificates c JOIN public.sentinel_agents a ON a.workspace_id=c.workspace_id AND a.id=c.agent_id
 WHERE c.workspace_id=ws AND c.agent_id=agent AND c.certificate_sha256=fingerprint AND c.data->>'state' IN ('active','retired') AND c.generation<=a.certificate_generation
 AND (c.data->>'site',c.data->>'asset_id',c.data->>'source_id')=(a.data->>'site',a.data->>'asset_id',a.data->>'source_id')
 AND observed>=(c.data->>'certificate_not_before')::timestamptz AND observed<(c.data->>'certificate_expires_at')::timestamptz AND (c.data->>'state'<>'retired' OR observed<=(c.data->>'retired_at')::timestamptz))
$b$;
REVOKE ALL ON FUNCTION sentinel_capture_authorized(uuid,uuid,text,timestamptz) FROM PUBLIC;

CREATE OR REPLACE FUNCTION fence_sentinel_certificates() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $b$
DECLARE a jsonb; retained integer; BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'native certificate history is retained' USING ERRCODE='42501'; END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN RAISE EXCEPTION 'native workspace is paused' USING ERRCODE='42501'; END IF;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=NEW.workspace_id FOR UPDATE;
 SELECT data INTO a FROM public.sentinel_agents WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid;
 IF a IS NULL OR a->>'state'<>'active' OR a->>'source_state'<>'active' OR (NEW.data->>'site',NEW.data->>'asset_id',NEW.data->>'source_id') IS DISTINCT FROM (a->>'site',a->>'asset_id',a->>'source_id') OR NOT EXISTS(SELECT 1 FROM public.connectors WHERE workspace_id=NEW.workspace_id AND id=(a->>'source_id')::uuid AND data->>'state'='active' AND data->>'kind'='native_sentinel') OR NOT EXISTS(SELECT 1 FROM public.assets WHERE workspace_id=NEW.workspace_id AND id=(a->>'asset_id')::uuid AND data->>'site'=a->>'site' AND coalesce(data->>'state','') NOT IN ('disabled','retired')) THEN RAISE EXCEPTION 'native certificate current authority differs' USING ERRCODE='42501'; END IF;
 IF TG_OP='INSERT' THEN
  SELECT count(*) INTO retained FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id;
  IF retained>=6400 OR (SELECT count(*) FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id AND agent_id=(NEW.data->>'agent_id')::uuid)>=64 THEN RAISE EXCEPTION 'native certificate history capacity reached' USING ERRCODE='54000'; END IF;
  IF NEW.data->>'generation'='1' THEN
   IF a->>'certificate_generation'<>'1' OR NEW.data->>'state'<>'active' OR NEW.data->>'certificate_sha256'<>a->>'certificate_sha256' OR NEW.data->>'_certificate_pem'<>a->>'_certificate_pem' OR NEW.data->>'_csr_sha256'<>a->>'_csr_sha256' OR NEW.data->>'activated_at'<>a->>'created_at' THEN RAISE EXCEPTION 'native initial history differs' USING ERRCODE='42501'; END IF;
  ELSE
   IF (a->>'certificate_expires_at')::timestamptz<=clock_timestamp() OR (NEW.data->>'generation')::integer<>(a->>'certificate_generation')::integer+1 OR NEW.data->>'previous_sha256'<>a->>'certificate_sha256' OR NEW.data->>'state'<>'pending' OR NEW.data->>'certificate_sha256'=a->>'certificate_sha256' THEN RAISE EXCEPTION 'native pending generation differs' USING ERRCODE='42501'; END IF;
   IF (a->>'certificate_generation')::integer>1 AND EXISTS(SELECT 1 FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id AND agent_id=(NEW.data->>'agent_id')::uuid AND generation=(a->>'certificate_generation')::integer AND (data->>'created_at')::timestamptz>clock_timestamp()-interval '1 hour') THEN RAISE EXCEPTION 'native renewal rate reached' USING ERRCODE='54000'; END IF;
  END IF;
  IF (NEW.data->>'certificate_expires_at')::timestamptz<=(NEW.data->>'certificate_not_before')::timestamptz OR (NEW.data->>'certificate_expires_at')::timestamptz-(NEW.data->>'certificate_not_before')::timestamptz>(CASE WHEN NEW.data->>'generation'='1' THEN interval '30 days 1 minute' ELSE interval '30 days' END) THEN RAISE EXCEPTION 'native certificate validity differs' USING ERRCODE='42501'; END IF;
 ELSE
  IF NEW.workspace_id<>OLD.workspace_id OR NEW.id<>OLD.id OR NEW.version<>OLD.version+1 OR (NEW.data-ARRAY['version','updated_at','state','activated_at','retired_at']) IS DISTINCT FROM (OLD.data-ARRAY['version','updated_at','state','activated_at','retired_at']) THEN RAISE EXCEPTION 'native certificate issuance is immutable' USING ERRCODE='42501'; END IF;
  IF OLD.data->>'state'='pending' AND NEW.data->>'state'='active' THEN
   IF (NEW.data->>'generation')::integer<>(a->>'certificate_generation')::integer+1 OR NEW.data->>'previous_sha256'<>a->>'certificate_sha256' OR (NEW.data->>'certificate_expires_at')::timestamptz<=clock_timestamp() OR (NEW.data->>'certificate_not_before')::timestamptz>clock_timestamp() OR (NEW.data->>'activated_at')::timestamptz>clock_timestamp()+interval '5 seconds' THEN RAISE EXCEPTION 'native activation fence differs' USING ERRCODE='42501'; END IF;
  ELSIF OLD.data->>'state'='active' AND NEW.data->>'state'='retired' THEN
   IF NEW.data->>'activated_at' IS DISTINCT FROM OLD.data->>'activated_at' OR NEW.data->>'certificate_sha256'<>a->>'certificate_sha256' OR NOT EXISTS(SELECT 1 FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id AND agent_id=(NEW.data->>'agent_id')::uuid AND generation=(a->>'certificate_generation')::integer+1 AND data->>'state'='active' AND data->>'previous_sha256'=OLD.data->>'certificate_sha256' AND data->>'activated_at'=NEW.data->>'retired_at') THEN RAISE EXCEPTION 'native retirement fence differs' USING ERRCODE='42501'; END IF;
  ELSE RAISE EXCEPTION 'native certificate transition differs' USING ERRCODE='42501'; END IF;
 END IF;
 RETURN NEW;
END $b$;
REVOKE ALL ON FUNCTION fence_sentinel_certificates() FROM PUBLIC;
DROP TRIGGER IF EXISTS native_certificate_fence ON sentinel_certificates;
CREATE TRIGGER native_certificate_fence BEFORE INSERT OR UPDATE OR DELETE ON sentinel_certificates FOR EACH ROW EXECUTE FUNCTION fence_sentinel_certificates();

CREATE OR REPLACE FUNCTION check_sentinel_certificate_selection() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $b$
BEGIN
 IF EXISTS(SELECT 1 FROM public.sentinel_certificates c JOIN public.sentinel_agents a ON a.workspace_id=c.workspace_id AND a.id=c.agent_id WHERE c.workspace_id=NEW.workspace_id AND
  (c.data->>'state'='active' AND (c.generation<>a.certificate_generation OR c.certificate_sha256<>a.certificate_sha256) OR c.data->>'state'='retired' AND c.generation>=a.certificate_generation OR c.data->>'state'='pending' AND c.generation<>a.certificate_generation+1)) THEN RAISE EXCEPTION 'native certificate selection is incomplete' USING ERRCODE='42501'; END IF;
 RETURN NULL;
END $b$;
REVOKE ALL ON FUNCTION check_sentinel_certificate_selection() FROM PUBLIC;
DROP TRIGGER IF EXISTS native_certificate_selection ON sentinel_certificates;
CREATE CONSTRAINT TRIGGER native_certificate_selection AFTER INSERT OR UPDATE ON sentinel_certificates DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_sentinel_certificate_selection();
DROP TRIGGER IF EXISTS native_certificate_selection ON sentinel_agents;
CREATE CONSTRAINT TRIGGER native_certificate_selection AFTER INSERT OR UPDATE ON sentinel_agents DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_sentinel_certificate_selection();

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
   IF NOT EXISTS(SELECT 1 FROM public.sentinel_agents WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid AND data->>'source_id'=NEW.data->>'source_id' AND data->>'producer_id'=NEW.data->>'producer_id' AND data->>'state'='active') OR NOT public.sentinel_capture_authorized(NEW.workspace_id,(NEW.data->>'agent_id')::uuid,NEW.data->>'certificate_sha256',(NEW.data->>'observed_at')::timestamptz) THEN RAISE EXCEPTION 'native sample enrolled provenance differs' USING ERRCODE='42501'; END IF;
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
   IF NEW.data->>'site' IS DISTINCT FROM OLD.data->>'site' OR NEW.data->>'asset_id' IS DISTINCT FROM OLD.data->>'asset_id' OR NEW.data->>'source_id' IS DISTINCT FROM OLD.data->>'source_id' OR NEW.data->>'hostname' IS DISTINCT FROM OLD.data->>'hostname' OR NEW.data->>'enrollment_id' IS DISTINCT FROM OLD.data->>'enrollment_id' OR NEW.data->>'created_at' IS DISTINCT FROM OLD.data->>'created_at' OR (OLD.data ? 'producer_id' AND NEW.data->>'producer_id' IS DISTINCT FROM OLD.data->>'producer_id') OR OLD.data->>'state'='revoked' THEN RAISE EXCEPTION 'native enrolled identity is immutable' USING ERRCODE='42501'; END IF;
   IF (NEW.data->>'certificate_generation')::integer<>(OLD.data->>'certificate_generation')::integer OR
      (NEW.data->>'certificate_sha256',NEW.data->>'certificate_expires_at',NEW.data->>'certificate_not_before',NEW.data->>'_certificate_pem',NEW.data->>'_csr_sha256') IS DISTINCT FROM
      (OLD.data->>'certificate_sha256',OLD.data->>'certificate_expires_at',OLD.data->>'certificate_not_before',OLD.data->>'_certificate_pem',OLD.data->>'_csr_sha256') THEN
    IF (NEW.data->>'certificate_generation')::integer<>(OLD.data->>'certificate_generation')::integer+1 OR NEW.data->>'state'<>'active' OR NEW.data->>'source_state'<>'active' OR NOT EXISTS(
     SELECT 1 FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id AND agent_id=NEW.id AND generation=(NEW.data->>'certificate_generation')::integer AND data->>'state'='active' AND data->>'previous_sha256'=OLD.data->>'certificate_sha256' AND
      (data->>'certificate_sha256',data->>'certificate_expires_at',data->>'certificate_not_before',data->>'_certificate_pem',data->>'_csr_sha256')=
      (NEW.data->>'certificate_sha256',NEW.data->>'certificate_expires_at',NEW.data->>'certificate_not_before',NEW.data->>'_certificate_pem',NEW.data->>'_csr_sha256')) OR NOT EXISTS(
     SELECT 1 FROM public.sentinel_certificates WHERE workspace_id=NEW.workspace_id AND agent_id=NEW.id AND generation=(OLD.data->>'certificate_generation')::integer AND data->>'state'='retired') THEN RAISE EXCEPTION 'native certificate activation differs' USING ERRCODE='42501'; END IF;
   END IF;
   IF NEW.data->>'desired_config_revision' IS DISTINCT FROM OLD.data->>'desired_config_revision' OR NEW.data->>'desired_config_sha256' IS DISTINCT FROM OLD.data->>'desired_config_sha256' THEN
    IF (NEW.data->>'desired_config_revision')::numeric<=(OLD.data->>'desired_config_revision')::numeric OR NOT EXISTS(SELECT 1 FROM public.sentinel_configurations WHERE workspace_id=NEW.workspace_id AND agent_id=NEW.id AND revision=NEW.data->>'desired_config_revision' AND data->>'sha256'=NEW.data->>'desired_config_sha256' AND data->>'state'='approved') THEN RAISE EXCEPTION 'native desired revision requires approved increasing configuration' USING ERRCODE='42501'; END IF;
   END IF;
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_sentinel_writes() FROM PUBLIC;
CREATE TRIGGER native_write_fence BEFORE INSERT OR UPDATE OR DELETE ON sentinel_agents FOR EACH ROW EXECUTE FUNCTION fence_sentinel_writes();
INSERT INTO schema_migrations(version) VALUES(28) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,27)' IN definition)=0 AND position('generate_series(1,28)' IN definition)=0 THEN RAISE EXCEPTION 'recovery migration-set guard cannot be bridged'; END IF;
  definition:=replace(definition,'generate_series(1,27)','generate_series(1,28)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>28','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>28','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
