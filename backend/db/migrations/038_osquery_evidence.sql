-- TEL-023 M1: osquery endpoint inventory and posture telemetry (ADR-045).
-- Three append-only registries:
--   osquery_packs  governed, immutable query-pack revisions (reviewed SQL,
--                  declared columns, freshness windows);
--   osquery_hosts  enrolled host identities (host_key + platform), revocable
--                  and never revived;
--   osquery_runs   immutable collected results, one row per host execution of
--                  one pack revision, bounded in size and row counts.
-- A run is evidence of what one host reported at one time. It never asserts a
-- fact about a time it did not observe: a missing query result, an errored
-- query and an empty result set are three distinct states, and none of them
-- proves that the host lacks the fact. No collection is performed here.
CREATE TABLE IF NOT EXISTS osquery_packs (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 pack_name text GENERATED ALWAYS AS (data->>'name') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='osquery_pack'),
 CHECK(data->>'state' IN ('active','superseded')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','name','description','platform','queries','definition_hash','revision','supersedes','state','reason']),
 CHECK(length(btrim(data->>'name')) BETWEEN 1 AND 128),
 CHECK(length(data->>'description') <= 2000),
 CHECK(data->>'platform' IN ('linux','darwin','windows')),
 CHECK(jsonb_typeof(data->'queries')='array'),
 CHECK(jsonb_array_length(data->'queries') BETWEEN 1 AND 32),
 CHECK(data->>'definition_hash' ~ '^[0-9a-f]{64}$'),
 CHECK((data->>'revision')::integer BETWEEN 1 AND 1000),
 CHECK(data->>'supersedes'='' OR data->>'supersedes' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=65536)
);
CREATE INDEX IF NOT EXISTS osquery_pack_scope ON osquery_packs(workspace_id,state,pack_name,id);

CREATE TABLE IF NOT EXISTS osquery_hosts (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 host_key text GENERATED ALWAYS AS (data->>'host_key') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='osquery_host'),
 CHECK(data->>'state' IN ('enrolled','revoked')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','host_key','hostname','platform','state','reason']),
 CHECK(length(data->>'host_key') BETWEEN 1 AND 255 AND data->>'host_key' !~ '[[:space:]\x00]'),
 CHECK(length(btrim(data->>'hostname')) BETWEEN 1 AND 255),
 CHECK(data->>'platform' IN ('linux','darwin','windows')),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=16384)
);
CREATE UNIQUE INDEX IF NOT EXISTS osquery_host_key ON osquery_hosts(workspace_id,host_key);
CREATE INDEX IF NOT EXISTS osquery_host_scope ON osquery_hosts(workspace_id,state,id);

CREATE TABLE IF NOT EXISTS osquery_runs (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 host_key text GENERATED ALWAYS AS (data->>'host_key') STORED NOT NULL,
 pack_id text GENERATED ALWAYS AS (data->>'pack_id') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='osquery_run'),
 CHECK(data->>'state' IN ('complete','partial')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','pack_id','pack_revision','pack_hash','host_key','hostname','platform','started_at','finished_at','queries','state','received_at','reason']),
 CHECK(data->>'pack_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
 CHECK(length(data->>'host_key') BETWEEN 1 AND 255 AND data->>'host_key' !~ '[[:space:]\x00]'),
 CHECK(length(btrim(data->>'hostname')) BETWEEN 1 AND 255),
 CHECK(data->>'platform' IN ('linux','darwin','windows')),
 CHECK((data->>'pack_revision')::integer BETWEEN 1 AND 1000),
 CHECK(data->>'pack_hash' ~ '^[0-9a-f]{64}$'),
 CHECK(jsonb_typeof(data->'queries')='array'),
 CHECK(jsonb_array_length(data->'queries') BETWEEN 1 AND 32),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=131072)
);
CREATE INDEX IF NOT EXISTS osquery_run_scope ON osquery_runs(workspace_id,host_key,pack_id,id);
CREATE INDEX IF NOT EXISTS osquery_run_recent ON osquery_runs(workspace_id,host_key,(data->>'finished_at') DESC,id);

