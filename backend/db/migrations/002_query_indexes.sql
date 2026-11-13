DO $migration$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['assets','services','connectors','alerts','incidents','maintenance','runbooks','handovers','notifications','policies'] LOOP
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (workspace_id,(data->>''site''),id)',t||'_scope_page',t);
  EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (workspace_id,(data->>''state''),id)',t||'_state_page',t);
 END LOOP;
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='connector_credentials_workspace_fk') THEN
  ALTER TABLE connector_credentials ADD CONSTRAINT connector_credentials_workspace_fk FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id);
 END IF;
END $migration$;
CREATE INDEX IF NOT EXISTS alerts_identity_lookup ON alerts USING gin(data jsonb_path_ops);
CREATE INDEX IF NOT EXISTS assets_identity_lookup ON assets USING gin(data jsonb_path_ops);
CREATE INDEX IF NOT EXISTS receipts_quarantine ON event_receipts(workspace_id,status,created_at,id);
INSERT INTO schema_migrations(version) VALUES(2) ON CONFLICT DO NOTHING;
