-- TEL-024 M3: signed sensor transport — persisted sensor keys and the
-- sequence/nonce receipt stream (ADR-045).
--
-- A sensor runs unattended on a network segment. It has no engineer session and
-- must not be given an operator credential, so its evidence travels the same way
-- the osquery agent's does: one Ed25519 envelope over TLS 1.3, authenticated by
-- the signature rather than by a cookie. The proof core (internal/agentproof)
-- decides authenticity with the zeek domain; this migration is what makes those
-- decisions survive a restart and a second process instance.
--
--   zeek_sensor_keys       one Ed25519 public key per enrolled sensor, rotated by
--                          enrolling a new key id, retired explicitly, never
--                          deleted. Only the public half and its fingerprint are
--                          stored, so a database read cannot forge a capture.
--   zeek_sensor_receipts   the accepted-envelope stream. (sensor, key, sequence)
--                          is unique, so a replay cannot be stored twice. Each
--                          receipt names the exact envelope it accepted, so a
--                          retained run or observation can be shown to be the one
--                          that was signed.
--
-- Sequence numbers are contiguous per key. A gap means an accepted submission is
-- missing from this table — a collection gap the operator has to see, never
-- silently closed by accepting the next number.
CREATE TABLE IF NOT EXISTS zeek_sensor_keys (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 state text GENERATED ALWAYS AS (data->>'state') STORED NOT NULL,
 sensor_key text GENERATED ALWAYS AS (data->>'sensor_key') STORED NOT NULL,
 key_id text GENERATED ALWAYS AS (data->>'key_id') STORED NOT NULL,
 fingerprint text GENERATED ALWAYS AS (data->>'fingerprint') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='zeek_sensor_key'),
 CHECK(data->>'state' IN ('enrolled','retired')),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','sensor_key','key_id','public_key','fingerprint','algorithm','state','reason']),
 CHECK(data->>'algorithm'='ed25519'),
 CHECK(length(data->>'sensor_key') BETWEEN 1 AND 255 AND data->>'sensor_key' !~ '[[:space:]\x00]'),
 CHECK(length(data->>'key_id') BETWEEN 1 AND 255 AND data->>'key_id' !~ '[[:space:]\x00]'),
 CHECK(data->>'fingerprint' ~ '^[0-9a-f]{64}$'),
 CHECK(length(btrim(data->>'public_key')) BETWEEN 44 AND 88),
 CHECK(length(btrim(data->>'reason')) BETWEEN 1 AND 4000),
 CHECK(octet_length(data::text)<=16384)
);
-- One key id per sensor, and one fingerprint per sensor: the same public key
-- cannot be enrolled twice for different sensors, because that would make two
-- sensors indistinguishable producers of the same signed bytes.
CREATE UNIQUE INDEX IF NOT EXISTS zeek_sensor_keys_sensor_key_id_idx ON zeek_sensor_keys(workspace_id,sensor_key,key_id);
CREATE UNIQUE INDEX IF NOT EXISTS zeek_sensor_keys_sensor_fingerprint_idx ON zeek_sensor_keys(workspace_id,sensor_key,fingerprint);
CREATE INDEX IF NOT EXISTS zeek_sensor_keys_workspace_idx ON zeek_sensor_keys(workspace_id,state);

-- A retired key stays retired: any later update to a retired row is refused at
-- the boundary rather than by application convention.
CREATE OR REPLACE FUNCTION zeek_sensor_keys_retirement_terminal() RETURNS trigger AS $$
BEGIN
 IF OLD.state = 'retired' AND (NEW.state <> 'retired' OR NEW.data <> OLD.data) THEN
  RAISE EXCEPTION 'zeek sensor key retirement is terminal';
 END IF;
 IF NEW.state = 'retired' AND (NEW.sensor_key <> OLD.sensor_key OR NEW.key_id <> OLD.key_id OR NEW.fingerprint <> OLD.fingerprint) THEN
  RAISE EXCEPTION 'zeek sensor key identity is immutable';
 END IF;
 RETURN NEW;
