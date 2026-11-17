-- Additive reported-neighbor evidence. Device inventory remains authoritative.
-- No discovery, device changes, cleanup or history deletion occurs here.
CREATE TABLE IF NOT EXISTS topology_neighbor_batches (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 connector_id uuid NOT NULL, observer_asset_id uuid NOT NULL, site text NOT NULL,
 profile_id uuid NOT NULL, profile_version bigint NOT NULL CHECK(profile_version>0),
 profile_hash text NOT NULL CHECK(profile_hash ~ '^[a-f0-9]{64}$'),
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),
 observed_at timestamptz NOT NULL, received_at timestamptz NOT NULL,
 complete boolean NOT NULL, item_count integer NOT NULL CHECK(item_count BETWEEN 0 AND 100),
 original jsonb NOT NULL, raw_payload text NOT NULL, receipt jsonb NOT NULL,
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,id,connector_id,observer_asset_id),
 FOREIGN KEY(workspace_id,connector_id) REFERENCES connectors(workspace_id,id),
 FOREIGN KEY(workspace_id,observer_asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id),
 CHECK(length(btrim(site)) BETWEEN 1 AND 128),
 CHECK(octet_length(raw_payload) BETWEEN 1 AND 262144),
 CHECK(payload_hash=encode(sha256(convert_to(raw_payload,'UTF8')),'hex')),
 CHECK(original=raw_payload::jsonb),
 CHECK(coalesce(jsonb_typeof(original)='object' AND original->>'schema_version'='1'
  AND original->>'batch_id'=id::text AND original->>'profile_hash'=profile_hash
  AND (original->>'observed_at')::timestamptz=observed_at
  AND jsonb_typeof(original->'complete')='boolean' AND (original->>'complete')::boolean=complete
  AND jsonb_typeof(original->'observations')='array' AND jsonb_array_length(original->'observations')=item_count,false)),
 CHECK(original-ARRAY['schema_version','batch_id','profile_hash','observed_at','complete','observations']='{}'::jsonb),
 CHECK(coalesce(jsonb_typeof(receipt)='object' AND receipt->>'batch_id'=id::text
  AND (receipt->>'received_at')::timestamptz=received_at AND (receipt->>'accepted_count')::integer=item_count
  AND receipt->>'profile_hash'=profile_hash AND receipt->>'payload_hash'=payload_hash,false)),
 CHECK(receipt-ARRAY['batch_id','received_at','accepted_count','profile_hash','payload_hash']='{}'::jsonb),
 CHECK(isfinite(observed_at) AND isfinite(received_at) AND observed_at<=received_at+interval '30 seconds')
);
CREATE INDEX IF NOT EXISTS topology_batches_source_history ON topology_neighbor_batches(workspace_id,connector_id,received_at DESC,id);
CREATE INDEX IF NOT EXISTS topology_batches_observer_history ON topology_neighbor_batches(workspace_id,observer_asset_id,received_at DESC,id);

-- Each immutable version is an exact projection of one retained batch item.
-- remote_asset_id is admission-time context only, never current graph authority.
CREATE TABLE IF NOT EXISTS topology_neighbor_links (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 connector_id uuid NOT NULL, observer_asset_id uuid NOT NULL, remote_asset_id uuid,
 site text NOT NULL, batch_id uuid NOT NULL, item_ordinal integer NOT NULL CHECK(item_ordinal BETWEEN 0 AND 99),
 profile_id uuid NOT NULL, profile_hash text NOT NULL CHECK(profile_hash ~ '^[a-f0-9]{64}$'),
 observed_at timestamptz NOT NULL, received_at timestamptz NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL DEFAULT 1 CHECK(version=1),
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,batch_id,item_ordinal),
 FOREIGN KEY(workspace_id,batch_id,connector_id,observer_asset_id) REFERENCES topology_neighbor_batches(workspace_id,id,connector_id,observer_asset_id),
 FOREIGN KEY(workspace_id,observer_asset_id,connector_id) REFERENCES assets(workspace_id,id,connector_id),
 FOREIGN KEY(workspace_id,remote_asset_id) REFERENCES assets(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND octet_length(data::text)<=16384)
);
CREATE INDEX IF NOT EXISTS topology_links_source_history ON topology_neighbor_links(workspace_id,connector_id,received_at DESC,id);
CREATE INDEX IF NOT EXISTS topology_links_observer_history ON topology_neighbor_links(workspace_id,observer_asset_id,received_at DESC,id);
CREATE INDEX IF NOT EXISTS topology_links_remote ON topology_neighbor_links(workspace_id,remote_asset_id,id) WHERE remote_asset_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS topology_links_latest_source_row ON topology_neighbor_links(workspace_id,profile_id,(data->>'source_row_id'),observed_at DESC,received_at DESC,id DESC);

