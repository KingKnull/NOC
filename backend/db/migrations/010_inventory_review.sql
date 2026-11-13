DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=10) THEN
  CREATE TABLE inventory_candidates (
   workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL,
   version bigint NOT NULL CHECK(version>0),
   connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED NOT NULL,
   source_id text GENERATED ALWAYS AS (data->>'source_id') STORED NOT NULL,
   asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED,
   PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,connector_id,source_id),
   FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
   FOREIGN KEY(workspace_id,asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id)
  );
  CREATE INDEX inventory_candidates_scope_page ON inventory_candidates(workspace_id,(data->>'site'),id);
  CREATE INDEX inventory_candidates_state_page ON inventory_candidates(workspace_id,(data->>'state'),id);
  CREATE INDEX inventory_candidates_source_lookup ON inventory_candidates USING gin(data jsonb_path_ops);
  CREATE TABLE inventory_snapshots (
   workspace_id uuid NOT NULL, id uuid NOT NULL, connector_id uuid NOT NULL, scope_hash text NOT NULL,
   observed_at text NOT NULL CHECK(length(observed_at) BETWEEN 1 AND 40), expected_count integer NOT NULL CHECK(expected_count BETWEEN 0 AND 25000),
   state text NOT NULL DEFAULT 'collecting' CHECK(state IN ('collecting','completed','stale','abandoned')),
   created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz,
   PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,id,connector_id),
   FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id)
  );
  CREATE INDEX inventory_snapshots_pending ON inventory_snapshots(workspace_id,connector_id,state);
  CREATE INDEX inventory_snapshots_history ON inventory_snapshots(workspace_id,connector_id,created_at DESC,id);
  CREATE TABLE inventory_batches (
   workspace_id uuid NOT NULL, snapshot_id uuid NOT NULL, connector_id uuid NOT NULL,
   batch_index integer NOT NULL CHECK(batch_index BETWEEN 0 AND 249), payload_hash text NOT NULL,
   items jsonb NOT NULL CHECK(jsonb_typeof(items)='array' AND jsonb_array_length(items)<=100),
   PRIMARY KEY(workspace_id,snapshot_id,batch_index),
   FOREIGN KEY(workspace_id,snapshot_id,connector_id) REFERENCES inventory_snapshots(workspace_id,id,connector_id)
  );
  ALTER TABLE inventory_candidates ENABLE ROW LEVEL SECURITY;
  ALTER TABLE inventory_candidates FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON inventory_candidates USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  ALTER TABLE inventory_snapshots ENABLE ROW LEVEL SECURITY;
  ALTER TABLE inventory_snapshots FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON inventory_snapshots USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  ALTER TABLE inventory_batches ENABLE ROW LEVEL SECURITY;
  ALTER TABLE inventory_batches FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON inventory_batches USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(10);
 END IF;
END $migration$;
