-- ADR017: immutable typed originals/receipts and separately reviewed software
-- snapshot publication. No package-system writes or asset ownership mutation.
CREATE TABLE IF NOT EXISTS sentinel_records (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL,version bigint NOT NULL CHECK(version=1),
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
 CHECK(data ?& ARRAY['id','workspace_id','version','receipt_id','site','agent_id','asset_id','source_id','producer_id','sequence','format','category','stream','certificate_sha256','config_revision','config_sha256','sha256','journal_key','observed_at','received_at','state']),
 CHECK(data->>'format'='aether/sentinel-record/v1' AND data->>'category'='software_inventory' AND data->>'stream'='events' AND data->>'state'='accepted'),
 CHECK(sequence ~ '^[1-9][0-9]{0,19}$' AND sequence::numeric<=18446744073709551615 AND data->>'config_revision' ~ '^[1-9][0-9]{0,19}$'),
 CHECK(data->>'certificate_sha256' ~ '^[a-f0-9]{64}$' AND data->>'config_sha256' ~ '^[a-f0-9]{64}$' AND data->>'sha256' ~ '^[a-f0-9]{64}$' AND data->>'journal_key' ~ '^[a-f0-9]{64}$'),
 CHECK(length(data->>'site') BETWEEN 1 AND 128 AND octet_length(data::text)<=32768)
);
CREATE TABLE IF NOT EXISTS sentinel_software_snapshots (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),
 agent_id uuid GENERATED ALWAYS AS ((data->>'agent_id')::uuid) STORED NOT NULL,
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,id) REFERENCES sentinel_records(workspace_id,id),
 FOREIGN KEY(workspace_id,agent_id) REFERENCES sentinel_agents(workspace_id,id),
 FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','agent_id','asset_id','site','source_id','sha256','observed_at','received_at','manager','source_generation','scope_sha256','collection_state','package_count','state','config_revision','config_sha256','configuration_proposed_by','configuration_approved_by']),
 CHECK(data->>'manager'='dpkg' AND data->>'collection_state' IN ('complete','partial','unavailable') AND (data->>'package_count')::integer BETWEEN 0 AND 16384),
 CHECK(data->>'state' IN ('pending','published','stale','quarantined') AND data->>'sha256' ~ '^[a-f0-9]{64}$' AND data->>'scope_sha256' ~ '^[a-f0-9]{64}$'),
 CHECK(data->>'collection_state'<>'complete' OR data->>'source_generation' ~ '^[a-f0-9]{64}$'),
 CHECK(data->>'state'<>'published' OR data->>'collection_state'='complete' AND data ?& ARRAY['reviewed_by','reviewed_at','review_reason','basis_snapshot_id']),
 CHECK(octet_length(data::text)<=32768)
);
CREATE INDEX IF NOT EXISTS sentinel_software_latest ON sentinel_software_snapshots(workspace_id,agent_id,(data->>'received_at') DESC,id);
CREATE TABLE IF NOT EXISTS sentinel_software_publications (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),
 snapshot_id uuid GENERATED ALWAYS AS ((data->>'snapshot_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,id) REFERENCES sentinel_agents(workspace_id,id),
 FOREIGN KEY(workspace_id,snapshot_id) REFERENCES sentinel_software_snapshots(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'agent_id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data ?& ARRAY['id','workspace_id','version','agent_id','asset_id','site','snapshot_id','observed_at','scope_sha256','reviewed_by','reviewed_at']),
 CHECK(octet_length(data::text)<=16384)
);
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['sentinel_records','sentinel_software_snapshots','sentinel_software_publications'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',table_name);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;
CREATE OR REPLACE FUNCTION fence_sentinel_records() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $b$
DECLARE a jsonb; snapshot jsonb; previous jsonb; BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'typed original/publication history is retained' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN RAISE EXCEPTION 'typed workspace is paused' USING ERRCODE='42501';END IF;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=NEW.workspace_id FOR UPDATE;
 SELECT data INTO a FROM public.sentinel_agents WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid FOR UPDATE;
 IF a IS NULL OR a->>'state'<>'active' OR a->>'source_state'<>'active' OR (NEW.data->>'asset_id',NEW.data->>'site') IS DISTINCT FROM (a->>'asset_id',a->>'site') OR NOT EXISTS(SELECT 1 FROM public.assets WHERE workspace_id=NEW.workspace_id AND id=(a->>'asset_id')::uuid AND data->>'site'=a->>'site' AND coalesce(data->>'state','') NOT IN ('disabled','retired')) OR NOT EXISTS(SELECT 1 FROM public.connectors WHERE workspace_id=NEW.workspace_id AND id=(a->>'source_id')::uuid AND data->>'kind'='native_sentinel' AND data->>'state'='active') THEN RAISE EXCEPTION 'typed current authority differs' USING ERRCODE='42501';END IF;
 IF TG_TABLE_NAME='sentinel_records' THEN
  IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'typed receipt provenance is immutable' USING ERRCODE='42501';END IF;
  IF (SELECT count(*) FROM public.sentinel_records WHERE workspace_id=NEW.workspace_id)>=100000 OR (SELECT count(*) FROM public.sentinel_records WHERE workspace_id=NEW.workspace_id AND agent_id=(NEW.data->>'agent_id')::uuid)>=4096 THEN RAISE EXCEPTION 'typed retained capacity reached' USING ERRCODE='54000';END IF;
  IF a->>'producer_id' IS DISTINCT FROM NEW.data->>'producer_id' OR a->>'source_id' IS DISTINCT FROM NEW.data->>'source_id' OR NOT public.sentinel_capture_authorized(NEW.workspace_id,(NEW.data->>'agent_id')::uuid,NEW.data->>'certificate_sha256',(NEW.data->>'observed_at')::timestamptz) THEN RAISE EXCEPTION 'typed capture/producer authority differs' USING ERRCODE='42501';END IF;
 ELSIF TG_TABLE_NAME='sentinel_software_snapshots' THEN
  IF TG_OP='INSERT' THEN
   IF NEW.data->>'state'<>'pending' OR NOT EXISTS(SELECT 1 FROM public.sentinel_records WHERE workspace_id=NEW.workspace_id AND id=NEW.id AND (data->>'agent_id',data->>'asset_id',data->>'site',data->>'source_id',data->>'sha256',data->>'observed_at',data->>'received_at',data->>'config_revision',data->>'config_sha256')=(NEW.data->>'agent_id',NEW.data->>'asset_id',NEW.data->>'site',NEW.data->>'source_id',NEW.data->>'sha256',NEW.data->>'observed_at',NEW.data->>'received_at',NEW.data->>'config_revision',NEW.data->>'config_sha256')) THEN RAISE EXCEPTION 'typed snapshot original differs' USING ERRCODE='42501';END IF;
  ELSE
   IF NEW.workspace_id<>OLD.workspace_id OR NEW.id<>OLD.id OR NEW.version<>OLD.version+1 OR OLD.data->>'state'<>'pending' OR NEW.data->>'state'<>'published' OR NEW.data->>'collection_state'<>'complete' OR (NEW.data-ARRAY['version','updated_at','state','reviewed_by','reviewed_at','review_reason','basis_snapshot_id']) IS DISTINCT FROM (OLD.data-ARRAY['version','updated_at','state','reviewed_by','reviewed_at','review_reason','basis_snapshot_id']) THEN RAISE EXCEPTION 'typed snapshot publication transition differs' USING ERRCODE='42501';END IF;
   IF NEW.data->>'reviewed_by' IN (NEW.data->>'configuration_proposed_by',NEW.data->>'configuration_approved_by') OR NOT EXISTS(SELECT 1 FROM public.memberships m JOIN public.users u ON u.id=m.user_id WHERE m.workspace_id=NEW.workspace_id AND m.user_id=(NEW.data->>'reviewed_by')::uuid AND u.active AND m.role IN ('lead','admin') AND (m.sites='[]'::jsonb OR m.sites ? (NEW.data->>'site'))) THEN RAISE EXCEPTION 'typed independent current reviewer differs' USING ERRCODE='42501';END IF;
   SELECT data INTO previous FROM public.sentinel_software_publications WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'agent_id')::uuid;
   IF previous IS NOT NULL AND ((NEW.data->>'observed_at')::timestamptz<=(previous->>'observed_at')::timestamptz OR NEW.data->>'basis_snapshot_id' IS DISTINCT FROM previous->>'snapshot_id') OR previous IS NULL AND NEW.data->>'basis_snapshot_id'<>'' THEN RAISE EXCEPTION 'typed publication basis/order differs' USING ERRCODE='42501';END IF;
  END IF;
 ELSE
  SELECT data INTO snapshot FROM public.sentinel_software_snapshots WHERE workspace_id=NEW.workspace_id AND id=(NEW.data->>'snapshot_id')::uuid;
  IF snapshot IS NULL OR snapshot->>'state'<>'published' OR (NEW.data->>'agent_id',NEW.data->>'asset_id',NEW.data->>'site',NEW.data->>'scope_sha256',NEW.data->>'observed_at',NEW.data->>'reviewed_by',NEW.data->>'reviewed_at') IS DISTINCT FROM (snapshot->>'agent_id',snapshot->>'asset_id',snapshot->>'site',snapshot->>'scope_sha256',snapshot->>'observed_at',snapshot->>'reviewed_by',snapshot->>'reviewed_at') OR TG_OP='UPDATE' AND (NEW.version<>OLD.version+1 OR NEW.id<>OLD.id OR NEW.workspace_id<>OLD.workspace_id OR (NEW.data->>'observed_at')::timestamptz<=(OLD.data->>'observed_at')::timestamptz) THEN RAISE EXCEPTION 'typed publication pointer differs' USING ERRCODE='42501';END IF;
 END IF;
 RETURN NEW;
END $b$;
REVOKE ALL ON FUNCTION fence_sentinel_records() FROM PUBLIC;
DO $triggers$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['sentinel_records','sentinel_software_snapshots','sentinel_software_publications'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS typed_write_fence ON %I',table_name);
  EXECUTE format('CREATE TRIGGER typed_write_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION fence_sentinel_records()',table_name);
 END LOOP;
END $triggers$;
-- Receipt/snapshot and reviewed snapshot/current pointer must commit together.
-- Immediate foreign keys cannot enforce the reverse half of these contracts.
CREATE OR REPLACE FUNCTION require_sentinel_record_commit() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $b$
BEGIN
 IF TG_TABLE_NAME='sentinel_records' THEN
  IF NOT EXISTS(SELECT 1 FROM public.sentinel_software_snapshots WHERE workspace_id=NEW.workspace_id AND id=NEW.id) THEN
   RAISE EXCEPTION 'typed receipt requires committed snapshot' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.data->>'state'='published' THEN
  IF NOT EXISTS(SELECT 1 FROM public.sentinel_software_publications WHERE workspace_id=NEW.workspace_id AND id=NEW.agent_id AND snapshot_id=NEW.id AND (data->>'reviewed_by',data->>'reviewed_at',data->>'scope_sha256')=(NEW.data->>'reviewed_by',NEW.data->>'reviewed_at',NEW.data->>'scope_sha256')) THEN
   RAISE EXCEPTION 'typed review requires committed current publication' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NULL;
END $b$;
REVOKE ALL ON FUNCTION require_sentinel_record_commit() FROM PUBLIC;
DROP TRIGGER IF EXISTS typed_receipt_commit ON sentinel_records;
CREATE CONSTRAINT TRIGGER typed_receipt_commit AFTER INSERT ON sentinel_records DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION require_sentinel_record_commit();
DROP TRIGGER IF EXISTS typed_publication_commit ON sentinel_software_snapshots;
CREATE CONSTRAINT TRIGGER typed_publication_commit AFTER UPDATE ON sentinel_software_snapshots DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION require_sentinel_record_commit();
INSERT INTO schema_migrations(version) VALUES(29) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,28)' IN definition)=0 AND position('generate_series(1,29)' IN definition)=0 THEN RAISE EXCEPTION 'recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,28)','generate_series(1,29)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>29','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>29','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
