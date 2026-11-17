-- ADR-037: carry exact, signed topology governance while retaining quarantine.
-- No inventory, identity, credential, graph generation or UI cursor is created.

-- Go json.Marshal escapes HTML and the two JavaScript line separators. Only
-- this identity string-array format is hashed here; profile definition hashes
-- are semantically validated by the independently verified Go checkpoint path.
CREATE OR REPLACE FUNCTION topology_recovery_json_string(value text)
 RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog,public AS $body$
 SELECT replace(replace(replace(replace(replace(to_json(value)::text,
 '<',E'\\u003c'),'>',E'\\u003e'),'&',E'\\u0026'),convert_from(decode('e280a8','hex'),'UTF8'),E'\\u2028'),convert_from(decode('e280a9','hex'),'UTF8'),E'\\u2029')
$body$;
REVOKE ALL ON FUNCTION topology_recovery_json_string(text) FROM PUBLIC;
CREATE OR REPLACE FUNCTION topology_recovery_identity_hash(issuer text,subject text)
 RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog,public AS $body$
 SELECT encode(sha256(convert_to('['||public.topology_recovery_json_string(issuer)||','||public.topology_recovery_json_string(subject)||']','UTF8')),'hex')
$body$;
REVOKE ALL ON FUNCTION topology_recovery_identity_hash(text,text) FROM PUBLIC;

CREATE OR REPLACE FUNCTION topology_recovery_sorted_profiles(profiles jsonb)
 RETURNS jsonb LANGUAGE sql IMMUTABLE SET search_path=pg_catalog,public AS $body$
 SELECT coalesce(jsonb_agg(value ORDER BY (value->>'id') COLLATE "C"),'[]'::jsonb)
 FROM jsonb_array_elements(coalesce(nullif(profiles,'null'::jsonb),'[]'::jsonb))
$body$;
REVOKE ALL ON FUNCTION topology_recovery_sorted_profiles(jsonb) FROM PUBLIC;

CREATE OR REPLACE FUNCTION validate_recovery_topology_profile(target uuid,connector uuid,p jsonb,source jsonb)
 RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE entry jsonb; observer jsonb; actor uuid; actor_hash text; prior_at timestamptz; entry_at timestamptz;
 index integer:=0; count integer; state text; identity jsonb;
