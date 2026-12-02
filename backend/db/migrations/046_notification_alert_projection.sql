-- ADR-055: native lookup for an existing JSON reference. The JSON and every
-- pre-existing application column stay unchanged. This backfill performs real
-- physical writes and requires a reviewed backup/WAL/disk/lock window.
-- IF NOT EXISTS is not ownership: refuse an operator's same-name column before
-- any backfill can repurpose its values. Full replay requires the prior046
-- ledger plus its structural contract; a disabled owned trigger is repairable.
DO $ownership$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='alert_id' AND NOT attisdropped)
  AND (to_regprocedure('public.sync_notification_alert_projection()') IS NOT NULL
   OR EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='notifications'::regclass AND tgname='notification_alert_projection')
   OR EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notification_alert_projection_matches')) THEN
  RAISE EXCEPTION 'unowned notification alert projection objects; review before migration';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='alert_id' AND NOT attisdropped) AND (
  NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=46)
  OR NOT EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='alert_id'
   AND atttypid='uuid'::regtype AND NOT attnotnull AND NOT atthasdef AND attidentity='' AND attgenerated='')
  OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='notifications'::regclass AND tgname='notification_alert_projection'
   AND NOT tgisinternal AND tgtype=23 AND tgfoid=to_regprocedure('public.sync_notification_alert_projection()'))
  OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='notifications'::regclass
   AND conname='notification_alert_projection_matches' AND contype='c' AND convalidated)
 ) THEN
  RAISE EXCEPTION 'unowned notification alert projection column; review before migration';
 END IF;
END $ownership$;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS alert_id uuid;
CREATE OR REPLACE FUNCTION sync_notification_alert_projection() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 NEW.alert_id:=NULL;
 IF jsonb_typeof(NEW.data->'alert_id')='string' AND NEW.data->>'alert_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
  NEW.alert_id:=(NEW.data->>'alert_id')::uuid;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION sync_notification_alert_projection() FROM PUBLIC;
DROP TRIGGER IF EXISTS notification_alert_projection ON notifications;
CREATE TRIGGER notification_alert_projection BEFORE INSERT OR UPDATE ON notifications
 FOR EACH ROW EXECUTE FUNCTION sync_notification_alert_projection();

--045's nonunique JSON-expression index was not used by the runtime/RLS lookup.
-- Do not drop a different/constraint-backed object, and do not rebuild the
-- already-correct native index on a full migration replay.
DO $index$ DECLARE idx record; workspace_att smallint; alert_att smallint; id_att smallint; BEGIN
 SELECT attnum INTO workspace_att FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='workspace_id';
 SELECT attnum INTO alert_att FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='alert_id';
 SELECT attnum INTO id_att FROM pg_attribute WHERE attrelid='notifications'::regclass AND attname='id';
 SELECT i.* INTO idx FROM pg_index i WHERE i.indexrelid=to_regclass('public.notification_alert_cohort');
 IF FOUND THEN
  IF idx.indrelid<>'notifications'::regclass OR idx.indisunique OR idx.indpred IS NOT NULL OR idx.indnkeyatts<>3 OR idx.indnatts<>3
   OR idx.indkey[0]<>workspace_att OR idx.indkey[2]<>id_att OR idx.indoption::text<>'0 0 0'
   OR NOT idx.indisvalid OR NOT idx.indisready OR NOT idx.indislive
   OR NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_am am ON am.oid=c.relam WHERE c.oid=idx.indexrelid AND am.amname='btree')
   OR EXISTS(SELECT 1 FROM pg_constraint WHERE conindid=idx.indexrelid) THEN
   RAISE EXCEPTION 'notification alert lookup index differs; review before migration';
  END IF;
  IF idx.indexprs IS NOT NULL AND idx.indkey[1]=0 THEN
   -- Match045's complete parsed expression. Collapse only whitespace (never
   -- remove it or lowercase literals), preserving every key/operator/value.
   IF regexp_replace(btrim(pg_get_expr(idx.indexprs,idx.indrelid)),'[[:space:]]+',' ','g') <>
    $expected$COALESCE( CASE WHEN (jsonb_typeof((data -> 'alert_id'::text)) = 'string'::text) THEN (data ->> 'alert_id'::text) ELSE NULL::text END, ''::text)$expected$ THEN
    RAISE EXCEPTION 'unexpected notification lookup expression; review before migration';
   END IF;
   DROP INDEX public.notification_alert_cohort;
  ELSIF idx.indexprs IS NOT NULL OR idx.indkey[1]<>alert_att THEN
   RAISE EXCEPTION 'notification alert lookup index differs; review before migration';
  END IF;
 END IF;
END $index$;

-- Visit all existing workspaces even for a non-BYPASSRLS migration owner.
-- Existing FK scope makes this a complete cohort; restore prior local context.
DO $backfill$ DECLARE ws uuid; previous_scope text:=current_setting('app.workspace_id',true); BEGIN
 FOR ws IN SELECT id FROM workspaces ORDER BY id LOOP
  PERFORM set_config('app.workspace_id',ws::text,true);
  UPDATE notifications SET alert_id=CASE WHEN jsonb_typeof(data->'alert_id')='string' AND data->>'alert_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN (data->>'alert_id')::uuid END WHERE workspace_id=ws AND alert_id IS DISTINCT FROM (CASE WHEN jsonb_typeof(data->'alert_id')='string' AND data->>'alert_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN (data->>'alert_id')::uuid END);
 END LOOP;
 PERFORM set_config('app.workspace_id',coalesce(previous_scope,''),true);
END $backfill$;
DO $check$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notification_alert_projection_matches') THEN
  ALTER TABLE notifications ADD CONSTRAINT notification_alert_projection_matches CHECK(alert_id IS NOT DISTINCT FROM (CASE WHEN jsonb_typeof(data->'alert_id')='string' AND data->>'alert_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN (data->>'alert_id')::uuid END)) NOT VALID;
 END IF;
END $check$;
ALTER TABLE notifications VALIDATE CONSTRAINT notification_alert_projection_matches;
CREATE INDEX IF NOT EXISTS notification_alert_cohort ON notifications(workspace_id,alert_id,id);

-- Actual runtime/RLS terminal-history plans still scanned10000 rows (about
--10.9ms for roots and3.4ms for mutable alert notices) after the native lookup.
-- Match those exact remaining cohorts/orderings rather than indexing all states.
CREATE INDEX IF NOT EXISTS notification_routing_pending ON notifications(workspace_id,alert_id,id)
 WHERE data->>'state' IN ('pending','retry','suppressed');
CREATE INDEX IF NOT EXISTS notification_escalation_roots ON notifications(workspace_id,id)
 WHERE stage=0 AND root_id=id AND coalesce(data->>'ack_state','')<>'acknowledged';

INSERT INTO schema_migrations(version) VALUES(46) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,45)' IN definition)=0 AND position('generate_series(1,46)' IN definition)=0 THEN RAISE EXCEPTION 'notification projection migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,45)','generate_series(1,46)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>46','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>46','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
