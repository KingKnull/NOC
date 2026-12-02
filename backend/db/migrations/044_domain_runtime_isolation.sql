-- Complete existing schema035–042 runtime integration (ADR-053). No rows,
-- history or original evidence are rewritten. The runtime
-- grants are applied separately by the same migration transaction/runner.
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY[
  'link_claims','interface_entities','vlan_entities',
  'osquery_packs','osquery_hosts','osquery_runs',
  'osquery_agent_keys','osquery_agent_receipts',
  'zeek_sensors','zeek_runs','zeek_observations',
  'zeek_sensor_keys','zeek_sensor_receipts'
 ] LOOP
  EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY',table_name);
  EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY',table_name);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON public.%I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;

-- A BEFORE UPDATE trigger must inspect JSON source fields, not NEW's STORED
-- generated columns (which are not yet populated). Keep the enrolled signing
-- identity immutable before and during retirement, not merely terminal after it.
CREATE OR REPLACE FUNCTION zeek_sensor_keys_retirement_terminal() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 IF OLD.data->>'state'='retired' THEN
  RAISE EXCEPTION 'zeek sensor key retirement is terminal' USING ERRCODE='42501';
 END IF;
 IF NEW.data->>'sensor_key' IS DISTINCT FROM OLD.data->>'sensor_key'
  OR NEW.data->>'key_id' IS DISTINCT FROM OLD.data->>'key_id'
  OR NEW.data->>'public_key' IS DISTINCT FROM OLD.data->>'public_key'
  OR NEW.data->>'fingerprint' IS DISTINCT FROM OLD.data->>'fingerprint'
  OR NEW.data->>'algorithm' IS DISTINCT FROM OLD.data->>'algorithm' THEN
  RAISE EXCEPTION 'zeek sensor key identity is immutable' USING ERRCODE='42501';
 END IF;
 RETURN NEW;
END $body$;

INSERT INTO schema_migrations(version) VALUES(44) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,43)' IN definition)=0 AND position('generate_series(1,44)' IN definition)=0 THEN
   RAISE EXCEPTION 'domain runtime isolation migration-set guard cannot be bridged';
  END IF;
  definition:=replace(definition,'generate_series(1,43)','generate_series(1,44)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>44','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>44','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
