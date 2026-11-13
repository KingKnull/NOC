DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=19) THEN
  ALTER TABLE memberships ADD COLUMN active boolean NOT NULL DEFAULT true;
  CREATE TABLE installation_recovery (
   singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
   state text NOT NULL DEFAULT 'normal' CHECK(state IN ('normal','quarantined')),
   recovery_id uuid UNIQUE,installation_id uuid REFERENCES installation_identity(id),
   checkpoint_hash text,workspace_id uuid REFERENCES workspaces(id),reason text,started_at timestamptz,receipt jsonb,
   CHECK((state='normal' AND recovery_id IS NULL AND checkpoint_hash IS NULL AND receipt IS NULL) OR
    (state='quarantined' AND recovery_id IS NOT NULL AND installation_id IS NOT NULL AND workspace_id IS NOT NULL AND
     checkpoint_hash IS NOT NULL AND checkpoint_hash ~ '^[a-f0-9]{64}$' AND length(trim(reason)) BETWEEN 1 AND 4000 AND started_at IS NOT NULL AND receipt IS NOT NULL))
  );
  INSERT INTO installation_recovery(singleton) VALUES(true);
  CREATE TABLE recovery_access_receipts (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,
   recovery_id uuid NOT NULL REFERENCES installation_recovery(recovery_id),checkpoint_hash text NOT NULL,
   payload_hash text NOT NULL,checkpoint bytea NOT NULL,source jsonb NOT NULL,plan jsonb NOT NULL,receipt jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
   PRIMARY KEY(workspace_id,id),UNIQUE(recovery_id,workspace_id),
   CHECK(checkpoint_hash ~ '^[a-f0-9]{64}$' AND payload_hash ~ '^[a-f0-9]{64}$'),
   CHECK(octet_length(checkpoint) BETWEEN 1 AND 16777216 AND encode(sha256(checkpoint),'hex')=checkpoint_hash),
   CHECK(source->'payload'->'workspace'->>'id' IS NOT NULL AND source->'payload'->'workspace'->>'id'=workspace_id::text),
   CHECK(source->>'envelope_sha256' IS NOT NULL AND source->>'envelope_sha256'=checkpoint_hash),
   CHECK(source->>'payload_sha256' IS NOT NULL AND source->>'payload_sha256'=payload_hash),
   CHECK(receipt->>'state' IS NOT NULL AND receipt->>'state'='access_reconciled' AND receipt->>'release_supported' IS NOT NULL AND receipt->>'release_supported'='false')
  );
  ALTER TABLE recovery_access_receipts ENABLE ROW LEVEL SECURITY;
  ALTER TABLE recovery_access_receipts FORCE ROW LEVEL SECURITY;
  CREATE POLICY workspace_boundary ON recovery_access_receipts USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
  INSERT INTO schema_migrations(version) VALUES(19);
 END IF;
END $migration$;

-- Every application domain transaction takes this row before workspace/cursor
-- locks. Quarantine obtains the exclusive lock and drains prior commits.
CREATE OR REPLACE FUNCTION require_normal_installation() RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
DECLARE current_state text;
BEGIN
 SELECT state INTO current_state FROM public.installation_recovery WHERE singleton FOR SHARE;
 IF current_state IS DISTINCT FROM 'normal' THEN
  RAISE EXCEPTION 'installation is quarantined for recovery' USING ERRCODE='55000';
 END IF;
 RETURN true;
END $body$;
REVOKE ALL ON FUNCTION require_normal_installation() FROM PUBLIC;

-- New sign-in/credential state and activation cannot escape the durable fence.
-- Existing revocation deletes/active=false updates remain available to recovery.
CREATE OR REPLACE FUNCTION fence_recovery_writes() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
BEGIN
 IF TG_TABLE_NAME IN ('sessions','oidc_states','memberships') THEN
  PERFORM public.require_normal_installation();
 ELSIF TG_TABLE_NAME='connector_credentials' THEN
  IF NEW.active THEN PERFORM public.require_normal_installation();END IF;
 ELSIF TG_TABLE_NAME='workspaces' THEN
  IF NEW.state='active' THEN PERFORM public.require_normal_installation();END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_recovery_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS recovery_session_fence ON sessions;
