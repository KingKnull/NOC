DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=11) THEN
  ALTER TABLE worker_heartbeats DROP CONSTRAINT worker_heartbeats_kind_check;
  ALTER TABLE worker_heartbeats ADD CONSTRAINT worker_heartbeats_kind_check CHECK(kind IN ('event','paging','coverage'));
  ALTER TABLE alerts ADD CONSTRAINT alerts_asset_identity UNIQUE(workspace_id,id,asset_id);
  CREATE TABLE coverage_alarm_state (
   workspace_id uuid NOT NULL,asset_id uuid NOT NULL,check_key text NOT NULL CHECK(length(check_key) BETWEEN 1 AND 256),data jsonb NOT NULL,
   alert_id uuid GENERATED ALWAYS AS ((data->>'alert_id')::uuid) STORED,
   PRIMARY KEY(workspace_id,asset_id,check_key),
   FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
   FOREIGN KEY(workspace_id,alert_id,asset_id) REFERENCES alerts(workspace_id,id,asset_id)
  );
  ALTER TABLE coverage_alarm_state ENABLE ROW LEVEL SECURITY;
  ALTER TABLE coverage_alarm_state FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON coverage_alarm_state USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  -- Scalar global scheduling metadata follows job_ready_metadata: no narratives
  -- or source payloads. Enables bounded workspace selection and aggregate health.
  CREATE TABLE coverage_due_metadata (
   workspace_id uuid NOT NULL,asset_id uuid NOT NULL,due_at timestamptz NOT NULL,
   PRIMARY KEY(workspace_id,asset_id),
   FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id)
  );
  CREATE INDEX coverage_due_queue ON coverage_due_metadata(due_at,workspace_id,asset_id);
  INSERT INTO schema_migrations(version) VALUES(11);
 END IF;
END $migration$;
