-- Bounded notification reads and exact legacy Go clock order (ADR-055).
-- No notification/original/audit row is rewritten. Expression/cohort indexes
-- are added only after measured plans in the controlled audit lab.
CREATE OR REPLACE FUNCTION paging_clock_ns(raw text) RETURNS numeric
 LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog,public AS $body$
DECLARE parts text[]; whole timestamp; zone_seconds integer:=0; fraction numeric:=0;
BEGIN
 parts:=regexp_match(raw,'^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{1,2}):([0-9]{2}):([0-9]{2})([.,][0-9]+)?(Z|([+-])([0-9]{2}):([0-9]{2}))$');
 IF parts IS NULL OR parts[4]::integer>23 OR parts[5]::integer>59 OR parts[6]::integer>59
  OR coalesce(parts[10]::integer,0)>24 OR coalesce(parts[11]::integer,0)>60 THEN
  RETURN -62135596800000000000;
 END IF;
 BEGIN
  whole:=make_timestamp(CASE WHEN parts[1]::integer=0 THEN -1 ELSE parts[1]::integer END,
    parts[2]::integer,parts[3]::integer,parts[4]::integer,parts[5]::integer,parts[6]::integer);
 EXCEPTION WHEN datetime_field_overflow THEN RETURN -62135596800000000000;
 END;
 IF parts[7] IS NOT NULL THEN fraction:=rpad(substring(parts[7] from 2 for 9),9,'0')::numeric; END IF;
 IF parts[8]<>'Z' THEN
  zone_seconds:=(parts[10]::integer*3600+parts[11]::integer*60)*CASE WHEN parts[9]='-' THEN -1 ELSE 1 END;
 END IF;
 RETURN trunc((extract(epoch FROM whole)-zone_seconds)*1000000000)+fraction;
END $body$;
REVOKE ALL ON FUNCTION paging_clock_ns(text) FROM PUBLIC;

-- Controlled actual-query EXPLAIN before these indexes scanned10000 retained
-- rows for an absent alert and sorted10000 active rows for LIMIT64. See the
-- source-bound database-paging-20261202 plans-no-index evidence. This is a
-- transactional commissioning migration, not an online/concurrent-index runner.
-- Preserve this immutable clock-key contract; changing it later requires a new
-- function/index or a deliberate rebuild, not replacement behind stored keys.
CREATE INDEX IF NOT EXISTS notification_alert_cohort ON notifications(
 workspace_id,(coalesce(CASE WHEN jsonb_typeof(data->'alert_id')='string' THEN data->>'alert_id' END,'')),id
);
CREATE INDEX IF NOT EXISTS notification_dispatch_priority ON notifications(
 workspace_id,paging_clock_ns(data->>'ack_deadline_at'),paging_clock_ns(data->>'created_at'),
 (coalesce(CASE WHEN jsonb_typeof(data->'id')='string' THEN data->>'id' END,'') COLLATE "C"),id
) WHERE coalesce(data->>'ack_state','')<>'acknowledged' AND data->>'state' IN ('pending','retry','dispatching');

INSERT INTO schema_migrations(version) VALUES(45) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,44)' IN definition)=0 AND position('generate_series(1,45)' IN definition)=0 THEN RAISE EXCEPTION 'paging read bounds migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,44)','generate_series(1,45)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>45','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>45','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