CREATE TRIGGER recovery_session_fence BEFORE INSERT OR UPDATE ON sessions FOR EACH ROW EXECUTE FUNCTION fence_recovery_writes();
DROP TRIGGER IF EXISTS recovery_oidc_fence ON oidc_states;
CREATE TRIGGER recovery_oidc_fence BEFORE INSERT OR UPDATE ON oidc_states FOR EACH ROW EXECUTE FUNCTION fence_recovery_writes();
DROP TRIGGER IF EXISTS recovery_credential_fence ON connector_credentials;
CREATE TRIGGER recovery_credential_fence BEFORE INSERT OR UPDATE ON connector_credentials FOR EACH ROW EXECUTE FUNCTION fence_recovery_writes();
DROP TRIGGER IF EXISTS recovery_workspace_fence ON workspaces;
CREATE TRIGGER recovery_workspace_fence BEFORE INSERT OR UPDATE ON workspaces FOR EACH ROW EXECUTE FUNCTION fence_recovery_writes();
-- Enrollment inserts are forbidden; trusted recovery can only reduce existing
-- rows, preserving membership foreign keys and historical ownership evidence.
DROP TRIGGER IF EXISTS recovery_enrollment_fence ON memberships;
CREATE TRIGGER recovery_enrollment_fence BEFORE INSERT ON memberships FOR EACH ROW EXECUTE FUNCTION fence_recovery_writes();

-- Keep existing reviewed lifecycle/retention functions, add the normal-state
-- guard before any locks, and require active memberships. Migration reruns first
-- restore their original definitions; these transformations are repeatable.
DO $functions$ DECLARE f regprocedure;definition text; BEGIN
 FOREACH f IN ARRAY ARRAY[
  'transition_workspace(uuid,uuid,text,bigint,text,integer)'::regprocedure,
  'execute_inventory_retention(uuid,uuid,uuid,bigint,text)'::regprocedure,
  'authorize_retention_control(uuid,uuid,boolean)'::regprocedure,
  'lock_evidence_capture(uuid,uuid)'::regprocedure] LOOP
  definition:=pg_get_functiondef(f);
  definition:=replace(definition,'AND u.active AND m.workspace_id','AND u.active AND m.active AND m.workspace_id');
  IF position('PERFORM public.require_normal_installation();' in definition)=0 THEN
   definition:=regexp_replace(definition,E'BEGIN\n',E'BEGIN\n PERFORM public.require_normal_installation();\n');
  END IF;
  EXECUTE definition;
 END LOOP;
END $functions$;

-- This function is intentionally unavailable to runtime. The host owner must
-- first restore an isolated target and verify independently held evidence.
CREATE OR REPLACE FUNCTION quarantine_installation(expected_installation uuid,expected_workspace uuid,expected_checkpoint text,recovery_reason text)
 RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog,public AS $body$
DECLARE gate public.installation_recovery%ROWTYPE;w public.workspaces%ROWTYPE;stamp timestamptz;result jsonb;
 identity uuid;rid uuid:=gen_random_uuid();affected integer;session_count integer;oidc_count integer;credentials integer;jobs_count integer:=0;notice_count integer:=0;workspace_count integer:=0;
