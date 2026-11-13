ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS version bigint NOT NULL DEFAULT 1 CHECK(version>0);
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS state_reason text NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS archived_at timestamptz;
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS retention_until timestamptz;
CREATE TABLE IF NOT EXISTS workspace_lifecycle (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,version bigint NOT NULL,
 actor text NOT NULL,previous_state text NOT NULL,next_state text NOT NULL,reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,version)
);
ALTER TABLE workspace_lifecycle ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace_lifecycle FORCE ROW LEVEL SECURITY;
DO $policy$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE tablename='workspace_lifecycle' AND policyname='workspace_boundary') THEN
  CREATE POLICY workspace_boundary ON workspace_lifecycle
   USING(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid)
   WITH CHECK(workspace_id=NULLIF(current_setting('app.workspace_id',true),'')::uuid);
 END IF;
END $policy$;

-- Runtime metadata is read-only except this narrowly authorized transition.
-- The application supplies an authenticated actor; host/database owners remain trusted.
CREATE OR REPLACE FUNCTION transition_workspace(target uuid,actor_id uuid,next_state text,expected bigint,reason text,retention_days integer)
 RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
DECLARE current_state text;current_version bigint;actor_name text;identity_authorized boolean;invoker text;stamp timestamptz:=clock_timestamp();
BEGIN
 IF target IS NULL OR next_state IS NULL OR reason IS NULL OR expected IS NULL OR retention_days IS NULL OR
    length(trim(reason)) NOT BETWEEN 1 AND 4000 OR expected<1 OR retention_days NOT BETWEEN 1 AND 3650 THEN
  RAISE EXCEPTION 'invalid lifecycle reason/version/retention' USING ERRCODE='22023';
 END IF;
 IF actor_id IS NULL THEN
  -- SECURITY DEFINER replaces current_user. The protected role setting retains
  -- SET ROLE's effective invoker; session_user alone would authorize a runtime
  -- call made by an owner connection after SET ROLE runtime.
  invoker:=coalesce(nullif(nullif(current_setting('role',true),'none'),''),session_user);
  SELECT pg_has_role(invoker,c.relowner,'MEMBER') INTO identity_authorized FROM pg_class c WHERE c.oid='public.workspaces'::regclass;
  actor_name:='database.'||invoker;
 ELSE
  SELECT u.name INTO actor_name FROM public.users u JOIN public.memberships m ON m.user_id=u.id
   WHERE u.id=actor_id AND u.active AND m.workspace_id=target AND m.role='admin' AND m.sites='[]'::jsonb;
  identity_authorized:=actor_name IS NOT NULL;
  IF NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN
   RAISE EXCEPTION 'workspace scope mismatch' USING ERRCODE='42501';
  END IF;
 END IF;
 IF NOT coalesce(identity_authorized,false) THEN RAISE EXCEPTION 'workspace administration permission required' USING ERRCODE='42501';END IF;
 PERFORM set_config('app.workspace_id',target::text,true);
 -- Match normal domain transaction lock order, including CLI execution.
 INSERT INTO public.ui_cursors(workspace_id) VALUES(target) ON CONFLICT DO NOTHING;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=target FOR UPDATE;
 SELECT state,version INTO current_state,current_version FROM public.workspaces WHERE id=target FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'workspace unavailable' USING ERRCODE='P0002';END IF;
 IF actor_id IS NOT NULL THEN
  -- Enrollment changes take the workspace row first. Recheck after waiting for
  -- it, then retain actor/membership locks until this transition commits.
  SELECT u.name INTO actor_name FROM public.users u JOIN public.memberships m ON m.user_id=u.id
   WHERE u.id=actor_id AND u.active AND m.workspace_id=target AND m.role='admin' AND m.sites='[]'::jsonb FOR SHARE OF u,m;
  IF NOT FOUND THEN RAISE EXCEPTION 'workspace administration permission required' USING ERRCODE='42501';END IF;
 END IF;
 IF current_version<>expected THEN RAISE EXCEPTION 'stale workspace version' USING ERRCODE='40001';END IF;
 IF NOT((current_state='active' AND next_state='suspended') OR
        (current_state='suspended' AND next_state IN ('active','archived'))) THEN
  RAISE EXCEPTION 'invalid workspace transition' USING ERRCODE='23514';
 END IF;
 IF next_state='archived' THEN
  IF EXISTS(SELECT 1 FROM public.jobs WHERE workspace_id=target AND state<>'done') OR
     EXISTS(SELECT 1 FROM public.incidents WHERE workspace_id=target AND coalesce(data->>'state','open') NOT IN ('resolved','closed')) OR
     EXISTS(SELECT 1 FROM public.alerts WHERE workspace_id=target AND data->>'state'='firing' AND coalesce(data->>'acknowledged','false')<>'true') THEN
   RAISE EXCEPTION 'resolve accepted backlog, open incidents and unacknowledged faults before archival' USING ERRCODE='23514';
  END IF;
  UPDATE public.connector_credentials SET active=false WHERE workspace_id=target;
 END IF;
 IF next_state IN ('suspended','archived') THEN
  UPDATE public.jobs SET state='pending',owner='',lease_until=NULL,generation=generation+1
   WHERE workspace_id=target AND state='leased';
  UPDATE public.notifications SET data=data||jsonb_build_object(
   'state',CASE WHEN next_state='archived' THEN 'cancelled' ELSE 'suppressed' END,
   'workspace_pause',true,'owner','','lease_until','','generation',coalesce((data->>'generation')::bigint,0)+1,
   'version',version+1,'updated_at',stamp),version=version+1
   WHERE workspace_id=target AND data->>'state' IN ('pending','retry','dispatching','suppressed');
 END IF;
 UPDATE public.workspaces SET state=next_state,version=version+1,updated_at=stamp,state_reason=reason,
  archived_at=CASE WHEN next_state='archived' THEN stamp ELSE archived_at END,
  retention_until=CASE WHEN next_state='archived' THEN stamp+make_interval(days=>retention_days) ELSE retention_until END WHERE id=target;
 INSERT INTO public.workspace_lifecycle(workspace_id,id,version,actor,previous_state,next_state,reason)
  VALUES(target,gen_random_uuid(),expected+1,actor_name,current_state,next_state,reason);
 INSERT INTO public.audit_records(workspace_id,id,actor,action,resource_id,data)
  VALUES(target,gen_random_uuid(),actor_name,'workspace.'||next_state,target::text,
   jsonb_build_object('previous_state',current_state,'version',expected+1,'reason',reason,'retention_days',retention_days));
 WITH changed AS (UPDATE public.ui_cursors SET cursor=cursor+1 WHERE workspace_id=target RETURNING cursor)
 INSERT INTO public.ui_changes(workspace_id,cursor,kind,resource_id) SELECT target,cursor,'workspace',target::text FROM changed;
 RETURN (SELECT jsonb_build_object('id',id,'name',name,'state',state,'version',version,'created_at',created_at,'updated_at',updated_at,'state_reason',state_reason,'archived_at',archived_at,'retention_until',retention_until) FROM public.workspaces WHERE id=target);
END $body$;
REVOKE ALL ON FUNCTION transition_workspace(uuid,uuid,text,bigint,text,integer) FROM PUBLIC;
INSERT INTO schema_migrations(version) VALUES(6) ON CONFLICT DO NOTHING;
