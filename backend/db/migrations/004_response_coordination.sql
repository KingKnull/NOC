CREATE TABLE IF NOT EXISTS oncall_schedules (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL, data jsonb NOT NULL,
 version bigint NOT NULL CHECK(version>0),
 primary_user_id uuid GENERATED ALWAYS AS ((data->>'primary_id')::uuid) STORED,
 secondary_user_id uuid GENERATED ALWAYS AS ((data->>'secondary_id')::uuid) STORED,
 PRIMARY KEY(workspace_id,id),
 FOREIGN KEY(primary_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id),
 FOREIGN KEY(secondary_user_id,workspace_id) REFERENCES memberships(user_id,workspace_id),
 CHECK(primary_user_id IS NOT NULL AND secondary_user_id IS NOT NULL AND primary_user_id<>secondary_user_id)
);
CREATE TABLE IF NOT EXISTS notification_routes (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0), PRIMARY KEY(workspace_id,id)
);
CREATE TABLE IF NOT EXISTS gateway_callbacks (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), gateway text NOT NULL CHECK(gateway IN ('primary','fallback')),
 callback_id text NOT NULL CHECK(length(callback_id) BETWEEN 1 AND 128), payload_hash text NOT NULL, response jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,gateway,callback_id)
);
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS root_id uuid GENERATED ALWAYS AS ((data->>'root_id')::uuid) STORED;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS stage smallint GENERATED ALWAYS AS ((data->>'stage')::smallint) STORED;
DO $constraints$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='notification_root_stage_unique') THEN
  ALTER TABLE notifications ADD CONSTRAINT notification_root_stage_unique UNIQUE(workspace_id,root_id,stage);
  ALTER TABLE notifications ADD CONSTRAINT notification_root_workspace_fk FOREIGN KEY(workspace_id,root_id) REFERENCES notifications(workspace_id,id);
 END IF;
END $constraints$;
UPDATE notifications SET data=data||jsonb_build_object('root_id',id::text,'stage',0,'channel','primary',
 'ack_deadline_at',(data->>'created_at')::timestamptz+interval '5 minutes',
 'fallback_due_at',(data->>'created_at')::timestamptz+interval '10 minutes',
 'version',version+1),version=version+1 WHERE data->>'root_id' IS NULL;
DO $constraints$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='notification_root_stage_valid') THEN
  ALTER TABLE notifications ADD CONSTRAINT notification_root_stage_valid CHECK(
   root_id IS NOT NULL AND stage IS NOT NULL AND stage BETWEEN 0 AND 2 AND
   ((stage=0 AND root_id=id) OR (stage>0 AND root_id<>id)));
 END IF;
END $constraints$;
DO $migration$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['oncall_schedules','notification_routes','gateway_callbacks'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE tablename=t AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',t);
  END IF;
 END LOOP;
END $migration$;
CREATE INDEX IF NOT EXISTS oncall_scope ON oncall_schedules(workspace_id,(data->>'site'),(data->>'state'));
CREATE INDEX IF NOT EXISTS route_scope ON notification_routes(workspace_id,(data->>'site'),(data->>'state'));
CREATE INDEX IF NOT EXISTS notification_root ON notifications(workspace_id,(data->>'root_id'),(data->>'stage'));
INSERT INTO schema_migrations(version) VALUES(4) ON CONFLICT DO NOTHING;
