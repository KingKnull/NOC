DO $migration$ DECLARE t text; BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=14) THEN
  UPDATE services SET data=data||jsonb_build_object('record_type','service','version',version+1),version=version+1 WHERE data->>'record_type' IS DISTINCT FROM 'service';
  ALTER TABLE services ADD COLUMN catalog_business_owner_id uuid GENERATED ALWAYS AS (NULLIF(data->'service_catalog'->'definition'->>'business_owner_id','')::uuid) STORED;
  ALTER TABLE services ADD COLUMN catalog_technical_owner_id uuid GENERATED ALWAYS AS (NULLIF(data->'service_catalog'->'definition'->>'technical_owner_id','')::uuid) STORED;
  ALTER TABLE services ADD COLUMN candidate_business_owner_id uuid GENERATED ALWAYS AS (NULLIF(data->'catalog_candidate'->'definition'->>'business_owner_id','')::uuid) STORED;
  ALTER TABLE services ADD COLUMN candidate_technical_owner_id uuid GENERATED ALWAYS AS (NULLIF(data->'catalog_candidate'->'definition'->>'technical_owner_id','')::uuid) STORED;
  ALTER TABLE services ADD CONSTRAINT service_catalog_business_membership FOREIGN KEY(catalog_business_owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE services ADD CONSTRAINT service_catalog_technical_membership FOREIGN KEY(catalog_technical_owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE services ADD CONSTRAINT service_candidate_business_membership FOREIGN KEY(candidate_business_owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  ALTER TABLE services ADD CONSTRAINT service_candidate_technical_membership FOREIGN KEY(candidate_technical_owner_id,workspace_id) REFERENCES memberships(user_id,workspace_id);
  CREATE TABLE asset_service_links (
   workspace_id uuid NOT NULL,id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),PRIMARY KEY(workspace_id,id),
   asset_id uuid GENERATED ALWAYS AS ((data->>'asset_id')::uuid) STORED,
   service_id uuid GENERATED ALWAYS AS ((data->>'service_id')::uuid) STORED,
   FOREIGN KEY(workspace_id,asset_id) REFERENCES assets(workspace_id,id),
   FOREIGN KEY(workspace_id,service_id) REFERENCES services(workspace_id,id),
   CHECK(coalesce(data->>'record_type'='asset_service_link' AND asset_id IS NOT NULL AND service_id IS NOT NULL AND data->>'state' IN ('proposed','approved','retired'),false))
  );
  CREATE UNIQUE INDEX asset_service_live_pair ON asset_service_links(workspace_id,asset_id,service_id) WHERE data->>'state' IN ('proposed','approved');
  CREATE INDEX asset_services_page ON asset_service_links(workspace_id,asset_id,id);
  CREATE INDEX service_components_page ON asset_service_links(workspace_id,service_id,id);
  CREATE TABLE service_catalog_entries (
   workspace_id uuid NOT NULL,id uuid NOT NULL,service_id uuid NOT NULL,service_version bigint NOT NULL CHECK(service_version>0),data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,service_id,service_version),
   FOREIGN KEY(workspace_id,service_id) REFERENCES services(workspace_id,id),
   CHECK(data->>'kind' IS NOT NULL AND data->>'kind' IN ('proposed','approved','retired'))
  );
  CREATE INDEX service_catalog_history ON service_catalog_entries(workspace_id,service_id,service_version DESC);
  ALTER TABLE incidents ADD COLUMN assessed_service_id uuid GENERATED ALWAYS AS (NULLIF(data->'priority_assessment'->>'service_id','')::uuid) STORED;
  ALTER TABLE incidents ADD CONSTRAINT incident_assessed_service_workspace FOREIGN KEY(workspace_id,assessed_service_id) REFERENCES services(workspace_id,id);
  FOREACH t IN ARRAY ARRAY['asset_service_links','service_catalog_entries'] LOOP
   EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
   EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK (workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',t);
  END LOOP;
  INSERT INTO schema_migrations(version) VALUES(14);
 END IF;
END $migration$;
CREATE OR REPLACE FUNCTION protect_asset_service_link() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF (NEW.data-'state'-'approved_by'-'approved_at'-'retired_by'-'retired_at'-'retirement_reason'-'version'-'updated_at') IS DISTINCT FROM
  (OLD.data-'state'-'approved_by'-'approved_at'-'retired_by'-'retired_at'-'retirement_reason'-'version'-'updated_at') THEN
  RAISE EXCEPTION 'service relationship identity and provenance are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS immutable_service_relationship ON asset_service_links;
CREATE TRIGGER immutable_service_relationship BEFORE UPDATE ON asset_service_links FOR EACH ROW EXECUTE FUNCTION protect_asset_service_link();
CREATE OR REPLACE FUNCTION protect_service_catalog_snapshot() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.data->'service_catalog' IS NOT NULL OR NEW.data->'catalog_candidate' IS NOT NULL THEN
   RAISE EXCEPTION 'create a service before proposing its catalogue' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
 END IF;
 IF NEW.data->'service_catalog' IS DISTINCT FROM OLD.data->'service_catalog' AND NOT EXISTS(
  SELECT 1 FROM service_catalog_entries e WHERE e.workspace_id=NEW.workspace_id AND e.service_id=NEW.id AND e.service_version=NEW.version
   AND e.data->>'kind' IN ('approved','retired') AND e.data->'catalog'=NEW.data->'service_catalog') THEN
  RAISE EXCEPTION 'service catalogue activation requires retained governance evidence' USING ERRCODE='23514';
 END IF;
 IF NEW.data->'catalog_candidate' IS DISTINCT FROM OLD.data->'catalog_candidate' AND NEW.data->'catalog_candidate' IS NOT NULL AND NOT EXISTS(
  SELECT 1 FROM service_catalog_entries e WHERE e.workspace_id=NEW.workspace_id AND e.service_id=NEW.id AND e.service_version=NEW.version
   AND e.data->>'kind'='proposed' AND e.data->'catalog'=NEW.data->'catalog_candidate') THEN
  RAISE EXCEPTION 'service catalogue proposal requires retained governance evidence' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS protected_service_catalog ON services;
CREATE TRIGGER protected_service_catalog BEFORE INSERT OR UPDATE ON services FOR EACH ROW EXECUTE FUNCTION protect_service_catalog_snapshot();
