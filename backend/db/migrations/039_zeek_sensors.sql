-- TEL-024 M1: Zeek sensor governance and per-run receipts (ADR-045).
--
-- The pilot already accepted `zeek` log sources with a validated network
-- profile. What was missing is sensor lifecycle governance and honest loss
-- accounting:
--   zeek_sensors  deliberately enrolled sensors with an immutable reviewed
--                 script set (name + version + sha256 per script) and declared
--                 visibility paths, retired explicitly and never deleted;
--   zeek_runs     per-analysis-run receipts: exact capture window, engine and
--                 script-set identity, measured or explicitly unknown packet
--                 loss, and capture lag.
-- A run receipt never reports zero loss it did not measure: unknown stays
-- unknown. Sessions are joined by a namespaced key (deployment, sensor, run,
-- UID) because a Zeek UID is only unique within one analysis run and changes
-- when the same capture is replayed. No capture, decode or correlation is
-- performed by a migration.
CREATE TABLE IF NOT EXISTS zeek_sensors (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 sensor_key text GENERATED ALWAYS AS (data->>'sensor_key') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='zeek_sensor'),
 CHECK(data->>'state' IN ('enrolled','retired')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','sensor_key','name','site','deployment','engine_version','mode','scripts','script_hash','paths','state','reason']),
 CHECK(data->>'sensor_key' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(length(btrim(data->>'name')) BETWEEN 1 AND 120),
 CHECK(length(btrim(data->>'site')) BETWEEN 1 AND 120),
 CHECK(data->>'deployment' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(data->>'engine_version' ~ '^[A-Za-z0-9_.:+~-]{1,64}$'),
 CHECK(data->>'mode' IN ('offline','passive')),
 CHECK(jsonb_typeof(data->'scripts')='array' AND jsonb_array_length(data->'scripts') BETWEEN 1 AND 32),
 CHECK(data->>'script_hash' ~ '^[0-9a-f]{64}$'),
 CHECK(jsonb_typeof(data->'paths')='array' AND jsonb_array_length(data->'paths') BETWEEN 1 AND 16),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=32768)
);
CREATE UNIQUE INDEX IF NOT EXISTS zeek_sensor_key ON zeek_sensors(workspace_id,sensor_key);
CREATE INDEX IF NOT EXISTS zeek_sensor_scope ON zeek_sensors(workspace_id,state,id);

CREATE TABLE IF NOT EXISTS zeek_runs (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 sensor_key text GENERATED ALWAYS AS (data->>'sensor_key') STORED NOT NULL,
 run_key text GENERATED ALWAYS AS (data->>'run_key') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='zeek_run'),
 CHECK(data->>'state' IN ('complete','partial','unknown_loss')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','sensor_key','run_key','deployment','engine_version','script_hash','window_from','window_to','observed_at','packets','paths','state','received_at','reason']),
 CHECK(data->>'sensor_key' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(data->>'run_key' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(data->>'deployment' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(data->>'engine_version' ~ '^[A-Za-z0-9_.:+~-]{1,64}$'),
 CHECK(data->>'script_hash' ~ '^[0-9a-f]{64}$'),
 CHECK(jsonb_typeof(data->'packets')='object'),
 CHECK(data->'packets'->>'state' IN ('measured','unknown')),
 CHECK(data->>'window_from' < data->>'window_to'),
 CHECK(jsonb_typeof(data->'paths')='array'),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=65536)
);
CREATE INDEX IF NOT EXISTS zeek_run_scope ON zeek_runs(workspace_id,sensor_key,(data->>'window_to') DESC,id);

CREATE OR REPLACE FUNCTION fence_zeek_sensor_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='DELETE' THEN
  RAISE EXCEPTION 'zeek sensor enrollments are never deleted' USING ERRCODE='42501';
 END IF;
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'sensor_key' IS DISTINCT FROM OLD.data->>'sensor_key'
   OR NEW.data->>'deployment' IS DISTINCT FROM OLD.data->>'deployment'
   OR NEW.data->>'engine_version' IS DISTINCT FROM OLD.data->>'engine_version'
   OR NEW.data->>'mode' IS DISTINCT FROM OLD.data->>'mode'
   OR NEW.data->'scripts' IS DISTINCT FROM OLD.data->'scripts'
   OR NEW.data->>'script_hash' IS DISTINCT FROM OLD.data->>'script_hash' THEN
   RAISE EXCEPTION 'zeek sensor identity and reviewed script set are immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='retired' THEN
   RAISE EXCEPTION 'retired zeek sensors cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.zeek_sensors WHERE workspace_id=NEW.workspace_id)>=20 THEN
   RAISE EXCEPTION 'zeek sensor capacity reached' USING ERRCODE='54000';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_zeek_sensor_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS zeek_sensor_write_fence ON zeek_sensors;
CREATE TRIGGER zeek_sensor_write_fence BEFORE INSERT OR UPDATE OR DELETE ON zeek_sensors FOR EACH ROW EXECUTE FUNCTION fence_zeek_sensor_writes();

CREATE OR REPLACE FUNCTION fence_zeek_run_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='INSERT' THEN
  IF (SELECT count(*) FROM public.zeek_runs WHERE workspace_id=NEW.workspace_id)>=5000 THEN
   RAISE EXCEPTION 'zeek run receipt capacity reached' USING ERRCODE='54000';
  END IF;
  RETURN NEW;
 END IF;
 RAISE EXCEPTION 'zeek run receipts are immutable evidence and are never changed or deleted' USING ERRCODE='42501';
END $body$;
REVOKE ALL ON FUNCTION fence_zeek_run_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS zeek_run_write_fence ON zeek_runs;
CREATE TRIGGER zeek_run_write_fence BEFORE INSERT OR UPDATE OR DELETE ON zeek_runs FOR EACH ROW EXECUTE FUNCTION fence_zeek_run_writes();
INSERT INTO schema_migrations(version) VALUES(39) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,38)' IN definition)=0 AND position('generate_series(1,39)' IN definition)=0 THEN RAISE EXCEPTION 'zeek recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,38)','generate_series(1,39)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>39','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>39','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
