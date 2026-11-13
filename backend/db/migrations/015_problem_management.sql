DO $migration$ DECLARE t text; BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=15) THEN
  CREATE TABLE problems (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),PRIMARY KEY(workspace_id,id),
   owner_id uuid GENERATED ALWAYS AS ((data->>'owner_id')::uuid) STORED,
   service_id uuid GENERATED ALWAYS AS (NULLIF(data->>'service_id','')::uuid) STORED,
   FOREIGN KEY(owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id),
   FOREIGN KEY(workspace_id,service_id) REFERENCES services(workspace_id,id),
   CHECK(coalesce(data->>'state' IN ('open','investigating','mitigating','verification','closed') AND owner_id IS NOT NULL
    AND (data->>'id')::uuid=id AND (data->>'version')::bigint=version,false))
  );
  CREATE INDEX problem_scope_status ON problems(workspace_id,(data->>'site'),(data->>'state'));
  CREATE INDEX problem_known_errors ON problems(workspace_id,(data->>'known_error'),id);
  CREATE TABLE incident_links (
   workspace_id uuid NOT NULL,id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),PRIMARY KEY(workspace_id,id),
   incident_id uuid GENERATED ALWAYS AS ((data->>'incident_id')::uuid) STORED,
   alert_id uuid GENERATED ALWAYS AS (CASE WHEN data->>'link_kind'='alert' THEN (data->>'target_id')::uuid END) STORED,
   related_incident_id uuid GENERATED ALWAYS AS (CASE WHEN data->>'link_kind'='incident' THEN (data->>'target_id')::uuid END) STORED,
   problem_id uuid GENERATED ALWAYS AS (CASE WHEN data->>'link_kind'='problem' THEN (data->>'target_id')::uuid END) STORED,
   target_key text GENERATED ALWAYS AS (CASE WHEN data->>'link_kind'='incident' THEN
     'incident:'||LEAST(data->>'incident_id',data->>'target_id')||':'||GREATEST(data->>'incident_id',data->>'target_id')
    WHEN data->>'link_kind' IN ('change','carrier') THEN (data->>'link_kind')||':'||(data->>'incident_id')||':'||(data->>'system_ref')||':'||(data->>'record_ref')
    ELSE (data->>'link_kind')||':'||(data->>'incident_id')||':'||(data->>'target_id') END) STORED,
   FOREIGN KEY(workspace_id,incident_id) REFERENCES incidents(workspace_id,id),
   FOREIGN KEY(workspace_id,alert_id) REFERENCES alerts(workspace_id,id),
   FOREIGN KEY(workspace_id,related_incident_id) REFERENCES incidents(workspace_id,id),
   FOREIGN KEY(workspace_id,problem_id) REFERENCES problems(workspace_id,id),
   CHECK(coalesce(data->>'link_kind' IN ('alert','incident','problem','change','carrier') AND data->>'state' IN ('active','retired')
    AND data->>'audience' IN ('operational','restricted') AND incident_id IS NOT NULL AND target_key IS NOT NULL
    AND (data->>'id')::uuid=id AND (data->>'version')::bigint=version,false)),
   CHECK(related_incident_id IS NULL OR related_incident_id<>incident_id),
   CHECK(CASE WHEN data->>'link_kind' IN ('change','carrier') THEN coalesce(length(data->>'system_ref') BETWEEN 1 AND 256 AND length(data->>'record_ref') BETWEEN 1 AND 256,false) AND NOT data ? 'target_id'
    ELSE coalesce(length(data->>'target_id')>0,false) AND NOT data ? 'system_ref' AND NOT data ? 'record_ref' END)
  );
  CREATE UNIQUE INDEX incident_live_link ON incident_links(workspace_id,target_key) WHERE data->>'state'='active';
  CREATE INDEX incident_links_parent ON incident_links(workspace_id,incident_id,id);
  CREATE INDEX incident_links_related ON incident_links(workspace_id,related_incident_id,id) WHERE related_incident_id IS NOT NULL;
  CREATE INDEX problem_incidents ON incident_links(workspace_id,problem_id,id) WHERE problem_id IS NOT NULL;
  CREATE TABLE problem_tasks (
   workspace_id uuid NOT NULL,id uuid NOT NULL,problem_id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),PRIMARY KEY(workspace_id,id),
   owner_id uuid GENERATED ALWAYS AS ((data->>'owner_id')::uuid) STORED,
   FOREIGN KEY(workspace_id,problem_id) REFERENCES problems(workspace_id,id),
   FOREIGN KEY(owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id),
   CHECK(coalesce(data->>'kind' IN ('corrective','preventive') AND data->>'state' IN ('active','done','cancelled') AND data->>'audience' IN ('operational','restricted') AND owner_id IS NOT NULL
    AND (data->>'id')::uuid=id AND (data->>'problem_id')::uuid=problem_id AND (data->>'version')::bigint=version,false))
  );
  CREATE INDEX problem_tasks_parent ON problem_tasks(workspace_id,problem_id,id);
  CREATE TABLE problem_entries (
   workspace_id uuid NOT NULL,id uuid NOT NULL,problem_id uuid NOT NULL,problem_version bigint NOT NULL CHECK(problem_version>0),data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,problem_id,problem_version),
   FOREIGN KEY(workspace_id,problem_id) REFERENCES problems(workspace_id,id),
   CHECK(coalesce(data->>'audience' IN ('operational','restricted'),false))
  );
  CREATE INDEX problem_history ON problem_entries(workspace_id,problem_id,problem_version DESC);
  FOREACH t IN ARRAY ARRAY['problems','incident_links','problem_tasks','problem_entries'] LOOP
   EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
   EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',t);
  END LOOP;
  INSERT INTO schema_migrations(version) VALUES(15);
 END IF;
END $migration$;
CREATE OR REPLACE FUNCTION protect_incident_link() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF OLD.data->>'state'='retired' OR NEW.data->>'state'<>'retired' OR NEW.version<>OLD.version+1 OR NEW.id<>OLD.id OR NEW.workspace_id<>OLD.workspace_id OR
 (NEW.data-'state'-'retired_by'-'retired_at'-'retirement_reason'-'version'-'updated_at') IS DISTINCT FROM
 (OLD.data-'state'-'retired_by'-'retired_at'-'retirement_reason'-'version'-'updated_at') THEN
  RAISE EXCEPTION 'incident link identity and provenance are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS immutable_incident_link ON incident_links;
CREATE TRIGGER immutable_incident_link BEFORE UPDATE ON incident_links FOR EACH ROW EXECUTE FUNCTION protect_incident_link();
CREATE OR REPLACE FUNCTION guard_workspace_problem_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 IF NEW.state='archived' AND OLD.state<>'archived' AND (
  EXISTS(SELECT 1 FROM public.problems WHERE workspace_id=NEW.id AND data->>'state'<>'closed') OR
  EXISTS(SELECT 1 FROM public.problem_tasks WHERE workspace_id=NEW.id AND data->>'state'='active')) THEN
  RAISE EXCEPTION 'complete problem investigations and corrective commitments before archival' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS workspace_problem_archive ON workspaces;
CREATE TRIGGER workspace_problem_archive BEFORE UPDATE OF state ON workspaces FOR EACH ROW EXECUTE FUNCTION guard_workspace_problem_archive();
