-- TEL-023 M3: signed agent transport — persisted key enrollment and the
-- sequence/nonce receipt stream (ADR-045).
--
-- The signed-envelope core (internal/agentproof) decides whether a submission is
-- authentic. This migration is what makes those decisions survive a restart:
--
--   osquery_agent_keys      one Ed25519 public key per enrolled host, rotated by
--                           enrolling a new key id, retired explicitly, never
--                           deleted. Only the public key and its fingerprint are
--                           stored, so a database read cannot forge a submission.
--   osquery_agent_receipts  the accepted-envelope stream: (host, key, sequence)
--                           is unique, so a replay cannot be stored twice even if
--                           it is submitted to a different process instance. Each
--                           receipt also names the exact envelope bytes it
--                           accepted, so a retained run can be shown to be the
--                           one that was signed.
--
-- Sequence numbers are contiguous per key. A gap means an accepted submission is
-- missing from this table, which is a collection gap an operator has to see - it
-- is never silently closed by accepting the next number.
CREATE TABLE IF NOT EXISTS osquery_agent_keys (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 host_key text GENERATED ALWAYS AS (data->>'host_key') STORED NOT NULL,
 key_id text GENERATED ALWAYS AS (data->>'key_id') STORED NOT NULL,
 fingerprint text GENERATED ALWAYS AS (data->>'fingerprint') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='osquery_agent_key'),
 CHECK(data->>'state' IN ('enrolled','retired')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','host_key','key_id','public_key','fingerprint','algorithm','state','reason']),
 CHECK(data->>'algorithm'='ed25519'),
 CHECK(length(data->>'host_key') BETWEEN 1 AND 255 AND data->>'host_key' !~ '[[:space:]\x00]'),
 CHECK(length(data->>'key_id') BETWEEN 1 AND 255 AND data->>'key_id' !~ '[[:space:]\x00]'),
 CHECK(data->>'fingerprint' ~ '^[0-9a-f]{64}$'),
 CHECK(length(btrim(data->>'public_key')) BETWEEN 44 AND 88),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=16384)
);
CREATE UNIQUE INDEX IF NOT EXISTS osquery_agent_key_identity ON osquery_agent_keys(workspace_id,host_key,key_id);
CREATE INDEX IF NOT EXISTS osquery_agent_key_host ON osquery_agent_keys(workspace_id,host_key,state);
CREATE UNIQUE INDEX IF NOT EXISTS osquery_agent_key_fingerprint ON osquery_agent_keys(workspace_id,fingerprint);

CREATE TABLE IF NOT EXISTS osquery_agent_receipts (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 host_key text GENERATED ALWAYS AS (data->>'host_key') STORED NOT NULL,
 key_id text GENERATED ALWAYS AS (data->>'key_id') STORED NOT NULL,
 sequence bigint GENERATED ALWAYS AS ((data->>'sequence')::bigint) STORED NOT NULL,
 nonce text GENERATED ALWAYS AS (data->>'nonce') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='osquery_agent_receipt'),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','host_key','key_id','sequence','nonce','envelope_sha256','pack_id','pack_revision','pack_hash','issued_at','accepted_at','run_id']),
 CHECK((data->>'sequence')::bigint BETWEEN 1 AND 1000000000),
 CHECK(data->>'nonce' ~ '^[0-9a-f]{32}$'),
 CHECK(data->>'envelope_sha256' ~ '^[0-9a-f]{64}$'),
 CHECK(data->>'pack_hash' ~ '^[0-9a-f]{64}$'),
 CHECK((data->>'pack_revision')::integer BETWEEN 1 AND 1000),
 CHECK(data->>'pack_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
 CHECK(length(btrim(data->>'run_id')) BETWEEN 1 AND 64),
 CHECK(octet_length(data::text)<=16384)
);
CREATE UNIQUE INDEX IF NOT EXISTS osquery_agent_receipt_sequence ON osquery_agent_receipts(workspace_id,host_key,key_id,sequence);
CREATE UNIQUE INDEX IF NOT EXISTS osquery_agent_receipt_nonce ON osquery_agent_receipts(workspace_id,nonce);
CREATE INDEX IF NOT EXISTS osquery_agent_receipt_host ON osquery_agent_receipts(workspace_id,host_key,sequence DESC);