CREATE OR REPLACE FUNCTION fence_osquery_pack_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='DELETE' THEN
  RAISE EXCEPTION 'osquery packs are never deleted' USING ERRCODE='42501';
 END IF;
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'name' IS DISTINCT FROM OLD.data->>'name'
   OR NEW.data->>'description' IS DISTINCT FROM OLD.data->>'description'
   OR NEW.data->>'platform' IS DISTINCT FROM OLD.data->>'platform'
   OR NEW.data->'queries' IS DISTINCT FROM OLD.data->'queries'
   OR NEW.data->>'definition_hash' IS DISTINCT FROM OLD.data->>'definition_hash'
   OR NEW.data->>'revision' IS DISTINCT FROM OLD.data->>'revision'
   OR NEW.data->>'supersedes' IS DISTINCT FROM OLD.data->>'supersedes' THEN
   RAISE EXCEPTION 'osquery pack definitions are immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='superseded' THEN
   RAISE EXCEPTION 'superseded osquery packs cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.osquery_packs WHERE workspace_id=NEW.workspace_id)>=200 THEN
   RAISE EXCEPTION 'osquery pack capacity reached' USING ERRCODE='54000';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_osquery_pack_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS osquery_pack_write_fence ON osquery_packs;
CREATE TRIGGER osquery_pack_write_fence BEFORE INSERT OR UPDATE OR DELETE ON osquery_packs FOR EACH ROW EXECUTE FUNCTION fence_osquery_pack_writes();

CREATE OR REPLACE FUNCTION fence_osquery_host_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='DELETE' THEN
  RAISE EXCEPTION 'osquery host enrollments are never deleted' USING ERRCODE='42501';
 END IF;
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'host_key' IS DISTINCT FROM OLD.data->>'host_key'
   OR NEW.data->>'hostname' IS DISTINCT FROM OLD.data->>'hostname'
   OR NEW.data->>'platform' IS DISTINCT FROM OLD.data->>'platform' THEN
   RAISE EXCEPTION 'osquery host identity is immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='revoked' THEN
   RAISE EXCEPTION 'revoked osquery hosts cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.osquery_hosts WHERE workspace_id=NEW.workspace_id)>=5000 THEN
   RAISE EXCEPTION 'osquery host capacity reached' USING ERRCODE='54000';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_osquery_host_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS osquery_host_write_fence ON osquery_hosts;
CREATE TRIGGER osquery_host_write_fence BEFORE INSERT OR UPDATE OR DELETE ON osquery_hosts FOR EACH ROW EXECUTE FUNCTION fence_osquery_host_writes();

CREATE OR REPLACE FUNCTION fence_osquery_run_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='INSERT' THEN
  IF (SELECT count(*) FROM public.osquery_runs WHERE workspace_id=NEW.workspace_id)>=20000 THEN
   RAISE EXCEPTION 'osquery run capacity reached' USING ERRCODE='54000';
  END IF;
  RETURN NEW;
 END IF;
 RAISE EXCEPTION 'osquery runs are immutable evidence and are never changed or deleted' USING ERRCODE='42501';
END $body$;
REVOKE ALL ON FUNCTION fence_osquery_run_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS osquery_run_write_fence ON osquery_runs;
CREATE TRIGGER osquery_run_write_fence BEFORE INSERT OR UPDATE OR DELETE ON osquery_runs FOR EACH ROW EXECUTE FUNCTION fence_osquery_run_writes();
INSERT INTO schema_migrations(version) VALUES(38) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,37)' IN definition)=0 AND position('generate_series(1,38)' IN definition)=0 THEN RAISE EXCEPTION 'osquery recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,37)','generate_series(1,38)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>38','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>38','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
