-- TEL-024 M2: periodic incremental in-progress Zeek observations (ADR-045).
--
-- A long capture cannot wait for its window to close before an operator sees
-- anything, so a sensor may publish periodic observations while the window is
-- still open. The risk this table is built against is the obvious one:
-- re-publishing the cumulative counters of a session that is still open as if
-- it were a new period, which would double-count every connection.
--
--   zeek_observations  append-only, one row per (run_key, sensor_key, epoch),
--                      ordered by a sensor-assigned epoch and never by a wall
--                      clock. The session rows inside one observation are
--                      cumulative for the session since it was first seen.
--
-- Nothing here inspects traffic, and no migration derives a session count.
-- Absence of a session in a later observation is not a closure and is not
-- stored as one; only a terminal sighting inside the observed window ends a
-- session, and that was already stated by the sensor.
CREATE TABLE IF NOT EXISTS zeek_observations (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 sensor_key text GENERATED ALWAYS AS (data->>'sensor_key') STORED NOT NULL,
 run_key text GENERATED ALWAYS AS (data->>'run_key') STORED NOT NULL,
 epoch bigint GENERATED ALWAYS AS ((data->>'epoch')::bigint) STORED NOT NULL,
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='zeek_observation'),
 CHECK(data->>'state' IN ('live','final')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','sensor_key','run_key','epoch','state','observed_at','window_from','window_to','sessions','truncated','received_at','reason']),
 CHECK(data->>'sensor_key' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK(data->>'run_key' ~ '^[A-Za-z0-9_.:-]{1,120}$'),
 CHECK((data->>'epoch')::bigint BETWEEN 1 AND 256),
 CHECK(length(btrim(data->>'observed_at')) BETWEEN 20 AND 40),
 CHECK(length(btrim(data->>'window_from')) BETWEEN 20 AND 40),
 CHECK(length(btrim(data->>'window_to')) BETWEEN 20 AND 40),
 CHECK(data->>'window_from' < data->>'window_to'),
 CHECK(jsonb_typeof(data->'sessions')='array' AND jsonb_array_length(data->'sessions')<=2000),
 CHECK(jsonb_typeof(data->'truncated')='boolean'),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 2000),
 CHECK(octet_length(data::text)<=262144)
);
CREATE UNIQUE INDEX IF NOT EXISTS zeek_observation_epoch ON zeek_observations(workspace_id,sensor_key,run_key,epoch);
CREATE INDEX IF NOT EXISTS zeek_observation_scope ON zeek_observations(workspace_id,sensor_key,run_key,epoch DESC);

-- NOTE: a STORED generated column is still NULL inside a BEFORE INSERT trigger,
-- so every fence below reads NEW.data->>'epoch' rather than NEW.epoch. Reading
-- the generated column here would compare against NULL and silently allow an
-- out-of-order final epoch; that defect was found by probing this migration
-- against PostgreSQL 17.11 and is the reason this comment exists.
CREATE OR REPLACE FUNCTION fence_zeek_observation_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
DECLARE epoch_no bigint := (NEW.data->>'epoch')::bigint;
BEGIN
 IF TG_OP='INSERT' THEN
  IF (SELECT count(*) FROM public.zeek_observations WHERE workspace_id=NEW.workspace_id)>=20000 THEN
   RAISE EXCEPTION 'zeek observation capacity reached' USING ERRCODE='54000';
  END IF;
  -- An epoch is a position in one run's sequence. Replaying another epoch into
  -- an existing position would reorder history and re-count sessions.
  IF EXISTS (SELECT 1 FROM public.zeek_observations
   WHERE workspace_id=NEW.workspace_id AND sensor_key=NEW.data->>'sensor_key'
     AND run_key=NEW.data->>'run_key' AND epoch=epoch_no) THEN
   RAISE EXCEPTION 'zeek observation epoch already exists for this run' USING ERRCODE='23505';
  END IF;
  -- A live observation can never be recorded after a final one: the run is
  -- already closed as observed, so a later live flush is out of order.
  IF NEW.data->>'state'='live' AND EXISTS (SELECT 1 FROM public.zeek_observations
   WHERE workspace_id=NEW.workspace_id AND sensor_key=NEW.data->>'sensor_key'
     AND run_key=NEW.data->>'run_key' AND state='final') THEN
   RAISE EXCEPTION 'a live observation cannot follow a final observation' USING ERRCODE='42501';
  END IF;
  -- A run has exactly one final observation: a second one would close a
  -- sequence twice and make "the end of the window" ambiguous.
  IF NEW.data->>'state'='final' AND EXISTS (SELECT 1 FROM public.zeek_observations
   WHERE workspace_id=NEW.workspace_id AND sensor_key=NEW.data->>'sensor_key'
     AND run_key=NEW.data->>'run_key' AND state='final') THEN
   RAISE EXCEPTION 'this run already has a final observation' USING ERRCODE='42501';
  END IF;
  -- A final observation may only exist once, and only after the epochs that
  -- led to it: it closes a sequence, it does not start one.
  IF NEW.data->>'state'='final' AND EXISTS (SELECT 1 FROM public.zeek_observations
   WHERE workspace_id=NEW.workspace_id AND sensor_key=NEW.data->>'sensor_key'
     AND run_key=NEW.data->>'run_key' AND epoch>=epoch_no) THEN
   RAISE EXCEPTION 'a final observation cannot precede or replace an existing epoch' USING ERRCODE='42501';
  END IF;
  RETURN NEW;
 END IF;
 RAISE EXCEPTION 'zeek observations are immutable evidence and are never changed or deleted' USING ERRCODE='42501';
END $body$;
REVOKE ALL ON FUNCTION fence_zeek_observation_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS zeek_observation_write_fence ON zeek_observations;
CREATE TRIGGER zeek_observation_write_fence BEFORE INSERT OR UPDATE OR DELETE ON zeek_observations FOR EACH ROW EXECUTE FUNCTION fence_zeek_observation_writes();

INSERT INTO schema_migrations(version) VALUES(40) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,39)' IN definition)=0 AND position('generate_series(1,40)' IN definition)=0 THEN RAISE EXCEPTION 'zeek observation migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,39)','generate_series(1,40)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>40','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>40','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
