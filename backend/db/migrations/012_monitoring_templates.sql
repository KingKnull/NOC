DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=12) THEN
  CREATE TABLE monitoring_templates (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,
   version bigint NOT NULL CHECK(version>0),PRIMARY KEY(workspace_id,id),
   family_id uuid GENERATED ALWAYS AS ((data->>'template_family_id')::uuid) STORED,
   template_revision bigint GENERATED ALWAYS AS ((data->>'template_revision')::bigint) STORED,
   base_id uuid GENERATED ALWAYS AS (NULLIF(data->>'base_template_id','')::uuid) STORED,
   UNIQUE(workspace_id,family_id,template_revision),
   FOREIGN KEY(workspace_id,family_id) REFERENCES monitoring_templates(workspace_id,id),
   FOREIGN KEY(workspace_id,base_id) REFERENCES monitoring_templates(workspace_id,id),
   CHECK(coalesce(data->>'record_type'='monitoring_template' AND family_id IS NOT NULL AND template_revision>0 AND
    length(data->>'definition_hash')=64 AND jsonb_typeof(data->'definition'->'slots')='array' AND
    jsonb_array_length(data->'definition'->'slots') BETWEEN 1 AND 32,false))
  );
  ALTER TABLE monitoring_templates ENABLE ROW LEVEL SECURITY;
  ALTER TABLE monitoring_templates FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON monitoring_templates USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  CREATE INDEX monitoring_template_scope ON monitoring_templates(workspace_id,(data->>'site'),(data->>'state'));
  ALTER TABLE assets ADD COLUMN active_template_id uuid GENERATED ALWAYS AS (NULLIF(data->'monitoring_profile'->>'template_id','')::uuid) STORED;
  ALTER TABLE assets ADD COLUMN proposed_template_id uuid GENERATED ALWAYS AS (NULLIF(data->'monitoring_profile_candidate'->>'template_id','')::uuid) STORED;
  ALTER TABLE assets ADD CONSTRAINT asset_active_template_workspace_fk FOREIGN KEY(workspace_id,active_template_id) REFERENCES monitoring_templates(workspace_id,id);
  ALTER TABLE assets ADD CONSTRAINT asset_proposed_template_workspace_fk FOREIGN KEY(workspace_id,proposed_template_id) REFERENCES monitoring_templates(workspace_id,id);
  INSERT INTO schema_migrations(version) VALUES(12);
 END IF;
END $migration$;
CREATE OR REPLACE FUNCTION protect_monitoring_template() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF (NEW.data-'state'-'approved_by'-'approved_at'-'retired_by'-'retired_at'-'retirement_reason'-'updated_at'-'version')
  IS DISTINCT FROM (OLD.data-'state'-'approved_by'-'approved_at'-'retired_by'-'retired_at'-'retirement_reason'-'updated_at'-'version') THEN
  RAISE EXCEPTION 'monitoring template definitions and provenance are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS immutable_monitoring_template ON monitoring_templates;
CREATE TRIGGER immutable_monitoring_template BEFORE UPDATE ON monitoring_templates FOR EACH ROW EXECUTE FUNCTION protect_monitoring_template();