CREATE TABLE IF NOT EXISTS topology_graph_generations (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 revision bigint NOT NULL CHECK(revision>0), as_of timestamptz NOT NULL,
 data jsonb NOT NULL, PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,revision),
 FOREIGN KEY(workspace_id,revision) REFERENCES ui_changes(workspace_id,cursor),
 CHECK(isfinite(as_of)),
 CHECK(coalesce(jsonb_typeof(data)='object' AND jsonb_typeof(data->'link_ids')='array' AND jsonb_array_length(data->'link_ids')<=1000,false)),
 CHECK(data-ARRAY['link_ids']='{}'::jsonb AND octet_length(data::text)<=65536)
);
CREATE INDEX IF NOT EXISTS topology_generations_revision_history ON topology_graph_generations(workspace_id,revision DESC,id);

DO $policies$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['topology_neighbor_batches','topology_neighbor_links','topology_graph_generations'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',table_name);
  IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='public' AND tablename=table_name AND policyname='workspace_boundary') THEN
   EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',table_name);
  END IF;
 END LOOP;
END $policies$;

CREATE OR REPLACE FUNCTION fence_topology_evidence() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE b public.topology_neighbor_batches%ROWTYPE; observation jsonb; identity jsonb; c jsonb; a jsonb; p jsonb; requester jsonb; reviewer jsonb; expected_ids uuid[]; supplied_ids uuid[];
BEGIN
 PERFORM public.require_normal_installation();
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'topology original and generation history is immutable' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'topology workspace operations are paused' USING ERRCODE='42501';END IF;
 -- Serialize quota checks and projection/original publication across runtime sessions.
 INSERT INTO public.ui_cursors(workspace_id,cursor) VALUES(NEW.workspace_id,0) ON CONFLICT DO NOTHING;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=NEW.workspace_id FOR UPDATE;
 IF TG_TABLE_NAME='topology_graph_generations' THEN
  IF (SELECT count(*) FROM public.topology_graph_generations WHERE workspace_id=NEW.workspace_id)>=10000 THEN
   RAISE EXCEPTION 'topology generation capacity reached; history is retained' USING ERRCODE='54000';END IF;
  IF NEW.revision IS DISTINCT FROM (SELECT max(cursor) FROM public.ui_changes WHERE workspace_id=NEW.workspace_id AND kind='topology') THEN
   RAISE EXCEPTION 'topology generation requires latest topology mutation revision' USING ERRCODE='23514';END IF;
  IF (SELECT count(DISTINCT value) FROM jsonb_array_elements(NEW.data->'link_ids'))<>jsonb_array_length(NEW.data->'link_ids')
   OR EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.data->'link_ids') WHERE jsonb_typeof(value)<>'string')
   OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(NEW.data->'link_ids') refs(id) LEFT JOIN public.topology_neighbor_links links ON links.workspace_id=NEW.workspace_id AND links.id=refs.id::uuid WHERE links.id IS NULL) THEN
   RAISE EXCEPTION 'topology generation cohort reference differs' USING ERRCODE='23514';END IF;
  SELECT coalesce(array_agg(id ORDER BY id),'{}'::uuid[]) INTO expected_ids FROM (
   SELECT DISTINCT ON (profile_id,data->>'source_row_id') id FROM public.topology_neighbor_links WHERE workspace_id=NEW.workspace_id
    ORDER BY profile_id,data->>'source_row_id',observed_at DESC,received_at DESC,id DESC
  ) latest;
  SELECT coalesce(array_agg(id::uuid ORDER BY id::uuid),'{}'::uuid[]) INTO supplied_ids FROM jsonb_array_elements_text(NEW.data->'link_ids') refs(id);
  IF supplied_ids IS DISTINCT FROM expected_ids THEN
   RAISE EXCEPTION 'topology generation must retain exact latest source-row cohort' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 SELECT data INTO c FROM public.connectors WHERE workspace_id=NEW.workspace_id AND id=NEW.connector_id FOR UPDATE;
 SELECT data INTO a FROM public.assets WHERE workspace_id=NEW.workspace_id AND id=NEW.observer_asset_id FOR UPDATE;
 IF c IS NULL OR c->>'state'='disabled' OR a IS NULL OR a->>'connector_id' IS DISTINCT FROM NEW.connector_id::text
  OR a->>'site' IS DISTINCT FROM NEW.site THEN
  RAISE EXCEPTION 'topology current source/observer identity differs' USING ERRCODE='42501';END IF;
 IF TG_TABLE_NAME='topology_neighbor_batches' THEN
  IF (SELECT count(*) FROM public.topology_neighbor_batches WHERE workspace_id=NEW.workspace_id AND connector_id=NEW.connector_id)>=500 THEN
   RAISE EXCEPTION 'topology batch capacity reached; originals are retained' USING ERRCODE='54000';END IF;
  IF NOT EXISTS(SELECT 1 FROM public.connector_credentials WHERE workspace_id=NEW.workspace_id AND connector_id=NEW.connector_id AND active FOR UPDATE) THEN
   RAISE EXCEPTION 'topology current credential is unavailable' USING ERRCODE='42501';END IF;
  SELECT value INTO p FROM jsonb_array_elements(coalesce(c->'topology_profiles','[]'::jsonb)) WHERE value->>'id'=NEW.profile_id::text;
  requester:=public.lock_response_member(NEW.workspace_id,(p->>'requested_by')::uuid);
  reviewer:=public.lock_response_member(NEW.workspace_id,(p->>'approved_by')::uuid);
  IF p IS NULL OR p->>'state'<>'approved' OR (p->>'version')::bigint<>NEW.profile_version OR p->>'profile_hash'<>NEW.profile_hash
   OR (p->>'connector_id',p->>'observer_asset_id',p->>'site') IS DISTINCT FROM (NEW.connector_id::text,NEW.observer_asset_id::text,NEW.site)
   OR p->>'requested_by'=p->>'approved_by'
   OR NOT coalesce(requester->>'role' IN ('engineer','lead','admin') AND (requester->'sites'='[]'::jsonb OR requester->'sites' ? NEW.site),false)
   OR NOT coalesce(reviewer->>'role' IN ('lead','admin') AND (reviewer->'sites'='[]'::jsonb OR reviewer->'sites' ? NEW.site),false) THEN
   RAISE EXCEPTION 'topology current approved profile differs' USING ERRCODE='42501';END IF;
  IF NEW.observed_at<NEW.received_at-make_interval(secs=>(p->>'max_observation_age_seconds')::integer) THEN
   RAISE EXCEPTION 'topology original observation exceeds approved age budget' USING ERRCODE='23514';END IF;
  FOR observation IN SELECT value FROM jsonb_array_elements(NEW.original->'observations') LOOP
   IF NOT coalesce(jsonb_typeof(observation)='object' AND observation->>'protocol' IN ('lldp','cdp')
    AND jsonb_typeof(observation->'source_row_id')='string' AND length(btrim(observation->>'source_row_id')) BETWEEN 1 AND 128,false)
    OR observation-ARRAY['source_row_id','protocol','local_chassis','local_port','remote_chassis','remote_port','ttl_seconds','age_seconds']<>'{}'::jsonb THEN
    RAISE EXCEPTION 'topology original observation shape differs' USING ERRCODE='23514';END IF;
   FOREACH identity IN ARRAY ARRAY[observation->'local_chassis',observation->'local_port',observation->'remote_chassis',observation->'remote_port'] LOOP
    IF NOT coalesce(jsonb_typeof(identity)='object' AND identity->>'kind' IN ('mac','network_address','local','interface_name','interface_alias','port_component','chassis_component')
     AND jsonb_typeof(identity->'value')='string' AND length(btrim(identity->>'value')) BETWEEN 1 AND 256 AND identity-ARRAY['kind','value']='{}'::jsonb,false) THEN
     RAISE EXCEPTION 'topology original typed identity differs' USING ERRCODE='23514';END IF;
    IF identity->>'kind'='mac' AND identity->>'value' !~ '^[a-f0-9]{2}(:[a-f0-9]{2}){5}$' THEN
     RAISE EXCEPTION 'topology MAC identity is not canonical' USING ERRCODE='23514';END IF;
   END LOOP;
   IF observation->'local_chassis'->>'kind' NOT IN ('mac','network_address','local','chassis_component')
    OR observation->'remote_chassis'->>'kind' NOT IN ('mac','network_address','local','chassis_component') THEN
    RAISE EXCEPTION 'topology chassis type differs' USING ERRCODE='23514';END IF;
   IF NOT (p->'protocols' ? (observation->>'protocol')) OR NOT (p->'local_chassis' @> jsonb_build_array(observation->'local_chassis')) THEN
    RAISE EXCEPTION 'topology original observer identity or protocol differs from approval' USING ERRCODE='23514';END IF;
   IF observation ? 'ttl_seconds' AND NOT coalesce(jsonb_typeof(observation->'ttl_seconds')='number' AND (observation->>'ttl_seconds')::integer BETWEEN 0 AND 604800,false)
    OR observation ? 'age_seconds' AND NOT coalesce(jsonb_typeof(observation->'age_seconds')='number' AND (observation->>'age_seconds')::integer BETWEEN 0 AND 604800,false) THEN
    RAISE EXCEPTION 'topology original freshness bounds differ' USING ERRCODE='23514';END IF;
  END LOOP;
  IF (SELECT count(DISTINCT value->>'source_row_id') FROM jsonb_array_elements(NEW.original->'observations'))<>NEW.item_count THEN
   RAISE EXCEPTION 'topology original source row identity is repeated' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO b FROM public.topology_neighbor_batches WHERE workspace_id=NEW.workspace_id AND id=NEW.batch_id;
  observation:=b.original->'observations'->NEW.item_ordinal;
  IF b.id IS NULL OR observation IS NULL OR (NEW.connector_id,NEW.observer_asset_id,NEW.site,NEW.profile_id,NEW.profile_hash,NEW.observed_at,NEW.received_at)
   IS DISTINCT FROM (b.connector_id,b.observer_asset_id,b.site,b.profile_id,b.profile_hash,b.observed_at,b.received_at)
   OR NEW.data IS DISTINCT FROM observation||jsonb_build_object('id',NEW.id,'connector_id',NEW.connector_id,'observer_asset_id',NEW.observer_asset_id,
    'profile_id',NEW.profile_id,'profile_hash',NEW.profile_hash,'batch_id',NEW.batch_id,'item_ordinal',NEW.item_ordinal,'site',NEW.site,
    'observed_at',b.original->>'observed_at','received_at',b.receipt->>'received_at','complete',b.complete) THEN
   RAISE EXCEPTION 'topology projection original item or provenance differs' USING ERRCODE='23514';END IF;
  IF (SELECT count(*) FROM public.topology_neighbor_links WHERE workspace_id=NEW.workspace_id AND connector_id=NEW.connector_id)>=50000 THEN
   RAISE EXCEPTION 'topology projection capacity reached; history is retained' USING ERRCODE='54000';END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_topology_evidence() FROM PUBLIC;
