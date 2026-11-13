ALTER TABLE policies ADD COLUMN IF NOT EXISTS connector_id uuid GENERATED ALWAYS AS ((data->'definition'->>'connector_id')::uuid) STORED;
ALTER TABLE policies ADD COLUMN IF NOT EXISTS base_policy_id uuid GENERATED ALWAYS AS (NULLIF(data->>'base_policy_id','')::uuid) STORED;
ALTER TABLE policies ADD COLUMN IF NOT EXISTS family_id uuid GENERATED ALWAYS AS ((data->>'policy_family_id')::uuid) STORED;
ALTER TABLE policies ADD COLUMN IF NOT EXISTS revision bigint GENERATED ALWAYS AS ((data->>'policy_revision')::bigint) STORED;
DO $constraints$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='policy_connector_workspace_fk') THEN
  ALTER TABLE policies ADD CONSTRAINT policy_connector_workspace_fk FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id);
  ALTER TABLE policies ADD CONSTRAINT policy_base_workspace_fk FOREIGN KEY(workspace_id,base_policy_id) REFERENCES policies(workspace_id,id);
  ALTER TABLE policies ADD CONSTRAINT policy_family_workspace_fk FOREIGN KEY(workspace_id,family_id) REFERENCES policies(workspace_id,id);
  ALTER TABLE policies ADD CONSTRAINT policy_family_revision_unique UNIQUE(workspace_id,family_id,revision);
  ALTER TABLE policies ADD CONSTRAINT classification_definition_valid CHECK(
   NOT(data ? 'definition_hash') OR coalesce(
    connector_id IS NOT NULL AND family_id IS NOT NULL AND revision>0 AND
    length(data->>'definition_hash')=64 AND
    length(data->'definition'->>'condition_key') BETWEEN 1 AND 1024 AND
    data->'definition'->>'severity' IN ('info','warning','major','critical'),false));
 END IF;
END $constraints$;
CREATE OR REPLACE FUNCTION protect_policy_definition() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF OLD.data ? 'definition_hash' AND (
  (NEW.data->'definition') IS DISTINCT FROM (OLD.data->'definition') OR
  (NEW.data->'definition_hash') IS DISTINCT FROM (OLD.data->'definition_hash') OR
  (NEW.data->'policy_family_id') IS DISTINCT FROM (OLD.data->'policy_family_id') OR
  (NEW.data->'policy_revision') IS DISTINCT FROM (OLD.data->'policy_revision') OR
  (NEW.data->'base_policy_id') IS DISTINCT FROM (OLD.data->'base_policy_id') OR
  (NEW.data->'site') IS DISTINCT FROM (OLD.data->'site') OR
  (NEW.data->'severity') IS DISTINCT FROM (OLD.data->'severity') OR
  (NEW.data->'connector_id') IS DISTINCT FROM (OLD.data->'connector_id') OR
  (NEW.data->'condition_key') IS DISTINCT FROM (OLD.data->'condition_key') OR
  (NEW.data->'starts_at') IS DISTINCT FROM (OLD.data->'starts_at') OR
  (NEW.data->'ends_at') IS DISTINCT FROM (OLD.data->'ends_at')) THEN
  RAISE EXCEPTION 'classification policy definitions are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS immutable_policy_definition ON policies;
CREATE TRIGGER immutable_policy_definition BEFORE UPDATE ON policies FOR EACH ROW EXECUTE FUNCTION protect_policy_definition();
CREATE INDEX IF NOT EXISTS classification_scope ON policies(workspace_id,(data->>'state'),(data->'definition'->>'connector_id'),(data->'definition'->>'condition_key'));
INSERT INTO schema_migrations(version) VALUES(5) ON CONFLICT DO NOTHING;
