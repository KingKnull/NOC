-- Log Intelligence statistical anomaly subsystem (DET-013 foundation).
-- Reuses log_records (PostgreSQL operational state, RLS workspace boundary)
-- and VictoriaLogs (event search projections). No ClickHouse: the platform
-- standard is VictoriaLogs + encrypted journal; adding a second store would
-- duplicate the existing pipeline (see docs/log-intelligence/ANOMALY_DETECTION.md).
-- New kinds: baseline, anomaly, detector_config, investigation, template.
ALTER TABLE log_records DROP CONSTRAINT IF EXISTS log_records_kind_check;
ALTER TABLE log_records ADD CONSTRAINT log_records_kind_check CHECK(kind IN ('source','rule','saved_search','receipt','detection','evidence','search_history','retention','export','baseline','anomaly','detector_config','investigation','template'));
INSERT INTO schema_migrations(version) VALUES(43) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,42)' IN definition)=0 AND position('generate_series(1,43)' IN definition)=0 THEN RAISE EXCEPTION 'log anomaly migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,42)','generate_series(1,43)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>43','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>43','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