BEGIN
 IF NOT coalesce(jsonb_typeof(p)='object' AND p ?& ARRAY['id','schema_version','connector_id','observer_asset_id','site','name','reason','local_chassis','protocols','freshness_seconds','max_observation_age_seconds','profile_hash','state','version','requested_by','created_at','history']
  AND p->'schema_version'='1'::jsonb AND p->>'connector_id'=connector::text
  AND p->>'id' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
  AND p->>'observer_asset_id' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
  AND p->>'requested_by' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
  AND p->>'profile_hash' ~ '^[a-f0-9]{64}$' AND p->>'state' IN ('proposed','approved','revoked')
  AND jsonb_typeof(p->'site')='string' AND length(btrim(p->>'site')) BETWEEN 1 AND 128
  AND jsonb_typeof(p->'name')='string' AND length(btrim(p->>'name')) BETWEEN 1 AND 128
  AND jsonb_typeof(p->'reason')='string' AND length(btrim(p->>'reason')) BETWEEN 1 AND 4000
  AND jsonb_typeof(p->'history')='array' AND jsonb_array_length(p->'history') BETWEEN 1 AND 3
  AND jsonb_typeof(p->'version')='number' AND p->>'version' ~ '^[1-3]$'
  AND jsonb_typeof(p->'freshness_seconds')='number' AND p->>'freshness_seconds' ~ '^[0-9]+$'
  AND jsonb_typeof(p->'max_observation_age_seconds')='number' AND p->>'max_observation_age_seconds' ~ '^[0-9]+$'
  AND (p->>'freshness_seconds')::numeric BETWEEN 1 AND 86400 AND (p->>'max_observation_age_seconds')::numeric BETWEEN 1 AND 86400
  AND jsonb_typeof(p->'local_chassis')='array' AND jsonb_array_length(p->'local_chassis') BETWEEN 1 AND 8
  AND jsonb_typeof(p->'protocols')='array' AND jsonb_array_length(p->'protocols') BETWEEN 1 AND 2
  AND p->'protocols' <@ '["lldp","cdp"]'::jsonb,false) THEN RETURN false;END IF;
 IF p-ARRAY['id','schema_version','connector_id','observer_asset_id','site','name','reason','local_chassis','protocols','freshness_seconds','max_observation_age_seconds','profile_hash','state','version','requested_by','created_at','history','approved_by','approved_at','revoked_by','revoked_at']<>'{}'::jsonb
  OR (SELECT count(DISTINCT value) FROM jsonb_array_elements(p->'local_chassis'))<>jsonb_array_length(p->'local_chassis')
  OR (SELECT count(DISTINCT value) FROM jsonb_array_elements(p->'protocols'))<>jsonb_array_length(p->'protocols') THEN RETURN false;END IF;
 FOR identity IN SELECT value FROM jsonb_array_elements(p->'local_chassis') LOOP
  IF NOT coalesce(jsonb_typeof(identity)='object' AND identity->>'kind' IN ('mac','network_address','local','chassis_component')
   AND jsonb_typeof(identity->'value')='string' AND length(btrim(identity->>'value')) BETWEEN 1 AND 256
   AND identity-ARRAY['kind','value']='{}'::jsonb,false) THEN RETURN false;END IF;
  IF identity->>'kind'='mac' AND identity->>'value' !~ '^[a-f0-9]{2}(:[a-f0-9]{2}){5}$' THEN RETURN false;END IF;
 END LOOP;
 SELECT data INTO observer FROM public.assets WHERE workspace_id=target AND id=(p->>'observer_asset_id')::uuid FOR SHARE;
 IF observer IS NULL OR (observer->>'connector_id',observer->>'site') IS DISTINCT FROM (connector::text,p->>'site') THEN RETURN false;END IF;
 count:=jsonb_array_length(p->'history');
 IF (p->>'version')::integer<>count THEN RETURN false;END IF;
 FOR entry IN SELECT value FROM jsonb_array_elements(p->'history') LOOP
  IF NOT coalesce(jsonb_typeof(entry)='object' AND entry ?& ARRAY['action','actor_id','at','reason']
   AND entry-ARRAY['action','actor_id','at','reason']='{}'::jsonb
   AND entry->>'actor_id' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
   AND jsonb_typeof(entry->'reason')='string' AND length(btrim(entry->>'reason')) BETWEEN 1 AND 4000
   AND jsonb_typeof(entry->'at')='string',false) THEN RETURN false;END IF;
  entry_at:=(entry->>'at')::timestamptz;
  IF NOT isfinite(entry_at) OR entry_at>(source->>'captured_at')::timestamptz
   OR prior_at IS NOT NULL AND entry_at<prior_at THEN RETURN false;END IF;
  actor:=(entry->>'actor_id')::uuid;
  SELECT public.topology_recovery_identity_hash(u.issuer,u.subject) INTO actor_hash
   FROM public.users u JOIN public.memberships m ON m.user_id=u.id
   WHERE u.id=actor AND m.workspace_id=target FOR SHARE OF u,m;
  IF actor_hash IS NULL OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(source->'members') member
   WHERE member->>'user_id'=actor::text AND member->>'identity_hash'=actor_hash) THEN RETURN false;END IF;
  IF index=0 THEN
   IF entry IS DISTINCT FROM jsonb_build_object('action','proposed','actor_id',p->>'requested_by','at',p->>'created_at','reason',p->>'reason') THEN RETURN false;END IF;
   state:='proposed';
  ELSIF index=1 AND entry->>'action'='approved' THEN
   IF actor::text=p->>'requested_by' OR (entry->>'actor_id',entry->>'at') IS DISTINCT FROM (p->>'approved_by',p->>'approved_at') THEN RETURN false;END IF;
   state:='approved';
  ELSIF entry->>'action'='revoked' AND state IN ('proposed','approved') THEN
   IF (entry->>'actor_id',entry->>'at') IS DISTINCT FROM (p->>'revoked_by',p->>'revoked_at') THEN RETURN false;END IF;
   state:='revoked';
  ELSE RETURN false;END IF;
  prior_at:=entry_at;index:=index+1;
 END LOOP;
 IF state IS DISTINCT FROM p->>'state' OR (count=1 OR p->'history'->1->>'action'='revoked') AND p ?| ARRAY['approved_by','approved_at']
  OR state<>'revoked' AND p ?| ARRAY['revoked_by','revoked_at'] THEN RETURN false;END IF;
 RETURN true;
