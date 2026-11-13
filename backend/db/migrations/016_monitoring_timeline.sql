DO $migration$ DECLARE t text; BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=16) THEN
  ALTER TABLE observation_receipts ADD CONSTRAINT observation_timeline_identity UNIQUE(workspace_id,id,asset_id,connector_id);
  CREATE TABLE monitoring_entry_sequences (
   workspace_id uuid NOT NULL,asset_id uuid NOT NULL,last_sequence bigint NOT NULL CHECK(last_sequence>0),PRIMARY KEY(workspace_id,asset_id),
   FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id)
  );
  CREATE TABLE monitoring_entries (
   workspace_id uuid NOT NULL,asset_id uuid NOT NULL,id uuid NOT NULL,sequence bigint NOT NULL CHECK(sequence>0),recorded_at timestamptz NOT NULL,data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,asset_id,sequence),
   connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED,
   alert_id uuid GENERATED ALWAYS AS (NULLIF(data->>'alert_id','')::uuid) STORED,
   receipt_id uuid GENERATED ALWAYS AS (NULLIF(data->>'receipt_id','')::uuid) STORED,
   FOREIGN KEY(workspace_id,asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id),
   FOREIGN KEY(workspace_id,alert_id,asset_id) REFERENCES alerts(workspace_id,id,asset_id),
   FOREIGN KEY(workspace_id,receipt_id,asset_id,connector_id) REFERENCES observation_receipts(workspace_id,id,asset_id,connector_id) DEFERRABLE INITIALLY DEFERRED,
   CHECK(coalesce(data->>'entry_kind' IN ('profile_proposed','profile_activated','detector_transition','detector_baseline','detector_retired')
    AND (data->>'id')::uuid=id AND (data->>'asset_id')::uuid=asset_id AND (data->>'sequence')::bigint=sequence
    AND connector_id IS NOT NULL,false))
  );
  CREATE INDEX monitoring_timeline_page ON monitoring_entries(workspace_id,asset_id,sequence DESC);
  CREATE INDEX monitoring_timeline_check ON monitoring_entries(workspace_id,asset_id,(data->>'check_key'),sequence DESC);
  CREATE INDEX monitoring_timeline_kind ON monitoring_entries(workspace_id,asset_id,(data->>'entry_kind'),sequence DESC);
  FOREACH t IN ARRAY ARRAY['monitoring_entries','monitoring_entry_sequences'] LOOP
   EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
   EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',t);
  END LOOP;
  INSERT INTO schema_migrations(version) VALUES(16);
 END IF;
END $migration$;
CREATE OR REPLACE FUNCTION protect_monitoring_sequence() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.last_sequence<>1 THEN RAISE EXCEPTION 'monitoring sequence must start at one' USING ERRCODE='23514';END IF;
 ELSIF NEW.workspace_id<>OLD.workspace_id OR NEW.asset_id<>OLD.asset_id OR NEW.last_sequence<>OLD.last_sequence+1 THEN
  RAISE EXCEPTION 'monitoring sequence identity and monotonic increment are required' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS monotonic_monitoring_sequence ON monitoring_entry_sequences;
CREATE TRIGGER monotonic_monitoring_sequence BEFORE INSERT OR UPDATE ON monitoring_entry_sequences FOR EACH ROW EXECUTE FUNCTION protect_monitoring_sequence();
