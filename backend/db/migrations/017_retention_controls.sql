DO $migration$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=17) THEN
  CREATE TABLE retention_policies (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),
   PRIMARY KEY(workspace_id,id),CHECK(data->>'state' IS NOT NULL AND data->>'state' IN ('draft','approved','superseded','withdrawn')),
   CHECK(data ? 'definition' AND jsonb_typeof(data->'definition')='object'),CHECK(data->>'definition_hash' IS NOT NULL AND data->>'definition_hash' ~ '^[a-f0-9]{64}$')
  );
  CREATE UNIQUE INDEX retention_one_approved ON retention_policies(workspace_id) WHERE data->>'state'='approved';
  CREATE TABLE retention_holds (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),
   target_kind text GENERATED ALWAYS AS (data->>'target_kind') STORED NOT NULL,
   target_id uuid GENERATED ALWAYS AS ((data->>'target_id')::uuid) STORED NOT NULL,
   PRIMARY KEY(workspace_id,id),CHECK(target_kind IN ('workspace','asset','incident','problem','inventory_snapshot')),
   CHECK(data->>'state' IS NOT NULL AND data->>'state' IN ('active','release_requested','released'))
  );
  CREATE INDEX retention_holds_protection ON retention_holds(workspace_id,target_kind,target_id) WHERE data->>'state'<>'released';
  CREATE TABLE retention_runs (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,data jsonb NOT NULL,version bigint NOT NULL CHECK(version>0),
   policy_id uuid GENERATED ALWAYS AS ((data->>'policy_id')::uuid) STORED NOT NULL,
   PRIMARY KEY(workspace_id,id),FOREIGN KEY(workspace_id,policy_id) REFERENCES retention_policies(workspace_id,id),
   CHECK(data->>'state' IS NOT NULL AND data->>'state' IN ('draft','approved','executed','cancelled')),
   CHECK(data ? 'manifest' AND jsonb_typeof(data->'manifest')='object'),CHECK(data->>'manifest_hash' IS NOT NULL AND data->>'manifest_hash' ~ '^[a-f0-9]{64}$')
  );
  CREATE TABLE retention_entries (
   workspace_id uuid NOT NULL REFERENCES workspaces(id),id uuid NOT NULL,sequence bigint NOT NULL CHECK(sequence>0),data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,sequence)
  );
  CREATE TABLE deletion_ledger (
   workspace_id uuid NOT NULL,id uuid NOT NULL,run_id uuid NOT NULL,sequence bigint NOT NULL CHECK(sequence>0),data jsonb NOT NULL,
   PRIMARY KEY(workspace_id,id),UNIQUE(workspace_id,run_id),UNIQUE(workspace_id,sequence),
   FOREIGN KEY(workspace_id,run_id) REFERENCES retention_runs(workspace_id,id)
  );
  ALTER TABLE inventory_batches ADD COLUMN compacted_at timestamptz;
  ALTER TABLE inventory_batches ADD COLUMN cleanup_run_id uuid;
  ALTER TABLE inventory_batches ADD COLUMN original_item_count integer;
  ALTER TABLE inventory_batches ADD CONSTRAINT inventory_compaction_shape CHECK(
   (compacted_at IS NULL AND cleanup_run_id IS NULL AND original_item_count IS NULL) OR
   (compacted_at IS NOT NULL AND cleanup_run_id IS NOT NULL AND original_item_count BETWEEN 0 AND 100 AND items='[]'::jsonb));
  ALTER TABLE inventory_batches ADD CONSTRAINT inventory_cleanup_run_fk FOREIGN KEY(workspace_id,cleanup_run_id) REFERENCES retention_runs(workspace_id,id);
  CREATE INDEX inventory_compaction_candidates ON inventory_snapshots(workspace_id,completed_at,id) WHERE state<>'collecting';
  DECLARE tab text;BEGIN
   FOREACH tab IN ARRAY ARRAY['retention_policies','retention_holds','retention_runs','retention_entries','deletion_ledger'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',tab);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',tab);
    EXECUTE format('CREATE POLICY workspace_boundary ON %I USING(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid) WITH CHECK(workspace_id=NULLIF(current_setting(''app.workspace_id'',true),'''')::uuid)',tab);
   END LOOP;
  END;
  CREATE INDEX inventory_candidate_snapshot_retention ON inventory_candidates(workspace_id,(data->>'snapshot_id'));
  CREATE INDEX connector_snapshot_retention ON connectors(workspace_id,(data->>'inventory_snapshot_id'));
  CREATE INDEX asset_inventory_snapshot_retention ON assets(workspace_id,(data->>'inventory_snapshot_id'));
  CREATE INDEX asset_snapshot_retention ON assets(workspace_id,(data->>'snapshot_id'));
  INSERT INTO schema_migrations(version) VALUES(17);
 END IF;
END $migration$;

CREATE OR REPLACE FUNCTION protect_retention_identity() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF NEW.workspace_id IS DISTINCT FROM OLD.workspace_id OR NEW.id IS DISTINCT FROM OLD.id OR NEW.version<>OLD.version+1 OR
    (NEW.data->>'version')::bigint IS DISTINCT FROM NEW.version THEN RAISE EXCEPTION 'retention identity/version is immutable' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='retention_policies' AND (NEW.data->'definition' IS DISTINCT FROM OLD.data->'definition' OR
    NEW.data->'definition_hash' IS DISTINCT FROM OLD.data->'definition_hash' OR NEW.data->'base_policy_id' IS DISTINCT FROM OLD.data->'base_policy_id' OR NEW.data->'requester_id' IS DISTINCT FROM OLD.data->'requester_id') THEN
  RAISE EXCEPTION 'retention definition is immutable' USING ERRCODE='23514';
 ELSIF TG_TABLE_NAME='retention_holds' AND (NEW.data->'target_kind' IS DISTINCT FROM OLD.data->'target_kind' OR NEW.data->'target_id' IS DISTINCT FROM OLD.data->'target_id' OR NEW.data->'reason' IS DISTINCT FROM OLD.data->'reason' OR NEW.data->'case_ref' IS DISTINCT FROM OLD.data->'case_ref' OR NEW.data->'placed_by' IS DISTINCT FROM OLD.data->'placed_by') THEN
  RAISE EXCEPTION 'hold placement is immutable' USING ERRCODE='23514';
 ELSIF TG_TABLE_NAME='retention_runs' AND (NEW.data->'manifest' IS DISTINCT FROM OLD.data->'manifest' OR NEW.data->'manifest_hash' IS DISTINCT FROM OLD.data->'manifest_hash' OR NEW.data->'policy_id' IS DISTINCT FROM OLD.data->'policy_id' OR NEW.data->'policy_version' IS DISTINCT FROM OLD.data->'policy_version' OR NEW.data->'requester_id' IS DISTINCT FROM OLD.data->'requester_id') THEN
  RAISE EXCEPTION 'cleanup manifest is immutable' USING ERRCODE='23514';
 END IF;
 IF TG_TABLE_NAME='retention_holds' AND OLD.data->>'state'='released' THEN RAISE EXCEPTION 'released hold is terminal' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='retention_runs' AND OLD.data->>'state' IN ('executed','cancelled') THEN RAISE EXCEPTION 'cleanup run is terminal' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS retention_policy_identity ON retention_policies;
CREATE TRIGGER retention_policy_identity BEFORE UPDATE ON retention_policies FOR EACH ROW EXECUTE FUNCTION protect_retention_identity();
DROP TRIGGER IF EXISTS retention_hold_identity ON retention_holds;
CREATE TRIGGER retention_hold_identity BEFORE UPDATE ON retention_holds FOR EACH ROW EXECUTE FUNCTION protect_retention_identity();
DROP TRIGGER IF EXISTS retention_run_identity ON retention_runs;
CREATE TRIGGER retention_run_identity BEFORE UPDATE ON retention_runs FOR EACH ROW EXECUTE FUNCTION protect_retention_identity();

CREATE OR REPLACE FUNCTION validate_retention_hold_target() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF (NEW.target_kind='workspace' AND NEW.target_id<>NEW.workspace_id) OR
    (NEW.target_kind='asset' AND NOT EXISTS(SELECT 1 FROM assets WHERE workspace_id=NEW.workspace_id AND id=NEW.target_id)) OR
    (NEW.target_kind='incident' AND NOT EXISTS(SELECT 1 FROM incidents WHERE workspace_id=NEW.workspace_id AND id=NEW.target_id)) OR
    (NEW.target_kind='problem' AND NOT EXISTS(SELECT 1 FROM problems WHERE workspace_id=NEW.workspace_id AND id=NEW.target_id)) OR
    (NEW.target_kind='inventory_snapshot' AND NOT EXISTS(SELECT 1 FROM inventory_snapshots WHERE workspace_id=NEW.workspace_id AND id=NEW.target_id)) THEN
  RAISE EXCEPTION 'hold target is outside workspace' USING ERRCODE='23503';END IF;
 RETURN NEW;
END $body$;
-- Generated columns are populated after BEFORE triggers; validate the stored scope afterwards.
DROP TRIGGER IF EXISTS retention_hold_target ON retention_holds;
CREATE TRIGGER retention_hold_target AFTER INSERT OR UPDATE ON retention_holds FOR EACH ROW EXECUTE FUNCTION validate_retention_hold_target();

CREATE OR REPLACE FUNCTION execute_inventory_retention(target uuid,actor_id uuid,run uuid,expected bigint,reason text)
 RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
DECLARE r jsonb;p jsonb;s jsonb;b jsonb;current_snapshot public.inventory_snapshots%ROWTYPE;
 stamp timestamptz:=clock_timestamp();actor_name text;person uuid;batch_count integer:=0;item_count integer:=0;affected integer;
 seq bigint;previous text;ledger_hash text;ledger_id uuid:=gen_random_uuid();ledger jsonb;
BEGIN
 IF target IS NULL OR actor_id IS NULL OR run IS NULL OR expected IS NULL OR expected<1 OR reason IS NULL OR length(trim(reason)) NOT BETWEEN 1 AND 4000 OR
 NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN RAISE EXCEPTION 'invalid cleanup scope' USING ERRCODE='42501';END IF;
 INSERT INTO public.ui_cursors(workspace_id) VALUES(target) ON CONFLICT DO NOTHING;
 PERFORM cursor FROM public.ui_cursors WHERE workspace_id=target FOR UPDATE;
 PERFORM id FROM public.workspaces WHERE id=target FOR UPDATE;
 SELECT data INTO r FROM public.retention_runs WHERE workspace_id=target AND id=run AND version=expected FOR UPDATE;
 IF NOT FOUND OR r->>'state'<>'approved' OR r->>'approved_hash' IS DISTINCT FROM r->>'manifest_hash' OR
    r->>'approved_by' IS DISTINCT FROM actor_id::text OR r->>'requester_id'=actor_id::text THEN
  RAISE EXCEPTION 'cleanup review/version conflicts' USING ERRCODE='40001';END IF;
 FOREACH person IN ARRAY ARRAY[actor_id,(r->>'requester_id')::uuid] LOOP
  SELECT u.name INTO actor_name FROM public.users u JOIN public.memberships m ON m.user_id=u.id WHERE
   u.id=person AND u.active AND m.workspace_id=target AND m.role='admin' AND m.sites='[]'::jsonb FOR SHARE OF u,m;
  IF NOT FOUND THEN RAISE EXCEPTION 'current whole-workspace administration required' USING ERRCODE='42501';END IF;
 END LOOP;
 stamp:=clock_timestamp();
 SELECT data INTO p FROM public.retention_policies WHERE workspace_id=target AND id=(r->>'policy_id')::uuid
  AND version=(r->>'policy_version')::bigint AND data->>'state'='approved' FOR SHARE;
 IF NOT FOUND OR p->'definition'->>'effective_at' IS NULL OR p->'definition'->>'inventory_payload_days' IS NULL OR (p->'definition'->>'inventory_payload_days')::integer NOT BETWEEN 1 AND 3650 OR
    r->'manifest'->>'created_at' IS NULL OR r->'manifest'->>'expires_at' IS NULL OR r->'manifest'->>'cutoff' IS NULL OR
    (r->'manifest'->>'expires_at')::timestamptz>(r->'manifest'->>'created_at')::timestamptz+interval '30 minutes' OR
    (p->'definition'->>'effective_at')::timestamptz>stamp OR
    (r->'manifest'->>'expires_at')::timestamptz<=stamp OR (r->'manifest'->>'created_at')::timestamptz>stamp THEN
  RAISE EXCEPTION 'cleanup policy/review expired' USING ERRCODE='40001';END IF;
 person:=(p->'definition'->>'data_owner_id')::uuid;
 PERFORM u.id FROM public.users u JOIN public.memberships m ON m.user_id=u.id WHERE u.id=person AND u.active AND m.workspace_id=target AND m.role='admin' AND m.sites='[]'::jsonb FOR SHARE OF u,m;
 IF NOT FOUND THEN RAISE EXCEPTION 'retention data owner unavailable' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM public.workspaces WHERE id=target AND retention_until>stamp) OR
    EXISTS(SELECT 1 FROM public.retention_holds WHERE workspace_id=target AND data->>'state'<>'released' AND target_kind<>'inventory_snapshot') THEN
  RAISE EXCEPTION 'protected workspace evidence' USING ERRCODE='40001';END IF;
 IF jsonb_array_length(r->'manifest'->'snapshots') NOT BETWEEN 1 AND 10 THEN RAISE EXCEPTION 'invalid cleanup batch' USING ERRCODE='22023';END IF;
 FOR s IN SELECT value FROM jsonb_array_elements(r->'manifest'->'snapshots') LOOP
  SELECT * INTO current_snapshot FROM public.inventory_snapshots WHERE workspace_id=target AND id=(s->>'snapshot_id')::uuid FOR UPDATE;
  IF NOT FOUND OR current_snapshot.state='collecting' OR current_snapshot.state IS DISTINCT FROM s->>'state' OR current_snapshot.completed_at IS NULL OR
     current_snapshot.completed_at>stamp-make_interval(days=>(p->'definition'->>'inventory_payload_days')::integer) OR
     current_snapshot.completed_at>(r->'manifest'->>'cutoff')::timestamptz OR
     EXISTS(SELECT 1 FROM public.retention_holds WHERE workspace_id=target AND data->>'state'<>'released' AND target_kind='inventory_snapshot' AND target_id=current_snapshot.id) OR
     EXISTS(SELECT 1 FROM public.connectors WHERE workspace_id=target AND data->>'inventory_snapshot_id'=current_snapshot.id::text) OR
     EXISTS(SELECT 1 FROM public.inventory_candidates WHERE workspace_id=target AND data->>'snapshot_id'=current_snapshot.id::text) OR
     EXISTS(SELECT 1 FROM public.assets WHERE workspace_id=target AND (data->>'inventory_snapshot_id'=current_snapshot.id::text OR data->>'snapshot_id'=current_snapshot.id::text)) THEN
   RAISE EXCEPTION 'snapshot is live/referenced/held/unexpired' USING ERRCODE='40001';END IF;
  IF (SELECT count(*) FROM public.inventory_batches WHERE workspace_id=target AND snapshot_id=current_snapshot.id AND compacted_at IS NULL)<>jsonb_array_length(s->'batches') THEN
   RAISE EXCEPTION 'snapshot batch cohort changed' USING ERRCODE='40001';END IF;
  FOR b IN SELECT value FROM jsonb_array_elements(s->'batches') LOOP
   batch_count:=batch_count+1;item_count:=item_count+(b->>'item_count')::integer;
   IF batch_count>1000 THEN RAISE EXCEPTION 'cleanup batch budget exceeded' USING ERRCODE='22023';END IF;
   UPDATE public.inventory_batches SET original_item_count=jsonb_array_length(items),items='[]'::jsonb,compacted_at=stamp,cleanup_run_id=run
    WHERE workspace_id=target AND snapshot_id=current_snapshot.id AND batch_index=(b->>'batch_index')::integer AND
    payload_hash=b->>'payload_hash' AND jsonb_array_length(items)=(b->>'item_count')::integer AND compacted_at IS NULL;
   GET DIAGNOSTICS affected=ROW_COUNT;
   IF affected<>1 THEN RAISE EXCEPTION 'snapshot payload cohort changed' USING ERRCODE='40001';END IF;
  END LOOP;
 END LOOP;
 IF batch_count=0 THEN RAISE EXCEPTION 'cleanup cohort empty' USING ERRCODE='22023';END IF;
 SELECT sequence,data->>'ledger_hash' INTO seq,previous FROM public.deletion_ledger WHERE workspace_id=target ORDER BY sequence DESC LIMIT 1;
 seq:=coalesce(seq,0)+1;previous:=coalesce(previous,'');
 ledger_hash:=encode(sha256(convert_to(seq::text||':'||target::text||':'||run::text||':'||(r->>'manifest_hash')||':'||actor_id::text||':'||previous,'UTF8')),'hex');
 ledger:=jsonb_build_object('id',ledger_id,'sequence',seq,'run_id',run,'manifest_hash',r->>'manifest_hash','executed_by',actor_id,'executed_at',stamp,'batch_count',batch_count,'item_count',item_count,'previous_hash',previous,'ledger_hash',ledger_hash,'operation','inventory_payload_compaction','execution_reason',reason);
 INSERT INTO public.deletion_ledger(workspace_id,id,run_id,sequence,data) VALUES(target,ledger_id,run,seq,ledger);
 r:=r||jsonb_build_object('state','executed','executed_at',stamp,'ledger_id',ledger_id,'execution_reason',reason,'version',expected+1,'updated_at',stamp);
 UPDATE public.retention_runs SET data=r,version=expected+1 WHERE workspace_id=target AND id=run;
 RETURN r;
END $body$;
REVOKE ALL ON FUNCTION execute_inventory_retention(uuid,uuid,uuid,bigint,text) FROM PUBLIC;

-- Lock current enrollment without granting runtime general user/workspace writes.
CREATE OR REPLACE FUNCTION authorize_retention_control(target uuid,actor_id uuid,writing boolean)
 RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $body$
BEGIN
 IF target IS NULL OR actor_id IS NULL OR writing IS NULL OR NULLIF(current_setting('app.workspace_id',true),'')::uuid IS DISTINCT FROM target THEN RETURN false;END IF;
 PERFORM id FROM public.workspaces WHERE id=target FOR SHARE;
 IF NOT FOUND THEN RETURN false;END IF;
 PERFORM u.id FROM public.users u JOIN public.memberships m ON u.id=m.user_id WHERE u.id=actor_id AND u.active AND m.workspace_id=target
  AND (m.role='admin' OR (NOT writing AND m.role='auditor')) AND m.sites='[]'::jsonb FOR SHARE OF u,m;
 RETURN FOUND;
END $body$;
REVOKE ALL ON FUNCTION authorize_retention_control(uuid,uuid,boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION protect_inventory_completion() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF OLD.state<>'collecting' AND (NEW.state IS DISTINCT FROM OLD.state OR NEW.completed_at IS DISTINCT FROM OLD.completed_at) THEN
  RAISE EXCEPTION 'terminal inventory completion is immutable' USING ERRCODE='23514';END IF;
 IF OLD.state='collecting' THEN
  IF NEW.state='collecting' AND NEW.completed_at IS NOT NULL THEN RAISE EXCEPTION 'collecting snapshot has no completion clock' USING ERRCODE='23514';END IF;
  IF NEW.state<>'collecting' THEN NEW.completed_at:=clock_timestamp();END IF;
 END IF;
 RETURN NEW;
END $body$;
DROP TRIGGER IF EXISTS inventory_completion_clock ON inventory_snapshots;
CREATE TRIGGER inventory_completion_clock BEFORE UPDATE ON inventory_snapshots FOR EACH ROW EXECUTE FUNCTION protect_inventory_completion();