DO $triggers$ DECLARE table_name text; BEGIN
 FOREACH table_name IN ARRAY ARRAY['topology_neighbor_batches','topology_neighbor_links','topology_graph_generations'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS topology_evidence_write_fence ON %I',table_name);
  EXECUTE format('CREATE TRIGGER topology_evidence_write_fence BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION fence_topology_evidence()',table_name);
 END LOOP;
END $triggers$;

-- An accepted original cannot commit without every exact ordinal projection.
CREATE OR REPLACE FUNCTION require_topology_batch_commit() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
BEGIN
 IF (SELECT count(*) FROM public.topology_neighbor_links WHERE workspace_id=NEW.workspace_id AND batch_id=NEW.id)<>NEW.item_count THEN
  RAISE EXCEPTION 'topology accepted batch requires every original projection' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $body$;
REVOKE ALL ON FUNCTION require_topology_batch_commit() FROM PUBLIC;
DROP TRIGGER IF EXISTS topology_batch_projection_commit ON topology_neighbor_batches;
CREATE CONSTRAINT TRIGGER topology_batch_projection_commit AFTER INSERT ON topology_neighbor_batches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION require_topology_batch_commit();

-- Profiles live in the existing authoritative connector JSON. Preserve complete
-- definitions and governance history; generic connector edits cannot bypass it.
CREATE OR REPLACE FUNCTION protect_connector_topology_profiles() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE profiles jsonb; old_profiles jsonb; p jsonb; previous jsonb; entry jsonb; identity jsonb; observer jsonb; reviewer uuid; member jsonb; proposal boolean;
BEGIN
 IF TG_OP='UPDATE' AND NEW.data->'topology_profiles' IS NOT DISTINCT FROM OLD.data->'topology_profiles' THEN RETURN NEW;END IF;
 profiles:=coalesce(NEW.data->'topology_profiles','[]'::jsonb);
 old_profiles:='[]'::jsonb;
 IF TG_OP='UPDATE' THEN old_profiles:=coalesce(OLD.data->'topology_profiles','[]'::jsonb);END IF;
 IF profiles='[]'::jsonb AND old_profiles='[]'::jsonb THEN RETURN NEW;END IF;
 PERFORM public.require_normal_installation();
 IF NEW.data->>'state'='disabled' THEN
  RAISE EXCEPTION 'topology connector authority is disabled' USING ERRCODE='42501';END IF;
 IF jsonb_typeof(profiles)<>'array' OR jsonb_array_length(profiles)>50 OR jsonb_array_length(profiles)<jsonb_array_length(old_profiles) THEN
  RAISE EXCEPTION 'topology profiles are bounded retained history' USING ERRCODE='23514';END IF;
 INSERT INTO public.ui_cursors(workspace_id,cursor) VALUES(NEW.workspace_id,0) ON CONFLICT DO NOTHING;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=NEW.workspace_id FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=NEW.workspace_id AND state='active') THEN
  RAISE EXCEPTION 'topology workspace operations are paused' USING ERRCODE='42501';END IF;
 IF jsonb_array_length(profiles)>jsonb_array_length(old_profiles) AND (
  SELECT coalesce(sum(jsonb_array_length(coalesce(data->'topology_profiles','[]'::jsonb))),0) FROM public.connectors WHERE workspace_id=NEW.workspace_id AND id<>NEW.id
 )+jsonb_array_length(profiles)>1000 THEN
  RAISE EXCEPTION 'topology workspace profile capacity reached; governance history is retained' USING ERRCODE='54000';END IF;
 IF (SELECT count(DISTINCT value->>'id') FROM jsonb_array_elements(profiles))<>jsonb_array_length(profiles) THEN
  RAISE EXCEPTION 'topology profile identities are repeated' USING ERRCODE='23514';END IF;
 FOR previous IN SELECT value FROM jsonb_array_elements(old_profiles) LOOP
  IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(profiles) WHERE value->>'id'=previous->>'id') THEN
   RAISE EXCEPTION 'topology profile history cannot be removed' USING ERRCODE='23514';END IF;
 END LOOP;
 FOR p IN SELECT value FROM jsonb_array_elements(profiles) LOOP
  proposal:=false;
  SELECT value INTO previous FROM jsonb_array_elements(old_profiles) WHERE value->>'id'=p->>'id';
  IF previous IS NOT NULL AND p=previous THEN CONTINUE;END IF;
  IF NOT coalesce(jsonb_typeof(p)='object' AND p->>'schema_version'='1' AND p->>'connector_id'=NEW.id::text
   AND p->>'id' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
   AND p->>'state' IN ('proposed','approved','revoked') AND p->>'profile_hash' ~ '^[a-f0-9]{64}$' AND (p->>'version')::bigint>0
   AND jsonb_typeof(p->'site')='string' AND length(btrim(p->>'site')) BETWEEN 1 AND 128
   AND jsonb_typeof(p->'local_chassis')='array' AND jsonb_array_length(p->'local_chassis') BETWEEN 1 AND 8
   AND jsonb_typeof(p->'protocols')='array' AND jsonb_array_length(p->'protocols') BETWEEN 1 AND 2
   AND p->'protocols' <@ '["lldp","cdp"]'::jsonb AND jsonb_typeof(p->'history')='array'
   AND (p->>'freshness_seconds')::integer BETWEEN 1 AND 86400 AND (p->>'max_observation_age_seconds')::integer BETWEEN 1 AND 86400
   AND isfinite((p->>'created_at')::timestamptz) AND length(btrim(p->>'name')) BETWEEN 1 AND 128 AND length(btrim(p->>'reason')) BETWEEN 1 AND 4000,false) THEN
   RAISE EXCEPTION 'topology profile definition is invalid' USING ERRCODE='23514';END IF;
  IF p-ARRAY['id','schema_version','connector_id','observer_asset_id','site','name','reason','local_chassis','protocols','freshness_seconds','max_observation_age_seconds','profile_hash','state','version','requested_by','created_at','history','approved_by','approved_at','revoked_by','revoked_at']<>'{}'::jsonb
   OR (SELECT count(DISTINCT value) FROM jsonb_array_elements(p->'local_chassis'))<>jsonb_array_length(p->'local_chassis')
   OR (SELECT count(DISTINCT value) FROM jsonb_array_elements(p->'protocols'))<>jsonb_array_length(p->'protocols') THEN
   RAISE EXCEPTION 'topology profile definition keys or aliases differ' USING ERRCODE='23514';END IF;
  SELECT data INTO observer FROM public.assets WHERE workspace_id=NEW.workspace_id AND id=(p->>'observer_asset_id')::uuid FOR UPDATE;
  IF observer IS NULL OR (observer->>'connector_id',observer->>'site') IS DISTINCT FROM (NEW.id::text,p->>'site') THEN
   RAISE EXCEPTION 'topology profile observer scope differs' USING ERRCODE='23514';END IF;
  FOR identity IN SELECT value FROM jsonb_array_elements(p->'local_chassis') LOOP
   IF NOT coalesce(jsonb_typeof(identity)='object' AND identity->>'kind' IN ('mac','network_address','local','chassis_component') AND jsonb_typeof(identity->'value')='string'
    AND length(btrim(identity->>'value')) BETWEEN 1 AND 256 AND identity-ARRAY['kind','value']='{}'::jsonb,false) THEN
    RAISE EXCEPTION 'topology profile typed chassis is invalid' USING ERRCODE='23514';END IF;
   IF identity->>'kind'='mac' AND identity->>'value' !~ '^[a-f0-9]{2}(:[a-f0-9]{2}){5}$' THEN
    RAISE EXCEPTION 'topology profile MAC identity is not canonical' USING ERRCODE='23514';END IF;
  END LOOP;
  IF previous IS NULL THEN
   proposal:=true;
   IF p->>'state'<>'proposed' OR (p->>'version')::bigint<>1 OR jsonb_array_length(p->'history')<>1 OR p ?| ARRAY['approved_by','approved_at','revoked_by','revoked_at'] OR NOT coalesce(p ?& ARRAY['id','requested_by','created_at','name','reason','freshness_seconds','max_observation_age_seconds'],false) THEN
    RAISE EXCEPTION 'topology new profile requires proposal history' USING ERRCODE='23514';END IF;
   reviewer:=(p->>'requested_by')::uuid;
   entry:=p->'history'->0;
   IF entry IS DISTINCT FROM jsonb_build_object('action','proposed','actor_id',reviewer,'at',p->>'created_at','reason',p->>'reason') THEN
    RAISE EXCEPTION 'topology proposal history differs' USING ERRCODE='23514';END IF;
  ELSE
   IF p-ARRAY['state','version','history','approved_by','approved_at','revoked_by','revoked_at'] IS DISTINCT FROM previous-ARRAY['state','version','history','approved_by','approved_at','revoked_by','revoked_at']
    OR (p->>'version')::bigint<>(previous->>'version')::bigint+1 OR jsonb_array_length(p->'history')<>jsonb_array_length(previous->'history')+1
    OR (p->'history')-(jsonb_array_length(p->'history')-1) IS DISTINCT FROM previous->'history' THEN
    RAISE EXCEPTION 'topology profile definition/history is immutable' USING ERRCODE='23514';END IF;
   entry:=p->'history'->(jsonb_array_length(p->'history')-1);
   IF previous->>'state'='proposed' AND p->>'state'='approved' THEN
    reviewer:=(p->>'approved_by')::uuid;
    IF reviewer=(p->>'requested_by')::uuid OR entry->>'action'<>'approved' OR entry->>'at' IS DISTINCT FROM p->>'approved_at' OR p ?| ARRAY['revoked_by','revoked_at'] THEN
     RAISE EXCEPTION 'topology approval must be independent' USING ERRCODE='23514';END IF;
   ELSIF previous->>'state' IN ('proposed','approved') AND p->>'state'='revoked' THEN
    reviewer:=(p->>'revoked_by')::uuid;
    IF entry->>'action'<>'revoked' OR entry->>'at' IS DISTINCT FROM p->>'revoked_at' OR p->'approved_by' IS DISTINCT FROM previous->'approved_by' OR p->'approved_at' IS DISTINCT FROM previous->'approved_at' THEN
     RAISE EXCEPTION 'topology revocation history differs' USING ERRCODE='23514';END IF;
   ELSE RAISE EXCEPTION 'topology profile transition is forbidden' USING ERRCODE='23514';END IF;
   IF entry->>'actor_id' IS DISTINCT FROM reviewer::text OR NOT coalesce(length(btrim(entry->>'reason')) BETWEEN 1 AND 4000,false) THEN
    RAISE EXCEPTION 'topology governance history differs' USING ERRCODE='23514';END IF;
  END IF;
  IF entry-ARRAY['action','actor_id','at','reason']<>'{}'::jsonb OR NOT coalesce(isfinite((entry->>'at')::timestamptz),false) THEN
   RAISE EXCEPTION 'topology governance entry is invalid' USING ERRCODE='23514';END IF;
  member:=public.lock_response_member(NEW.workspace_id,reviewer);
  IF reviewer IS NULL OR NOT coalesce((member->>'role' IN ('lead','admin') OR proposal AND member->>'role'='engineer') AND (member->'sites'='[]'::jsonb OR member->'sites' ? (p->>'site')),false) THEN
   RAISE EXCEPTION 'topology governance current reviewer differs' USING ERRCODE='42501';END IF;
 END LOOP;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION protect_connector_topology_profiles() FROM PUBLIC;
DROP TRIGGER IF EXISTS topology_profile_governance_fence ON connectors;
CREATE TRIGGER topology_profile_governance_fence BEFORE INSERT OR UPDATE ON connectors FOR EACH ROW EXECUTE FUNCTION protect_connector_topology_profiles();

INSERT INTO schema_migrations(version) VALUES(31) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,30)' IN definition)=0 AND position('generate_series(1,31)' IN definition)=0 THEN RAISE EXCEPTION 'topology recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,30)','generate_series(1,31)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>31','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>31','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