END; $$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS zeek_sensor_keys_terminal ON zeek_sensor_keys;
CREATE TRIGGER zeek_sensor_keys_terminal BEFORE UPDATE ON zeek_sensor_keys
 FOR EACH ROW EXECUTE FUNCTION zeek_sensor_keys_retirement_terminal();

CREATE TABLE IF NOT EXISTS zeek_sensor_receipts (
 workspace_id uuid NOT NULL REFERENCES workspaces(id), id uuid NOT NULL,
 data jsonb NOT NULL, version bigint NOT NULL CHECK(version>0),
 sensor_key text GENERATED ALWAYS AS (data->>'sensor_key') STORED NOT NULL,
 key_id text GENERATED ALWAYS AS (data->>'key_id') STORED NOT NULL,
 sequence bigint GENERATED ALWAYS AS ((data->>'sequence')::bigint) STORED NOT NULL,
 nonce text GENERATED ALWAYS AS (data->>'nonce') STORED NOT NULL,
 PRIMARY KEY(workspace_id,id),
 CHECK(jsonb_typeof(data)='object' AND data->>'id'=id::text AND data->>'workspace_id'=workspace_id::text AND (data->>'version')::bigint=version),
 CHECK(data->>'schema_version'='1' AND data->>'record_type'='zeek_sensor_receipt'),
 CHECK(data ?& ARRAY['id','workspace_id','version','schema_version','record_type','sensor_key','key_id','sequence','nonce','envelope_sha256','accepted_at']),
 CHECK((data->>'sequence')::bigint > 0),
 CHECK(data->>'nonce' ~ '^[0-9a-f]{32}$'),
 CHECK(data->>'envelope_sha256' ~ '^[0-9a-f]{64}$'),
 CHECK(octet_length(data::text)<=16384)
);
-- One (sensor, key, sequence) and one nonce, workspace-wide: a replay cannot be
-- stored twice, and a nonce cannot be reused for a second submission.
CREATE UNIQUE INDEX IF NOT EXISTS zeek_sensor_receipts_sequence_idx ON zeek_sensor_receipts(workspace_id,sensor_key,key_id,sequence);
CREATE UNIQUE INDEX IF NOT EXISTS zeek_sensor_receipts_nonce_idx ON zeek_sensor_receipts(workspace_id,nonce);
CREATE INDEX IF NOT EXISTS zeek_sensor_receipts_sensor_idx ON zeek_sensor_receipts(workspace_id,sensor_key);

-- Receipts are append-only evidence about what was accepted.
CREATE OR REPLACE FUNCTION zeek_sensor_receipts_append_only() RETURNS trigger AS $$
BEGIN
 RAISE EXCEPTION 'zeek sensor receipts are append-only';
END; $$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS zeek_sensor_receipts_no_update ON zeek_sensor_receipts;
CREATE TRIGGER zeek_sensor_receipts_no_update BEFORE UPDATE OR DELETE ON zeek_sensor_receipts
 FOR EACH ROW EXECUTE FUNCTION zeek_sensor_receipts_append_only();

INSERT INTO schema_migrations(version) VALUES(42) ON CONFLICT DO NOTHING;
DO $bridge$ DECLARE definition text; function_name text; BEGIN
 FOREACH function_name IN ARRAY ARRAY['quarantine_installation(uuid,uuid,text,text)','apply_recovery_evidence(uuid,uuid,text,text)'] LOOP
  definition:=pg_get_functiondef(function_name::regprocedure);
  IF position('generate_series(1,41)' IN definition)=0 AND position('generate_series(1,42)' IN definition)=0 THEN RAISE EXCEPTION 'zeek sensor transport migration-set guard cannot be bridged';END IF;
  definition:=replace(definition,'generate_series(1,41)','generate_series(1,42)');
  definition:=regexp_replace(definition,'max\(version\) FROM public.schema_migrations\)<>[0-9]+','max(version) FROM public.schema_migrations)<>42','g');
  definition:=regexp_replace(definition,'count\(\*\) FROM public.schema_migrations\)<>[0-9]+','count(*) FROM public.schema_migrations)<>42','g');
  EXECUTE definition;
 END LOOP;
END $bridge$;