EXCEPTION WHEN invalid_text_representation OR numeric_value_out_of_range OR datetime_field_overflow THEN RETURN false;
END $body$;
REVOKE ALL ON FUNCTION validate_recovery_topology_profile(uuid,uuid,jsonb,jsonb) FROM PUBLIC;

CREATE OR REPLACE FUNCTION recovery_topology_profiles_compatible(old_profiles jsonb,profiles jsonb)
 RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE old jsonb; p jsonb; entry jsonb; index integer;
BEGIN
 old_profiles:=coalesce(nullif(old_profiles,'null'::jsonb),'[]'::jsonb);
 IF jsonb_typeof(old_profiles)<>'array' OR jsonb_typeof(profiles)<>'array' THEN RETURN false;END IF;
 IF jsonb_array_length(old_profiles)>50 OR (SELECT count(DISTINCT value->>'id') FROM jsonb_array_elements(old_profiles))<>jsonb_array_length(old_profiles) THEN RETURN false;END IF;
 FOR old IN SELECT value FROM jsonb_array_elements(old_profiles) LOOP
  SELECT value INTO p FROM jsonb_array_elements(profiles) WHERE value->>'id'=old->>'id';
  IF p IS NULL OR NOT coalesce(jsonb_typeof(old->'history')='array' AND jsonb_typeof(old->'version')='number'
   AND old->>'version' ~ '^[1-3]$',false) THEN RETURN false;END IF;
  IF old-ARRAY['state','version','history','approved_by','approved_at','revoked_by','revoked_at'] IS DISTINCT FROM p-ARRAY['state','version','history','approved_by','approved_at','revoked_by','revoked_at']
   OR (old->>'version')::integer>(p->>'version')::integer
   OR ((old->>'version')::integer=jsonb_array_length(old->'history')) IS NOT TRUE
   OR old->>'state' IS DISTINCT FROM old->'history'->(jsonb_array_length(old->'history')-1)->>'action'
   OR old->>'state'='revoked' AND old<>p THEN RETURN false;END IF;
  IF (old->>'version')::integer=(p->>'version')::integer AND old<>p THEN RETURN false;END IF;
  IF old->>'state'='proposed' AND old ?| ARRAY['approved_by','approved_at','revoked_by','revoked_at'] THEN RETURN false;END IF;
  IF old->>'state'='approved' AND ((old->>'approved_by',old->>'approved_at') IS DISTINCT FROM (old->'history'->1->>'actor_id',old->'history'->1->>'at')
   OR old ?| ARRAY['revoked_by','revoked_at']) THEN RETURN false;END IF;
  IF old ? 'approved_by' AND (old->'approved_by',old->'approved_at') IS DISTINCT FROM (p->'approved_by',p->'approved_at') THEN RETURN false;END IF;
  index:=0;
  FOR entry IN SELECT value FROM jsonb_array_elements(old->'history') LOOP
   IF entry IS DISTINCT FROM p->'history'->index THEN RETURN false;END IF;
   index:=index+1;
  END LOOP;
 END LOOP;
 RETURN true;
END $body$;
REVOKE ALL ON FUNCTION recovery_topology_profiles_compatible(jsonb,jsonb) FROM PUBLIC;

-- Invoker identity is essential: a caller-controlled GUC never grants runtime
-- the trusted owner's quarantine import authority.
CREATE OR REPLACE FUNCTION recovery_topology_write_allowed(target uuid,connector uuid,old_row jsonb,new_row jsonb)
 RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE source jsonb; c jsonb; p jsonb; access_id uuid; stamp timestamptz;
