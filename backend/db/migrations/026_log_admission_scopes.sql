-- Existing log ingestion uses separate log budgets in the shared quota table.
-- Preserve metric scopes, balances, grants, write fences and forced RLS.
ALTER TABLE telemetry_admission_buckets
 DROP CONSTRAINT telemetry_admission_buckets_scope_key_check;
ALTER TABLE telemetry_admission_buckets
 ADD CONSTRAINT telemetry_admission_buckets_scope_key_check CHECK (
  scope_key IN ('workspace','logs:workspace') OR
  scope_key ~ '^(collector:|logs:source:)[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'
 );
INSERT INTO schema_migrations(version) VALUES(26) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  -- Migration025 installed a complete-set guard. Advance that guard rather
  -- than appending a contradictory requirement for the previous schema.
  IF position('generate_series(1,25)' IN definition)=0 AND position('generate_series(1,26)' IN definition)=0 THEN
   RAISE EXCEPTION 'recovery migration-set guard cannot be bridged';
  END IF;
  definition:=replace(definition,'generate_series(1,25)','generate_series(1,26)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>26','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>26','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
