-- Workspace view definitions are preferences, never cached operational data.
CREATE TABLE IF NOT EXISTS shared_views (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version BETWEEN 1 AND 200),
 owner_id uuid GENERATED ALWAYS AS ((data->>'owner_id')::uuid) STORED NOT NULL,
 PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id,owner_id) REFERENCES memberships(workspace_id,user_id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'state' IN ('active','retired') AND data->>'schema_version'='1'),
 CHECK(data ?& ARRAY['id','version','workspace_id','owner_id','name','site','state','schema_version','definition']),
 CHECK(data->>'workspace_id'=workspace_id::text AND jsonb_typeof(data->'name')='string' AND length(btrim(data->>'name')) BETWEEN 1 AND 80),
 CHECK(jsonb_typeof(data->'site')='string' AND octet_length(data->>'site')<=256 AND jsonb_typeof(data->'definition')='object'),
 CHECK(octet_length(data::text)<=16384)
);
CREATE INDEX IF NOT EXISTS shared_views_scope ON shared_views(workspace_id,(data->>'site'),(data->>'state'),id);
CREATE UNIQUE INDEX IF NOT EXISTS shared_views_name ON shared_views(workspace_id,(data->>'site'),(lower(data->>'name')));
CREATE TABLE IF NOT EXISTS shared_view_versions (
 workspace_id uuid NOT NULL, view_id uuid NOT NULL, version bigint NOT NULL CHECK(version BETWEEN 1 AND 200),
 data jsonb NOT NULL, recorded_at timestamptz NOT NULL,
 PRIMARY KEY(workspace_id,view_id,version), FOREIGN KEY(workspace_id,view_id) REFERENCES shared_views(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND (data->>'version')::bigint=version AND data->>'id'=view_id::text),
 CHECK(data ?& ARRAY['id','version','workspace_id','owner_id','name','site','state','schema_version','definition']),
 CHECK(data->>'workspace_id'=workspace_id::text AND jsonb_typeof(data->'site')='string' AND jsonb_typeof(data->'definition')='object'),
 CHECK(octet_length(data::text)<=16384)
);
ALTER TABLE shared_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared_views FORCE ROW LEVEL SECURITY;
ALTER TABLE shared_view_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared_view_versions FORCE ROW LEVEL SECURITY;
DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['shared_views','shared_view_versions'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;

CREATE OR REPLACE FUNCTION fence_shared_view_writes() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP='DELETE' OR (TG_TABLE_NAME='shared_view_versions' AND TG_OP='UPDATE') THEN
  RAISE EXCEPTION 'shared view history is retained' USING ERRCODE='42501';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'workspace operations are paused' USING ERRCODE='42501';
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_shared_view_writes() FROM PUBLIC;
CREATE OR REPLACE FUNCTION lock_shared_view_member(target uuid,person uuid,retained boolean)
 RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
DECLARE result jsonb; workspace_state text;
BEGIN
 IF target IS NULL OR person IS NULL OR NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN RETURN NULL; END IF;
 PERFORM public.require_normal_installation();
 SELECT state INTO workspace_state FROM public.workspaces WHERE id=target FOR SHARE;
 IF NOT FOUND THEN RETURN NULL; END IF;
 SELECT jsonb_build_object('id',u.id,'name',u.name,'role',m.role,'sites',m.sites,'state',workspace_state) INTO result
 FROM public.users u JOIN public.memberships m ON m.user_id=u.id
 WHERE u.id=person AND u.active AND m.workspace_id=target AND m.active
  AND (workspace_state='active' OR (retained AND m.role IN ('admin','lead','auditor')))
 FOR SHARE OF u,m;
 RETURN result;
END $body$;
REVOKE ALL ON FUNCTION lock_shared_view_member(uuid,uuid,boolean) FROM PUBLIC;
DROP TRIGGER IF EXISTS shared_view_write_fence ON shared_views;
CREATE TRIGGER shared_view_write_fence BEFORE INSERT OR UPDATE OR DELETE ON shared_views FOR EACH ROW EXECUTE FUNCTION fence_shared_view_writes();
DROP TRIGGER IF EXISTS shared_view_history_fence ON shared_view_versions;
CREATE TRIGGER shared_view_history_fence BEFORE INSERT OR UPDATE OR DELETE ON shared_view_versions FOR EACH ROW EXECUTE FUNCTION fence_shared_view_writes();

INSERT INTO schema_migrations(version) VALUES(22) ON CONFLICT DO NOTHING;
-- Match the central schema contract without altering historical migrations.
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>22','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>22','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