BEGIN
 IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.workspaces'::regclass),'MEMBER') THEN RETURN false;END IF;
 IF target IS DISTINCT FROM NULLIF(current_setting('app.workspace_id',true),'')::uuid
  OR NULLIF(current_setting('app.recovery_access_id',true),'') IS NULL
  OR NULLIF(current_setting('app.recovery_topology_at',true),'') IS NULL THEN RETURN false;END IF;
 access_id:=current_setting('app.recovery_access_id')::uuid;stamp:=current_setting('app.recovery_topology_at')::timestamptz;
 SELECT a.source->'payload' INTO source FROM public.recovery_access_receipts a JOIN public.installation_recovery g ON g.recovery_id=a.recovery_id
  WHERE a.id=access_id AND a.workspace_id=target AND g.singleton AND g.state='quarantined'
  AND a.checkpoint_hash=encode(sha256(a.checkpoint),'hex') AND a.source->'payload'->>'installation_id'=g.installation_id::text;
 IF source->'schema_version' IS DISTINCT FROM '2'::jsonb THEN RETURN false;END IF;
 SELECT value INTO c FROM jsonb_array_elements(source->'topology_connectors') WHERE value->>'connector_id'=connector::text;
 IF c IS NULL OR (coalesce(old_row->'data'->>'site',''),coalesce(old_row->'data'->>'state','')) IS DISTINCT FROM (c->>'site',c->>'state')
  OR NOT public.recovery_topology_profiles_compatible(coalesce(old_row->'data'->'topology_profiles','[]'::jsonb),c->'profiles') THEN RETURN false;END IF;
 FOR p IN SELECT value FROM jsonb_array_elements(c->'profiles') LOOP
  IF NOT public.validate_recovery_topology_profile(target,connector,p,source) THEN RETURN false;END IF;
 END LOOP;
 RETURN new_row=old_row||jsonb_build_object('version',(old_row->>'version')::bigint+1,'data',old_row->'data'||jsonb_build_object(
  'topology_profiles',c->'profiles','version',(old_row->>'version')::bigint+1,'updated_at',stamp));
END $body$;
REVOKE ALL ON FUNCTION recovery_topology_write_allowed(uuid,uuid,jsonb,jsonb) FROM PUBLIC;

CREATE OR REPLACE FUNCTION apply_recovery_topology(target uuid,access_receipt uuid,stamp timestamptz)
 RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE source jsonb; c jsonb; p jsonb; old public.connectors%ROWTYPE; previous_id text:=''; profile_ids text[]:='{}';
 profiles integer:=0; changed integer:=0; imported integer:=0; history integer:=0; prior jsonb; count integer;
