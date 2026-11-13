CREATE TABLE IF NOT EXISTS schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS users (id uuid PRIMARY KEY, username text UNIQUE NOT NULL, name text NOT NULL, password_hash text NOT NULL DEFAULT '', issuer text NOT NULL, subject text NOT NULL, active boolean NOT NULL DEFAULT true, UNIQUE(issuer,subject));
CREATE TABLE IF NOT EXISTS workspaces (id uuid PRIMARY KEY, name text NOT NULL, state text NOT NULL DEFAULT 'active' CHECK(state IN ('active','suspended','archived')));
CREATE TABLE IF NOT EXISTS memberships (user_id uuid NOT NULL REFERENCES users(id), workspace_id uuid NOT NULL REFERENCES workspaces(id), role text NOT NULL CHECK(role IN ('viewer','operator','engineer','lead','admin','auditor')), sites jsonb NOT NULL DEFAULT '[]', PRIMARY KEY(user_id,workspace_id));
CREATE TABLE IF NOT EXISTS sessions (token_hash text PRIMARY KEY, user_id uuid NOT NULL REFERENCES users(id), csrf text NOT NULL, expires_at timestamptz NOT NULL);
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS connector_credentials (connector_id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id), token_hash text NOT NULL, active boolean NOT NULL DEFAULT true);
CREATE TABLE IF NOT EXISTS oidc_states (state_hash text PRIMARY KEY, verifier text NOT NULL, nonce text NOT NULL, expires_at timestamptz NOT NULL);

CREATE TABLE IF NOT EXISTS connectors (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS assets (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), source_id text GENERATED ALWAYS AS (data->>'source_id') STORED, connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED, PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,connector_id,source_id), FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id));
CREATE TABLE IF NOT EXISTS services (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS alerts (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED,
 connector_id uuid GENERATED ALWAYS AS ((data->>'connector_id')::uuid) STORED,
 condition_key text GENERATED ALWAYS AS (data->>'condition_key') STORED,
 occurrence_id text GENERATED ALWAYS AS (data->>'occurrence_id') STORED,
 PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id), FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id), UNIQUE(workspace_id,connector_id,condition_key,occurrence_id)
);
CREATE TABLE IF NOT EXISTS incidents (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), alert_id uuid GENERATED ALWAYS AS ((data->>'alert_id')::uuid) STORED, PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,alert_id) REFERENCES alerts(workspace_id,id));
CREATE TABLE IF NOT EXISTS maintenance (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED, PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id));
CREATE TABLE IF NOT EXISTS runbooks (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS handovers (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS notifications (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS policies (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id));

CREATE TABLE IF NOT EXISTS event_receipts (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, connector_id uuid NOT NULL, source_event_id text NOT NULL, payload_hash text NOT NULL, event jsonb NOT NULL, status text NOT NULL, reason text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,connector_id,source_event_id), FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id));
CREATE TABLE IF NOT EXISTS jobs (workspace_id uuid NOT NULL, id uuid NOT NULL, receipt_id uuid NOT NULL, state text NOT NULL DEFAULT 'pending', owner text NOT NULL DEFAULT '', generation bigint NOT NULL DEFAULT 0, lease_until timestamptz, due_at timestamptz NOT NULL DEFAULT now(), attempts integer NOT NULL DEFAULT 0, PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,receipt_id) REFERENCES event_receipts(workspace_id,id));
CREATE TABLE IF NOT EXISTS job_ready_metadata (workspace_id uuid NOT NULL REFERENCES workspaces(id), job_id uuid NOT NULL, due_at timestamptz NOT NULL, PRIMARY KEY(workspace_id,job_id));
CREATE INDEX IF NOT EXISTS jobs_due ON job_ready_metadata(due_at,workspace_id);
CREATE TABLE IF NOT EXISTS audit_records (workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, actor text NOT NULL, action text NOT NULL, resource_id text NOT NULL, data jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS ui_cursors (workspace_id uuid PRIMARY KEY REFERENCES workspaces(id), cursor bigint NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS ui_changes (workspace_id uuid NOT NULL, cursor bigint NOT NULL, kind text NOT NULL, resource_id text NOT NULL, site text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,cursor), FOREIGN KEY(workspace_id) REFERENCES workspaces(id));
CREATE TABLE IF NOT EXISTS incident_updates (workspace_id uuid NOT NULL, id uuid NOT NULL, incident_id uuid NOT NULL, author text NOT NULL, audience text NOT NULL CHECK(audience IN ('operational','restricted')), body text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,incident_id) REFERENCES incidents(workspace_id,id));
CREATE TABLE IF NOT EXISTS mutations (workspace_id uuid NOT NULL REFERENCES workspaces(id), actor uuid NOT NULL REFERENCES users(id), operation text NOT NULL, mutation_key text NOT NULL, payload_hash text NOT NULL, response jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,actor,operation,mutation_key));

DO $migration$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['assets','services','connectors','alerts','incidents','maintenance','runbooks','handovers','notifications','policies','event_receipts','jobs','audit_records','ui_cursors','ui_changes','incident_updates','mutations'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE tablename=t AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING (workspace_id = NULLIF(current_setting(''app.workspace_id'', true), '''')::uuid) WITH CHECK (workspace_id = NULLIF(current_setting(''app.workspace_id'', true), '''')::uuid)', t);
  END IF;
 END LOOP;
END $migration$;
INSERT INTO schema_migrations(version) VALUES(1) ON CONFLICT DO NOTHING;
