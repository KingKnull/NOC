ALTER TABLE incidents ADD COLUMN IF NOT EXISTS commander_user_id uuid GENERATED ALWAYS AS ((data->'major'->>'commander_id')::uuid) STORED;
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS communications_user_id uuid GENERATED ALWAYS AS ((data->'major'->>'communications_lead_id')::uuid) STORED;
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS review_user_id uuid GENERATED ALWAYS AS ((data->'major'->>'review_owner_id')::uuid) STORED;
DO $constraints$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='incident_command_memberships') THEN
  ALTER TABLE incidents ADD CONSTRAINT incident_command_memberships FOREIGN KEY(commander_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE incidents ADD CONSTRAINT incident_communications_memberships FOREIGN KEY(communications_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE incidents ADD CONSTRAINT incident_review_memberships FOREIGN KEY(review_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE incidents ADD CONSTRAINT incident_command_roles_distinct CHECK(commander_user_id IS NULL OR communications_user_id IS NULL OR commander_user_id<>communications_user_id);
 END IF;
END $constraints$;
CREATE TABLE IF NOT EXISTS incident_workstreams (
 workspace_id uuid NOT NULL, id uuid NOT NULL, incident_id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 lead_user_id uuid GENERATED ALWAYS AS ((data->>'lead_id')::uuid) STORED,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(workspace_id,incident_id) REFERENCES incidents(workspace_id,id),
 FOREIGN KEY(lead_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id),
 CHECK(lead_user_id IS NOT NULL),CHECK(data->>'incident_id' IS NOT NULL AND data->>'incident_id'=incident_id::text),
 CHECK(data->>'kind' IS NOT NULL AND data->>'kind' IN ('technical','corrective','review')),
 CHECK(data->>'state' IS NOT NULL AND data->>'state' IN ('active','done','cancelled'))
);
CREATE INDEX IF NOT EXISTS incident_workstreams_incident ON incident_workstreams(workspace_id,incident_id,id);
CREATE TABLE IF NOT EXISTS incident_coordination_entries (
 workspace_id uuid NOT NULL, id uuid NOT NULL, incident_id uuid NOT NULL, incident_version bigint NOT NULL CHECK(incident_version>0),
 actor_id uuid NOT NULL REFERENCES users(id), data jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,incident_id,incident_version),
 FOREIGN KEY(workspace_id,incident_id) REFERENCES incidents(workspace_id,id),
 CHECK(data->>'audience' IS NOT NULL AND data->>'audience' IN ('operational','restricted'))
);
CREATE INDEX IF NOT EXISTS incident_coordination_history ON incident_coordination_entries(workspace_id,incident_id,incident_version DESC);
DO $migration$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['incident_workstreams','incident_coordination_entries'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE tablename=t AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',t);
  END IF;
 END LOOP;
END $migration$;
CREATE OR REPLACE FUNCTION guard_workspace_coordination_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 IF NEW.state='archived' AND OLD.state<>'archived' AND (
  EXISTS(SELECT 1 FROM public.incidents WHERE workspace_id=NEW.id AND (data->'major'->>'active'='true' OR data->'major'->>'review_state'='scheduled')) OR
  EXISTS(SELECT 1 FROM public.incident_workstreams WHERE workspace_id=NEW.id AND data->>'state'='active')) THEN
  RAISE EXCEPTION 'complete major-incident command, reviews and workstreams before archival' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS workspace_coordination_archive ON workspaces;
CREATE TRIGGER workspace_coordination_archive BEFORE UPDATE OF state ON workspaces FOR EACH ROW EXECUTE FUNCTION guard_workspace_coordination_archive();
INSERT INTO schema_migrations(version) VALUES(7) ON CONFLICT DO NOTHING;
