DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=13) THEN
  -- Existing receipts lack trusted device attribution. Keep them immutable;
  -- never infer historical ownership from today's source mapping.
  ALTER TABLE observation_receipts ADD COLUMN asset_id uuid GENERATED ALWAYS AS (NULLIF(data->>'asset_id','')::uuid) STORED;
  ALTER TABLE observation_receipts ADD CONSTRAINT observation_history_asset_connector_fk FOREIGN KEY(workspace_id,asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id);
  CREATE INDEX observation_history_page ON observation_receipts(workspace_id,asset_id,created_at DESC,id DESC) WHERE asset_id IS NOT NULL;
  CREATE INDEX observation_history_check_page ON observation_receipts(workspace_id,asset_id,(data->'observation'->>'check_key'),created_at DESC,id DESC) WHERE asset_id IS NOT NULL;
  INSERT INTO schema_migrations(version) VALUES(13);
 END IF;
END $migration$;