BEGIN
 IF NOT pg_has_role(current_user,(SELECT relowner FROM pg_class WHERE oid='public.workspaces'::regclass),'MEMBER') THEN
  RAISE EXCEPTION 'trusted recovery owner required' USING ERRCODE='42501';END IF;
 IF expected_installation IS NULL OR expected_workspace IS NULL OR expected_checkpoint IS NULL OR expected_checkpoint !~ '^[a-f0-9]{64}$' OR recovery_reason IS NULL OR length(trim(recovery_reason)) NOT BETWEEN 1 AND 4000 THEN
  RAISE EXCEPTION 'invalid recovery identity/digest/reason' USING ERRCODE='22023';END IF;
 SELECT * INTO gate FROM public.installation_recovery WHERE singleton FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'recovery fence missing' USING ERRCODE='55000';END IF;
 SELECT id INTO identity FROM public.installation_identity WHERE singleton;
 IF identity IS DISTINCT FROM expected_installation OR NOT EXISTS(SELECT 1 FROM public.workspaces WHERE id=expected_workspace) OR
    (SELECT max(version) FROM public.schema_migrations)<>19 OR (SELECT count(*) FROM public.schema_migrations)<>19 THEN
  RAISE EXCEPTION 'recovery installation/workspace/schema mismatch' USING ERRCODE='23514';END IF;
 IF gate.state='quarantined' THEN
  IF gate.installation_id IS DISTINCT FROM expected_installation OR gate.workspace_id IS DISTINCT FROM expected_workspace OR gate.checkpoint_hash IS DISTINCT FROM expected_checkpoint THEN
   RAISE EXCEPTION 'recovery already bound to different evidence' USING ERRCODE='40001';END IF;
  RETURN gate.receipt;
 END IF;
 stamp:=clock_timestamp();
 -- Publish the fence inside this atomic transaction. Any normal operation
 -- waiting on the guard row sees quarantine after commit and fails closed.
 UPDATE public.installation_recovery SET state='quarantined',recovery_id=rid,installation_id=identity,
  checkpoint_hash=expected_checkpoint,workspace_id=expected_workspace,reason=recovery_reason,started_at=stamp,receipt='{}'::jsonb WHERE singleton;
 DELETE FROM public.sessions;GET DIAGNOSTICS session_count=ROW_COUNT;
 DELETE FROM public.oidc_states;GET DIAGNOSTICS oidc_count=ROW_COUNT;
 UPDATE public.connector_credentials SET active=false WHERE active;GET DIAGNOSTICS credentials=ROW_COUNT;
 FOR w IN SELECT * FROM public.workspaces ORDER BY id FOR UPDATE LOOP
  workspace_count:=workspace_count+1;
  PERFORM set_config('app.workspace_id',w.id::text,true);
  IF w.state='active' THEN
   UPDATE public.workspaces SET state='suspended',version=version+1,updated_at=stamp,state_reason='Recovery quarantine' WHERE id=w.id;
   INSERT INTO public.workspace_lifecycle(workspace_id,id,version,actor,previous_state,next_state,reason)
    VALUES(w.id,gen_random_uuid(),w.version+1,'database.'||current_user,w.state,'suspended','Recovery quarantine');
  END IF;
  UPDATE public.jobs SET state='pending',owner='',lease_until=NULL,generation=generation+1 WHERE workspace_id=w.id AND state<>'done';
  GET DIAGNOSTICS affected=ROW_COUNT;jobs_count:=jobs_count+affected;
  UPDATE public.notifications SET data=data||jsonb_build_object('state','cancelled','owner','','lease_until','',
   'generation',coalesce((data->>'generation')::bigint,0)+1,'version',version+1,'updated_at',stamp,'recovery_cancelled',true),version=version+1
   WHERE workspace_id=w.id AND data->>'state' IN ('pending','retry','dispatching','suppressed','gateway_accepted','dead_letter');
  GET DIAGNOSTICS affected=ROW_COUNT;notice_count:=notice_count+affected;
  INSERT INTO public.audit_records(workspace_id,id,actor,action,resource_id,data)
   VALUES(w.id,gen_random_uuid(),'database.'||current_user,'recovery.quarantined',rid::text,jsonb_build_object('recovery_id',rid,'checkpoint_hash',expected_checkpoint,'reason',recovery_reason));
 END LOOP;
 result:=jsonb_build_object('schema_version',1,'state','quarantined','recovery_id',rid,'installation_id',identity,
  'checkpoint_hash',expected_checkpoint,'workspace_id',expected_workspace,'started_at',stamp,'workspaces',workspace_count,
  'sessions_revoked',session_count,'oidc_states_revoked',oidc_count,'credentials_revoked',credentials,'jobs_fenced',jobs_count,
  'notification_intents_cancelled',notice_count,'release_supported',false);
 UPDATE public.installation_recovery SET receipt=result WHERE singleton;
 RETURN result;
END $body$;
REVOKE ALL ON FUNCTION quarantine_installation(uuid,uuid,text,text) FROM PUBLIC;