BEGIN
 IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.workspaces'::regclass),'MEMBER') THEN RAISE EXCEPTION 'trusted recovery owner required' USING ERRCODE='42501';END IF;
 IF target IS NULL OR access_receipt IS NULL OR stamp IS NULL OR NOT isfinite(stamp) THEN RAISE EXCEPTION 'invalid topology recovery request' USING ERRCODE='22023';END IF;
 SELECT a.source->'payload' INTO source FROM public.recovery_access_receipts a JOIN public.installation_recovery g ON g.recovery_id=a.recovery_id
  WHERE a.id=access_receipt AND a.workspace_id=target AND g.singleton AND g.state='quarantined'
  AND a.checkpoint_hash=encode(sha256(a.checkpoint),'hex') AND a.source->'payload'->>'installation_id'=g.installation_id::text FOR UPDATE OF g;
 IF source IS NULL THEN RAISE EXCEPTION 'matching quarantined topology checkpoint required' USING ERRCODE='42501';END IF;
 PERFORM set_config('app.workspace_id',target::text,true);
 IF source->'schema_version'='1'::jsonb THEN
  IF EXISTS(SELECT 1 FROM public.connectors WHERE workspace_id=target AND coalesce(nullif(data->'topology_profiles','null'::jsonb),'[]'::jsonb)<>'[]'::jsonb)
   THEN RAISE EXCEPTION 'schema1 cannot reconcile retained topology profiles' USING ERRCODE='40001';END IF;
  RETURN '{}'::jsonb;
 END IF;
 IF source->'schema_version' IS DISTINCT FROM '2'::jsonb OR NOT coalesce(jsonb_typeof(source->'topology_connectors')='array',false)
  OR jsonb_array_length(source->'topology_connectors')>20000 THEN RAISE EXCEPTION 'complete topology checkpoint required' USING ERRCODE='23514';END IF;
 SELECT count(*) INTO count FROM public.connectors WHERE workspace_id=target;
 IF count<>jsonb_array_length(source->'topology_connectors') THEN RAISE EXCEPTION 'topology connector census differs' USING ERRCODE='40001';END IF;
 -- Validate the complete locked cohort before any connector mutation.
 FOR c IN SELECT value FROM jsonb_array_elements(source->'topology_connectors') LOOP
  IF NOT coalesce(jsonb_typeof(c)='object' AND c ?& ARRAY['connector_id','site','state','profiles']
   AND c-ARRAY['connector_id','site','state','profiles']='{}'::jsonb AND c->>'connector_id' ~ '^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$'
   AND jsonb_typeof(c->'site')='string' AND length(c->>'site')<=256 AND jsonb_typeof(c->'state')='string' AND length(c->>'state')<=128
   AND jsonb_typeof(c->'profiles')='array' AND jsonb_array_length(c->'profiles')<=50,false)
   OR c->>'connector_id' COLLATE "C"<=previous_id COLLATE "C" THEN RAISE EXCEPTION 'topology connector vector is invalid' USING ERRCODE='23514';END IF;
  previous_id:=c->>'connector_id';
  SELECT * INTO old FROM public.connectors WHERE workspace_id=target AND id=(c->>'connector_id')::uuid FOR UPDATE;
  IF NOT FOUND OR (coalesce(old.data->>'site',''),coalesce(old.data->>'state','')) IS DISTINCT FROM (c->>'site',c->>'state')
   OR NOT public.recovery_topology_profiles_compatible(coalesce(old.data->'topology_profiles','[]'::jsonb),c->'profiles') THEN RAISE EXCEPTION 'restored topology source or retained profile differs' USING ERRCODE='40001';END IF;
  IF c->'profiles' IS DISTINCT FROM public.topology_recovery_sorted_profiles(c->'profiles') THEN RAISE EXCEPTION 'topology profile vector is not sorted' USING ERRCODE='23514';END IF;
  FOR p IN SELECT value FROM jsonb_array_elements(c->'profiles') LOOP
   IF p->>'id'=ANY(profile_ids) OR NOT public.validate_recovery_topology_profile(target,old.id,p,source)
    OR p->>'site' IS DISTINCT FROM c->>'site' THEN RAISE EXCEPTION 'topology profile or dependency differs' USING ERRCODE='40001';END IF;
   profile_ids:=array_append(profile_ids,p->>'id');profiles:=profiles+1;
  END LOOP;
 END LOOP;
 IF profiles>1000 THEN RAISE EXCEPTION 'topology governance capacity exceeded' USING ERRCODE='54000';END IF;
 PERFORM set_config('app.recovery_access_id',access_receipt::text,true);
 PERFORM set_config('app.recovery_topology_at',stamp::text,true);
 FOR c IN SELECT value FROM jsonb_array_elements(source->'topology_connectors') LOOP
  SELECT * INTO old FROM public.connectors WHERE workspace_id=target AND id=(c->>'connector_id')::uuid;
  IF public.topology_recovery_sorted_profiles(old.data->'topology_profiles')=c->'profiles' THEN CONTINUE;END IF;
  FOR p IN SELECT value FROM jsonb_array_elements(c->'profiles') LOOP
   SELECT value INTO prior FROM jsonb_array_elements(coalesce(nullif(old.data->'topology_profiles','null'::jsonb),'[]'::jsonb)) WHERE value->>'id'=p->>'id';
   IF prior IS NULL OR prior<>p THEN imported:=imported+1;history:=history+jsonb_array_length(p->'history')-coalesce(jsonb_array_length(prior->'history'),0);END IF;
  END LOOP;
  UPDATE public.connectors SET version=old.version+1,data=old.data||jsonb_build_object('topology_profiles',c->'profiles','version',old.version+1,'updated_at',stamp)
   WHERE workspace_id=target AND id=old.id;
  changed:=changed+1;
 END LOOP;
 PERFORM set_config('app.recovery_topology_at','',true);
 RETURN jsonb_build_object('topology_connectors_updated',changed,'topology_profiles_imported',imported,'topology_history_entries_imported',history);
END $body$;
REVOKE ALL ON FUNCTION apply_recovery_topology(uuid,uuid,timestamptz) FROM PUBLIC;

DO $bridge$ DECLARE definition text; function_name text; BEGIN
 definition:=pg_get_functiondef('protect_connector_topology_profiles()'::regprocedure);
 IF position('recovery_topology_write_allowed' IN definition)=0 THEN
  definition:=regexp_replace(definition,E'BEGIN\n',E'BEGIN\n IF TG_OP=''UPDATE'' AND public.recovery_topology_write_allowed(NEW.workspace_id,NEW.id,to_jsonb(OLD),to_jsonb(NEW)) THEN RETURN NEW;END IF;\n');
  EXECUTE definition;
 END IF;
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,31)' IN definition)=0 AND position('generate_series(1,32)' IN definition)=0 THEN RAISE EXCEPTION 'topology recovery migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,31)','generate_series(1,32)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>32','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>32','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
INSERT INTO schema_migrations(version) VALUES(32) ON CONFLICT DO NOTHING;
