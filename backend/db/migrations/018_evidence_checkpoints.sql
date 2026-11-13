DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=18) THEN
  CREATE TABLE installation_identity (singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),id uuid NOT NULL UNIQUE,created_at timestamptz NOT NULL DEFAULT now());
  INSERT INTO installation_identity(id) VALUES(gen_random_uuid());
  CREATE TABLE evidence_checkpoints (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),
   source_cursor bigint NOT NULL CHECK(source_cursor>=0),captured_at timestamptz NOT NULL,data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),CHECK(data->>'kind' IS NOT NULL AND data->>'kind'='noc.retention-source'),
   CHECK(data->'payload'->>'capture_id' IS NOT NULL AND data->'payload'->>'capture_id'=id::text),CHECK(data->>'payload_sha256' IS NOT NULL AND data->>'payload_sha256'=payload_hash),
   CHECK(data->'payload'->'workspace'->>'id' IS NOT NULL AND data->'payload'->'workspace'->>'id'=workspace_id::text)
  );
  CREATE INDEX evidence_checkpoint_history ON evidence_checkpoints(workspace_id,captured_at DESC,id);
  ALTER TABLE evidence_checkpoints ENABLE ROW LEVEL SECURITY;
  ALTER TABLE evidence_checkpoints FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON evidence_checkpoints USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(18);
 END IF;
END $migration$;

-- Serialize the source with workspace lifecycle/enrollment and domain commits.
-- API supplies an authenticated current whole-workspace administrator.
CREATE OR REPLACE FUNCTION lock_evidence_capture(target uuid,actor_id uuid) RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
BEGIN
 IF target IS NULL OR actor_id IS NULL OR NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN RETURN false;END IF;
 PERFORM id FROM public.workspaces WHERE id=target FOR UPDATE;
 IF NOT FOUND THEN RETURN false;END IF;
 PERFORM u.id FROM public.users u JOIN public.memberships m ON u.id=m.user_id WHERE u.id=actor_id AND u.active AND m.workspace_id=target AND m.role='admin' AND m.sites='[]'::jsonb FOR SHARE OF u,m;
 IF NOT FOUND THEN RETURN false;END IF;
 PERFORM u.id FROM public.users u JOIN public.memberships m ON u.id=m.user_id WHERE m.workspace_id=target ORDER BY u.id FOR SHARE OF u,m;
 RETURN true;
END $body$;
REVOKE ALL ON FUNCTION lock_evidence_capture(uuid,uuid) FROM PUBLIC;
