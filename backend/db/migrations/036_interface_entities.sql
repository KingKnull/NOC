-- Versioned interface inventory entities (ADR-044 family). An interface
-- entity governs the name of one interface endpoint on one device with
-- mandatory provenance and optimistic versioning. The registry is a
-- representation distinct from source claims (link_claims) and retained
-- neighbor rows: the three surfaces are never merged. Disagreements between
-- active entities are represented as conflicts (surfaced by reads) and
-- resolved only by explicit rename or retraction. No request, discovery or
-- collection is performed by a migration.
CREATE TABLE IF NOT EXISTS interface_entities (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='interface_entity'),
 CHECK(data->>'state' IN ('active','retracted')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','name','device','if_index','if_name','source','source_ref','observed_at','state','reason']),
 CHECK(length(btrim(data->>'name')) BETWEEN 1 AND 128),
 CHECK(length(btrim(data->>'device')) BETWEEN 1 AND 128),
 CHECK(length(data->>'if_name') <= 255),
 CHECK(jsonb_typeof(data->'if_index') IN ('null','number')),
 CHECK(data->'if_index' IS NULL OR data->'if_index'='null'::jsonb OR ((data->>'if_index')::integer BETWEEN 1 AND 2147483647)),
 CHECK(NOT (data->'if_index' IS NULL OR data->'if_index'='null'::jsonb) OR length(data->>'if_name') > 0),
 CHECK(data->>'source' IN ('manual','snmp_run','lldp_observer')),
 CHECK(data->>'source'='manual' OR length(btrim(data->>'source_ref')) BETWEEN 1 AND 128),
 CHECK(length(data->>'source_ref') <= 128 AND length(data->>'reason') <= 4000),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=32768)
);
CREATE INDEX IF NOT EXISTS interface_entity_scope ON interface_entities(workspace_id,state,id);

CREATE OR REPLACE FUNCTION fence_interface_entity_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'device' IS DISTINCT FROM OLD.data->>'device'
   OR NEW.data->'if_index' IS DISTINCT FROM OLD.data->'if_index' OR NEW.data->>'if_name' IS DISTINCT FROM OLD.data->>'if_name'
   OR NEW.data->>'source' IS DISTINCT FROM OLD.data->>'source' OR NEW.data->>'source_ref' IS DISTINCT FROM OLD.data->>'source_ref'
   OR NEW.data->>'observed_at' IS DISTINCT FROM OLD.data->>'observed_at' THEN
   RAISE EXCEPTION 'interface entity identity and provenance are immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='retracted' THEN
   RAISE EXCEPTION 'retracted interface entities cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.interface_entities WHERE workspace_id=NEW.workspace_id)>=5000 THEN
   RAISE EXCEPTION 'interface entity capacity reached' USING ERRCODE='54000';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_interface_entity_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS interface_entity_write_fence ON interface_entities;
CREATE TRIGGER interface_entity_write_fence BEFORE INSERT OR UPDATE OR DELETE ON interface_entities FOR EACH ROW EXECUTE FUNCTION fence_interface_entity_writes();
INSERT INTO schema_migrations(version) VALUES(36) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,35)' IN definition)=0 AND position('generate_series(1,36)' IN definition)=0 THEN RAISE EXCEPTION 'interface entity recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,35)','generate_series(1,36)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>36','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>36','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
