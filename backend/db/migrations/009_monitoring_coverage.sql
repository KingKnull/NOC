DO $migration$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version=9) THEN
  ALTER TABLE assets ADD CONSTRAINT assets_connector_identity UNIQUE(workspace_id,id,connector_id);
  CREATE TABLE observation_receipts (
   workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
   connector_id uuid NOT NULL, source_observation_id text NOT NULL CHECK(length(source_observation_id) BETWEEN 1 AND 256),
   payload_hash text NOT NULL, data jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
   PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,connector_id,source_observation_id),
   FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id)
  );
  CREATE TABLE check_observations (
   workspace_id uuid NOT NULL, asset_id uuid NOT NULL, connector_id uuid NOT NULL,
   check_key text NOT NULL CHECK(length(check_key) BETWEEN 1 AND 256), data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,asset_id,check_key),
   FOREIGN KEY(workspace_id,asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id)
  );
  ALTER TABLE observation_receipts ENABLE ROW LEVEL SECURITY;
  ALTER TABLE observation_receipts FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON observation_receipts USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  ALTER TABLE check_observations ENABLE ROW LEVEL SECURITY;
  ALTER TABLE check_observations FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON check_observations USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(9);
 END IF;
END $migration$;