-- A key's identity, algorithm and public bytes are immutable; retirement is
-- terminal; a key row is never deleted. Rotating a key means enrolling a new
-- key id, and a host's old receipts stay readable under the old key id.
CREATE OR REPLACE FUNCTION fence_osquery_agent_key_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
BEGIN
 IF TG_OP='DELETE' THEN
  RAISE EXCEPTION 'osquery agent keys are never deleted' USING ERRCODE='42501';
 END IF;
 IF TG_OP<>'INSERT' THEN
  IF NEW.data->>'host_key' IS DISTINCT FROM OLD.data->>'host_key'
   OR NEW.data->>'key_id' IS DISTINCT FROM OLD.data->>'key_id'
   OR NEW.data->>'public_key' IS DISTINCT FROM OLD.data->>'public_key'
   OR NEW.data->>'fingerprint' IS DISTINCT FROM OLD.data->>'fingerprint'
   OR NEW.data->>'algorithm' IS DISTINCT FROM OLD.data->>'algorithm' THEN
   RAISE EXCEPTION 'osquery agent key identity and public bytes are immutable' USING ERRCODE='42501';
  END IF;
  IF OLD.data->>'state'='retired' THEN
   RAISE EXCEPTION 'retired osquery agent keys cannot be revived' USING ERRCODE='42501';
  END IF;
 ELSE
  IF (SELECT count(*) FROM public.osquery_agent_keys WHERE workspace_id=NEW.workspace_id)>=800 THEN
   RAISE EXCEPTION 'osquery agent key capacity reached' USING ERRCODE='54000';
  END IF;
  -- One host key id names exactly one public key: re-enrolling the same id with
  -- different bytes is a substitution attempt, not a second enrollment.
  IF EXISTS (SELECT 1 FROM public.osquery_agent_keys
   WHERE workspace_id=NEW.workspace_id AND host_key=NEW.data->>'host_key'
     AND key_id=NEW.data->>'key_id' AND fingerprint<>NEW.data->>'fingerprint') THEN
   RAISE EXCEPTION 'osquery agent key id is already bound to a different key' USING ERRCODE='42501';
  END IF;
 END IF;
 RETURN NEW;
END $body$;
REVOKE ALL ON FUNCTION fence_osquery_agent_key_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS osquery_agent_key_write_fence ON osquery_agent_keys;
CREATE TRIGGER osquery_agent_key_write_fence BEFORE INSERT OR UPDATE OR DELETE ON osquery_agent_keys FOR EACH ROW EXECUTE FUNCTION fence_osquery_agent_key_writes();

-- Receipts are append-only. The fence additionally enforces the sequence rule
-- the application enforces, so a duplicate sequence cannot be stored even by a
-- caller that skipped the application check.
CREATE OR REPLACE FUNCTION fence_osquery_agent_receipt_writes() RETURNS trigger LANGUAGE plpgsql AS $body$
DECLARE sequence_no bigint := (NEW.data->>'sequence')::bigint;
BEGIN
 IF TG_OP='INSERT' THEN
  IF (SELECT count(*) FROM public.osquery_agent_receipts WHERE workspace_id=NEW.workspace_id)>=200000 THEN
   RAISE EXCEPTION 'osquery agent receipt capacity reached' USING ERRCODE='54000';
  END IF;
  IF EXISTS (SELECT 1 FROM public.osquery_agent_receipts
   WHERE workspace_id=NEW.workspace_id AND host_key=NEW.data->>'host_key'
     AND key_id=NEW.data->>'key_id' AND sequence=sequence_no) THEN
   RAISE EXCEPTION 'osquery agent sequence already consumed for this key' USING ERRCODE='23505';
  END IF;
  RETURN NEW;
 END IF;
 RAISE EXCEPTION 'osquery agent receipts are immutable evidence and are never changed or deleted' USING ERRCODE='42501';
END $body$;
REVOKE ALL ON FUNCTION fence_osquery_agent_receipt_writes() FROM PUBLIC;
DROP TRIGGER IF EXISTS osquery_agent_receipt_write_fence ON osquery_agent_receipts;
CREATE TRIGGER osquery_agent_receipt_write_fence BEFORE INSERT OR UPDATE OR DELETE ON osquery_agent_receipts FOR EACH ROW EXECUTE FUNCTION fence_osquery_agent_receipt_writes();

INSERT INTO schema_migrations(version) VALUES(41) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,40)' IN definition)=0 AND position('generate_series(1,41)' IN definition)=0 THEN RAISE EXCEPTION 'osquery agent migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,40)','generate_series(1,41)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>41','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>41','g');
  IF function_name='apply_recovery_evidence(uuid,uuid,text,text)' AND position('apply_recovery_topology' IN definition)=0 THEN
   IF position('result jsonb;previous jsonb;stamp timestamptz;' IN definition)=0 OR position('stamp:=clock_timestamp();' IN definition)=0 THEN RAISE EXCEPTION 'topology evidence importer bridge differs';END IF;
   definition:=replace(definition,'result jsonb;previous jsonb;stamp timestamptz;','result jsonb;previous jsonb;topology_result jsonb;stamp timestamptz;');
   definition:=replace(definition,'stamp:=clock_timestamp();','stamp:=clock_timestamp();'||E'\\n topology_result:=public.apply_recovery_topology(target,a.id,stamp);');
   definition:=replace(definition,'INSERT INTO public.recovery_evidence_receipts(',E'result:=result||topology_result;\\n INSERT INTO public.recovery_evidence_receipts(');
  END IF;
  EXECUTE definition;
 END LOOP;
END $bridge$;
