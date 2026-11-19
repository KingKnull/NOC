-- Versioned physical and logical link claims (ADR-044). A claim records that
-- one source observed at one time asserts a cable or circuit between exactly
-- two interface endpoints. Conflicting claims are retained and surfaced by
-- reads, never merged or silently resolved. No request, discovery or
-- collection is performed by a migration.
CREATE TABLE IF NOT EXISTS link_claims (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 kind text GENERATED ALWAYS AS (data->>'kind') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='link_claim'),
 CHECK(data->>'kind' IN ('cable','circuit') AND data->>'state' IN ('active','retracted')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','kind','name','provider','endpoint_a','endpoint_b','source','source_ref','observed_at','state']),
 CHECK(length(btrim(data->>'name')) BETWEEN 1 AND 128 AND length(data->>'provider') <= 128),
 CHECK(data->>'kind'='cable' OR length(data->>'provider') <= 128),
 CHECK(data->>'kind'='circuit' OR data->>'provider' = ''),
 CHECK(data->>'source' IN ('manual','snmp_run','lldp_observer')),
 CHECK(data->>'source'='manual' OR length(btrim(data->>'source_ref')) BETWEEN 1 AND 128),
 CHECK(length(data->>'source_ref') <= 128 AND length(data->>'reason') <= 4000),
 CHECK(jsonb_typeof(data->'endpoint_a')='object' AND jsonb_typeof(data->'endpoint_b')='object'),
 CHECK(data->'endpoint_a' ?& ARRAY['device','if_index','if_name'] AND data->'endpoint_b' ?& ARRAY['device','if_index','if_name']),
 CHECK(length(btrim(data->'endpoint_a'->>'device')) BETWEEN 1 AND 128 AND length(btrim(data->'endpoint_b'->>'device')) BETWEEN 1 AND 128),
 CHECK(length(data->'endpoint_a'->>'if_name') <= 255 AND length(data->'endpoint_b'->>'if_name') <= 255),
 CHECK(jsonb_typeof(data->'endpoint_a'->'if_index') IN ('null','number') AND jsonb_typeof(data->'endpoint_b'->'if_index') IN ('null','number')),
 CHECK(data->'endpoint_a'->'if_index' IS NULL OR data->'endpoint_a'->'if_index'='null'::jsonb OR ((data->'endpoint_a'->>'if_index')::integer BETWEEN 1 AND 2147483647)),
 CHECK(data->'endpoint_b'->'if_index' IS NULL OR data->'endpoint_b'->'if_index'='null'::jsonb OR ((data->'endpoint_b'->>'if_index')::integer BETWEEN 1 AND 2147483647)),
 CHECK(data->'endpoint_a'->'if_index' <> 'null'::jsonb OR length(data->'endpoint_a'->>'if_name') > 0),
 CHECK(data->'endpoint_b'->'if_index' <> 'null'::jsonb OR length(data->'endpoint_b'->>'if_name') > 0),
 CHECK(octet_length(data::text)<=32768)
);
CREATE INDEX IF NOT EXISTS link_claim_scope ON link_claims(workspace_id,state,kind,id);

CREATE OR REPLACE FUNCTION fence_link_claim_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'kind' IS DISTINCT FROM OLD.data->>'kind' OR NEW.data->>'name' IS DISTINCT FROM OLD.data->>'name'
   OR NEW.data->>'provider' IS DISTINCT FROM OLD.data->>'provider'
   OR NEW.data->'endpoint_a' IS DISTINCT FROM OLD.data->'endpoint_a' OR NEW.data->'endpoint_b' IS DISTINCT FROM OLD.data->'endpoint_b'
   OR NEW.data->>'source' IS DISTINCT FROM OLD.data->>'source' OR NEW.data->>'source_ref' IS DISTINCT FROM OLD.data->>'source_ref'
   OR NEW.data->>'observed_at' IS DISTINCT FROM OLD.data->>'observed_at' OR NEW.data->>'reason' IS DISTINCT FROM OLD.data->>'reason' THEN
   RAISE EXCEPTION 'link claim provenance is immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='retracted' THEN
   RAISE EXCEPTION 'retracted link claims cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.link_claims WHERE workspace_id=NEW.workspace_id)>=5000 THEN
   RAISE EXCEPTION 'link claim capacity reached' USING ERRCODE='54000';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_link_claim_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS link_claim_write_fence ON link_claims;
CREATE TRIGGER link_claim_write_fence BEFORE INSERT OR UPDATE OR DELETE ON link_claims FOR EACH ROW EXECUTE FUNCTION fence_link_claim_writes();
INSERT INTO schema_migrations(version) VALUES(35) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,34)' IN definition)=0 AND position('generate_series(1,35)' IN definition)=0 THEN RAISE EXCEPTION 'link claim recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,34)','generate_series(1,35)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>35','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>35','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
